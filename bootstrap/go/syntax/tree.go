// AST of docs/language_spec/scarp.asdl. Type and field names follow the ASDL
// constructors; every node keeps the token that spans it for diagnostics.
package syntax

import (
	"reflect"
	"scarpc/base"
)

type AstDecl interface{ DeclToken() *Token }
type AstType interface{ TypeToken() *Token }
type AstStmt interface{ StmtToken() *Token }
type AstExpr interface{ ExprToken() *Token }

// Report collects the diagnostics of reading and checking a program. Expected and Actual go with the
// next diagnostic added; Broken names the declarations a syntax error dropped, whose uses then fail
// without another diagnostic.
type Report struct {
	Diagnostics        []Diagnostic
	DiagnosticExpected string
	DiagnosticActual   string
	Broken             map[string]bool
}

// Add appends a diagnostic with the pending expected and actual texts.
func (r *Report) Add(token *Token, code int, message string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{
		Token: token, Code: code, Message: message,
		Expected: r.DiagnosticExpected, Actual: r.DiagnosticActual,
	})
	r.DiagnosticExpected = ""
	r.DiagnosticActual = ""
}

// Fail adds a diagnostic and returns the error that aborts the phase.
func (r *Report) Fail(token *Token, code int, message string) error {
	r.Add(token, code, message)
	return base.ErrDiagnostic
}

// Break marks the name of a declaration that was dropped for a syntax error.
func (r *Report) Break(name string) {
	if name == "" {
		return
	}
	if r.Broken == nil {
		r.Broken = map[string]bool{}
	}
	r.Broken[name] = true
}

// Program and compilation units.

// CompilationUnit is one file: unit name and its items for a module entry, or unit and its
// items for a source fragment of a module. Header holds the comments before the unit line.
type CompilationUnit struct {
	Path   string
	Header []AstDecl
	Name   *Token
	Decls  []AstDecl
}

// Declarations.

type AstParam struct {
	Name *Token
	Type AstType
}

const (
	ATTR_NORETURN      = 1
	ATTR_RETURNS_TWICE = 2
	ATTR_ALIGN         = 3
	ATTR_INLINE        = 4 // a flag beside noreturn and returns_twice; not part of the fn type
	ATTR_VARIADIC      = 8 // a flag of a fn type written with ...; not an attribute (SPEC-call-variadic)
)

type AstAttr struct {
	Kind  int
	Bytes int
	Token *Token
}

type Func struct {
	Token      *Token
	Pub        bool
	Name       *Token
	TypeParams []*Token
	Params     []*AstParam
	Ret        AstType
	Attrs      []*AstAttr
	Export     *Token
	Body       *AstBlock
}

type ExternFunc struct {
	Token    *Token
	Pub      bool
	Name     *Token
	Params   []*AstParam
	Variadic bool // written ... after the parameters: the call passes more arguments (SPEC-call-variadic)
	Ret      AstType
	Attrs    []*AstAttr
	Symbol   *Token
}

type Record struct {
	Token      *Token
	Pub        bool
	TypeParams []*Token
	Name       *Token
	Attrs      []*AstAttr
	Fields     []*AstParam
	Union      bool // declared with U: every field at offset 0 (SPEC-types-unions)
}

type Enum struct {
	Token      *Token
	Pub        bool
	TypeParams []*Token
	Name       *Token
	Variants   []*Variant
}

// Variant is one line of an enum; Payload is nil for a variant without data.
type Variant struct {
	Name    *Token
	Payload AstType
}

type Opaque struct {
	Token *Token
	Pub   bool
	Name  *Token
}

type Alias struct {
	Token  *Token
	Pub    bool
	Name   *Token
	Target AstType
}

type Const struct {
	Token *Token
	Pub   bool
	Name  *Token
	Type  AstType
	Value *Lit
}

type ExternData struct {
	Token  *Token
	Pub    bool
	Name   *Token
	Type   AstType
	Symbol *Token
}

// Data is V name: T [= literal] [export "sym"]: storage that the program defines (SPEC-symbol-data).
type Data struct {
	Token  *Token
	Pub    bool
	Name   *Token
	Type   AstType
	Init   *Lit
	Export *Token
}

