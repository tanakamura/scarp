// Expression and statement checking over the AST (tree.go). It builds the
// checked Nodes that frame/lower and codegen consume, tracks local scopes
// and recovers from diagnostics per statement and per function.
package check

import (
	"fmt"
	"math/big"
	"math/bits"
	"scarpc/base"
	"scarpc/syntax"
	"slices"
	"strconv"
	"strings"
)

// vresolve_syntax_type resolves type syntax written inside a body.
func vresolve_syntax_type(fc *VCheckContext, t syntax.AstType) (*Type, error) {
	context := fc.Program
	context.TypeScope = fc.Function.TypeParams
	ty, err := vtype_of(context, vcheck_function_owner(fc), t)
	context.TypeScope = nil
	if err != nil {
		return nil, err
	}
	ty.Bare = fc.RecordType == t
	resolved, err := vresolve_type(context, ty)
	if err != nil {
		return nil, err
	}
	if resolved.Kind == TYPE_ARRAY {
		if err := vlayout(context, resolved, t.TypeToken()); err != nil {
			return nil, err
		}
	}
	return resolved, nil
}

// vliteral checks a non-integer literal against the type its position requires.
// SPEC-values-literals, SPEC-aggregate-strings, SPEC-float-literals.
func vliteral(fc *VCheckContext, e *syntax.Lit, want *Type) (*Node, error) {
	context := fc.Program
	owner := vcheck_function_owner(fc)
	token := e.Token
	switch e.Kind {
	case syntax.LIT_STR:
		charType := vtype_new(TYPE_CONST, "", owner, token)
		charType.Target = vprim(context, TYPE_U8)
		sliceType := vtype_new(TYPE_SLICE, "", owner, token)
		sliceType.Target = charType
		if err := vlayout(context, sliceType, token); err != nil {
			return nil, err
		}
		node := vnode_struct(fc, NODE_STRING, sliceType, token)
		return node, nil
	case syntax.LIT_TRUE, syntax.LIT_FALSE:
		node := vnode_struct(fc, NODE_LITERAL, vprim(context, TYPE_BOOL), token)
		if e.Kind == syntax.LIT_TRUE {
			node.Bits = 1
		}
		return node, nil
	case syntax.LIT_NULL:
		if want == nil {
			context.DiagnosticExpected = "pointer type"
			context.DiagnosticActual = "null literal"
			return nil, vf_fail(context, token, 205, "null literal needs a pointer context [SPEC-values-literals]")
		}
	case syntax.LIT_FLOAT, syntax.LIT_NAN, syntax.LIT_INF:
		if want == nil || !vfloat_type(vplain(want).Kind) {
			if want != nil {
				return nil, vd_mismatch_literal(context, token, want, "float literal")
			}
			return nil, vf_fail(context, token, 205, "float literal needs an f32 or f64 context; write the type [SPEC-float-literals]")
		}
	}
	node := vnode_struct(fc, NODE_LITERAL, want, token)
	value, err := vbits(context, token, want)
	if err != nil {
		return nil, err
	}
	node.Bits = value
	return node, nil
}

// vname selects a local, a function, a constant or external data.
// SPEC-symbol-namespaces, SPEC-symbol-access: locals shadow module names.
func vname(fc *VCheckContext, token *syntax.Token) (*Node, error) {
	context := fc.Program
	owner := vcheck_function_owner(fc)
	local, err := vlocal_find(fc, token)
	if err != nil {
		return nil, err
	}
	if local != nil {
		vrefer(context, token, local.Token)
		if local.Typ.Kind == TYPE_NAT {
			return nil, vd_abort(context)
		}
		storageType := vtype_new(TYPE_STORAGE, "", owner, token)
		storageType.Target = local.Typ
		reference := vnode_struct(fc, NODE_LOCAL, storageType, token)
		reference.Local = local
		return reference, nil
	}
	found, err := vlookup_expr(context, owner, token.Data, token)
	if err != nil {
		return nil, err
	}
	if function := found.Function; function != nil {
		if function.Signature.Kind == TYPE_NAT {
			return nil, vd_abort(context)
		}
		node := vnode_struct(fc, NODE_FUNCTION, function.Signature, token)
		node.Function = function
		return node, nil
	}
	value := found.Value
	if err := vnamed_value_resolve(context, value); err != nil {
		return nil, err
	}
	if value.Kind == VDECL_CONSTANT && value.Constant.TypeRef == nil {
		return nil, vf_fail(context, token, 205, token.Data+" is a C without a type: an integer literal, used where an integer type is required; it has no storage [SPEC-values-literals]")
	}
	declaredType := vnamed_value_type(value)
	if value.Kind == VDECL_GLOBAL {
		storageType := vtype_new(TYPE_STORAGE, "", owner, token)
		storageType.Target = declaredType
		node := vnode_struct(fc, NODE_GLOBAL, storageType, token)
		node.Global = value.Global
		return node, nil
	}
	node := vnode_struct(fc, NODE_LITERAL, vqualify(owner, declaredType, token), token)
	node.Bits = value.Constant.Bits
	node.Constant = value.Constant
	return node, nil
}

// vcheck_expr applies exactly one automatic view, except after ^ and for void results.
// SPEC-values-results.
// vcheck_expr checks an expression against want. One that fails is NaT (Not a Type) and
// checking goes on: its diagnostic is reported where it arose, and when a
// part of it was NaT already, the diagnostics it adds itself are consequences and are dropped.
func vcheck_expr(fc *VCheckContext, e syntax.AstExpr, want *Type) (*Node, error) {
	context := fc.Program
	nats, reported := fc.NaTs, len(context.Diagnostics)
	node, err := vcheck_expr_want(fc, e, want)
	if err == base.ErrDiagnostic {
		keep := -1
		switch {
		case vnat(want):
			keep = reported // a literal or a value checked against a NaT: no error of its own
		case fc.NaTs > nats:
			keep = fc.NaTDiagnostics
		}
		if keep >= 0 && len(context.Diagnostics) > keep {
			context.Silent += len(context.Diagnostics) - keep
			context.Diagnostics = context.Diagnostics[:keep]
		}
		node, err = vnat_node(fc, e.ExprToken()), nil
	}
	if err == nil && vnat(node.Type) {
		fc.NaTs++
		fc.NaTDiagnostics = len(context.Diagnostics)
	}
	return node, err
}

// vnat reports a type that is not known: NaT.
func vnat(ty *Type) bool {
	return ty != nil && Unqualified(ty).Kind == TYPE_NAT
}

func vnat_type(fc *VCheckContext, token *syntax.Token) *Type {
	return vtype_new(TYPE_NAT, "NaT", vcheck_function_owner(fc), token)
}

func vnat_node(fc *VCheckContext, token *syntax.Token) *Node {
	return vnode_struct(fc, NODE_LITERAL, vnat_type(fc, token), token)
}

func vcheck_expr_want(fc *VCheckContext, e syntax.AstExpr, want *Type) (*Node, error) {
	node, err := vcheck_expr_core(fc, e, want)
	if err != nil {
		return nil, err
	}
	if _, suppressed := e.(*syntax.NoView); suppressed {
		return node, nil
	}
	if node.Type.Kind == TYPE_FORWARD_RECORD {
		return node, vexpect_node(fc, node, want)
	}
	completed, err := vautoview(fc, node, e.ExprToken())
	if err != nil {
		return nil, err
	}
	if want != nil {
		if completed, err = vread(fc, completed, e.ExprToken()); err != nil {
			return nil, err
		}
	}
	return completed, vexpect_node(fc, completed, want)
}

// vget selects the value of the storage that place views: the operation @ writes.
func vget(fc *VCheckContext, place *Node, stored *Type, token *syntax.Token) (*Node, error) {
	if err := vlayout(fc.Program, stored.Target, token); err != nil {
		return nil, err
	}
	node := vnode_struct(fc, NODE_DEREF, stored.Target, token)
	node.Value = place
	return node, nil
}

