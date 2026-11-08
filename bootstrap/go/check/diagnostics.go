// Diagnostic text: type names and mismatch reports.
// Type spelling for diagnostics and expected/actual diagnostic constructors.
package check

import (
	"scarpc/base"
	"scarpc/syntax"
)

// vd_type: append the spelling of ty.
func vd_type(output []byte, ty *Type) []byte {
	if ty == nil {
		return append(output, "<unknown>"...)
	}
	kind := ty.Kind
	if kind == TYPE_NAT {
		return append(output, "NaT"...)
	}
	if kind <= TYPE_F64 {
		if kind == TYPE_VOID {
			return append(output, "void"...)
		}
		if kind == TYPE_BOOL {
			return append(output, "bool"...)
		}
		if kind == TYPE_F64 {
			return append(output, "f64"...)
		}
		if kind%2 == 0 {
			output = append(output, 'i')
		} else {
			output = append(output, 'u')
		}
		output = base.AppendNumber(output, 8<<((kind-2)/2))
		return output
	}
	if kind == TYPE_F32 {
		return append(output, "f32"...)
	}
	if kind == TYPE_RECORD || kind == TYPE_FORWARD_RECORD {
		return append(output, ty.Name...)
	}
	if kind == TYPE_FUNCTION {
		output = append(output, "fn("...)
		for parameterIndex, parameter := range ty.Parameters {
			if parameterIndex > 0 {
				output = append(output, ',')
			}
			output = vd_type(output, parameter)
		}
		if ty.Attributes&syntax.ATTR_VARIADIC != 0 {
			if len(ty.Parameters) > 0 {
				output = append(output, ',')
			}
			output = append(output, "..."...)
		}
		output = append(output, ")>"...)
		output = vd_type(output, ty.Result)
		if ty.Attributes&^syntax.ATTR_VARIADIC == 1 {
			output = append(output, " [noreturn]"...)
		}
		if ty.Attributes&^syntax.ATTR_VARIADIC == 2 {
			output = append(output, " [returns_twice]"...)
		}
		return output
	}
	if kind == TYPE_PTR {
		output = append(output, '*')
	}
	if kind == TYPE_SLICE {
		output = append(output, "slice "...)
	}
	if kind == TYPE_CONST {
		output = append(output, "const "...)
	}
	if kind == TYPE_VIEW {
		output = append(output, '^')
	}
	if kind == TYPE_STORAGE {
		output = append(output, "storage "...)
	}
	if kind == TYPE_ARRAY {
		output = append(output, '[')
	}
	output = vd_type(output, ty.Target)
	if kind == TYPE_ARRAY {
		output = append(output, ';')
		output = base.AppendNumber(output, ty.FieldCount)
		output = append(output, ']')
	}
	return output
}

// vd_type_name (NUL-terminated).
func VdTypeName(ty *Type) string {
	output := vd_type(nil, ty)
	output = append(output, 0)
	return string(output)
}

func vd_mismatch(context *VProgram, token *syntax.Token, expected, actual *Type) error {
	context.DiagnosticExpected = VdTypeName(expected)
	context.DiagnosticActual = VdTypeName(actual)
	return vf_fail(context, token, 501, "expression type mismatch [SPEC-values-results, SPEC-types-const]")
}

func vd_mismatch_literal(context *VProgram, token *syntax.Token, expected *Type, actual string) error {
	context.DiagnosticExpected = VdTypeName(expected)
	context.DiagnosticActual = actual
	return vf_fail(context, token, 501, "expression type mismatch [SPEC-values-literals]")
}

// vd_constraint spec is the
// bracketed SPEC reference appended to the message.
func vd_constraint(context *VProgram, token *syntax.Token, expected string, actual *Type, spec string) error {
	context.DiagnosticExpected = expected
	context.DiagnosticActual = VdTypeName(actual)
	return vf_fail(context, token, 501, "expression type mismatch ["+spec+"]")
}

func vd_literal_context(context *VProgram, token *syntax.Token, ty *Type) {
	context.DiagnosticExpected = VdTypeName(ty)
	actual := "integer literal"
	if token.Kind == syntax.TOKEN_FLOAT {
		actual = "floating literal"
	}
	if token.Kind == syntax.TOKEN_IDENTIFIER {
		if token.Data == "null" {
			actual = "null literal"
		} else {
			actual = "^bool"
		}
	}
	context.DiagnosticActual = actual
}

// width (byte width per primitive kind).
func Width(k int) int {
	switch k {
	case TYPE_VOID:
		return 0
	case TYPE_BOOL, TYPE_I8, TYPE_U8:
		return 1
	case TYPE_I16, TYPE_U16:
		return 2
	case TYPE_I32, TYPE_U32, TYPE_F32:
		return 4
	}
	return 8
}

func Signedp(k int) bool {
	return k >= TYPE_I8 && k <= TYPE_I64 && k%2 == 0
}

// vf_fail: record a diagnostic then abort.
func vf_fail(context *VProgram, token *syntax.Token, code int, message string) error {
	vd_add(context, token, code, message)
	return base.ErrDiagnostic
}

// vd_add: append and consume expected/actual.
func vd_add(context *VProgram, token *syntax.Token, code int, message string) {
	context.Add(token, code, message)
}

// vd_abort: abort without adding a diagnostic.
func vd_abort(context *VProgram) error {
	return base.ErrDiagnostic
}
