// Types: resolution, equality, assignability, layout, literals and node construction.
// Type resolution, nominal types, layout, literal conversion, visibility,
// linkage checks, and the program-level resolve pass.
package check

import (
	"math"
	"math/big"
	"scarpc/base"
	"scarpc/syntax"
	"strconv"
)

func vlocal_new(name string, ty *Type, token *syntax.Token, slot int) *VLocal {
	local := new(VLocal)
	local.Name = name
	local.Typ = ty
	local.Token = token
	local.Slot = slot
	local.Active = 1
	return local
}

func vcfgvertex_new(kind int) *VCFGVertex {
	vertex := new(VCFGVertex)
	vertex.Kind = kind
	return vertex
}

func vfunction_new(name string, owner *VModule, token *syntax.Token) *VFunction {
	function := new(VFunction)
	function.Name = name
	function.Owner = owner
	function.Token = token
	function.FrameAlignment = 16
	return function
}

// vfield_find (compares field.name.len).
func vfield_find(fields []*VField, name string) *VField {
	for _, field := range fields {
		if field.Name == name {
			return field
		}
	}
	return nil
}

// vparameter_find (token bytes).
func vparameter_find(parameters []*VParameter, name string) *VParameter {
	for _, parameter := range parameters {
		if parameter.Name == name {
			return parameter
		}
	}
	return nil
}

func vconstant_find(constants []*VConstant, name string) *VConstant {
	for _, constant := range constants {
		if constant.Name == name {
			return constant
		}
	}
	return nil
}

func vglobal_find(externalValues []*VGlobal, name string) *VGlobal {
	for _, externalValue := range externalValues {
		if externalValue.Name == name {
			return externalValue
		}
	}
	return nil
}

func vnamed_value_find(owner *VModule, name string) *VNamedValue {
	constant := vconstant_find(owner.ConstantValues, name)
	if constant != nil {
		ref := new(VNamedValue)
		ref.Kind = VDECL_CONSTANT
		ref.Constant = constant
		ref.Global = nil
		return ref
	}
	externalValue := vglobal_find(owner.Globals, name)
	if externalValue != nil {
		ref := new(VNamedValue)
		ref.Kind = VDECL_GLOBAL
		ref.Constant = nil
		ref.Global = externalValue
		return ref
	}
	return nil
}

func vtype_new(kind int, name string, owner *VModule, token *syntax.Token) *Type {
	ty := new(Type)
	ty.Kind = kind
	ty.Name = name
	ty.Owner = owner
	ty.Token = token
	return ty
}

// SPEC-types-kinds, SPEC-float-literals: primitive identities, including usize/char aliases and f32/f64.
func vprimitive_kind(name string) int {
	if kind, ok := primitiveKinds[name]; ok {
		return kind
	}
	return 256
}

// primitiveKinds are the kinds of the primitive types by name: usize, isize and char are u64, i64 and u8.
var primitiveKinds = map[string]int{
	"void": TYPE_VOID, "bool": TYPE_BOOL, "i8": TYPE_I8, "u8": TYPE_U8, "i16": TYPE_I16, "u16": TYPE_U16,
	"i32": TYPE_I32, "u32": TYPE_U32, "i64": TYPE_I64, "u64": TYPE_U64, "usize": TYPE_U64, "isize": TYPE_I64,
	"char": TYPE_U8, "f64": TYPE_F64, "f32": TYPE_F32,
}

// vaggregate reports a type copied by memory rather than through a register.
func Vaggregate(ty *Type) bool {
	return ty.Kind == TYPE_RECORD || ty.Kind == TYPE_ARRAY || ty.Kind == TYPE_SLICE
}

func vfloat_type(kind int) bool {
	return kind == TYPE_F64 || kind == TYPE_F32
}

func vnumeric_type(kind int) bool {
	return (kind >= TYPE_I8 && kind <= TYPE_U64) || vfloat_type(kind)
}

// vplain (strip outer const).
func vplain(ty *Type) *Type {
	if ty.Kind == TYPE_CONST {
		return ty.Target
	}
	return ty
}

func vqualify(owner *VModule, ty *Type, token *syntax.Token) *Type {
	if ty.Kind == TYPE_CONST {
		return ty
	}
	qualified := vtype_new(TYPE_CONST, "", owner, token)
	qualified.Target = ty
	return qualified
}

func vconstant_new(name string, owner *VModule, typeRef *Type, initializer *syntax.Token, token *syntax.Token) *VConstant {
	constant := new(VConstant)
	constant.Name = name
	constant.Owner = owner
	constant.TypeRef = typeRef
	constant.Initializer = initializer
	constant.Token = token
	return constant
}

func vglobal_new(name string, owner *VModule, typeRef *Type, token *syntax.Token, symbol string) *VGlobal {
	ext := new(VGlobal)
	ext.Name = name
	ext.Owner = owner
	ext.TypeRef = typeRef
	ext.Token = token
	ext.Symbol = symbol
	return ext
}

func vnamed_value_type(value *VNamedValue) *Type {
	if value.Kind == VDECL_CONSTANT {
		return value.Constant.Typ
	}
	return value.Global.Typ
}

func vfield_new(name string, typeRef *Type, token *syntax.Token) *VField {
	field := new(VField)
	field.Name = name
	field.TypeRef = typeRef
	field.Token = token
	return field
}

func vparameter_new(name string, typeRef *Type, token *syntax.Token) *VParameter {
	parameter := new(VParameter)
	parameter.Name = name
	parameter.TypeRef = typeRef
	parameter.Token = token
	return parameter
}

func vword(value string, word string) bool {
	return value == word
}

func vprim(context *VProgram, kind int) *Type {
	return context.Primitives[kind]
}