// vread is the conversion from storage T to T: where a value is required, a view of storage reads
// it. Everything else, a function among them, stays as it is. SPEC-values-access.
func vread(fc *VCheckContext, node *Node, token *syntax.Token) (*Node, error) {
	view := vplain(node.Type)
	if view.Kind != TYPE_VIEW || view.Target.Kind != TYPE_STORAGE || view.Target.Target.Kind == TYPE_FUNCTION {
		return node, nil
	}
	value, err := vget(fc, node, view.Target, token)
	if err != nil {
		return nil, err
	}
	return vautoview(fc, value, token)
}

// vderef selects the target of a pointer value. SPEC-values-access.
func vderef(fc *VCheckContext, operand *Node, token *syntax.Token) (*Node, error) {
	context := fc.Program
	owner := vcheck_function_owner(fc)
	observed, err := vobserved_type(context, token, operand.Type, "SPEC-values-access")
	if err != nil {
		return nil, err
	}
	pointer := vplain(observed)
	if pointer.Kind != TYPE_PTR {
		return nil, vd_constraint(context, token, "data pointer", operand.Type, "SPEC-values-access")
	}
	pointee := pointer.Target
	if pointee.Kind == TYPE_VOID {
		return nil, vf_fail(context, token, 205, "cannot dereference *void [SPEC-values-access]")
	}
	selected := pointee
	if pointee.Kind != TYPE_FUNCTION {
		selected = vtype_new(TYPE_STORAGE, "", owner, token)
		selected.Target = pointee
	}
	node := vnode_struct(fc, NODE_DEREF, selected, token)
	node.Value = operand
	return node, nil
}

// vcheck_value checks an operand that is a value whatever its own type is.
func vcheck_value(fc *VCheckContext, e syntax.AstExpr) (*Node, error) {
	node, err := vcheck_expr(fc, e, nil)
	if err != nil {
		return nil, err
	}
	return vread(fc, node, e.ExprToken())
}

// vvalue checks an operand whose own type decides the operation and returns its value type.
func vvalue(fc *VCheckContext, e syntax.AstExpr, spec string) (*Node, *Type, error) {
	node, err := vcheck_value(fc, e)
	if err != nil {
		return nil, nil, err
	}
	if vnat(node.Type) {
		return node, node.Type, nil
	}
	observed, err := vobserved_type(fc.Program, e.ExprToken(), node.Type, spec)
	if err != nil {
		return nil, nil, err
	}
	if observed.Kind == TYPE_STORAGE {
		return nil, nil, vf_fail(fc.Program, e.ExprToken(), 501, "function type is not a data value [SPEC-values-access]")
	}
	return node, vplain(observed), nil
}

func vcheck_expr_core(fc *VCheckContext, e syntax.AstExpr, want *Type) (*Node, error) {
	context := fc.Program
	owner := vcheck_function_owner(fc)
	token := e.ExprToken()
	if value, ok, err := vconst_int(fc, e); err != nil {
		return nil, err
	} else if ok {
		if want == nil {
			if name, ok := e.(*syntax.Name); ok {
				return nil, vf_fail(context, token, 205, name.Token.Data+" is a C without a type: an integer literal, which takes its type from its position and has no storage [SPEC-values-literals]")
			}
			return nil, vf_fail(context, token, 205, "integer literal needs a type context [SPEC-values-literals]")
		}
		return vint_literal(fc, token, value, want)
	}
	switch e := e.(type) {
	case *syntax.Lit:
		return vliteral(fc, e, want)
	case *syntax.Name:
		if ty, variant, err := vvariant(fc, e.Token); err != nil {
			return nil, err
		} else if variant != nil {
			return vcheck_variant(fc, ty, variant, nil, want, e.Token)
		}
		return vname(fc, e.Token)
	case *syntax.NoView:
		operand, err := vcheck_value(fc, e.Operand)
		if err != nil {
			return nil, err
		}
		if operand.Kind == NODE_AUTOVIEW {
			Vfate(fc.Program, operand, FATE_VIEW)
			operand = operand.Value
		}
		node := vnode_struct(fc, NODE_SUPPRESS_VIEW, operand.Type, token)
		node.Value = operand
		if want != nil {
			if node, err = vread(fc, node, token); err != nil {
				return nil, err
			}
		}
		return node, vexpect_node(fc, node, want)
	case *syntax.AddrOf:
		place, err := vcheck_expr(fc, e.Operand, nil)
		if err != nil {
			return nil, err
		}
		placeType := place.Type
		if place.Kind == NODE_AUTOVIEW {
			Vfate(fc.Program, place, FATE_VIEW)
			place = place.Value
		}
		if place.Kind == NODE_FUNCTION {
			if place.Function.TypeParams != nil {
				return nil, vf_fail(context, token, 501, "a generic function has no single type; call it [SPEC-types-generics]")
			}
			Vfate(fc.Program, place, FATE_FOLDED)
			pointer := vpointer(owner, placeType.Target.Target, token)
			node := vnode_struct(fc, NODE_FUNCTION_ADDRESS, pointer, token)
			node.Function = place.Function
			return node, nil
		}
		viewed, err := vobserved_type(context, token, placeType, "SPEC-values-access")
		if err != nil {
			return nil, err
		}
		if viewed.Kind != TYPE_STORAGE {
			return nil, vd_constraint(context, token, "storage", placeType, "SPEC-values-access")
		}
		node := vnode_struct(fc, NODE_ADDRESS, vpointer(owner, viewed.Target, token), token)
		node.Value = place
		return node, nil
	case *syntax.Deref:
		operand, err := vcheck_value(fc, e.Operand)
		if err != nil {
			return nil, err
		}
		return vderef(fc, operand, token)
	case *syntax.ViewOf:
		operand, err := vcheck_expr(fc, e.Operand, nil)
		if err != nil {
			return nil, err
		}
		if _, err := vobserved_type(context, token, operand.Type, "SPEC-values-access"); err != nil {
			return nil, err
		}
		return operand, nil
	case *syntax.Get:
		place, err := vcheck_expr(fc, e.Operand, nil)
		if err != nil {
			return nil, err
		}
		stored, err := vobserved_type(context, token, place.Type, "SPEC-values-access")
		if err != nil {
			return nil, err
		}
		if stored.Kind != TYPE_STORAGE {
			return nil, vd_constraint(context, token, "storage", stored, "SPEC-values-access")
		}
		return vget(fc, place, stored, token)
	case *syntax.Call:
		return vcheck_call(fc, e, want)
	case *syntax.SliceLit:
		return vcheck_slice_literal(fc, e)
	case *syntax.RecordLit:
		return vcheck_record(fc, e, want)
	case *syntax.TupleLit:
		return vcheck_tuple(fc, e, want)
	case *syntax.Zero:
		ty, err := vresolve_syntax_type(fc, e.Type)
		if err != nil {
			return nil, err
		}
		if err := vlayout(context, ty, token); err != nil {
			return nil, err
		}
		if vcontains_view(ty) {
			return nil, vf_fail(context, token, 501, "zero cannot initialize a type containing view data [SPEC-values-copy]")
		}
		return vnode_struct(fc, NODE_ZERO, ty, token), nil
	case *syntax.Field:
		base, err := vcheck_expr(fc, e.Base, nil)
		if err != nil {
			return nil, err
		}
		var node *Node
		for i, member := range e.Path {
			if node, err = vfield_select(fc, base, member, token); err != nil {
				return nil, err
			}
			if i+1 < len(e.Path) {
				if base, err = vautoview(fc, node, token); err != nil {
					return nil, err
				}
			}
		}
		return node, nil
	case *syntax.Index:
		return vcheck_index(fc, e)
	case *syntax.Subslice:
		base, err := vcheck_value(fc, e.Base)
		if err != nil {
			return nil, err
		}
		observed, err := vobserved_type(context, token, base.Type, "SPEC-aggregate-subslice")
		if err != nil {
			return nil, err
		}
		source := vplain(observed)
		if source.Kind != TYPE_SLICE {
			return nil, vd_constraint(context, token, "view slice", base.Type, "SPEC-aggregate-subslice")
		}
		result := vtype_new(TYPE_SLICE, "", owner, token)
		result.Target = source.Target
		if _, err := vresolve_type(context, result); err != nil {
			return nil, err
		}
		if err := vlayout(context, result, token); err != nil {
			return nil, err
		}
		node := vnode_struct(fc, NODE_SUBSLICE, result, token)
		node.Base = base
		if node.First, err = vindex_operand(fc, e.Start, false); err != nil {
			return nil, err
		}
		if node.Last, err = vindex_operand(fc, e.End, false); err != nil {
			return nil, err
		}
		return node, nil
	case *syntax.PtrCast:
		target, err := vresolve_syntax_type(fc, e.Target)
		if err != nil {
			return nil, err
		}
		value, err := vaddress_literal(fc, e.Operand, token)
		if err != nil {
			return nil, err
		}
		var observed *Type
		if value != nil {
			observed = value.Type
		} else {
			if value, err = vcheck_value(fc, e.Operand); err != nil {
				return nil, err
			}
			if observed, err = vobserved_type(context, token, value.Type, "SPEC-memory-pointers"); err != nil {
				return nil, err
			}
		}
		source, targetPlain := vplain(observed), vplain(target)
		if targetPlain.Kind != TYPE_PTR {
			return nil, vd_constraint(context, e.Target.TypeToken(), "data pointer", target, "SPEC-memory-pointers")
		}
		// An address, as cvt(usize, p) gives it (V2-pointer-address).
		address := source.Kind == TYPE_U64 && !source.Enum
		if source.Kind != TYPE_PTR && !address {
			return nil, vd_constraint(context, token, "data pointer or usize", value.Type, "SPEC-memory-pointers")
		}
		if !address && (vplain(targetPlain.Target).Kind == TYPE_FUNCTION || vplain(source.Target).Kind == TYPE_FUNCTION) {
			return nil, vf_fail(context, token, 501, "ptrcast converts no function pointer; one is made from an address, a usize [SPEC-memory-pointers]")
		}
		node := vnode_struct(fc, NODE_CAST, target, token)
		node.Value = value
		return node, nil
	case *syntax.Offset:
		base, err := vcheck_value(fc, e.Pointer)
		if err != nil {
			return nil, err
		}
		observed, err := vobserved_type(context, token, base.Type, "SPEC-memory-pointers")
		if err != nil {
			return nil, err
		}
		pointer := vplain(observed)
		if pointer.Kind != TYPE_PTR {
			return nil, vf_fail(context, token, 501, "offset requires a pointer value [SPEC-memory-pointers]")
		}
		if err := vlayout(context, pointer.Target, token); err != nil {
			return nil, err
		}
		node := vnode_struct(fc, NODE_OFFSET, pointer, token)
		node.Base = base
		if node.Index, err = vindex_operand(fc, e.Count, true); err != nil {
			return nil, err
		}
		return node, nil
	case *syntax.SizeOf, *syntax.AlignOf:
		var written syntax.AstType
		if s, ok := e.(*syntax.SizeOf); ok {
			written = s.Type
		} else {
			written = e.(*syntax.AlignOf).Type
		}
		measured, err := vresolve_syntax_type(fc, written)
		if err != nil {
			return nil, err
		}
		if err := vlayout(context, measured, token); err != nil {
			return nil, err
		}
		node := vnode_struct(fc, NODE_LITERAL, vprim(context, TYPE_U64), token)
		node.Bits = uint64(measured.Size)
		if _, ok := e.(*syntax.AlignOf); ok {
			node.Bits = uint64(measured.Alignment)
		}
		return node, nil
	case *syntax.Cvt:
		return vcheck_cvt(fc, e)
	case *syntax.Unary:
		return vcheck_unary(fc, e, want)
	case *syntax.Binary:
		return vcheck_binary(fc, e)
	}
	panic("unknown expression")
}

