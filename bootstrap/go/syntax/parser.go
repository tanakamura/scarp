// Parser: source text -> AST (docs/language_spec/syntax-to-ast.md). Lines are indented with
// tabs only; a line ending in ':' opens a block one tab deeper, and a line back at an outer
// depth closes it. Inside ( ) [ ] { } line ends and indentation do not count.
// Expressions are infix with Go's five binary levels.
package syntax

import (
	"errors"
	"fmt"
	"reflect"
	"scarpc/base"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	tNAME = iota
	tINT
	tFLOAT
	tSTRING
	tOP
	tCHAR // a character, whose text is its code in decimal
	tCOMMENT
	tNEWLINE
	tINDENT
	tDEDENT
	tERROR // where the lexer reported an error
	tEOF
)

// ptok is one token. A name holds module paths (root::m::x); a string its decoded bytes; a
// comment its lines without '#'. top marks the first token of a line at depth 0: an item.
type ptok struct {
	kind       int
	text       string
	start, end int
	top        bool
}

type lexer struct {
	report   *Report
	source   *VSource
	data     string
	pos      int
	toks     []ptok
	indents  []int // the open depths, 0 first
	brackets []int // offsets of the open ( [ {
	top      bool  // the next token starts an item
}

func identStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func identChar(c byte) bool {
	return identStart(c) || (c >= '0' && c <= '9')
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

// linecol spells the line and column of offset i in data.
func linecol(data string, i int) string {
	line := 1 + strings.Count(data[:i], "\n")
	return fmt.Sprintf("%d:%d", line, i-strings.LastIndexByte(data[:i], '\n'))
}

func (l *lexer) at(i int) byte {
	if i < len(l.data) {
		return l.data[i]
	}
	return 0
}

func (l *lexer) emit(kind int, text string, start, end int) {
	t := ptok{kind: kind, text: text, start: start, end: end}
	if l.top && kind != tINDENT && kind != tDEDENT {
		t.top, l.top = true, false
	}
	l.toks = append(l.toks, t)
}

// fail reports an error and leaves a tERROR token where it was, so that the parser drops the
// item holding it without a second message.
func (l *lexer) fail(start, end, code int, message string) {
	end = min(max(end, start), len(l.data))
	l.report.Fail(&Token{Kind: TOKEN_IDENTIFIER, Data: l.data[start:end], Offset: start, End: end, Source: l.source},
		code, message)
	l.emit(tERROR, "", start, end)
}

func (l *lexer) lineEnd(i int) int {
	if end := strings.IndexByte(l.data[i:], '\n'); end >= 0 {
		return i + end
	}
	return len(l.data)
}

// blank reports whether the rest of the line from i is whitespace.
func (l *lexer) blank(i int) bool {
	return strings.TrimSpace(l.data[i:l.lineEnd(i)]) == ""
}

func vlex(report *Report, source *VSource) []ptok {
	l := &lexer{report: report, source: source, data: source.Data, indents: []int{0}}
	for l.pos < len(l.data) {
		if len(l.brackets) == 0 && !l.line() {
			continue
		}
		l.rest()
	}
	if len(l.brackets) > 0 {
		open := l.brackets[len(l.brackets)-1]
		l.brackets = nil
		l.fail(open, open+1, 106, fmt.Sprintf("'%c' at %s is not closed by the end of the file [syntax-to-ast]", l.data[open], linecol(l.data, open)))
	}
	if n := len(l.toks); n > 0 && l.toks[n-1].kind != tNEWLINE && l.toks[n-1].kind != tDEDENT {
		l.emit(tNEWLINE, "", len(l.data), len(l.data))
	}
	for len(l.indents) > 1 {
		l.indents = l.indents[:len(l.indents)-1]
		l.emit(tDEDENT, "", len(l.data), len(l.data))
	}
	l.emit(tEOF, "", len(l.data), len(l.data))
	return l.toks
}

// line reads the indentation of a line. A blank line is skipped and a comment read whole;
// it reports whether code follows on the line.
func (l *lexer) line() bool {
	start := l.pos
	for l.at(l.pos) == '\t' {
		l.pos++
	}
	level := l.pos - start
	if l.blank(l.pos) {
		l.pos = min(l.lineEnd(l.pos)+1, len(l.data))
		return false
	}
	if c := l.at(l.pos); c == ' ' || c == '\r' {
		// Its depth is unknown: the line is left out, and the item holding it with it.
		end := l.lineEnd(l.pos)
		for c := l.at(l.pos); c == ' ' || c == '\t' || c == '\r'; c = l.at(l.pos) {
			l.pos++
		}
		l.fail(start, l.pos, 201, "indent with tabs only: this line has spaces before its first word [syntax-to-ast]")
		l.emit(tNEWLINE, "", end, end)
		l.pos = min(end+1, len(l.data))
		return false
	}
	l.indent(level, l.pos)
	if l.at(l.pos) != '#' {
		return true
	}
	// A comment: its '#' lines at the same depth with no blank line between them.
	first := l.pos
	var lines []string
	for {
		end := l.lineEnd(l.pos)
		text := strings.TrimSuffix(l.data[l.pos+1:end], "\r")
		lines = append(lines, strings.TrimPrefix(text, " "))
		last := end
		l.pos = min(end+1, len(l.data))
		next := l.pos
		for next < len(l.data) && l.data[next] == '\t' {
			next++
		}
		if next-l.pos != level || l.at(next) != '#' || end >= len(l.data) {
			l.emit(tCOMMENT, strings.Join(lines, "\n"), first, last)
			l.emit(tNEWLINE, "", last, last)
			return false
		}
		l.pos = next
	}
}

// indent opens or closes blocks for a line at level.
func (l *lexer) indent(level, at int) {
	top := l.indents[len(l.indents)-1]
	switch {
	case level > top:
		l.indents = append(l.indents, level)
		l.emit(tINDENT, "", at, at)
		if level > top+1 {
			l.fail(at-level+top, at, 201, fmt.Sprintf("this line is %d tabs deeper than the line before; a block is one tab deeper [syntax-to-ast]", level-top))
		}
	case level < top:
		for level < l.indents[len(l.indents)-1] {
			l.indents = l.indents[:len(l.indents)-1]
			l.emit(tDEDENT, "", at, at)
		}
		if level > l.indents[len(l.indents)-1] {
			l.indents = append(l.indents, level)
			l.fail(at-level, at, 201, "this line's depth matches no open block [syntax-to-ast]")
		}
	}
	l.top = level == 0
}

// lineWords start a line that cannot continue an expression: an item, or a statement other
// than an assignment or a call.
var lineWords = map[string]bool{
	"F": true, "R": true, "U": true, "E": true, "T": true, "C": true, "V": true, "pub": true, "mod": true, "source": true, "use": true, "unit": true,
	"static_if": true, "let": true, "ret": true, "if": true, "elif": true, "else": true, "while": true, "match": true, "case": true, "break": true, "continue": true, "defer": true,
	"rmb": true, "wmb": true, "mb": true,
}

// unclosed reports, at the start of a line inside brackets, a line that starts an item or a
// statement: the innermost bracket was left open, and lexing goes on from this line.
func (l *lexer) unclosed() bool {
	i := l.pos
	for l.at(i) == '\t' || l.at(i) == ' ' {
		i++
	}
	word := i
	for identChar(l.at(i)) {
		i++
	}
	if !(l.at(word) == '#' || lineWords[l.data[word:i]] && (l.at(i) == ' ' || l.at(i) == '\n' || l.at(i) == '\r' || l.at(i) == 0)) {
		return false
	}
	open := l.brackets[len(l.brackets)-1]
	l.brackets = nil
	l.fail(open, open+1, 106, fmt.Sprintf("'%c' at %s is not closed before line %s [syntax-to-ast]",
		l.data[open], linecol(l.data, open), strings.Split(linecol(l.data, l.pos), ":")[0]))
	l.emit(tNEWLINE, "", l.pos, l.pos)
	return true
}

var threeCharOps = []string{"..."}
var twoCharOps = []string{"->", "<<", ">>", "<=", ">=", "==", "!=", "&&", "||"}

const oneCharOps = "+-*/%&|^~!<>=()[]{},:.@$"

var closers = map[byte]byte{')': '(', ']': '[', '}': '{'}

// rest reads the tokens of a line, and of the lines after it while a bracket is open.
func (l *lexer) rest() {
	for l.pos < len(l.data) {
		start := l.pos
		c := l.data[l.pos]
		switch {
		case c == '\n':
			l.pos++
			if len(l.brackets) == 0 {
				l.emit(tNEWLINE, "", start, start)
				return
			}
			if l.unclosed() {
				return
			}
		case c == ' ' || c == '\t' || c == '\r':
			l.pos++
		case c == '#':
			l.pos = l.lineEnd(l.pos)
			l.fail(start, l.pos, 201, "a comment must be on a line of its own; move it to the line above [syntax-to-ast]")
		case c == '"' || c == '\'':
			l.str(c)
		case digit(c) && len(l.toks) > 0 && l.toks[len(l.toks)-1].kind == tOP && l.toks[len(l.toks)-1].text == "." && l.toks[len(l.toks)-1].end == start:
			// t.0.1 is (t.0).1: after a '.', digits are one element index, not a float (SPEC-types-tuples).
			for digit(l.at(l.pos)) {
				l.pos++
			}
			l.emit(tINT, l.data[start:l.pos], start, l.pos)
		case digit(c):
			l.number()
		case identStart(c):
			for identChar(l.at(l.pos)) || (l.at(l.pos) == ':' && l.at(l.pos+1) == ':' && identStart(l.at(l.pos+2))) {
				if l.at(l.pos) == ':' {
					l.pos++
				}
				l.pos++
			}
			l.emit(tNAME, l.data[start:l.pos], start, l.pos)
		default:
			op := ""
			for _, two := range twoCharOps {
				if strings.HasPrefix(l.data[l.pos:], two) {
					op = two
				}
			}
			for _, three := range threeCharOps {
				if strings.HasPrefix(l.data[l.pos:], three) {
					op = three
				}
			}
			if op == "" && strings.IndexByte(oneCharOps, c) >= 0 {
				op = string(c)
			}
			if op == "" {
				l.pos++
				l.fail(start, l.pos, 201, fmt.Sprintf("unexpected character %q [syntax-to-ast]", c))
				continue
			}
			l.pos += len(op)
			switch c {
			case '(', '[', '{':
				l.brackets = append(l.brackets, start)
			case ')', ']', '}':
				if len(l.brackets) == 0 {
					l.fail(start, l.pos, 201, fmt.Sprintf("'%c' closes nothing [syntax-to-ast]", c))
					continue
				}
				open := l.brackets[len(l.brackets)-1]
				l.brackets = l.brackets[:len(l.brackets)-1]
				if l.data[open] != closers[c] {
					l.fail(start, l.pos, 201, fmt.Sprintf("'%c' closes the '%c' at %s [syntax-to-ast]", c, l.data[open], linecol(l.data, open)))
					continue
				}
			}
			l.emit(tOP, op, start, l.pos)
		}
	}
}

// str reads a string, or a character (docs/language_v2/syntax.md), up to the byte quote that began it.
func (l *lexer) str(quote byte) {
	start := l.pos
	l.pos++
	var out []byte
	for {
		if l.pos >= len(l.data) || l.data[l.pos] == '\n' {
			if quote == '\'' {
				l.fail(start, l.pos, 106, "unterminated character [V2-character]")
			} else {
				l.fail(start, l.pos, 106, "unterminated string [SPEC-lexical-strings]")
			}
			return
		}
		c := l.data[l.pos]
		if c == quote {
			l.pos++
			break
		}
		if c == '\\' {
			e := l.at(l.pos + 1)
			if e == '\'' && quote == '\'' {
				out = append(out, e)
				l.pos += 2
				continue
			}
			switch e {
			case '\\', '"':
				out = append(out, e)
			case 'n':
				out = append(out, '\n')
			case 't':
				out = append(out, '\t')
			case 'r':
				out = append(out, '\r')
			case '0':
				out = append(out, 0)
			case 'x':
				h, lo := base.Hex(int(l.at(l.pos+2))), base.Hex(int(l.at(l.pos+3)))
				if h < 0 || lo < 0 || h > 15 || lo > 15 {
					l.fail(l.pos, l.pos+2, 104, "\\x needs two hexadecimal digits [SPEC-lexical-strings]")
					l.pos = l.lineEnd(l.pos)
					return
				}
				out = append(out, byte(h*16+lo))
				l.pos += 2
			default:
				l.fail(l.pos, l.pos+2, 104, "unknown string escape [SPEC-lexical-strings]")
				l.pos = l.lineEnd(l.pos)
				return
			}
			l.pos += 2
			continue
		}
		r, width := utf8.DecodeRuneInString(l.data[l.pos:])
		if r == utf8.RuneError && width == 1 {
			l.fail(l.pos, l.pos+1, 104, "this byte is not UTF-8; in a string it is written \\xHH [V2-string-text]")
			l.pos = l.lineEnd(l.pos)
			return
		}
		if isUnseen(r) {
			l.fail(l.pos, l.pos+width, 104, "a control character in a string is written as an escape, as \\n or \\x1b [V2-string-text]")
			l.pos = l.lineEnd(l.pos)
			return
		}
		out = append(out, l.data[l.pos:l.pos+width]...)
		l.pos += width
	}
	if quote == '"' {
		l.emit(tSTRING, string(out), start, l.pos)
	} else if len(out) != 1 {
		l.fail(start, l.pos, 104, "a character is one byte: 'a', '\\n', '\\x7f'; more is a string, in \"\" [V2-character]")
	} else {
		l.emit(tCHAR, strconv.Itoa(int(out[0])), start, l.pos)
	}
}

// isUnseen tells a character that a source does not show as it is: a control character, or one that changes the direction
// of the text around it (docs/language_v2/syntax.md).
func isUnseen(c rune) bool {
	return c < 32 || c >= 127 && c < 160 || c == 0x61C || c == 0x200E || c == 0x200F || c >= 0x202A && c <= 0x202E || c >= 0x2066 && c <= 0x2069
}

func (l *lexer) number() {
	start := l.pos
	for identChar(l.at(l.pos)) || (l.at(l.pos) == '.' && digit(l.at(l.pos+1))) ||
		((l.at(l.pos) == '+' || l.at(l.pos) == '-') && (l.at(l.pos-1) == 'e' || l.at(l.pos-1) == 'E') && !strings.HasPrefix(l.data[start:], "0x")) {
		l.pos++
	}
	text := l.data[start:l.pos]
	switch {
	case isIntegerText(text):
		l.emit(tINT, text, start, l.pos)
	case isFloatText(text):
		l.emit(tFLOAT, text, start, l.pos)
	default:
		l.fail(start, l.pos, 201, "malformed number "+text+" [SPEC-lexical-numbers]")
	}
}

// literalWords are literals wherever a name could stand; they name nothing.
var literalWords = map[string]bool{"true": true, "false": true, "null": true, "nan": true, "inf": true}

// pathAnchors start a module path (SPEC-module-paths); they name nothing.
var pathAnchors = map[string]bool{"root": true, "self": true, "super": true}

var binaryOperators = map[string]int{
	"+": OP_ADD, "-": OP_SUB, "*": OP_MUL, "/": OP_DIV, "%": OP_REM,
	"&": OP_AND, "|": OP_OR, "^": OP_XOR, "<<": OP_SHL, ">>": OP_SHR,
	"&&": OP_LAND, "||": OP_LOR,
	"==": OP_EQ, "!=": OP_NE, "<": OP_LT, "<=": OP_LE, ">": OP_GT, ">=": OP_GE,
}

// primitiveNames are the names of the primitive types (Prim).
var primitiveNames = map[string]bool{
	"void": true, "bool": true, "i8": true, "u8": true, "i16": true, "u16": true, "i32": true, "u32": true,
	"i64": true, "u64": true, "usize": true, "isize": true, "char": true, "f64": true, "f32": true,
}

func isIdentifier(text string) bool {
	if text == "" || !(text[0] == '_' || (text[0] >= 'a' && text[0] <= 'z') || (text[0] >= 'A' && text[0] <= 'Z')) {
		return false
	}
	for i := 0; i < len(text); i++ {
		if !identChar(text[i]) {
			return false
		}
	}
	return true
}

// isPath reports whether text is a module path: [root:: | self:: | super::...] name::...::name
// with at least one '::'.
func isPath(text string) bool {
	parts := strings.Split(text, "::")
	if len(parts) < 2 {
		return false
	}
	i := 0
	if parts[0] == "root" || parts[0] == "self" {
		i = 1
	}
	for i < len(parts)-1 && parts[i] == "super" {
		i++
	}
	for _, part := range parts[i:] {
		if !isIdentifier(part) || pathAnchors[part] || literalWords[part] {
			return false
		}
	}
	return true
}

func isIntegerText(text string) bool {
	t := strings.TrimPrefix(text, "-")
	if strings.HasPrefix(t, "0x") {
		t = t[2:]
		if t == "" {
			return false
		}
		for i := 0; i < len(t); i++ {
			if base.Hex(int(t[i])) < 0 || base.Hex(int(t[i])) > 15 {
				return false
			}
		}
		return true
	}
	if t == "" {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return false
		}
	}
	return true
}

