// Overloaded operators, conversions, index operands and literal folding
// (docs/language_spec/operators.md). Integer operations run in the size type of
// their signedness or wider; literal-only operations fold at compile time.
package check

import (
	"math/big"
	"scarpc/base"
	"scarpc/syntax"
	"strings"
)

var (
	bigTwo64  = new(big.Int).Lsh(big.NewInt(1), 64)
	bigTwo63  = new(big.Int).Lsh(big.NewInt(1), 63)
	bigMinI64 = new(big.Int).Neg(bigTwo63)
)

func vinteger_kind(kind int) bool { return kind >= TYPE_I8 && kind <= TYPE_U64 }

// vsize_kind is usize for unsigned operands and isize for signed ones.
func vsize_kind(kind int) int {
	if Signedp(kind) {
		return 8
	}
	return TYPE_U64
}

// wrap64 reduces a folded value to 64-bit two's complement.
func wrap64(v *big.Int) *big.Int {
	r := new(big.Int).Mod(v, bigTwo64)
	if r.Cmp(bigTwo63) >= 0 {
		r.Sub(r, bigTwo64)
	}
	return r
}

func vparse_integer(context *VProgram, token *syntax.Token) (*big.Int, error) {
	text := token.Data
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	base := 10
	if strings.HasPrefix(text, "0x") {
		base = 16
		text = text[2:]
	}
	v, ok := new(big.Int).SetString(text, base)
	if !ok {
		return nil, vf_fail(context, token, 101, "invalid integer [SPEC-values-literals]")
	}
	if negative {
		v.Neg(v)
	}
	if v.Cmp(bigMinI64) < 0 || v.Cmp(bigTwo64) >= 0 {
		return nil, vf_fail(context, token, 103, "integer literal does not fit 64 bits [SPEC-values-literals]")
	}
	return v, nil
}

// vconst_int evaluates an integer literal expression: integer literals and
// arithmetic, bitwise and shift operations whose operands are all literals.
func vconst_int(fc *VCheckContext, e syntax.AstExpr) (*big.Int, bool, error) {
	context := fc.Program
	switch e := e.(type) {
	case *syntax.Name:
		constant, err := vliteral_constant(fc, e.Token)
		if constant == nil || err != nil {
			return nil, false, err
		}
		return constant.Literal, true, nil
	case *syntax.Lit:
		if e.Kind != syntax.LIT_INT {
			return nil, false, nil
		}
		v, err := vparse_integer(context, e.Token)
		return v, err == nil, err
	case *syntax.Unary:
		if e.Op == syntax.UNOP_NOT {
			return nil, false, nil
		}
		v, ok, err := vconst_int(fc, e.Operand)
		if !ok {
			return nil, false, err
		}
		if e.Op == syntax.UNOP_NEG {
			return wrap64(new(big.Int).Neg(v)), true, nil
		}
		return wrap64(new(big.Int).Not(v)), true, nil
	case *syntax.Binary:
		if e.Op >= syntax.OP_EQ {
			return nil, false, nil
		}
		l, ok, err := vconst_int(fc, e.Lhs)
		if !ok {
			return nil, false, err
		}
		r, ok, err := vconst_int(fc, e.Rhs)
		if !ok {
			return nil, false, err
		}
		v := new(big.Int)
		switch e.Op {
		case syntax.OP_ADD:
			v.Add(l, r)
		case syntax.OP_SUB:
			v.Sub(l, r)
		case syntax.OP_MUL:
			v.Mul(l, r)
		case syntax.OP_DIV, syntax.OP_REM:
			if r.Sign() == 0 {
				return nil, false, vf_fail(context, e.Token, 501, "literal division by zero [iter2 literal folding]")
			}
			if e.Op == syntax.OP_DIV {
				v.Quo(l, r)
			} else {
				v.Rem(l, r)
			}
		case syntax.OP_AND:
			v.And(l, r)
		case syntax.OP_OR:
			v.Or(l, r)
		case syntax.OP_XOR:
			v.Xor(l, r)
		case syntax.OP_SHL, syntax.OP_SHR:
			if r.Sign() < 0 {
				return nil, false, vf_fail(context, e.Token, 501, "shift count must be unsigned [iter2 operators]")
			}
			count := uint(new(big.Int).Mod(r, big.NewInt(64)).Int64())
			if e.Op == syntax.OP_SHL {
				v.Lsh(l, count)
			} else {
				v.Rsh(l, count)
			}
		}
		return wrap64(v), true, nil
	}
	return nil, false, nil
}