// vcheck_call checks callee storage, arity and copied argument types.
// SPEC-call-evaluation.
func vcheck_call(fc *VCheckContext, e *syntax.Call, want *Type) (*Node, error) {
	context := fc.Program
	token := e.Token
	if name, ok := e.Callee.(*syntax.Name); ok {
		if ty, variant, err := vvariant(fc, name.Token); err != nil {
			return nil, err
		} else if variant != nil {
			if e.Inline {
				return nil, vf_fail(context, token, 502, name.Token.Data+" is a variant, not a function with attr(inline) [SPEC-attribute-inline]")
			}
			return vcheck_variant(fc, ty, variant, e.Args, want, token)
		}
		if name.Token.Data == "mmio_read" || name.Token.Data == "mmio_write" {
			if builtin, err := vundeclared(fc, name.Token); err != nil {
				return nil, err
			} else if builtin {
				return vcheck_mmio(fc, e, name.Token.Data == "mmio_write")
			}
		}
	}
	target, err := vcheck_expr(fc, e.Callee, nil)
	if err != nil {
		return nil, err
	}
	callee, err := vobserved_type(context, token, target.Type, "SPEC-call-evaluation")
	if err != nil {
		return nil, err
	}
	if callee.Kind != TYPE_STORAGE || callee.Target.Kind != TYPE_FUNCTION {
		return nil, vd_constraint(context, token, "callable function reference", target.Type, "SPEC-call-evaluation")
	}
	callType := callee.Target
	variadic := callType.Attributes&syntax.ATTR_VARIADIC != 0
	if len(e.Args) != len(callType.Parameters) && !(variadic && len(e.Args) > len(callType.Parameters)) {
		return nil, vf_fail(context, token, 502, "call argument count mismatch [SPEC-call-evaluation]")
	}
	selected := target
	if target.Kind == NODE_AUTOVIEW {
		selected = target.Value
	}
	var inferred []*Node
	if selected.Kind == NODE_FUNCTION && selected.Function.TypeParams != nil {
		if callType, inferred, err = vinfer_call(fc, e, selected.Function, want); err != nil || callType == nil {
			return vnat_node(fc, token), err
		}
	}
	node := vnode_struct(fc, NODE_CALL, callType.Result, token)
	if target != selected {
		Vfate(fc.Program, target, FATE_VIEW)
	}
	if e.Inline && (selected.Kind != NODE_FUNCTION || !selected.Function.Inline) {
		what := "the callee is not a function"
		if selected.Kind == NODE_FUNCTION {
			what = selected.Function.Name + " has no attr(inline)"
		}
		return nil, vf_fail(context, token, 502, "inline call: "+what+"; inline calls only an F declared with attr(inline) [SPEC-attribute-inline]")
	}
	if selected.Kind == NODE_FUNCTION {
		node.Function = selected.Function
		Vfate(fc.Program, selected, FATE_CALL_TARGET)
	} else {
		node.Callee = selected
		node.Flags = 1
	}
	node.FunctionType = callType
	for i, parameter := range callType.Parameters {
		// A NaT argument is reported where it arose; the call still has its result type.
		var argument *Node
		if inferred != nil && inferred[i] != nil {
			argument, err = vconvert(fc, inferred[i], parameter, e.Args[i].ExprToken())
		} else {
			argument, err = vcheck_expr(fc, e.Args[i], parameter)
		}
		if err != nil {
			return nil, err
		}
		node.Arguments = append(node.Arguments, argument)
	}
	if variadic {
		// The call passes its own list: the fixed parameters and the type of each further argument.
		site := *callType
		site.Parameters = append([]*Type{}, callType.Parameters...)
		for _, arg := range e.Args[len(callType.Parameters):] {
			argument, ty, err := vvariadic_argument(fc, arg)
			if err != nil {
				return nil, err
			}
			node.Arguments = append(node.Arguments, argument)
			site.Parameters = append(site.Parameters, ty)
		}
		node.FunctionType = &site
	}
	if e.Inline {
		return vinline_call(fc, node)
	}
	return node, nil
}

// vundeclared reports that the program gives the name of token no meaning where it stands: the names of the
// language's own operations that version 1 leaves to the program (docs/language_v2/mmio.md).
func vundeclared(fc *VCheckContext, token *syntax.Token) (bool, error) {
	local, err := vlocal_find(fc, token)
	if err != nil || local != nil {
		return false, err
	}
	found, err := vfindpath(fc.Program, vcheck_function_owner(fc), token.Data, VSPACE_VALUE, token)
	return found == nil, err
}

