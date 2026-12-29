// Code generation: checked Nodes to MIR.
// Checked AST to structured x86 MIR. Scalars are canonical in RAX; aggregate
// values occupy their node slots. Evaluation and snapshots preserve source order.
package backend

import (
	"encoding/binary"
	"scarpc/check"
	"scarpc/syntax"
)

// vas: load the address of a frame slot.
func vas(context *check.VProgram, reg int, slot int) {
	vm_emit(context, VM_LEA, vm_reg(reg, 8), vm_frame(slot, 0, 0))
}

// varax: load a node's slot into RAX.
func varax(context *check.VProgram, node *check.Node) {
	vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_frame(node.Slot, 0, 8))
}

// vastore: store RAX into a node's slot.
func vastore(context *check.VProgram, node *check.Node) {
	vm_emit(context, VM_MOV, vm_frame(node.Slot, 0, 8), vm_reg(VM_REG_RAX, 8))
}

// vacopy: copy exactly the object extent.
// Copy exactly the object extent, including objects beside guard pages.
func vacopy(context *check.VProgram, size int) {
	if size > 64 {
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(uint64(size)))
		vm_emit(context, VM_REP_MOVSB, nil, nil)
		return
	}
	copied := 0
	for copied < size {
		remaining := size - copied
		width := 8
		if remaining < 8 {
			width = 4
		}
		if remaining < 4 {
			width = 2
		}
		if remaining < 2 {
			width = 1
		}
		vm_emit(context, VM_MOV, vm_reg(VM_REG_R10, width), vm_mem(VM_REG_RSI, int64(copied), width))
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RDI, int64(copied), width), vm_reg(VM_REG_R10, width))
		copied = copied + width
	}
}

// vazero: zero the destination extent.
func vazero(context *check.VProgram, size int) {
	vm_emit(context, VM_XOR, vm_reg(VM_REG_RAX, 4), vm_reg(VM_REG_RAX, 4))
	if size > 64 {
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(uint64(size)))
		vm_emit(context, VM_REP_STOSB, nil, nil)
		return
	}
	cleared := 0
	for cleared < size {
		remaining := size - cleared
		width := 8
		if remaining < 8 {
			width = 4
		}
		if remaining < 4 {
			width = 2
		}
		if remaining < 2 {
			width = 1
		}
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RDI, int64(cleared), width), vm_reg(VM_REG_RAX, width))
		cleared = cleared + width
	}
}

// vacanon: canonicalize RAX for a scalar kind.
func vacanon(context *check.VProgram, qualifiedTy *check.Type) {
	ty := check.Unqualified(qualifiedTy)
	kind := ty.Kind
	if kind == check.TYPE_I8 {
		vm_emit(context, VM_MOVSX, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 1))
	}
	if kind == check.TYPE_BOOL || kind == check.TYPE_U8 {
		vm_emit(context, VM_MOVZX, vm_reg(VM_REG_RAX, 4), vm_reg(VM_REG_RAX, 1))
	}
	if kind == check.TYPE_I16 {
		vm_emit(context, VM_MOVSX, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 2))
	}
	if kind == check.TYPE_U16 {
		vm_emit(context, VM_MOVZX, vm_reg(VM_REG_RAX, 4), vm_reg(VM_REG_RAX, 2))
	}
	if kind == check.TYPE_I32 {
		vm_emit(context, VM_MOVSXD, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 4))
	}
	if kind == check.TYPE_U32 {
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 4), vm_reg(VM_REG_RAX, 4))
	}
}

func va_value_source_type(qualifiedTy *check.Type) *check.Type {
	ty := check.Unqualified(qualifiedTy)
	if ty.Kind == check.TYPE_VIEW {
		return ty.Target
	}
	return ty
}

// valabel: allocate a fresh label id.
func valabel(context *check.VProgram) int {
	result := context.NextLabel
	context.NextLabel = result + 1
	return result
}

// valdef: define a local label.
func valdef(context *check.VProgram, id int) {
	vm_emit(context, VM_LABEL, vm_label(VM_LABEL_LOCAL, uint64(id)), nil)
}

// vajump: jump to a local label.
func vajump(context *check.VProgram, instruction int, id int) {
	vm_emit(context, instruction, vm_label(VM_LABEL_LOCAL, uint64(id)), nil)
}

// vatrap branches with opcode to a trap of the current check's own, placed after the
// function's body, so the trapping pc names the check.
func vatrap(context *check.VProgram, opcode int) {
	context.NextTrap++
	label := vm_label(VM_LABEL_TRAP, uint64(context.NextTrap))
	origin := check.Origin{Role: ORIGIN_CHECK}
	if context.Origin != nil {
		origin = *context.Origin
		origin.Role = ORIGIN_CHECK
	}
	restore := vorigin(context, origin)
	vm_emit(context, opcode, label, nil)
	restore()
	origin.Role = ORIGIN_TRAP
	context.Traps = append(context.Traps, check.Trap{Label: label, Origin: origin})
}

// vatraps places the traps of the current function's checks.
func vatraps(context *check.VProgram) {
	for _, trap := range context.Traps {
		restore := vorigin(context, trap.Origin)
		vm_emit(context, VM_LABEL, trap.Label, nil)
		vm_emit(context, VM_UD2, nil, nil)
		restore()
	}
	context.Traps = nil
}

// vapreg: SysV integer argument register by index.
func vapreg(index int) int {
	if index == 1 {
		return VM_REG_RDI
	}
	if index == 2 {
		return VM_REG_RSI
	}
	if index == 3 {
		return VM_REG_RDX
	}
	if index == 4 {
		return VM_REG_RCX
	}
	if index == 5 {
		return VM_REG_R8
	}
	return VM_REG_R9
}

// SPEC-aggregate-fields, SPEC-aggregate-aref, SPEC-memory-validity: select addresses; bounds checks are required for arrays/slices, invalid pointer use remains UB.
func vaplace(context *check.VProgram, node *check.Node) {
	defer vnode(context, node)()
	kind := node.Kind
	if kind == check.NODE_LOCAL {
		local := node.Local
		vas(context, VM_REG_RAX, local.Slot)
		return
	}
	if kind == check.NODE_GLOBAL {
		vm_address(context, VM_REG_RAX, vaglobal_label(node.Global))
		return
	}
	if kind == check.NODE_DEREF {
		vaoperation_operand(context, node.Value)
		return
	}
	if kind == check.NODE_FIELD {
		vaexpr(context, node.Base)
		field := node.Field
		vm_emit(context, VM_ADD, vm_reg(VM_REG_RAX, 8), vm_imm(uint64(field.Offset)))
		return
	}
	if kind == check.NODE_AREF {
		indexed := node.Base
		container := check.Unqualified(node.ContainerType)
		containerKind := container.Kind
		if containerKind == check.TYPE_PTR {
			vaexpr(context, indexed)
		} else {
			va_data_address(context, indexed)
		}
		vastore(context, node)
		vaoperation_operand(context, node.Index)
		if node.Bounds == check.TYPE_ARRAY {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(uint64(container.FieldCount)))
			vm_emit(context, VM_CMP, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
			vatrap(context, VM_JAE)
		}
		if node.Bounds == check.TYPE_SLICE {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_frame(node.Slot, 0, 8))
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_mem(VM_REG_RCX, 0, 8))
			vm_emit(context, VM_CMP, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
			vatrap(context, VM_JAE)
		}
		resultType := check.Unqualified(node.Type)
		resultLayoutType := check.Unqualified(resultType)
		if resultType.Kind == check.TYPE_STORAGE {
			resultLayoutType = resultType.Target
		}
		resultLayout := check.Unqualified(resultLayoutType)
		vm_emit(context, VM_IMUL, vm_reg(VM_REG_RAX, 8), vm_imm(uint64(resultLayout.Size)))
		if node.Bounds == check.TYPE_SLICE {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RDX, 8), vm_frame(node.Slot, 0, 8))
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RDX, 8), vm_mem(VM_REG_RDX, 8, 8))
			vm_emit(context, VM_ADD, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RDX, 8))
		} else {
			vm_emit(context, VM_ADD, vm_reg(VM_REG_RAX, 8), vm_frame(node.Slot, 0, 8))
		}
		return
	}
	if kind == check.NODE_AUTOVIEW {
		panic("unsupported wrapper place")
	}
	if kind == check.NODE_ADDRESS {
		panic("unsupported address place")
	}
	if kind == check.NODE_SUPPRESS_VIEW {
		panic("unsupported suppressed place")
	}
	panic("unsupported place")
}

