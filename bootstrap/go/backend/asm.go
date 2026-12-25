// Assembly text (-S) and the instruction layout shared with the encoder.
// GNU assembler Intel-syntax printing for structured machine instructions.
package backend

import (
	"encoding/binary"
	"math/bits"
	"scarpc/base"
	"scarpc/check"
	"strconv"
)

// asmText: append raw assembly text.
func asmText(out *[]byte, s string) {
	*out = append(*out, s...)
}

// asmNumber: append a decimal value.
func asmNumber(out *[]byte, n uint64) {
	asmText(out, strconv.FormatUint(n, 10))
}

// asmReg: register name for an operand width.
func asmReg(r, w int) string {
	names := [16][4]string{
		{"al", "ax", "eax", "rax"}, {"cl", "cx", "ecx", "rcx"}, {"dl", "dx", "edx", "rdx"}, {"bl", "bx", "ebx", "rbx"},
		{"spl", "sp", "esp", "rsp"}, {"bpl", "bp", "ebp", "rbp"}, {"sil", "si", "esi", "rsi"}, {"dil", "di", "edi", "rdi"},
		{"r8b", "r8w", "r8d", "r8"}, {"r9b", "r9w", "r9d", "r9"}, {"r10b", "r10w", "r10d", "r10"}, {"r11b", "r11w", "r11d", "r11"},
		{"r12b", "r12w", "r12d", "r12"}, {"r13b", "r13w", "r13d", "r13"}, {"r14b", "r14w", "r14d", "r14"}, {"r15b", "r15w", "r15d", "r15"},
	}
	column := 3
	switch w {
	case 1:
		column = 0
	case 2:
		column = 1
	case 4:
		column = 2
	}
	return names[r][column]
}

// asmOpcode: mnemonic for an MIR opcode ("ud2" if unknown).
func asmOpcode(op int) string {
	switch op {
	case VM_JLE:
		return "jle"
	case VM_JG:
		return "jg"
	case VM_FNSTCW:
		return "fnstcw"
	case VM_FLDCW:
		return "fldcw"
	case VM_FNCLEX:
		return "fnclex"
	case VM_FLD:
		return "fld"
	case VM_FSTP:
		return "fstp"
	case VM_FILD:
		return "fild"
	case VM_FADD:
		return "fadd"
	case VM_FRNDINT:
		return "frndint"
	case VM_FUCOMIP:
		return "fucomip"
	case VM_FISTP:
		return "fistp"
	case VM_FNSTSW:
		return "fnstsw"
	case VM_FSUB:
		return "fsub"
	case VM_JGE:
		return "jge"
	case VM_JL:
		return "jl"
	case VM_POP:
		return "pop"
	case VM_ADD:
		return "add"
	case VM_ADDSD:
		return "addsd"
	case VM_ADDSS:
		return "addss"
	case VM_ALIGN:
		return "align"
	case VM_AND:
		return "and"
	case VM_CALL:
		return "call"
	case VM_CMP:
		return "cmp"
	case VM_CQO:
		return "cqo"
	case VM_MFENCE:
		return "mfence"
	case VM_DIV:
		return "div"
	case VM_DIVSD:
		return "divsd"
	case VM_DIVSS:
		return "divss"
	case VM_FUNCTION_TYPE:
		return "function type"
	case VM_FUNCTION_NAME:
		return "function name"
	case VM_GLOBAL:
		return "global"
	case VM_IDIV:
		return "idiv"
	case VM_IMUL:
		return "imul"
	case VM_JA:
		return "ja"
	case VM_JAE:
		return "jae"
	case VM_JB:
		return "jb"
	case VM_JBE:
		return "jbe"
	case VM_JE:
		return "je"
	case VM_JMP:
		return "jmp"
	case VM_JNE:
		return "jne"
	case VM_JNZ:
		return "jnz"
	case VM_JP:
		return "jp"
	case VM_JZ:
		return "jz"
	case VM_LABEL:
		return "label"
	case VM_LEA:
		return "lea"
	case VM_MOV:
		return "mov"
	case VM_MOVD:
		return "movd"
	case VM_MOVQ:
		return "movq"
	case VM_MOVSX:
		return "movsx"
	case VM_MOVSXD:
		return "movsxd"
	case VM_MOVZX:
		return "movzx"
	case VM_MULSD:
		return "mulsd"
	case VM_MULSS:
		return "mulss"
	case VM_NEG:
		return "neg"
	case VM_NOT:
		return "not"
	case VM_OR:
		return "or"
	case VM_PUSH:
		return "push"
	case VM_QUAD:
		return "quad"
	case VM_REP_MOVSB:
		return "rep movsb"
	case VM_REP_STOSB:
		return "rep stosb"
	case VM_RET:
		return "ret"
	case VM_RODATA:
		return "rodata"
	case VM_SAR:
		return "sar"
	case VM_SETA:
		return "seta"
	case VM_SETAE:
		return "setae"
	case VM_SETB:
		return "setb"
	case VM_SETBE:
		return "setbe"
	case VM_SETE:
		return "sete"
	case VM_SETG:
		return "setg"
	case VM_SETGE:
		return "setge"
	case VM_SETL:
		return "setl"
	case VM_SETLE:
		return "setle"
	case VM_SETNE:
		return "setne"
	case VM_SETNP:
		return "setnp"
	case VM_SETP:
		return "setp"
	case VM_SHL:
		return "shl"
	case VM_SHR:
		return "shr"
	case VM_SUB:
		return "sub"
	case VM_SUBSD:
		return "subsd"
	case VM_SUBSS:
		return "subss"
	case VM_SYNTAX:
		return "syntax"
	case VM_TEST:
		return "test"
	case VM_TEXT:
		return "text"
	case VM_UCOMISD:
		return "ucomisd"
	case VM_UCOMISS:
		return "ucomiss"
	case VM_UD2:
		return "ud2"
	case VM_XOR:
		return "xor"
	}
	return "ud2"
}

