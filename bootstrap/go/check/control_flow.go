// Control-flow graph: short-circuit-aware continuation analysis, CFG construction, and
// reachability (noreturn and missing-value checks). A defer statement falls through; the graph
// does not follow its body to the exits that run it (SPEC-flow-defer).
package check

import (
	"scarpc/syntax"
)

// SPEC-flow-reachability, SPEC-attribute-noreturn: operand evaluation and short-circuiting determine normal continuation.
func vexpr_continues(node *Node) bool {
	if node == nil {
		return true
	}
	kind := node.Kind
	if kind == NODE_AUTOVIEW || kind == NODE_SUPPRESS_VIEW {
		return vexpr_continues(node.Value)
	}
	if kind == NODE_CALL || kind == NODE_INLINE {
		if node.Callee != nil {
			if !vexpr_continues(node.Callee) {
				return false
			}
		}
		for _, argument := range node.Arguments {
			if !vexpr_continues(argument) {
				return false
			}
		}
		return node.FunctionType.Attributes&1 == 0
	}
	if kind == NODE_MMIO {
		return vexpr_continues(node.Left) && vexpr_continues(node.Right)
	}
	if kind == NODE_BINARY {
		operation := node.Operator
		left := node.Left
		for left.Kind == NODE_AUTOVIEW {
			left = left.Value
		}
		if !vexpr_continues(left) {
			return false
		}
		if operation == syntax.OP_LAND || operation == syntax.OP_LOR {
			rightRequired := false
			if left.Kind == NODE_LITERAL {
				trueLiteral := left.Token.Data == "true"
				falseLiteral := left.Token.Data == "false"
				if trueLiteral && operation == syntax.OP_LAND {
					rightRequired = true
				}
				if falseLiteral && operation == syntax.OP_LOR {
					rightRequired = true
				}
			}
			if rightRequired {
				return vexpr_continues(node.Right)
			}
			return true
		}
		if operation == syntax.OP_LNOT {
			return true
		}
		return vexpr_continues(node.Right)
	}
	if kind == NODE_CONVERT {
		return vexpr_continues(node.Value)
	}
	if kind == NODE_FIELD {
		return vexpr_continues(node.Base)
	}
	if kind == NODE_CONVERT || kind == NODE_DEREF || kind == NODE_ADDRESS || kind == NODE_CAST {
		return vexpr_continues(node.Value)
	}
	if kind == NODE_AREF {
		return vexpr_continues(node.Base) && vexpr_continues(node.Index)
	}
	if kind == NODE_OFFSET {
		return vexpr_continues(node.Base) && vexpr_continues(node.Index)
	}
	if kind == NODE_RECORD {
		for _, initializer := range node.RecordInitializers {
			if !vexpr_continues(initializer.Value) {
				return false
			}
		}
		return true
	}
	if kind == NODE_ARRAY_LITERAL {
		for _, value := range node.Values {
			if !vexpr_continues(value) {
				return false
			}
		}
		return true
	}
	if kind == NODE_SUBSLICE {
		return vexpr_continues(node.Base) && (vexpr_continues(node.First) && vexpr_continues(node.Last))
	}
	return true
}

// vflow: build the CFG vertex for node.
func vflow(node *Node, following, breakTarget, continueTarget *VCFGVertex) *VCFGVertex {
	if node == nil {
		return following
	}
	kind := node.Kind
	if kind == NODE_BLOCK {
		statements := node.Statements
		countValue := len(statements)
		entry := following
		for countValue > 0 {
			countValue = countValue - 1
			entry = vflow(statements[countValue], entry, breakTarget, continueTarget)
		}
		return entry
	}
	if kind == NODE_DISCARD_CALL {
		if !vexpr_continues(node.Value) {
			return nil
		}
	}
	if kind == NODE_LET {
		if !vexpr_continues(node.Value) {
			return nil
		}
	}
	if kind == NODE_SET {
		if !vexpr_continues(node.Target) {
			return nil
		}
		if !vexpr_continues(node.Value) {
			return nil
		}
	}
	if kind == NODE_RETURN {
		if !vexpr_continues(node.Value) {
			return nil
		}
	}
	if kind == NODE_IF || kind == NODE_WHILE {
		if !vexpr_continues(node.Condition) {
			return nil
		}
	}
	vertex := vcfgvertex_new(kind)
	if kind == NODE_RETURN || kind == NODE_TRAP {
		return vertex
	}
	if kind == NODE_BREAK {
		vertex.Successor = breakTarget
		return vertex
	}
	if kind == NODE_CONTINUE {
		vertex.Successor = continueTarget
		return vertex
	}
	if kind == NODE_IF || kind == NODE_WHILE {
		condition := node.Condition
		for condition.Kind == NODE_AUTOVIEW {
			condition = condition.Value
		}
		truth := 0
		if condition.Kind == NODE_LITERAL {
			if condition.Token.Data == "false" {
				truth = 1
			}
			if condition.Token.Data == "true" {
				truth = 2
			}
		}
		var yes *VCFGVertex
		no := following
		if kind == NODE_WHILE {
			yes = vflow(node.Body, vertex, following, vertex)
		} else {
			yes = vflow(node.ThenBranch, following, breakTarget, continueTarget)
			no = vflow(node.ElseBranch, following, breakTarget, continueTarget)
		}
		if truth != 1 {
			vertex.Successor = yes
		}
		if truth != 2 {
			vertex.Alternate = no
		}
		return vertex
	}
	vertex.Successor = following
	return vertex
}

// vflow_push (queue of unvisited vertices).
func vflow_push(queue *[]*VCFGVertex, vertex *VCFGVertex) {
	if vertex == nil {
		return
	}
	if vertex.Visited == 0 {
		vertex.Visited = 1
		*queue = append(*queue, vertex)
	}
}

// SPEC-flow-reachability: follow the CFG to reachable returns and function end.
func vcheck_flow(fc *VCheckContext, body *Node) error {
	finish := vcfgvertex_new(0)
	entry := vflow(body, finish, nil, nil)
	var queue []*VCFGVertex
	vflow_push(&queue, entry)
	for i := 0; i < len(queue); i++ {
		vertex := queue[i]
		vflow_push(&queue, vertex.Successor)
		vflow_push(&queue, vertex.Alternate)
	}
	function := fc.Function
	isNoreturn := function.Attributes&1 != 0
	for _, reachableVertex := range queue {
		if isNoreturn && reachableVertex.Kind == NODE_RETURN {
			return vf_fail(fc.Program, function.Token, 510, "noreturn function has a reachable return [SPEC-attribute-noreturn]")
		}
	}
	resultType := function.Result
	if finish.Visited != 0 && (resultType.Kind != TYPE_VOID || function.Attributes&1 != 0) {
		return vf_fail(fc.Program, function.Token, 510, "function may reach end without a value [SPEC-flow-reachability]")
	}
	return nil
}
