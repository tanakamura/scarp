// Machine instructions (MIR), operands and their emission helpers.
// Structured machine instructions. Operands retain widths and address forms;
// no assembly spelling or parsed assembly fragments enter the lowerer.
package backend

import (
	"scarpc/check"
)

func vm_reg(reg, width int) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_REG, Reg: reg, Width: width}
}

func vm_xmm(reg int) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_XMM, Reg: reg}
}

func vm_st(index int) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_X87, Reg: index}
}

func vm_imm(value uint64) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_IMMEDIATE, First: value}
}

func vm_mem(base int, displacement int64, width int) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_MEMORY, Reg: base, Displacement: displacement, Width: width}
}

// vm_frame (RBP-relative slot address).
func vm_frame(slot, extra, width int) *check.Operand {
	return vm_mem(VM_REG_RBP, int64(extra)-int64(slot), width)
}

func vm_symbol(name string) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_SYMBOL, Name: name}
}

// vm_got_symbol is a symbol the object does not define, whose address is read from the GOT.
func vm_got_symbol(name string) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_SYMBOL, Name: name, GOT: true}
}

// vm_address puts the address of symbol in register reg: lea of a symbol the object defines, a load from
// the GOT of one it does not.
func vm_address(context *check.VProgram, reg int, symbol *check.Operand) {
	if symbol.Kind == VM_OPERAND_SYMBOL && symbol.GOT {
		vm_emit(context, VM_MOV, vm_reg(reg, 8), vm_rip(symbol))
		return
	}
	vm_emit(context, VM_LEA, vm_reg(reg, 8), vm_rip(symbol))
}

func vm_label(family int, first uint64) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_LABEL, Family: family, First: first}
}

func vm_rip(symbol *check.Operand) *check.Operand {
	return &check.Operand{Kind: VM_OPERAND_RIP, Reference: symbol}
}

func vm_emit(context *check.VProgram, opcode int, left, right *check.Operand) {
	i := check.Instruction{Opcode: opcode, Left: left, Right: right}
	if context.Origin != nil {
		i.Origins = []check.Origin{*context.Origin}
	}
	context.Machine = append(context.Machine, i)
}

func vm_data(context *check.VProgram, label *check.Operand, text string) {
	context.Rodata = append(context.Rodata, check.StringData{Label: label, Bytes: text})
}

const (
	VM_OPERAND_REG       = 1
	VM_OPERAND_XMM       = 2
	VM_OPERAND_IMMEDIATE = 3
	VM_OPERAND_MEMORY    = 4
	VM_OPERAND_SYMBOL    = 5
	VM_OPERAND_LABEL     = 6
	VM_OPERAND_RIP       = 7
	VM_OPERAND_X87       = 8
)

const (
	VM_LABEL_TRAP   = 0
	VM_LABEL_LOCAL  = 1
	VM_LABEL_STRING = 2
	VM_LABEL_CONST  = 3
	VM_LABEL_DATA   = 7
)

const (
	VM_REG_RAX = 0
	VM_REG_RCX = 1
	VM_REG_RDX = 2
	VM_REG_RBX = 3
	VM_REG_RSP = 4
	VM_REG_RBP = 5
	VM_REG_RSI = 6
	VM_REG_RDI = 7
	VM_REG_R8  = 8
	VM_REG_R9  = 9
	VM_REG_R10 = 10
	VM_REG_R11 = 11
	VM_REG_R12 = 12
	VM_REG_R13 = 13
	VM_REG_R14 = 14
	VM_REG_R15 = 15
)

const (
	VM_ADD = iota
	VM_ADDSD
	VM_ADDSS
	VM_ALIGN
	VM_AND
	VM_CALL
	VM_CMP
	VM_CQO
	VM_DIV
	VM_DIVSD
	VM_DIVSS
	VM_FUNCTION_TYPE
	VM_GLOBAL
	VM_IDIV
	VM_IMUL
	VM_JA
	VM_JAE
	VM_JB
	VM_JBE
	VM_JE
	VM_JMP
	VM_JNE
	VM_JNZ
	VM_JP
	VM_JZ
	VM_LABEL
	VM_LEA
	VM_MFENCE
	VM_MOV
	VM_MOVD
	VM_MOVQ
	VM_MOVSX
	VM_MOVSXD
	VM_MOVZX
	VM_MULSD
	VM_MULSS
	VM_NEG
	VM_NOT
	VM_OR
	VM_PUSH
	VM_QUAD
	VM_REP_MOVSB
	VM_REP_STOSB
	VM_RET
	VM_RODATA
	VM_SAR
	VM_SETA
	VM_SETAE
	VM_SETB
	VM_SETBE
	VM_SETE
	VM_SETG
	VM_SETGE
	VM_SETL
	VM_SETLE
	VM_SETNE
	VM_SETNP
	VM_SETP
	VM_SHL
	VM_SHR
	VM_SUB
	VM_SUBSD
	VM_SUBSS
	VM_SYNTAX
	VM_TEST
	VM_TEXT
	VM_UCOMISD
	VM_UCOMISS
	VM_UD2
	VM_XOR
	VM_POP
	VM_FNSTCW
	VM_FLDCW
	VM_FNCLEX
	VM_FLD
	VM_FSTP
	VM_FILD
	VM_FADD
	VM_FRNDINT
	VM_FUCOMIP
	VM_FISTP
	VM_FNSTSW
	VM_FSUB
	VM_JGE
	VM_JL
	VM_JLE
	VM_JG
	VM_FUNCTION_NAME // the source name of a function: a local symbol at its label (Left label, Right name)
)