// vcheck_mmio checks mmio_read(p) and mmio_write(p, x).
func vcheck_mmio(fc *VCheckContext, e *syntax.Call, writes bool) (*Node, error) {
	context := fc.Program
	token := e.Token
	if e.Inline {
		return nil, vf_fail(context, token, 502, "mmio_read and mmio_write are no F, for inline to expand [V2-mmio]")
	}
	if writes && len(e.Args) != 2 {
		return nil, vf_fail(context, token, 502, "mmio_write takes a pointer and the value to write [V2-mmio]")
	}
	if !writes && len(e.Args) != 1 {
		return nil, vf_fail(context, token, 502, "mmio_read takes a pointer [V2-mmio]")
	}
	pointer, err := vcheck_value(fc, e.Args[0])
	if err != nil {
		return nil, err
	}
	if vnat(pointer.Type) {
		return vnat_node(fc, token), nil
	}
	observed, err := vobserved_type(context, token, pointer.Type, "V2-mmio")
	if err != nil {
		return nil, err
	}
	source := vplain(observed)
	if source.Kind != TYPE_PTR {
		return nil, vd_constraint(context, token, "data pointer", pointer.Type, "V2-mmio")
	}
	valueType := vplain(source.Target)
	if valueType.Enum || !vnumeric_type(valueType.Kind) && valueType.Kind != TYPE_PTR {
		return nil, vf_fail(context, token, 501, "one access is of a number or a pointer, not of "+strings.TrimRight(VdTypeName(valueType), "\x00")+" [V2-mmio]")
	}
	var value *Node
	result := valueType
	if writes {
		if source.Target.Kind == TYPE_CONST {
			return nil, vf_fail(context, token, 501, "mmio_write through a pointer to const [V2-mmio]")
		}
		if value, err = vcheck_expr(fc, e.Args[1], valueType); err != nil {
			return nil, err
		}
		result = vprim(context, TYPE_VOID)
	}
	node := vnode_struct(fc, NODE_MMIO, result, token)
	node.Left, node.Right, node.OperandType = pointer, value, valueType
	return node, nil
}

// vvariadic_argument checks an argument after the fixed parameters of a call written with ...:
// a value of a type that C passes unpromoted. An integer literal takes the type let gives it,
// a floating literal f64. SPEC-call-variadic.
func vvariadic_argument(fc *VCheckContext, arg syntax.AstExpr) (*Node, *Type, error) {
	context := fc.Program
	if literal, ok := arg.(*syntax.Lit); ok && (literal.Kind == syntax.LIT_FLOAT || literal.Kind == syntax.LIT_NAN || literal.Kind == syntax.LIT_INF) {
		ty := vprim(context, TYPE_F64)
		node, err := vcheck_expr(fc, arg, ty)
		return node, ty, err
	}
	ty, node, err := vbinding_type(fc, nil, arg)
	if err != nil {
		return nil, nil, err
	}
	switch vplain(ty).Kind {
	case TYPE_I32, TYPE_U32, TYPE_I64, TYPE_U64, TYPE_F64, TYPE_PTR:
		return node, vplain(ty), nil
	}
	return nil, nil, vf_fail(context, arg.ExprToken(), 501, "an argument for ... is i32, u32, i64, u64, isize, usize, f64 or a pointer; convert it with cvt [SPEC-call-variadic]")
}

// vinfer_call finds the type arguments of a call of a generic function, from the type its position
// requires and from its arguments, and returns the function's type for them. The arguments it had
// to check for that come back by position; a literal takes its type from the parameter instead.
// There is no type when an argument was already reported. SPEC-types-generics.
func vinfer_call(fc *VCheckContext, e *syntax.Call, function *VFunction, want *Type) (*Type, []*Node, error) {
	context := fc.Program
	binds := map[*Type]*Type{}
	for _, param := range function.TypeParams {
		binds[param] = nil
	}
	signature := function.Signature
	if want != nil && !vnat(want) {
		vunify(signature.Result, want, binds)
	}
	checked := make([]*Node, len(e.Args))
	reported := false
	for i, parameter := range signature.Parameters {
		if _, literal := e.Args[i].(*syntax.Lit); literal || !vunbound(parameter, binds) {
			continue
		}
		argument, err := vcheck_expr(fc, e.Args[i], nil)
		if err != nil {
			return nil, nil, err
		}
		checked[i] = argument
		value := vplain(argument.Type)
		if vnat(argument.Type) || value.Kind != TYPE_VIEW {
			reported = true
			continue
		}
		value = value.Target
		if value.Kind == TYPE_STORAGE {
			value = value.Target
		}
		vunify(parameter, value, binds)
	}
	if reported {
		return nil, nil, nil
	}
	for _, param := range function.TypeParams {
		if binds[param] == nil {
			return nil, nil, vf_fail(context, e.Token, 205, "type parameter "+param.Name+" of "+function.Name+
				" is not inferred; give the binding its type, as in let v: Vec[T] = ... [SPEC-types-generics]")
		}
	}
	instance := vsubst(signature, binds)
	for _, parameter := range instance.Parameters {
		if err := vlayout(context, parameter, e.Token); err != nil {
			return nil, nil, err
		}
	}
	if instance.Result.Kind != TYPE_VOID {
		if err := vlayout(context, instance.Result, e.Token); err != nil {
			return nil, nil, err
		}
	}
	return instance, checked, nil
}

// vconvert makes a value checked without a required type fit the type required.
func vconvert(fc *VCheckContext, node *Node, want *Type, token *syntax.Token) (*Node, error) {
	read, err := vread(fc, node, token)
	if err != nil {
		return nil, err
	}
	return read, vexpect_node(fc, read, want)
}

// vcheck_slice_literal copies elements into fresh block-lifetime backing.
// SPEC-aggregate-array-literals.
func vcheck_slice_literal(fc *VCheckContext, e *syntax.SliceLit) (*Node, error) {
	context := fc.Program
	token := e.Token
	element, err := vresolve_syntax_type(fc, e.Elem)
	if err != nil {
		return nil, err
	}
	if err := vlayout(context, element, token); err != nil {
		return nil, err
	}
	sliceType := vtype_new(TYPE_SLICE, "", vcheck_function_owner(fc), token)
	sliceType.Target = element
	if _, err := vresolve_type(context, sliceType); err != nil {
		return nil, err
	}
	if err := vlayout(context, sliceType, token); err != nil {
		return nil, err
	}
	plain := vplain(element)
	backing := 0
	if len(e.Elems) > 0 {
		if err := vlayout(context, plain, token); err != nil {
			return nil, err
		}
		high, product := bits.Mul64(uint64(len(e.Elems)), uint64(plain.Size))
		if high != 0 || product > 1<<63-1 {
			return nil, vf_fail(context, token, 205, "slice literal backing exceeds usize [SPEC-types-layout, SPEC-aggregate-array-literals]")
		}
		if backing, err = vlayout_align(context, int(product), 16, token); err != nil {
			return nil, err
		}
	}
	node := vnode_struct(fc, NODE_ARRAY_LITERAL, sliceType, token)
	node.BackingBytes = backing
	node.Count = len(e.Elems)
	for _, element := range e.Elems {
		value, err := vcheck_expr(fc, element, plain)
		if err != nil {
			return nil, err
		}
		node.Values = append(node.Values, value)
	}
	return node, nil
}