// SPEC-types-kinds, SPEC-types-records, SPEC-types-const: transparent aliases, valid targets and normalized const.
func vresolve_type(context *VProgram, ty *Type) (*Type, error) {
	if ty.Kind == TYPE_NAT {
		if err := vd_abort(context); err != nil {
			return nil, err
		}
	}
	kind := ty.Kind
	if kind <= TYPE_F64 || kind == TYPE_RECORD || kind == TYPE_FORWARD_RECORD {
		return ty, nil
	}
	if ty.ResolveState == 2 {
		return ty.Canonical, nil
	}
	if ty.ResolveState == 1 {
		return nil, vf_fail(context, ty.Token, 205, "cyclic transparent type alias [SPEC-types-records]")
	}
	ty.ResolveState = 1
	if kind == TYPE_NAMED {
		primitive := vprimitive_kind(ty.Name)
		var named *Type
		if ty.Target != nil {
			named = ty.Target // a tuple: the generic record of its element count
		} else if primitive != 256 {
			named = vprim(context, primitive)
		} else {
			var err error
			named, err = vlookup_type(context, ty.Owner, ty.Name, ty.Token)
			if err != nil {
				return nil, err
			}
		}
		resolved, err := vresolve_type(context, named)
		if err != nil {
			return nil, err
		}
		if !(ty.Bare && len(ty.TypeArgs) == 0) {
			if resolved, err = vapply_type_args(context, ty, resolved); err != nil {
				return nil, err
			}
		}
		ty.Canonical = resolved
		ty.ResolveState = 2
		return ty.Canonical, nil
	}
	if kind == TYPE_ALIAS {
		resolved, err := vresolve_type(context, ty.Target)
		if err != nil {
			return nil, err
		}
		ty.Canonical = resolved
		ty.ResolveState = 2
		return ty.Canonical, nil
	}
	if kind == TYPE_PTR || kind == TYPE_ARRAY || kind == TYPE_VIEW || kind == TYPE_STORAGE || kind == TYPE_SLICE || kind == TYPE_CONST {
		target, err := vresolve_type(context, ty.Target)
		if err != nil {
			return nil, err
		}
		if kind == TYPE_PTR && target.Kind == TYPE_STORAGE {
			return nil, vf_fail(context, ty.Token, 205, "*storage T is invalid [SPEC-types-kinds]")
		}
		if kind == TYPE_VIEW && (target.Kind == TYPE_FUNCTION || target.Kind == TYPE_VOID) {
			return nil, vf_fail(context, ty.Token, 205, "view target must be a data or storage type [SPEC-types-kinds]")
		}
		if kind == TYPE_STORAGE {
			if target.Kind == TYPE_STORAGE || target.Kind == TYPE_VOID {
				return nil, vf_fail(context, ty.Token, 205, "invalid storage target type [SPEC-types-kinds]")
			}
			if target.Kind == TYPE_FUNCTION {
				ty.Target = target
				ty.Canonical = ty
				ty.ResolveState = 2
				return ty, nil
			}
		}
		if kind == TYPE_CONST {
			if target.Kind == TYPE_STORAGE || target.Kind == TYPE_FUNCTION || target.Kind == TYPE_VOID {
				return nil, vf_fail(context, ty.Token, 205, "const requires a data type [SPEC-types-const]")
			}
			if target.Kind == TYPE_CONST {
				ty.Canonical = target
				ty.ResolveState = 2
				return target, nil
			}
		}
		ty.Target = target
	}
	if kind == TYPE_FUNCTION {
		args := ty.Parameters
		var resolved []*Type
		for _, arg := range args {
			parameter, err := vresolve_type(context, arg)
			if err != nil {
				return nil, err
			}
			if err := vlayout(context, parameter, ty.Token); err != nil {
				return nil, err
			}
			resolved = append(resolved, parameter)
		}
		ty.Parameters = resolved
		resultType, err := vresolve_type(context, ty.Result)
		if err != nil {
			return nil, err
		}
		ty.Result = resultType
		if resultType.Kind != TYPE_VOID {
			if err := vlayout(context, resultType, ty.Token); err != nil {
				return nil, err
			}
		}
	}
	ty.Canonical = ty
	ty.ResolveState = 2
	return ty, nil
}

// vapply_type_args gives a generic record the arguments written on a name. SPEC-types-generics.
func vapply_type_args(context *VProgram, named, record *Type) (*Type, error) {
	if record.TypeParams == nil && len(named.TypeArgs) > 0 {
		return nil, vf_fail(context, named.Token, 205, record.Name+" is not generic [SPEC-types-generics]")
	}
	if len(named.TypeArgs) != len(record.TypeParams) {
		return nil, vf_fail(context, named.Token, 205, record.Name+" takes "+string(base.AppendNumber(nil, len(record.TypeParams)))+
			" type arguments [SPEC-types-generics]")
	}
	if record.TypeParams == nil {
		return record, nil
	}
	args := make([]*Type, len(named.TypeArgs))
	for i, arg := range named.TypeArgs {
		resolved, err := vresolve_type(context, arg)
		if err != nil {
			return nil, err
		}
		args[i] = resolved
	}
	return vinstance(record, args), nil
}

// vinstance is the one record of a generic record for these arguments. Its fields are made by
// vlayout, so a record may name itself.
func vinstance(generic *Type, args []*Type) *Type {
next:
	for _, instance := range generic.Instances {
		for i, arg := range args {
			if !vteq(arg, instance.TypeArgs[i]) {
				continue next
			}
		}
		return instance
	}
	name, open, close := []byte(generic.Name), byte('['), byte(']')
	if generic.Tuple {
		name, open, close = nil, '(', ')'
	}
	name = append(name, open)
	for i, arg := range args {
		if i > 0 {
			name = append(name, ", "...)
		}
		name = vd_type(name, arg)
	}
	instance := vtype_new(TYPE_RECORD, string(append(name, close)), generic.Owner, generic.Token)
	instance.Visible = generic.Visible
	instance.Attributes = generic.Attributes
	instance.Generic = generic
	instance.Enum = generic.Enum
	instance.Union = generic.Union
	instance.TypeArgs = args
	generic.Instances = append(generic.Instances, instance)
	return instance
}

