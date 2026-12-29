// The checked program: semantic types, modules, declarations, functions, checked Nodes, and their
// constants. The source AST is in package syntax.
package check

import (
	"math/big"
	"scarpc/syntax"
)

type Type struct {
	Kind         int
	Name         string
	Owner        *VModule
	Visible      int // pub (SPEC-module-visibility)
	Target       *Type
	RecordFields []*VField
	Parameters   []*Type
	FieldCount   int
	Size         int
	Alignment    int
	ResolveState int
	Canonical    *Type
	Token        *syntax.Token
	Result       *Type
	LayoutState  int
	ArrayCount   *syntax.Token // integer or constant name
	Attributes   int
	IsParam      bool      // a type parameter: an opaque record without a layout
	TypeParams   []*Type   // of a generic record
	Generic      *Type     // the generic record of an instance
	TypeArgs     []*Type   // of an instance, or written on a NAMED type
	Instances    []*Type   // of a generic record, one for each list of arguments
	Bare         bool      // a NAMED type that may name a generic record without arguments
	Enum         bool      // a record declared with E: a tag and the data at one offset
	Union        bool      // a record declared with attr(union): every field at offset 0
	Tuple        bool      // the generic record of the tuples of one element count, fields 0, 1, ...
	Variants     []*VField // of an enum, in order; TypeRef nil for a variant without data
}

// VModule is one module of the module tree (SPEC-module-composition): its declarations by
// namespace, its children, its use bindings and the files it was read from.
type VModule struct {
	Name           string
	Parent         *VModule
	Directory      string
	Visible        int // pub mod
	Types          []*Type
	Functions      []*VFunction
	ConstantValues []*VConstant
	Globals        []*VGlobal
	Children       []*VModule
	Imports        []*VImport
	Files          []*syntax.VSource
	Source         *syntax.VSource // the entry file: name/lib.scarp, or the program's entry
	Gate           *VGate          // the static_if branch its mod line was read in; nil outside any
}

// VGate is one chosen static_if branch (SPEC-static-if): what was read in it exists only
// because of it. Parent is the branch the static_if itself was read in.
type VGate struct {
	Parent *VGate
}

// vgate_sees reports whether a condition read in branch at may use a declaration read in
// branch of: one that is read whenever the condition is.
func vgate_sees(at, of *VGate) bool {
	for g := at; ; g = g.Parent {
		if g == of {
			return true
		}
		if g == nil {
			return false
		}
	}
}

// VPending is a static_if item waiting for its condition (vload_program).
type VPending struct {
	Item  *syntax.StaticIfItems
	Owner *VModule
	Gate  *VGate
	Load  UnitLoader
}

// VImport is one use binding of a module.
type VImport struct {
	Path   string
	Group  *syntax.Token // the path of the module of a use of several names, else nil
	Alias  string
	Owner  *VModule
	Target *VDeclaration
	Space  int
	State  int // 0 unresolved, 1 resolving, 2 resolved, 3 failed
	Token  *syntax.Token
	At     *syntax.Token // the path
	Gate   *VGate
}

// VDeclaration is what a name or path names in one namespace.
type VDeclaration struct {
	Type     *Type
	Function *VFunction
	Value    *VNamedValue
	Module   *VModule
}

// VProgram is one program being compiled.
type VProgram struct {
	syntax.Report                 // the diagnostics of reading and checking it
	Expansions      []*Node       // the inline expansions; an origin's Context n is Expansions[n-1]
	InlineEnds      map[*Node]int // the end label of each expansion (vainline)
	TypeScope       []*Type       // the type parameters of the declaration being read
	Types           []*Type
	Functions       []*VFunction
	Constants       []*VConstant
	Sources         []*syntax.VSource
	Assembly        []byte
	Machine         []Instruction
	Rodata          []StringData
	Data            []GlobalData
	RootModule      *VModule
	Modules         []*VModule
	CurrentFunction *VFunction
	TransientDepth  int
	NextLabel       int
	Primitives      []*Type
	Globals         []*VGlobal
	LoopMark        int
	Unknown         map[string][2]int               // an unknown name's diagnostic: its index and how many uses it covers
	Tuples          map[int]*Type                   // the generic record of the tuples of each element count (SPEC-types-tuples)
	References      map[*syntax.Token]*syntax.Token // reference token -> token of the declaration it names
	Pending         []*VPending
	Silent          int              // failures on broken names, whose diagnostic is already reported
	Origin          *Origin          // origin of the instructions being emitted
	Visited         map[*Node]bool   // nodes code generation was asked for
	Fates           map[*Node]string // why a node leads to no instruction
	Traps           []Trap           // traps of the current function's checks, placed after its body
	NextTrap        int
}