// Controlled conversions use x87 at both float widths, restoring the caller's
// control word on every normal exit. Integer range checks precede canonicalization.
// SPEC-float-conversions, SPEC-float-rounding, SPEC-float-nan: capture the post-operand mode, round once, and trap invalid integer conversions.
func vaconvert(context *check.VProgram, node *check.Node) {
	value := node.Value
	sourceType := check.Unqualified(va_value_source_type(value.Type))
	target := check.Unqualified(node.Type)
	src := sourceType.Kind
	dst := target.Kind
	fromFloat := src == 10 || src == 19
	toFloat := dst == 10 || dst == 19
	vaoperation_operand(context, value)
	if !fromFloat && !toFloat {
		vacanon(context, target)
		return
	}
	vm_emit(context, VM_SUB, vm_reg(VM_REG_RSP, 8), vm_imm(32))
	vm_emit(context, VM_MOV, vm_mem(VM_REG_RSP, 8, 8), vm_reg(VM_REG_RAX, 8))
	vm_emit(context, VM_FNSTCW, vm_mem(VM_REG_RSP, 0, 2), nil)
	vm_emit(context, VM_MOVZX, vm_reg(VM_REG_RAX, 4), vm_mem(VM_REG_RSP, 0, 2))
	vm_emit(context, VM_OR, vm_reg(VM_REG_RAX, 4), vm_imm(63))
	mode := node.Flags
	if mode != 0 {
		rc := 0
		if mode == 2 {
			rc = 3
		}
		if mode == 3 {
			rc = 1
		}
		if mode == 4 {
			rc = 2
		}
		vm_emit(context, VM_AND, vm_reg(VM_REG_RAX, 4), vm_imm(4294964223))
		vm_emit(context, VM_OR, vm_reg(VM_REG_RAX, 4), vm_imm(uint64(rc)<<10))
	}
	vm_emit(context, VM_MOV, vm_mem(VM_REG_RSP, 4, 2), vm_reg(VM_REG_RAX, 2))
	vm_emit(context, VM_FLDCW, vm_mem(VM_REG_RSP, 4, 2), nil)
	vm_emit(context, VM_FNCLEX, nil, nil)
	vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_mem(VM_REG_RSP, 8, 8))
	inputWidth := 8
	if src == 19 {
		inputWidth = 4
	}
	outputWidth := 8
	if dst == 19 {
		outputWidth = 4
	}
	if fromFloat && toFloat {
		vm_emit(context, VM_FLD, vm_mem(VM_REG_RSP, 8, inputWidth), nil)
		vm_emit(context, VM_FSTP, vm_mem(VM_REG_RSP, 8, outputWidth), nil)
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, outputWidth), vm_mem(VM_REG_RSP, 8, outputWidth))
	} else {
		if !fromFloat && toFloat {
			if src == 9 {
				positive := valabel(context)
				ready := valabel(context)
				vm_emit(context, VM_TEST, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 8))
				vajump(context, VM_JGE, positive)
				vm_emit(context, VM_FILD, vm_mem(VM_REG_RSP, 8, 8), nil)
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(4895412794951729152))
				vm_emit(context, VM_MOV, vm_mem(VM_REG_RSP, 16, 8), vm_reg(VM_REG_RCX, 8))
				vm_emit(context, VM_FADD, vm_mem(VM_REG_RSP, 16, 8), nil)
				vajump(context, VM_JMP, ready)
				valdef(context, positive)
				vm_emit(context, VM_FILD, vm_mem(VM_REG_RSP, 8, 8), nil)
				valdef(context, ready)
			} else {
				vm_emit(context, VM_FILD, vm_mem(VM_REG_RSP, 8, 8), nil)
			}
			vm_emit(context, VM_FSTP, vm_mem(VM_REG_RSP, 8, outputWidth), nil)
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, outputWidth), vm_mem(VM_REG_RSP, 8, outputWidth))
		} else {
			invalid := valabel(context)
			finish := valabel(context)
			if dst == 9 {
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(4890909195324358656))
				vm_emit(context, VM_MOV, vm_mem(VM_REG_RSP, 16, 8), vm_reg(VM_REG_RCX, 8))
				vm_emit(context, VM_FLD, vm_mem(VM_REG_RSP, 8, inputWidth), nil)
				vm_emit(context, VM_FRNDINT, nil, nil)
				vm_emit(context, VM_FLD, vm_mem(VM_REG_RSP, 16, 8), nil)
				vm_emit(context, VM_FUCOMIP, vm_st(0), vm_st(1))
				vajump(context, VM_JP, invalid)
				high := valabel(context)
				vajump(context, VM_JBE, high)
				vm_emit(context, VM_FISTP, vm_mem(VM_REG_RSP, 8, 8), nil)
				vm_emit(context, VM_FNSTSW, vm_reg(VM_REG_RAX, 2), nil)
				vm_emit(context, VM_AND, vm_reg(VM_REG_RAX, 4), vm_imm(1))
				vajump(context, VM_JNE, invalid)
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_mem(VM_REG_RSP, 8, 8))
				vm_emit(context, VM_TEST, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 8))
				vajump(context, VM_JL, invalid)
				vajump(context, VM_JMP, finish)
				valdef(context, high)
				vm_emit(context, VM_FSUB, vm_mem(VM_REG_RSP, 16, 8), nil)
				vm_emit(context, VM_FISTP, vm_mem(VM_REG_RSP, 8, 8), nil)
				vm_emit(context, VM_FNSTSW, vm_reg(VM_REG_RAX, 2), nil)
				vm_emit(context, VM_AND, vm_reg(VM_REG_RAX, 4), vm_imm(1))
				vajump(context, VM_JNE, invalid)
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_mem(VM_REG_RSP, 8, 8))
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(9223372036854775808))
				vm_emit(context, VM_OR, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
				vajump(context, VM_JMP, finish)
			} else {
				vm_emit(context, VM_FLD, vm_mem(VM_REG_RSP, 8, inputWidth), nil)
				vm_emit(context, VM_FISTP, vm_mem(VM_REG_RSP, 8, 8), nil)
				vm_emit(context, VM_FNSTSW, vm_reg(VM_REG_RAX, 2), nil)
				vm_emit(context, VM_AND, vm_reg(VM_REG_RAX, 4), vm_imm(1))
				vajump(context, VM_JNE, invalid)
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_mem(VM_REG_RSP, 8, 8))
				if dst != 8 {
					vm_emit(context, VM_MOV, vm_mem(VM_REG_RSP, 16, 8), vm_reg(VM_REG_RAX, 8))
					vacanon(context, target)
					vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_mem(VM_REG_RSP, 16, 8))
					vm_emit(context, VM_CMP, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
					vajump(context, VM_JNE, invalid)
				}
				vajump(context, VM_JMP, finish)
			}
			valdef(context, invalid)
			vm_emit(context, VM_UD2, nil, nil)
			valdef(context, finish)
		}
	}
	vm_emit(context, VM_FNCLEX, nil, nil)
	vm_emit(context, VM_FLDCW, vm_mem(VM_REG_RSP, 0, 2), nil)
	vm_emit(context, VM_ADD, vm_reg(VM_REG_RSP, 8), vm_imm(32))
}

// Simple right operands avoid spills. Evaluation which moves RSP or may return
// twice uses stable frame snapshots; other nested evaluations use push/pop.
// SPEC-expression-evaluation: observe the left operand before evaluating the right operand.
func vaoperands(context *check.VProgram, owner, left, right *check.Node) {
	vaoperation_operand(context, left)
	function := context.CurrentFunction
	if function.PersistentStaging != 0 {
		vastore(context, owner)
		vaoperation_operand(context, right)
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_reg(VM_REG_RAX, 8))
		varax(context, owner)
		return
	}
	simple := right
	if right.Kind == check.NODE_AUTOVIEW {
		check.Vfate(context, right, check.FATE_VIEW)
		simple = right.Value
	}
	rhs := simple
	if rhs.Kind == check.NODE_LITERAL {
		defer vnode(context, rhs)()
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(rhs.Bits))
		return
	}
	if rhs.Kind == check.NODE_LOCAL {
		local := rhs.Local
		localType := check.Unqualified(local.Typ)
		if localType.Kind != check.TYPE_STORAGE {
			defer vnode(context, rhs)()
			width := localType.Size
			opcode := VM_MOV
			destinationWidth := 8
			if width == 4 {
				destinationWidth = 4
				if check.Signedp(localType.Kind) {
					opcode = VM_MOVSXD
					destinationWidth = 8
				}
			}
			if width < 4 {
				opcode = VM_MOVZX
				destinationWidth = 4
				if check.Signedp(localType.Kind) {
					opcode = VM_MOVSX
					destinationWidth = 8
				}
			}
			vm_emit(context, opcode, vm_reg(VM_REG_RCX, destinationWidth), vm_frame(local.Slot, 0, width))
			return
		}
	}
	vm_emit(context, VM_PUSH, vm_reg(VM_REG_RAX, 8), nil)
	context.TransientDepth = context.TransientDepth + 8
	vaoperation_operand(context, right)
	vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_reg(VM_REG_RAX, 8))
	vm_emit(context, VM_POP, vm_reg(VM_REG_RAX, 8), nil)
	context.TransientDepth = context.TransientDepth - 8
}