// vint_bits checks that v fits integer type ty and returns its bit pattern.
func vint_bits(context *VProgram, token *syntax.Token, v *big.Int, ty *Type) (uint64, error) {
	kind := vplain(ty).Kind
	if !vinteger_kind(kind) {
		return 0, vd_mismatch_literal(context, token, ty, "integer literal")
	}
	widthBits := uint(Width(kind) * 8)
	low, high := big.NewInt(0), new(big.Int).Lsh(big.NewInt(1), widthBits)
	if Signedp(kind) {
		half := new(big.Int).Lsh(big.NewInt(1), widthBits-1)
		low, high = new(big.Int).Neg(half), half
	}
	if v.Cmp(low) < 0 || v.Cmp(high) >= 0 {
		vd_literal_context(context, token, ty)
		return 0, vf_fail(context, token, 507, "integer literal out of range of its type [SPEC-values-literals]")
	}
	return new(big.Int).And(v, new(big.Int).Sub(bigTwo64, big.NewInt(1))).Uint64(), nil
}

func vint_literal(fc *VCheckContext, token *syntax.Token, v *big.Int, ty *Type) (*Node, error) {
	b, err := vint_bits(fc.Program, token, v, ty)
	if err != nil {
		return nil, err
	}
	node := vnode_struct(fc, NODE_LITERAL, ty, token)
	node.Bits = b
	return node, nil
}

// vwiden converts a viewed integer operand to a wider primitive kind.
func vwiden(fc *VCheckContext, node *Node, from *Type, kind int, token *syntax.Token) (*Node, error) {
	if from.Kind == kind {
		return node, nil
	}
	converted := vnode_struct(fc, NODE_CONVERT, vprim(fc.Program, kind), token)
	converted.Value = node
	return vautoview(fc, converted, token)
}

// vaddress_literal makes an integer literal, the operand of a ptrcast, a usize; nil for any other operand.
func vaddress_literal(fc *VCheckContext, e syntax.AstExpr, token *syntax.Token) (*Node, error) {
	v, ok, err := vconst_int(fc, e)
	if err != nil || !ok {
		return nil, err
	}
	if v.Sign() < 0 {
		return nil, vf_fail(fc.Program, token, 501, "an address is a usize, which this literal does not fit [V2-pointer-address]")
	}
	return vint_literal(fc, token, v, vprim(fc.Program, TYPE_U64))
}

// vindex_operand checks an index: unsigned for arrays and slices (widened to
// usize), any integer for pointers (signed to isize, unsigned through usize).
func vindex_operand(fc *VCheckContext, e syntax.AstExpr, pointer bool) (*Node, error) {
	context := fc.Program
	token := e.ExprToken()
	target := TYPE_U64
	if pointer {
		target = 8
	}
	if _, ok, err := vconst_int(fc, e); err != nil {
		return nil, err
	} else if ok {
		return vcheck_expr(fc, e, vprim(context, target))
	}
	node, ty, err := vvalue(fc, e, "SPEC-aggregate-aref")
	if err != nil {
		return nil, err
	}
	if !vinteger_kind(ty.Kind) || (!pointer && Signedp(ty.Kind)) {
		expected := "unsigned integer"
		if pointer {
			expected = "integer"
		}
		return nil, vd_constraint(context, token, expected, node.Type, "iter2 operators: index")
	}
	node, err = vwiden(fc, node, ty, vsize_kind(ty.Kind), token)
	if err != nil || !pointer || Signedp(ty.Kind) {
		return node, err
	}
	return vwiden(fc, node, vprim(context, TYPE_U64), 8, token)
}

