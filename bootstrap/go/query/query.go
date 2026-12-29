// Questions about a SCARP program (docs/user_guide/query.md): `scarpc refs`, `scarpc stmt` and
// `scarpc debug` read the program's files, check them, and answer from them. A node is named by
// where it is written, file:line:column.
package query

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"scarpc/base"
	"scarpc/check"
	"scarpc/syntax"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type querySource struct {
	path      string // as given, relative to the query's root when possible
	canonical string
	tree      *syntax.CompilationUnit
	text      string          // the file's text when it was read
	read      *check.VProgram // the diagnostics of reading and converting it
}

type link struct {
	parent any
	field  string
	index  int // -1 for a single-node field
}

// Query holds one program, read from its entry file.
type Query struct {
	Root    string // relative paths resolve against it
	sources []*querySource
	parents map[any]link
	owners  map[*syntax.Token]any
	roots   []string // the canonical entry file
	debug   map[string]*queryDebug
	current *queryDebug     // the debug view the last debug query used
	reached map[string]bool // the canonical paths the program reads
	spec    string          // the last subject, and the offset it points at or -1: which name of let (a, b) = e it means
	pointed int
	last    *analysis // of the check; read it through analyzed
}

// analysis is what the check found.
type analysis struct {
	types       map[*syntax.Token]string         // inferred types of expressions
	refs        map[*syntax.Token]*syntax.Token  // reference -> declaration (VProgram.References)
	modules     map[*syntax.Token]*check.VModule // declaration -> its module
	programs    map[string]*check.VProgram       // each root that checked without diagnostics, for compile
	diagnostics []QueryDiagnostic
}

// analyzed returns the analysis of the program, checking it the first time.
func (s *Query) analyzed() *analysis {
	if s.last == nil {
		s.typeCheck()
	}
	return s.last
}

// NewQuery reads the program of an entry file (a directory: its main.scarp, else lib.scarp), with
// relative paths resolving against root.
func NewQuery(root, entry string) (*Query, error) {
	s := &Query{Root: root}
	if err := s.add(entry); err != nil {
		return nil, err
	}
	return s, nil
}

// ---------------------------------------------------------------- tree walking

var (
	tokenType   = reflect.TypeOf((*syntax.Token)(nil))
	exprType    = reflect.TypeOf((*syntax.AstExpr)(nil)).Elem()
	typeType    = reflect.TypeOf((*syntax.AstType)(nil)).Elem()
	stmtType    = reflect.TypeOf((*syntax.AstStmt)(nil)).Elem()
	declType    = reflect.TypeOf((*syntax.AstDecl)(nil)).Elem()
	blockType   = reflect.TypeOf((*syntax.AstBlock)(nil))
	paramType   = reflect.TypeOf((*syntax.AstParam)(nil))
	attrType    = reflect.TypeOf((*syntax.AstAttr)(nil))
	initType    = reflect.TypeOf((*syntax.FieldInit)(nil))
	variantType = reflect.TypeOf((*syntax.Variant)(nil))
	caseType    = reflect.TypeOf((*syntax.Case)(nil))
	useNameType = reflect.TypeOf((*syntax.UseName)(nil))
	sourceType  = reflect.TypeOf((*syntax.CompilationUnit)(nil))
	nodeClasses = []reflect.Type{exprType, typeType, stmtType, declType}
)

// nodeSlot reports whether values of type t are AST nodes.
func nodeSlot(t reflect.Type) bool {
	switch t {
	case blockType, paramType, attrType, initType, variantType, caseType, sourceType:
		return true
	}
	for _, class := range nodeClasses {
		if t == class {
			return true
		}
	}
	return false
}

func fieldName(goName string) string {
	return string(unicode.ToLower(rune(goName[0]))) + goName[1:]
}