// SPEC-expression-integers, SPEC-float-operators, SPEC-float-nan, SPEC-expression-failures: width-specific arithmetic, IEEE behavior and mandatory traps.
func vaoperation(context *check.VProgram, node *check.Node) {
	op := node.Operator
	left := node.Left
	right := node.Right
	if op >= 18 {
		vaoperation_operand(context, left)
	}
	if op >= 18 {
		if op == 20 {
			vm_emit(context, VM_XOR, vm_reg(VM_REG_RAX, 4), vm_imm(1))
			return
		}
		done := valabel(context)
		vm_emit(context, VM_TEST, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 8))
		if op == 18 {
			vajump(context, VM_JZ, done)
		} else {
			vajump(context, VM_JNZ, done)
		}
		vaoperation_operand(context, right)
		valdef(context, done)
		return
	}
	if right != nil {
		vaoperands(context, node, left, right)
	} else {
		vaoperation_operand(context, left)
	}
	ty := check.Unqualified(node.OperandType)
	kind := ty.Kind
	if kind == check.TYPE_F32 {
		if op == 10 {
			vm_emit(context, VM_XOR, vm_reg(VM_REG_RAX, 4), vm_imm(2147483648))
			return
		}
		vm_emit(context, VM_MOVD, vm_xmm(0), vm_reg(VM_REG_RAX, 4))
		vm_emit(context, VM_MOVD, vm_xmm(1), vm_reg(VM_REG_RCX, 4))
		if op < 4 {
			singleInstruction := VM_ADDSS
			if op == 1 {
				singleInstruction = VM_SUBSS
			}
			if op == 2 {
				singleInstruction = VM_MULSS
			}
			if op == 3 {
				singleInstruction = VM_DIVSS
			}
			vm_emit(context, singleInstruction, vm_xmm(0), vm_xmm(1))
			vm_emit(context, VM_MOVD, vm_reg(VM_REG_RAX, 4), vm_xmm(0))
			return
		}
		vm_emit(context, VM_UCOMISS, vm_xmm(0), vm_xmm(1))
		singleCondition := VM_SETE
		if op == 13 {
			singleCondition = VM_SETNE
		}
		if op == 14 {
			singleCondition = VM_SETB
		}
		if op == 15 {
			singleCondition = VM_SETBE
		}
		if op == 16 {
			singleCondition = VM_SETA
		}
		if op == 17 {
			singleCondition = VM_SETAE
		}
		vm_emit(context, singleCondition, vm_reg(VM_REG_RAX, 1), nil)
		if op == 13 {
			vm_emit(context, VM_SETP, vm_reg(VM_REG_RCX, 1), nil)
			vm_emit(context, VM_OR, vm_reg(VM_REG_RAX, 1), vm_reg(VM_REG_RCX, 1))
		} else {
			vm_emit(context, VM_SETNP, vm_reg(VM_REG_RCX, 1), nil)
			vm_emit(context, VM_AND, vm_reg(VM_REG_RAX, 1), vm_reg(VM_REG_RCX, 1))
		}
		vm_emit(context, VM_MOVZX, vm_reg(VM_REG_RAX, 4), vm_reg(VM_REG_RAX, 1))
		return
	}
	if kind == check.TYPE_F64 {
		if op == 10 {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_imm(9223372036854775808))
			vm_emit(context, VM_XOR, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
			return
		}
		vm_emit(context, VM_MOVQ, vm_xmm(0), vm_reg(VM_REG_RAX, 8))
		vm_emit(context, VM_MOVQ, vm_xmm(1), vm_reg(VM_REG_RCX, 8))
		if op < 4 {
			instruction := VM_ADDSD
			if op == 1 {
				instruction = VM_SUBSD
			}
			if op == 2 {
				instruction = VM_MULSD
			}
			if op == 3 {
				instruction = VM_DIVSD
			}
			vm_emit(context, instruction, vm_xmm(0), vm_xmm(1))
			vm_emit(context, VM_MOVQ, vm_reg(VM_REG_RAX, 8), vm_xmm(0))
			return
		}
		vm_emit(context, VM_UCOMISD, vm_xmm(0), vm_xmm(1))
		condition := VM_SETE
		if op == 13 {
			condition = VM_SETNE
		}
		if op == 14 {
			condition = VM_SETB
		}
		if op == 15 {
			condition = VM_SETBE
		}
		if op == 16 {
			condition = VM_SETA
		}
		if op == 17 {
			condition = VM_SETAE
		}
		vm_emit(context, condition, vm_reg(VM_REG_RAX, 1), nil)
		if op == 13 {
			vm_emit(context, VM_SETP, vm_reg(VM_REG_RCX, 1), nil)
			vm_emit(context, VM_OR, vm_reg(VM_REG_RAX, 1), vm_reg(VM_REG_RCX, 1))
		} else {
			vm_emit(context, VM_SETNP, vm_reg(VM_REG_RCX, 1), nil)
			vm_emit(context, VM_AND, vm_reg(VM_REG_RAX, 1), vm_reg(VM_REG_RCX, 1))
		}
		vm_emit(context, VM_MOVZX, vm_reg(VM_REG_RAX, 4), vm_reg(VM_REG_RAX, 1))
		return
	}
	if op == 0 {
		vm_emit(context, VM_ADD, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
	}
	if op == 1 {
		vm_emit(context, VM_SUB, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
	}
	if op == 2 {
		vm_emit(context, VM_IMUL, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
	}
	if op == 3 || op == 4 {
		if check.Signedp(kind) {
			divWidthBits := check.Width(kind) * 8
			divMinValue := uint64(0) - (uint64(1) << uint((divWidthBits-1)&63))
			divCheckDone := valabel(context)
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RDX, 8), vm_imm(divMinValue))
			vm_emit(context, VM_CMP, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RDX, 8))
			vajump(context, VM_JNE, divCheckDone)
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RDX, 8), vm_imm(18446744073709551615))
			vm_emit(context, VM_CMP, vm_reg(VM_REG_RCX, 8), vm_reg(VM_REG_RDX, 8))
			vatrap(context, VM_JE)
			valdef(context, divCheckDone)
			vm_emit(context, VM_CQO, nil, nil)
			vm_emit(context, VM_IDIV, vm_reg(VM_REG_RCX, 8), nil)
		} else {
			vm_emit(context, VM_XOR, vm_reg(VM_REG_RDX, 4), vm_reg(VM_REG_RDX, 4))
			vm_emit(context, VM_DIV, vm_reg(VM_REG_RCX, 8), nil)
		}
		if op == 4 {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RDX, 8))
		}
	}
	if op == 5 {
		vm_emit(context, VM_AND, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
	}
	if op == 6 {
		vm_emit(context, VM_OR, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
	}
	if op == 7 {
		vm_emit(context, VM_XOR, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
	}
	if op == 8 || op == 9 {
		vm_emit(context, VM_AND, vm_reg(VM_REG_RCX, 4), vm_imm(uint64(check.Width(kind)*8-1)))
		if op == 8 {
			vm_emit(context, VM_SHL, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 1))
		} else {
			if check.Signedp(kind) {
				vm_emit(context, VM_SAR, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 1))
			} else {
				vm_emit(context, VM_SHR, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 1))
			}
		}
	}
	if op == 10 {
		vm_emit(context, VM_NEG, vm_reg(VM_REG_RAX, 8), nil)
	}
	if op == 11 {
		vm_emit(context, VM_NOT, vm_reg(VM_REG_RAX, 8), nil)
	}
	if op >= 12 {
		cc := VM_SETE
		if op == 13 {
			cc = VM_SETNE
		}
		if check.Signedp(kind) {
			if op == 14 {
				cc = VM_SETL
			}
			if op == 15 {
				cc = VM_SETLE
			}
			if op == 16 {
				cc = VM_SETG
			}
			if op == 17 {
				cc = VM_SETGE
			}
		} else {
			if op == 14 {
				cc = VM_SETB
			}
			if op == 15 {
				cc = VM_SETBE
			}
			if op == 16 {
				cc = VM_SETA
			}
			if op == 17 {
				cc = VM_SETAE
			}
		}
		vm_emit(context, VM_CMP, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
		vm_emit(context, cc, vm_reg(VM_REG_RAX, 1), nil)
		vm_emit(context, VM_MOVZX, vm_reg(VM_REG_RAX, 4), vm_reg(VM_REG_RAX, 1))
		return
	}
	vacanon(context, ty)
}

func vaoperation_operand(context *check.VProgram, node *check.Node) {
	if node.Kind == check.NODE_AUTOVIEW {
		selected := node.Value
		selectedType := check.Unqualified(selected.Type)
		if selectedType.Kind != check.TYPE_STORAGE {
			check.Vfate(context, node, check.FATE_VIEW)
			vaexpr(context, selected)
			return
		}
	}
	vaexpr(context, node)
	ty := check.Unqualified(node.Type)
	if ty.Kind == check.TYPE_VIEW {
		vaload_scalar(context, ty.Target)
	}
}

