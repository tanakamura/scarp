// Frame layout: slots of locals and temporaries.
// Assign machine slots after semantic checking. Dynamic backing and
// returns_twice require fixed snapshots; scalar functions stage transiently.
package backend

import (
	"scarpc/base"
	"scarpc/check"
)

// vlower_slot: reserve a frame slot for ty.
func vlower_slot(lc *check.VLowerContext, qualifiedTy *check.Type) int {
	ty := check.Unqualified(qualifiedTy)
	slotType := check.Unqualified(ty)
	if ty.Kind == check.TYPE_STORAGE {
		slotType = ty.Target
	}
	size := slotType.Size
	alignment := slotType.Alignment
	if size < 8 {
		size = 8
	}
	if alignment < 8 {
		alignment = 8
	}
	function := lc.Function
	if alignment > function.FrameAlignment {
		function.FrameAlignment = alignment
	}
	end := base.AlignTo(lc.FrameOffset+size, alignment)
	if end > 2147480000 {
		panic("function frame exceeds implementation limit")
	}
	lc.FrameOffset = end
	return end
}

// SPEC-attribute-returns-twice, SPEC-memory-lifetime: stable frame slots preserve earlier operand snapshots and live storage addresses.
func vlower_program(context *check.VProgram) {
	types := context.Types
	frameAlignment := 16
	for _, declared := range types {
		complete := check.Unqualified(declared.Canonical)
		if complete != nil {
			if complete.Alignment > frameAlignment {
				frameAlignment = complete.Alignment
			}
		}
	}
	for _, function := range context.Functions {
		if function.ExternSymbol == "" {
			lc := new(check.VLowerContext)
			lc.Function = function
			lc.FrameOffset = 8
			function.FrameAlignment = frameAlignment
			for _, local := range function.Locals {
				local.Slot = vlower_slot(lc, local.Typ)
			}
			function.ReturnSlot = vlower_slot(lc, context.Primitives[check.TYPE_U64])
			function.PersistentStaging = 0
			for _, node := range function.CheckedNodes {
				ty := check.Unqualified(node.Type)
				stagedType := check.Unqualified(ty)
				if ty.Kind == check.TYPE_VIEW {
					stagedType = ty.Target
				}
				selectedType := check.Unqualified(stagedType)
				nodeKind := node.Kind
				if ty.Kind == check.TYPE_VIEW && selectedType.Kind == check.TYPE_VIEW {
					function.PersistentStaging = 1
				}
				if check.Vaggregate(selectedType) {
					function.PersistentStaging = 1
				}
				if nodeKind == check.NODE_CALL {
					calledType := check.Unqualified(node.FunctionType)
					if calledType.Attributes&2 != 0 {
						function.PersistentStaging = 1
					}
				}
				if ty.Kind == check.TYPE_VIEW {
					observed := check.Unqualified(ty.Target)
					if observed.Alignment > function.FrameAlignment {
						function.FrameAlignment = observed.Alignment
					}
				}
				if node.Kind == check.NODE_CALL {
					ft := check.Unqualified(node.FunctionType)
					plan := vabi(ft)
					if plan.StackAlign > function.FrameAlignment {
						function.FrameAlignment = plan.StackAlign
					}
				}
				if ty.Kind == check.TYPE_STORAGE {
					node.Slot = vlower_slot(lc, context.Primitives[check.TYPE_U64])
				} else {
					if !(ty.Kind == check.TYPE_FUNCTION && node.Kind == check.NODE_FUNCTION) {
						node.Slot = vlower_slot(lc, ty)
					}
				}
			}
			function.StackSize = base.AlignTo(lc.FrameOffset, function.FrameAlignment)
		}
	}
}

func vstack_align(context *check.VProgram, size int) int {
	function := context.CurrentFunction
	return base.AlignTo(size, function.FrameAlignment)
}

// vaepilogue (frame teardown and return).
func vaepilogue(context *check.VProgram) {
	origin := check.Origin{Role: ORIGIN_EPILOGUE}
	if context.Origin != nil {
		origin.Node = context.Origin.Node // a ret statement's epilogue belongs to it
	}
	defer vorigin(context, origin)()
	vm_emit(context, VM_MOV, vm_reg(VM_REG_RSP, 8), vm_frame(8, 0, 8))
	vm_frame_effect(context, check.FrameRule{Base: VM_REG_RSP, Offset: 16, SavedRBP: true})
	vm_emit(context, VM_POP, vm_reg(VM_REG_RBP, 8), nil)
	vm_frame_effect(context, entryFrame)
	vm_emit(context, VM_RET, nil, nil)
}