func isFloatText(text string) bool {
	t := strings.TrimPrefix(text, "-")
	digits := func(s string) (string, bool) {
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return s[i:], i > 0
	}
	rest, ok := digits(t)
	if !ok {
		return false
	}
	fraction := false
	if strings.HasPrefix(rest, ".") {
		rest, ok = digits(rest[1:])
		if !ok {
			return false
		}
		fraction = true
	}
	if strings.HasPrefix(rest, "e") || strings.HasPrefix(rest, "E") {
		rest = rest[1:]
		if strings.HasPrefix(rest, "+") || strings.HasPrefix(rest, "-") {
			rest = rest[1:]
		}
		rest, ok = digits(rest)
		if !ok {
			return false
		}
		return rest == ""
	}
	return fraction && rest == ""
}

var opSymbols = map[int]string{
	OP_ADD: "+", OP_SUB: "-", OP_MUL: "*", OP_DIV: "/", OP_REM: "%", OP_AND: "&", OP_OR: "|",
	OP_XOR: "^", OP_SHL: "<<", OP_SHR: ">>", OP_LAND: "&&", OP_LOR: "||",
	OP_EQ: "==", OP_NE: "!=", OP_LT: "<", OP_LE: "<=", OP_GT: ">", OP_GE: ">=",
}