type TopComment struct {
	Token *Token
	Text  string
}

func (d *Func) DeclToken() *Token       { return d.Token }
func (d *ExternFunc) DeclToken() *Token { return d.Token }
func (d *Record) DeclToken() *Token     { return d.Token }
func (d *Enum) DeclToken() *Token       { return d.Token }
func (d *Opaque) DeclToken() *Token     { return d.Token }
func (d *Alias) DeclToken() *Token      { return d.Token }
func (d *Const) DeclToken() *Token      { return d.Token }
func (d *ExternData) DeclToken() *Token { return d.Token }
func (d *Data) DeclToken() *Token       { return d.Token }
func (d *TopComment) DeclToken() *Token { return d.Token }
func (d *Mod) DeclToken() *Token        { return d.Token }
func (d *Fragment) DeclToken() *Token   { return d.Token }
func (d *Use) DeclToken() *Token        { return d.Token }
func (d *StaticIfItems) DeclToken() *Token {
	return d.Token
}

// StaticIfItems is static_if at item position (SPEC-static-if): the items of the branch whose
// condition holds become items of the file. An elif is an Orelse holding one StaticIfItems.
// Chosen is set when the condition is evaluated: 1 for Then, 2 for Orelse, 0 for neither.
type StaticIfItems struct {
	Token  *Token
	Cond   AstExpr
	Then   []AstDecl
	Orelse []AstDecl
	Chosen int
}

// Module directives (SPEC-module-composition, SPEC-module-use).

// Mod is mod name: the child module read from name/lib.scarp.
type Mod struct {
	Token *Token
	Pub   bool
	Name  *Token
}

// Fragment is source name: more items of this module, read from name.scarp.
type Fragment struct {
	Token *Token
	Name  *Token
}

// Use is use path or use path as alias: a private name for a declaration or module.
// When Names is not empty it is use path::{names}: a binding for each.
type Use struct {
	Token *Token
	Path  *Token
	Alias *Token
	Names []*UseName
}

type UseName struct {
	Name  *Token
	Alias *Token
}

// Types.

// Prim is a primitive type, named by its token.
type Prim struct {
	Token *Token
}

type Named struct {
	Token *Token
	Args  []AstType
}

type Ptr struct {
	Token  *Token
	Target AstType
}

type View struct {
	Token  *Token
	Target AstType
}

type Storage struct {
	Token  *Token
	Target AstType
}

type ConstOf struct {
	Token  *Token
	Target AstType
}

type Slice struct {
	Token *Token
	Elem  AstType
}

// Array.Count is an integer token or a constant name token.
type Array struct {
	Token *Token
	Elem  AstType
	Count *Token
}

// Tuple is (A, B, ...), two elements or more: a record of fields named 0, 1, ... (SPEC-types-tuples).
type Tuple struct {
	Token *Token
	Elems []AstType
}

type Fn struct {
	Token    *Token
	Params   []AstType
	Variadic bool
	Ret      AstType
	Attrs    []*AstAttr
}

func (t *Prim) TypeToken() *Token    { return t.Token }
func (t *Named) TypeToken() *Token   { return t.Token }
func (t *Ptr) TypeToken() *Token     { return t.Token }
func (t *View) TypeToken() *Token    { return t.Token }
func (t *Storage) TypeToken() *Token { return t.Token }
func (t *ConstOf) TypeToken() *Token { return t.Token }
func (t *Slice) TypeToken() *Token   { return t.Token }
func (t *Array) TypeToken() *Token   { return t.Token }
func (t *Fn) TypeToken() *Token      { return t.Token }
func (t *Tuple) TypeToken() *Token   { return t.Token }

// Statements.

type AstBlock struct {
	Token *Token
	Stmts []AstStmt
}

type Let struct {
	Token *Token
	Name  *Token
	Type  AstType // nil: inferred from Init
	Init  AstExpr
	Names []*Token // those of let (a, b) = e, "_" for an element without one; Name is then "$tuple"
}

type Set struct {
	Token *Token
	Place AstExpr
	Value AstExpr
}

type Ret struct {
	Token *Token
	Value AstExpr
}