// vcheck_cvt converts between numeric types; the source type is the operand's.
// SPEC-expression-integers, SPEC-float-conversions.
func vcheck_cvt(fc *VCheckContext, e *syntax.Cvt) (*Node, error) {
	context := fc.Program
	token := e.Token
	target, err := vresolve_syntax_type(fc, e.Target)
	if err != nil {
		return nil, err
	}
	kind := vplain(target).Kind
	if !vnumeric_type(kind) {
		return nil, vd_constraint(context, token, "numeric type", target, "SPEC-float-conversions")
	}
	if v, ok, err := vconst_int(fc, e.Operand); err != nil {
		return nil, err
	} else if ok {
		node := vnode_struct(fc, NODE_LITERAL, vprim(context, kind), token)
		if vfloat_type(kind) {
			parse := base.VfFloatBits
			if kind == TYPE_F32 {
				parse = base.VfFloat32Bits
			}
			if node.Bits, err = parse(v.String()); err != nil {
				return nil, err
			}
			return node, nil
		}
		node.Bits = new(big.Int).And(v, new(big.Int).Sub(bigTwo64, big.NewInt(1))).Uint64()
		if w := uint(Width(kind) * 8); w < 64 {
			node.Bits &= 1<<w - 1
			if Signedp(kind) && node.Bits&(1<<(w-1)) != 0 {
				node.Bits |= ^uint64(0) << w
			}
		}
		return node, nil
	}
	if literal, ok := e.Operand.(*syntax.Lit); ok && (literal.Kind == syntax.LIT_FLOAT || literal.Kind == syntax.LIT_NAN || literal.Kind == syntax.LIT_INF) {
		return vliteral(fc, literal, vprim(context, kind))
	}
	value, source, err := vvalue(fc, e.Operand, "SPEC-float-conversions")
	if err == nil && vnat(source) {
		node := vnode_struct(fc, NODE_CONVERT, vprim(context, kind), token) // the written type stands
		node.Value = value
		return node, nil
	}
	if err != nil {
		return nil, err
	}
	if vplain(source).Enum {
		if value, source, err = venum_tag(fc, value, source, token); err != nil {
			return nil, err
		}
	}
	if source.Kind == TYPE_PTR {
		// A pointer's address, as usize (SPEC-memory-pointers).
		if kind != TYPE_U64 {
			return nil, vf_fail(context, token, 501, "a pointer converts only to usize [SPEC-memory-pointers]")
		}
		if e.Rounding != 0 {
			return nil, vf_fail(context, token, 501, "rounding mode only applies to floating conversion [SPEC-float-conversions]")
		}
		node := vnode_struct(fc, NODE_CONVERT, vprim(context, kind), token)
		node.Value = value
		return node, nil
	}
	if !vnumeric_type(source.Kind) {
		return nil, vd_constraint(context, token, "numeric type", value.Type, "SPEC-float-conversions")
	}
	if e.Rounding != 0 && !vfloat_type(kind) && !vfloat_type(source.Kind) {
		return nil, vf_fail(context, token, 501, "rounding mode only applies to floating conversion [SPEC-float-conversions]")
	}
	node := vnode_struct(fc, NODE_CONVERT, vprim(context, kind), token)
	node.Flags = e.Rounding
	node.Value = value
	return node, nil
}

func vbool_literal(fc *VCheckContext, token *syntax.Token, value bool) *Node {
	text := "false"
	if value {
		text = "true"
	}
	literal := &syntax.Token{Kind: syntax.TOKEN_IDENTIFIER, Data: text, Offset: token.Offset, End: token.End, Source: token.Source}
	node := vnode_struct(fc, NODE_LITERAL, vprim(fc.Program, TYPE_BOOL), literal)
	if value {
		node.Bits = 1
	}
	return node
}

