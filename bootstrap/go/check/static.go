// Conditional compilation (SPEC-static-if) and C without a type (SPEC-values-literals): the
// value of such a C is a literal of literal type, and static_if conditions compare them.
package check

import (
	"math/big"
	"scarpc/base"
	"scarpc/syntax"
	"strings"
)

// vliteral_constant finds the C without a type that a name names, or nil when the name names
// something else. Inside a function a local of the name shadows it, and other names are left
// to the normal lookup, which reports them; in a condition read outside a function (Function
// nil) the name must be such a C, read whenever the condition is.
func vliteral_constant(fc *VCheckContext, token *syntax.Token) (*VConstant, error) {
	context := fc.Program
	if fc.Function == nil {
		found := vstatic_find(context, fc.Module, fc.Gate, token.Data, VSPACE_VALUE, 0)
		if found == nil || found.Value == nil || found.Value.Kind != VDECL_CONSTANT || found.Value.Constant.TypeRef != nil {
			if context.Broken[token.Data[strings.LastIndex(token.Data, ":")+1:]] {
				context.Silent++
				return nil, base.ErrDiagnostic
			}
			return nil, vf_fail(context, token, 501, token.Data+" is not a C without a type that this static_if can use: outside a function a condition uses C NAME = 1 constants visible here and read whenever the static_if is, not ones read in a static_if branch [SPEC-static-if]")
		}
		return vliteral_value(context, token, found.Value.Constant)
	}
	for _, local := range fc.Locals {
		if local.Name == token.Data {
			return nil, nil
		}
	}
	count, silent := len(context.Diagnostics), context.Silent
	found, err := vfindpath(context, fc.Function.Owner, token.Data, VSPACE_VALUE, token)
	context.Diagnostics, context.Silent = context.Diagnostics[:count], silent
	if err != nil && err != base.ErrDiagnostic {
		return nil, err
	}
	if err != nil || found == nil || found.Value == nil || found.Value.Kind != VDECL_CONSTANT || found.Value.Constant.TypeRef != nil {
		return nil, nil
	}
	return vliteral_value(context, token, found.Value.Constant)
}

func vliteral_value(context *VProgram, token *syntax.Token, constant *VConstant) (*VConstant, error) {
	if err := vconstant(context, constant); err != nil {
		return nil, err
	}
	vrefer(context, token, constant.Token)
	return constant, nil
}

// vstatic_find resolves a path as vfindpath does, without reporting, through declarations,
// child modules and use bindings that branch at sees (vgate_sees).
func vstatic_find(context *VProgram, from *VModule, at *VGate, path string, space, depth int) *VDeclaration {
	if depth > 32 {
		return nil // a cycle of use bindings; their resolution reports it
	}
	pieces := strings.Split(path, "::")
	owner, index := from, 0
	switch pieces[0] {
	case "root":
		owner, index = context.RootModule, 1
	case "self":
		index = 1
	}
	for index < len(pieces) && pieces[index] == "super" {
		if owner = owner.Parent; owner == nil {
			return nil
		}
		index++
	}
	if index == len(pieces) {
		return nil
	}
	for ; index+1 < len(pieces); index++ {
		found := vstatic_here(context, from, owner, at, pieces[index], VSPACE_MODULE, depth)
		if found == nil {
			return nil
		}
		owner = found.Module
	}
	return vstatic_here(context, from, owner, at, pieces[index], space, depth)
}