// kindName is the ASDL constructor or product name of a node.
func kindName(node any) string {
	switch node.(type) {
	case *syntax.AstBlock:
		return "block"
	case *syntax.AstParam:
		return "param"
	case *syntax.AstAttr:
		return "attr"
	case *syntax.FieldInit:
		return "field_init"
	case *syntax.Variant:
		return "variant"
	case *syntax.Case:
		return "case"
	case *syntax.CompilationUnit:
		return "compilation_unit"
	}
	return reflect.TypeOf(node).Elem().Name()
}

// children calls visit for every child node, in field order.
func children(node any, visit func(child any, field string, index int)) {
	v := reflect.ValueOf(node).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f, ft := v.Field(i), t.Field(i).Type
		name := fieldName(t.Field(i).Name)
		switch {
		case ft.Kind() == reflect.Slice && nodeSlot(ft.Elem()):
			for j := 0; j < f.Len(); j++ {
				if !f.Index(j).IsNil() {
					visit(f.Index(j).Interface(), name, j)
				}
			}
		case nodeSlot(ft):
			if !f.IsNil() {
				visit(f.Interface(), name, -1)
			}
		}
	}
}

// tokens calls visit for every token a node holds directly.
func tokens(node any, visit func(*syntax.Token)) {
	v := reflect.ValueOf(node).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		switch {
		case f.Type() == tokenType && !f.IsNil():
			visit(f.Interface().(*syntax.Token))
		case f.Type().Kind() == reflect.Slice && f.Type().Elem() == tokenType:
			for j := 0; j < f.Len(); j++ {
				visit(f.Index(j).Interface().(*syntax.Token))
			}
		case f.Type().Kind() == reflect.Slice && f.Type().Elem() == useNameType:
			for j := 0; j < f.Len(); j++ {
				tokens(f.Index(j).Interface(), visit)
			}
		}
	}
}

// index records each node's parent and the node that owns each token.
func (s *Query) index() {
	s.parents = map[any]link{}
	s.owners = map[*syntax.Token]any{}
	var walk func(node any)
	walk = func(node any) {
		// Children visit later and take over shared tokens: the deepest node owns a token.
		tokens(node, func(t *syntax.Token) { s.owners[t] = node })
		children(node, func(child any, field string, index int) {
			s.parents[child] = link{node, field, index}
			walk(child)
		})
	}
	for _, src := range s.sources {
		walk(src.tree)
	}
}

// span is the text a node is written as: its source and the byte range.
func (s *Query) span(node any) (*syntax.VSource, int, int) {
	t := nodeToken(node)
	end := 0
	if t == nil {
		// A parameter or a field initializer starts at its name and ends with its type or value.
		v := reflect.ValueOf(node).Elem()
		if f := v.FieldByName("Name"); f.IsValid() && f.Type() == tokenType && !f.IsNil() {
			t = f.Interface().(*syntax.Token)
			end = t.End
			children(node, func(child any, _ string, _ int) {
				if source, _, last := s.span(child); source != nil && last > end {
					end = last
				}
			})
		}
	}
	if t == nil || t.Source == nil {
		return nil, 0, 0
	}
	return t.Source, t.Offset, max(t.End, end)
}

// code is a node's text on one line.
func (s *Query) code(node any) string {
	source, start, end := s.span(node)
	if source == nil {
		return kindName(node)
	}
	return strings.Join(strings.Fields(source.Data[start:end]), " ")
}

// numbered writes the lines of source that hold [start, end) with their numbers, marked lines
// with "> " (none when mark is false).
func numbered(source *syntax.VSource, start, end int, mark func(offset int) bool) []string {
	first := strings.LastIndexByte(source.Data[:start], '\n') + 1
	last := end
	if i := strings.IndexByte(source.Data[max(end-1, 0):], '\n'); i >= 0 {
		last = end - 1 + i
	} else {
		last = len(source.Data)
	}
	line, _ := base.Position(source.Data, first)
	var out []string
	for offset := first; offset <= last && offset < len(source.Data); line++ {
		next := strings.IndexByte(source.Data[offset:], '\n')
		if next < 0 {
			next = len(source.Data) - offset
		}
		prefix := "  "
		if mark != nil && mark(offset) {
			prefix = "> "
		}
		out = append(out, fmt.Sprintf("%s%5d  %s", prefix, line, source.Data[offset:offset+next]))
		offset += next + 1
	}
	return out
}

