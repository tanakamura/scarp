// AST -> source (scarpc fmt): items at column 0 after the unit line, blocks one tab deeper
// than the line ending in ':' that opens them, expressions infix with the parentheses that
// precedence needs (docs/language_spec/syntax-to-ast.md).
package syntax

import (
	"fmt"
	"reflect"
	"strings"
)

// Printer writes AST as source; its zero value is ready to use.
type Printer struct{}

// Binding strength of expressions: a binary operator's level, then prefix and postfix forms.
const (
	precOr = 1 + iota
	precAnd
	precCompare
	precAdd
	precMul
	precPrefix
	precPostfix
)

var binaryPrec = map[int]int{
	OP_LOR: precOr, OP_LAND: precAnd,
	OP_EQ: precCompare, OP_NE: precCompare, OP_LT: precCompare, OP_LE: precCompare, OP_GT: precCompare, OP_GE: precCompare,
	OP_ADD: precAdd, OP_SUB: precAdd, OP_OR: precAdd, OP_XOR: precAdd,
	OP_MUL: precMul, OP_DIV: precMul, OP_REM: precMul, OP_SHL: precMul, OP_SHR: precMul, OP_AND: precMul,
}

var infixUnary = map[int]string{UNOP_NEG: "-", UNOP_BITNOT: "~", UNOP_NOT: "!"}

func infixComment(indent, text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			lines = append(lines, indent+"#")
		} else {
			lines = append(lines, indent+"# "+line)
		}
	}
	return lines
}

// Types.

func (p *Printer) Type(t AstType) string {
	switch t := t.(type) {
	case *Prim:
		return t.Token.Data
	case *Named:
		if t.Args == nil {
			return t.Token.Data
		}
		args := make([]string, len(t.Args))
		for i, a := range t.Args {
			args[i] = p.Type(a)
		}
		return t.Token.Data + "[" + strings.Join(args, ", ") + "]"
	case *Ptr:
		return "*" + p.Type(t.Target)
	case *View:
		return "^" + p.Type(t.Target)
	case *Storage:
		return "storage " + p.Type(t.Target)
	case *ConstOf:
		return "const " + p.Type(t.Target)
	case *Slice:
		return "[]" + p.Type(t.Elem)
	case *Array:
		return "[" + t.Count.Data + "]" + p.Type(t.Elem)
	case *Tuple:
		var elems []string
		for _, elem := range t.Elems {
			elems = append(elems, p.Type(elem))
		}
		return "(" + strings.Join(elems, ", ") + ")"
	case *Fn:
		var params []string
		for _, param := range t.Params {
			params = append(params, p.Type(param))
		}
		if t.Variadic {
			params = append(params, "...")
		}
		return "fn(" + strings.Join(params, ", ") + ")" + p.returns(t.Ret) + p.attrs(t.Attrs)
	}
	panic("unknown type node")
}

// returns is " -> R", or nothing for void. A function type as R is parenthesized so that
// the attributes after it are not taken as its own.
func (p *Printer) returns(t AstType) string {
	if prim, ok := t.(*Prim); ok && prim.Token.Data == "void" {
		return ""
	}
	if _, ok := t.(*Fn); ok {
		return " -> (" + p.Type(t) + ")"
	}
	return " -> " + p.Type(t)
}

func (p *Printer) attrs(attrs []*AstAttr) string {
	if len(attrs) == 0 {
		return ""
	}
	var parts []string
	for _, a := range attrs {
		switch a.Kind {
		case ATTR_NORETURN:
			parts = append(parts, "noreturn")
		case ATTR_RETURNS_TWICE:
			parts = append(parts, "returns_twice")
		case ATTR_INLINE:
			parts = append(parts, "inline")
		default:
			parts = append(parts, fmt.Sprintf("align(%d)", a.Bytes))
		}
	}
	return " attr(" + strings.Join(parts, ", ") + ")"
}

// Expressions.