func vstatic_here(context *VProgram, from, owner *VModule, at *VGate, name string, space, depth int) *VDeclaration {
	switch space {
	case VSPACE_VALUE:
		for _, f := range owner.Functions {
			if f.Name == name {
				return &VDeclaration{Function: f}
			}
		}
		if value := vnamed_value_find(owner, name); value != nil {
			if value.Kind == VDECL_CONSTANT && (!vgate_sees(at, value.Constant.Gate) || !vvisible(from, owner, value.Constant.Visible)) {
				return nil
			}
			return &VDeclaration{Value: value}
		}
	case VSPACE_MODULE:
		for _, child := range owner.Children {
			if child.Name == name {
				if !vgate_sees(at, child.Gate) || !vvisible(from, owner, child.Visible) {
					return nil
				}
				return &VDeclaration{Module: child}
			}
		}
	}
	for _, imported := range owner.Imports {
		if imported.Alias != name || !vgate_sees(at, imported.Gate) || !vvisible(from, owner, 0) {
			continue
		}
		if found := vstatic_find(context, imported.Owner, at, imported.Path, space, depth+1); found != nil {
			return found
		}
	}
	return nil
}

// vstatic_cond evaluates a static_if condition: a bool constant made of true, false,
// comparisons of integer constants, && || and !.
func vstatic_cond(fc *VCheckContext, e syntax.AstExpr) (bool, error) {
	context := fc.Program
	switch e := e.(type) {
	case *syntax.Lit:
		switch e.Kind {
		case syntax.LIT_TRUE:
			return true, nil
		case syntax.LIT_FALSE:
			return false, nil
		}
	case *syntax.Unary:
		if e.Op == syntax.UNOP_NOT {
			v, err := vstatic_cond(fc, e.Operand)
			return !v, err
		}
	case *syntax.Binary:
		switch {
		case e.Op == syntax.OP_LAND || e.Op == syntax.OP_LOR:
			l, lerr := vstatic_cond(fc, e.Lhs)
			r, rerr := vstatic_cond(fc, e.Rhs)
			if lerr != nil {
				return false, lerr
			}
			if rerr != nil {
				return false, rerr
			}
			if e.Op == syntax.OP_LAND {
				return l && r, nil
			}
			return l || r, nil
		case e.Op >= syntax.OP_EQ && e.Op <= syntax.OP_GE:
			l, lerr := vstatic_int(fc, e.Lhs)
			r, rerr := vstatic_int(fc, e.Rhs)
			if lerr != nil {
				return false, lerr
			}
			if rerr != nil {
				return false, rerr
			}
			return vcompare(e.Op, l.Cmp(r)), nil
		}
	case *syntax.Name:
		if _, ok, err := vconst_int(fc, e); ok || err != nil {
			if err != nil {
				return false, err
			}
			return false, vf_fail(context, e.Token, 501, "a static_if condition is a bool constant; compare the integer, as in "+e.Token.Data+" != 0 [SPEC-static-if]")
		}
		return false, vstatic_name(fc, e.Token)
	}
	if _, ok, err := vconst_int(fc, e); ok || err != nil {
		if err != nil {
			return false, err
		}
		return false, vf_fail(context, e.ExprToken(), 501, "a static_if condition is a bool constant; compare the integer, as in N != 0 [SPEC-static-if]")
	}
	return false, vf_fail(context, e.ExprToken(), 501, "a static_if condition is a bool constant: true, false, comparisons of integer literals and C without a type, with && || ! [SPEC-static-if]")
}

// vstatic_int evaluates an operand of a comparison in a static_if condition.
func vstatic_int(fc *VCheckContext, e syntax.AstExpr) (*big.Int, error) {
	v, ok, err := vconst_int(fc, e)
	if err != nil || ok {
		return v, err
	}
	var blame syntax.AstExpr
	var find func(e syntax.AstExpr)
	find = func(e syntax.AstExpr) {
		if blame != nil {
			return
		}
		if _, ok, _ := vconst_int(fc, e); ok {
			return
		}
		switch e := e.(type) {
		case *syntax.Unary:
			find(e.Operand)
			return
		case *syntax.Binary:
			find(e.Lhs)
			find(e.Rhs)
			return
		}
		blame = e
	}
	find(e)
	if name, ok := blame.(*syntax.Name); ok {
		return nil, vstatic_name(fc, name.Token)
	}
	if blame == nil {
		blame = e
	}
	return nil, vf_fail(fc.Program, blame.ExprToken(), 501, "a static_if condition compares integer literals and C without a type (C NAME = 1) [SPEC-static-if]")
}