func va_data_address(context *check.VProgram, node *check.Node) {
	vaexpr(context, node)
}

// SPEC-values-copy, SPEC-values-access, SPEC-float-interop: copy stored representations without modifying access targets or NaN payloads.
func va_copy_observed(context *check.VProgram, source *check.Node, qualifiedTarget *check.Type) {
	target := check.Unqualified(qualifiedTarget)
	var directSource *check.Node
	if source.Kind == check.NODE_AUTOVIEW {
		selected := source.Value
		selectedType := check.Unqualified(selected.Type)
		if selectedType.Kind != check.TYPE_STORAGE {
			directSource = selected
		}
	}
	if directSource != nil {
		check.Vfate(context, source, check.FATE_VIEW)
		vaexpr(context, directSource)
		if check.Vaggregate(target) {
			vas(context, VM_REG_RAX, directSource.Slot)
		} else {
			return
		}
	} else {
		va_data_address(context, source)
	}
	if check.Vaggregate(target) {
		copySize := target.Size
		allocation := vstack_align(context, copySize)
		vm_emit(context, VM_SUB, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(allocation)))
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_reg(VM_REG_RSP, 8))
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
		vacopy(context, copySize)
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RSP, 8))
	} else {
		vaload_scalar(context, target)
	}
}

func vaargument_source(context *check.VProgram, node *check.Node, plan *check.VABIPlan, index int) *check.Operand {
	function := context.CurrentFunction
	if function.PersistentStaging != 0 {
		return vm_frame(node.Slot, 0, 8)
	}
	location := plan.Arguments[index]
	if location.IsStack == check.VABI_STACK {
		return vm_mem(VM_REG_RSP, int64(location.StackOffset), 8)
	}
	reg := vabi_value_at(location.Registers, 0)
	bank := reg - 1
	if reg >= check.VABI_FP_REGISTER_BASE {
		bank = plan.GpCount + (reg - check.VABI_FP_REGISTER_BASE)
	}
	return vm_mem(VM_REG_RSP, int64(plan.StackBytes+bank*8), 8)
}

// SPEC-call-evaluation, SPEC-expression-extern, SPEC-attribute-returns-twice: stage callee/arguments once in order, preserving the continuation across later returns.
func vacall(context *check.VProgram, node *check.Node) {
	ft := check.Unqualified(node.FunctionType)
	plan := vabi(ft)
	locations := plan.Arguments
	values := node.Arguments
	current := context.CurrentFunction
	persistent := current.PersistentStaging != 0
	stagedBase := plan.StackBytes
	argumentBytes := (plan.GpCount + plan.FpCount) * 8
	callBytes := stagedBase
	if !persistent {
		callBytes = stagedBase + argumentBytes
		if node.Flags != 0 {
			callBytes = callBytes + 8
		}
	}
	depth := context.TransientDepth
	allocation := vstack_align(context, callBytes+depth) - depth
	if node.Flags != 0 {
		selectedCallee := node.Callee
		vaexpr(context, selectedCallee)
		if persistent {
			vastore(context, selectedCallee)
		}
	}
	if !persistent {
		vm_emit(context, VM_SUB, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(allocation)))
		context.TransientDepth = depth + allocation
		if node.Flags != 0 {
			vm_emit(context, VM_MOV, vm_mem(VM_REG_RSP, int64(stagedBase+argumentBytes), 8), vm_reg(VM_REG_RAX, 8))
		}
	}
	parameterTypes := ft.Parameters
	for i := 0; i < len(values); i++ {
		observedArgument := values[i]
		argumentType := check.Unqualified(parameterTypes[i])
		va_copy_observed(context, observedArgument, argumentType)
		vm_emit(context, VM_MOV, vaargument_source(context, observedArgument, plan, i), vm_reg(VM_REG_RAX, 8))
	}
	if persistent {
		vm_emit(context, VM_SUB, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(allocation)))
	}
	for i := 0; i < len(values); i++ {
		location := locations[i]
		value := values[i]
		if persistent && location.IsStack == check.VABI_STACK {
			vm_emit(context, VM_LEA, vm_reg(VM_REG_RDI, 8), vm_mem(VM_REG_RSP, int64(location.StackOffset), 0))
			stackArgumentType := check.Unqualified(parameterTypes[i])
			if check.Vaggregate(stackArgumentType) {
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vaargument_source(context, value, plan, i))
			} else {
				vm_emit(context, VM_LEA, vm_reg(VM_REG_RSI, 8), vaargument_source(context, value, plan, i))
			}
			vacopy(context, stackArgumentType.Size)
		}
	}
	for i := 0; i < len(values); i++ {
		regLocation := locations[i]
		argument := values[i]
		if regLocation.IsStack == check.VABI_REGISTER {
			callArgumentType := check.Unqualified(parameterTypes[i])
			argumentAggregate := check.Vaggregate(callArgumentType)
			registers := regLocation.Registers
			for j := 0; j < len(registers); j++ {
				reg := vabi_value_at(registers, j)
				if reg == 0 {
					continue
				}
				if argumentAggregate {
					vm_emit(context, VM_MOV, vm_reg(VM_REG_R11, 8), vaargument_source(context, argument, plan, i))
				}
				moveOpcode := VM_MOV
				argumentRegister := vm_reg(vapreg(reg), 8)
				if reg >= check.VABI_FP_REGISTER_BASE {
					moveOpcode = VM_MOVQ
					argumentRegister = vm_xmm(reg - check.VABI_FP_REGISTER_BASE)
				}
				argumentSource := vaargument_source(context, argument, plan, i)
				if argumentAggregate {
					argumentSource = vm_mem(VM_REG_R11, int64(j*8), 8)
				}
				if argumentAggregate {
					vachunk_load(context, argumentRegister, argumentSource, vachunk_size(callArgumentType.Size, j))
				} else {
					vm_emit(context, moveOpcode, argumentRegister, argumentSource)
				}
			}
		}
	}
	if plan.ResultByRef == check.VABI_RESULT_INDIRECT {
		vas(context, VM_REG_RDI, node.Slot)
	}
	if ft.Attributes&syntax.ATTR_VARIADIC != 0 {
		// SysV: al holds the number of vector registers that carry arguments. SPEC-call-variadic.
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 4), vm_imm(uint64(plan.FpCount)))
	}
	if node.Flags == 0 {
		function := node.Function
		vm_emit(context, VM_CALL, vm_symbol(function.Label), nil)
	} else {
		callee := node.Callee
		calleeSource := vm_frame(callee.Slot, 0, 8)
		if !persistent {
			calleeSource = vm_mem(VM_REG_RSP, int64(stagedBase+argumentBytes), 8)
		}
		vm_emit(context, VM_MOV, vm_reg(VM_REG_R11, 8), calleeSource)
		vm_emit(context, VM_TEST, vm_reg(VM_REG_R11, 8), vm_reg(VM_REG_R11, 8))
		vatrap(context, VM_JZ)
		vm_emit(context, VM_CALL, vm_reg(VM_REG_R11, 8), nil)
	}
	vm_emit(context, VM_ADD, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(allocation)))
	context.TransientDepth = depth
	result := check.Unqualified(node.Type)
	if result.Kind == check.TYPE_VOID || plan.ResultByRef == check.VABI_RESULT_INDIRECT {
		return
	}
	if result.Kind < check.TYPE_RECORD || result.Kind == check.TYPE_F32 {
		if result.Kind == check.TYPE_F64 {
			vm_emit(context, VM_MOVQ, vm_reg(VM_REG_RAX, 8), vm_xmm(0))
		}
		if result.Kind == check.TYPE_F32 {
			vm_emit(context, VM_MOVD, vm_reg(VM_REG_RAX, 4), vm_xmm(0))
		}
		vacanon(context, result)
		return
	}
	classes := plan.ResultClasses
	gp := 0
	fp := 0
	ci := 0
	for ci < (result.Size+7)/8 {
		if vabi_value_at(classes, ci) == check.VABI_CLASS_NONE {
			ci++
			continue
		}
		resultRegister := vm_xmm(fp)
		if vabi_value_at(classes, ci) == check.VABI_CLASS_INTEGER {
			gpRegister := VM_REG_RAX
			if gp != 0 {
				gpRegister = VM_REG_RDX
			}
			resultRegister = vm_reg(gpRegister, 8)
			gp = gp + 1
		} else {
			fp = fp + 1
		}
		vachunk_store(context, vm_frame(node.Slot, ci*8, 8), resultRegister, vachunk_size(result.Size, ci))
		ci++
	}
}