func asmOperand(out *[]byte, o *check.Operand) {
	switch o.Kind {
	case VM_OPERAND_REG:
		asmText(out, asmReg(o.Reg, o.Width))
	case VM_OPERAND_XMM:
		asmText(out, "xmm")
		asmNumber(out, uint64(o.Reg))
	case VM_OPERAND_X87:
		asmText(out, "st")
		if o.Reg != 0 {
			asmText(out, "(")
			asmNumber(out, uint64(o.Reg))
			asmText(out, ")")
		}
	case VM_OPERAND_IMMEDIATE:
		asmNumber(out, o.First)
	case VM_OPERAND_MEMORY:
		switch o.Width {
		case 1:
			asmText(out, "BYTE PTR ")
		case 2:
			asmText(out, "WORD PTR ")
		case 4:
			asmText(out, "DWORD PTR ")
		case 8:
			asmText(out, "QWORD PTR ")
		default:
			asmText(out, "")
		}
		asmText(out, "[")
		asmText(out, asmReg(o.Reg, 8))
		if o.Displacement < 0 {
			asmText(out, "-")
			asmNumber(out, uint64(-o.Displacement))
		} else if o.Displacement > 0 {
			asmText(out, "+")
			asmNumber(out, uint64(o.Displacement))
		}
		asmText(out, "]")
	case VM_OPERAND_SYMBOL:
		asmText(out, o.Name)
	case VM_OPERAND_LABEL:
		switch o.Family {
		case VM_LABEL_TRAP:
			asmText(out, ".Lscarp_trap_")
		case VM_LABEL_LOCAL:
			asmText(out, ".Lscarp_label_")
		case VM_LABEL_STRING:
			asmText(out, ".Lscarp_string_")
		case VM_LABEL_CONST:
			asmText(out, ".Lscarp_const_")
		case VM_LABEL_DATA:
			asmText(out, ".Lscarp_data_")
		default:
			panic("unknown label family")
		}
		asmNumber(out, o.First)
	case VM_OPERAND_RIP:
		asmText(out, "[rip+")
		asmOperand(out, o.Reference)
		if o.Reference.Kind == VM_OPERAND_SYMBOL && o.Reference.GOT {
			asmText(out, "@GOTPCREL")
		}
		asmText(out, "]")
	default:
		panic("unreachable operand kind")
	}
}

// asmDirective writes a directive line: its prefix followed by the operands.
func asmDirective(out *[]byte, prefix string, i check.Instruction) {
	asmText(out, prefix)
	if i.Left != nil {
		asmOperand(out, i.Left)
	}
	if i.Right != nil {
		asmText(out, ", ")
		asmOperand(out, i.Right)
	}
	asmText(out, "\n")
}

// textLine is one MIR line placed in .text: the offset it starts at, the encoding of an
// instruction, and the NOP bytes that pad the offset up to the .p2align that follows it.
type textLine struct {
	Offset  int
	Encoded *encoder
	padding []byte
	Relocs  []relocation
}

// image is the placed program: the bytes and labels of .text, .rodata and .data, the size and
// labels of .bss, and the alignment of each section. The assembly text and the object are both
// written from it, so each byte is computed once.
type Image struct {
	Lines        []textLine
	labels       map[string]int // offsets of the labels of .text
	textAlign    int
	rodata       []byte
	rodataLabels map[string]int // offsets of the labels of .rodata
	rodataAlign  int
	data         dataSection
	bss          dataSection
}