// vtuple is the generic record whose instances are the tuples of count elements: fields named 0, 1, ...
// of the type parameters in order. Unlike a generic record of source, its parameters stand by value, so
// each instance has its own layout (SPEC-types-tuples).
func vtuple(context *VProgram, count int) *Type {
	if generic := context.Tuples[count]; generic != nil {
		return generic
	}
	if context.Tuples == nil {
		context.Tuples = map[int]*Type{}
	}
	generic := vtype_new(TYPE_RECORD, "tuple", context.RootModule, nil)
	generic.Visible, generic.Tuple = 1, true
	for i := 0; i < count; i++ {
		param := vtype_new(TYPE_FORWARD_RECORD, "T"+strconv.Itoa(i), context.RootModule, nil)
		param.IsParam, param.Visible = true, 1
		generic.TypeParams = append(generic.TypeParams, param)
		generic.RecordFields = append(generic.RecordFields, vfield_new(strconv.Itoa(i), param, nil))
	}
	context.Tuples[count] = generic
	return generic
}

// vsubst replaces the type parameters of binds in a resolved type.
func vsubst(ty *Type, binds map[*Type]*Type) *Type {
	switch ty.Kind {
	case TYPE_FORWARD_RECORD:
		if bound := binds[ty]; bound != nil {
			return bound
		}
	case TYPE_PTR, TYPE_VIEW, TYPE_STORAGE, TYPE_CONST, TYPE_SLICE, TYPE_ARRAY:
		target := vsubst(ty.Target, binds)
		if target == ty.Target {
			return ty
		}
		if ty.Kind == TYPE_CONST && target.Kind == TYPE_CONST {
			return target
		}
		made := *ty
		made.Target, made.Canonical, made.LayoutState, made.RecordFields = target, &made, 0, nil
		return &made
	case TYPE_FUNCTION:
		made := *ty
		made.Canonical, made.Parameters = &made, nil
		for _, parameter := range ty.Parameters {
			made.Parameters = append(made.Parameters, vsubst(parameter, binds))
		}
		made.Result = vsubst(ty.Result, binds)
		return &made
	case TYPE_RECORD:
		if ty.Generic != nil {
			args := make([]*Type, len(ty.TypeArgs))
			for i, arg := range ty.TypeArgs {
				args[i] = vsubst(arg, binds)
			}
			return vinstance(ty.Generic, args)
		}
	}
	return ty
}

// vunify binds the type parameters of formal, the keys of binds, from the type of an argument or
// of the position of a call. A mismatch binds nothing: the argument is checked afterwards.
func vunify(formal, actual *Type, binds map[*Type]*Type) {
	if bound, found := binds[formal]; found {
		if bound == nil {
			binds[formal] = actual
		}
		return
	}
	if formal.Kind == TYPE_CONST {
		vunify(formal.Target, vplain(actual), binds)
		return
	}
	actual = vplain(actual)
	if formal.Kind != actual.Kind {
		return
	}
	switch formal.Kind {
	case TYPE_PTR, TYPE_VIEW, TYPE_STORAGE, TYPE_SLICE, TYPE_ARRAY:
		vunify(formal.Target, actual.Target, binds)
	case TYPE_RECORD:
		if formal.Generic != nil && formal.Generic == actual.Generic {
			for i, arg := range formal.TypeArgs {
				vunify(arg, actual.TypeArgs[i], binds)
			}
		}
	case TYPE_FUNCTION:
		if len(formal.Parameters) == len(actual.Parameters) {
			for i, parameter := range formal.Parameters {
				vunify(parameter, actual.Parameters[i], binds)
			}
		}
		vunify(formal.Result, actual.Result, binds)
	}
}

// vunbound reports whether ty holds a type parameter that binds has no type for.
func vunbound(ty *Type, binds map[*Type]*Type) bool {
	if bound, found := binds[ty]; found {
		return bound == nil
	}
	switch ty.Kind {
	case TYPE_PTR, TYPE_VIEW, TYPE_STORAGE, TYPE_CONST, TYPE_SLICE, TYPE_ARRAY:
		return vunbound(ty.Target, binds)
	case TYPE_RECORD:
		for _, arg := range ty.TypeArgs {
			if vunbound(arg, binds) {
				return true
			}
		}
	case TYPE_FUNCTION:
		for _, parameter := range ty.Parameters {
			if vunbound(parameter, binds) {
				return true
			}
		}
		return vunbound(ty.Result, binds)
	}
	return false
}

