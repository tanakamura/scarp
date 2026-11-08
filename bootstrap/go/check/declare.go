// Declarations of a module (module.go reads the files): F/C/V share the expression namespace,
// T/R share the type namespace with the primitives.
package check

import (
	"scarpc/base"
	"scarpc/syntax"
)

// vsource_tree reads one source to its AST.
func vsource_tree(context *VProgram, source *syntax.VSource) (*syntax.CompilationUnit, error) {
	return syntax.Vparse(&context.Report, source)
}

func vattribute_flags(context *VProgram, attrs []*syntax.AstAttr, record bool) (int, int, error) {
	flags, alignment := 0, 0
	for _, a := range attrs {
		switch a.Kind {
		case syntax.ATTR_ALIGN:
			if !record {
				return 0, 0, vf_fail(context, a.Token, 201, "align is only valid on R definitions [SPEC-attribute-validation]")
			}
			if alignment != 0 {
				return 0, 0, vf_fail(context, a.Token, 201, "duplicate align attribute [SPEC-attribute-validation]")
			}
			alignment = a.Bytes
		default:
			if record {
				return 0, 0, vf_fail(context, a.Token, 201, a.Token.Data+" is not valid on R [SPEC-attribute-validation]")
			}
			if flags&a.Kind != TYPE_VOID {
				return 0, 0, vf_fail(context, a.Token, 201, "duplicate attribute [SPEC-attribute-validation]")
			}
			flags |= a.Kind
		}
	}
	if flags&3 == 3 {
		return 0, 0, vf_fail(context, attrs[0].Token, 201, "noreturn conflicts with returns_twice [SPEC-attribute-validation]")
	}
	if flags&(syntax.ATTR_INLINE|syntax.ATTR_RETURNS_TWICE) == syntax.ATTR_INLINE|syntax.ATTR_RETURNS_TWICE {
		return 0, 0, vf_fail(context, attrs[0].Token, 201, "inline conflicts with returns_twice [SPEC-attribute-inline]")
	}
	return flags, alignment, nil
}

// vinline_attr is the inline attribute of a list that has one.
func vinline_attr(attrs []*syntax.AstAttr) *syntax.Token {
	for _, a := range attrs {
		if a.Kind == syntax.ATTR_INLINE {
			return a.Token
		}
	}
	return nil
}

// vtype_of builds an unresolved Type from type syntax written in owner.
func vtype_of(context *VProgram, owner *VModule, t syntax.AstType) (*Type, error) {
	wrap := func(kind int, token *syntax.Token, target syntax.AstType) (*Type, error) {
		inner, err := vtype_of(context, owner, target)
		if err != nil {
			return nil, err
		}
		ty := vtype_new(kind, "", owner, token)
		ty.Target = inner
		return ty, nil
	}
	switch t := t.(type) {
	case *syntax.Prim:
		return vprim(context, vprimitive_kind(t.Token.Data)), nil
	case *syntax.Named:
		for _, param := range context.TypeScope {
			if param.Name == t.Token.Data {
				vrefer(context, t.Token, param.Token)
				return param, nil
			}
		}
		ty := vtype_new(TYPE_NAMED, t.Token.Data, owner, t.Token)
		for _, a := range t.Args {
			arg, err := vtype_of(context, owner, a)
			if err != nil {
				return nil, err
			}
			ty.TypeArgs = append(ty.TypeArgs, arg)
		}
		return ty, nil
	case *syntax.Ptr:
		return wrap(11, t.Token, t.Target)
	case *syntax.View:
		return wrap(22, t.Token, t.Target)
	case *syntax.Storage:
		return wrap(TYPE_STORAGE, t.Token, t.Target)
	case *syntax.ConstOf:
		return wrap(TYPE_CONST, t.Token, t.Target)
	case *syntax.Slice:
		return wrap(TYPE_SLICE, t.Token, t.Elem)
	case *syntax.Array:
		ty, err := wrap(TYPE_ARRAY, t.Token, t.Elem)
		if err != nil {
			return nil, err
		}
		ty.ArrayCount = t.Count
		return ty, nil
	case *syntax.Tuple:
		ty := vtype_new(TYPE_NAMED, "", owner, t.Token)
		ty.Target = vtuple(context, len(t.Elems))
		for _, e := range t.Elems {
			elem, err := vtype_of(context, owner, e)
			if err != nil {
				return nil, err
			}
			ty.TypeArgs = append(ty.TypeArgs, elem)
		}
		return ty, nil
	case *syntax.Fn:
		flags, _, err := vattribute_flags(context, t.Attrs, false)
		if err != nil {
			return nil, err
		}
		if flags&syntax.ATTR_INLINE != 0 {
			return nil, vf_fail(context, vinline_attr(t.Attrs), 201, "inline is not part of a fn type; it is valid only on an F with a body [SPEC-attribute-inline]")
		}
		ty := vtype_new(TYPE_FUNCTION, "", owner, t.Token)
		ty.Attributes = flags
		if t.Variadic {
			ty.Attributes |= syntax.ATTR_VARIADIC
		}
		for _, p := range t.Params {
			parameter, err := vtype_of(context, owner, p)
			if err != nil {
				return nil, err
			}
			ty.Parameters = append(ty.Parameters, parameter)
		}
		if ty.Result, err = vtype_of(context, owner, t.Ret); err != nil {
			return nil, err
		}
		return ty, nil
	}
	panic("unknown type syntax")
}