// dataSection is .data or .bss: the defined V in program order, each at its alignment. .bss
// has no bytes, only its size.
type dataSection struct {
	bytes  []byte
	size   int
	labels map[string]int
	align  int
	items  []check.GlobalData
}

// place lays out the machine instructions, the .rodata data and the defined V of a program.
func place(machine []check.Instruction, rodata []check.StringData, data []check.GlobalData) *Image {
	img := &Image{}
	img.Lines, img.labels, img.textAlign = layoutText(machine, definedSymbols(machine))
	img.rodata, img.rodataLabels, img.rodataAlign = layoutRodata(machine, rodata)
	img.data = dataSection{labels: map[string]int{}, align: 1}
	img.bss = dataSection{labels: map[string]int{}, align: 1}
	for _, d := range data {
		section := &img.data
		if d.Bytes == nil {
			section = &img.bss
		}
		section.size = base.AlignTo(section.size, d.Align)
		section.labels[operandText(d.Label)] = section.size
		section.align = max(section.align, d.Align)
		section.items = append(section.items, d)
		section.size += d.Size
		if d.Bytes != nil {
			section.bytes = append(section.bytes, make([]byte, section.size-d.Size-len(section.bytes))...)
			section.bytes = append(section.bytes, d.Bytes...)
		}
	}
	return img
}

// textBytes is the content of .text: each instruction's bytes, and the NOP padding before each alignment.
func (img *Image) TextBytes() []byte {
	var out []byte
	for _, line := range img.Lines {
		out = append(out, line.padding...)
		if line.Encoded != nil {
			out = append(out, line.Encoded.code...)
		}
	}
	return out
}

// layoutRodata places .rodata: the items of the section in machine order (alignments as zero bytes,
// labels, and .quad constants), then the string data, which vm_print writes after them.
func layoutRodata(machine []check.Instruction, rodata []check.StringData) ([]byte, map[string]int, int) {
	var out []byte
	labels := map[string]int{}
	align := 1
	inRodata := false
	for _, i := range machine {
		switch i.Opcode {
		case VM_RODATA:
			inRodata = true
		case VM_LABEL:
			if inRodata {
				labels[operandText(i.Left)] = len(out)
			}
		case VM_ALIGN:
			if inRodata {
				n := 1 << i.Left.First
				out = append(out, make([]byte, (n-len(out)%n)%n)...)
				align = max(align, n)
			}
		case VM_QUAD:
			if inRodata {
				out = binary.LittleEndian.AppendUint64(out, i.Left.First)
			}
		}
	}
	for _, d := range rodata {
		labels[operandText(d.Label)] = len(out)
		out = append(out, d.Bytes...)
	}
	return out, labels, align
}

// nopForms holds one NOP instruction of each length from 1 to 9 bytes.
var nopForms = [10][]byte{
	nil,
	{0x90},
	{0x66, 0x90},
	{0x0f, 0x1f, 0x00},
	{0x0f, 0x1f, 0x40, 0x00},
	{0x0f, 0x1f, 0x44, 0x00, 0x00},
	{0x66, 0x0f, 0x1f, 0x44, 0x00, 0x00},
	{0x0f, 0x1f, 0x80, 0x00, 0x00, 0x00, 0x00},
	{0x0f, 0x1f, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00},
	{0x66, 0x0f, 0x1f, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00},
}

// nopBytes returns n bytes of NOP instructions, as the longest forms first.
func nopBytes(n int) []byte {
	var out []byte
	for n > 0 {
		size := n
		if size > 9 {
			size = 9
		}
		out = append(out, nopForms[size]...)
		n -= size
	}
	return out
}

// layoutText places the lines of .text. Instruction lengths do not depend on distances (branches
// and RIP-relative fields are always 4 bytes), so one walk fixes every offset, label and padding.
// It returns the placed lines, the offset of each label of .text, and the alignment of .text.
func layoutText(machine []check.Instruction, defined map[string]bool) ([]textLine, map[string]int, int) {
	lines := make([]textLine, len(machine))
	labels := map[string]int{}
	align := 1
	offset, inText := 0, true
	for index, i := range machine {
		switch i.Opcode {
		case VM_SYNTAX, VM_GLOBAL, VM_FUNCTION_TYPE, VM_FUNCTION_NAME:
		case VM_QUAD:
			// Constants are data after .rodata; they never take part in the layout of .text.
		case VM_TEXT:
			inText = true
		case VM_RODATA:
			inText = false
		case VM_LABEL:
			if inText {
				labels[operandText(i.Left)] = offset
			}
		case VM_ALIGN:
			if inText {
				n := 1 << i.Left.First
				pad := (n - offset%n) % n
				lines[index] = textLine{padding: nopBytes(pad)}
				offset += pad
				align = max(align, n)
			}
		default:
			if !inText {
				panic("instruction outside .text")
			}
			encoded := encodeInstruction(i, defined)
			lines[index] = textLine{Offset: offset, Encoded: encoded}
			offset += len(encoded.code)
		}
	}
	for index := range lines {
		if lines[index].Encoded != nil {
			lines[index].Relocs = lines[index].Encoded.resolve(lines[index].Offset, labels)
		}
	}
	return lines, labels, align
}

