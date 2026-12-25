// Machine encoding of structured instructions.
// The bytes are computed from each instruction's opcode and operands: REX, opcode,
// ModRM/SIB, displacement and immediate. Relative fields to labels of .text get their
// distance from the layout; other references become relocations that as fills in.
// Nothing here spells or parses assembly text.
package backend

import (
	"encoding/binary"
	"fmt"
	"math"
	"scarpc/check"
	"strings"
)

// encodedField is a 4-byte relative field in the instruction bytes that refers to TARGET.
// A target that is a label of .text gets its distance; any other target is a relocation,
// R_X86_64_PLT32 for a call or jmp to an undefined symbol, R_X86_64_REX_GOTPCRELX for the mov of such a
// symbol's address from the GOT, R_X86_64_PC32 otherwise.
type encodedField struct {
	at     int
	target string
	kind   int
}

// The kinds of a relocation.
const (
	relocPC32 = iota
	relocPLT32
	relocGOTPCRELX
)

// encoder collects the bytes of one instruction and the fields placed among them.
type encoder struct {
	code   []byte
	fields []encodedField
}

func (e *encoder) bytes(b ...byte) {
	e.code = append(e.code, b...)
}

// number appends an unsigned value of size bytes in little-endian order.
func (e *encoder) number(value uint64, size int) {
	for index := 0; index < size; index++ {
		e.bytes(byte(value >> (8 * index)))
	}
}

// field reserves the 4 bytes of a relative field to TARGET; the bytes are set by render.
func (e *encoder) field(target string, kind int) {
	e.fields = append(e.fields, encodedField{at: len(e.code), target: target, kind: kind})
	e.number(0, 4)
}

// relocation is a field of an instruction that stays open after the layout: its four bytes are
// zero, the assembly text spells it as a `.reloc`, and the object writes it into .rela.text.
type relocation struct {
	At       int    // offset of the field from the start of the instruction
	target   string // the symbol, or the label of .rodata, that the field refers to
	kind     int    // relocPC32, relocPLT32 or relocGOTPCRELX
	distance int    // N: the distance from the field start to the end of the instruction
}

// resolve writes the distance to each label of .text into the bytes of an instruction that
// starts at offset start of .text, where labels maps each label of .text to its offset. A field
// to a label of .text gets the distance from the end of the instruction, as signed 32-bit
// little-endian bytes. It returns the other fields, which stay relocations, in field order.
func (e *encoder) resolve(start int, labels map[string]int) []relocation {
	var relocs []relocation
	for _, f := range e.fields {
		if target, ok := labels[f.target]; ok {
			binary.LittleEndian.PutUint32(e.code[f.at:], uint32(int32(target-(start+len(e.code)))))
			continue
		}
		relocs = append(relocs, relocation{At: f.at, target: f.target, kind: f.kind, distance: len(e.code) - f.at})
	}
	return relocs
}

// render writes the ENCODING text of an instruction whose relocations are relocs (see resolve).
// Every relocation is a `.reloc` statement and the other bytes are .byte runs, joined by "; ".
func (e *encoder) render(relocs []relocation) string {
	var statements []string
	from := 0
	for _, r := range relocs {
		if r.At > from {
			statements = append(statements, byteStatement(e.code[from:r.At]))
		}
		kind := "R_X86_64_PC32"
		switch r.kind {
		case relocPLT32:
			kind = "R_X86_64_PLT32"
		case relocGOTPCRELX:
			kind = "R_X86_64_REX_GOTPCRELX"
		}
		statements = append(statements, fmt.Sprintf(".reloc ., %s, %s-%d", kind, r.target, r.distance), ".long 0")
		from = r.At + 4
	}
	if from < len(e.code) {
		statements = append(statements, byteStatement(e.code[from:]))
	}
	return strings.Join(statements, "; ")
}

// byteStatement writes bytes as `.byte 0xHH,...` with two lowercase hex digits each.
func byteStatement(code []byte) string {
	values := make([]string, len(code))
	for index, b := range code {
		values[index] = fmt.Sprintf("0x%02x", b)
	}
	return ".byte " + strings.Join(values, ",")
}