var roundingNames = map[int]string{1: "rne", 2: "rtz", 3: "rdn", 4: "rup"}

// raw returns a token as written in its source.
func raw(t *Token) string {
	if t.Source != nil && t.End <= len(t.Source.Data) && t.Offset < t.End {
		return t.Source.Data[t.Offset:t.End]
	}
	return t.Data
}

// Parser.

// parseBail unwinds to the statement or item being read after an error was reported.
type parseBail struct{}

type parser struct {
	report  *Report
	source  *VSource
	toks    []ptok
	i       int
	lastEnd int // the end of the last token read, for the spans of nodes
}

// keywords cannot name a function: a call of it would read as the form the word starts.
var keywords = map[string]bool{
	"F": true, "R": true, "U": true, "E": true, "T": true, "C": true, "V": true, "pub": true, "mod": true, "source": true, "use": true, "unit": true, "as": true,
	"static_if": true, "let": true, "ret": true, "if": true, "elif": true, "else": true, "while": true, "do": true, "match": true, "case": true,
	"break": true, "continue": true, "defer": true, "rmb": true, "wmb": true, "mb": true,
	"offset": true, "ptrcast": true, "sizeof": true, "alignof": true, "zero": true, "subslice": true, "cvt": true,
	"const": true, "storage": true, "fn": true, "attr": true, "export": true, "extern": true,
}

// statementWords start a statement unless an assignment or a call follows them (label = 3).
var statementWords = map[string]bool{
	"static_if": true, "let": true, "ret": true, "if": true, "elif": true, "else": true, "while": true, "do": true, "match": true,
	"break": true, "continue": true, "defer": true, "rmb": true, "wmb": true, "mb": true,
}

// reservedWord reports why name cannot name a declaration of the given kind, or "".
func reservedWord(name, what string) string {
	switch {
	case literalWords[name]:
		return name + " is a literal and cannot be a name"
	case pathAnchors[name]:
		return name + " starts a module path and cannot be a name"
	case keywords[name] && what == "function":
		return name + " is a keyword, so a function cannot be named " + name + "; rename it, as " + name + "_"
	}
	return ""
}

// startsStatement tells whether the next word is one that starts a statement, and not a variable of that name, which an
// assignment follows: ret = 1, ret.x = 1, ret[i] = 1. An index is not empty: ret []T{...} returns a slice.
func (p *parser) startsStatement() bool {
	word, follow := p.peek(), p.peekAt(1)
	if word.kind != tNAME || !statementWords[word.text] {
		return false
	}
	if follow.kind == tOP && follow.text == "[" {
		inner := p.peekAt(2)
		return inner.kind == tOP && inner.text == "]"
	}
	return follow.kind != tOP || follow.text != "=" && follow.text != "."
}

func (p *parser) peek() ptok { return p.toks[p.i] }

func (p *parser) peekAt(n int) ptok { return p.toks[min(p.i+n, len(p.toks)-1)] }

func (p *parser) next() ptok {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	if t.kind < tNEWLINE {
		p.lastEnd = t.end
	}
	return t
}

func (p *parser) token(t ptok) *Token {
	kind := TOKEN_IDENTIFIER
	switch t.kind {
	case tINT, tCHAR:
		kind = TOKEN_INTEGER
	case tFLOAT:
		kind = TOKEN_FLOAT
	case tSTRING:
		kind = TOKEN_STRING
	}
	return &Token{Kind: kind, Data: t.text, Offset: t.start, End: t.end, Source: p.source}
}

// span is the token of a node that starts at start and ends with the last token read.
func (p *parser) span(start int, data string) *Token {
	return &Token{Kind: TOKEN_IDENTIFIER, Data: data, Offset: start, End: max(p.lastEnd, start), Source: p.source}
}

func (p *parser) fail(t ptok, code int, message string) {
	if t.kind != tERROR {
		p.report.Fail(p.token(t), code, message)
	}
	panic(parseBail{})
}

func describe(t ptok) string {
	switch t.kind {
	case tNEWLINE:
		return "the end of the line"
	case tINDENT:
		return "a deeper line"
	case tDEDENT:
		return "the end of the block"
	case tEOF:
		return "the end of the file"
	case tSTRING:
		return "a string"
	case tCHAR:
		return "a character"
	case tCOMMENT:
		return "a comment"
	}
	return "'" + t.text + "'"
}

func (p *parser) isOp(op string) bool {
	t := p.peek()
	return t.kind == tOP && t.text == op
}

func (p *parser) isWord(word string) bool {
	t := p.peek()
	return t.kind == tNAME && t.text == word
}

func (p *parser) expectOp(op, context string) ptok {
	if !p.isOp(op) {
		p.fail(p.peek(), 201, "expected '"+op+"' "+context+", found "+describe(p.peek())+" [syntax-to-ast]")
	}
	return p.next()
}

func (p *parser) expectNewline(after string) {
	if p.peek().kind != tNEWLINE {
		p.fail(p.peek(), 201, "expected the end of the line after "+after+", found "+describe(p.peek())+" [syntax-to-ast]")
	}
	p.next()
}

// name reads an identifier that is not a reserved word.
func (p *parser) name(what string) *Token {
	t := p.peek()
	if t.kind != tNAME || strings.Contains(t.text, "::") {
		p.fail(t, 206, "expected "+what+" name, found "+describe(t)+" [syntax-to-ast]")
	}
	if reason := reservedWord(t.text, what); reason != "" {
		p.fail(t, 206, reason+" [syntax-to-ast]")
	}
	return p.token(p.next())
}

// ref reads the name of a reference: a name, or a module path to a declaration.
func (p *parser) ref(what string) *Token {
	t := p.peek()
	if t.kind == tNAME && strings.Contains(t.text, "::") {
		if !isPath(t.text) {
			p.fail(t, 206, "a module path is [root:: | self:: | super::...] name::...::name [SPEC-module-paths]")
		}
		return p.token(p.next())
	}
	return p.name(what)
}

// vparse reads one file. An item with an error is reported and left out; its name is marked
// broken so that its uses add no diagnostics.
func Vparse(report *Report, source *VSource) (*CompilationUnit, error) {
	count := len(report.Diagnostics)
	p := &parser{report: report, source: source, toks: vlex(report, source)}
	unit := &CompilationUnit{Path: source.Path}
	for p.peek().kind == tCOMMENT {
		t := p.next()
		unit.Header = append(unit.Header, &TopComment{Token: p.token(t), Text: t.text})
		p.next() // its newline
	}
	p.header(unit)
	for p.peek().kind != tEOF {
		p.item(unit)
	}
	if len(report.Diagnostics) > count {
		return unit, base.ErrDiagnostic
	}
	return unit, nil
}

// header reads the unit line: unit name for a module entry, unit for a source fragment.
func (p *parser) header(unit *CompilationUnit) {
	if !p.isWord("unit") {
		p.report.Fail(p.token(p.peek()), 201, "a file starts with 'unit name' (a module entry) or 'unit' (a source fragment) [SPEC-module-composition]")
		return
	}
	defer p.recoverItem(p.i)
	p.next()
	if p.peek().kind == tNAME {
		unit.Name = p.name("module")
	}
	p.expectNewline("the unit line")
}