// exprPrec is the binding strength of e as written.
func exprPrec(e AstExpr) int {
	switch e := e.(type) {
	case *Binary:
		return binaryPrec[e.Op]
	case *Unary, *AddrOf, *Deref, *ViewOf, *NoView, *Get:
		return precPrefix
	case *Lit:
		if strings.HasPrefix(raw(e.Token), "-") {
			return precPrefix
		}
	}
	return precPostfix
}

// cPrec is the binding strength in C of the operators that bind differently there, and of those beside them.
var cPrec = map[int]int{OP_MUL: 6, OP_DIV: 6, OP_REM: 6, OP_ADD: 5, OP_SUB: 5, OP_SHL: 4, OP_SHR: 4, OP_AND: 3, OP_XOR: 2, OP_OR: 1}

// unlikeC reports that C would not group an operation op as SCARP does, whose left or right operand is
// written without parentheses.
func unlikeC(op int, operand AstExpr, right bool) bool {
	inner, ok := operand.(*Binary)
	if !ok || cPrec[op] == 0 || cPrec[inner.Op] == 0 {
		return false
	}
	return cPrec[inner.Op] < cPrec[op] || right && cPrec[inner.Op] == cPrec[op]
}

// at prints e where at least strength prec is needed, in parentheses when it binds looser.
func (p *Printer) at(e AstExpr, prec int) string {
	text := p.Expr(e)
	if exprPrec(e) < prec {
		return "(" + text + ")"
	}
	return text
}

func (p *Printer) args(items ...AstExpr) string {
	var parts []string
	for _, item := range items {
		parts = append(parts, p.Expr(item))
	}
	return strings.Join(parts, ", ")
}

func isNumber(e AstExpr) bool {
	lit, ok := e.(*Lit)
	return ok && (lit.Kind == LIT_INT && !strings.HasPrefix(raw(lit.Token), "'") || lit.Kind == LIT_FLOAT)
}

func (p *Printer) Expr(e AstExpr) string {
	switch e := e.(type) {
	case *Lit:
		return raw(e.Token)
	case *Name:
		return e.Token.Data
	case *AddrOf:
		operand := p.at(e.Operand, precPrefix)
		if strings.HasPrefix(operand, "&") {
			return "& " + operand // not &&
		}
		return "&" + operand
	case *Deref:
		return "*" + p.at(e.Operand, precPrefix)
	case *ViewOf:
		return "$" + p.at(e.Operand, precPrefix)
	case *NoView:
		return "^" + p.at(e.Operand, precPrefix)
	case *Get:
		return "@" + p.at(e.Operand, precPrefix)
	case *Unary:
		if e.Op == UNOP_NEG && isNumber(e.Operand) {
			return "-(" + p.Expr(e.Operand) + ")" // -1 is a literal
		}
		return infixUnary[e.Op] + p.at(e.Operand, precPrefix)
	case *Binary:
		prec := binaryPrec[e.Op]
		right := prec + 1
		left := prec
		if prec == precCompare {
			left = right // comparisons do not chain
		}
		// What C would group otherwise has its parentheses, needed or not: they say that it is meant.
		if unlikeC(e.Op, e.Lhs, false) {
			left = precPrefix
		}
		if unlikeC(e.Op, e.Rhs, true) {
			right = precPrefix
		}
		return p.at(e.Lhs, left) + " " + opSymbols[e.Op] + " " + p.at(e.Rhs, right)
	case *Field:
		var names []string
		for _, n := range e.Path {
			names = append(names, n.Data)
		}
		base := p.at(e.Base, precPostfix)
		if _, nested := e.Base.(*Field); nested {
			base = "(" + base + ")" // a.b.c is one Field with the path b.c
		}
		return base + "." + strings.Join(names, ".")
	case *Index:
		return p.at(e.Base, precPostfix) + "[" + p.Expr(e.Index) + "]"
	case *Call:
		if e.Inline {
			return "inline " + p.at(e.Callee, precPostfix) + "(" + p.args(e.Args...) + ")"
		}
		return p.at(e.Callee, precPostfix) + "(" + p.args(e.Args...) + ")"
	case *Offset:
		return "offset(" + p.args(e.Pointer, e.Count) + ")"
	case *Subslice:
		return "subslice(" + p.args(e.Base, e.Start, e.End) + ")"
	case *PtrCast:
		return "ptrcast(" + p.Type(e.Target) + ", " + p.Expr(e.Operand) + ")"
	case *SizeOf:
		return "sizeof(" + p.Type(e.Type) + ")"
	case *AlignOf:
		return "alignof(" + p.Type(e.Type) + ")"
	case *Zero:
		return "zero(" + p.Type(e.Type) + ")"
	case *Cvt:
		text := "cvt(" + p.Type(e.Target) + ", " + p.Expr(e.Operand)
		if e.Rounding != 0 {
			text += ", " + roundingNames[e.Rounding]
		}
		return text + ")"
	case *RecordLit:
		var inits []string
		for _, init := range e.Inits {
			inits = append(inits, init.Name.Data+": "+p.Expr(init.Value))
		}
		return p.Type(e.Type) + "{" + strings.Join(inits, ", ") + "}"
	case *SliceLit:
		return "[]" + p.Type(e.Elem) + "{" + p.args(e.Elems...) + "}"
	case *TupleLit:
		return "(" + p.args(e.Elems...) + ")"
	}
	panic("unknown expression node")
}