type If struct {
	Token  *Token
	Cond   AstExpr
	Then   *AstBlock
	Orelse *AstBlock
}

// StaticIf is static_if at statement position (SPEC-static-if): the statements of the branch
// whose condition holds stand in the enclosing block, in its scope.
type StaticIf struct {
	Token  *Token
	Cond   AstExpr
	Then   *AstBlock
	Orelse *AstBlock
}

type While struct {
	Token *Token
	Cond  AstExpr
	Body  *AstBlock
}

type Match struct {
	Token  *Token
	Value  AstExpr
	Cases  []*Case
	Orelse *AstBlock
}

// Case is one case of a match; Binding is nil when it takes no data.
type Case struct {
	Variant *Token
	Binding *Token
	Body    *AstBlock
}

// TrapStmt is what a match without else does on a tag no case names; no source spells it.
type TrapStmt struct {
	Token *Token
}

type Break struct {
	Token *Token
}
type Continue struct {
	Token *Token
}

const (
	FENCE_READ  = 0 // rmb
	FENCE_WRITE = 1 // wmb
	FENCE_FULL  = 2 // mb
)

// Fence is rmb, wmb or mb: an order of memory accesses that other threads see (SPEC-memory-sharing).
type Fence struct {
	Token *Token
	Kind  int
}

// Defer runs Body when control leaves the block that holds it (SPEC-flow-defer). The one-line
// form defer f(x) or defer p = v is a Body of that one statement.
type Defer struct {
	Token *Token
	Body  *AstBlock
}

type Nested struct {
	Token *Token
	Body  *AstBlock
}

type Discard struct {
	Token *Token
	Call  AstExpr
}

type Comment struct {
	Token *Token
	Text  string
}

func (s *Let) StmtToken() *Token      { return s.Token }
func (s *Set) StmtToken() *Token      { return s.Token }
func (s *Ret) StmtToken() *Token      { return s.Token }
func (s *If) StmtToken() *Token       { return s.Token }
func (s *StaticIf) StmtToken() *Token { return s.Token }
func (s *While) StmtToken() *Token    { return s.Token }
func (s *Match) StmtToken() *Token    { return s.Token }
func (s *TrapStmt) StmtToken() *Token { return s.Token }
func (s *Break) StmtToken() *Token    { return s.Token }
func (s *Continue) StmtToken() *Token { return s.Token }
func (s *Fence) StmtToken() *Token    { return s.Token }
func (s *Defer) StmtToken() *Token    { return s.Token }
func (s *Nested) StmtToken() *Token   { return s.Token }
func (s *Discard) StmtToken() *Token  { return s.Token }
func (s *Comment) StmtToken() *Token  { return s.Token }

// Expressions.

const (
	LIT_INT   = 0
	LIT_FLOAT = 1
	LIT_STR   = 2
	LIT_TRUE  = 3
	LIT_FALSE = 4
	LIT_NULL  = 5
	LIT_NAN   = 6
	LIT_INF   = 7
)

type Lit struct {
	Token *Token
	Kind  int
}

type Name struct {
	Token *Token
}

type AddrOf struct {
	Token   *Token
	Operand AstExpr
}

type Deref struct {
	Token   *Token
	Operand AstExpr
}

type ViewOf struct {
	Token   *Token
	Operand AstExpr
}

type NoView struct {
	Token   *Token
	Operand AstExpr
}

type Get struct {
	Token   *Token
	Operand AstExpr
}

type Field struct {
	Token *Token
	Base  AstExpr
	Path  []*Token
}

type Index struct {
	Token *Token
	Base  AstExpr
	Index AstExpr
}

type Offset struct {
	Token   *Token
	Pointer AstExpr
	Count   AstExpr
}

type PtrCast struct {
	Token   *Token
	Target  AstType
	Operand AstExpr
}

type SizeOf struct {
	Token *Token
	Type  AstType
}

type AlignOf struct {
	Token *Token
	Type  AstType
}

type FieldInit struct {
	Name  *Token
	Value AstExpr
}

type RecordLit struct {
	Token *Token
	Type  AstType
	Inits []*FieldInit
}

