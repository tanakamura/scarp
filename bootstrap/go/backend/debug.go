// Debug information (docs/user_guide/debugging.md). Every machine instruction carries the
// origins it was made from; a checked node that leads to no instruction carries its fate.
// Frame rules are effects on the instructions that change them, and the rule at an
// instruction is found by walking the function's control flow. Nothing here changes the
// bytes of the program: the annotations are read only by the debug queries and checks.
package backend

import (
	"fmt"
	"scarpc/base"
	"scarpc/check"
	"scarpc/syntax"
	"strings"
)

const (
	ORIGIN_CODE     = 1 // computes the node
	ORIGIN_CHECK    = 2 // a run-time check of the node that branches to the trap
	ORIGIN_PROLOGUE = 3 // sets up the frame and spills the arguments
	ORIGIN_EPILOGUE = 4 // tears the frame down and returns
	ORIGIN_TRAP     = 5 // the trap a check branches to; its origin is the check's
)

var OriginRoles = map[int]string{ORIGIN_CODE: "code", ORIGIN_CHECK: "check", ORIGIN_PROLOGUE: "prologue",
	ORIGIN_EPILOGUE: "epilogue", ORIGIN_TRAP: "trap"}

var entryFrame = check.FrameRule{Base: VM_REG_RSP, Offset: 8}

// vorigin makes origin the origin of the instructions emitted until the returned function runs.
func vorigin(context *check.VProgram, origin check.Origin) func() {
	saved := context.Origin
	if origin.Function == nil {
		origin.Function = context.CurrentFunction
	}
	if origin.Node != nil && origin.Context == 0 {
		origin.Context = origin.Node.Context
	} else if origin.Node == nil && context.Origin != nil && origin.Context == 0 {
		origin.Context = context.Origin.Context
	}
	context.Origin = &origin
	if origin.Node != nil {
		if context.Visited == nil {
			context.Visited = map[*check.Node]bool{}
		}
		context.Visited[origin.Node] = true
	}
	return func() { context.Origin = saved }
}

// vnode makes node the origin of the code emitted until the returned function runs.
func vnode(context *check.VProgram, node *check.Node) func() {
	return vorigin(context, check.Origin{Node: node, Role: ORIGIN_CODE})
}

// vbegin makes node the origin of the code emitted until the returned function runs, and marks
// where its evaluation starts: the results of the expressions inside it are from an earlier
// pass from there until they are evaluated again.
func vbegin(context *check.VProgram, node *check.Node) func() {
	restore := vnode(context, node)
	start := len(context.Machine)
	return func() {
		restore()
		if len(context.Machine) > start {
			context.Machine[start].Begins = append(context.Machine[start].Begins, node)
		}
	}
}

// vexpr makes the expression node the origin of the code emitted until the returned function
// runs, and marks where its evaluation starts and that rax holds its result after its last
// instruction (a scalar's bits; the address of an aggregate, a storage or a view's target).
func vexpr(context *check.VProgram, node *check.Node) func() {
	restore := vbegin(context, node)
	start := len(context.Machine)
	return func() {
		restore()
		if len(context.Machine) == start {
			return
		}
		if ty := check.Unqualified(node.Type); ty != nil && ty.Kind != check.TYPE_VOID && ty.Kind != check.TYPE_NAT {
			last := &context.Machine[len(context.Machine)-1]
			last.Results = append(last.Results, node)
		}
	}
}

// vm_frame_effect records that the frame rule after the last emitted instruction is rule.
func vm_frame_effect(context *check.VProgram, rule check.FrameRule) {
	context.Machine[len(context.Machine)-1].Frame = &rule
}

// DebugFunction is one function's span of the machine instructions and the frame rule
// before each of its instructions.
type DebugFunction struct {
	Function *check.VFunction
	First    int // index of the function's label
	End      int
	Frames   map[int]check.FrameRule
}

// DebugInfo is the debug view of one generated program.
type DebugInfo struct {
	Program   *check.VProgram
	Lines     []textLine
	Functions []*DebugFunction
	Nodes     map[*check.Node][]int // instruction indices made from each node
	Fates     map[*check.Node]string
}