// op emits an instruction with an optional legacy prefix, REX.W, an opcode, and a ModRM
// whose reg field is either a register number or an opcode extension (digit).
// rm is the register, memory, or RIP-relative operand in ModRM.rm; nil means no ModRM.
// byteReg tells whether reg names an 8-bit register, which needs REX to reach spl..dil.
func (e *encoder) op(prefix []byte, wide bool, opcode []byte, reg int, byteReg bool, rm *check.Operand) {
	rex := byte(0)
	if wide {
		rex |= 8
	}
	if reg >= 8 {
		rex |= 4
	}
	forced := byteReg && needsByteREX(reg)
	if rm != nil {
		if rm.Kind == VM_OPERAND_REG || rm.Kind == VM_OPERAND_XMM || rm.Kind == VM_OPERAND_MEMORY {
			if rm.Reg >= 8 {
				rex |= 1
			}
		}
		if rm.Kind == VM_OPERAND_REG && rm.Width == 1 && needsByteREX(rm.Reg) {
			forced = true
		}
	}
	e.bytes(prefix...)
	if rex != 0 || forced {
		e.bytes(0x40 | rex)
	}
	e.bytes(opcode...)
	if rm != nil {
		e.modrm(reg, rm)
	}
}

// opRegister emits an opcode whose low three bits name the register (push, pop, mov immediate).
func (e *encoder) opRegister(prefix []byte, wide bool, base byte, reg int, byteReg bool) {
	rex := byte(0)
	if wide {
		rex |= 8
	}
	if reg >= 8 {
		rex |= 1
	}
	e.bytes(prefix...)
	if rex != 0 || (byteReg && needsByteREX(reg)) {
		e.bytes(0x40 | rex)
	}
	e.bytes(base + byte(reg&7))
}

// modrm writes the ModRM byte with its SIB and displacement, or the RIP-relative field.
func (e *encoder) modrm(reg int, rm *check.Operand) {
	switch rm.Kind {
	case VM_OPERAND_REG, VM_OPERAND_XMM:
		e.bytes(0xc0 | byte(reg&7)<<3 | byte(rm.Reg&7))
	case VM_OPERAND_MEMORY:
		base := rm.Reg & 7
		mod := byte(2)
		switch {
		case rm.Displacement == 0 && base != 5:
			mod = 0
		case rm.Displacement >= math.MinInt8 && rm.Displacement <= math.MaxInt8:
			mod = 1
		}
		e.bytes(mod<<6 | byte(reg&7)<<3 | byte(base))
		if base == 4 {
			e.bytes(0x24)
		}
		switch mod {
		case 1:
			e.number(uint64(rm.Displacement), 1)
		case 2:
			e.number(uint64(rm.Displacement), 4)
		}
	case VM_OPERAND_RIP:
		e.bytes(byte(reg&7)<<3 | 5)
		kind := relocPC32
		if rm.Reference.Kind == VM_OPERAND_SYMBOL && rm.Reference.GOT {
			kind = relocGOTPCRELX
		}
		e.field(operandText(rm.Reference), kind)
	default:
		panic("unreachable operand kind in modrm")
	}
}

// operandText is the Intel spelling of one operand, used as a field target.
func operandText(o *check.Operand) string {
	var text []byte
	asmOperand(&text, o)
	return string(text)
}

// definedSymbols lists the symbol names that the output defines with a label (functions and exports).
func definedSymbols(machine []check.Instruction) map[string]bool {
	defined := map[string]bool{}
	for _, i := range machine {
		if i.Opcode == VM_LABEL && i.Left.Kind == VM_OPERAND_SYMBOL {
			defined[i.Left.Name] = true
		}
	}
	return defined
}

// needsByteREX reports whether register number reg, used as an 8-bit operand, needs REX
// (spl, bpl, sil, dil are otherwise ah, ch, dh, bh).
func needsByteREX(reg int) bool {
	return reg >= 4 && reg <= 7
}

// isMemory reports whether an operand addresses memory (direct or RIP-relative).
func isMemory(o *check.Operand) bool {
	return o.Kind == VM_OPERAND_MEMORY || o.Kind == VM_OPERAND_RIP
}

// sizePrefix is the operand-size override needed for 16-bit operations.
func sizePrefix(size int) []byte {
	if size == 2 {
		return []byte{0x66}
	}
	return nil
}

// opcodeFor selects the byte-operand form (base) or the wider form (base+1) of an opcode pair.
func opcodeFor(base byte, size int) []byte {
	if size == 1 {
		return []byte{base}
	}
	return []byte{base + 1}
}

// immediateSize is the number of immediate bytes for an operation of the given size.
// 64-bit operations take a sign-extended 32-bit immediate.
func immediateSize(size int) int {
	if size == 2 {
		return 2
	}
	return 4
}