// Statements.

// Block prints statements one tab deeper than indent; consecutive comments keep a blank line
// between them so that they read back as separate comments.
func (p *Printer) Block(block *AstBlock, indent string) []string {
	var lines []string
	if block == nil {
		return nil
	}
	inner := indent + "\t"
	for i, s := range block.Stmts {
		if _, ok := s.(*Comment); ok && i > 0 {
			if _, previous := block.Stmts[i-1].(*Comment); previous {
				lines = append(lines, "")
			}
		}
		lines = append(lines, p.Stmt(s, inner)...)
	}
	return lines
}

func (p *Printer) binding(name *Token, ty AstType, init AstExpr) string {
	text := "let " + name.Data
	if ty != nil {
		text += ": " + p.Type(ty)
	}
	return text + " = " + p.Expr(init)
}

func (p *Printer) Stmt(s AstStmt, indent string) []string {
	switch s := s.(type) {
	case *Comment:
		return infixComment(indent, s.Text)
	case *Let:
		if s.Names != nil {
			var names []string
			for _, name := range s.Names {
				names = append(names, name.Data)
			}
			return []string{indent + "let (" + strings.Join(names, ", ") + ") = " + p.Expr(s.Init)}
		}
		return []string{indent + p.binding(s.Name, s.Type, s.Init)}
	case *Set:
		return []string{indent + p.Expr(s.Place) + " = " + p.Expr(s.Value)}
	case *Ret:
		if s.Value == nil {
			return []string{indent + "ret"}
		}
		return []string{indent + "ret " + p.Expr(s.Value)}
	case *Break:
		return []string{indent + "break"}
	case *Continue:
		return []string{indent + "continue"}
	case *Fence:
		return []string{indent + [...]string{"rmb", "wmb", "mb"}[s.Kind]}
	case *Defer:
		if len(s.Body.Stmts) == 1 {
			switch one := s.Body.Stmts[0].(type) {
			case *Set, *Discard:
				return []string{indent + "defer " + strings.TrimPrefix(p.Stmt(one, indent)[0], indent)}
			}
		}
		return append([]string{indent + "defer:"}, p.Block(s.Body, indent)...)
	case *Discard:
		return []string{indent + p.Expr(s.Call)}
	case *Nested:
		return append([]string{indent + "do:"}, p.Block(s.Body, indent)...)
	case *While:
		return append([]string{indent + "while " + p.Expr(s.Cond) + ":"}, p.Block(s.Body, indent)...)
	case *Match:
		lines := []string{indent + "match " + p.Expr(s.Value) + ":"}
		for _, c := range s.Cases {
			head := indent + "\tcase " + c.Variant.Data
			if c.Binding != nil {
				head += "(" + c.Binding.Data + ")"
			}
			lines = append(append(lines, head+":"), p.Block(c.Body, indent+"\t")...)
		}
		if s.Orelse != nil {
			lines = append(append(lines, indent+"\telse:"), p.Block(s.Orelse, indent+"\t")...)
		}
		return lines
	case *StaticIf:
		lines := []string{indent + "static_if " + p.Expr(s.Cond) + ":"}
		for {
			lines = append(lines, p.Block(s.Then, indent)...)
			if s.Orelse == nil {
				return lines
			}
			if len(s.Orelse.Stmts) == 1 {
				if next, ok := s.Orelse.Stmts[0].(*StaticIf); ok {
					lines = append(lines, indent+"elif "+p.Expr(next.Cond)+":")
					s = next
					continue
				}
			}
			return append(append(lines, indent+"else:"), p.Block(s.Orelse, indent)...)
		}
	case *If:
		lines := []string{indent + "if " + p.Expr(s.Cond) + ":"}
		for {
			lines = append(lines, p.Block(s.Then, indent)...)
			if s.Orelse == nil {
				return lines
			}
			if len(s.Orelse.Stmts) == 1 {
				if next, ok := s.Orelse.Stmts[0].(*If); ok {
					lines = append(lines, indent+"elif "+p.Expr(next.Cond)+":")
					s = next
					continue
				}
			}
			return append(append(lines, indent+"else:"), p.Block(s.Orelse, indent)...)
		}
	}
	panic("unknown statement node")
}