// vcheck_record initializes every field once, in written order.
// SPEC-values-copy, SPEC-aggregate-slices.
func vcheck_record(fc *VCheckContext, e *syntax.RecordLit, want *Type) (*Node, error) {
	context := fc.Program
	token := e.Token
	fc.RecordType = e.Type
	ty, err := vresolve_syntax_type(fc, e.Type)
	fc.RecordType = nil
	if err != nil {
		return nil, err
	}
	if ty.TypeParams != nil {
		// A generic record takes its arguments from the type its position requires.
		if want == nil || vplain(want).Generic != ty {
			return nil, vf_fail(context, token, 205, "this record literal needs the type arguments of "+ty.Name+" from its position [SPEC-types-generics]")
		}
		ty = vplain(want)
	}
	if err := vlayout(context, ty, token); err != nil {
		return nil, err
	}
	plain := vplain(ty)
	if plain.Kind != TYPE_RECORD && plain.Kind != TYPE_SLICE {
		return nil, vd_constraint(context, token, "record", ty, "SPEC-values-copy, SPEC-aggregate-slices")
	}
	node := vnode_struct(fc, NODE_RECORD, ty, token)
	var seen []*VField
	for _, init := range e.Inits {
		field := vfield_find(plain.RecordFields, init.Name.Data)
		if field == nil {
			return nil, vf_fail(context, init.Name, 503, "unknown record field [SPEC-values-copy]")
		}
		vrefer(context, init.Name, field.Token)
		for _, previous := range seen {
			if previous == field {
				return nil, vf_fail(context, init.Name, 503, "duplicate record field [SPEC-values-copy]")
			}
		}
		seen = append(seen, field)
		value, err := vcheck_expr(fc, init.Value, field.Typ)
		if err != nil {
			return nil, err
		}
		node.RecordInitializers = append(node.RecordInitializers, &VRecordInitializer{Value: value, Field: field})
	}
	if plain.Union {
		if len(seen) != 1 {
			return nil, vf_fail(context, token, 503, "a union literal sets exactly one field [SPEC-types-unions]")
		}
	} else if len(seen) != len(plain.RecordFields) {
		return nil, vf_fail(context, token, 503, "record must initialize every field [SPEC-values-copy]")
	}
	return node, nil
}

// vcheck_tuple makes a tuple: a record of the tuple type its position requires, or else of the types of
// its elements, inferred as a let infers (SPEC-types-tuples).
func vcheck_tuple(fc *VCheckContext, e *syntax.TupleLit, want *Type) (*Node, error) {
	context := fc.Program
	generic := vtuple(context, len(e.Elems))
	var values []*Node
	ty := want
	if want != nil {
		ty = vplain(want)
	}
	if want == nil || ty.Generic != generic {
		var args []*Type
		for _, elem := range e.Elems {
			if literal, ok := elem.(*syntax.Lit); ok && (literal.Kind == syntax.LIT_FLOAT || literal.Kind == syntax.LIT_NULL || literal.Kind == syntax.LIT_NAN || literal.Kind == syntax.LIT_INF) {
				return nil, vf_fail(context, elem.ExprToken(), 205, "the type of this element is not inferred; give the tuple its type, as in let t: (A, B) = (a, b) [SPEC-types-tuples]")
			}
			arg, value, err := vbinding_type(fc, nil, elem)
			if err != nil {
				return nil, err
			}
			args, values = append(args, arg), append(values, value)
		}
		ty = vinstance(generic, args)
	}
	if err := vlayout(context, ty, e.Token); err != nil {
		return nil, err
	}
	node := vnode_struct(fc, NODE_RECORD, ty, e.Token)
	for i, field := range ty.RecordFields {
		value := (*Node)(nil)
		if values != nil {
			value = values[i]
		} else {
			var err error
			if value, err = vcheck_expr(fc, e.Elems[i], field.Typ); err != nil {
				return nil, err
			}
		}
		node.RecordInitializers = append(node.RecordInitializers, &VRecordInitializer{Value: value, Field: field})
	}
	return node, nil
}

// vvariant finds the enum and the variant a path names, or nothing when it names something else.
func vvariant(fc *VCheckContext, token *syntax.Token) (*Type, *VField, error) {
	context := fc.Program
	cut := strings.LastIndex(token.Data, "::")
	if cut < 0 {
		return nil, nil, nil
	}
	found, err := vfindpath(context, vcheck_function_owner(fc), token.Data[:cut], VSPACE_TYPE, token)
	if err != nil || found == nil {
		return nil, nil, err
	}
	ty, err := vresolve_type(context, found.Type)
	if err != nil {
		return nil, nil, err
	}
	if ty = vplain(ty); !ty.Enum {
		return nil, nil, nil
	}
	variant := vfield_find(ty.Variants, token.Data[cut+2:])
	if variant == nil {
		return nil, nil, vf_fail(context, token, 503, "unknown variant of "+ty.Name+" [SPEC-types-enums]")
	}
	vrefer(context, token, variant.Token)
	return ty, variant, nil
}

// vcheck_variant makes a value of a variant: the tag and its data (SPEC-types-enums). The arguments
// of a generic enum come from the type the position requires, then from the data.
func vcheck_variant(fc *VCheckContext, ty *Type, variant *VField, args []syntax.AstExpr, want *Type, token *syntax.Token) (*Node, error) {
	context := fc.Program
	if (len(args) == 1) != (variant.TypeRef != nil) || len(args) > 1 {
		return nil, vf_fail(context, token, 501, "a variant takes its one datum, and one without data takes none [SPEC-types-enums]")
	}
	var checked *Node
	if ty.TypeParams != nil {
		if want != nil && vplain(want).Generic == ty {
			ty = vplain(want)
		} else {
			binds := map[*Type]*Type{}
			for _, param := range ty.TypeParams {
				binds[param] = nil
			}
			if len(args) == 1 {
				declared, err := vresolve_type(context, variant.TypeRef)
				if err != nil {
					return nil, err
				}
				node, value, err := vvalue(fc, args[0], "SPEC-types-enums")
				if err != nil {
					return nil, err
				}
				checked = node
				vunify(declared, value, binds)
			}
			typeArgs := make([]*Type, len(ty.TypeParams))
			for i, param := range ty.TypeParams {
				if typeArgs[i] = binds[param]; typeArgs[i] == nil {
					return nil, vf_fail(context, token, 205, "type parameter "+param.Name+" of "+ty.Name+" is not inferred; give this value a typed position [SPEC-types-enums]")
				}
			}
			ty = vinstance(ty, typeArgs)
		}
	}
	if err := vlayout(context, ty, token); err != nil {
		return nil, err
	}
	node := vnode_struct(fc, NODE_RECORD, ty, token)
	tag, err := vint_literal(fc, token, big.NewInt(int64(variant.Tag)), vprim(context, TYPE_U64))
	if err != nil {
		return nil, err
	}
	node.RecordInitializers = append(node.RecordInitializers, &VRecordInitializer{Value: tag, Field: ty.RecordFields[0]})
	if len(args) == 1 {
		field := vfield_find(ty.RecordFields, "$"+variant.Name)
		value := checked
		if value != nil {
			value, err = vconvert(fc, value, field.Typ, args[0].ExprToken())
		} else {
			value, err = vcheck_expr(fc, args[0], field.Typ)
		}
		if err != nil {
			return nil, err
		}
		node.RecordInitializers = append(node.RecordInitializers, &VRecordInitializer{Value: value, Field: field})
	}
	return node, nil
}