// recoverItem ends an item that failed: its name is marked broken and reading resumes after it,
// at the next line of its depth (the elif and else lines of a static_if are part of it).
func (p *parser) recoverItem(start int) {
	r := recover()
	if r == nil {
		return
	}
	if _, ok := r.(parseBail); !ok {
		panic(r)
	}
	i := start
	if p.toks[i].kind == tNAME && p.toks[i].text == "pub" {
		i++
	}
	if t := p.toks[i]; t.kind == tNAME && strings.Contains("F R E T C V", t.text) && len(t.text) == 1 && p.toks[i+1].kind == tNAME {
		p.report.Break(p.toks[i+1].text)
	}
	if end := p.itemEnd(start); p.i < end {
		p.i = end
	}
	if p.i <= start {
		p.i = start + 1
	}
}

// itemEnd is the index of the first token after the item that starts at start: its line, the
// block its line opens, and for a static_if its elif and else parts. An item at depth 0 ends
// at the next line at depth 0.
func (p *parser) itemEnd(start int) int {
	static := p.toks[start].kind == tNAME && p.toks[start].text == "static_if"
	continues := func(i int) bool {
		t := p.toks[i]
		return static && t.kind == tNAME && (t.text == "elif" || t.text == "else")
	}
	if p.toks[start].top {
		i := start + 1
		for {
			for p.toks[i].kind != tEOF && !p.toks[i].top {
				i++
			}
			if !continues(i) {
				return i
			}
			i++
		}
	}
	depth := 0
	for i := start; ; i++ {
		switch p.toks[i].kind {
		case tEOF:
			return i
		case tINDENT:
			depth++
		case tDEDENT:
			if depth == 0 {
				return i
			}
			depth--
			if depth == 0 && !continues(i+1) && p.toks[i+1].kind != tINDENT {
				return i + 1
			}
		case tNEWLINE:
			if depth == 0 && p.toks[i+1].kind != tINDENT && !continues(i+1) {
				return i + 1
			}
		}
	}
}

func (p *parser) item(unit *CompilationUnit) {
	p.itemInto(&unit.Decls)
}

// itemInto reads one item into list. A static_if keeps the items of its branches that read
// well; another item is dropped whole when a part of it fails.
func (p *parser) itemInto(list *[]AstDecl) {
	start := p.i
	defer p.recoverItem(start)
	if p.isWord("static_if") {
		*list = append(*list, p.staticItems())
		return
	}
	count := len(p.report.Diagnostics)
	// The lexer reported its errors before; an item holding one of its tERROR tokens is broken.
	lexed := false
	for i, end := start, p.itemEnd(start); i < end; i++ {
		lexed = lexed || p.toks[i].kind == tERROR
	}
	decl := p.decl()
	if lexed || len(p.report.Diagnostics) > count {
		panic(parseBail{}) // a statement in it failed
	}
	*list = append(*list, decl)
}

// staticItems reads static_if c: with its items one tab deeper, then elif and else parts.
func (p *parser) staticItems() AstDecl {
	at := p.next()
	result := &StaticIfItems{Cond: p.expr()}
	p.colon("static_if")
	result.Then = p.items()
	last := result
	for p.isWord("elif") {
		elif := p.next()
		next := &StaticIfItems{Cond: p.expr()}
		p.colon("elif")
		next.Then = p.items()
		next.Token = p.span(elif.start, "elif")
		last.Orelse = []AstDecl{next}
		last = next
	}
	if p.isWord("else") {
		p.next()
		p.colon("else")
		last.Orelse = p.items()
		if last.Orelse == nil {
			last.Orelse = []AstDecl{}
		}
	}
	result.Token = p.span(at.start, "static_if")
	return result
}

// items reads the items of a static_if branch: the lines after ':', one tab deeper.
func (p *parser) items() []AstDecl {
	if p.peek().kind != tNEWLINE {
		p.fail(p.peek(), 201, "the items go on the lines after ':', one tab deeper; found "+describe(p.peek())+" after ':' [SPEC-static-if]")
	}
	p.next()
	var list []AstDecl
	if p.peek().kind != tINDENT {
		return list
	}
	p.next()
	for p.peek().kind != tDEDENT && p.peek().kind != tEOF {
		p.itemInto(&list)
	}
	p.next()
	return list
}

// Declarations.

func (p *parser) decl() AstDecl {
	first := p.peek()
	switch first.kind {
	case tCOMMENT:
		p.next()
		p.next()
		return &TopComment{Token: p.token(first), Text: first.text}
	case tINDENT:
		p.fail(first, 201, "unexpected indent: items start at the beginning of the line [syntax-to-ast]")
	case tNAME:
	default:
		p.fail(first, 201, "expected an item (F, R, U, E, T, C, V, mod, source, use, static_if or a comment), found "+describe(first)+" [syntax-to-ast]")
	}
	pub := false
	if p.isWord("pub") {
		p.next()
		pub = true
		if t := p.peek(); t.kind != tNAME || !strings.Contains(" F R U E T C V mod ", " "+t.text+" ") {
			p.fail(t, 201, "pub goes before F, R, U, E, T, C, V or mod [SPEC-module-visibility]")
		}
	}
	word := p.next()
	var decl AstDecl
	switch word.text {
	case "F":
		decl = p.function(first.start)
	case "R":
		decl = p.record(first.start, false)
	case "U":
		decl = p.record(first.start, true)
	case "E":
		decl = p.enum(first.start)
	case "T":
		n := p.name("type")
		p.expectOp("=", "after the type name, as in T Name = type")
		target := p.typ()
		decl = &Alias{Token: p.span(first.start, "T"), Name: n, Target: target}
		p.expectNewline("the type")
	case "C":
		n := p.name("constant")
		var ty AstType
		if !p.isOp("=") {
			p.expectOp(":", "after the constant name, as in C NAME: T = 1 or C NAME = 1")
			ty = p.typ()
			p.expectOp("=", "before the constant's value")
		} else {
			p.next()
		}
		at := p.peek()
		literal, ok := p.expr().(*Lit)
		if !ok || literal.Kind == LIT_STR {
			p.fail(at, 201, "C needs a scalar literal [SPEC-values-constants]")
		}
		decl = &Const{Token: p.span(first.start, "C"), Name: n, Type: ty, Value: literal}
		p.expectNewline("the constant")
	case "V":
		n := p.name("data")
		p.expectOp(":", "after the name, as in V name: T, V name: T = 0 or V name: T extern \"symbol\"")
		ty := p.typ()
		if p.isWord("extern") {
			symbol := p.linkage("extern")
			decl = &ExternData{Token: p.span(first.start, "V"), Name: n, Type: ty, Symbol: symbol}
			p.expectNewline("the symbol")
			break
		}
		data := &Data{Name: n, Type: ty}
		if p.isOp("=") {
			p.next()
			at := p.peek()
			literal, ok := p.expr().(*Lit)
			if !ok || literal.Kind == LIT_STR {
				p.fail(at, 201, "V takes a scalar literal, or no value for zero [SPEC-symbol-data]")
			}
			data.Init = literal
		}
		if p.isWord("export") {
			data.Export = p.linkage("export")
		}
		data.Token = p.span(first.start, "V")
		decl = data
		p.expectNewline("the data")
	case "mod":
		decl = &Mod{Token: p.span(first.start, "mod"), Name: p.name("module")}
		p.expectNewline("the module name")
	case "source":
		decl = &Fragment{Token: p.span(first.start, "source"), Name: p.name("module")}
		p.expectNewline("the fragment name")
	case "use":
		path := p.peek()
		group := p.useGroupFollows()
		// Before ::{ the path is that of a module, which may be super alone.
		whole := path.text
		if group {
			whole += "::a"
		}
		if path.kind != tNAME || !(isPath(whole) || isIdentifier(whole)) || pathAnchors[whole] {
			p.fail(path, 206, "a use path is [root:: | self:: | super::...] name::...::name [SPEC-module-paths]")
		}
		p.next()
		use := &Use{Path: p.token(path)}
		if group {
			p.useNames(use)
		} else if p.isWord("as") {
			p.next()
			use.Alias = p.name("alias")
		}
		use.Token = p.span(first.start, "use")
		decl = use
		p.expectNewline("the use path")
	default:
		hint := ""
		switch word.text {
		case "def", "fn", "func":
			hint = "; a function is F name(p: T) -> R:"
		case "struct", "class":
			hint = "; a record is R Name: with a field per line"
		case "import":
			hint = "; use path"
		}
		p.fail(word, 201, "expected an item (F, R, U, E, T, C, V, mod, source, use, static_if or a comment), found "+describe(word)+hint+" [syntax-to-ast]")
	}
	if pub {
		reflect.ValueOf(decl).Elem().FieldByName("Pub").SetBool(true)
	}
	return decl
}