type VConstant struct {
	Name        string
	Owner       *VModule
	Visible     int
	TypeRef     *Type
	Typ         *Type
	Initializer *syntax.Token
	Bits        uint64
	Literal     *big.Int // the value of a C without a type: a literal of literal type
	State       int
	Token       *syntax.Token
	Gate        *VGate
}

// VGlobal is a V: data of C (V name: T extern "sym") or data the program defines (Defined),
// zero or Init, exported under Symbol when Symbol is set (SPEC-symbol-data).
type VGlobal struct {
	Name    string
	Owner   *VModule
	Visible int
	TypeRef *Type
	Typ     *Type
	Token   *syntax.Token
	Symbol  string
	Defined bool
	Init    *syntax.Lit
	Bits    uint64 // the value of Init
	Index   int    // the label of defined data, .Lscarp_data_Index: its place among the defined V
}

type VNamedValue struct {
	Kind     int
	Constant *VConstant
	Global   *VGlobal
}

type VField struct {
	Name    string
	TypeRef *Type
	Typ     *Type
	Offset  int
	Token   *syntax.Token
	Tag     int // of a variant
}

type VParameter struct {
	Name    string
	TypeRef *Type
	Typ     *Type
	Local   *VLocal
	Token   *syntax.Token
}

type VLocal struct {
	Name   string
	Typ    *Type
	Token  *syntax.Token
	Slot   int
	Active int
	// Context is the inline expansion the local belongs to (0: the function's own body).
	Context int
}

type VABILocation struct {
	IsStack     int
	StackOffset int
	Registers   []int
}

type VABIPlan struct {
	Arguments     []*VABILocation
	StackBytes    int
	StackAlign    int
	GpCount       int
	FpCount       int
	ResultByRef   int
	ResultClasses []int
}

type VCFGVertex struct {
	Successor *VCFGVertex
	Alternate *VCFGVertex
	Visited   int
	Kind      int
}

type VFunction struct {
	Name              string
	TypeParams        []*Type
	Owner             *VModule
	Visible           int
	Parameters        []*VParameter
	ResultRef         *Type
	Result            *Type
	Body              *syntax.AstBlock
	ExportSymbol      string
	ExternSymbol      string
	Signature         *Type
	Token             *syntax.Token
	Label             string
	Locals            []*VLocal
	StackSize         int
	FrameAlignment    int
	PersistentStaging int
	ReturnSlot        int
	CheckedBody       *Node
	CheckedNodes      []*Node
	ABIPlan           *VABIPlan
	Attributes        int     // noreturn and returns_twice, as in the fn type
	Inline            bool    // attr(inline): calls written inline f(...) expand the body (SPEC-attribute-inline)
	InlineCalls       []*Node // the inline calls of the body, expanded once every body is checked (inline.go)
}

type VCheckContext struct {
	RecordType syntax.AstType // the type of the record literal being resolved
	Program    *VProgram
	Function   *VFunction
	Locals     []*VLocal
	LoopDepth  int
	// The defer statements of the open blocks, outermost first (SPEC-flow-defer); LoopDefers
	// is how many of them were open when the innermost while body began, and DeferDepth how
	// many defer bodies are being checked.
	Defers     []*Node
	LoopDefers int
	DeferDepth int
	// NaT bookkeeping (vcheck_expr): how many expressions turned out NaT, and the diagnostics
	// reported up to the last of them.
	NaTs           int
	NaTDiagnostics int
	// Module is the module of a static_if condition read outside a function (Function nil),
	// and Gate the branch it was read in.
	Module *VModule
	Gate   *VGate
	// An inline expansion (inline.go) checks the callee's body as Function, with its nodes and
	// locals in the frame of Frame; Expansion is the expanded call, Context its number, and
	// Chain the functions being expanded, outermost first.
	Frame     *VFunction
	Expansion *Node
	Context   int
	Chain     []*VFunction
}

type VRecordInitializer struct {
	Value *Node
	Field *VField
}

