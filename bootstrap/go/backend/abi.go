// System V AMD64 calling convention: how values are classified and passed.
// SysV eightbyte classification and register/stack placement. The checked
// source types are consumed directly, including recursive alignment checks.
package backend

import (
	"scarpc/base"
	"scarpc/check"
)

// vabi_values: zeroed class list of count entries.
func vabi_values(countValue int) []int {
	return make([]int, countValue)
}

func vabi_value_at(values []int, index int) int {
	return values[index]
}

func vabi_value_set(values []int, index int, value int) {
	values[index] = value
}

// SPEC-expression-extern, SPEC-float-interop: classify the declared types for the selected C ABI without implicit promotions.
func vclassify(qualifiedTy *check.Type, classes []int, offsetValue int) {
	ty := check.Unqualified(qualifiedTy)
	kind := ty.Kind
	if kind == check.TYPE_SLICE {
		vabi_value_set(classes, offsetValue/8, check.VABI_CLASS_INTEGER)
		vabi_value_set(classes, offsetValue/8+1, check.VABI_CLASS_INTEGER)
		return
	}
	if kind == check.TYPE_RECORD && ty.Enum {
		for at := 0; at < ty.Size; at += 8 {
			vabi_value_set(classes, (offsetValue+at)/8, check.VABI_CLASS_INTEGER)
		}
		return
	}
	if kind == check.TYPE_RECORD {
		for _, field := range ty.RecordFields {
			vclassify(field.Typ, classes, offsetValue+field.Offset)
		}
		return
	}
	if kind == check.TYPE_ARRAY {
		element := check.Unqualified(ty.Target)
		for j := 0; j < ty.FieldCount; j++ {
			vclassify(element, classes, offsetValue+j*element.Size)
		}
		return
	}
	chunk := offsetValue / 8
	classification := check.VABI_CLASS_INTEGER
	if kind == check.TYPE_F64 {
		classification = check.VABI_CLASS_SSE
	}
	if kind == check.TYPE_F32 {
		classification = check.VABI_CLASS_SSE
	}
	if vabi_value_at(classes, chunk) != check.VABI_CLASS_INTEGER {
		vabi_value_set(classes, chunk, classification)
	}
}

func vabi_memory(qualifiedTy *check.Type, offsetValue int) bool {
	ty := check.Unqualified(qualifiedTy)
	size := ty.Size
	alignment := ty.Alignment
	if size > 16 || alignment == 0 {
		return true
	}
	if offsetValue%alignment != 0 {
		return true
	}
	kind := ty.Kind
	if kind == check.TYPE_RECORD {
		for _, field := range ty.RecordFields {
			if vabi_memory(field.Typ, offsetValue+field.Offset) {
				return true
			}
		}
	}
	if kind == check.TYPE_ARRAY {
		element := check.Unqualified(ty.Target)
		for ai := 0; ai < ty.FieldCount; ai++ {
			if vabi_memory(element, offsetValue+ai*element.Size) {
				return true
			}
		}
	}
	return false
}

// vabi (SysV argument and result placement).
func vabi(qualifiedFt *check.Type) *check.VABIPlan {
	ft := check.Unqualified(qualifiedFt)
	plan := new(check.VABIPlan)
	args := []*check.VABILocation{}
	plan.Arguments = args
	result := check.Unqualified(ft.Result)
	gp := 0
	fp := 0
	stackBytes := 0
	stackAlignment := 16
	plan.ResultByRef = check.VABI_RESULT_DIRECT
	plan.StackBytes = 0
	plan.GpCount = 0
	plan.FpCount = 0
	if result.Kind != check.TYPE_VOID && vabi_memory(result, 0) {
		gp = 1
		plan.ResultByRef = check.VABI_RESULT_INDIRECT
	}
	resultClasses := vabi_values(2)
	plan.ResultClasses = resultClasses
	if plan.ResultByRef == check.VABI_RESULT_DIRECT && result.Kind != check.TYPE_VOID {
		vclassify(result, resultClasses, 0)
	}
	for _, parameter := range ft.Parameters {
		ty := check.Unqualified(parameter)
		location := new(check.VABILocation)
		location.IsStack = check.VABI_REGISTER
		location.StackOffset = 0
		args = append(args, location)
		plan.Arguments = args
		var regs []int
		location.Registers = regs
		size := ty.Size
		classes := vabi_values((size + 7) / 8)
		useStack := vabi_memory(ty, 0)
		needGp := 0
		needFp := 0
		if !useStack {
			vclassify(ty, classes, 0)
			for ci := 0; ci < (size+7)/8; ci++ {
				if vabi_value_at(classes, ci) == check.VABI_CLASS_INTEGER {
					needGp = needGp + 1
				}
				if vabi_value_at(classes, ci) == check.VABI_CLASS_SSE {
					needFp = needFp + 1
				}
			}
			useStack = gp+needGp > 6 || fp+needFp > 8
		}
		if useStack {
			argumentAlignment := ty.Alignment
			if argumentAlignment < 8 {
				argumentAlignment = 8
			}
			if argumentAlignment > stackAlignment {
				stackAlignment = argumentAlignment
			}
			stackBytes = base.AlignTo(stackBytes, argumentAlignment)
			location.IsStack = check.VABI_STACK
			location.StackOffset = stackBytes
			stackBytes = stackBytes + base.AlignTo(size, 8)
		} else {
			for ci := 0; ci < (size+7)/8; ci++ {
				reg := 0
				if vabi_value_at(classes, ci) == check.VABI_CLASS_INTEGER {
					gp = gp + 1
					reg = gp
				}
				if vabi_value_at(classes, ci) == check.VABI_CLASS_SSE {
					reg = fp + check.VABI_FP_REGISTER_BASE
					fp = fp + 1
				}
				location.Registers = append(location.Registers, reg)
			}
		}
	}
	plan.StackAlign = stackAlignment
	plan.StackBytes = base.AlignTo(stackBytes, stackAlignment)
	plan.GpCount = gp
	plan.FpCount = fp
	return plan
}
