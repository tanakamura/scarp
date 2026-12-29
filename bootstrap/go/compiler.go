// The CLI (docs/user_guide/building.md): option parsing, the compile pipeline, the source snapshot
// check, diagnostic rendering and atomic publication of the output.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"scarpc/backend"
	"scarpc/base"
	"scarpc/check"
	"scarpc/syntax"
	"strings"
	"unicode/utf8"
)

// namedError is an error printed by its name.
type namedError string

func (e namedError) Error() string { return string(e) }

var (
	errMissingOutput      = namedError("MissingOutput")
	errMissingValue       = namedError("MissingValue")
	errUnexpectedArgument = namedError("UnexpectedArgument")
	errUnknownOption      = namedError("UnknownOption")
	errMissingEntry       = namedError("MissingEntry")
	errSourceChanged      = namedError("SourceChanged")
	errOutputAliasesInput = namedError("OutputAliasesInput")
	errFileWrite          = namedError("FileWrite")
	errFileOpen           = namedError("FileOpen")
)

// options of a compile: scarpc [check] ENTRY [-S] [-o OUT] [--diagnostic-format=plain|json] [--verify-debug].
type options struct {
	check       bool
	assembly    bool
	plain       bool
	verifyDebug bool
	entry       string
	output      string
}

// ignoredOptions are scarpc v1's options for its threads and its cache, each with its value or not. The
// seed has neither, and takes them so that one test command runs either compiler.
var ignoredOptions = map[string]bool{"--jobs": true, "--cache-dir": true, "--no-cache": false}

func parseOptions(args []string) (options, error) {
	o := options{verifyDebug: os.Getenv("SCARPC_VERIFY_DEBUG") == "1"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		takesValue, ignored := ignoredOptions[arg]
		switch {
		case arg == "check" && i == 0:
			o.check = true
		case arg == "-S":
			o.assembly = true
		case arg == "--diagnostic-format=plain":
			o.plain = true
		case arg == "--diagnostic-format=json":
			o.plain = false
		case arg == "--verify-debug":
			o.verifyDebug = true
		case arg == "-o" || ignored:
			if arg == "-o" || takesValue {
				i++
				if i >= len(args) {
					return o, errMissingValue
				}
				if arg == "-o" {
					o.output = args[i]
				}
			}
		case arg != "" && arg[0] != '-':
			if o.entry != "" {
				return o, errUnexpectedArgument // one entry file names the program (SPEC-module-composition)
			}
			o.entry = arg
		default:
			return o, errUnknownOption
		}
	}
	if o.entry == "" {
		return o, errMissingEntry
	}
	return o, nil
}

// run dispatches the commands: fmt, the questions (refs, stmt, debug), and check or compile.
func run(args []string) (int, error) {
	if len(args) >= 1 {
		switch args[0] {
		case "fmt":
			return formatSources(args[1:])
		case "refs", "stmt", "debug":
			return questionCommand(args[0], args[1:])
		}
	}
	o, err := parseOptions(args)
	if err != nil {
		return 0, err
	}
	program, err := check.Vcontext()
	if err != nil {
		return 0, err
	}
	// The entry and the files its modules name, in the order the directives name them.
	if err := check.VloadProgram(program, o.entry, check.FileLoader(program)); err != nil && err != base.ErrDiagnostic {
		return 0, err
	}
	if err := check.VprogramResolve(program); err != nil && err != base.ErrDiagnostic {
		return 0, err
	}
	if err := check.VcheckProgram(program); err != nil && err != base.ErrDiagnostic {
		return 0, err
	}
	if err := verifySourceSnapshot(program); err != nil {
		return 0, err
	}
	source := program.Sources[0] // the entry holds diagnostics without a position
	if len(program.Diagnostics) != 0 {
		writeDiagnostics(program, source, o.plain)
		return 1, nil
	}
	if o.check {
		if !o.plain {
			writeAll(os.Stderr, "{\"version\":1,\"diagnostics\":[]}\n")
		}
		return 0, nil
	}
	if o.output == "" {
		return 0, errMissingOutput
	}
	if err := ensureNotInputAlias(program, o.output); err != nil {
		return 0, err
	}
	var bytes string
	if o.assembly {
		bytes, err = backend.Codegen(program, o.verifyDebug)
	} else {
		var object []byte
		object, err = backend.CodegenObject(program, o.verifyDebug)
		bytes = string(object)
	}
	if err != nil {
		return 0, err
	}
	// The sources must still be the text the output was made from when it is published.
	if err := writeOutput(o.output, bytes, func() error { return verifySourceSnapshot(program) }); err != nil {
		return 0, err
	}
	return 0, nil
}