func isInstruction(i check.Instruction) bool {
	switch i.Opcode {
	case VM_SYNTAX, VM_GLOBAL, VM_FUNCTION_TYPE, VM_FUNCTION_NAME, VM_QUAD, VM_TEXT, VM_RODATA, VM_LABEL, VM_ALIGN:
		return false
	}
	return true
}

func isJump(op int) bool {
	switch op {
	case VM_JA, VM_JAE, VM_JB, VM_JBE, VM_JE, VM_JMP, VM_JNE, VM_JNZ, VM_JP, VM_JZ, VM_JGE, VM_JL, VM_JLE, VM_JG:
		return true
	}
	return false
}

// vdebug builds the debug view of a generated program and checks its invariants:
// every instruction has an origin, every checked node has instructions or a fate,
// and every instruction is reached with one frame rule.
func vdebug(p *check.VProgram, lines []textLine) (*DebugInfo, error) {
	info := &DebugInfo{Program: p, Lines: lines, Nodes: map[*check.Node][]int{}, Fates: map[*check.Node]string{}}
	var problems []string
	var current *DebugFunction
	for index, i := range p.Machine {
		if i.Opcode == VM_LABEL && i.Left.Kind == VM_OPERAND_SYMBOL {
			for _, f := range p.Functions {
				if f.ExternSymbol == "" && f.Label == i.Left.Name {
					current = &DebugFunction{Function: f, First: index}
					info.Functions = append(info.Functions, current)
				}
			}
		}
		if i.Opcode == VM_RODATA {
			current = nil
		}
		if current != nil {
			current.End = index + 1
		}
		if !isInstruction(i) {
			continue
		}
		if len(i.Origins) == 0 {
			problems = append(problems, fmt.Sprintf("instruction %d (%s) has no origin", index, asmOpcode(i.Opcode)))
		}
		for _, o := range i.Origins {
			if o.Node != nil {
				info.Nodes[o.Node] = append(info.Nodes[o.Node], index)
			}
		}
	}
	for _, f := range p.Functions {
		if f.ExternSymbol != "" {
			continue
		}
		for _, n := range f.CheckedNodes {
			switch {
			case len(info.Nodes[n]) > 0:
			case p.Fates[n] != "":
				info.Fates[n] = p.Fates[n]
			case p.Visited[n]:
				info.Fates[n] = check.FATE_FOLDED
			default:
				problems = append(problems, fmt.Sprintf("%s: %s node at %s has no instruction and no fate", f.Name, nodeKindName(n.Kind), tokenPlace(n.Token)))
			}
		}
	}
	for _, df := range info.Functions {
		problems = append(problems, df.walkFrames(p.Machine)...)
	}
	if len(problems) > 0 {
		if len(problems) > 10 {
			problems = append(problems[:10], fmt.Sprintf("... %d more", len(problems)-10))
		}
		return info, fmt.Errorf("debug information is inconsistent:\n  %s", strings.Join(problems, "\n  "))
	}
	return info, nil
}

// walkFrames finds the frame rule before each instruction along the control flow, and
// reports a join that is reached with two rules.
func (df *DebugFunction) walkFrames(machine []check.Instruction) []string {
	labels := map[string]int{}
	for index := df.First; index < df.End; index++ {
		if machine[index].Opcode == VM_LABEL {
			labels[operandText(machine[index].Left)] = index
		}
	}
	df.Frames = map[int]check.FrameRule{}
	var problems []string
	type state struct {
		at   int
		rule check.FrameRule
	}
	work := []state{{df.First, entryFrame}}
	for len(work) > 0 {
		s := work[len(work)-1]
		work = work[:len(work)-1]
		for at, rule := s.at, s.rule; at < df.End; at++ {
			if seen, ok := df.Frames[at]; ok {
				if seen != rule {
					problems = append(problems, fmt.Sprintf("%s: instruction %d is reached with CFA %s and %s", df.Function.Name, at, FrameRuleText(seen), FrameRuleText(rule)))
				}
				break
			}
			df.Frames[at] = rule
			i := machine[at]
			if i.Frame != nil {
				rule = *i.Frame
			}
			if isJump(i.Opcode) && i.Left.Kind == VM_OPERAND_LABEL {
				if target, ok := labels[operandText(i.Left)]; ok {
					work = append(work, state{target, rule})
				}
			}
			if i.Opcode == VM_JMP || i.Opcode == VM_RET || i.Opcode == VM_UD2 {
				break
			}
		}
	}
	return problems
}