// linkage reads word "symbol".
func (p *parser) linkage(word string) *Token {
	if !p.isWord(word) {
		p.fail(p.peek(), 201, "expected "+word+" \"symbol\", found "+describe(p.peek())+" [SPEC-source-functions]")
	}
	p.next()
	if p.peek().kind != tSTRING {
		p.fail(p.peek(), 201, "expected "+word+" \"symbol\" [SPEC-source-functions]")
	}
	return p.token(p.next())
}

// attrs reads attr(item, ...) if it stands next.
func (p *parser) attrs() []*AstAttr {
	if !p.isWord("attr") {
		return nil
	}
	word := p.next()
	p.expectOp("(", "after attr")
	var result []*AstAttr
	for !p.isOp(")") {
		t := p.peek()
		switch {
		case p.isWord("noreturn"):
			result = append(result, &AstAttr{Kind: ATTR_NORETURN, Token: p.token(p.next())})
		case p.isWord("returns_twice"):
			result = append(result, &AstAttr{Kind: ATTR_RETURNS_TWICE, Token: p.token(p.next())})
		case p.isWord("inline"):
			result = append(result, &AstAttr{Kind: ATTR_INLINE, Token: p.token(p.next())})
		case p.isWord("align"):
			p.next()
			p.expectOp("(", "after align")
			count := p.peek()
			if count.kind != tINT {
				p.fail(count, 201, "align takes an integer [SPEC-attribute-validation]")
			}
			p.next()
			p.expectOp(")", "after the alignment")
			token := p.span(t.start, "align")
			text, base := count.text, 10 // an integer literal: decimal, or hexadecimal after 0x
			if strings.HasPrefix(text, "0x") {
				text, base = text[2:], 16
			}
			bits, err := strconv.ParseUint(text, base, 64)
			if errors.Is(err, strconv.ErrRange) {
				p.fail(count, 103, "integer literal does not fit 64 bits [SPEC-values-literals]")
			} else if err != nil {
				p.fail(count, 101, "invalid integer [SPEC-values-literals]")
			}
			if bits == 0 || bits&(bits-1) != 0 {
				p.fail(t, 201, "align must be a positive power of two [SPEC-attribute-validation]")
			}
			result = append(result, &AstAttr{Kind: ATTR_ALIGN, Bytes: int(bits), Token: token})
		default:
			p.fail(t, 201, "unknown attribute "+describe(t)+" [SPEC-attribute-validation]")
		}
		if !p.isOp(")") {
			p.expectOp(",", "between attributes")
		}
	}
	p.next()
	if len(result) == 0 {
		p.fail(word, 201, "empty attribute list [SPEC-attribute-validation]")
	}
	return result
}

// returns reads -> R, or gives void when there is none.
func (p *parser) returns(at ptok) AstType {
	if p.isOp("->") {
		p.next()
		return p.typ()
	}
	return &Prim{Token: &Token{Kind: TOKEN_IDENTIFIER, Data: "void", Offset: at.start, End: at.end, Source: p.source}}
}

// typeParams reads [T, U] after the name of a function or record.
func (p *parser) typeParams() []*Token {
	if !p.isOp("[") {
		return nil
	}
	p.next()
	var params []*Token
	for {
		params = append(params, p.name("type parameter"))
		if !p.isOp(",") {
			break
		}
		p.next()
	}
	p.expectOp("]", "after the type parameters, as in F name[T](p: *T):")
	return params
}

func (p *parser) function(start int) AstDecl {
	n := p.name("function")
	typeParams := p.typeParams()
	p.expectOp("(", "after the function name, as in F name(p: T) -> R:")
	var params []*AstParam
	var variadic ptok
	for !p.isOp(")") {
		if p.isOp("...") {
			variadic = p.next()
			if !p.isOp(")") {
				p.fail(p.peek(), 201, "... is the last of the parameters, as in F printf(format: *const char, ...) -> i32 extern \"printf\" [SPEC-call-variadic]")
			}
			break
		}
		pn := p.name("parameter")
		p.expectOp(":", "after the parameter name, as in p: T")
		params = append(params, &AstParam{Name: pn, Type: p.typ()})
		if !p.isOp(")") {
			p.expectOp(",", "between parameters")
		}
	}
	closing := p.next()
	ret := p.returns(closing)
	attrs := p.attrs()
	if typeParams != nil && (p.isWord("extern") || p.isWord("export")) {
		p.fail(p.peek(), 201, "a generic function has no C symbol [SPEC-types-generics]")
	}
	if p.isWord("extern") {
		symbol := p.linkage("extern")
		token := p.span(start, "F")
		p.expectNewline("an extern function, which has no body")
		return &ExternFunc{Token: token, Name: n, Params: params, Variadic: variadic.text != "", Ret: ret, Attrs: attrs, Symbol: symbol}
	}
	if variadic.text != "" {
		p.fail(variadic, 201, "only an extern F takes ...; a function with a body has a fixed list of parameters [SPEC-call-variadic]")
	}
	var export *Token
	if p.isWord("export") {
		export = p.linkage("export")
	}
	if !p.isOp(":") {
		p.fail(p.peek(), 201, "a function's line ends with ':' and its body follows one tab deeper; found "+describe(p.peek())+" [syntax-to-ast]")
	}
	p.next()
	f := &Func{Name: n, TypeParams: typeParams, Params: params, Ret: ret, Attrs: attrs, Export: export}
	head := p.span(start, "F")
	f.Body = p.block(head)
	f.Token = p.span(start, "F")
	return f
}

// record reads R Name: (U Name: for a union) and its fields, one per line one tab deeper; R Name
// alone is opaque.
func (p *parser) record(start int, union bool) AstDecl {
	word := "R"
	if union {
		word = "U"
	}
	n := p.name("record")
	typeParams := p.typeParams()
	attrs := p.attrs()
	if !p.isOp(":") {
		if union {
			p.fail(p.peek(), 201, "a union needs fields: U Name: with a field per line one tab deeper [SPEC-types-unions]")
		}
		if attrs != nil || typeParams != nil {
			p.fail(p.peek(), 201, "a record needs fields; R Name declares an opaque type [SPEC-types-records]")
		}
		token := p.span(start, "R")
		p.expectNewline("the record name; a record with fields is R Name: with a field per line")
		return &Opaque{Token: token, Name: n}
	}
	p.next()
	p.expectNewline("':'; the fields go on the next lines, one tab deeper")
	record := &Record{Name: n, TypeParams: typeParams, Attrs: attrs, Union: union}
	if p.peek().kind != tINDENT {
		if union {
			p.fail(p.peek(), 201, "a union needs fields, one per line one tab deeper [SPEC-types-unions]")
		}
		p.fail(p.peek(), 201, "a record needs fields, one per line one tab deeper; R Name declares an opaque type [SPEC-types-records]")
	}
	p.next()
	for p.peek().kind != tDEDENT {
		if p.peek().kind == tCOMMENT {
			p.fail(p.peek(), 201, "a comment cannot stand among record fields; put it above the record [syntax-to-ast]")
		}
		fn := p.name("field")
		p.expectOp(":", "after the field name, as in x: T")
		record.Fields = append(record.Fields, &AstParam{Name: fn, Type: p.typ()})
		p.expectNewline("the field")
	}
	p.next()
	record.Token = p.span(start, word)
	return record
}

// enum reads E Name: and its variants, one per line one tab deeper.
func (p *parser) enum(start int) AstDecl {
	result := &Enum{Name: p.name("enum"), TypeParams: p.typeParams()}
	p.colon("E")
	p.expectNewline("':'; the variants go on the next lines, one tab deeper")
	if p.peek().kind != tINDENT {
		p.fail(p.peek(), 201, "an enum needs variants, one per line one tab deeper [SPEC-types-enums]")
	}
	p.next()
	for p.peek().kind != tDEDENT {
		if p.peek().kind == tCOMMENT {
			p.fail(p.peek(), 201, "a comment cannot stand among variants; put it above the enum [syntax-to-ast]")
		}
		variant := &Variant{Name: p.name("variant")}
		if p.isOp("(") {
			p.next()
			variant.Payload = p.typ()
			p.expectOp(")", "after the type of the variant's data")
		}
		result.Variants = append(result.Variants, variant)
		p.expectNewline("the variant")
	}
	p.next()
	result.Token = p.span(start, "E")
	return result
}