// SPEC-memory-lifetime, SPEC-aggregate-array-literals, SPEC-aggregate-subslice, SPEC-aggregate-strings: generated values/backing, independent descriptors and static string bytes.
func vaexpr(context *check.VProgram, node *check.Node) {
	defer vexpr(context, node)()
	kind := node.Kind
	ty := check.Unqualified(node.Type)
	if kind == check.NODE_CALL {
		vacall(context, node)
		return
	}
	if kind == check.NODE_INLINE {
		vainline(context, node)
		return
	}
	if kind == check.NODE_LITERAL {
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_imm(node.Bits))
		return
	}
	if kind == check.NODE_STRING {
		// A fresh label for each emission: a defer body is generated at every exit of its block.
		token := node.Token
		data := vm_label(VM_LABEL_STRING, uint64(valabel(context)))
		vm_data(context, data, token.Data)
		vm_emit(context, VM_LEA, vm_reg(VM_REG_RAX, 8), vm_mem(VM_REG_RBP, int64(-node.Slot), 0))
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RAX, 0, 8), vm_imm(uint64(len(token.Data))))
		vm_emit(context, VM_LEA, vm_reg(VM_REG_RDX, 8), vm_rip(data))
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RAX, 8, 8), vm_reg(VM_REG_RDX, 8))
		return
	}
	if kind == check.NODE_LOCAL || kind == check.NODE_FIELD || kind == check.NODE_AREF || kind == check.NODE_DEREF {
		vaplace(context, node)
		if ty.Kind == check.TYPE_FUNCTION {
			return
		}
		if ty.Kind == check.TYPE_STORAGE {
			return
		}
		if check.Vaggregate(ty) {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
			vas(context, VM_REG_RDI, node.Slot)
			vacopy(context, ty.Size)
		} else {
			vaload_scalar(context, ty)
		}
		return
	}
	if kind == check.NODE_ADDRESS {
		vaplace(context, node.Value)
		return
	}
	if kind == check.NODE_CAST {
		vaoperation_operand(context, node.Value)
		return
	}
	if kind == check.NODE_OFFSET {
		base := node.Base
		index := node.Index
		vaoperation_operand(context, base)
		vastore(context, node)
		vaoperation_operand(context, index)
		pointerType := ty
		initialPointerType := check.Unqualified(pointerType)
		if initialPointerType.Kind == check.TYPE_VIEW {
			pointerType = initialPointerType.Target
		}
		pointerValueType := check.Unqualified(pointerType)
		elementType := check.Unqualified(pointerValueType.Target)
		vm_emit(context, VM_IMUL, vm_reg(VM_REG_RAX, 8), vm_imm(uint64(elementType.Size)))
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_reg(VM_REG_RAX, 8))
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_frame(node.Slot, 0, 8))
		vm_emit(context, VM_ADD, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
		return
	}
	if kind == check.NODE_FUNCTION_ADDRESS {
		function := node.Function
		vm_address(context, VM_REG_RAX, vafunction_symbol(function))
		return
	}
	if kind == check.NODE_GLOBAL {
		vaplace(context, node)
		return
	}
	if kind == check.NODE_MMIO {
		// Every access is made as it is written, so this is one of a pointer's target (V2-mmio).
		vaoperation_operand(context, node.Left)
		if node.Right == nil {
			vaload_scalar(context, ty)
			return
		}
		vastore(context, node)
		vaoperation_operand(context, node.Right)
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_frame(node.Slot, 0, 8))
		vastore_scalar(context, node.OperandType)
		return
	}
	if kind == check.NODE_BINARY {
		vaoperation(context, node)
		return
	}
	if kind == check.NODE_CONVERT {
		vaconvert(context, node)
		return
	}
	if kind == check.NODE_RECORD || kind == check.NODE_ZERO {
		if kind == check.NODE_ZERO || (kind == check.NODE_RECORD && !vapacked_record(ty)) {
			vas(context, VM_REG_RDI, node.Slot)
			vazero(context, ty.Size)
		}
		if kind == check.NODE_ZERO {
			return
		}
		initializerCount := len(node.RecordInitializers)
		offsetValue := 0
		for vi := 0; vi < initializerCount; vi++ {
			fieldInitializer := node.RecordInitializers[vi]
			initialized := fieldInitializer.Value
			offsetValue = fieldInitializer.Field.Offset
			initializedType := check.Unqualified(initialized.Type)
			if initializedType.Kind == check.TYPE_VIEW {
				observedType := check.Unqualified(initializedType.Target)
				va_copy_observed(context, initialized, observedType)
				vm_emit(context, VM_LEA, vm_reg(VM_REG_RDI, 8), vm_frame(node.Slot, offsetValue, 0))
				if check.Vaggregate(observedType) {
					vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
					vacopy(context, observedType.Size)
				} else {
					vastore_scalar(context, observedType)
				}
			} else {
				vaexpr(context, initialized)
				vm_emit(context, VM_LEA, vm_reg(VM_REG_RDI, 8), vm_frame(node.Slot, offsetValue, 0))
				if check.Vaggregate(initializedType) {
					vas(context, VM_REG_RSI, initialized.Slot)
					vacopy(context, initializedType.Size)
				} else {
					vastore_scalar(context, initializedType)
				}
			}
		}
		return
	}
	if kind == check.NODE_ARRAY_LITERAL {
		literalValues := node.Values
		literalElement := check.Unqualified(ty.Target)
		literalStride := literalElement.Size
		literalIndex := 0
		if node.BackingBytes > 0 {
			vm_emit(context, VM_SUB, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(vstack_align(context, node.BackingBytes))))
		}
		vm_emit(context, VM_MOV, vm_frame(node.Slot, 0, 8), vm_imm(uint64(node.Count)))
		if node.Count == 0 {
			vm_emit(context, VM_MOV, vm_frame(node.Slot, 8, 8), vm_imm(0))
		} else {
			vm_emit(context, VM_MOV, vm_frame(node.Slot, 8, 8), vm_reg(VM_REG_RSP, 8))
		}
		for literalIndex < len(literalValues) {
			literalInit := literalValues[literalIndex]
			va_copy_observed(context, literalInit, literalElement)
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_frame(node.Slot, 8, 8))
			vm_emit(context, VM_ADD, vm_reg(VM_REG_RDI, 8), vm_imm(uint64(literalIndex*literalStride)))
			if check.Vaggregate(literalElement) {
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
				vacopy(context, literalStride)
			} else {
				vastore_scalar(context, literalElement)
			}
			literalIndex = literalIndex + 1
		}
		return
	}
	if kind == check.NODE_AUTOVIEW {
		viewed := node.Value
		if viewed.Kind == check.NODE_LITERAL && viewed.Constant != nil {
			constantIndex := vaconstant_index(context, viewed.Constant)
			defer vnode(context, viewed)() // the constant's address is the constant's code
			vm_emit(context, VM_LEA, vm_reg(VM_REG_RAX, 8), vm_rip(vm_label(VM_LABEL_CONST, uint64(constantIndex))))
		} else {
			if viewed.Kind == check.NODE_FUNCTION {
				autoFunction := viewed.Function
				defer vnode(context, viewed)()
				vm_address(context, VM_REG_RAX, vafunction_symbol(autoFunction))
			} else {
				viewedType := check.Unqualified(viewed.Type)
				if viewedType.Kind == check.TYPE_STORAGE {
					vaplace(context, viewed)
				} else {
					vaexpr(context, viewed)
					snapshotSize := viewedType.Size
					snapshotAllocation := vstack_align(context, snapshotSize)
					vm_emit(context, VM_SUB, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(snapshotAllocation)))
					vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_reg(VM_REG_RSP, 8))
					if check.Vaggregate(viewedType) {
						vas(context, VM_REG_RSI, viewed.Slot)
						vacopy(context, snapshotSize)
					} else {
						vastore_scalar(context, viewedType)
					}
					vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RSP, 8))
				}
			}
		}
		return
	}
	if kind == check.NODE_SUPPRESS_VIEW {
		vaexpr(context, node.Value)
		return
	}
	if kind == check.NODE_SUBSLICE {
		ssBase := node.Base
		ssFirst := node.First
		ssLast := node.Last
		ssElement := check.Unqualified(ty.Target)
		ssBaseViewType := check.Unqualified(ssBase.Type)
		ssSliceType := check.Unqualified(ssBaseViewType.Target)
		va_copy_observed(context, ssBase, ssSliceType)
		vastore(context, ssBase)
		vaoperation_operand(context, ssFirst)
		vastore(context, ssFirst)
		vaoperation_operand(context, ssLast)
		vastore(context, ssLast)
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RDX, 8), vm_frame(ssBase.Slot, 0, 8))
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_frame(ssFirst.Slot, 0, 8))
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RCX, 8), vm_frame(ssLast.Slot, 0, 8))
		vm_emit(context, VM_CMP, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
		vatrap(context, VM_JA)
		vm_emit(context, VM_CMP, vm_reg(VM_REG_RCX, 8), vm_mem(VM_REG_RDX, 0, 8))
		vatrap(context, VM_JA)
		vm_emit(context, VM_SUB, vm_reg(VM_REG_RCX, 8), vm_reg(VM_REG_RAX, 8))
		vm_emit(context, VM_MOV, vm_frame(node.Slot, 0, 8), vm_reg(VM_REG_RCX, 8))
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RDX, 8), vm_mem(VM_REG_RDX, 8, 8))
		vm_emit(context, VM_TEST, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 8))
		zero := valabel(context)
		done := valabel(context)
		vajump(context, VM_JZ, zero)
		vm_emit(context, VM_IMUL, vm_reg(VM_REG_RAX, 8), vm_imm(uint64(ssElement.Size)))
		vm_emit(context, VM_ADD, vm_reg(VM_REG_RDX, 8), vm_reg(VM_REG_RAX, 8))
		vajump(context, VM_JMP, done)
		valdef(context, zero)
		valdef(context, done)
		vm_emit(context, VM_MOV, vm_frame(node.Slot, 8, 8), vm_reg(VM_REG_RDX, 8))
		return
	}
	panic("unsupported value node")
}