// vstatic_name reports a name in a condition inside a function that is not a C without a type.
func vstatic_name(fc *VCheckContext, token *syntax.Token) error {
	context := fc.Program
	if context.Broken[token.Data[strings.LastIndex(token.Data, ":")+1:]] {
		context.Silent++
		return base.ErrDiagnostic
	}
	return vf_fail(context, token, 501, token.Data+" is not a C without a type; a static_if condition uses integer literals and C NAME = 1 constants [SPEC-static-if]")
}

// vload_pending chooses the branches of the static_if items read so far, and of those that
// the chosen branches hold, in the order they were read (SPEC-static-if).
func vload_pending(context *VProgram) error {
	for len(context.Pending) > 0 {
		pending := context.Pending[0]
		context.Pending = context.Pending[1:]
		item := pending.Item
		fc := &VCheckContext{Program: context, Module: pending.Owner, Gate: pending.Gate}
		cond, err := vstatic_cond(fc, item.Cond)
		if err == base.ErrDiagnostic {
			vstatic_broken(context, item.Then)
			vstatic_broken(context, item.Orelse)
			continue
		}
		if err != nil {
			return err
		}
		branch := item.Then
		item.Chosen = 1
		if !cond {
			branch, item.Chosen = item.Orelse, 2
		}
		if err := vload_decls(context, pending.Owner, branch, &VGate{Parent: pending.Gate}, pending.Load); err != nil {
			return err
		}
	}
	return nil
}

// vstatic_broken marks the names declared in a branch whose condition failed: their uses fail
// without a diagnostic of their own.
func vstatic_broken(context *VProgram, decls []syntax.AstDecl) {
	for _, d := range decls {
		if s, ok := d.(*syntax.StaticIfItems); ok {
			vstatic_broken(context, s.Then)
			vstatic_broken(context, s.Orelse)
		} else if n := syntax.DeclName(d); n != nil {
			context.Break(n.Data)
		}
	}
}

// vchosen lists items with each static_if replaced by the items of its chosen branch.
func Vchosen(decls []syntax.AstDecl) []syntax.AstDecl {
	var out []syntax.AstDecl
	for _, d := range decls {
		s, ok := d.(*syntax.StaticIfItems)
		switch {
		case !ok:
			out = append(out, d)
		case s.Chosen == 1:
			out = append(out, Vchosen(s.Then)...)
		case s.Chosen == 2:
			out = append(out, Vchosen(s.Orelse)...)
		}
	}
	return out
}

// vcheck_static checks the statements of the chosen branch of a static_if statement in the
// enclosing block's scope; when its condition fails, the lets of both branches become NaT.
func vcheck_static(fc *VCheckContext, s *syntax.StaticIf, result *Node, terminated *int) error {
	cond, err := vstatic_cond(fc, s.Cond)
	if err == base.ErrDiagnostic {
		vstatic_nat_lets(fc, s)
		return nil
	}
	if err != nil {
		return err
	}
	branch := s.Then
	if !cond {
		branch = s.Orelse
	}
	if branch == nil {
		return nil
	}
	return vcheck_stmts(fc, branch.Stmts, result, terminated)
}

func vstatic_nat_lets(fc *VCheckContext, s *syntax.StaticIf) {
	for _, block := range []*syntax.AstBlock{s.Then, s.Orelse} {
		if block == nil {
			continue
		}
		for _, st := range block.Stmts {
			switch st := st.(type) {
			case *syntax.Let:
				ty := vtype_new(TYPE_NAT, "NaT", vcheck_function_owner(fc), st.Name)
				for _, name := range append([]*syntax.Token{st.Name}, st.Names...) {
					fc.Locals = append(fc.Locals, vlocal_new(name.Data, ty, name, 0))
				}
			case *syntax.StaticIf:
				vstatic_nat_lets(fc, st)
			}
		}
	}
}