// Types.

func (p *parser) typ() AstType {
	t := p.peek()
	switch {
	case t.kind == tOP && (t.text == "*" || t.text == "^"):
		p.next()
		target := p.typ()
		if t.text == "*" {
			return &Ptr{Token: p.span(t.start, "*"), Target: target}
		}
		return &View{Token: p.span(t.start, "^"), Target: target}
	case t.kind == tOP && t.text == "(":
		p.next()
		inner := p.typ()
		if !p.isOp(",") {
			p.expectOp(")", "after the type")
			return inner
		}
		tuple := &Tuple{Elems: []AstType{inner}}
		for p.isOp(",") {
			p.next()
			tuple.Elems = append(tuple.Elems, p.typ())
		}
		p.expectOp(")", "after the element types, as in (A, B)")
		tuple.Token = p.span(t.start, "(")
		return tuple
	case t.kind == tOP && t.text == "[":
		p.next()
		if p.isOp("]") {
			p.next()
			elem := p.typ()
			return &Slice{Token: p.span(t.start, "[]"), Elem: elem}
		}
		count := p.peek()
		if !(count.kind == tINT || count.kind == tNAME && (isIdentifier(count.text) || isPath(count.text))) {
			p.fail(count, 201, "array count is an integer or a constant name [SPEC-values-constants]")
		}
		p.next()
		p.expectOp("]", "after the array count, as in [4]T")
		elem := p.typ()
		return &Array{Token: p.span(t.start, "["), Elem: elem, Count: p.token(count)}
	case t.kind == tNAME && (t.text == "const" || t.text == "storage"):
		p.next()
		target := p.typ()
		if t.text == "const" {
			return &ConstOf{Token: p.span(t.start, "const"), Target: target}
		}
		return &Storage{Token: p.span(t.start, "storage"), Target: target}
	case t.kind == tNAME && t.text == "fn":
		p.next()
		p.expectOp("(", "after fn, as in fn(A, B) -> R")
		fn := &Fn{}
		for !p.isOp(")") {
			if p.isOp("...") {
				p.next()
				fn.Variadic = true
				if !p.isOp(")") {
					p.fail(p.peek(), 201, "... is the last of the parameter types, as in fn(*const char, ...) -> i32 [SPEC-call-variadic]")
				}
				break
			}
			fn.Params = append(fn.Params, p.typ())
			if !p.isOp(")") {
				p.expectOp(",", "between parameter types")
			}
		}
		closing := p.next()
		fn.Ret = p.returns(closing)
		fn.Attrs = p.attrs()
		fn.Token = p.span(t.start, "fn")
		return fn
	case t.kind == tNAME:
		if primitiveNames[t.text] {
			return &Prim{Token: p.token(p.next())}
		}
		named := &Named{Token: p.ref("type")}
		if p.isOp("[") {
			p.next()
			for {
				named.Args = append(named.Args, p.typ())
				if !p.isOp(",") {
					break
				}
				p.next()
			}
			p.expectOp("]", "after the type arguments, as in Vec[Token]")
		}
		return named
	}
	p.fail(t, 205, "expected a type, found "+describe(t)+" [syntax-to-ast]")
	return nil
}

// Statements.

// block reads the body after a line ending in ':': the lines one tab deeper, or none. Its token
// spans its statements; an empty block has the token at of the line that opens it.
func (p *parser) block(at *Token) *AstBlock {
	if p.peek().kind != tNEWLINE {
		p.fail(p.peek(), 201, "the body goes on the lines after ':', one tab deeper; found "+describe(p.peek())+" after ':' [syntax-to-ast]")
	}
	p.next()
	block := &AstBlock{Token: at}
	if p.peek().kind != tINDENT {
		return block
	}
	p.next()
	start := p.peek().start
	for p.peek().kind != tDEDENT && p.peek().kind != tEOF {
		if s := p.stmtOrSkip(); s != nil {
			block.Stmts = append(block.Stmts, s)
		}
	}
	block.Token = p.span(start, "block")
	p.next()
	return block
}

// stmtOrSkip reads a statement; after an error it skips the rest of the line and the block it
// opens, and returns nil.
func (p *parser) stmtOrSkip() (s AstStmt) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		if _, ok := r.(parseBail); !ok {
			panic(r)
		}
		s = nil
		for k := p.peek().kind; k != tNEWLINE && k != tDEDENT && k != tINDENT && k != tEOF; k = p.peek().kind {
			p.next()
		}
		if p.peek().kind == tNEWLINE {
			p.next()
		}
		if p.peek().kind == tINDENT {
			depth := 0
			for {
				switch p.next().kind {
				case tINDENT:
					depth++
				case tDEDENT:
					depth--
				case tEOF:
					return
				}
				if depth == 0 {
					return
				}
			}
		}
	}()
	return p.stmt()
}

// useGroupFollows tells whether ::{ stands after the next word.
func (p *parser) useGroupFollows() bool {
	at := p.peek().end
	for i, op := range []string{":", ":", "{"} {
		if t := p.peekAt(i + 1); t.kind != tOP || t.start != at+i || t.text != op {
			return false
		}
	}
	return true
}

// useNames reads ::{a, b as c}, after the path of the module (docs/language_v2/syntax.md).
func (p *parser) useNames(use *Use) {
	p.next()
	p.next()
	p.next()
	for len(use.Names) == 0 || !p.isOp("}") {
		item := &UseName{Name: p.name("imported")}
		if p.isWord("as") {
			p.next()
			item.Alias = p.name("alias")
		}
		use.Names = append(use.Names, item)
		if !p.isOp(",") {
			break
		}
		p.next()
	}
	p.expectOp("}", "after the names, as in use base::{Arena, Vec as List}")
}

func (p *parser) colon(what string) {
	if !p.isOp(":") {
		p.fail(p.peek(), 201, what+" ends its line with ':' and its body follows one tab deeper; found "+describe(p.peek())+" [syntax-to-ast]")
	}
	p.next()
}

// match reads match e: and its cases, one tab deeper, then an else.
func (p *parser) match(start int) AstStmt {
	result := &Match{Value: p.expr()}
	p.colon("match")
	p.expectNewline("':'; the cases go on the next lines, one tab deeper")
	if p.peek().kind != tINDENT {
		p.fail(p.peek(), 201, "a match needs cases, one tab deeper [SPEC-flow-match]")
	}
	p.next()
	for p.peek().kind != tDEDENT {
		if p.isWord("else") {
			at := p.next()
			p.colon("else")
			result.Orelse = p.block(p.span(at.start, "else"))
			if p.peek().kind != tDEDENT {
				p.fail(p.peek(), 201, "else is the last part of a match [SPEC-flow-match]")
			}
			break
		}
		if !p.isWord("case") {
			p.fail(p.peek(), 201, "a match holds case E::V: lines, then else:; found "+describe(p.peek())+" [SPEC-flow-match]")
		}
		at := p.next()
		item := &Case{Variant: p.ref("variant")}
		if p.isOp("(") {
			p.next()
			item.Binding = p.name("binding")
			p.expectOp(")", "after the name of the variant's data")
		}
		p.colon("case")
		item.Body = p.block(p.span(at.start, "case"))
		result.Cases = append(result.Cases, item)
	}
	p.next()
	result.Token = p.span(start, "match")
	return result
}