// vtype_params makes the type parameters of a declaration: opaque records without a layout.
func vtype_params(context *VProgram, owner *VModule, names []*syntax.Token) ([]*Type, error) {
	var params []*Type
	for _, name := range names {
		if _, found := base.Vfindn(params, name.Data, typeNameOf); found {
			return nil, vf_fail(context, name, 207, "duplicate type parameter [SPEC-types-generics]")
		}
		param := vtype_new(TYPE_FORWARD_RECORD, name.Data, owner, name)
		param.IsParam = true
		param.Visible = 1
		params = append(params, param)
	}
	return params, nil
}

func vunique_expression_name(context *VProgram, owner *VModule, name *syntax.Token) error {
	if vexpression_declared(owner, name.Data) {
		return vf_fail(context, name, 207, "duplicate declaration; F, C and V share one namespace [SPEC-symbol-namespaces]")
	}
	return nil
}

// vdeclare declares one F, R, T, C or V of owner.
func vdeclare(context *VProgram, owner *VModule, decl syntax.AstDecl) error {
	visible := 0
	if declPub(decl) {
		visible = 1
	}
	switch d := decl.(type) {
	case *syntax.TopComment:
		return nil
	case *syntax.Record, *syntax.Enum, *syntax.Opaque, *syntax.Alias:
		var name *syntax.Token
		kind := TYPE_RECORD
		var alignment int
		union := false
		switch d := d.(type) {
		case *syntax.Record:
			name = d.Name
			_, a, err := vattribute_flags(context, d.Attrs, true)
			if err != nil {
				return err
			}
			alignment = a
			union = d.Union
		case *syntax.Enum:
			name = d.Name
		case *syntax.Opaque:
			name = d.Name
			kind = TYPE_FORWARD_RECORD
		case *syntax.Alias:
			name = d.Name
			kind = 17
		}
		if _, found := base.Vfindn(owner.Types, name.Data, typeNameOf); found {
			return vf_fail(context, name, 207, "duplicate type name [SPEC-symbol-namespaces]")
		}
		if vprimitive_kind(name.Data) != 256 {
			return vf_fail(context, name, 206, "cannot redefine primitive type [SPEC-types-kinds]")
		}
		ty := vtype_new(kind, name.Data, owner, d.DeclToken())
		ty.Attributes = alignment
		ty.Union = union
		ty.Visible = visible
		switch d := d.(type) {
		case *syntax.Record:
			params, err := vtype_params(context, owner, d.TypeParams)
			if err != nil {
				return err
			}
			ty.TypeParams = params
			context.TypeScope = params
			defer func() { context.TypeScope = nil }()
			for _, f := range d.Fields {
				if vfield_find(ty.RecordFields, f.Name.Data) != nil {
					return vf_fail(context, f.Name, 503, "duplicate field [SPEC-types-records]")
				}
				fieldType, err := vtype_of(context, owner, f.Type)
				if err != nil {
					return err
				}
				ty.RecordFields = append(ty.RecordFields, vfield_new(f.Name.Data, fieldType, f.Name))
			}
		case *syntax.Enum:
			params, err := vtype_params(context, owner, d.TypeParams)
			if err != nil {
				return err
			}
			ty.TypeParams = params
			ty.Enum = true
			context.TypeScope = params
			defer func() { context.TypeScope = nil }()
			for tag, v := range d.Variants {
				if vfield_find(ty.Variants, v.Name.Data) != nil {
					return vf_fail(context, v.Name, 205, "duplicate variant [SPEC-types-enums]")
				}
				var payload *Type
				if v.Payload != nil {
					if payload, err = vtype_of(context, owner, v.Payload); err != nil {
						return err
					}
				}
				variant := vfield_new(v.Name.Data, payload, v.Name)
				variant.Tag = tag
				ty.Variants = append(ty.Variants, variant)
			}
		case *syntax.Alias:
			target, err := vtype_of(context, owner, d.Target)
			if err != nil {
				return err
			}
			ty.Target = target
		}
		owner.Types = append(owner.Types, ty)
		context.Types = append(context.Types, ty)
		return nil
	case *syntax.Const:
		if err := vunique_expression_name(context, owner, d.Name); err != nil {
			return err
		}
		var ty *Type
		if d.Type != nil {
			var err error
			if ty, err = vtype_of(context, owner, d.Type); err != nil {
				return err
			}
		}
		constant := vconstant_new(d.Name.Data, owner, ty, d.Value.Token, d.Token)
		constant.Visible = visible
		owner.ConstantValues = append(owner.ConstantValues, constant)
		if ty != nil {
			context.Constants = append(context.Constants, constant) // a C without a type has no storage
		}
		return nil
	case *syntax.ExternData:
		if err := vunique_expression_name(context, owner, d.Name); err != nil {
			return err
		}
		ty, err := vtype_of(context, owner, d.Type)
		if err != nil {
			return err
		}
		external := vglobal_new(d.Name.Data, owner, ty, d.Token, d.Symbol.Data)
		external.Visible = visible
		if err := vcname(context, d.Symbol.Data, d.Symbol); err != nil {
			return err
		}
		owner.Globals = append(owner.Globals, external)
		context.Globals = append(context.Globals, external)
		return nil
	case *syntax.Data:
		if err := vunique_expression_name(context, owner, d.Name); err != nil {
			return err
		}
		ty, err := vtype_of(context, owner, d.Type)
		if err != nil {
			return err
		}
		symbol := ""
		if d.Export != nil {
			symbol = d.Export.Data
			if err := vcname(context, symbol, d.Export); err != nil {
				return err
			}
		}
		global := vglobal_new(d.Name.Data, owner, ty, d.Token, symbol)
		global.Visible = visible
		global.Defined = true
		global.Init = d.Init
		owner.Globals = append(owner.Globals, global)
		context.Globals = append(context.Globals, global)
		return nil
	case *syntax.Func, *syntax.ExternFunc:
		var name *syntax.Token
		var params []*syntax.AstParam
		var ret syntax.AstType
		var attrs []*syntax.AstAttr
		var typeParams []*syntax.Token
		switch d := d.(type) {
		case *syntax.Func:
			name, params, ret, attrs = d.Name, d.Params, d.Ret, d.Attrs
			typeParams = d.TypeParams
		case *syntax.ExternFunc:
			name, params, ret, attrs = d.Name, d.Params, d.Ret, d.Attrs
		}
		if err := vunique_expression_name(context, owner, name); err != nil {
			return err
		}
		flags, _, err := vattribute_flags(context, attrs, false)
		if err != nil {
			return err
		}
		if _, extern := d.(*syntax.ExternFunc); extern && flags&syntax.ATTR_INLINE != 0 {
			return vf_fail(context, vinline_attr(attrs), 201, "inline is valid only on an F with a body, not on extern [SPEC-attribute-inline]")
		}
		function := vfunction_new(name.Data, owner, name)
		function.Attributes = flags &^ syntax.ATTR_INLINE
		function.Inline = flags&syntax.ATTR_INLINE != 0
		function.Visible = visible
		if function.TypeParams, err = vtype_params(context, owner, typeParams); err != nil {
			return err
		}
		context.TypeScope = function.TypeParams
		defer func() { context.TypeScope = nil }()
		for _, p := range params {
			if vparameter_find(function.Parameters, p.Name.Data) != nil {
				return vf_fail(context, p.Name, 505, "duplicate parameter name [SPEC-values-bindings]")
			}
			ty, err := vtype_of(context, owner, p.Type)
			if err != nil {
				return err
			}
			function.Parameters = append(function.Parameters, vparameter_new(p.Name.Data, ty, p.Name))
		}
		if len(function.Parameters) > 255 {
			return vf_fail(context, name, 208, "more than 255 parameters [SPEC-source-functions]")
		}
		if function.ResultRef, err = vtype_of(context, owner, ret); err != nil {
			return err
		}
		switch d := d.(type) {
		case *syntax.Func:
			if d.Export != nil {
				function.ExportSymbol = d.Export.Data
			}
			function.Body = d.Body
		case *syntax.ExternFunc:
			function.ExternSymbol = d.Symbol.Data
			if d.Variadic {
				function.Attributes |= syntax.ATTR_VARIADIC
			}
		}
		owner.Functions = append(owner.Functions, function)
		context.Functions = append(context.Functions, function)
		return nil
	}
	panic("unknown declaration")
}