// vcheck_match checks a match as what it means (SPEC-flow-match): a local for the value, then one
// if for each case, whose body begins with the let of its binding. The local's type decides
// whether that let copies the data or takes its address.
func vcheck_match(fc *VCheckContext, s *syntax.Match) (*Node, error) {
	context := fc.Program
	token := s.Token
	result := vnode_struct(fc, NODE_BLOCK, vprim(context, TYPE_VOID), token)
	initial := len(fc.Locals)
	defer func() {
		for i := initial; i < len(fc.Locals); i++ {
			fc.Locals[i].Active = 0
		}
	}()
	named := func(data string, at *syntax.Token) *syntax.Token {
		copied := *at
		copied.Data = data
		return &copied
	}
	matched := named("$match", token)
	let, err := vcheck_stmt_inner(fc, &syntax.Let{Token: token, Name: matched, Init: s.Value})
	if err != nil {
		return nil, err
	}
	result.Statements = append(result.Statements, let)
	valueType := vplain(let.Local.Typ)
	if vnat(valueType) {
		return result, nil
	}
	enum, pointer := valueType, false
	if enum.Kind == TYPE_PTR {
		enum, pointer = vplain(enum.Target), true
	}
	if !enum.Enum {
		return nil, vd_constraint(context, s.Value.ExprToken(), "enum or pointer to an enum", let.Local.Typ, "SPEC-flow-match")
	}
	if err := vlayout(context, enum, token); err != nil {
		return nil, err
	}
	var seen []string
	tags := make([]int, len(s.Cases))
	blocks := make([]*syntax.AstBlock, len(s.Cases))
	for i, c := range s.Cases {
		owner, variant, err := vvariant(fc, c.Variant)
		if err != nil {
			return nil, err
		}
		if variant == nil || (owner != enum && owner != enum.Generic) {
			return nil, vf_fail(context, c.Variant, 501, "this case is not a variant of "+enum.Name+" [SPEC-flow-match]")
		}
		if slices.Contains(seen, variant.Name) {
			return nil, vf_fail(context, c.Variant, 501, "repeated case [SPEC-flow-match]")
		}
		seen = append(seen, variant.Name)
		tags[i] = variant.Tag
		body := c.Body.Stmts
		if c.Binding != nil {
			if variant.TypeRef == nil {
				return nil, vf_fail(context, c.Binding, 501, "this variant has no data to bind [SPEC-flow-match]")
			}
			data := syntax.AstExpr(&syntax.Field{Token: c.Binding, Base: &syntax.Name{Token: matched}, Path: []*syntax.Token{named("$"+variant.Name, c.Binding)}})
			if pointer {
				data = &syntax.AddrOf{Token: c.Binding, Operand: data}
			}
			body = append([]syntax.AstStmt{&syntax.Let{Token: c.Binding, Name: c.Binding, Init: data}}, body...)
		}
		blocks[i] = &syntax.AstBlock{Token: c.Body.Token, Stmts: body}
	}
	var missing []string
	for _, variant := range enum.Variants {
		if !slices.Contains(seen, variant.Name) {
			missing = append(missing, variant.Name)
		}
	}
	statement := syntax.AstStmt(&syntax.TrapStmt{Token: token})
	if s.Orelse != nil {
		if missing == nil {
			return nil, vf_fail(context, s.Orelse.Token, 501, "every variant has a case, so this else is never reached [SPEC-flow-match]")
		}
		statement = &syntax.Nested{Token: s.Orelse.Token, Body: s.Orelse}
	} else if missing != nil {
		return nil, vf_fail(context, token, 501, "this match has no case for "+strings.Join(missing, ", ")+" [SPEC-flow-match]")
	}
	for i := len(s.Cases) - 1; i >= 0; i-- {
		at := s.Cases[i].Variant
		literal := *at
		literal.Kind, literal.Data = syntax.TOKEN_INTEGER, strconv.Itoa(tags[i])
		tag := &syntax.Field{Token: at, Base: &syntax.Name{Token: matched}, Path: []*syntax.Token{named("$tag", at)}}
		statement = &syntax.If{Token: at, Cond: &syntax.Binary{Token: at, Op: syntax.OP_EQ, Lhs: tag, Rhs: &syntax.Lit{Token: &literal, Kind: syntax.LIT_INT}},
			Then: blocks[i], Orelse: &syntax.AstBlock{Token: at, Stmts: []syntax.AstStmt{statement}}}
	}
	chain, err := vcheck_stmt_inner(fc, statement)
	if err != nil {
		return nil, err
	}
	result.Statements = append(result.Statements, chain)
	result.Flags = chain.Flags
	return result, nil
}

// vfield_select selects one field without an implicit get.
// SPEC-aggregate-fields.
func vfield_select(fc *VCheckContext, base *Node, member *syntax.Token, token *syntax.Token) (*Node, error) {
	context := fc.Program
	owner := vcheck_function_owner(fc)
	viewed, err := vobserved_type(context, token, base.Type, "SPEC-aggregate-fields")
	if err != nil {
		return nil, err
	}
	storageBase := viewed.Kind == TYPE_STORAGE
	baseValue := viewed
	if storageBase {
		baseValue = viewed.Target
	}
	plain := vplain(baseValue)
	if plain.Generic != nil {
		if err := vlayout(context, plain, token); err != nil {
			return nil, err
		}
	}
	if plain.Kind == TYPE_PTR {
		// A pointer to a record or slice is read and followed, one step.
		if target := vplain(plain.Target); target.Kind == TYPE_RECORD || target.Kind == TYPE_SLICE {
			pointer, err := vread(fc, base, token)
			if err != nil {
				return nil, err
			}
			target, err := vderef(fc, pointer, token)
			if err != nil {
				return nil, err
			}
			if base, err = vautoview(fc, target, token); err != nil {
				return nil, err
			}
			return vfield_select(fc, base, member, token)
		}
	}
	if !(plain.Kind == TYPE_RECORD || plain.Kind == TYPE_SLICE) {
		context.DiagnosticExpected = "record, slice or pointer to one"
		context.DiagnosticActual = VdTypeName(base.Type)
		return nil, vf_fail(context, token, 501, "field requires a record, a slice or a pointer to one [SPEC-aggregate-fields]")
	}
	field := vfield_find(plain.RecordFields, member.Data)
	if field == nil {
		return nil, vf_fail(context, member, 503, "unknown field [SPEC-aggregate-fields]")
	}
	vrefer(context, member, field.Token)
	selected := field.Typ
	if baseValue.Kind == TYPE_CONST {
		selected = vqualify(owner, selected, token)
	}
	if storageBase {
		storage := vtype_new(TYPE_STORAGE, "", owner, token)
		storage.Target = selected
		selected = storage
	}
	node := vnode_struct(fc, NODE_FIELD, selected, token)
	node.Base = base
	node.Field = field
	return node, nil
}

// vcheck_index selects array, slice or pointer elements.
// SPEC-aggregate-aref.
func vcheck_index(fc *VCheckContext, e *syntax.Index) (*Node, error) {
	context := fc.Program
	owner := vcheck_function_owner(fc)
	token := e.Token
	base, err := vcheck_expr(fc, e.Base, nil)
	if err != nil {
		return nil, err
	}
	valueType, err := vobserved_type(context, token, base.Type, "SPEC-aggregate-aref")
	if err != nil {
		return nil, err
	}
	if valueType.Kind == TYPE_STORAGE && vplain(valueType.Target).Kind != TYPE_ARRAY {
		// Only array storage has a signature here: a stored slice or pointer is read.
		if base, err = vread(fc, base, token); err != nil {
			return nil, err
		}
		if valueType, err = vobserved_type(context, token, base.Type, "SPEC-aggregate-aref"); err != nil {
			return nil, err
		}
	}
	basePlain := vplain(valueType)
	plainType := basePlain
	isStorage := false
	if basePlain.Kind == TYPE_STORAGE {
		isStorage = true
		plainType = basePlain.Target
	}
	plainValue := vplain(plainType)
	kind := plainValue.Kind
	switch kind {
	case TYPE_ARRAY, TYPE_SLICE, TYPE_PTR:
	default:
		return nil, vd_constraint(context, token, "array, slice, or pointer", base.Type, "SPEC-aggregate-aref")
	}
	element := plainValue.Target
	if err := vlayout(context, element, token); err != nil {
		return nil, err
	}
	result := element
	if kind == TYPE_ARRAY && (plainType.Kind == TYPE_CONST || valueType.Kind == TYPE_CONST) {
		result = vqualify(owner, element, token)
	}
	if isStorage || kind != TYPE_ARRAY {
		storage := vtype_new(TYPE_STORAGE, "", owner, token)
		storage.Target = result
		result = storage
	}
	index, err := vindex_operand(fc, e.Index, kind == TYPE_PTR)
	if err != nil {
		return nil, err
	}
	if kind == TYPE_PTR {
		offset := vnode_struct(fc, NODE_OFFSET, valueType, token)
		offset.Base = base
		offset.Index = index
		node := vnode_struct(fc, NODE_DEREF, result, token)
		node.Value = offset
		return node, nil
	}
	node := vnode_struct(fc, NODE_AREF, result, token)
	node.Base = base
	node.Index = index
	node.ContainerType = plainValue
	node.Bounds = kind
	return node, nil
}