// Node (checked node).
type Node struct {
	Kind               int
	Type               *Type
	Slot               int
	Token              *syntax.Token
	Left               *Node
	Right              *Node
	Target             *Node
	Base               *Node
	Index              *Node
	Value              *Node
	Callee             *Node
	Condition          *Node
	ThenBranch         *Node
	ElseBranch         *Node
	Body               *Node
	First              *Node
	Last               *Node
	Arguments          []*Node
	Values             []*Node
	RecordInitializers []*VRecordInitializer
	Statements         []*Node
	OperandType        *Type
	ContainerType      *Type
	FunctionType       *Type
	Function           *VFunction
	Constant           *VConstant
	Global             *VGlobal
	Local              *VLocal
	Field              *VField
	Defers             []*Node // a block, break, continue or ret: the defer bodies it runs, in order
	Bits               uint64
	Operator           int
	Flags              int
	Bounds             int
	Count              int
	BackingBytes       int
	Expansion          *Node // a ret in an inline expansion: the expanded call it leaves
	Context            int   // the inline expansion the node was checked in (0: the function's own body)
}

type VLowerContext struct {
	Function    *VFunction
	FrameOffset int
}

const (
	VDECL_CONSTANT = 0
	VDECL_GLOBAL   = 1
)

const (
	VABI_REGISTER         = 0
	VABI_STACK            = 1
	VABI_RESULT_DIRECT    = 0
	VABI_RESULT_INDIRECT  = 1
	VABI_CLASS_NONE       = 0
	VABI_CLASS_INTEGER    = 1
	VABI_CLASS_SSE        = 2
	VABI_FP_REGISTER_BASE = 100
)

// Kinds of Type. The primitive kinds up to TYPE_F64 are ordered: integers alternate signed, unsigned.
const (
	TYPE_VOID           = 0
	TYPE_BOOL           = 1
	TYPE_I8             = 2
	TYPE_U8             = 3
	TYPE_I16            = 4
	TYPE_U16            = 5
	TYPE_I32            = 6
	TYPE_U32            = 7
	TYPE_I64            = 8
	TYPE_U64            = 9
	TYPE_F64            = 10
	TYPE_PTR            = 11
	TYPE_RECORD         = 12
	TYPE_ARRAY          = 13
	TYPE_FORWARD_RECORD = 14
	TYPE_FUNCTION       = 15
	TYPE_NAMED          = 16
	TYPE_ALIAS          = 17
	TYPE_F32            = 19
	TYPE_SLICE          = 20
	TYPE_CONST          = 21
	TYPE_VIEW           = 22
	TYPE_STORAGE        = 23
	TYPE_NAT            = 24
)

const (
	VLINK_EXPORT = 0
	VLINK_EXTERN = 1
)

const (
	NODE_LITERAL          = 0
	NODE_LOCAL            = 1
	NODE_STRING           = 2
	NODE_BINARY           = 4
	NODE_CONVERT          = 5
	NODE_CALL             = 6
	NODE_FIELD            = 7
	NODE_AREF             = 8
	NODE_DEREF            = 9
	NODE_ADDRESS          = 10
	NODE_CAST             = 11
	NODE_OFFSET           = 12
	NODE_RECORD           = 13
	NODE_ZERO             = 15
	NODE_FUNCTION         = 17
	NODE_ARRAY_LITERAL    = 18
	NODE_SUBSLICE         = 19
	NODE_BLOCK            = 20
	NODE_LET              = 21
	NODE_SET              = 22
	NODE_GLOBAL           = 23
	NODE_RETURN           = 24
	NODE_IF               = 25
	NODE_WHILE            = 26
	NODE_BREAK            = 27
	NODE_CONTINUE         = 28
	NODE_DISCARD_CALL     = 29
	NODE_AUTOVIEW         = 32
	NODE_FUNCTION_ADDRESS = 33
	NODE_SUPPRESS_VIEW    = 34
	NODE_TRAP             = 35
	NODE_INLINE           = 36 // an expanded call: Body binds the parameters and holds the callee's body
	NODE_FENCE            = 37 // rmb, wmb or mb: Flags is FENCE_READ, FENCE_WRITE or FENCE_FULL
	NODE_MMIO             = 39 // mmio_read, or mmio_write when Right is not nil: the pointer is Left, and OperandType what is at it
	NODE_DEFER            = 38 // Body runs where the block that holds it is left (SPEC-flow-defer)
)

// unqualified (SPEC-types-const).
// Outer const changes writeability, never machine representation.
func Unqualified(ty *Type) *Type {
	result := ty
	for result != nil && result.Kind == TYPE_CONST {
		result = result.Target
	}
	return result
}