// writeAll writes a whole string.
func writeAll(file *os.File, bytes string) {
	if len(bytes) != 0 {
		_, _ = io.WriteString(file, bytes)
	}
}

// writeOutput writes a temporary file beside path and renames it into place. check runs after the
// bytes are written and before the rename; a failed check keeps the previous output.
func writeOutput(path string, bytes string, check func() error) error {
	if dir := filepath.Dir(path); dir != "." {
		_ = os.MkdirAll(dir, 0o777)
	}
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".scarpc-")
	if err != nil {
		return errFileOpen
	}
	template := file.Name()
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(template)
		}
	}()
	if _, err := io.WriteString(file, bytes); err != nil {
		return errFileWrite
	}
	if err := file.Close(); err != nil {
		return errFileWrite
	}
	if err := check(); err != nil {
		return err
	}
	if err := os.Rename(template, path); err != nil {
		return errFileWrite
	}
	keep = true
	return nil
}

// ensureNotInputAlias refuses an output that is one of the program's sources.
func ensureNotInputAlias(program *check.VProgram, output string) error {
	canonical, err := filepath.EvalSymlinks(output)
	if err != nil {
		return nil
	}
	if abs, err := filepath.Abs(canonical); err == nil {
		canonical = abs
	}
	for _, source := range program.Sources {
		if canonical == source.Canonical {
			return errOutputAliasesInput
		}
	}
	return nil
}

// verifySourceSnapshot checks that every source is still the text the program was built from.
func verifySourceSnapshot(program *check.VProgram) error {
	for _, source := range program.Sources {
		current, err := base.ReadFile(source.Path)
		if err != nil || current != source.Data {
			return errSourceChanged
		}
	}
	return nil
}

// writeDiagnostics writes the diagnostics to stderr: JSON, or one plain line each with its context.
func writeDiagnostics(program *check.VProgram, source *syntax.VSource, plain bool) {
	if !plain {
		writeAll(os.Stderr, diagnosticsJSON(program, source)+"\n")
		return
	}
	for _, diagnostic := range program.Diagnostics {
		code := fmt.Sprintf("E%04d", diagnostic.Code)
		expected := strings.TrimRight(diagnostic.Expected, "\x00")
		actual := strings.TrimRight(diagnostic.Actual, "\x00")
		path, _, _, line, column := diagnosticLocation(diagnostic, source)
		rendered := fmt.Sprintf("%s:%d:%d: error %s: %s\n", path, line, column, code, diagnostic.Message)
		if expected != "" {
			rendered = fmt.Sprintf("%s:%d:%d: error %s: %s; expected %s, actual %s\n", path, line, column, code, diagnostic.Message, expected, actual)
		}
		writeAll(os.Stderr, rendered+diagnosticContext(diagnostic))
	}
}

// diagnosticLocation returns the file, byte span and 1-based line and column
// of a diagnostic. A diagnostic without a token sits at the start of source.
// Positions are counted in the file that owns the token, so fragments
// number their lines from their own first byte.
func diagnosticLocation(diagnostic syntax.Diagnostic, source *syntax.VSource) (file string, start, end, line, column int) {
	token := diagnostic.Token
	if token == nil {
		return source.Path, 0, 0, 1, 1
	}
	line, column = sourcePosition(token.Source.Data, token.Offset)
	return token.Source.Path, token.Offset, token.End, line, column
}

// diagnosticContext is the source around a diagnostic: the two lines before its line, its line, and a
// caret under its column, each line numbered. A diagnostic without a position has none.
func diagnosticContext(diagnostic syntax.Diagnostic) string {
	token := diagnostic.Token
	if token == nil || token.Source == nil {
		return ""
	}
	data := token.Source.Data
	line, column := sourcePosition(data, token.Offset)
	lines := strings.Split(data, "\n")
	var b strings.Builder
	for n := max(1, line-2); n <= line && n <= len(lines); n++ {
		fmt.Fprintf(&b, "%6d | %s\n", n, lines[n-1])
	}
	if line <= len(lines) {
		// The caret keeps the line's tabs so that it stands under the column.
		lead := []byte(lines[line-1][:min(column-1, len(lines[line-1]))])
		for i, c := range lead {
			if c != '\t' {
				lead[i] = ' '
			}
		}
		fmt.Fprintf(&b, "%6s | %s^\n", "", lead)
	}
	return b.String()
}