// queryStmt shows the statement that holds a node, marked, with the statements around it.
func (s *Query) queryStmt(r map[string]any) (map[string]any, error) {
	node, err := s.subject(r)
	if err != nil {
		return nil, err
	}
	stmt := node
	var list []any
	for {
		l, ok := s.parents[stmt]
		if !ok {
			return nil, fail("BAD_REQUEST", "%s at %s is not inside a statement or declaration", kindName(node), s.where(node))
		}
		if block, ok := l.parent.(*syntax.AstBlock); ok {
			for _, st := range block.Stmts {
				list = append(list, st)
			}
			break
		}
		if source, ok := l.parent.(*syntax.CompilationUnit); ok {
			for _, d := range source.Decls {
				list = append(list, d)
			}
			break
		}
		stmt = l.parent
	}
	at := 0
	for i, st := range list {
		if st == stmt {
			at = i
		}
	}
	context := number(r["context"], 0)
	first, last := max(at-number(r["before"], context), 0), min(at+number(r["after"], context), len(list)-1)
	source, start, _ := s.span(list[first])
	_, _, end := s.span(list[last])
	_, markStart, markEnd := s.span(stmt)
	result := map[string]any{"at": s.where(stmt), "kind": kindName(stmt), "index": at, "count": len(list)}
	if source != nil {
		result["text"] = strings.Join(numbered(source, start, end, func(offset int) bool {
			return offset >= strings.LastIndexByte(source.Data[:markStart], '\n')+1 && offset < markEnd
		}), "\n")
	}
	return result, nil
}

// where names a node by where it is written: file:line:column.
func (s *Query) where(node any) string {
	t := nodeToken(node)
	if t == nil {
		if f := reflect.ValueOf(node).Elem().FieldByName("Name"); f.IsValid() && f.Type() == tokenType && !f.IsNil() {
			t = f.Interface().(*syntax.Token) // a parameter or a field initializer: its name
		}
	}
	if t == nil || t.Source == nil {
		return kindName(node)
	}
	line, column := base.Position(t.Source.Data, t.Offset)
	return fmt.Sprintf("%s:%d:%d", t.Source.Path, line, column)
}

// ---------------------------------------------------------------- requests

type opError struct {
	Code    string
	Message string
}

func (e *opError) Error() string { return e.Code + ": " + e.Message }

func fail(code, format string, args ...any) error {
	return &opError{code, fmt.Sprintf(format, args...)}
}

// QueryDiagnostic is a diagnostic as a question reports it.
type QueryDiagnostic struct {
	Code     string `json:"code"`
	At       string `json:"at,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Message  string `json:"message"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Decl     string `json:"decl,omitempty"` // the enclosing declaration
}

// Response is the reply to a question: its result, or the error that kept the program from loading.
type Response struct {
	Results []map[string]any `json:"results"`
	Error   string           `json:"error,omitempty"`
}