func (p *parser) stmt() AstStmt {
	t := p.peek()
	switch t.kind {
	case tCOMMENT:
		p.next()
		p.next()
		return &Comment{Token: p.token(t), Text: t.text}
	case tINDENT:
		p.fail(t, 201, "unexpected indent: the line before does not end with ':' [syntax-to-ast]")
	}
	if p.startsStatement() {
		p.next()
		switch t.text {
		case "let":
			if p.isOp("(") {
				return p.tupleLet(t)
			}
			n := p.name("local")
			var ty AstType
			if p.isOp(":") {
				p.next()
				ty = p.typ()
			}
			p.expectOp("=", "before the initial value, as in let x = e")
			init := p.expr()
			p.expectNewline("the initial value")
			return &Let{Token: p.span(t.start, "let"), Name: n, Type: ty, Init: init}
		case "ret":
			if p.peek().kind == tNEWLINE {
				p.next()
				return &Ret{Token: p.span(t.start, "ret")}
			}
			value := p.expr()
			token := p.span(t.start, "ret")
			p.expectNewline("the returned value")
			return &Ret{Token: token, Value: value}
		case "if":
			result := &If{Cond: p.expr()}
			p.colon("if")
			result.Then = p.block(p.span(t.start, "if"))
			last := result
			for p.isWord("elif") {
				at := p.next()
				next := &If{Cond: p.expr()}
				p.colon("elif")
				next.Then = p.block(p.span(at.start, "elif"))
				next.Token = p.span(at.start, "elif")
				last.Orelse = &AstBlock{Token: next.Token, Stmts: []AstStmt{next}}
				last = next
			}
			if p.isWord("else") {
				at := p.next()
				p.colon("else")
				last.Orelse = p.block(p.span(at.start, "else"))
			}
			result.Token = p.span(t.start, "if")
			return result
		case "static_if":
			result := &StaticIf{Cond: p.expr()}
			p.colon("static_if")
			result.Then = p.block(p.span(t.start, "static_if"))
			last := result
			for p.isWord("elif") {
				at := p.next()
				next := &StaticIf{Cond: p.expr()}
				p.colon("elif")
				next.Then = p.block(p.span(at.start, "elif"))
				next.Token = p.span(at.start, "elif")
				last.Orelse = &AstBlock{Token: next.Token, Stmts: []AstStmt{next}}
				last = next
			}
			if p.isWord("else") {
				at := p.next()
				p.colon("else")
				last.Orelse = p.block(p.span(at.start, "else"))
			}
			result.Token = p.span(t.start, "static_if")
			return result
		case "match":
			return p.match(t.start)
		case "while":
			cond := p.expr()
			p.colon("while")
			body := p.block(p.span(t.start, "while"))
			return &While{Token: p.span(t.start, "while"), Cond: cond, Body: body}
		case "do":
			p.colon("do")
			body := p.block(p.span(t.start, "do"))
			return &Nested{Token: p.span(t.start, "do"), Body: body}
		case "rmb", "wmb", "mb":
			token := p.span(t.start, t.text)
			p.expectNewline(t.text)
			return &Fence{Token: token, Kind: map[string]int{"rmb": FENCE_READ, "wmb": FENCE_WRITE, "mb": FENCE_FULL}[t.text]}
		case "break", "continue":
			token := p.span(t.start, t.text)
			p.expectNewline(t.text)
			if t.text == "break" {
				return &Break{Token: token}
			}
			return &Continue{Token: token}
		case "defer":
			if p.isOp(":") {
				p.colon("defer")
				body := p.block(p.span(t.start, "defer"))
				return &Defer{Token: p.span(t.start, "defer"), Body: body}
			}
			at := p.peek()
			if p.startsStatement() {
				p.fail(at, 201, "defer on one line takes a call or an assignment; write defer: and the statements below it, one tab deeper [SPEC-flow-defer]")
			}
			s := p.simple(at)
			token := p.span(t.start, "defer")
			return &Defer{Token: token, Body: &AstBlock{Token: s.StmtToken(), Stmts: []AstStmt{s}}}
		}
		p.fail(t, 201, t.text+" must follow the block of an if at the same depth [SPEC-flow-structured]")
	}
	if t.kind == tNAME {
		switch t.text {
		case "return":
			p.fail(t, 201, "return is written ret [syntax-to-ast]")
		case "for":
			p.fail(t, 201, "SCARP has no for; loop with while [syntax-to-ast]")
		case "pass":
			p.fail(t, 201, "SCARP has no pass; an empty body is no lines at all [syntax-to-ast]")
		}
	}
	return p.simple(t)
}

// simple reads an assignment or a call standing as a statement, starting at t.
func (p *parser) simple(t ptok) AstStmt {
	e := p.expr()
	if p.isOp("=") {
		p.next()
		value := p.expr()
		token := p.span(t.start, "=")
		p.expectNewline("the assigned value")
		return &Set{Token: token, Place: e, Value: value}
	}
	if _, ok := e.(*Call); !ok {
		if p.peek().kind == tNEWLINE {
			p.fail(t, 401, "only a call can stand alone as a statement; store a value with place = value [SPEC-source-statements]")
		}
		p.fail(p.peek(), 201, "expected the end of the line after the expression, found "+describe(p.peek())+" [syntax-to-ast]")
	}
	token := p.span(t.start, "call")
	p.expectNewline("the call")
	return &Discard{Token: token, Call: e}
}

// Expressions.

// tupleLet reads (a, b) = e after the let t (docs/language_v2/syntax.md).
func (p *parser) tupleLet(t ptok) AstStmt {
	open := p.next()
	let := &Let{}
	for {
		name := p.name("local")
		for _, other := range let.Names {
			if other.Data == name.Data && name.Data != "_" {
				p.report.Fail(name, 201, name.Data+" is named twice in one let [V2-tuple-let]")
				panic(parseBail{})
			}
		}
		let.Names = append(let.Names, name)
		if !p.isOp(",") {
			break
		}
		p.next()
	}
	p.expectOp(")", "to close the names' '(' at "+linecol(p.source.Data, open.start))
	if len(let.Names) < 2 {
		p.fail(open, 201, "a tuple has two elements or more; write let x = e [V2-tuple-let]")
	}
	p.expectOp("=", "before the tuple, as in let (a, b) = e")
	let.Init = p.expr()
	p.expectNewline("the tuple")
	let.Token = p.span(t.start, "let")
	let.Name = p.span(t.start, "$tuple")
	return let
}

func (p *parser) expr() AstExpr { return p.binary(precOr) }

func (p *parser) binary(min int) AstExpr {
	lhs := p.unary()
	for {
		t := p.peek()
		if t.kind == tNAME && (t.text == "and" || t.text == "or") {
			p.fail(t, 201, map[string]string{"and": "&&", "or": "||"}[t.text]+" is written for "+t.text+" [syntax-to-ast]")
		}
		op, ok := binaryOperators[t.text]
		if t.kind != tOP || !ok || binaryPrec[op] < min {
			return lhs
		}
		prec := binaryPrec[op]
		p.next()
		if after := p.peek(); after.kind == tOP && after.text == "=" && after.start == t.end {
			p.fail(t, 201, "SCARP has no "+t.text+"=; write x = @x "+t.text+" e [syntax-to-ast]")
		}
		rhs := p.binary(prec + 1)
		lhs = &Binary{Token: p.span(lhs.ExprToken().Offset, t.text), Op: op, Lhs: lhs, Rhs: rhs}
		if prec == precCompare {
			if next, ok := binaryOperators[p.peek().text]; ok && p.peek().kind == tOP && binaryPrec[next] == precCompare {
				after := p.peek()
				p.fail(after, 201, "comparisons do not chain; write a < b && b < c [syntax-to-ast]")
			}
		}
	}
}

func (p *parser) unary() AstExpr {
	t := p.peek()
	if t.kind == tOP {
		switch t.text {
		case "-", "~", "!", "&", "*", "$", "^", "@", "&&":
			p.next()
			if n := p.peek(); t.text == "-" && (n.kind == tINT || n.kind == tFLOAT) && n.start == t.end {
				p.next()
				kind, lit := TOKEN_INTEGER, LIT_INT
				if n.kind == tFLOAT {
					kind, lit = TOKEN_FLOAT, LIT_FLOAT
				}
				text := "-" + n.text
				return p.postfix(&Lit{Token: &Token{Kind: kind, Data: text, Offset: t.start, End: n.end, Source: p.source}, Kind: lit}, false)
			}
			operand := p.unary()
			token := p.span(t.start, t.text)
			switch t.text {
			case "-":
				return &Unary{Token: token, Op: UNOP_NEG, Operand: operand}
			case "~":
				return &Unary{Token: token, Op: UNOP_BITNOT, Operand: operand}
			case "!":
				return &Unary{Token: token, Op: UNOP_NOT, Operand: operand}
			case "&":
				return &AddrOf{Token: token, Operand: operand}
			case "&&":
				inner := &AddrOf{Token: p.span(t.start+1, "&"), Operand: operand}
				return &AddrOf{Token: token, Operand: inner}
			case "*":
				return &Deref{Token: token, Operand: operand}
			case "$":
				return &ViewOf{Token: token, Operand: operand}
			case "^":
				return &NoView{Token: token, Operand: operand}
			}
			return &Get{Token: token, Operand: operand}
		}
	}
	if n := p.peekAt(1); t.kind == tNAME && t.text == "inline" && n.kind == tNAME {
		return p.inlineCall()
	}
	if n := p.peekAt(1); t.kind == tNAME && t.text == "not" && (n.kind == tNAME || n.kind == tINT || n.kind == tOP && strings.Contains("( @ * & !", n.text)) {
		p.fail(t, 201, "not is written ! [syntax-to-ast]")
	}
	e, named := p.primary()
	return p.postfix(e, named)
}