func declPub(decl syntax.AstDecl) bool {
	switch d := decl.(type) {
	case *syntax.Func:
		return d.Pub
	case *syntax.ExternFunc:
		return d.Pub
	case *syntax.Record:
		return d.Pub
	case *syntax.Enum:
		return d.Pub
	case *syntax.Opaque:
		return d.Pub
	case *syntax.Alias:
		return d.Pub
	case *syntax.Const:
		return d.Pub
	case *syntax.ExternData:
		return d.Pub
	case *syntax.Data:
		return d.Pub
	}
	return false
}

// vcname validates a C symbol name.
func vcname(context *VProgram, name string, token *syntax.Token) error {
	if name == "" {
		return vf_fail(context, token, 206, "empty C symbol name [SPEC-source-functions]")
	}
	for i := 0; i < len(name); i++ {
		if !(base.Alpha(base.Vb(name, i)) || (i > 0 && base.HostDigit(base.Vb(name, i)))) {
			return vf_fail(context, token, 206, "invalid C symbol name [SPEC-source-functions]")
		}
	}
	return nil
}

// Format reads one source and prints it back in the canonical layout.
func Format(program *VProgram, source *syntax.VSource) (string, error) {
	tree, err := vsource_tree(program, source)
	if err != nil {
		return "", err
	}
	return (&syntax.Printer{}).Source(tree), nil
}