func tokenPlace(t *syntax.Token) string {
	if t == nil || t.Source == nil {
		return "?"
	}
	line, column := base.Position(t.Source.Data, t.Offset)
	return fmt.Sprintf("%s:%d:%d %q", t.Source.Path, line, column, t.Data)
}

func nodeKindName(kind int) string {
	return fmt.Sprintf("kind %d", kind)
}

// FunctionAt finds the function that contains instruction index.
func (info *DebugInfo) FunctionAt(index int) *DebugFunction {
	for _, df := range info.Functions {
		if df.First <= index && index < df.End {
			return df
		}
	}
	return nil
}

// InstructionAt finds the instruction that covers offset of .text.
func (info *DebugInfo) InstructionAt(offset int) int {
	for index, line := range info.Lines {
		if line.Encoded != nil && line.Offset <= offset && offset < line.Offset+len(line.Encoded.code) {
			return index
		}
	}
	return -1
}

// Spelling is the assembly of instruction index.
func (info *DebugInfo) Spelling(index int) string {
	var out []byte
	asmInstruction(&out, info.Program.Machine[index], info.Lines[index])
	text := string(out)
	if at := strings.Index(text, " # "); at >= 0 {
		text = text[at+3:]
	}
	return strings.TrimSpace(text)
}

// CodegenDebug generates p and returns its object bytes with the debug view.
func CodegenDebug(p *check.VProgram) ([]byte, *DebugInfo, error) {
	vagenerate(p)
	img := place(p.Machine, p.Rodata, p.Data)
	info, err := vdebug(p, img.Lines)
	return objectFile(img, p.Machine), info, err
}

// bodyFrame is the rule once the prologue saved the caller's rsp (CFA-16) at rbp-8.
var BodyFrame = check.FrameRule{Base: VM_REG_RBP, Indirect: true, Deref: -8, Offset: 16, SavedRBP: true}

// Location is where a value can be: a register (0-15 general, 16-31 xmm) or Width bytes at
// rbp+Offset.
type Location struct {
	Register int
	Memory   bool
	Offset   int64
	Width    int
}

func (l Location) String() string {
	switch {
	case l.Memory:
		return fmt.Sprintf("[rbp%+d]", l.Offset)
	case l.Register >= 16:
		return fmt.Sprintf("xmm%d", l.Register-16)
	}
	return asmReg(l.Register, 8)
}

// Values maps each location to the expressions whose latest result it holds.
type Values map[Location]map[*check.Node]bool

func (v Values) clone() Values {
	out := Values{}
	for l, nodes := range v {
		copied := map[*check.Node]bool{}
		for n := range nodes {
			copied[n] = true
		}
		out[l] = copied
	}
	return out
}

// meet keeps what both hold; it reports whether v changed.
func (v Values) meet(other Values) bool {
	changed := false
	for l, nodes := range v {
		for n := range nodes {
			if !other[l][n] {
				delete(nodes, n)
				changed = true
			}
		}
		if len(nodes) == 0 {
			delete(v, l)
		}
	}
	return changed
}

func (v Values) forget(n *check.Node) {
	v.forgetIf(func(held *check.Node) bool { return held == n })
}

func (v Values) forgetIf(drop func(*check.Node) bool) {
	for l, nodes := range v {
		for n := range nodes {
			if drop(n) {
				delete(nodes, n)
			}
		}
		if len(nodes) == 0 {
			delete(v, l)
		}
	}
}

func (v Values) kill(l Location) {
	if !l.Memory {
		delete(v, l)
		return
	}
	for held := range v {
		if held.Memory && held.Offset < l.Offset+int64(l.Width) && l.Offset < held.Offset+int64(held.Width) {
			delete(v, held)
		}
	}
}

// valueSize is how many bytes of a location an expression's result takes.
func ValueSize(n *check.Node) int {
	ty := check.Unqualified(n.Type)
	if ty.Size > 0 && ty.Size <= 8 && ty.Kind != check.TYPE_RECORD && ty.Kind != check.TYPE_ARRAY && ty.Kind != check.TYPE_SLICE && ty.Kind != check.TYPE_STORAGE {
		return ty.Size
	}
	return 8 // an address
}