// vcheck_unary: -e and ~e keep the operand type; !e yields bool.
func vcheck_unary(fc *VCheckContext, e *syntax.Unary, want *Type) (*Node, error) {
	context := fc.Program
	token := e.Token
	if e.Op == syntax.UNOP_NOT {
		if v, ok, err := vconst_int(fc, e.Operand); err != nil {
			return nil, err
		} else if ok {
			return vbool_literal(fc, token, v.Sign() == 0), nil
		}
	}
	var operand *Node
	var ty *Type
	var err error
	if literal, ok := e.Operand.(*syntax.Lit); ok && e.Op == syntax.UNOP_NEG && want != nil && vfloat_type(vplain(want).Kind) &&
		(literal.Kind == syntax.LIT_FLOAT || literal.Kind == syntax.LIT_NAN || literal.Kind == syntax.LIT_INF) {
		// A negated float literal takes the float type its position requires.
		ty = vplain(want)
		operand, err = vcheck_expr(fc, e.Operand, ty)
	} else {
		operand, ty, err = vvalue(fc, e.Operand, "iter2 operators")
	}
	if err != nil {
		return nil, err
	}
	kind := ty.Kind
	switch e.Op {
	case syntax.UNOP_NEG:
		if !(vfloat_type(kind) || (vinteger_kind(kind) && Signedp(kind))) {
			return nil, vd_constraint(context, token, "signed integer or float", operand.Type, "iter2 operators: -")
		}
		node := vnode_struct(fc, NODE_BINARY, ty, token)
		node.Operator, node.OperandType, node.Left = syntax.OP_NEG, ty, operand
		return node, nil
	case syntax.UNOP_BITNOT:
		if !vinteger_kind(kind) {
			return nil, vd_constraint(context, token, "integer", operand.Type, "iter2 operators: ~")
		}
		node := vnode_struct(fc, NODE_BINARY, ty, token)
		node.Operator, node.OperandType, node.Left = syntax.OP_NOT, ty, operand
		return node, nil
	}
	if kind == TYPE_BOOL {
		node := vnode_struct(fc, NODE_BINARY, ty, token)
		node.Operator, node.Left = syntax.OP_LNOT, operand
		return node, nil
	}
	if !vnumeric_type(kind) {
		return nil, vd_constraint(context, token, "bool, integer or float", operand.Type, "iter2 operators: not")
	}
	zero, err := vautoview(fc, vnode_struct(fc, NODE_LITERAL, ty, token), token)
	if err != nil {
		return nil, err
	}
	node := vnode_struct(fc, NODE_BINARY, vprim(context, TYPE_BOOL), token)
	node.Operator, node.OperandType, node.Left, node.Right = syntax.OP_EQ, ty, operand, zero
	return node, nil
}

// vuntyped reports operands whose type comes from the other operand.
func vuntyped(fc *VCheckContext, e syntax.AstExpr) (bool, error) {
	if _, ok, err := vconst_int(fc, e); ok || err != nil {
		return ok, err
	}
	literal, ok := e.(*syntax.Lit)
	return ok && (literal.Kind == syntax.LIT_FLOAT || literal.Kind == syntax.LIT_NAN || literal.Kind == syntax.LIT_INF || literal.Kind == syntax.LIT_NULL), nil
}

func vcompare(op int, c int) bool {
	switch op {
	case syntax.OP_EQ:
		return c == 0
	case syntax.OP_NE:
		return c != 0
	case syntax.OP_LT:
		return c < 0
	case syntax.OP_LE:
		return c <= 0
	case syntax.OP_GT:
		return c > 0
	}
	return c >= 0
}