// signedImmediate reads an immediate of the given operand size as a signed value.
func signedImmediate(value uint64, size int) int64 {
	switch size {
	case 1:
		return int64(int8(value))
	case 2:
		return int64(int16(value))
	case 4:
		return int64(int32(value))
	}
	return int64(value)
}

// fitsImm32 reports whether an immediate of the given size is representable as a sign-extended imm32.
func fitsImm32(value uint64, size int) bool {
	signed := signedImmediate(value, size)
	return signed >= math.MinInt32 && signed <= math.MaxInt32
}

// fitsImm8 reports whether an immediate of the given size is representable as a sign-extended imm8.
func fitsImm8(value uint64, size int) bool {
	signed := signedImmediate(value, size)
	return signed >= math.MinInt8 && signed <= math.MaxInt8
}

// encodeInstruction returns the encoding of one instruction; render gives its ENCODING text.
func encodeInstruction(i check.Instruction, defined map[string]bool) *encoder {
	e := &encoder{}
	left, right := i.Left, i.Right
	if code, ok := jccCodes[i.Opcode]; ok {
		encodeBranch(e, []byte{0x0f, code}, left, defined, false)
		return e
	}
	if code, ok := setccCodes[i.Opcode]; ok {
		e.op(nil, false, []byte{0x0f, code}, 0, false, left)
		return e
	}
	switch i.Opcode {
	case VM_ADD:
		encodeArith(e, 0x00, 0, left, right)
	case VM_OR:
		encodeArith(e, 0x08, 1, left, right)
	case VM_AND:
		encodeArith(e, 0x20, 4, left, right)
	case VM_SUB:
		encodeArith(e, 0x28, 5, left, right)
	case VM_XOR:
		encodeArith(e, 0x30, 6, left, right)
	case VM_CMP:
		encodeArith(e, 0x38, 7, left, right)
	case VM_TEST:
		encodeTest(e, left, right)
	case VM_MOV:
		encodeMov(e, left, right)
	case VM_LEA:
		e.op(nil, left.Width == 8, []byte{0x8d}, left.Reg, false, right)
	case VM_MOVZX:
		encodeExtend(e, 0xb6, left, right)
	case VM_MOVSX:
		encodeExtend(e, 0xbe, left, right)
	case VM_MOVSXD:
		e.op(nil, true, []byte{0x63}, left.Reg, false, right)
	case VM_MOVD:
		if left.Kind == VM_OPERAND_XMM {
			e.op([]byte{0x66}, false, []byte{0x0f, 0x6e}, left.Reg, false, right)
		} else {
			e.op([]byte{0x66}, false, []byte{0x0f, 0x7e}, right.Reg, false, left)
		}
	case VM_MOVQ:
		switch {
		case left.Kind == VM_OPERAND_XMM && right.Kind == VM_OPERAND_REG:
			e.op([]byte{0x66}, true, []byte{0x0f, 0x6e}, left.Reg, false, right)
		case left.Kind == VM_OPERAND_XMM:
			e.op([]byte{0xf3}, false, []byte{0x0f, 0x7e}, left.Reg, false, right)
		case left.Kind == VM_OPERAND_REG:
			e.op([]byte{0x66}, true, []byte{0x0f, 0x7e}, right.Reg, false, left)
		default:
			e.op([]byte{0x66}, false, []byte{0x0f, 0xd6}, right.Reg, false, left)
		}
	case VM_ADDSD:
		encodeSSE(e, []byte{0xf2}, 0x58, left, right)
	case VM_ADDSS:
		encodeSSE(e, []byte{0xf3}, 0x58, left, right)
	case VM_SUBSD:
		encodeSSE(e, []byte{0xf2}, 0x5c, left, right)
	case VM_SUBSS:
		encodeSSE(e, []byte{0xf3}, 0x5c, left, right)
	case VM_MULSD:
		encodeSSE(e, []byte{0xf2}, 0x59, left, right)
	case VM_MULSS:
		encodeSSE(e, []byte{0xf3}, 0x59, left, right)
	case VM_DIVSD:
		encodeSSE(e, []byte{0xf2}, 0x5e, left, right)
	case VM_DIVSS:
		encodeSSE(e, []byte{0xf3}, 0x5e, left, right)
	case VM_UCOMISD:
		encodeSSE(e, []byte{0x66}, 0x2e, left, right)
	case VM_UCOMISS:
		encodeSSE(e, nil, 0x2e, left, right)
	case VM_IMUL:
		encodeIMul(e, left, right)
	case VM_IDIV:
		encodeUnary(e, 7, left)
	case VM_DIV:
		encodeUnary(e, 6, left)
	case VM_NEG:
		encodeUnary(e, 3, left)
	case VM_NOT:
		encodeUnary(e, 2, left)
	case VM_CQO:
		e.op(nil, true, []byte{0x99}, 0, false, nil)
	case VM_MFENCE:
		e.bytes(0x0f, 0xae, 0xf0)
	case VM_SHL:
		encodeShift(e, 4, left, right)
	case VM_SHR:
		encodeShift(e, 5, left, right)
	case VM_SAR:
		encodeShift(e, 7, left, right)
	case VM_CALL:
		if left.Kind == VM_OPERAND_SYMBOL || left.Kind == VM_OPERAND_LABEL {
			encodeBranch(e, []byte{0xe8}, left, defined, true)
		} else {
			e.op(nil, false, []byte{0xff}, 2, false, left)
		}
	case VM_JMP:
		encodeBranch(e, []byte{0xe9}, left, defined, true)
	case VM_RET:
		e.bytes(0xc3)
	case VM_UD2:
		e.bytes(0x0f, 0x0b)
	case VM_PUSH:
		if left.Kind == VM_OPERAND_REG {
			e.opRegister(nil, false, 0x50, left.Reg, false)
		} else {
			e.op(nil, false, []byte{0xff}, 6, false, left)
		}
	case VM_POP:
		if left.Kind == VM_OPERAND_REG {
			e.opRegister(nil, false, 0x58, left.Reg, false)
		} else {
			e.op(nil, false, []byte{0x8f}, 0, false, left)
		}
	case VM_REP_MOVSB:
		e.bytes(0xf3, 0xa4)
	case VM_REP_STOSB:
		e.bytes(0xf3, 0xaa)
	case VM_FLD:
		encodeFloatLoad(e, left)
	case VM_FSTP:
		encodeFloatStore(e, left)
	case VM_FILD:
		switch left.Width {
		case 2:
			e.op(nil, false, []byte{0xdf}, 0, false, left)
		case 4:
			e.op(nil, false, []byte{0xdb}, 0, false, left)
		case 8:
			e.op(nil, false, []byte{0xdf}, 5, false, left)
		default:
			panic("unreachable fild width")
		}
	case VM_FISTP:
		switch left.Width {
		case 2:
			e.op(nil, false, []byte{0xdf}, 3, false, left)
		case 4:
			e.op(nil, false, []byte{0xdb}, 3, false, left)
		case 8:
			e.op(nil, false, []byte{0xdf}, 7, false, left)
		default:
			panic("unreachable fistp width")
		}
	case VM_FADD:
		encodeFloatArith(e, 0, left)
	case VM_FSUB:
		encodeFloatArith(e, 4, left)
	case VM_FRNDINT:
		e.bytes(0xd9, 0xfc)
	case VM_FUCOMIP:
		e.bytes(0xdf, 0xe8+byte(right.Reg))
	case VM_FNSTCW:
		e.op(nil, false, []byte{0xd9}, 7, false, left)
	case VM_FLDCW:
		e.op(nil, false, []byte{0xd9}, 5, false, left)
	case VM_FNCLEX:
		e.bytes(0xdb, 0xe2)
	case VM_FNSTSW:
		e.bytes(0xdf, 0xe0)
	default:
		panic("unreachable instruction opcode")
	}
	return e
}