// SPEC-flow-structured, SPEC-flow-lifetime, SPEC-memory-lifetime: copies and branches preserve live bindings; scope exit performs no implicit cleanup.
func vastmt(context *check.VProgram, node *check.Node, breakLabel, continueLabel int) {
	defer vbegin(context, node)()
	kind := node.Kind
	if kind == check.NODE_BLOCK {
		statements := node.Statements
		vm_emit(context, VM_MOV, vm_frame(node.Slot, 0, 8), vm_reg(VM_REG_RSP, 8))
		for i := 0; i < len(statements); i++ {
			vastmt(context, statements[i], breakLabel, continueLabel)
		}
		if node.Flags == 0 {
			vadefers(context, node.Defers)
		}
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RSP, 8), vm_frame(node.Slot, 0, 8))
		return
	}
	if kind == check.NODE_DEFER {
		return
	}
	if kind == check.NODE_LET {
		initializer := node.Value
		initType := check.Unqualified(initializer.Type)
		local := node.Local
		if initType.Kind == check.TYPE_VIEW {
			observedType := check.Unqualified(initType.Target)
			va_copy_observed(context, initializer, observedType)
			if check.Vaggregate(observedType) {
				vm_emit(context, VM_LEA, vm_reg(VM_REG_RDI, 8), vm_frame(local.Slot, 0, 0))
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
				vacopy(context, observedType.Size)
			} else {
				vm_emit(context, VM_LEA, vm_reg(VM_REG_RDI, 8), vm_frame(local.Slot, 0, 0))
				vastore_scalar(context, observedType)
			}
			return
		}
		vaexpr(context, initializer)
		if check.Vaggregate(initType) {
			vas(context, VM_REG_RSI, initializer.Slot)
			vas(context, VM_REG_RDI, local.Slot)
			vacopy(context, initType.Size)
		} else {
			vm_emit(context, VM_MOV, vm_frame(local.Slot, 0, 8), vm_reg(VM_REG_RAX, 8))
		}
		return
	}
	if kind == check.NODE_SET {
		destination := node.Target
		value := node.Value
		vaexpr(context, destination)
		vastore(context, node)
		valueType := check.Unqualified(value.Type)
		if valueType.Kind == check.TYPE_VIEW {
			setObservedType := check.Unqualified(valueType.Target)
			va_copy_observed(context, value, setObservedType)
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_frame(node.Slot, 0, 8))
			if check.Vaggregate(setObservedType) {
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
				vacopy(context, setObservedType.Size)
			} else {
				vastore_scalar(context, setObservedType)
			}
		} else {
			if check.Vaggregate(valueType) {
				vaexpr(context, value)
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_frame(node.Slot, 0, 8))
				vas(context, VM_REG_RSI, value.Slot)
				vacopy(context, valueType.Size)
			} else {
				vaexpr(context, value)
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_frame(node.Slot, 0, 8))
				vastore_scalar(context, valueType)
			}
		}
		return
	}
	if kind == check.NODE_RETURN {
		vadefers(context, node.Defers)
	}
	if kind == check.NODE_RETURN && node.Expansion != nil {
		vainline_return(context, node)
		return
	}
	if kind == check.NODE_RETURN {
		function := context.CurrentFunction
		result := check.Unqualified(function.Result)
		plan := function.ABIPlan
		returned := node.Value
		if returned != nil {
			returnedType := check.Unqualified(returned.Type)
			if plan.ResultByRef == check.VABI_RESULT_INDIRECT {
				if returnedType.Kind == check.TYPE_VIEW {
					va_copy_observed(context, returned, result)
				} else {
					vaexpr(context, returned)
				}
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RDI, 8), vm_frame(function.ReturnSlot, 0, 8))
				if returnedType.Kind == check.TYPE_VIEW {
					vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
				} else {
					vm_emit(context, VM_LEA, vm_reg(VM_REG_RSI, 8), vm_frame(returned.Slot, 0, 0))
				}
				vacopy(context, result.Size)
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_frame(function.ReturnSlot, 0, 8))
			} else {
				if check.Vaggregate(result) {
					if returnedType.Kind == check.TYPE_VIEW {
						va_copy_observed(context, returned, result)
						vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
					} else {
						vaexpr(context, returned)
						vm_emit(context, VM_LEA, vm_reg(VM_REG_RSI, 8), vm_frame(returned.Slot, 0, 0))
					}
					classes := plan.ResultClasses
					gp := 0
					fp := 0
					ci := 0
					for ci < (result.Size+7)/8 {
						if vabi_value_at(classes, ci) == check.VABI_CLASS_NONE {
							ci++
							continue
						}
						if vabi_value_at(classes, ci) == check.VABI_CLASS_INTEGER {
							returnGp := VM_REG_RAX
							if gp != 0 {
								returnGp = VM_REG_RDX
							}
							vachunk_load(context, vm_reg(returnGp, 8), vm_mem(VM_REG_RSI, int64(ci*8), 8), vachunk_size(result.Size, ci))
							gp = gp + 1
						} else {
							vachunk_load(context, vm_xmm(fp), vm_mem(VM_REG_RSI, int64(ci*8), 8), vachunk_size(result.Size, ci))
							fp = fp + 1
						}
						ci++
					}
				} else {
					if returnedType.Kind == check.TYPE_VIEW {
						va_copy_observed(context, returned, result)
					} else {
						vaoperation_operand(context, returned)
					}
					if result.Kind == check.TYPE_F64 {
						vm_emit(context, VM_MOVQ, vm_xmm(0), vm_reg(VM_REG_RAX, 8))
					}
					if result.Kind == check.TYPE_F32 {
						vm_emit(context, VM_MOVD, vm_xmm(0), vm_reg(VM_REG_RAX, 4))
					}
				}
			}
		}
		vaepilogue(context)
		return
	}
	if kind == check.NODE_TRAP {
		vatrap(context, VM_JMP)
		return
	}
	if kind == check.NODE_IF {
		otherwise := valabel(context)
		done := valabel(context)
		vabranch(context, node.Condition, otherwise, false)
		vastmt(context, node.ThenBranch, breakLabel, continueLabel)
		vajump(context, VM_JMP, done)
		valdef(context, otherwise)
		if node.ElseBranch != nil {
			vastmt(context, node.ElseBranch, breakLabel, continueLabel)
		}
		valdef(context, done)
		return
	}
	if kind == check.NODE_WHILE {
		// Each test of the condition is its own block (SPEC-flow-structured): the storage its
		// snapshots and copies take ends at the next test or when the loop ends.
		start := valabel(context)
		finish := valabel(context)
		vm_emit(context, VM_MOV, vm_frame(node.Slot, 0, 8), vm_reg(VM_REG_RSP, 8))
		valdef(context, start)
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RSP, 8), vm_frame(node.Slot, 0, 8))
		vabranch(context, node.Condition, finish, false)
		previousLoopMark := context.LoopMark
		loopBody := node.Body
		context.LoopMark = loopBody.Slot
		vastmt(context, loopBody, finish, start)
		context.LoopMark = previousLoopMark
		vajump(context, VM_JMP, start)
		valdef(context, finish)
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RSP, 8), vm_frame(node.Slot, 0, 8))
		return
	}
	if kind == check.NODE_FENCE {
		// SPEC-memory-sharing on x86-64: loads are not reordered with loads, nor stores with stores,
		// so rmb and wmb only keep the compiler's order; mb also orders stores before later loads.
		if node.Flags == syntax.FENCE_FULL {
			vm_emit(context, VM_MFENCE, nil, nil)
		}
		return
	}
	if kind == check.NODE_BREAK || kind == check.NODE_CONTINUE {
		vadefers(context, node.Defers)
	}
	if kind == check.NODE_BREAK {
		if context.LoopMark > 0 {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RSP, 8), vm_frame(context.LoopMark, 0, 8))
		}
		vajump(context, VM_JMP, breakLabel)
		return
	}
	if kind == check.NODE_CONTINUE {
		if context.LoopMark > 0 {
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RSP, 8), vm_frame(context.LoopMark, 0, 8))
		}
		vajump(context, VM_JMP, continueLabel)
		return
	}
	if kind == check.NODE_DISCARD_CALL {
		vaexpr(context, node.Value)
		return
	}
	panic("unsupported statement node")
}