// Run answers one request; a failed request is a result with ok false, its code and its message.
func (s *Query) Run(r map[string]any) Response {
	result, err := s.run(r, s.Root)
	if result == nil {
		result = map[string]any{}
	}
	result["op"] = str(r["op"])
	result["ok"] = err == nil
	if oe, ok := err.(*opError); ok {
		result["code"], result["message"] = oe.Code, oe.Message
	} else if err != nil {
		result["code"], result["message"] = "ERROR", err.Error()
	}
	return Response{Results: []map[string]any{result}}
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func number(v any, fallback int) int {
	switch v := v.(type) {
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func (s *Query) run(r map[string]any, cwd string) (map[string]any, error) {
	switch op := str(r["op"]); op {
	case "stmt":
		return s.queryStmt(r)
	case "refs":
		return s.refsOf(r)
	case "locate", "backtrace", "values", "instructions":
		for _, key := range []string{"binary", "core"} {
			if r[key] != nil {
				r[key] = s.resolvePath(str(r[key]), cwd)
			}
		}
		switch op {
		case "locate":
			return s.locate(r)
		case "backtrace":
			return s.backtrace(r)
		case "values":
			return s.values(r)
		}
		return s.instructions(r)
	default:
		return nil, fail("UNKNOWN_OP", "unknown op %q", op)
	}
}

// ---------------------------------------------------------------- sources

func (s *Query) resolvePath(path, cwd string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if cwd == "" {
		cwd = s.Root
	}
	return filepath.Join(cwd, path)
}

func (s *Query) displayPath(abs string) string {
	if rel, err := filepath.Rel(s.Root, abs); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return abs
}

// parseText reads a file; the items that do not read are left out, and the program holds their
// diagnostics.
func parseText(path, text string) (*syntax.CompilationUnit, *check.VProgram, error) {
	program, err := check.Vcontext()
	if err != nil {
		return nil, nil, err
	}
	source := &syntax.VSource{Path: path, Canonical: path, Data: text}
	unit, err := syntax.Vparse(&program.Report, source)
	if err != nil && err != base.ErrDiagnostic {
		return nil, nil, err
	}
	return unit, program, nil
}

// add reads the program of an entry file and the files its directives name.
func (s *Query) add(path string) error {
	abs := s.resolvePath(path, "")
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		abs = filepath.Join(abs, "main.scarp")
		if _, err := os.Stat(abs); err != nil {
			abs = filepath.Join(filepath.Dir(abs), "lib.scarp")
		}
	}
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return fail("NOT_FOUND", "cannot read %s", path)
	}
	s.roots = append(s.roots, canonical)
	return s.discover()
}

// load returns the source of a file, reading and converting it on first use.
func (s *Query) load(path string) (*querySource, error) {
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, fail("NOT_FOUND", "cannot read %s", s.displayPath(path))
	}
	for _, src := range s.sources {
		if src.canonical == canonical {
			return src, nil
		}
	}
	data, err := os.ReadFile(canonical)
	if err != nil {
		return nil, fail("NOT_FOUND", "cannot read %s", s.displayPath(path))
	}
	shown := s.displayPath(path)
	tree, read, err := parseText(shown, string(data))
	if err != nil {
		return nil, err
	}
	src := &querySource{path: shown, canonical: canonical, tree: tree, text: string(data), read: read}
	s.sources = append(s.sources, src)
	s.index()
	return src, nil
}

// loader gives vload_program the query's trees; a file not read yet is read from disk.
func (s *Query) loader() check.UnitLoader {
	return func(path string) (*syntax.VSource, *syntax.CompilationUnit, error) {
		src, err := s.load(path)
		if err != nil {
			return nil, nil, err
		}
		if s.reached != nil {
			s.reached[src.canonical] = true
		}
		return &syntax.VSource{Path: src.path, Canonical: src.canonical, Data: src.text}, src.tree, nil
	}
}

// discover reads every file the roots' modules name, as a compile would.
func (s *Query) discover() error {
	s.reached = map[string]bool{}
	for _, root := range s.roots {
		program, err := check.Vcontext()
		if err != nil {
			return err
		}
		if err := check.VloadProgram(program, root, s.loader()); err != nil && err != base.ErrDiagnostic {
			return err
		}
	}
	return nil
}

// unreached reports a source no program reads since its directive went away; it is kept, not checked.
func (s *Query) unreached(src *querySource) bool {
	return s.reached != nil && !s.reached[src.canonical]
}