// jccCodes maps conditional jumps to the second opcode byte of their rel32 form (0F 8x).
var jccCodes = map[int]byte{
	VM_JA: 0x87, VM_JAE: 0x83, VM_JB: 0x82, VM_JBE: 0x86, VM_JE: 0x84, VM_JG: 0x8f,
	VM_JGE: 0x8d, VM_JL: 0x8c, VM_JLE: 0x8e, VM_JNE: 0x85, VM_JNZ: 0x85, VM_JP: 0x8a, VM_JZ: 0x84,
}

// setccCodes maps setcc to the second opcode byte (0F 9x) for its 8-bit destination.
var setccCodes = map[int]byte{
	VM_SETA: 0x97, VM_SETAE: 0x93, VM_SETB: 0x92, VM_SETBE: 0x96, VM_SETE: 0x94, VM_SETG: 0x9f,
	VM_SETGE: 0x9d, VM_SETL: 0x9c, VM_SETLE: 0x9e, VM_SETNE: 0x95, VM_SETNP: 0x9b, VM_SETP: 0x9a,
}

// encodeBranch writes a jump or call opcode and its rel32 field. An undefined symbol
// target of call or jmp is a PLT32 relocation.
func encodeBranch(e *encoder, opcode []byte, target *check.Operand, defined map[string]bool, callOrJump bool) {
	e.bytes(opcode...)
	kind := relocPC32
	if callOrJump && target.Kind == VM_OPERAND_SYMBOL && !defined[target.Name] {
		kind = relocPLT32
	}
	e.field(operandText(target), kind)
}

