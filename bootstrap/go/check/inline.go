// Inline expansion (SPEC-attribute-inline). A call written inline f(...) of an F declared with
// attr(inline) is checked like any other call. Once every body is checked without a
// diagnostic, each such call is expanded: the callee's body is checked again, in the module
// and scope of its definition, as part of the caller, so its nodes and locals take slots in the
// caller's frame and each expansion has its own. The arguments bind the parameters in order;
// a ret leaves the expansion with its result. Calls not written inline are never expanded.
package check

import "fmt"

// vinline_call makes the checked call node, written inline, an expansion: recorded while the
// bodies are checked on their own, made at once inside another expansion.
func vinline_call(fc *VCheckContext, node *Node) (*Node, error) {
	node.Kind = NODE_INLINE
	if fc.Chain == nil {
		fc.Function.InlineCalls = append(fc.Function.InlineCalls, node)
		return node, nil
	}
	return node, vexpand(fc, node)
}

// vinline_program reports inline calls that lead back to their caller, then expands the
// inline calls of every body.
func vinline_program(context *VProgram) error {
	for _, f := range context.Functions {
		for _, call := range f.InlineCalls {
			if vinline_reaches(call.Function, f, map[*VFunction]bool{}) {
				vd_add(context, call.Token, 502, "inline calls from "+call.Function.Name+" lead back to "+f.Name+
					", so the expansion would contain itself; call one of them without inline [SPEC-attribute-inline]")
			}
		}
	}
	if len(context.Diagnostics)+context.Silent > 0 {
		return nil
	}
	for _, f := range context.Functions {
		for _, call := range f.InlineCalls {
			if err := vexpand(&VCheckContext{Program: context, Function: f}, call); err != nil {
				return err
			}
		}
	}
	return nil
}

// vinline_reaches reports whether the inline calls of from lead to to.
func vinline_reaches(from, to *VFunction, seen map[*VFunction]bool) bool {
	if from == to {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	for _, call := range from.InlineCalls {
		if vinline_reaches(call.Function, to, seen) {
			return true
		}
	}
	return false
}

// vexpand checks the callee's body for the call made in fc. call.Body becomes a block that
// binds each parameter to its argument, in order, and then runs the body.
func vexpand(fc *VCheckContext, call *Node) error {
	context := fc.Program
	callee := call.Function
	frame := fc.Function
	if fc.Frame != nil {
		frame = fc.Frame
	}
	chain := fc.Chain
	if chain == nil {
		chain = []*VFunction{fc.Function}
	}
	context.Expansions = append(context.Expansions, call)
	sub := &VCheckContext{Program: context, Function: callee, Frame: frame, Expansion: call,
		Context: len(context.Expansions), Chain: append(append([]*VFunction{}, chain...), callee)}
	voidType := vprim(context, TYPE_VOID)
	body := vnode_struct(sub, NODE_BLOCK, voidType, call.Token)
	for i, parameter := range callee.Parameters {
		bind := vnode_struct(sub, NODE_LET, voidType, parameter.Token)
		bind.Local = vlocal(sub, parameter.Token, parameter.Typ)
		bind.Value = call.Arguments[i]
		body.Statements = append(body.Statements, bind)
	}
	before := len(context.Diagnostics) + context.Silent
	inner, err := vcheck_block(sub, callee.Body)
	if err != nil || len(context.Diagnostics)+context.Silent != before {
		return fmt.Errorf("internal error: the inline expansion of %s in %s did not check", callee.Name, chain[0].Name)
	}
	body.Statements = append(body.Statements, inner)
	call.Body = body
	call.Count = len(callee.Parameters)
	call.Arguments = nil
	frame.Locals = append(frame.Locals, sub.Locals...)
	return nil
}