// args reads the arguments of a call, from its '(' to its ')'.
func (p *parser) args() []AstExpr {
	p.next()
	var args []AstExpr
	for !p.isOp(")") {
		args = append(args, p.expr())
		if !p.isOp(")") {
			p.expectOp(",", "between arguments")
		}
	}
	p.next()
	return args
}

// inlineCall reads inline f(args): a call of a function by its path, to be expanded
// (SPEC-attribute-inline). inline is a word like any other unless a name follows it.
func (p *parser) inlineCall() AstExpr {
	t := p.next()
	callee, _ := p.primary()
	if !p.isOp("(") {
		p.fail(p.peek(), 201, "inline is written before a call of a function, as in inline f(x) [SPEC-attribute-inline]")
	}
	call := &Call{Callee: callee, Args: p.args(), Inline: true}
	call.Token = p.span(t.start, "(")
	return p.postfix(call, false)
}

// postfix reads calls, indexes, fields and, after a bare name, a record literal. The names
// after one base form one Field: a.b.c is Field(a, b.c); (a.b).c is two.
func (p *parser) postfix(e AstExpr, named bool) AstExpr {
	start := e.ExprToken().Offset
	var field *Field // the Field the last postfix made
	for {
		t := p.peek()
		if t.kind != tOP {
			return e
		}
		switch t.text {
		case "(":
			e, field = &Call{Callee: e, Args: p.args()}, nil
			e.(*Call).Token = p.span(start, "(")
		case "[":
			p.next()
			index := p.expr()
			p.expectOp("]", "after the index")
			e, field = &Index{Token: p.span(start, "["), Base: e, Index: index}, nil
		case ".":
			p.next()
			t := p.peek()
			if t.kind == tINT && (t.text == "0" || t.text[0] != '0') {
				// an element of a tuple: e.0 (SPEC-types-tuples)
			} else if t.kind == tINT {
				p.fail(t, 201, "an element index is written without leading zeros, as in t.0 or t.10 [SPEC-types-tuples]")
			} else if t.kind != tNAME || !isIdentifier(t.text) || literalWords[t.text] {
				p.fail(t, 201, "a field path is name.field.field [SPEC-aggregate-fields]")
			}
			name := p.token(p.next())
			if field != nil && e == AstExpr(field) {
				field.Path = append(field.Path, name)
				field.Token = p.span(start, ".")
			} else {
				field = &Field{Token: p.span(start, "."), Base: e, Path: []*Token{name}}
				e = field
			}
		case "{":
			if !named {
				return e
			}
			name := e.(*Name)
			p.next()
			record := &RecordLit{Type: &Named{Token: name.Token}, Inits: p.inits()}
			record.Token = p.span(start, "{")
			e, field = record, nil
		default:
			return e
		}
		named = false
	}
}

// inits reads the fields of a record literal up to its '}': name: value, ...
func (p *parser) inits() []*FieldInit {
	var result []*FieldInit
	for !p.isOp("}") {
		n := p.name("field")
		p.expectOp(":", "after the field name, as in T{x: 1}")
		result = append(result, &FieldInit{Name: n, Value: p.expr()})
		if !p.isOp("}") {
			p.expectOp(",", "between fields")
		}
	}
	p.next()
	return result
}

// formArgs reads the ( ... ) of a form word: types where types stand, expressions elsewhere.
func (p *parser) formArgs(word ptok, types int, min, max int) ([]AstType, []AstExpr) {
	p.expectOp("(", "after "+word.text)
	var ts []AstType
	var es []AstExpr
	for n := 0; !p.isOp(")"); n++ {
		if n >= max {
			p.fail(p.peek(), 502, word.text+" has too many operands [syntax-to-ast]")
		}
		if n < types {
			ts = append(ts, p.typ())
		} else {
			es = append(es, p.expr())
		}
		if !p.isOp(")") {
			p.expectOp(",", "between the operands of "+word.text)
		}
	}
	p.next()
	if len(ts)+len(es) < min {
		p.fail(word, 502, word.text+" has too few operands [syntax-to-ast]")
	}
	return ts, es
}

// primary reads a literal, a name, a form or a parenthesized expression; named reports a bare
// name, which a record literal T{...} may follow.
func (p *parser) primary() (AstExpr, bool) {
	t := p.peek()
	switch t.kind {
	case tINT, tCHAR:
		return &Lit{Token: p.token(p.next()), Kind: LIT_INT}, false
	case tFLOAT:
		return &Lit{Token: p.token(p.next()), Kind: LIT_FLOAT}, false
	case tSTRING:
		return &Lit{Token: p.token(p.next()), Kind: LIT_STR}, false
	case tOP:
		switch t.text {
		case "(":
			p.next()
			e := p.expr()
			if !p.isOp(",") {
				p.expectOp(")", "to close the '(' at "+linecol(p.source.Data, t.start))
				return e, false
			}
			tuple := &TupleLit{Elems: []AstExpr{e}}
			for p.isOp(",") {
				p.next()
				tuple.Elems = append(tuple.Elems, p.expr())
			}
			p.expectOp(")", "to close the '(' at "+linecol(p.source.Data, t.start))
			tuple.Token = p.span(t.start, "(")
			return tuple, false
		case "[":
			p.next()
			p.expectOp("]", "in a slice literal, as in []T{a, b}")
			elem := p.typ()
			p.expectOp("{", "after the element type, as in []T{a, b}")
			if p.peek().kind == tNAME && p.peekAt(1).kind == tOP && p.peekAt(1).text == ":" {
				// []T{len: n, data: p} gives a slice's fields: a record literal of the slice type.
				record := &RecordLit{Type: &Slice{Token: p.span(t.start, "[]"), Elem: elem}, Inits: p.inits()}
				record.Token = p.span(t.start, "{")
				return record, false
			}
			result := &SliceLit{Elem: elem}
			for !p.isOp("}") {
				result.Elems = append(result.Elems, p.expr())
				if !p.isOp("}") {
					p.expectOp(",", "between elements")
				}
			}
			p.next()
			result.Token = p.span(t.start, "[]")
			return result, false
		}
	case tNAME:
		kinds := map[string]int{"true": LIT_TRUE, "false": LIT_FALSE, "null": LIT_NULL, "nan": LIT_NAN, "inf": LIT_INF}
		if kind, ok := kinds[t.text]; ok {
			return &Lit{Token: p.token(p.next()), Kind: kind}, false
		}
		if !(p.peekAt(1).kind == tOP && p.peekAt(1).text == "(") {
			return &Name{Token: p.ref("value")}, true
		}
		switch t.text {
		case "offset", "subslice":
			p.next()
			n := map[string]int{"offset": 2, "subslice": 3}[t.text]
			_, es := p.formArgs(t, 0, n, n)
			if t.text == "offset" {
				return &Offset{Token: p.span(t.start, t.text), Pointer: es[0], Count: es[1]}, false
			}
			return &Subslice{Token: p.span(t.start, t.text), Base: es[0], Start: es[1], End: es[2]}, false
		case "ptrcast":
			p.next()
			ts, es := p.formArgs(t, 1, 2, 2)
			return &PtrCast{Token: p.span(t.start, t.text), Target: ts[0], Operand: es[0]}, false
		case "sizeof", "alignof", "zero":
			p.next()
			ts, _ := p.formArgs(t, 1, 1, 1)
			token := p.span(t.start, t.text)
			switch t.text {
			case "sizeof":
				return &SizeOf{Token: token, Type: ts[0]}, false
			case "alignof":
				return &AlignOf{Token: token, Type: ts[0]}, false
			}
			return &Zero{Token: token, Type: ts[0]}, false
		case "cvt":
			p.next()
			p.expectOp("(", "after cvt")
			result := &Cvt{Target: p.typ()}
			p.expectOp(",", "after the target type of cvt")
			result.Operand = p.expr()
			if p.isOp(",") {
				p.next()
				mode := p.peek()
				modes := map[string]int{"rne": 1, "rtz": 2, "rdn": 3, "rup": 4}
				if mode.kind != tNAME || modes[mode.text] == 0 {
					p.fail(mode, 401, "unknown rounding mode [SPEC-float-conversions]")
				}
				p.next()
				result.Rounding = modes[mode.text]
			}
			p.expectOp(")", "to close cvt(T, e[, rounding])")
			result.Token = p.span(t.start, "cvt")
			return result, false
		}
		return &Name{Token: p.ref("value")}, true
	}
	p.fail(t, 401, "expected an expression, found "+describe(t)+" [SPEC-source-statements]")
	return nil, false
}