// read is what location l, read with operand o, holds.
func (v Values) read(o *check.Operand) map[*check.Node]bool {
	out := map[*check.Node]bool{}
	l, ok := operandLocation(o)
	if !ok {
		return out
	}
	width := o.Width
	if width == 0 || !l.Memory && o.Kind == VM_OPERAND_XMM {
		width = 8
	}
	for held, nodes := range v {
		if held.Memory != l.Memory || held.Register != l.Register || held.Memory && held.Offset != l.Offset {
			continue
		}
		for n := range nodes {
			if ValueSize(n) <= width && (!held.Memory || ValueSize(n) <= held.Width) {
				out[n] = true
			}
		}
	}
	return out
}

func operandLocation(o *check.Operand) (Location, bool) {
	switch {
	case o == nil:
	case o.Kind == VM_OPERAND_REG:
		return Location{Register: o.Reg}, true
	case o.Kind == VM_OPERAND_XMM:
		return Location{Register: 16 + o.Reg}, true
	case o.Kind == VM_OPERAND_MEMORY && o.Reg == VM_REG_RBP:
		width := o.Width
		if width == 0 {
			width = 8
		}
		return Location{Memory: true, Offset: o.Displacement, Width: width}, true
	}
	return Location{}, false
}

var callerSaved = []int{VM_REG_RAX, VM_REG_RCX, VM_REG_RDX, VM_REG_RSI, VM_REG_RDI, VM_REG_R8, VM_REG_R9, VM_REG_R10, VM_REG_R11}

// valueFlow follows where the results of expressions are along a function's control flow.
type valueFlow struct {
	parents map[*check.Node]*check.Node
	df      *DebugFunction
	machine []check.Instruction
	escaped []Location // frame objects whose address is taken; a store through a pointer may write them
	all     bool       // an address into the frame that no object holds was taken
}

func NewValueFlow(df *DebugFunction, machine []check.Instruction) *valueFlow {
	f := &valueFlow{df: df, machine: machine, parents: map[*check.Node]*check.Node{}}
	for _, n := range df.Function.CheckedNodes {
		nodeChildren(n, func(child *check.Node) { f.parents[child] = n })
	}
	objects := map[int64]int{}
	for _, local := range df.Function.Locals {
		objects[-int64(local.Slot)] = check.Unqualified(local.Typ).Size
	}
	for _, n := range df.Function.CheckedNodes {
		if n.Slot != 0 {
			size := check.Unqualified(n.Type).Size
			if check.Unqualified(n.Type).Kind == check.TYPE_STORAGE || size < 8 {
				size = 8
			}
			objects[-int64(n.Slot)] = size
		}
	}
	for index := df.First; index < df.End; index++ {
		i := machine[index]
		if i.Opcode != VM_LEA || i.Right == nil || i.Right.Kind != VM_OPERAND_MEMORY || i.Right.Reg != VM_REG_RBP {
			continue
		}
		found := false
		for start, size := range objects {
			if start <= i.Right.Displacement && i.Right.Displacement < start+int64(size) {
				f.escaped = append(f.escaped, Location{Memory: true, Offset: start, Width: size})
				found = true
			}
		}
		f.all = f.all || !found
	}
	return f
}

func (f *valueFlow) storeThroughPointer(v Values) {
	if f.all {
		for l := range v {
			if l.Memory {
				delete(v, l)
			}
		}
		return
	}
	for _, l := range f.escaped {
		v.kill(l)
	}
}