// vcheck_binary types a two-operand operator. Integer operands must agree in
// signedness and compute in the size type or wider; float operands must have
// the same type; bool and pointers only compare for equality.
func vcheck_binary(fc *VCheckContext, e *syntax.Binary) (*Node, error) {
	context := fc.Program
	token := e.Token
	op := e.Op
	boolType := vprim(context, TYPE_BOOL)
	if op == syntax.OP_LAND || op == syntax.OP_LOR {
		node := vnode_struct(fc, NODE_BINARY, boolType, token)
		node.Operator = op
		var err error
		if node.Left, err = vcheck_expr(fc, e.Lhs, boolType); err != nil {
			return nil, err
		}
		if node.Right, err = vcheck_expr(fc, e.Rhs, boolType); err != nil {
			return nil, err
		}
		return node, nil
	}
	l, lok, err := vconst_int(fc, e.Lhs)
	if err != nil {
		return nil, err
	}
	r, rok, err := vconst_int(fc, e.Rhs)
	if err != nil {
		return nil, err
	}
	if lok && rok {
		return vbool_literal(fc, token, vcompare(op, l.Cmp(r))), nil
	}
	lUntyped, err := vuntyped(fc, e.Lhs)
	if err != nil {
		return nil, err
	}
	rUntyped, err := vuntyped(fc, e.Rhs)
	if err != nil {
		return nil, err
	}
	if lUntyped && rUntyped {
		return nil, vf_fail(context, token, 205, "both operands are literals without a type; write a typed operand or a cvt [iter2 operators]")
	}
	var left, right *Node
	var lt, rt *Type
	if !lUntyped {
		if left, lt, err = vvalue(fc, e.Lhs, "iter2 operators"); err != nil {
			return nil, err
		}
	}
	if !rUntyped {
		if right, rt, err = vvalue(fc, e.Rhs, "iter2 operators"); err != nil {
			return nil, err
		}
	}
	shift := op == syntax.OP_SHL || op == syntax.OP_SHR
	if lUntyped {
		lt = rt
		if shift {
			// A shifted literal has the size type, as an untyped binding does.
			if !lok {
				return nil, vf_fail(context, token, 205, "the shifted operand needs a type [iter2 operators]")
			}
			lt = vprim(context, TYPE_U64)
			if l.Sign() < 0 {
				lt = vprim(context, TYPE_I64)
			}
		}
		if left, err = vcheck_expr(fc, e.Lhs, lt); err != nil {
			return nil, err
		}
	}
	if rUntyped {
		rt = lt
		if shift {
			rt = vprim(context, TYPE_U64)
		}
		if right, err = vcheck_expr(fc, e.Rhs, rt); err != nil {
			return nil, err
		}
	}
	comparison := op >= syntax.OP_EQ
	if vnat(lt) || vnat(rt) {
		// An operand without a type: a comparison is still bool, arithmetic takes the type of the
		// typed operand, and with none the result is NaT.
		resultType := lt
		switch {
		case comparison:
			resultType = boolType
		case vnat(lt):
			resultType = rt
		}
		node := vnode_struct(fc, NODE_BINARY, resultType, token)
		node.Operator, node.OperandType, node.Left, node.Right = op, resultType, left, right
		return node, nil
	}
	if (op == syntax.OP_EQ || op == syntax.OP_NE) && vplain(lt).Enum && vplain(lt) == vplain(rt) {
		if left, lt, err = venum_tag(fc, left, lt, token); err != nil {
			return nil, err
		}
		if right, rt, err = venum_tag(fc, right, rt, token); err != nil {
			return nil, err
		}
	}
	lk, rk := lt.Kind, rt.Kind
	switch {
	case vinteger_kind(lk) && vinteger_kind(rk):
		if shift {
			if Signedp(rk) {
				return nil, vd_constraint(context, e.Rhs.ExprToken(), "unsigned shift count", right.Type, "iter2 operators: shift")
			}
		} else if Signedp(lk) != Signedp(rk) {
			context.DiagnosticExpected = VdTypeName(lt)
			context.DiagnosticActual = VdTypeName(rt)
			return nil, vf_fail(context, token, 501, "integer operands differ in signedness; convert one with cvt [iter2 operators]")
		}
		w := vsize_kind(lk)
		if left, err = vwiden(fc, left, lt, w, token); err != nil {
			return nil, err
		}
		if right, err = vwiden(fc, right, rt, w, token); err != nil {
			return nil, err
		}
		resultType := vprim(context, w)
		if comparison {
			resultType = boolType
		}
		node := vnode_struct(fc, NODE_BINARY, resultType, token)
		node.Operator, node.OperandType, node.Left, node.Right = op, vprim(context, w), left, right
		return node, nil
	case vfloat_type(lk) || vfloat_type(rk):
		if lk != rk {
			context.DiagnosticExpected = VdTypeName(lt)
			context.DiagnosticActual = VdTypeName(rt)
			return nil, vf_fail(context, token, 501, "float operands must have the same type [iter2 operators]")
		}
		if op == syntax.OP_REM || (op >= syntax.OP_AND && op <= syntax.OP_SHR) {
			return nil, vd_constraint(context, token, "integer type", lt, "iter2 operators")
		}
		resultType := lt
		if comparison {
			resultType = boolType
		}
		node := vnode_struct(fc, NODE_BINARY, resultType, token)
		node.Operator, node.OperandType, node.Left, node.Right = op, lt, left, right
		return node, nil
	}
	if op != syntax.OP_EQ && op != syntax.OP_NE {
		return nil, vd_constraint(context, token, "integer or float operands", lt, "iter2 operators")
	}
	switch {
	case lk == 1 && rk == 1:
	case (lk == 11 || lk == TYPE_FUNCTION) && (rk == 11 || rk == TYPE_FUNCTION):
		if !vvalue_assignable(lt, rt) && !vvalue_assignable(rt, lt) {
			return nil, vd_mismatch(context, token, lt, rt)
		}
	default:
		return nil, vd_mismatch(context, token, lt, rt)
	}
	node := vnode_struct(fc, NODE_BINARY, boolType, token)
	node.Operator, node.OperandType, node.Left, node.Right = op, lt, left, right
	return node, nil
}