// ---------------------------------------------------------------- queries

func (s *Query) symbol(name string) (any, error) {
	last, module := name, ""
	if i := strings.LastIndex(name, "::"); i >= 0 {
		last, module = name[i+2:], name[:i]
	}
	var found []any
	for _, src := range s.sources {
		for _, d := range check.Vchosen(src.tree.Decls) {
			if n := syntax.DeclName(d); n != nil && n.Data == last {
				found = append(found, d)
			}
		}
	}
	if len(found) > 1 || (module != "" && len(found) > 0) {
		// Several modules declare the name, or a path names one: tell them apart by module.
		modules := s.analyzed().modules
		var matching []any
		var paths []string
		for _, d := range found {
			path := ""
			if m := modules[syntax.DeclName(d)]; m != nil {
				path = check.VmodulePath(m)
			} else if m := modules[d.(syntax.AstDecl).DeclToken()]; m != nil {
				path = check.VmodulePath(m)
			}
			paths = append(paths, fmt.Sprintf("%s::%s (%s)", path, last, s.where(d)))
			if module == "" || path == module || path == "root::"+module || strings.HasSuffix(path, "::"+module) {
				matching = append(matching, d)
			}
		}
		if len(matching) == 1 {
			return matching[0], nil
		}
		if len(matching) > 1 {
			return nil, fail("AMBIGUOUS_SYMBOL", "%s names %d declarations: %s; name one by its module, as math::%s, or by its file:line:col", name, len(matching), strings.Join(paths, ", "), last)
		}
		found = nil
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return nil, fail("UNKNOWN_SYMBOL", "no declaration named %s", name)
}

// named finds the node a name names: a declaration, or else the one parameter, let or storage
// of that name.
func (s *Query) named(name string) (any, error) {
	decl, err := s.symbol(name)
	if oe, ok := err.(*opError); !ok || oe.Code != "UNKNOWN_SYMBOL" || strings.Contains(name, "::") {
		return decl, err
	}
	var found []any
	var candidates []string
	for _, src := range s.sources {
		for _, top := range src.tree.Decls {
			var walk func(node any)
			walk = func(node any) {
				switch node.(type) {
				case *syntax.AstParam, *syntax.Let, *syntax.Variant:
					matches := func(n *syntax.Token) bool { return n.Data == name }
					let, _ := node.(*syntax.Let)
					if n := syntax.DeclName(node); n != nil && matches(n) || let != nil && slices.ContainsFunc(let.Names, matches) {
						_, decl := s.placeOf(node)
						found = append(found, node)
						candidates = append(candidates, fmt.Sprintf("%s in %s", s.where(node), decl))
					}
				}
				children(node, func(child any, _ string, _ int) { walk(child) })
			}
			walk(top)
		}
	}
	switch len(found) {
	case 0:
		return nil, err
	case 1:
		return found[0], nil
	}
	return nil, fail("AMBIGUOUS_SYMBOL", "%s names %d parameters, fields and locals: %s; name one by its file:line:col", name, len(found), strings.Join(candidates, ", "))
}

// subject is the one node a request names: "file:line[:col]", or a name or module path.
func (s *Query) subject(r map[string]any) (any, error) {
	spec := str(r["subject"])
	if spec == "" {
		return nil, fail("BAD_REQUEST", "%s needs a subject: a name or file:line[:col]", str(r["op"]))
	}
	s.spec, s.pointed = spec, -1
	if i := strings.LastIndex(spec, ":"); i > 0 && spec[i-1] != ':' {
		return s.at(spec)
	}
	return s.named(spec)
}

// at finds the node at "path:line" or "path:line:column" of a file as it was read: with a
// column the smallest node there, otherwise the outermost node that starts the line.
func (s *Query) at(spec string) (any, error) {
	parts := strings.Split(spec, ":")
	var numbers []int
	for len(parts) > 1 && len(numbers) < 2 {
		n, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil {
			break
		}
		numbers = append([]int{n}, numbers...)
		parts = parts[:len(parts)-1]
	}
	if len(numbers) == 0 {
		return nil, fail("BAD_REQUEST", "at is path:line or path:line:column, got %q", spec)
	}
	path := strings.Join(parts, ":")
	var src *querySource
	canonical, _ := filepath.EvalSymlinks(s.resolvePath(path, ""))
	for _, candidate := range s.sources {
		if candidate.path == path || candidate.canonical == canonical || strings.HasSuffix(candidate.path, "/"+path) {
			src = candidate
		}
	}
	if src == nil {
		return nil, fail("NOT_FOUND", "%s is not a registered source", path)
	}
	offset, line := 0, 1
	for line < numbers[0] {
		next := strings.IndexByte(src.text[offset:], '\n')
		if next < 0 {
			return nil, fail("NOT_FOUND", "%s has %d lines", path, line)
		}
		offset += next + 1
		line++
	}
	if len(numbers) == 2 {
		offset += numbers[1] - 1
	} else {
		for offset < len(src.text) && (src.text[offset] == ' ' || src.text[offset] == '\t') {
			offset++
		}
	}
	s.pointed = offset
	var best any
	size := -1
	for token, node := range s.owners {
		if token.Source == nil || token.Source.Data != src.text || token.Offset > offset || offset >= token.End {
			continue
		}
		if span := token.End - token.Offset; size < 0 || span < size || span == size && s.inside(node, best) {
			best, size = node, span
		}
	}
	if best == nil {
		return nil, fail("NOT_FOUND", "no node read from %s is at %s", path, spec)
	}
	// A node written as the same text as its parent (a while and its body) is the parent.
	for {
		l, ok := s.parents[best]
		if !ok {
			break
		}
		inner, outer := nodeToken(best), nodeToken(l.parent)
		if inner == nil || outer == nil || inner.Offset != outer.Offset || inner.End != outer.End {
			break
		}
		best = l.parent
	}
	if len(numbers) == 1 {
		for {
			l, ok := s.parents[best]
			if !ok {
				break
			}
			if _, isBlock := l.parent.(*syntax.AstBlock); isBlock {
				break
			}
			if t := nodeToken(l.parent); t == nil || t.Source == nil || t.Source.Data != src.text || t.Offset != offset {
				break
			}
			best = l.parent
		}
	}
	return best, nil
}

// nodeToken is the token a node spans, if it has one.
func nodeToken(node any) *syntax.Token {
	if f := reflect.ValueOf(node).Elem().FieldByName("Token"); f.IsValid() && f.Type() == tokenType && !f.IsNil() {
		return f.Interface().(*syntax.Token)
	}
	return nil
}

// ---------------------------------------------------------------- declarations

// declaration resolves the subject of refs to the node that declares a name, and its
// name token: a declaration, parameter, local or record field itself, or what a reference
// resolved to at the last check.
func (s *Query) declaration(node any) (any, *syntax.Token, error) {
	if let, ok := node.(*syntax.Let); ok && let.Names != nil {
		for _, name := range let.Names {
			if name.Data == s.spec || name.Offset <= s.pointed && s.pointed < name.End {
				return node, name, nil
			}
		}
		return node, let.Names[0], nil
	}
	switch node.(type) {
	case syntax.AstDecl, *syntax.Let, *syntax.AstParam, *syntax.Variant:
		if name := syntax.DeclName(node); name != nil {
			return node, name, nil
		}
		return nil, nil, fail("FIELD_TYPE_ERROR", "%s at %s declares no name", kindName(node), s.where(node))
	}
	var target *syntax.Token
	tokens(node, func(t *syntax.Token) {
		if target == nil {
			target = s.analyzed().refs[t]
		}
	})
	if target == nil {
		return nil, nil, fail("UNKNOWN_SYMBOL", "%s at %s is not a name the check resolved", kindName(node), s.where(node))
	}
	decl := s.owners[target]
	if decl == nil {
		return nil, nil, fail("UNKNOWN_SYMBOL", "%s at %s resolves to nothing in the sources", kindName(node), s.where(node))
	}
	if name := syntax.DeclName(decl); name != nil && name.Data != "$tuple" {
		return decl, name, nil
	}
	return decl, target, nil
}

// references lists the tokens the last check resolved to a declaration, in source order.
func (s *Query) references(decl any, name *syntax.Token) []*syntax.Token {
	targets := map[*syntax.Token]bool{name: true}
	if d, ok := decl.(syntax.AstDecl); ok {
		targets[d.DeclToken()] = true
	}
	var out []*syntax.Token
	for ref, target := range s.analyzed().refs {
		if targets[target] && ref != name {
			out = append(out, ref)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Source != b.Source && a.Source != nil && b.Source != nil {
			return a.Source.Path < b.Source.Path
		}
		return a.Offset < b.Offset
	})
	return out
}

// located describes a node for a list: its id, kind, declaration, and its file line when it has
// one, otherwise its code.
func (s *Query) located(node any, t *syntax.Token, width int) map[string]any {
	entry := map[string]any{"at": s.where(node), "kind": kindName(node)}
	if t != nil && t.Source != nil {
		line, column := base.Position(t.Source.Data, t.Offset)
		entry["at"] = fmt.Sprintf("%s:%d:%d", t.Source.Path, line, column)
	}
	src, decl := s.placeOf(node)
	if decl != "" {
		entry["decl"] = decl
	}
	if t == nil {
		t = nodeToken(node)
	}
	if src != nil && t != nil && t.Source != nil && t.Source.Data == src.text {
		line, _ := base.Position(src.text, t.Offset)
		entry["text"] = clip(strings.TrimSpace(strings.Split(src.text, "\n")[line-1]), width)
		return entry
	}
	entry["text"] = clip(s.code(node), width)
	return entry
}

// refsOf lists the uses of a name by the check's resolution (§4).
func (s *Query) refsOf(r map[string]any) (map[string]any, error) {
	s.analyzed()
	node, err := s.subject(r)
	if err != nil {
		return nil, err
	}
	decl, name, err := s.declaration(node)
	if err != nil {
		return nil, err
	}
	limit, width := number(r["limit"], 50), number(r["width"], 100)
	declared := s.located(decl, name, width)
	declared["kind"] = kindName(decl) + " (declaration)"
	found := []map[string]any{declared}
	total := 0
	for _, ref := range s.references(decl, name) {
		owner := s.owners[ref]
		if owner == nil {
			continue
		}
		total++
		if len(found) <= limit {
			found = append(found, s.located(owner, ref, width))
		}
	}
	result := map[string]any{"found": found}
	if total+1 > len(found) {
		result["total"] = total + 1
	}
	return result, nil
}

// ---------------------------------------------------------------- checks

// check reads and checks the program of one root in a fresh program.
func (s *Query) check(root string) (*check.VProgram, error) {
	program, err := check.Vcontext()
	if err != nil {
		return nil, err
	}
	if err := check.VloadProgram(program, root, s.loader()); err != nil && err != base.ErrDiagnostic {
		return nil, err
	}
	if err := check.VprogramResolve(program); err != nil && err != base.ErrDiagnostic {
		return nil, err
	}
	if err := check.VcheckProgram(program); err != nil && err != base.ErrDiagnostic {
		return nil, err
	}
	return program, nil
}

// typeCheck checks every program. The forms' errors come first; the rest of the program is
// checked without them, and their names add no diagnostics where they are used.
func (s *Query) typeCheck() []QueryDiagnostic {
	a := &analysis{types: map[*syntax.Token]string{}, refs: map[*syntax.Token]*syntax.Token{}, modules: map[*syntax.Token]*check.VModule{},
		programs: map[string]*check.VProgram{}}
	s.last = a
	// The items that do not read or convert are reported first; the rest is checked without them.
	var forms []QueryDiagnostic
	for _, src := range s.sources {
		if !s.unreached(src) {
			forms = append(forms, s.diagnostics(src.read, nil)...)
		}
	}
	diagnostics := forms
	s.reached = map[string]bool{}
	for _, root := range s.roots {
		program, err := s.check(root)
		if err != nil {
			return []QueryDiagnostic{{Code: "ERROR", Message: err.Error()}}
		}
		for ref, target := range program.References {
			a.refs[ref] = target
		}
		for _, module := range program.Modules {
			for _, t := range module.Types {
				a.modules[t.Token] = module
			}
			for _, f := range module.Functions {
				a.modules[f.Token] = module
			}
			for _, c := range module.ConstantValues {
				a.modules[c.Token] = module
			}
			for _, e := range module.Globals {
				a.modules[e.Token] = module
			}
		}
		found := s.diagnostics(program, a.types)
		if len(found) == 0 && len(forms) == 0 {
			a.programs[root] = program
		}
		diagnostics = append(diagnostics, found...)
	}
	a.diagnostics = diagnostics
	return diagnostics
}

// diagnostics records the inferred types of a checked program in types and returns its diagnostics.
func (s *Query) diagnostics(program *check.VProgram, types map[*syntax.Token]string) []QueryDiagnostic {
	for _, f := range program.Functions {
		for _, n := range f.CheckedNodes {
			if n.Token != nil && n.Type != nil && n.Kind != check.NODE_AUTOVIEW && n.Kind != check.NODE_CONVERT {
				if _, seen := types[n.Token]; !seen && types != nil {
					types[n.Token] = strings.TrimRight(check.VdTypeName(n.Type), "\x00")
				}
			}
		}
	}
	diagnostics := []QueryDiagnostic{}
	for _, d := range program.Diagnostics {
		out := QueryDiagnostic{Code: fmt.Sprintf("E%04d", d.Code), Message: d.Message,
			Expected: strings.TrimRight(d.Expected, "\x00"), Actual: strings.TrimRight(d.Actual, "\x00")}
		if d.Token != nil {
			node := s.ownerOf(d.Token)
			var src *querySource
			if node != nil {
				out.At, out.Kind = s.where(node), kindName(node)
				src, out.Decl = s.placeOf(node)
			}
			if src != nil {
				out.File = src.path
			}
			if src != nil && d.Token.Source != nil && d.Token.Source.Data == src.text {
				out.Line, out.Column = base.Position(d.Token.Source.Data, d.Token.Offset)
			}
		}
		diagnostics = append(diagnostics, out)
	}
	return diagnostics
}

// placeOf finds the source and the name of the declaration that contain node.
func (s *Query) placeOf(node any) (source *querySource, decl string) {
	for n := node; n != nil; {
		if d, ok := n.(syntax.AstDecl); ok {
			if name := syntax.DeclName(d); name != nil {
				decl = name.Data
			}
		}
		if src, ok := n.(*syntax.CompilationUnit); ok {
			for _, ss := range s.sources {
				if ss.tree == src {
					source = ss
				}
			}
		}
		l, ok := s.parents[n]
		if !ok {
			break
		}
		n = l.parent
	}
	return source, decl
}

// ownerOf finds the node that holds a token, or the smallest node spanning it.
func (s *Query) ownerOf(t *syntax.Token) any {
	if node, ok := s.owners[t]; ok {
		return node
	}
	var best any
	size := -1
	for token, node := range s.owners {
		if token.Source == t.Source && token.Offset <= t.Offset && t.End <= token.End && (size < 0 || token.End-token.Offset < size) {
			best, size = node, token.End-token.Offset
		}
	}
	return best
}