// Declarations.

func (p *Printer) params(params []*AstParam, variadic bool) string {
	var parts []string
	for _, param := range params {
		parts = append(parts, param.Name.Data+": "+p.Type(param.Type))
	}
	if variadic {
		parts = append(parts, "...")
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// useNames writes a use of several names: on one line, or, when that is longer than 120, with the names on lines of their
// own, as many on each as go in 120.
func useNames(head string, names []*UseName) []string {
	var texts []string
	for _, item := range names {
		text := item.Name.Data
		if item.Alias != nil {
			text += " as " + item.Alias.Data
		}
		texts = append(texts, text)
	}
	if line := head + strings.Join(texts, ", ") + "}"; len(line) <= 120 {
		return []string{line}
	}
	lines, line := []string{}, head
	for i, text := range texts {
		// A tab counts as four, and there is a comma.
		if i == 0 || len(line)+3+1+len(text)+1 > 120 {
			lines = append(lines, line)
			line = "\t" + text
		} else {
			line += " " + text
		}
		if i+1 < len(texts) {
			line += ","
		}
	}
	return append(lines, line, "}")
}

func (p *Printer) Decl(decl AstDecl) []string {
	word := func(w string) string {
		if pub := reflect.ValueOf(decl).Elem().FieldByName("Pub"); pub.IsValid() && pub.Bool() {
			return "pub " + w + " "
		}
		return w + " "
	}
	switch decl := decl.(type) {
	case *TopComment:
		return infixComment("", decl.Text)
	case *Mod:
		return []string{word("mod") + decl.Name.Data}
	case *Fragment:
		return []string{"source " + decl.Name.Data}
	case *Use:
		text := "use " + decl.Path.Data
		if len(decl.Names) > 0 {
			return useNames(text+"::{", decl.Names)
		}
		if decl.Alias != nil {
			text += " as " + decl.Alias.Data
		}
		return []string{text}
	case *Alias:
		return []string{word("T") + decl.Name.Data + " = " + p.Type(decl.Target)}
	case *Enum:
		lines := []string{word("E") + decl.Name.Data + typeParams(decl.TypeParams) + ":"}
		for _, v := range decl.Variants {
			line := "\t" + v.Name.Data
			if v.Payload != nil {
				line += "(" + p.Type(v.Payload) + ")"
			}
			lines = append(lines, line)
		}
		return lines
	case *Opaque:
		return []string{word("R") + decl.Name.Data}
	case *Record:
		keyword := "R"
		if decl.Union {
			keyword = "U"
		}
		lines := []string{word(keyword) + decl.Name.Data + typeParams(decl.TypeParams) + p.attrs(decl.Attrs) + ":"}
		for _, f := range decl.Fields {
			lines = append(lines, "\t"+f.Name.Data+": "+p.Type(f.Type))
		}
		return lines
	case *Const:
		if decl.Type == nil {
			return []string{word("C") + decl.Name.Data + " = " + raw(decl.Value.Token)}
		}
		return []string{word("C") + decl.Name.Data + ": " + p.Type(decl.Type) + " = " + raw(decl.Value.Token)}
	case *StaticIfItems:
		lines := []string{"static_if " + p.Expr(decl.Cond) + ":"}
		for {
			lines = append(lines, p.branch(decl.Then)...)
			if decl.Orelse == nil {
				return lines
			}
			if len(decl.Orelse) == 1 {
				if next, ok := decl.Orelse[0].(*StaticIfItems); ok {
					lines = append(lines, "elif "+p.Expr(next.Cond)+":")
					decl = next
					continue
				}
			}
			return append(append(lines, "else:"), p.branch(decl.Orelse)...)
		}
	case *ExternData:
		return []string{word("V") + decl.Name.Data + ": " + p.Type(decl.Type) + " extern " + raw(decl.Symbol)}
	case *Data:
		line := word("V") + decl.Name.Data + ": " + p.Type(decl.Type)
		if decl.Init != nil {
			line += " = " + raw(decl.Init.Token)
		}
		if decl.Export != nil {
			line += " export " + raw(decl.Export)
		}
		return []string{line}
	case *ExternFunc:
		return []string{word("F") + decl.Name.Data + p.params(decl.Params, decl.Variadic) + p.returns(decl.Ret) + p.attrs(decl.Attrs) +
			" extern " + raw(decl.Symbol)}
	case *Func:
		head := word("F") + decl.Name.Data + typeParams(decl.TypeParams) + p.params(decl.Params, false) + p.returns(decl.Ret) + p.attrs(decl.Attrs)
		if decl.Export != nil {
			head += " export " + raw(decl.Export)
		}
		return append([]string{head + ":"}, p.Block(decl.Body, "")...)
	}
	panic("unknown declaration node")
}

func typeParams(params []*Token) string {
	if params == nil {
		return ""
	}
	names := make([]string, len(params))
	for i, t := range params {
		names[i] = t.Data
	}
	return "[" + strings.Join(names, ", ") + "]"
}

// Unit prints a file: its header comments, the unit line, then the items, with a blank line
// around functions, records and comment blocks.
func (p *Printer) Unit(unit *CompilationUnit) []string {
	var lines []string
	for i, c := range unit.Header {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, p.Decl(c)...)
	}
	head := "unit"
	if unit.Name != nil {
		head += " " + unit.Name.Data
	}
	lines = append(lines, head)
	return append(lines, p.items(unit.Decls, "unit")...)
}

// items prints items, with a blank line around functions, records and comment blocks, and
// before the first item after the unit line.
func (p *Printer) items(decls []AstDecl, previous string) []string {
	var lines []string
	for _, decl := range decls {
		kind := "other"
		switch decl.(type) {
		case *Func, *Record, *Enum, *StaticIfItems:
			kind = "body"
		case *TopComment:
			kind = "comment"
		}
		if previous == "comment" && kind == "comment" || previous != "comment" && previous != "branch" && (kind == "body" || kind == "comment" || previous == "body" || previous == "unit") {
			lines = append(lines, "")
		}
		lines = append(lines, p.Decl(decl)...)
		previous = kind
	}
	return lines
}

// branch prints the items of a static_if branch one tab deeper.
func (p *Printer) branch(decls []AstDecl) []string {
	lines := p.items(decls, "branch")
	for i, line := range lines {
		if line != "" {
			lines[i] = "\t" + line
		}
	}
	return lines
}

// Source prints a whole file.
func (p *Printer) Source(unit *CompilationUnit) string {
	return strings.Join(p.Unit(unit), "\n") + "\n"
}