// vadefers generates the defer bodies that leaving a block runs, in order (SPEC-flow-defer). A
// body is generated again at each exit that runs it; it leaves no loop of its own.
func vadefers(context *check.VProgram, bodies []*check.Node) {
	if len(bodies) == 0 {
		return
	}
	loopMark := context.LoopMark
	context.LoopMark = 0
	for _, body := range bodies {
		vastmt(context, body, 0, 0)
	}
	context.LoopMark = loopMark
}

func vaconstant_index(context *check.VProgram, constant *check.VConstant) int {
	for i, candidate := range context.Constants {
		if candidate == constant {
			return i
		}
	}
	return 0
}

func vaload_scalar_at(context *check.VProgram, qualifiedTy *check.Type, source *check.Operand) {
	ty := check.Unqualified(qualifiedTy)
	size := ty.Size
	if ty.Kind == check.TYPE_FUNCTION {
		size = 8
	}
	if size == 0 {
		return
	}
	source.Width = size
	opcode := VM_MOV
	width := size
	if size < 4 {
		opcode = VM_MOVZX
		width = 4
	}
	vm_emit(context, opcode, vm_reg(VM_REG_RAX, width), source)
	vacanon(context, ty)
}

func vaload_scalar(context *check.VProgram, qualifiedTy *check.Type) {
	ty := check.Unqualified(qualifiedTy)
	vaload_scalar_at(context, ty, vm_mem(VM_REG_RAX, 0, 8))
}

func vastore_scalar(context *check.VProgram, qualifiedTy *check.Type) {
	ty := check.Unqualified(qualifiedTy)
	size := ty.Size
	if ty.Kind == check.TYPE_FUNCTION {
		size = 8
	}
	if size == 1 {
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RDI, 0, 1), vm_reg(VM_REG_RAX, 1))
	}
	if size == 2 {
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RDI, 0, 2), vm_reg(VM_REG_RAX, 2))
	}
	if size == 4 {
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RDI, 0, 4), vm_reg(VM_REG_RAX, 4))
	}
	if size == 8 {
		vm_emit(context, VM_MOV, vm_mem(VM_REG_RDI, 0, 8), vm_reg(VM_REG_RAX, 8))
	}
}

func vapacked_record(qualifiedTy *check.Type) bool {
	ty := check.Unqualified(qualifiedTy)
	fields := ty.RecordFields
	end := 0
	for _, field := range fields {
		if field.Offset != end {
			return false
		}
		fieldType := check.Unqualified(field.Typ)
		end = end + fieldType.Size
	}
	return end == ty.Size
}

func vagenerate(context *check.VProgram) {
	context.Machine = nil
	context.Rodata = nil
	context.Data = nil
	context.NextTrap = 0
	defined := 0
	for _, global := range context.Globals {
		if global.Defined {
			global.Index = defined
			defined++
		}
	}
	vlower_program(context)
	vm_emit(context, VM_SYNTAX, nil, nil)
	vm_emit(context, VM_TEXT, nil, nil)
	for _, function := range context.Functions {
		if function.ExternSymbol == "" {
			context.CurrentFunction = function
			context.TransientDepth = 0
			plan := vabi(function.Signature)
			function.ABIPlan = plan
			vm_emit(context, VM_ALIGN, vm_imm(4), nil)
			if function.ExportSymbol != "" {
				vm_emit(context, VM_GLOBAL, vm_symbol(function.ExportSymbol), nil)
				vm_emit(context, VM_FUNCTION_TYPE, vm_symbol(function.ExportSymbol), nil)
				vm_emit(context, VM_LABEL, vm_symbol(function.ExportSymbol), nil)
			}
			vm_emit(context, VM_LABEL, vm_symbol(function.Label), nil)
			vm_emit(context, VM_FUNCTION_NAME, vm_symbol(function.Label), vm_symbol(check.VmodulePath(function.Owner)+"::"+function.Name))
			prologue := vorigin(context, check.Origin{Role: ORIGIN_PROLOGUE})
			vm_emit(context, VM_PUSH, vm_reg(VM_REG_RBP, 8), nil)
			vm_frame_effect(context, check.FrameRule{Base: VM_REG_RSP, Offset: 16, SavedRBP: true})
			vm_emit(context, VM_MOV, vm_reg(VM_REG_R11, 8), vm_reg(VM_REG_RSP, 8))
			vm_frame_effect(context, check.FrameRule{Base: VM_REG_R11, Offset: 16, SavedRBP: true})
			vm_emit(context, VM_AND, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(-function.FrameAlignment)))
			vm_emit(context, VM_MOV, vm_reg(VM_REG_RBP, 8), vm_reg(VM_REG_RSP, 8))
			vm_emit(context, VM_SUB, vm_reg(VM_REG_RSP, 8), vm_imm(uint64(function.StackSize)))
			vm_emit(context, VM_MOV, vm_frame(8, 0, 8), vm_reg(VM_REG_R11, 8))
			vm_frame_effect(context, BodyFrame)
			if plan.ResultByRef == check.VABI_RESULT_INDIRECT {
				vm_emit(context, VM_MOV, vm_frame(function.ReturnSlot, 0, 8), vm_reg(VM_REG_RDI, 8))
			}
			parameters := function.Parameters
			locations := plan.Arguments
			for pi := 0; pi < len(parameters); pi++ {
				parameter := parameters[pi]
				location := locations[pi]
				if location.IsStack == check.VABI_REGISTER {
					regs := location.Registers
					for ri := 0; ri < len(regs); ri++ {
						reg := vabi_value_at(regs, ri)
						if reg == 0 {
							continue
						}
						parameterLocal := parameter.Local
						incomingRegister := vm_reg(vapreg(reg), 8)
						if reg >= check.VABI_FP_REGISTER_BASE {
							incomingRegister = vm_xmm(reg - check.VABI_FP_REGISTER_BASE)
						}
						incomingType := check.Unqualified(parameter.Typ)
						vachunk_store(context, vm_frame(parameterLocal.Slot, ri*8, 8), incomingRegister, vachunk_size(incomingType.Size, ri))
					}
				}
			}
			for pi := 0; pi < len(parameters); pi++ {
				stackParameter := parameters[pi]
				stackLocation := locations[pi]
				if stackLocation.IsStack == check.VABI_STACK {
					vm_emit(context, VM_MOV, vm_reg(VM_REG_R11, 8), vm_frame(8, 0, 8))
					vm_emit(context, VM_LEA, vm_reg(VM_REG_RSI, 8), vm_mem(VM_REG_R11, int64(stackLocation.StackOffset+16), 0))
					stackType := check.Unqualified(stackParameter.Typ)
					stackLocal := stackParameter.Local
					vas(context, VM_REG_RDI, stackLocal.Slot)
					vacopy(context, stackType.Size)
				}
			}
			prologue()
			vastmt(context, function.CheckedBody, 0, 0)
			vaepilogue(context)
			vatraps(context)
		}
	}
	context.CurrentFunction = nil
	vm_emit(context, VM_RODATA, nil, nil)
	for _, constant := range context.Constants {
		vm_emit(context, VM_ALIGN, vm_imm(3), nil)
		vm_emit(context, VM_LABEL, vm_label(VM_LABEL_CONST, uint64(vaconstant_index(context, constant))), nil)
		vm_emit(context, VM_QUAD, vm_imm(constant.Bits), nil)
	}
	for _, global := range context.Globals {
		if !global.Defined || global.Typ.Kind == check.TYPE_NAT {
			continue
		}
		data := check.GlobalData{Label: vaglobal_label(global), Global: global.Symbol != "", Size: global.Typ.Size, Align: global.Typ.Alignment}
		if global.Init != nil {
			data.Bytes = binary.LittleEndian.AppendUint64(nil, global.Bits)[:global.Typ.Size]
		}
		context.Data = append(context.Data, data)
	}
}

// vaglobal_label is the label of a V: its C symbol, or .Lscarp_data_N for data the program
// defines without export. SPEC-symbol-data.
func vaglobal_label(global *check.VGlobal) *check.Operand {
	if global.Symbol != "" && !global.Defined {
		return vm_got_symbol(global.Symbol)
	}
	if global.Symbol != "" {
		return vm_symbol(global.Symbol)
	}
	return vm_label(VM_LABEL_DATA, uint64(global.Index))
}

// vafunction_symbol is the symbol of a function's address: a C function's (extern) is read through the GOT.
func vafunction_symbol(function *check.VFunction) *check.Operand {
	if function.ExternSymbol != "" {
		return vm_got_symbol(function.Label)
	}
	return vm_symbol(function.Label)
}