// vautoview generates the outer view of a selected or generated target.
// SPEC-values-results.
func vautoview(fc *VCheckContext, target *Node, token *syntax.Token) (*Node, error) {
	if target == nil {
		return nil, nil
	}
	owner := vcheck_function_owner(fc)
	targetType := target.Type
	if targetType.Kind == TYPE_VOID || targetType.Kind == TYPE_FORWARD_RECORD {
		return target, nil
	}
	viewed := targetType
	if targetType.Kind == TYPE_FUNCTION {
		viewed = vtype_new(TYPE_STORAGE, "", owner, token)
		viewed.Target = targetType
	}
	rawView := vtype_new(TYPE_VIEW, "", owner, token)
	rawView.Target = viewed
	view, err := vresolve_type(fc.Program, rawView)
	if err != nil {
		return nil, err
	}
	if err := vlayout(fc.Program, view, token); err != nil {
		return nil, err
	}
	result := vnode_struct(fc, NODE_AUTOVIEW, view, token)
	result.Value = target
	return result, nil
}

// vset_target_type requires a storage view and returns its stored type.
// SPEC-values-access.
func vset_target_type(context *VProgram, destination *Node, token *syntax.Token) (*Type, error) {
	destinationType := destination.Type
	target := vplain(destinationType)
	if target.Kind == TYPE_STORAGE {
		return target.Target, nil
	}
	if target.Kind == TYPE_VIEW && target.Target.Kind == TYPE_STORAGE {
		return target.Target.Target, nil
	}
	return nil, vd_constraint(context, token, "storage or view storage", destinationType, "SPEC-values-access")
}

// vlocal adds a binding. A later binding of the same name shadows the earlier one.
// SPEC-values-bindings (iter2: block scope with redefinition).
func vlocal(fc *VCheckContext, name *syntax.Token, ty *Type) *VLocal {
	local := vlocal_new(name.Data, ty, name, 0)
	local.Context = fc.Context
	fc.Locals = append(fc.Locals, local)
	return local
}

// vcheck_block checks one lexical scope. SPEC-values-bindings, SPEC-memory-lifetime. Its end
// runs the bodies of the defer statements it holds, the last first (SPEC-flow-defer).
func vcheck_block(fc *VCheckContext, block *syntax.AstBlock) (*Node, error) {
	result := vnode_struct(fc, NODE_BLOCK, vprim(fc.Program, TYPE_VOID), block.Token)
	initial := len(fc.Locals)
	opened := len(fc.Defers)
	terminated := 0
	if err := vcheck_stmts(fc, block.Stmts, result, &terminated); err != nil {
		return nil, err
	}
	result.Defers = vdefers(fc, opened)
	fc.Defers = fc.Defers[:opened]
	for i := initial; i < len(fc.Locals); i++ {
		fc.Locals[i].Active = 0
	}
	result.Flags = terminated
	return result, nil
}

// vdefers lists the bodies of the defer statements open since the first `from`, the last
// first: what leaving their blocks runs (SPEC-flow-defer).
func vdefers(fc *VCheckContext, from int) []*Node {
	var bodies []*Node
	for i := len(fc.Defers) - 1; i >= from; i-- {
		bodies = append(bodies, fc.Defers[i].Body)
	}
	return bodies
}

// vcheck_stmts checks statements into the block result; a static_if adds the statements of
// its chosen branch.
func vcheck_stmts(fc *VCheckContext, stmts []syntax.AstStmt, result *Node, terminated *int) error {
	for _, s := range stmts {
		switch s := s.(type) {
		case *syntax.Comment:
			continue
		case *syntax.StaticIf:
			if err := vcheck_static(fc, s, result, terminated); err != nil {
				return err
			}
			continue
		}
		statement, err := vcheck_stmt(fc, s)
		if err != nil {
			return err
		}
		result.Statements = append(result.Statements, statement)
		*terminated |= statement.Flags
		if let, ok := s.(*syntax.Let); ok && let.Names != nil {
			if err := vcheck_tuple_names(fc, let, statement, result); err != nil {
				return err
			}
		}
	}
	return nil
}

// vcheck_tuple_names adds to result a let of each name of s, let (a, b) = e, whose tuple is in the local of node.
func vcheck_tuple_names(fc *VCheckContext, s *syntax.Let, node, result *Node) error {
	context := fc.Program
	if node.Kind != NODE_LET {
		// Its error is reported; the names have no type.
		vtuple_nats(fc, s.Names)
		return nil
	}
	held := node.Local.Typ
	if ty := vplain(held); !vnat(ty) {
		// A tuple is an instance of the generic record of its element count.
		if ty.Generic == nil || !ty.Generic.Tuple {
			vd_constraint(context, s.Init.ExprToken(), "tuple", held, "V2-tuple-let")
			vtuple_nats(fc, s.Names)
			return nil
		}
		if len(ty.TypeArgs) != len(s.Names) {
			vf_fail(context, s.Token, 501, fmt.Sprintf("%d names for a tuple of %d elements; _ stands for one without a name [V2-tuple-let]", len(s.Names), len(ty.TypeArgs)))
			vtuple_nats(fc, s.Names)
			return nil
		}
	}
	for i, name := range s.Names {
		if name.Data == "_" {
			continue
		}
		element := *name
		element.Data = strconv.Itoa(i)
		value := &syntax.Field{Token: name, Base: &syntax.Name{Token: s.Name}, Path: []*syntax.Token{&element}}
		statement, err := vcheck_stmt(fc, &syntax.Let{Token: name, Name: name, Init: value})
		if err != nil {
			return err
		}
		result.Statements = append(result.Statements, statement)
	}
	return nil
}

// vtuple_nats declares names whose types are not known, for the statements that use them.
func vtuple_nats(fc *VCheckContext, names []*syntax.Token) {
	for _, name := range names {
		vlocal(fc, name, vnat_type(fc, name))
	}
}

// vbinding_type returns the declared or inferred type of let and the checked initializer.
func vbinding_type(fc *VCheckContext, written syntax.AstType, init syntax.AstExpr) (*Type, *Node, error) {
	context := fc.Program
	token := init.ExprToken()
	if written != nil {
		ty, err := vresolve_syntax_type(fc, written)
		if err != nil {
			return nil, nil, err
		}
		if err := vlayout(context, ty, written.TypeToken()); err != nil {
			return nil, nil, err
		}
		value, err := vcheck_expr(fc, init, vplain(ty))
		return ty, value, err
	}
	if value, ok, err := vconst_int(fc, init); err != nil {
		return nil, nil, err
	} else if ok {
		ty := vprim(context, TYPE_U64)
		if value.Sign() < 0 {
			ty = vprim(context, TYPE_I64)
		}
		node, err := vcheck_expr(fc, init, ty)
		return ty, node, err
	}
	if literal, ok := init.(*syntax.Lit); ok && literal.Kind != syntax.LIT_STR && literal.Kind != syntax.LIT_TRUE && literal.Kind != syntax.LIT_FALSE {
		return nil, nil, vf_fail(context, token, 205, "the type of this literal is not inferred; write name:type [iter2 type inference]")
	}
	value, ty, err := vvalue(fc, init, "iter2 type inference")
	if err != nil {
		return nil, nil, err
	}
	if err := vlayout(context, ty, token); err != nil {
		return nil, nil, err
	}
	return ty, value, nil
}