type SliceLit struct {
	Token *Token
	Elem  AstType
	Elems []AstExpr
}

// TupleLit is (a, b, ...), two elements or more (SPEC-types-tuples).
type TupleLit struct {
	Token *Token
	Elems []AstExpr
}

type Zero struct {
	Token *Token
	Type  AstType
}

type Subslice struct {
	Token *Token
	Base  AstExpr
	Start AstExpr
	End   AstExpr
}

// Cvt.Rounding is 0 (current mode) or 1..4 for rne, rtz, rdn, rup.
type Cvt struct {
	Token    *Token
	Target   AstType
	Operand  AstExpr
	Rounding int
}

const (
	UNOP_NEG    = 0
	UNOP_BITNOT = 1
	UNOP_NOT    = 2
)

type Unary struct {
	Token   *Token
	Op      int
	Operand AstExpr
}

// Binary.Op uses the OP_* codes of the checked Node.
type Binary struct {
	Token *Token
	Op    int
	Lhs   AstExpr
	Rhs   AstExpr
}

type Call struct {
	Token  *Token
	Callee AstExpr
	Args   []AstExpr
	Inline bool // written inline f(...): the call is expanded (SPEC-attribute-inline)
}

func (e *Lit) ExprToken() *Token       { return e.Token }
func (e *Name) ExprToken() *Token      { return e.Token }
func (e *AddrOf) ExprToken() *Token    { return e.Token }
func (e *Deref) ExprToken() *Token     { return e.Token }
func (e *ViewOf) ExprToken() *Token    { return e.Token }
func (e *NoView) ExprToken() *Token    { return e.Token }
func (e *Get) ExprToken() *Token       { return e.Token }
func (e *Field) ExprToken() *Token     { return e.Token }
func (e *Index) ExprToken() *Token     { return e.Token }
func (e *Offset) ExprToken() *Token    { return e.Token }
func (e *PtrCast) ExprToken() *Token   { return e.Token }
func (e *SizeOf) ExprToken() *Token    { return e.Token }
func (e *AlignOf) ExprToken() *Token   { return e.Token }
func (e *RecordLit) ExprToken() *Token { return e.Token }
func (e *SliceLit) ExprToken() *Token  { return e.Token }
func (e *Zero) ExprToken() *Token      { return e.Token }
func (e *Subslice) ExprToken() *Token  { return e.Token }
func (e *Cvt) ExprToken() *Token       { return e.Token }
func (e *Unary) ExprToken() *Token     { return e.Token }
func (e *Binary) ExprToken() *Token    { return e.Token }
func (e *Call) ExprToken() *Token      { return e.Token }
func (e *TupleLit) ExprToken() *Token  { return e.Token }

type Diagnostic struct {
	Token    *Token
	Code     int
	Message  string
	Expected string
	Actual   string
}

type Token struct {
	Kind   int
	Data   string
	Offset int
	End    int
	Source *VSource
}

type VSource struct {
	Path      string
	Canonical string
	Data      string
}

const (
	TOKEN_INTEGER    = 256
	TOKEN_IDENTIFIER = 257
	TOKEN_STRING     = 259
	TOKEN_FLOAT      = 260
)

const (
	OP_ADD  = 0
	OP_SUB  = 1
	OP_MUL  = 2
	OP_DIV  = 3
	OP_REM  = 4
	OP_AND  = 5
	OP_OR   = 6
	OP_XOR  = 7
	OP_SHL  = 8
	OP_SHR  = 9
	OP_NEG  = 10
	OP_NOT  = 11
	OP_EQ   = 12
	OP_NE   = 13
	OP_LT   = 14
	OP_LE   = 15
	OP_GT   = 16
	OP_GE   = 17
	OP_LAND = 18
	OP_LOR  = 19
	OP_LNOT = 20
)

// declName is the name token of a declaration node, or nil for a node without a name.
func DeclName(node any) *Token {
	v := reflect.ValueOf(node).Elem()
	if f := v.FieldByName("Name"); f.IsValid() && f.Type() == reflect.TypeOf((*Token)(nil)) && !f.IsNil() {
		return f.Interface().(*Token)
	}
	return nil
}
