// The machine program a VProgram holds once it is generated: instructions and their operands, string
// and global data, the origins of instructions, traps, frame rules, and the fates of nodes that lead to
// no instruction (debug.go reads them).
package check

type Operand struct {
	Kind         int
	Reg          int
	Width        int
	Displacement int64
	Name         string
	Family       int
	First        uint64
	Reference    *Operand
	// GOT marks a symbol the object does not define (a C function or C data): its address is read from the
	// GOT, and a rip-relative operand of it is [rip+symbol@GOTPCREL].
	GOT bool
}

type Instruction struct {
	Opcode  int
	Left    *Operand
	Right   *Operand
	Origins []Origin   // what the instruction was made from (debug.go)
	Frame   *FrameRule // the frame rule after the instruction, when it changes it
	Begins  []*Node    // nodes whose evaluation starts here
	Results []*Node    // expressions whose result rax holds after the instruction
}

type StringData struct {
	Label *Operand
	Bytes string
}

// GlobalData is the storage of a V that the program defines: Bytes in .data, or Size zero
// bytes in .bss when it has no value. Global names it when it is exported.
type GlobalData struct {
	Label  *Operand
	Global bool
	Bytes  []byte
	Size   int
	Align  int
}

// Origin is one reason an instruction exists. Function is set for every instruction of a
// function; Node is nil for instructions that belong to no node (most of the prologue).
// Context is the inline expansion the instruction belongs to (VProgram.Expansions): 0 is the
// function's own body.
type Origin struct {
	Node     *Node
	Function *VFunction
	Role     int
	Context  int
}

// Fates of checked nodes that lead to no instruction of their own.
const (
	FATE_FOLDED      = "folded into its parent's instructions" // an operand the parent encodes (an immediate, an address, a call target)
	FATE_VIEW        = "a view of its operand; the operand's instructions"
	FATE_CALL_TARGET = "the target of a direct call, resolved at compile time"
)

// FrameRule is the canonical frame address (CFA) at an instruction: Base+Offset, or
// *(Base+Deref)+Offset when Indirect. The return address is at CFA-8; once SavedRBP,
// the caller's rbp is at CFA-16.
type FrameRule struct {
	Base     int
	Indirect bool
	Deref    int64
	Offset   int64
	SavedRBP bool
}

// vfate records why node leads to no instruction of its own.
func Vfate(context *VProgram, node *Node, fate string) {
	if context.Fates == nil {
		context.Fates = map[*Node]string{}
	}
	context.Fates[node] = fate
}

// Trap is the trap of one check: its label and the origin of its ud2.
type Trap struct {
	Label  *Operand
	Origin Origin
}