func vachunk_size(size, index int) int {
	remaining := size - index*8
	if remaining > 8 {
		return 8
	}
	return remaining
}

// Partial ABI eightbytes read only existing object bytes, never tail padding.
func vachunk_load(context *check.VProgram, destination, source *check.Operand, size int) {
	opcode := VM_MOV
	if destination.Kind == VM_OPERAND_XMM {
		opcode = VM_MOVQ
	}
	if size == 8 {
		vm_emit(context, opcode, destination, source)
		return
	}
	vm_emit(context, VM_XOR, vm_reg(VM_REG_R10, 4), vm_reg(VM_REG_R10, 4))
	offsetValue := size
	for offsetValue > 0 {
		offsetValue = offsetValue - 1
		vm_emit(context, VM_SHL, vm_reg(VM_REG_R10, 8), vm_imm(8))
		vm_emit(context, VM_OR, vm_reg(VM_REG_R10, 1), vm_mem(source.Reg, source.Displacement+int64(offsetValue), 1))
	}
	vm_emit(context, opcode, destination, vm_reg(VM_REG_R10, 8))
}

func vachunk_store(context *check.VProgram, destination, source *check.Operand, size int) {
	opcode := VM_MOV
	if source.Kind == VM_OPERAND_XMM {
		opcode = VM_MOVQ
	}
	if size == 8 {
		vm_emit(context, opcode, destination, source)
		return
	}
	vm_emit(context, opcode, vm_reg(VM_REG_R10, 8), source)
	offsetValue := 0
	for offsetValue < size {
		remaining := size - offsetValue
		width := 1
		if remaining >= 2 {
			width = 2
		}
		if remaining >= 4 {
			width = 4
		}
		vm_emit(context, VM_MOV, vm_mem(destination.Reg, destination.Displacement+int64(offsetValue), width), vm_reg(VM_REG_R10, width))
		offsetValue = offsetValue + width
		if offsetValue < size {
			vm_emit(context, VM_SHR, vm_reg(VM_REG_R10, 8), vm_imm(uint64(width*8)))
		}
	}
}

// Preserve short-circuit control edges; compare integers without materializing
// an intermediate boolean when consumed directly by a branch.
// SPEC-expression-bool: evaluate only the required short-circuit branch.
func vabranch(context *check.VProgram, node *check.Node, destination int, when bool) {
	defer vbegin(context, node)()
	if node.Kind == check.NODE_AUTOVIEW {
		check.Vfate(context, node, check.FATE_VIEW)
		vabranch(context, node.Value, destination, when)
		return
	}
	if node.Kind == check.NODE_LITERAL {
		if (node.Bits != 0 && when) || (node.Bits == 0 && !when) {
			vajump(context, VM_JMP, destination)
		}
		return
	}
	if node.Kind == check.NODE_BINARY {
		op := node.Operator
		left := node.Left
		right := node.Right
		if op == syntax.OP_LNOT {
			vabranch(context, left, destination, !when)
			return
		}
		if op == syntax.OP_LAND || op == syntax.OP_LOR {
			shortValue := op == syntax.OP_LOR
			if (when && shortValue) || (!when && !shortValue) {
				vabranch(context, left, destination, when)
				vabranch(context, right, destination, when)
			} else {
				skip := valabel(context)
				vabranch(context, left, skip, shortValue)
				vabranch(context, right, destination, when)
				valdef(context, skip)
			}
			return
		}
		operandType := check.Unqualified(node.OperandType)
		if op >= 12 && op <= 17 && !(operandType.Kind == check.TYPE_F64 || operandType.Kind == check.TYPE_F32) {
			vaoperands(context, node, left, right)
			vm_emit(context, VM_CMP, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RCX, 8))
			jump := VM_JE
			if op == 13 {
				jump = VM_JNE
			}
			if check.Signedp(operandType.Kind) {
				if op == 14 {
					jump = VM_JL
				}
				if op == 15 {
					jump = VM_JLE
				}
				if op == 16 {
					jump = VM_JG
				}
				if op == 17 {
					jump = VM_JGE
				}
			} else {
				if op == 14 {
					jump = VM_JB
				}
				if op == 15 {
					jump = VM_JBE
				}
				if op == 16 {
					jump = VM_JA
				}
				if op == 17 {
					jump = VM_JAE
				}
			}
			if !when {
				jump = vainvert(jump)
			}
			vajump(context, jump, destination)
			return
		}
	}
	vaoperation_operand(context, node)
	vm_emit(context, VM_TEST, vm_reg(VM_REG_RAX, 8), vm_reg(VM_REG_RAX, 8))
	fallback := VM_JE
	if when {
		fallback = VM_JNE
	}
	vajump(context, fallback, destination)
}

func vainvert(jump int) int {
	if jump == VM_JE {
		return VM_JNE
	}
	if jump == VM_JNE {
		return VM_JE
	}
	if jump == VM_JL {
		return VM_JGE
	}
	if jump == VM_JGE {
		return VM_JL
	}
	if jump == VM_JLE {
		return VM_JG
	}
	if jump == VM_JG {
		return VM_JLE
	}
	if jump == VM_JB {
		return VM_JAE
	}
	if jump == VM_JAE {
		return VM_JB
	}
	if jump == VM_JBE {
		return VM_JA
	}
	return VM_JBE
}

// program: checked program to assembly text.
func program(p *check.VProgram, verifyDebug bool) (string, error) {
	vagenerate(p)
	if verifyDebug {
		if _, err := vdebug(p, place(p.Machine, p.Rodata, p.Data).Lines); err != nil {
			return "", err
		}
	}
	vm_print(p)
	return string(p.Assembly), nil
}

// vainline generates an expansion: the parameters' bindings and the body, then the result,
// which each ret of the expansion stores in the call's slot before it jumps to the end.
func vainline(context *check.VProgram, node *check.Node) {
	if context.InlineEnds == nil {
		context.InlineEnds = map[*check.Node]int{}
	}
	end := valabel(context)
	context.InlineEnds[node] = end
	loopMark := context.LoopMark
	context.LoopMark = 0
	vastmt(context, node.Body, 0, 0)
	context.LoopMark = loopMark
	valdef(context, end)
	result := check.Unqualified(node.Type)
	if result.Kind == check.TYPE_VOID {
		return
	}
	if check.Vaggregate(result) {
		vas(context, VM_REG_RAX, node.Slot)
	} else {
		vm_emit(context, VM_MOV, vm_reg(VM_REG_RAX, 8), vm_frame(node.Slot, 0, 8))
	}
}

// vainline_return generates a ret of an expansion: its value to the call's slot, the stack
// pointer back to where the expansion started, and a jump to the expansion's end.
func vainline_return(context *check.VProgram, node *check.Node) {
	call := node.Expansion
	if returned := node.Value; returned != nil {
		result := check.Unqualified(call.Type)
		returnedType := check.Unqualified(returned.Type)
		switch {
		case returnedType.Kind == check.TYPE_VIEW:
			va_copy_observed(context, returned, result)
			if check.Vaggregate(result) {
				vm_emit(context, VM_MOV, vm_reg(VM_REG_RSI, 8), vm_reg(VM_REG_RAX, 8))
				vas(context, VM_REG_RDI, call.Slot)
				vacopy(context, result.Size)
			} else {
				vm_emit(context, VM_MOV, vm_frame(call.Slot, 0, 8), vm_reg(VM_REG_RAX, 8))
			}
		case check.Vaggregate(result):
			vaexpr(context, returned)
			vas(context, VM_REG_RSI, returned.Slot)
			vas(context, VM_REG_RDI, call.Slot)
			vacopy(context, result.Size)
		default:
			vaoperation_operand(context, returned)
			vm_emit(context, VM_MOV, vm_frame(call.Slot, 0, 8), vm_reg(VM_REG_RAX, 8))
		}
	}
	vm_emit(context, VM_MOV, vm_reg(VM_REG_RSP, 8), vm_frame(call.Body.Slot, 0, 8))
	vajump(context, VM_JMP, context.InlineEnds[call])
}

// Codegen returns the assembly text of the program.
func Codegen(p *check.VProgram, verifyDebug bool) (string, error) {
	return program(p, verifyDebug)
}

// CodegenObject writes the ELF64 relocatable of the same placement that Codegen prints.
// With verifyDebug, both check the debug information of what they generate (debug.go); the
// check changes no output, so a normal compile skips it (--verify-debug, SCARPC_VERIFY_DEBUG=1).
func CodegenObject(p *check.VProgram, verifyDebug bool) ([]byte, error) {
	if !verifyDebug {
		vagenerate(p)
		return objectFile(place(p.Machine, p.Rodata, p.Data), p.Machine), nil
	}
	data, _, err := CodegenDebug(p)
	return data, err
}