// asmInstruction writes one instruction line: the machine encoding, then the Intel spelling as a comment.
func asmInstruction(out *[]byte, i check.Instruction, line textLine) {
	var spelling []byte
	asmText(&spelling, asmOpcode(i.Opcode))
	if i.Left != nil {
		asmText(&spelling, " ")
		asmOperand(&spelling, i.Left)
	}
	if i.Right != nil {
		asmText(&spelling, ", ")
		asmOperand(&spelling, i.Right)
	}
	asmText(out, "  "+line.Encoded.render(line.Relocs)+" # ")
	*out = append(*out, spelling...)
	asmText(out, "\n")
}

// vm_print: MIR to GNU assembler text. The compiler lays out .text itself:
// the bytes of each instruction, the distances to labels of .text, and the padding before .p2align.
func vm_print(p *check.VProgram) {
	out := &p.Assembly
	img := place(p.Machine, p.Rodata, p.Data)
	lines := img.Lines
	for index, i := range p.Machine {
		switch i.Opcode {
		case VM_SYNTAX:
			asmText(out, ".intel_syntax noprefix\n")
		case VM_TEXT:
			asmText(out, ".text\n")
		case VM_RODATA:
			asmText(out, ".section .rodata\n")
		case VM_LABEL:
			asmOperand(out, i.Left)
			asmText(out, ":\n")
		case VM_FUNCTION_NAME:
			asmText(out, ".set \""+i.Right.Name+"\", ")
			asmOperand(out, i.Left)
			asmText(out, "\n.type \""+i.Right.Name+"\",@function\n")
		case VM_FUNCTION_TYPE:
			asmText(out, ".type ")
			asmOperand(out, i.Left)
			asmText(out, ",@function\n")
		case VM_ALIGN:
			if len(lines[index].padding) > 0 {
				asmText(out, "  "+byteStatement(lines[index].padding)+" # padding\n")
			}
			asmDirective(out, ".p2align ", i)
		case VM_GLOBAL:
			asmDirective(out, ".globl ", i)
		case VM_QUAD:
			asmDirective(out, "  .quad ", i)
		default:
			asmInstruction(out, i, lines[index])
		}
	}
	for _, d := range p.Rodata {
		asmOperand(out, d.Label)
		asmText(out, ":\n")
		if len(d.Bytes) > 0 {
			asmText(out, "  .byte ")
			for index := 0; index < len(d.Bytes); index++ {
				if index > 0 {
					asmText(out, ",")
				}
				asmNumber(out, uint64(d.Bytes[index]))
			}
			asmText(out, "\n")
		}
	}
	asmData(out, ".data\n", img.data)
	asmData(out, ".bss\n", img.bss)
	asmText(out, ".section .note.GNU-stack,\"\",@progbits\n")
}

// asmData writes .data or .bss: per defined V, its alignment, .globl, .type and .size when
// exported, its label, and its bytes or its size in zeros.
func asmData(out *[]byte, header string, section dataSection) {
	if len(section.items) == 0 {
		return
	}
	asmText(out, header)
	for _, d := range section.items {
		if d.Align > 1 {
			asmText(out, ".p2align ")
			asmNumber(out, uint64(bits.TrailingZeros(uint(d.Align))))
			asmText(out, "\n")
		}
		if d.Global {
			asmText(out, ".globl ")
			asmOperand(out, d.Label)
			asmText(out, "\n.type ")
			asmOperand(out, d.Label)
			asmText(out, ",@object\n.size ")
			asmOperand(out, d.Label)
			asmText(out, ", ")
			asmNumber(out, uint64(d.Size))
			asmText(out, "\n")
		}
		asmOperand(out, d.Label)
		asmText(out, ":\n")
		if d.Bytes == nil {
			asmText(out, "  .zero ")
			asmNumber(out, uint64(d.Size))
		} else {
			asmText(out, "  .byte ")
			for index, b := range d.Bytes {
				if index > 0 {
					asmText(out, ",")
				}
				asmNumber(out, uint64(b))
			}
		}
		asmText(out, "\n")
	}
}