// SPEC-types-kinds, SPEC-module-identity, SPEC-attribute-function-types: nominal records and structural access/function identities.
func vteq(left, right *Type) bool {
	if left == nil || right == nil {
		return false
	}
	if left == right {
		return true
	}
	kind := left.Kind
	if kind != right.Kind {
		return false
	}
	if kind <= TYPE_F64 {
		return true
	}
	if kind == TYPE_PTR {
		return vteq(left.Target, right.Target)
	}
	if kind == TYPE_VIEW || kind == TYPE_STORAGE {
		return vteq(left.Target, right.Target)
	}
	if kind == TYPE_SLICE || kind == TYPE_CONST {
		return vteq(left.Target, right.Target)
	}
	if kind == TYPE_F32 {
		return true
	}
	if kind == TYPE_ARRAY {
		return left.FieldCount == right.FieldCount && vteq(left.Target, right.Target)
	}
	if kind == TYPE_FUNCTION {
		if left.Attributes != right.Attributes {
			return false
		}
		if !vvalue_type_eq(left.Result, right.Result) {
			return false
		}
		a := left.Parameters
		b := right.Parameters
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if !vvalue_type_eq(a[i], b[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func vvalue_type_eq(left, right *Type) bool {
	if left == nil || right == nil {
		return false
	}
	l := vplain(left)
	r := vplain(right)
	if l == nil || r == nil {
		return false
	}
	return vteq(l, r)
}

// SPEC-types-const: observation and immediate-target qualification when copying.
func vvalue_assignable(actual, expected *Type) bool {
	if vvalue_type_eq(actual, expected) {
		return true
	}
	if actual == nil || expected == nil {
		return false
	}
	a := vplain(actual)
	e := vplain(expected)
	if a.Kind != e.Kind {
		return false
	}
	if e.Kind == TYPE_PTR || e.Kind == TYPE_SLICE {
		sourceElement := a.Target
		targetElement := e.Target
		if targetElement.Kind == TYPE_CONST {
			if sourceElement.Kind == TYPE_CONST {
				return false
			}
			return vteq(sourceElement, targetElement.Target)
		}
	}
	if e.Kind == TYPE_VIEW {
		if a.Target.Kind == TYPE_STORAGE && e.Target.Kind == TYPE_STORAGE {
			from := a.Target.Target
			to := e.Target.Target
			return to.Kind == TYPE_CONST && vteq(from, to.Target)
		}
		viewSourceElement := a.Target
		viewTargetElement := e.Target
		if viewTargetElement.Kind == TYPE_CONST {
			if viewSourceElement.Kind == TYPE_CONST {
				return false
			}
			return vteq(viewSourceElement, viewTargetElement.Target)
		}
	}
	return false
}

// SPEC-types-const: whole-value mutation follows fields/array elements, not access targets.
func vwriteable(ty *Type) bool {
	if ty.Kind == TYPE_CONST {
		return false
	}
	if ty.Kind == TYPE_RECORD {
		for _, field := range ty.RecordFields {
			if !vwriteable(field.Typ) {
				return false
			}
		}
	}
	if ty.Kind == TYPE_ARRAY {
		return vwriteable(ty.Target)
	}
	return true
}

// SPEC-values-copy: zero cannot synthesize a view, including nested aggregate views.
func vcontains_view(ty *Type) bool {
	if ty == nil {
		return false
	}
	kind := ty.Kind
	if kind == TYPE_VIEW {
		return true
	}
	if kind == TYPE_CONST || kind == TYPE_ARRAY {
		return vcontains_view(ty.Target)
	}
	if kind == TYPE_RECORD {
		for _, field := range ty.RecordFields {
			if vcontains_view(field.Typ) {
				return true
			}
		}
	}
	return false
}

// vunion_member reports whether every bit pattern of ty is a value of it, as a union field must be:
// integers, floats and pointers, and arrays, records and unions of them (SPEC-types-unions).
func vunion_member(ty *Type) bool {
	switch ty.Kind {
	case TYPE_ALIAS, TYPE_NAMED:
		return ty.Canonical != nil && vunion_member(ty.Canonical)
	case TYPE_PTR, TYPE_F32:
		return true
	case TYPE_ARRAY:
		return vunion_member(ty.Target)
	case TYPE_RECORD:
		if ty.Enum {
			return false
		}
		for _, field := range ty.RecordFields {
			if !vunion_member(field.Typ) {
				return false
			}
		}
		return true
	}
	return ty.Kind <= TYPE_F64 && ty.Kind != TYPE_BOOL
}

// vlayout_align (overflow-checked rounding).
// SPEC-types-layout: alignment rounding must fit usize, including trailing padding.
func vlayout_align(context *VProgram, size, alignment int, token *syntax.Token) (int, error) {
	sum := uint64(size) + uint64(alignment-1)
	if sum < uint64(size) || sum > math.MaxInt64 {
		return 0, vf_fail(context, token, 205, "aligned size exceeds usize [SPEC-types-layout]")
	}
	return int(sum & ^uint64(alignment-1)), nil
}

// SPEC-types-layout, SPEC-types-records, SPEC-aggregate-slices: ordered fields, complete data and finite access representations.
func vlayout(context *VProgram, ty *Type, token *syntax.Token) error {
	kind := ty.Kind
	if ty.IsParam {
		return vf_fail(context, token, 205, "type parameter "+ty.Name+" has no size; keep it behind a pointer [SPEC-types-generics]")
	}
	if kind == TYPE_VOID || kind == TYPE_FORWARD_RECORD {
		return vf_fail(context, token, 205, "operation needs a complete non-void type [SPEC-types-layout]")
	}
	if kind == TYPE_ALIAS {
		aliasTarget, err := vresolve_type(context, ty)
		if err != nil {
			return err
		}
		if aliasTarget.Kind == TYPE_STORAGE {
			return nil
		}
		if err := vlayout(context, aliasTarget, token); err != nil {
			return err
		}
		ty.Size = aliasTarget.Size
		ty.Alignment = aliasTarget.Alignment
		return nil
	}
	if ty.LayoutState == 2 {
		return nil
	}
	if ty.LayoutState == 1 {
		return vf_fail(context, token, 205, "recursive value layout [SPEC-types-records]")
	}
	ty.LayoutState = 1
	if kind == TYPE_STORAGE {
		return vf_fail(context, token, 205, "storage type is not a data type [SPEC-types-layout]")
	}
	if kind == TYPE_FUNCTION {
		return vf_fail(context, token, 205, "function type is not a data type; use *fn for callbacks [SPEC-types-layout]")
	}
	if kind == TYPE_VIEW {
		viewedType := ty.Target
		if viewedType.Kind == TYPE_STORAGE {
			viewTarget := viewedType.Target
			if viewTarget.Kind != TYPE_FUNCTION && viewTarget.Kind != TYPE_FORWARD_RECORD {
				if viewTarget.LayoutState != 1 {
					if err := vlayout(context, viewTarget, token); err != nil {
						return err
					}
				}
			}
		} else {
			if viewedType.LayoutState != 1 && !vinstance_open(viewedType) {
				if err := vlayout(context, viewedType, token); err != nil {
					return err
				}
			}
		}
		ty.Size = 8
		ty.Alignment = 8
	}
	if kind == TYPE_CONST {
		target := ty.Target
		if err := vlayout(context, target, token); err != nil {
			return err
		}
		ty.Size = target.Size
		ty.Alignment = target.Alignment
	}
	if kind == TYPE_SLICE {
		if ty.Target.LayoutState != 1 && !ty.Target.IsParam && !vinstance_open(ty.Target) {
			if err := vlayout(context, ty.Target, token); err != nil {
				return err
			}
		}
		ty.Size = 16
		ty.Alignment = 8
		if len(ty.RecordFields) == 0 {
			length := vfield_new("len", vprim(context, TYPE_U64), token)
			length.Typ = length.TypeRef
			data := vfield_new("data", vpointer(ty.Owner, ty.Target, token), token)
			data.Typ = data.TypeRef
			data.Offset = 8
			ty.RecordFields = []*VField{length, data}
		}
	}
	if kind == TYPE_F32 {
		ty.Size = 4
		ty.Alignment = 4
	}
	if kind <= TYPE_F64 {
		bytes := 8
		if kind < TYPE_F64 {
			bytes = Width(kind)
		}
		ty.Size = bytes
		ty.Alignment = bytes
	}
	if kind == TYPE_PTR {
		ty.Size = 8
		ty.Alignment = 8
	}
	if kind == TYPE_ARRAY {
		element := ty.Target
		if err := vlayout(context, element, token); err != nil {
			return err
		}
		count := ty.ArrayCount
		countValue := uint64(0)
		if count.Kind == syntax.TOKEN_INTEGER {
			v, err := vbits(context, count, vprim(context, TYPE_U64))
			if err != nil {
				return err
			}
			countValue = v
		} else {
			found, err := vlookup_expr(context, ty.Owner, count.Data, count)
			if err != nil {
				return err
			}
			namedValue := found.Value
			if namedValue == nil || namedValue.Kind != VDECL_CONSTANT {
				return vf_fail(context, token, 205, "array count constant must be u64 or a C without a type [SPEC-values-constants]")
			}
			if err := vnamed_value_resolve(context, namedValue); err != nil {
				return err
			}
			constantValue := namedValue.Constant
			if v := constantValue.Literal; constantValue.TypeRef == nil {
				if v.Sign() <= 0 || v.Cmp(bigTwo64) >= 0 {
					return vf_fail(context, token, 205, "invalid or oversized fixed array [SPEC-types-layout]")
				}
				countValue = v.Uint64()
			} else {
				if vplain(constantValue.Typ).Kind != TYPE_U64 {
					return vf_fail(context, token, 205, "array count constant must be u64 or a C without a type [SPEC-values-constants]")
				}
				countValue = constantValue.Bits
			}
		}
		if countValue == 0 || countValue > math.MaxUint64/uint64(element.Size) {
			return vf_fail(context, token, 205, "invalid or oversized fixed array [SPEC-types-layout]")
		}
		ty.FieldCount = int(countValue)
		ty.Size = int(countValue * uint64(element.Size))
		ty.Alignment = element.Alignment
	}
	if kind == TYPE_RECORD {
		if ty.Generic != nil {
			if vinstance_open(ty) {
				return vf_fail(context, token, 205, "recursive value layout [SPEC-types-records]")
			}
			if err := vinstance_fields(context, ty); err != nil {
				return err
			}
		}
		if ty.Enum {
			if err := vlayout_enum(context, ty); err != nil {
				return err
			}
			ty.LayoutState = 2
			return nil
		}
		fields := ty.RecordFields
		size := 0
		alignment := 1
		if len(fields) == 0 {
			return vf_fail(context, token, 599, "empty record definition is invalid [SPEC-types-records]")
		}
		for _, field := range fields {
			fieldType, err := vresolve_type(context, field.TypeRef)
			if err != nil {
				return err
			}
			field.Typ = fieldType
			at := field.Token
			if at == nil {
				at = token // an element of a tuple, written where the tuple is
			}
			if err := vlayout(context, fieldType, at); err != nil {
				return err
			}
			fieldAlignment := fieldType.Alignment
			if fieldAlignment > alignment {
				alignment = fieldAlignment
			}
			if ty.Union {
				if !vunion_member(fieldType) {
					return vf_fail(context, at, 205, "a union field is an integer, a float, a pointer, or an array, record or union of them [SPEC-types-unions]")
				}
				size = max(size, fieldType.Size)
				continue
			}
			size, err = vlayout_align(context, size, fieldAlignment, token)
			if err != nil {
				return err
			}
			field.Offset = size
			if uint64(size)+uint64(fieldType.Size) > math.MaxInt64 {
				return vf_fail(context, token, 205, "record size exceeds usize [SPEC-types-layout]")
			}
			size += fieldType.Size
		}
		requested := ty.Attributes
		if requested != 0 {
			if requested < alignment {
				return vf_fail(context, token, 205, "record align is below a field alignment [SPEC-types-layout]")
			}
			alignment = requested
		}
		aligned, err := vlayout_align(context, size, alignment, token)
		if err != nil {
			return err
		}
		ty.Size = aligned
		ty.Alignment = alignment
	}
	ty.LayoutState = 2
	return nil
}

// vinstance_open reports a value of an instance whose generic record is being laid out. T stays behind
// pointers, so every instance has the same shape: holding one by value in another never ends.
func vinstance_open(ty *Type) bool {
	for ty.Kind == TYPE_CONST || ty.Kind == TYPE_ARRAY {
		ty = ty.Target
	}
	if ty.Kind != TYPE_RECORD || ty.Generic == nil || ty.Generic.Tuple {
		return false
	}
	if ty.Generic.LayoutState == 1 {
		return true
	}
	for _, other := range ty.Generic.Instances {
		if other != ty && other.LayoutState == 1 {
			return true
		}
	}
	return false
}

// vlayout_enum places the tag and, at one offset, the data of every variant (SPEC-types-enums). The
// parts are fields whose names no source can spell, so only match and the checker reach them.
func vlayout_enum(context *VProgram, ty *Type) error {
	size, alignment := 0, 8
	for _, variant := range ty.Variants {
		if variant.TypeRef == nil {
			continue
		}
		payload, err := vresolve_type(context, variant.TypeRef)
		if err != nil {
			return err
		}
		variant.Typ = payload
		if err := vlayout(context, payload, variant.Token); err != nil {
			return err
		}
		size, alignment = max(size, payload.Size), max(alignment, payload.Alignment)
	}
	tag := vfield_new("$tag", vprim(context, TYPE_U64), ty.Token)
	tag.Typ = tag.TypeRef
	ty.RecordFields = []*VField{tag}
	offset := base.AlignTo(8, alignment)
	for _, variant := range ty.Variants {
		if variant.Typ != nil {
			data := vfield_new("$"+variant.Name, variant.Typ, variant.Token)
			data.Typ, data.Offset = variant.Typ, offset
			ty.RecordFields = append(ty.RecordFields, data)
		}
	}
	ty.Size, ty.Alignment = base.AlignTo(offset+size, alignment), alignment
	return nil
}

// vinstance_fields gives an instance the fields of its generic record.
func vinstance_fields(context *VProgram, ty *Type) error {
	binds := map[*Type]*Type{}
	for i, param := range ty.Generic.TypeParams {
		binds[param] = ty.TypeArgs[i]
	}
	for _, generic := range ty.Generic.Variants {
		variant := vfield_new(generic.Name, nil, generic.Token)
		variant.Tag = generic.Tag
		if generic.TypeRef != nil {
			declared, err := vresolve_type(context, generic.TypeRef)
			if err != nil {
				return err
			}
			variant.TypeRef = vsubst(declared, binds)
		}
		ty.Variants = append(ty.Variants, variant)
	}
	for _, field := range ty.Generic.RecordFields {
		declared, err := vresolve_type(context, field.TypeRef)
		if err != nil {
			return err
		}
		ty.RecordFields = append(ty.RecordFields, vfield_new(field.Name, vsubst(declared, binds), field.Token))
	}
	return nil
}

// SPEC-values-literals, SPEC-float-literals: contextual range checks and direct format rounding.
func vbits(context *VProgram, token *syntax.Token, ty *Type) (uint64, error) {
	kind := vplain(ty).Kind
	tokenKind := token.Kind
	value := token.Data
	if tokenKind == 257 {
		if vfloat_type(kind) {
			if vword(value, "nan") {
				if kind == TYPE_F32 {
					return 0x7fc00000, nil
				}
				return 0x7ff8000000000000, nil
			}
			if vword(value, "inf") {
				if kind == TYPE_F32 {
					return 0x7f800000, nil
				}
				return 0x7ff0000000000000, nil
			}
		}
		if kind == TYPE_BOOL && (vword(value, "true") || vword(value, "false")) {
			if vword(value, "true") {
				return 1, nil
			}
			return 0, nil
		}
		if (kind == TYPE_PTR || kind == TYPE_FUNCTION) && vword(value, "null") {
			return 0, nil
		}
		vd_literal_context(context, token, ty)
		return 0, vf_fail(context, token, 507, "literal does not match its type [SPEC-values-literals]")
	}
	if tokenKind == 260 {
		if !vfloat_type(kind) {
			vd_literal_context(context, token, ty)
			return 0, vf_fail(context, token, 501, "float literal requires f32 or f64 [SPEC-float-literals]")
		}
		if kind == TYPE_F32 {
			singleBits, err := base.VfFloat32Bits(value)
			if err != nil {
				return 0, err
			}
			if singleBits&2139095040 == 2139095040 {
				return 0, vf_fail(context, token, 507, "non-finite float literal [SPEC-float-literals]")
			}
			return singleBits, nil
		}
		bits, err := base.VfFloatBits(value)
		if err != nil {
			return 0, err
		}
		if (bits>>52)&2047 == 2047 {
			return 0, vf_fail(context, token, 507, "non-finite float literal [SPEC-float-literals]")
		}
		return bits, nil
	}
	if tokenKind != 256 || kind < TYPE_I8 || kind > TYPE_U64 {
		vd_literal_context(context, token, ty)
		return 0, vf_fail(context, token, 507, "integer literal requires integer type [SPEC-values-literals]")
	}
	pos := 0
	negative := base.Vb(value, 0) == 45
	if negative {
		pos = 1
	}
	radix := uint64(10)
	if base.Vb(value, pos) == 48 && base.Vb(value, pos+1) == 120 {
		radix = 16
		pos += 2
	}
	digits := pos
	magnitude := uint64(0)
	for base.Vb(value, pos) != 0 {
		digit := uint64(base.Hex(base.Vb(value, pos)))
		if digit >= radix || magnitude > (math.MaxUint64-digit)/radix {
			return 0, vf_fail(context, token, 103, "invalid or overflowing integer [SPEC-values-literals]")
		}
		magnitude = magnitude*radix + digit
		pos++
	}
	if digits == pos {
		return 0, vf_fail(context, token, 101, "integer needs digits [SPEC-values-literals]")
	}
	bitsWidth := uint64(Width(kind) * 8)
	if Signedp(kind) {
		limit := uint64(1) << (bitsWidth - 1)
		if (negative && magnitude > limit) || (!negative && magnitude >= limit) {
			return 0, vf_fail(context, token, 507, "signed integer literal out of range [SPEC-values-literals]")
		}
	} else {
		if negative && magnitude != 0 {
			return 0, vf_fail(context, token, 507, "negative unsigned literal [SPEC-values-literals]")
		}
		if bitsWidth < 64 && magnitude >= uint64(1)<<bitsWidth {
			return 0, vf_fail(context, token, 507, "unsigned integer literal out of range [SPEC-values-literals]")
		}
	}
	if negative {
		return -magnitude, nil
	}
	return magnitude, nil
}

// SPEC-values-constants: check scalar constants even when unused.
func vconstant(context *VProgram, constant *VConstant) error {
	if constant.State == 2 {
		return nil
	}
	if constant.State == 1 {
		return vf_fail(context, constant.Token, 205, "recursive constant/type dependency [SPEC-values-constants]")
	}
	if constant.State == 3 {
		context.Silent++ // reported at the constant
		return base.ErrDiagnostic
	}
	if constant.TypeRef == nil {
		return vliteral_constant_value(context, constant)
	}
	constant.State = 1
	ty, err := vresolve_type(context, constant.TypeRef)
	if err != nil {
		return err
	}
	constant.Typ = ty
	if err := vlayout(context, ty, constant.Token); err != nil {
		return err
	}
	bits, err := vbits(context, constant.Initializer, ty)
	if err != nil {
		return err
	}
	constant.Bits = bits
	constant.State = 2
	return nil
}

// SPEC-source-external-data: storable data or address-only opaque storage.
func vglobal_resolve(context *VProgram, externalValue *VGlobal) error {
	ty, err := vresolve_type(context, externalValue.TypeRef)
	if err != nil {
		return err
	}
	externalValue.Typ = ty
	if externalValue.Defined {
		if err := vdata_resolve(context, externalValue); err != nil {
			return err
		}
	} else if ty.Kind != TYPE_FORWARD_RECORD {
		if err := vlayout(context, ty, externalValue.Token); err != nil {
			return err
		}
	}
	if externalValue.Visible != 0 {
		return vpublic_type(context, ty, externalValue.Token, map[*Type]bool{})
	}
	return nil
}

// vdata_resolve checks a V that the program defines: writable storage with a layout, zero or
// a scalar literal. SPEC-symbol-data.
func vdata_resolve(context *VProgram, global *VGlobal) error {
	ty := global.Typ
	switch ty.Kind {
	case TYPE_VOID, TYPE_FORWARD_RECORD, TYPE_FUNCTION, TYPE_VIEW, TYPE_STORAGE:
		return vf_fail(context, global.Token, 501, "V defines storage of a type with a size; this type has none [SPEC-symbol-data]")
	case TYPE_CONST:
		return vf_fail(context, global.Token, 501, "a V that the program defines is writable; a constant is a C [SPEC-symbol-data]")
	}
	if err := vlayout(context, ty, global.Token); err != nil {
		return err
	}
	if global.Init != nil {
		bits, err := vbits(context, global.Init.Token, ty)
		if err != nil {
			return err
		}
		global.Bits = bits
	}
	return nil
}

func vnamed_value_resolve(context *VProgram, value *VNamedValue) error {
	if value.Kind == VDECL_CONSTANT {
		return vconstant(context, value.Constant)
	}
	return vglobal_resolve(context, value.Global)
}

func vpointer(owner *VModule, pointee *Type, token *syntax.Token) *Type {
	ty := vtype_new(TYPE_PTR, "", owner, token)
	ty.Target = pointee
	ty.Canonical = ty
	ty.ResolveState = 2
	ty.Size = 8
	ty.Alignment = 8
	ty.LayoutState = 2
	return ty
}

// vnode_struct: allocate a checked Node and
// register it in the current function's checked_nodes.
func vnode_struct(fc *VCheckContext, kind int, ty *Type, token *syntax.Token) *Node {
	node := new(Node)
	node.Kind = kind
	node.Type = ty
	node.Token = token
	node.Context = fc.Context
	checkedFunction := fc.Function
	if fc.Frame != nil {
		checkedFunction = fc.Frame
	}
	checkedFunction.CheckedNodes = append(checkedFunction.CheckedNodes, node)
	return node
}

func vcheck_function_owner(fc *VCheckContext) *VModule {
	if fc.Function == nil {
		return fc.Module
	}
	return fc.Function.Owner
}

func vcheck_function_result(fc *VCheckContext) *Type {
	return fc.Function.Result
}

// SPEC-module-use, SPEC-module-linkage: resolve aliases and compare program-wide external names.
func VprogramResolve(context *VProgram) error {
	types := context.Types
	functions := context.Functions
	constants := context.Constants
	externalValues := context.Globals
	vresolve_imports(context)
	for _, declared := range types {
		vd_resolve_type_decl(context, declared)
	}
	for _, constant := range constants {
		vd_resolve_constant(context, constant)
	}
	for _, module := range context.Modules {
		for _, constant := range module.ConstantValues {
			if constant.TypeRef == nil {
				vd_resolve_constant(context, constant)
			}
		}
	}
	for _, external := range externalValues {
		vd_resolve_global(context, external)
	}
	for i, function := range functions {
		vd_resolve_function(context, function, i)
	}
	for i, current := range functions {
		if current.Signature.Kind == TYPE_NAT {
			continue
		}
		for ci := VLINK_EXPORT; ci <= VLINK_EXTERN; ci++ {
			cName := ""
			if ci == VLINK_EXPORT {
				cName = current.ExportSymbol
			} else {
				cName = current.ExternSymbol
			}
			if cName != "" {
				for before := 0; before < i; before++ {
					other := functions[before]
					if other.Signature.Kind == TYPE_NAT {
						continue
					}
					for oi := VLINK_EXPORT; oi <= VLINK_EXTERN; oi++ {
						otherName := ""
						if oi == VLINK_EXPORT {
							otherName = other.ExportSymbol
						} else {
							otherName = other.ExternSymbol
						}
						if otherName != "" && cName == otherName {
							if current.Owner == other.Owner || (ci == VLINK_EXPORT && oi == VLINK_EXPORT) {
								return vf_fail(context, current.Token, 207, "duplicate C linkage name [SPEC-module-linkage]")
							}
							if !vteq(current.Signature, other.Signature) {
								return vf_fail(context, current.Token, 501, "conflicting C linkage signatures [SPEC-module-linkage]")
							}
						}
					}
				}
			}
		}
	}
	return vcheck_data_linkage(context)
}

// SPEC-module-linkage: external data retains every const position and target kind.
func vcheck_data_linkage(context *VProgram) error {
	for index, current := range context.Globals {
		if current.Typ.Kind == TYPE_NAT || current.Symbol == "" {
			continue
		}
		for _, other := range context.Globals[:index] {
			if other.Typ.Kind == TYPE_NAT {
				continue
			}
			if current.Symbol != other.Symbol {
				continue
			}
			if current.Owner == other.Owner || (current.Defined && other.Defined) {
				return vf_fail(context, current.Token, 207, "duplicate C linkage name [SPEC-module-linkage]")
			}
			if !vteq(current.Typ, other.Typ) {
				return vf_fail(context, current.Token, 501, "conflicting C data types [SPEC-module-linkage]")
			}
		}
		for _, function := range context.Functions {
			if (function.ExportSymbol != "" && current.Symbol == function.ExportSymbol) ||
				(function.ExternSymbol != "" && current.Symbol == function.ExternSymbol) {
				return vf_fail(context, current.Token, 501, "C linkage target kind mismatch [SPEC-module-linkage]")
			}
		}
	}
	return nil
}

// typeNameOf supplies the name fields that vfindn reads.
func typeNameOf(t *Type) string { return t.Name }

func vd_resolve_type_decl_inner(context *VProgram, declared *Type) error {
	canonical, err := vresolve_type(context, declared)
	if err != nil {
		return err
	}
	if canonical.Kind != TYPE_VOID && canonical.Kind != TYPE_FORWARD_RECORD && canonical.Kind != TYPE_FUNCTION && canonical.Kind != TYPE_STORAGE {
		if err := vlayout(context, canonical, declared.Token); err != nil {
			return err
		}
	}
	if declared.Visible != 0 {
		// A public alias cannot hide a private R; a public R publishes its fields' types.
		if err := vpublic_type(context, canonical, declared.Token, map[*Type]bool{}); err != nil {
			return err
		}
		if canonical.Kind == TYPE_RECORD {
			for _, field := range canonical.RecordFields {
				if err := vpublic_type(context, field.Typ, declared.Token, map[*Type]bool{}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func vd_resolve_function_inner(context *VProgram, function *VFunction, i int) error {
	token := function.Token
	result, err := vresolve_type(context, function.ResultRef)
	if err != nil {
		return err
	}
	function.Result = result
	if result.Kind != TYPE_VOID {
		if err := vlayout(context, result, token); err != nil {
			return err
		}
	}
	ftype := vtype_new(TYPE_FUNCTION, "", function.Owner, token)
	ftype.Attributes = function.Attributes
	var args []*Type
	ftype.Parameters = args
	ftype.Result = result
	for _, parameter := range function.Parameters {
		ptype, err := vresolve_type(context, parameter.TypeRef)
		if err != nil {
			return err
		}
		if err := vlayout(context, ptype, parameter.Token); err != nil {
			return err
		}
		parameter.Typ = ptype
		args = append(args, ptype)
	}
	ftype.Parameters = args
	ftype.Canonical = ftype
	ftype.ResolveState = 2
	ftype.Size = 8
	ftype.Alignment = 8
	ftype.LayoutState = 2
	function.Signature = ftype
	if function.Visible != 0 {
		if err := vpublic_type(context, ftype, token, map[*Type]bool{}); err != nil {
			return err
		}
	}
	if function.ExportSymbol != "" || function.ExternSymbol != "" {
		for _, ty := range append([]*Type{ftype.Result}, ftype.Parameters...) {
			if plain := vplain(ty); plain.Enum {
				if err := vlayout(context, plain, token); err != nil {
					return err
				}
				if len(plain.RecordFields) != 1 {
					return vf_fail(context, token, 205, "an enum with data has no C form [SPEC-types-enums]")
				}
			}
		}
	}
	if function.ExportSymbol != "" {
		if err := vcname(context, function.ExportSymbol, token); err != nil {
			return err
		}
	}
	if function.ExternSymbol != "" {
		if err := vcname(context, function.ExternSymbol, token); err != nil {
			return err
		}
		function.Label = function.ExternSymbol
	}
	if function.ExternSymbol == "" {
		name := ".Lscarp_fn_"
		name = string(base.AppendNumber([]byte(name), i))
		function.Label = name
	}
	return nil
}

func vd_resolve_constant_inner(context *VProgram, item *VConstant) error {
	return vconstant(context, item)
}

func vd_resolve_global_inner(context *VProgram, item *VGlobal) error {
	return vglobal_resolve(context, item)
}

// vd_resolve_type_decl: on a
// recorded diagnostic the declaration becomes an error type.
func vd_resolve_type_decl(context *VProgram, declared *Type) error {
	if err := vd_resolve_type_decl_inner(context, declared); err != nil {
		if err != base.ErrDiagnostic {
			return err
		}
		declared.Kind = TYPE_NAT
		declared.Canonical = declared
		declared.ResolveState = 2
		declared.LayoutState = 2
	}
	return nil
}

func vd_resolve_function(context *VProgram, function *VFunction, i int) error {
	if err := vd_resolve_function_inner(context, function, i); err != nil {
		if err != base.ErrDiagnostic {
			return err
		}
		t := vtype_new(TYPE_NAT, "NaT", function.Owner, function.Token)
		function.Signature = t
		function.Result = t
	}
	return nil
}

func vd_resolve_constant(context *VProgram, item *VConstant) error {
	if err := vd_resolve_constant_inner(context, item); err != nil {
		if err != base.ErrDiagnostic {
			return err
		}
		item.Typ = vtype_new(TYPE_NAT, "NaT", item.Owner, item.Token)
		item.State = 2
	}
	return nil
}

func vd_resolve_global(context *VProgram, item *VGlobal) error {
	if err := vd_resolve_global_inner(context, item); err != nil {
		if err != base.ErrDiagnostic {
			return err
		}
		item.Typ = vtype_new(TYPE_NAT, "NaT", item.Owner, item.Token)
	}
	return nil
}

// vliteral_constant_value reads the value of a C without a type: an integer literal.
func vliteral_constant_value(context *VProgram, constant *VConstant) error {
	if constant.State == 2 {
		return nil
	}
	var v *big.Int
	var err error
	if constant.Initializer.Kind != syntax.TOKEN_INTEGER {
		err = vf_fail(context, constant.Initializer, 205, "a C without a type takes an integer literal; write C NAME: T = literal for other values [SPEC-values-constants]")
	} else {
		v, err = vparse_integer(context, constant.Initializer)
	}
	if err != nil {
		constant.State = 3
		return err
	}
	constant.Literal, constant.State = v, 2
	return nil
}