// encodeArith covers the two-operand ALU group: add, or, and, sub, xor, cmp.
// base is the r/m,reg opcode and digit the /digit of the immediate form.
func encodeArith(e *encoder, base byte, digit int, left, right *check.Operand) {
	size := left.Width
	if right.Kind == VM_OPERAND_IMMEDIATE {
		switch {
		case size == 1:
			e.op(nil, false, []byte{0x80}, digit, false, left)
			e.number(right.First, 1)
		case fitsImm8(right.First, size):
			e.op(sizePrefix(size), size == 8, []byte{0x83}, digit, false, left)
			e.number(right.First, 1)
		default:
			encodeImm32(e, sizePrefix(size), size == 8, []byte{0x81}, digit, left, right.First)
		}
		return
	}
	if right.Kind == VM_OPERAND_REG {
		e.op(sizePrefix(size), size == 8, opcodeFor(base, size), right.Reg, right.Width == 1, left)
	} else {
		e.op(sizePrefix(size), size == 8, opcodeFor(base+2, size), left.Reg, left.Width == 1, right)
	}
}

// encodeImm32 writes an opcode with a register/memory operand and an immediate of
// operand size (2 bytes for 16-bit, otherwise a sign-extended 4-byte immediate).
func encodeImm32(e *encoder, prefix []byte, wide bool, opcode []byte, digit int, operand *check.Operand, value uint64) {
	if operand.Width == 8 && !fitsImm32(value, 8) {
		panic("immediate does not fit a sign-extended imm32")
	}
	e.op(prefix, wide, opcode, digit, false, operand)
	e.number(value, immediateSize(operand.Width))
}

// encodeTest writes test r/m, reg or test r/m, imm.
func encodeTest(e *encoder, left, right *check.Operand) {
	size := left.Width
	if right.Kind == VM_OPERAND_IMMEDIATE {
		if size == 1 {
			e.op(nil, false, []byte{0xf6}, 0, false, left)
			e.number(right.First, 1)
		} else {
			encodeImm32(e, sizePrefix(size), size == 8, []byte{0xf7}, 0, left, right.First)
		}
		return
	}
	e.op(sizePrefix(size), size == 8, opcodeFor(0x84, size), right.Reg, right.Width == 1, left)
}

// encodeMov writes the move forms: register or memory from a register or immediate,
// and register from memory.
func encodeMov(e *encoder, left, right *check.Operand) {
	size := left.Width
	switch {
	case right.Kind == VM_OPERAND_IMMEDIATE && left.Kind == VM_OPERAND_REG:
		encodeMovImmediate(e, left, right.First)
	case right.Kind == VM_OPERAND_IMMEDIATE:
		switch size {
		case 1:
			e.op(nil, false, []byte{0xc6}, 0, false, left)
			e.number(right.First, 1)
		case 2:
			e.op([]byte{0x66}, false, []byte{0xc7}, 0, false, left)
			e.number(right.First, 2)
		default:
			encodeImm32(e, nil, size == 8, []byte{0xc7}, 0, left, right.First)
		}
	case left.Kind == VM_OPERAND_REG && isMemory(right):
		e.op(sizePrefix(size), size == 8, opcodeFor(0x8a, size), left.Reg, left.Width == 1, right)
	default:
		e.op(sizePrefix(size), size == 8, opcodeFor(0x88, size), right.Reg, right.Width == 1, left)
	}
}

// encodeMovImmediate writes mov reg, imm. A 64-bit value that fits a sign-extended imm32 uses
// the C7 form; anything wider uses movabs (B8+r with imm64), which keeps the 64-bit register.
func encodeMovImmediate(e *encoder, reg *check.Operand, value uint64) {
	switch reg.Width {
	case 8:
		if fitsImm32(value, 8) {
			e.op(nil, true, []byte{0xc7}, 0, false, reg)
			e.number(value, 4)
		} else {
			e.opRegister(nil, true, 0xb8, reg.Reg, false)
			e.number(value, 8)
		}
	case 4:
		e.opRegister(nil, false, 0xb8, reg.Reg, false)
		e.number(value, 4)
	case 2:
		e.opRegister([]byte{0x66}, false, 0xb8, reg.Reg, false)
		e.number(value, 2)
	default:
		e.opRegister(nil, false, 0xb0, reg.Reg, true)
		e.number(value, 1)
	}
}