// vexpect_node checks a viewed result against the type its position requires.
func vexpect_node(fc *VCheckContext, node *Node, want *Type) error {
	if want == nil || vnat(node.Type) || vnat(want) {
		return nil // NaT fits anywhere; its diagnostic is where it arose
	}
	if node.Type.Kind == TYPE_FUNCTION {
		return vf_fail(fc.Program, node.Token, 501, "function type is not a data value [SPEC-values-access]")
	}
	observed := vplain(node.Type)
	if observed.Kind != TYPE_VIEW || !vvalue_assignable(observed.Target, want) {
		return vd_mismatch(fc.Program, node.Token, want, node.Type)
	}
	return nil
}

// vlocal_find returns the innermost active binding of a name.
func vlocal_find(fc *VCheckContext, token *syntax.Token) (*VLocal, error) {
	inactive := false
	for i := len(fc.Locals) - 1; i >= 0; i-- {
		local := fc.Locals[i]
		if local.Name != token.Data {
			continue
		}
		if local.Active != 0 {
			return local, nil
		}
		inactive = true
	}
	if inactive {
		return nil, vf_fail(fc.Program, token, 504, "local is outside its live scope [SPEC-values-bindings]")
	}
	return nil, nil
}

// vobserved_type observes exactly one view; outer const on the view value is ignored.
// SPEC-values-results, SPEC-types-const.
func vobserved_type(context *VProgram, token *syntax.Token, ty *Type, spec string) (*Type, error) {
	view := vplain(ty)
	if view.Kind != TYPE_VIEW {
		return nil, vd_constraint(context, token, "view operand", ty, spec)
	}
	return view.Target, nil
}

// venum_tag is the tag of a value of an enum without data, for ==, != and cvt (SPEC-types-enums).
func venum_tag(fc *VCheckContext, value *Node, ty *Type, token *syntax.Token) (*Node, *Type, error) {
	context := fc.Program
	if err := vlayout(context, ty, token); err != nil {
		return nil, nil, err
	}
	if len(vplain(ty).RecordFields) != 1 {
		return nil, nil, vf_fail(context, token, 501, "an enum with data is read with match [SPEC-types-enums]")
	}
	tag := *token
	tag.Data = "$tag"
	field, err := vfield_select(fc, value, &tag, token)
	if err != nil {
		return nil, nil, err
	}
	if field, err = vread(fc, field, token); err != nil {
		return nil, nil, err
	}
	return field, vprim(context, TYPE_U64), nil
}