// step applies instruction i to v.
func (f *valueFlow) step(i check.Instruction, v Values) {
	for _, b := range i.Begins {
		v.forgetIf(func(n *check.Node) bool {
			for ; n != nil; n = f.parents[n] {
				if n == b {
					return true
				}
			}
			return false
		})
	}
	switch i.Opcode {
	case VM_CMP, VM_TEST, VM_UCOMISD, VM_UCOMISS, VM_PUSH, VM_RET, VM_UD2, VM_LABEL, VM_FLD, VM_FILD, VM_FLDCW,
		VM_FUCOMIP, VM_FADD, VM_FSUB, VM_FRNDINT, VM_FNCLEX:
	case VM_CQO:
		v.kill(Location{Register: VM_REG_RDX})
	case VM_DIV, VM_IDIV:
		v.kill(Location{Register: VM_REG_RAX})
		v.kill(Location{Register: VM_REG_RDX})
	case VM_CALL:
		for _, r := range callerSaved {
			v.kill(Location{Register: r})
		}
		for r := 16; r < 32; r++ {
			v.kill(Location{Register: r})
		}
		f.storeThroughPointer(v)
	case VM_REP_MOVSB, VM_REP_STOSB:
		for _, r := range []int{VM_REG_RCX, VM_REG_RSI, VM_REG_RDI} {
			v.kill(Location{Register: r})
		}
		f.storeThroughPointer(v)
	default:
		if isJump(i.Opcode) {
			break
		}
		var copied map[*check.Node]bool
		switch i.Opcode {
		case VM_MOV, VM_MOVQ, VM_MOVD, VM_MOVSX, VM_MOVSXD, VM_MOVZX:
			copied = v.read(i.Right)
		}
		l, ok := operandLocation(i.Left)
		if !ok {
			if i.Left != nil && i.Left.Kind == VM_OPERAND_MEMORY {
				if i.Left.Reg != VM_REG_RSP {
					f.storeThroughPointer(v) // the stack below the frame holds no frame object
				}
			}
			break
		}
		v.kill(l)
		if len(copied) > 0 {
			v[l] = copied
		}
	}
	for _, n := range i.Results {
		v.forget(n)
		rax := Location{Register: VM_REG_RAX}
		if v[rax] == nil {
			v[rax] = map[*check.Node]bool{}
		}
		v[rax][n] = true
	}
}

// before finds what holds the results of expressions before instruction at: what every path
// from the function's entry leaves there.
func (f *valueFlow) Before(at int) Values {
	labels := map[string]int{}
	for index := f.df.First; index < f.df.End; index++ {
		if f.machine[index].Opcode == VM_LABEL {
			labels[operandText(f.machine[index].Left)] = index
		}
	}
	in := map[int]Values{f.df.First: {}}
	work := []int{f.df.First}
	for len(work) > 0 {
		index := work[len(work)-1]
		work = work[:len(work)-1]
		v := in[index].clone()
		i := f.machine[index]
		f.step(i, v)
		var next []int
		if i.Opcode != VM_JMP && i.Opcode != VM_RET && i.Opcode != VM_UD2 && index+1 < f.df.End {
			next = append(next, index+1)
		}
		if isJump(i.Opcode) && i.Left.Kind == VM_OPERAND_LABEL {
			if target, ok := labels[operandText(i.Left)]; ok {
				next = append(next, target)
			}
		}
		for _, n := range next {
			if seen, ok := in[n]; !ok {
				in[n] = v.clone()
				work = append(work, n)
			} else if seen.meet(v) {
				work = append(work, n)
			}
		}
	}
	if v, ok := in[at]; ok {
		return v
	}
	return Values{}
}

// nodeChildren calls visit for each checked node directly under n.
func nodeChildren(n *check.Node, visit func(*check.Node)) {
	for _, child := range []*check.Node{n.Left, n.Right, n.Target, n.Base, n.Index, n.Value, n.Callee, n.Condition,
		n.ThenBranch, n.ElseBranch, n.Body, n.First, n.Last} {
		if child != nil {
			visit(child)
		}
	}
	for _, list := range [][]*check.Node{n.Arguments, n.Values, n.Statements} {
		for _, child := range list {
			if child != nil {
				visit(child)
			}
		}
	}
	for _, r := range n.RecordInitializers {
		if r.Value != nil {
			visit(r.Value)
		}
	}
}

// frameRuleText spells a frame rule: base+offset, or *(base+deref)+offset when indirect.
func FrameRuleText(r check.FrameRule) string {
	if r.Indirect {
		return fmt.Sprintf("*(%s%+d)%+d", asmReg(r.Base, 8), r.Deref, r.Offset)
	}
	return fmt.Sprintf("%s%+d", asmReg(r.Base, 8), r.Offset)
}