// encodeExtend writes movzx (base 0xb6) or movsx (base 0xbe) from an 8-bit or 16-bit source.
func encodeExtend(e *encoder, base byte, left, right *check.Operand) {
	opcode := base
	if right.Width == 2 {
		opcode++
	}
	e.op(sizePrefix(left.Width), left.Width == 8, []byte{0x0f, opcode}, left.Reg, false, right)
}

// encodeSSE writes a scalar SSE operation: xmm, xmm/m with a mandatory prefix (none for ucomiss).
func encodeSSE(e *encoder, prefix []byte, opcode byte, left, right *check.Operand) {
	e.op(prefix, false, []byte{0x0f, opcode}, left.Reg, false, right)
}

// encodeIMul writes the two-operand register form (0F AF) or the three-operand immediate form
// (6B or 69) with the destination as both source and destination.
func encodeIMul(e *encoder, left, right *check.Operand) {
	size := left.Width
	if right.Kind == VM_OPERAND_IMMEDIATE {
		if fitsImm8(right.First, size) {
			e.op(sizePrefix(size), size == 8, []byte{0x6b}, left.Reg, false, left)
			e.number(right.First, 1)
		} else {
			encodeImm32(e, sizePrefix(size), size == 8, []byte{0x69}, left.Reg, left, right.First)
		}
		return
	}
	e.op(sizePrefix(size), size == 8, []byte{0x0f, 0xaf}, left.Reg, false, right)
}

// encodeUnary writes the F6/F7 group: not (2), neg (3), div (6), idiv (7).
func encodeUnary(e *encoder, digit int, operand *check.Operand) {
	e.op(sizePrefix(operand.Width), operand.Width == 8, opcodeFor(0xf6, operand.Width), digit, false, operand)
}

// encodeShift writes shl/shr/sar by 1, by an 8-bit immediate, or by cl.
func encodeShift(e *encoder, digit int, left, right *check.Operand) {
	size := left.Width
	prefix, wide := sizePrefix(size), size == 8
	switch {
	case right.Kind == VM_OPERAND_IMMEDIATE && right.First == 1:
		e.op(prefix, wide, opcodeFor(0xd0, size), digit, false, left)
	case right.Kind == VM_OPERAND_IMMEDIATE:
		e.op(prefix, wide, opcodeFor(0xc0, size), digit, false, left)
		e.number(right.First, 1)
	default:
		e.op(prefix, wide, opcodeFor(0xd2, size), digit, false, left)
	}
}

// encodeFloatLoad writes fld from memory (by its width) or from st(i).
func encodeFloatLoad(e *encoder, operand *check.Operand) {
	switch {
	case operand.Kind == VM_OPERAND_X87:
		e.bytes(0xd9, 0xc0+byte(operand.Reg))
	case operand.Width == 4:
		e.op(nil, false, []byte{0xd9}, 0, false, operand)
	case operand.Width == 8:
		e.op(nil, false, []byte{0xdd}, 0, false, operand)
	default:
		e.op(nil, false, []byte{0xdb}, 5, false, operand)
	}
}

// encodeFloatStore writes fstp to memory (by its width) or to st(i).
func encodeFloatStore(e *encoder, operand *check.Operand) {
	switch {
	case operand.Kind == VM_OPERAND_X87:
		e.bytes(0xdd, 0xd8+byte(operand.Reg))
	case operand.Width == 4:
		e.op(nil, false, []byte{0xd9}, 3, false, operand)
	case operand.Width == 8:
		e.op(nil, false, []byte{0xdd}, 3, false, operand)
	default:
		e.op(nil, false, []byte{0xdb}, 7, false, operand)
	}
}

// encodeFloatArith writes fadd (digit 0) or fsub (digit 4) with a float32 or float64 memory operand.
func encodeFloatArith(e *encoder, digit int, operand *check.Operand) {
	if operand.Width == 4 {
		e.op(nil, false, []byte{0xd8}, digit, false, operand)
	} else {
		e.op(nil, false, []byte{0xdc}, digit, false, operand)
	}
}