// vcheck_stmt_inner checks one statement. SPEC-flow-structured, SPEC-flow-defer, SPEC-values-bindings.
func vcheck_stmt_inner(fc *VCheckContext, s syntax.AstStmt) (*Node, error) {
	context := fc.Program
	token := s.StmtToken()
	voidType := vprim(context, TYPE_VOID)
	switch s := s.(type) {
	case *syntax.Nested:
		return vcheck_block(fc, s.Body)
	case *syntax.Defer:
		// The body is checked here, with the locals of this point; break and continue in it
		// leave only a while inside it, and ret is not in it.
		depth, loopDefers := fc.LoopDepth, fc.LoopDefers
		fc.LoopDepth = 0
		fc.DeferDepth++
		body, err := vcheck_block(fc, s.Body)
		fc.LoopDepth, fc.LoopDefers = depth, loopDefers
		fc.DeferDepth--
		if err != nil {
			return nil, err
		}
		node := vnode_struct(fc, NODE_DEFER, voidType, token)
		node.Body = body
		fc.Defers = append(fc.Defers, node)
		return node, nil
	case *syntax.Let:
		ty, value, err := vbinding_type(fc, s.Type, s.Init)
		if err != nil {
			return nil, err
		}
		node := vnode_struct(fc, NODE_LET, voidType, token)
		node.Local = vlocal(fc, s.Name, ty)
		node.Value = value
		return node, nil
	case *syntax.Set:
		destination, err := vcheck_expr(fc, s.Place, nil)
		if err != nil {
			return nil, err
		}
		valueType, err := vset_target_type(context, destination, token)
		if err != nil {
			return nil, err
		}
		if !vwriteable(valueType) {
			return nil, vf_fail(context, token, 501, "set target contains const data [SPEC-types-const]")
		}
		if err := vlayout(context, valueType, token); err != nil {
			return nil, err
		}
		node := vnode_struct(fc, NODE_SET, voidType, token)
		node.Target = destination
		if node.Value, err = vcheck_expr(fc, s.Value, valueType); err != nil {
			return nil, err
		}
		return node, nil
	case *syntax.Ret:
		if fc.DeferDepth > 0 {
			return nil, vf_fail(context, token, 508, "ret in a defer body; the body runs while its block is left and cannot leave the function [SPEC-flow-defer]")
		}
		result := vcheck_function_result(fc)
		if (result.Kind == TYPE_VOID) != (s.Value == nil) {
			return nil, vf_fail(context, token, 502, "ret takes a value exactly when the function returns one [SPEC-flow-structured]")
		}
		node := vnode_struct(fc, NODE_RETURN, voidType, token)
		node.Flags = 1
		node.Expansion = fc.Expansion
		node.Defers = vdefers(fc, 0)
		if s.Value == nil {
			return node, nil
		}
		value, err := vcheck_expr(fc, s.Value, result)
		if err != nil {
			return nil, err
		}
		node.Value = value
		if len(node.Defers) == 0 {
			return node, nil
		}
		// ret e with defer bodies to run: e is evaluated first, into a local no name reaches,
		// and the bodies run before that local's value is returned (SPEC-flow-defer).
		block := vnode_struct(fc, NODE_BLOCK, voidType, token)
		block.Flags = 1
		saved := vnode_struct(fc, NODE_LET, voidType, token)
		saved.Local = vlocal_new("ret value", result, token, 0)
		saved.Local.Context = fc.Context
		fc.Locals = append(fc.Locals, saved.Local)
		saved.Value = value
		storage := vtype_new(TYPE_STORAGE, "", vcheck_function_owner(fc), token)
		storage.Target = result
		read := vnode_struct(fc, NODE_LOCAL, storage, token)
		read.Local = saved.Local
		if node.Value, err = vautoview(fc, read, token); err != nil {
			return nil, err
		}
		block.Statements = []*Node{saved, node}
		return block, nil
	case *syntax.If:
		node := vnode_struct(fc, NODE_IF, voidType, token)
		condition, err := vcheck_expr(fc, s.Cond, vprim(context, TYPE_BOOL))
		if err != nil {
			return nil, err
		}
		node.Condition = condition
		if node.ThenBranch, err = vcheck_block(fc, s.Then); err != nil {
			return nil, err
		}
		if s.Orelse != nil {
			if node.ElseBranch, err = vcheck_block(fc, s.Orelse); err != nil {
				return nil, err
			}
			node.Flags = node.ThenBranch.Flags & node.ElseBranch.Flags
		}
		return node, nil
	case *syntax.Match:
		return vcheck_match(fc, s)
	case *syntax.TrapStmt:
		node := vnode_struct(fc, NODE_TRAP, voidType, token)
		node.Flags = 1
		return node, nil
	case *syntax.While:
		node := vnode_struct(fc, NODE_WHILE, voidType, token)
		condition, err := vcheck_expr(fc, s.Cond, vprim(context, TYPE_BOOL))
		if err != nil {
			return nil, err
		}
		node.Condition = condition
		fc.LoopDepth++
		loopDefers := fc.LoopDefers
		fc.LoopDefers = len(fc.Defers)
		body, err := vcheck_block(fc, s.Body)
		fc.LoopDefers = loopDefers
		if err != nil {
			return nil, err
		}
		node.Body = body
		fc.LoopDepth--
		return node, nil
	case *syntax.Fence:
		node := vnode_struct(fc, NODE_FENCE, voidType, token)
		node.Flags = s.Kind
		return node, nil
	case *syntax.Break, *syntax.Continue:
		if fc.LoopDepth == 0 && fc.DeferDepth > 0 {
			return nil, vf_fail(context, token, 508, "break or continue in a defer body leaves only a while inside the body [SPEC-flow-defer]")
		}
		if fc.LoopDepth == 0 {
			return nil, vf_fail(context, token, 508, "loop control outside loop [SPEC-flow-structured]")
		}
		kind := NODE_BREAK
		if _, ok := s.(*syntax.Continue); ok {
			kind = NODE_CONTINUE
		}
		node := vnode_struct(fc, kind, voidType, token)
		node.Flags = 1
		node.Defers = vdefers(fc, fc.LoopDefers)
		return node, nil
	case *syntax.Discard:
		node := vnode_struct(fc, NODE_DISCARD_CALL, voidType, token)
		value, err := vcheck_expr(fc, s.Call, nil)
		if err != nil {
			return nil, err
		}
		node.Value = value
		return node, nil
	}
	panic("unknown statement")
}

// vcheck_context_new starts checking one function body.
func vcheck_context_new(program *VProgram, function *VFunction) *VCheckContext {
	return &VCheckContext{Program: program, Function: function}
}

// vcheck_program checks every function body.
func VcheckProgram(context *VProgram) error {
	for _, function := range context.Functions {
		if function.Signature.Kind == TYPE_NAT {
			continue
		}
		if err := vd_check_function(context, function); err != nil {
			return err
		}
	}
	return vinline_program(context)
}

func vd_check_function_inner(context *VProgram, function *VFunction) error {
	if function.ExternSymbol != "" {
		return nil
	}
	fc := vcheck_context_new(context, function)
	for _, parameter := range function.Parameters {
		parameter.Local = vlocal(fc, parameter.Token, parameter.Typ)
	}
	diagnosticsBefore := len(context.Diagnostics) + context.Silent
	body, err := vcheck_block(fc, function.Body)
	function.Locals = fc.Locals
	if err != nil {
		return err
	}
	function.CheckedBody = body
	if diagnosticsBefore == len(context.Diagnostics)+context.Silent {
		return vcheck_flow(fc, body)
	}
	return nil
}

// vd_check_function recovers diagnostics per function.
func vd_check_function(context *VProgram, function *VFunction) error {
	if err := vd_check_function_inner(context, function); err != nil && err != base.ErrDiagnostic {
		return err
	}
	return nil
}

// vcheck_stmt replaces a failed statement by an empty block after recovery.
func vcheck_stmt(fc *VCheckContext, s syntax.AstStmt) (*Node, error) {
	depth, loopDefers, deferDepth, defers := fc.LoopDepth, fc.LoopDefers, fc.DeferDepth, len(fc.Defers)
	nats := fc.NaTs
	node, err := vcheck_stmt_inner(fc, s)
	if err == nil {
		return node, nil
	}
	if err != base.ErrDiagnostic {
		return nil, err
	}
	// A statement that fails on a NaT expression adds no diagnostic of its own.
	if context := fc.Program; fc.NaTs > nats && len(context.Diagnostics) > fc.NaTDiagnostics {
		context.Silent += len(context.Diagnostics) - fc.NaTDiagnostics
		context.Diagnostics = context.Diagnostics[:fc.NaTDiagnostics]
	}
	fc.LoopDepth, fc.LoopDefers, fc.DeferDepth, fc.Defers = depth, loopDefers, deferDepth, fc.Defers[:defers]
	if l, ok := s.(*syntax.Let); ok {
		ty := vtype_new(TYPE_NAT, "NaT", vcheck_function_owner(fc), l.Name)
		fc.Locals = append(fc.Locals, vlocal_new(l.Name.Data, ty, l.Name, 0))
	}
	return vnode_struct(fc, NODE_BLOCK, vprim(fc.Program, TYPE_VOID), s.StmtToken()), nil
}