// sourcePosition is the diagnostic position format: LF ends a line,
// CR and tab are ordinary bytes, and the column counts UTF-8 bytes from the
// start of the line. Both numbers are 1-based.
func sourcePosition(data string, offset int) (line, column int) {
	before := data[:offset]
	lineStart := strings.LastIndexByte(before, '\n') + 1
	return strings.Count(before, "\n") + 1, offset - lineStart + 1
}

// diagnosticsJSON renders the diagnostics as {"version":1,"diagnostics":[...]}.
func diagnosticsJSON(program *check.VProgram, source *syntax.VSource) string {
	var b strings.Builder
	b.WriteString("{\"version\":1,\"diagnostics\":[")
	for index, diagnostic := range program.Diagnostics {
		if index > 0 {
			b.WriteString(",")
		}
		file, start, end, line, column := diagnosticLocation(diagnostic, source)
		b.WriteString("{\"severity\":\"error\",\"code\":")
		jsonString(&b, fmt.Sprintf("E%04d", diagnostic.Code))
		b.WriteString(",\"message\":")
		jsonString(&b, diagnostic.Message)
		b.WriteString(",\"file\":")
		jsonString(&b, file)
		fmt.Fprintf(&b, ",\"start\":%d,\"end\":%d,\"offset\":%d,\"line\":%d,\"column\":%d", start, end, start, line, column)
		b.WriteString(",\"expected\":")
		jsonString(&b, strings.TrimRight(diagnostic.Expected, "\x00"))
		b.WriteString(",\"actual\":")
		jsonString(&b, strings.TrimRight(diagnostic.Actual, "\x00"))
		b.WriteString(",\"context\":")
		jsonString(&b, diagnosticContext(diagnostic))
		b.WriteString(",\"symbol\":")
		if diagnostic.Code == 204 && diagnostic.Token != nil {
			jsonString(&b, diagnostic.Token.Data)
		} else {
			b.WriteString("null")
		}
		b.WriteString("}")
	}
	b.WriteString("]}")
	return b.String()
}

// jsonString writes a JSON string literal.
func jsonString(b *strings.Builder, text string) {
	b.WriteByte('"')
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch c {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '\n':
			b.WriteString("\\n")
		case '\r':
			b.WriteString("\\r")
		case '\t':
			b.WriteString("\\t")
		case '\b':
			b.WriteString("\\b")
		case '\f':
			b.WriteString("\\f")
		default:
			if c < 0x20 {
				fmt.Fprintf(b, "\\u%04x", c)
			} else if r, width := utf8.DecodeRuneInString(text[i:]); r == utf8.RuneError && width == 1 {
				// A source may hold anything; JSON only UTF-8.
				b.WriteString("\\ufffd")
			} else if width > 1 {
				b.WriteString(text[i : i+width])
				i += width - 1
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
}

// mainEntry: run, then report errors as names with exit 2.
func mainEntry(args []string) int {
	result, err := run(args)
	if err != nil {
		writeAll(os.Stderr, fmt.Sprintf("scarpc: %s\n", err.Error()))
		return 2
	}
	return result
}

// formatSources prints each source in the canonical layout.
func formatSources(paths []string) (int, error) {
	program, err := check.Vcontext()
	if err != nil {
		return 0, err
	}
	for _, path := range paths {
		data, err := base.ReadFile(path)
		if err != nil {
			return 0, err
		}
		source := &syntax.VSource{Path: path, Canonical: absolute(path), Data: data}
		text, err := check.Format(program, source)
		if err != nil && err != base.ErrDiagnostic {
			return 0, err
		}
		if len(program.Diagnostics) != 0 {
			writeAll(os.Stderr, diagnosticsJSON(program, source)+"\n")
			return 1, nil
		}
		writeAll(os.Stdout, text)
	}
	return 0, nil
}

func absolute(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
