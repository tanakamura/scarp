// Modules (docs/language_spec/modules.md): the module tree read from an entry file through
// mod child and source fragment, use bindings, visibility and name lookup through paths.
package check

import (
	"fmt"
	"path/filepath"
	"scarpc/base"
	"scarpc/syntax"
	"strings"
)

// Namespaces: F, C and V share the expression namespace; T and R the type namespace with the
// primitives; child modules have their own.
const (
	VSPACE_TYPE   = 0
	VSPACE_VALUE  = 1
	VSPACE_MODULE = 2
)

// UnitLoader returns the source and the converted unit of the file at path. A file that cannot
// be read is an error; conversion errors are diagnostics, with whatever unit was read.
type UnitLoader func(path string) (*syntax.VSource, *syntax.CompilationUnit, error)

// FileLoader reads and converts files from disk.
func FileLoader(context *VProgram) UnitLoader {
	return func(path string) (*syntax.VSource, *syntax.CompilationUnit, error) {
		data, err := base.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		canonical, err := base.Realpath(path)
		if err != nil {
			return nil, nil, err
		}
		source := &syntax.VSource{Path: path, Canonical: canonical, Data: data}
		tree, err := vsource_tree(context, source)
		if tree == nil && err != nil && err != base.ErrDiagnostic {
			return nil, nil, err
		}
		return source, tree, nil
	}
}

// vload_program reads the program whose root module's entry file is entry
// (SPEC-module-composition): the root, then each mod child and source fragment in order.
func VloadProgram(context *VProgram, entry string, load UnitLoader) error {
	root := context.RootModule
	root.Directory = filepath.Dir(entry)
	context.Modules = append(context.Modules, root)
	if err := vload(context, root, entry, false, nil, nil, load); err != nil && err != base.ErrDiagnostic {
		return err
	} else if perr := vload_pending(context); perr != nil {
		return perr
	} else {
		return err
	}
}

// vload reads one file into owner: a module's entry, or a fragment of it.
func vload(context *VProgram, owner *VModule, path string, fragment bool, token *syntax.Token, gate *VGate, load UnitLoader) error {
	source, tree, err := load(path)
	if err != nil {
		if token == nil {
			return err
		}
		return vf_fail(context, token, 601, "cannot read "+path+" [SPEC-module-composition]")
	}
	for _, previous := range owner.Files {
		if previous.Canonical == source.Canonical {
			return vf_fail(context, token, 207, "source file included twice in one module [SPEC-module-composition]")
		}
	}
	if !fragment {
		for ancestor := owner.Parent; ancestor != nil; ancestor = ancestor.Parent {
			if ancestor.Source != nil && ancestor.Source.Canonical == source.Canonical {
				return vf_fail(context, token, 205, "recursive module filesystem cycle [SPEC-module-composition]")
			}
		}
		owner.Source = source
	}
	owner.Files = append(owner.Files, source)
	context.Sources = append(context.Sources, source)
	if tree == nil {
		return base.ErrDiagnostic
	}
	at := tree.Name
	if at == nil {
		at = &syntax.Token{Source: source}
	}
	switch {
	case fragment && tree.Name != nil:
		vf_fail(context, tree.Name, 201, "a source fragment's unit line has no module name: unit [SPEC-module-composition]")
	case !fragment && tree.Name == nil:
		vf_fail(context, at, 201, "a module entry starts with unit name [SPEC-module-composition]")
	case !fragment && owner.Name == "":
		owner.Name = tree.Name.Data
	case !fragment && owner.Name != tree.Name.Data:
		vf_fail(context, tree.Name, 206, "the unit name does not match mod "+owner.Name+" [SPEC-module-composition]")
	}
	return vload_decls(context, owner, tree.Decls, gate, load)
}

// vload_decls declares the items read in branch gate (nil outside any static_if); a static_if
// waits for vload_pending.
func vload_decls(context *VProgram, owner *VModule, decls []syntax.AstDecl, gate *VGate, load UnitLoader) error {
	for _, decl := range decls {
		var err error
		switch d := decl.(type) {
		case *syntax.Mod:
			err = vload_child(context, owner, d, gate, load)
		case *syntax.Fragment:
			err = vload(context, owner, filepath.Join(owner.Directory, d.Name.Data+".scarp"), true, d.Token, gate, load)
		case *syntax.Use:
			alias := d.Path.Data
			if i := strings.LastIndex(alias, "::"); i >= 0 {
				alias = alias[i+2:]
			}
			if d.Alias != nil {
				alias = d.Alias.Data
			}
			if len(d.Names) == 0 {
				owner.Imports = append(owner.Imports, &VImport{Path: d.Path.Data, Alias: alias, Owner: owner, Token: d.Token, At: d.Path, Gate: gate})
			}
			for _, item := range d.Names {
				alias := item.Name.Data
				if item.Alias != nil {
					alias = item.Alias.Data
				}
				owner.Imports = append(owner.Imports, &VImport{Path: d.Path.Data + "::" + item.Name.Data, Group: d.Path, Alias: alias, Owner: owner,
					Token: item.Name, At: item.Name, Gate: gate})
			}
		case *syntax.StaticIfItems:
			context.Pending = append(context.Pending, &VPending{Item: d, Owner: owner, Gate: gate, Load: load})
		default:
			count := len(owner.ConstantValues)
			err = vdeclare(context, owner, decl)
			if len(owner.ConstantValues) > count {
				owner.ConstantValues[count].Gate = gate
			}
		}
		if err != nil && err != base.ErrDiagnostic {
			return err
		}
	}
	return nil
}

// vload_child declares mod name and reads name/lib.scarp as the child's entry.
func vload_child(context *VProgram, owner *VModule, d *syntax.Mod, gate *VGate, load UnitLoader) error {
	for _, child := range owner.Children {
		if child.Name == d.Name.Data {
			return vf_fail(context, d.Name, 207, "duplicate mod [SPEC-module-composition]")
		}
	}
	child := &VModule{Name: d.Name.Data, Parent: owner, Directory: filepath.Join(owner.Directory, d.Name.Data), Gate: gate}
	if d.Pub {
		child.Visible = 1
	}
	owner.Children = append(owner.Children, child)
	context.Modules = append(context.Modules, child)
	return vload(context, child, filepath.Join(child.Directory, "lib.scarp"), false, d.Token, gate, load)
}

// vmodule_path names a module as root::a::b, for diagnostics.
func VmodulePath(module *VModule) string {
	if module.Parent == nil {
		return "root"
	}
	return VmodulePath(module.Parent) + "::" + module.Name
}

// vvisible reports whether code in from may name a declaration of owner (SPEC-module-visibility):
// public ones always, private ones from owner and its descendants.
func vvisible(from, owner *VModule, public int) bool {
	if public != 0 {
		return true
	}
	for cursor := from; cursor != nil; cursor = cursor.Parent {
		if cursor == owner {
			return true
		}
	}
	return false
}

// vhere finds name among the declarations, then the use bindings, of owner in one namespace.
func vhere(context *VProgram, from, owner *VModule, name string, space int, token *syntax.Token) (*VDeclaration, error) {
	public := 0
	var found *VDeclaration
	switch space {
	case VSPACE_TYPE:
		if ty, ok := base.Vfindn(owner.Types, name, typeNameOf); ok {
			found, public = &VDeclaration{Type: ty}, ty.Visible
		}
	case VSPACE_VALUE:
		for _, f := range owner.Functions {
			if f.Name == name {
				found, public = &VDeclaration{Function: f}, f.Visible
				break
			}
		}
		if found == nil {
			if value := vnamed_value_find(owner, name); value != nil {
				found, public = &VDeclaration{Value: value}, value.visible()
			}
		}
	case VSPACE_MODULE:
		for _, child := range owner.Children {
			if child.Name == name {
				found, public = &VDeclaration{Module: child}, child.Visible
				break
			}
		}
	}
	if found != nil {
		if !vvisible(from, owner, public) {
			return nil, vf_fail(context, token, 206, name+" is private to "+VmodulePath(owner)+"; declare it pub [SPEC-module-visibility]")
		}
		return found, nil
	}
	for _, imported := range owner.Imports {
		if imported.Alias != name {
			continue
		}
		if err := vresolve_import(context, imported); err != nil {
			return nil, err
		}
		if imported.Space == space {
			if !vvisible(from, owner, 0) {
				return nil, vf_fail(context, token, 206, "use binding "+name+" is private to "+VmodulePath(owner)+" [SPEC-module-visibility]")
			}
			return imported.Target, nil
		}
	}
	return nil, nil
}

func (v *VNamedValue) visible() int {
	if v.Kind == VDECL_CONSTANT {
		return v.Constant.Visible
	}
	return v.Global.Visible
}

// vfindpath resolves a name or a path seen from module from (SPEC-module-paths): root::,
// self:: and super:: anchor it; an unanchored first segment is a child or a use alias of from.
// Parents and siblings are not searched implicitly. nil means not found.
func vfindpath(context *VProgram, from *VModule, path string, space int, token *syntax.Token) (*VDeclaration, error) {
	pieces := strings.Split(path, "::")
	owner, index := from, 0
	switch pieces[0] {
	case "root":
		owner, index = context.RootModule, 1
	case "self":
		index = 1
	}
	for index < len(pieces) && pieces[index] == "super" {
		if owner = owner.Parent; owner == nil {
			return nil, vf_fail(context, token, 206, "super above the root module [SPEC-module-paths]")
		}
		index++
	}
	if index == len(pieces) {
		if space == VSPACE_MODULE {
			return &VDeclaration{Module: owner}, nil
		}
		return nil, nil
	}
	for ; index+1 < len(pieces); index++ {
		found, err := vhere(context, from, owner, pieces[index], VSPACE_MODULE, token)
		if err != nil || found == nil {
			return nil, err
		}
		owner = found.Module
	}
	return vhere(context, from, owner, pieces[index], space, token)
}

// vunknown reports an unknown name, or fails silently for a declaration dropped for a syntax
// error, whose error is already reported (vbroken).
func vunknown(context *VProgram, path string, token *syntax.Token, message string) error {
	name := path[strings.LastIndex(path, ":")+1:]
	if context.Broken[name] {
		context.Silent++
		return base.ErrDiagnostic
	}
	// One diagnostic stands for every use of the same unknown name: a program written in parts would
	// otherwise bury its other errors under the uses of what is not written yet.
	key := message + " " + path
	if seen, ok := context.Unknown[key]; ok {
		seen[1]++
		context.Unknown[key] = seen
		context.Diagnostics[seen[0]].Message = fmt.Sprintf("%s, used %d times [SPEC-symbol-namespaces]", key, seen[1])
		context.Silent++
		return base.ErrDiagnostic
	}
	if context.Unknown == nil {
		context.Unknown = map[string][2]int{}
	}
	context.Unknown[key] = [2]int{len(context.Diagnostics), 1}
	return vf_fail(context, token, 204, key+" [SPEC-symbol-namespaces]")
}

// vlookup_type resolves a type name or path seen from owner.
func vlookup_type(context *VProgram, owner *VModule, path string, token *syntax.Token) (*Type, error) {
	found, err := vfindpath(context, owner, path, VSPACE_TYPE, token)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, vunknown(context, path, token, "unknown type name")
	}
	vreference(context, token, found)
	return found.Type, nil
}

// vlookup_expr resolves a function, constant or external data name or path seen from owner.
func vlookup_expr(context *VProgram, owner *VModule, path string, token *syntax.Token) (*VDeclaration, error) {
	found, err := vfindpath(context, owner, path, VSPACE_VALUE, token)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, vunknown(context, path, token, "unknown name")
	}
	vreference(context, token, found)
	return found, nil
}

// vreference records which declaration a reference token names (for renames in the compile
// server): a function's name token, or the declaration token of the others.
func vreference(context *VProgram, ref *syntax.Token, found *VDeclaration) {
	var target *syntax.Token
	switch {
	case found.Function != nil:
		target = found.Function.Token
	case found.Type != nil:
		target = found.Type.Token
	case found.Value != nil && found.Value.Kind == VDECL_CONSTANT:
		target = found.Value.Constant.Token
	case found.Value != nil:
		target = found.Value.Global.Token
	}
	vrefer(context, ref, target)
}

// vrefer records that the name token ref resolves to the name token target (compile server refs
// and rename): a declaration, a parameter, a local or a record field.
func vrefer(context *VProgram, ref, target *syntax.Token) {
	if target == nil || ref == nil {
		return
	}
	if context.References == nil {
		context.References = map[*syntax.Token]*syntax.Token{}
	}
	context.References[ref] = target
}

// vresolve_import resolves a use binding once (SPEC-module-use): its path names exactly one
// namespace; bindings may refer forward, not in a cycle.
func vresolve_import(context *VProgram, imported *VImport) error {
	switch imported.State {
	case 3:
		context.Silent++ // reported at the binding
		return base.ErrDiagnostic
	case 2:
		return nil
	case 1:
		imported.State = 3
		return vf_fail(context, imported.Token, 205, "cyclic use binding [SPEC-module-use]")
	}
	imported.State = 1
	var found *VDeclaration
	for space := VSPACE_TYPE; space <= VSPACE_MODULE; space++ {
		candidate, err := vfindpath(context, imported.Owner, imported.Path, space, imported.Token)
		if err != nil {
			imported.State = 3
			return err
		}
		if candidate != nil {
			if found != nil {
				imported.State = 3
				return vf_fail(context, imported.Token, 206, "use path names more than one namespace; use its module and a path [SPEC-module-use]")
			}
			found, imported.Space = candidate, space
		}
	}
	if found == nil {
		imported.State = 3
		if imported.Group != nil {
			// A module that is not there is one error, not one for each name.
			module, err := vfindpath(context, imported.Owner, imported.Group.Data, VSPACE_MODULE, imported.Group)
			if err != nil {
				return err
			}
			if module == nil {
				return vunknown(context, imported.Group.Data, imported.Group, "unknown module")
			}
		}
		return vunknown(context, imported.Path, imported.Token, "unknown use target")
	}
	imported.Target, imported.State = found, 2
	vreference(context, imported.At, found)
	return nil
}

// vresolve_imports resolves every use binding and rejects an alias that a declaration or another
// binding of the module already has in its namespace.
func vresolve_imports(context *VProgram) {
	for _, module := range context.Modules {
		for i, imported := range module.Imports {
			if vresolve_import(context, imported) != nil {
				continue
			}
			taken := false
			switch imported.Space {
			case VSPACE_TYPE:
				_, taken = base.Vfindn(module.Types, imported.Alias, typeNameOf)
			case VSPACE_VALUE:
				taken = vexpression_declared(module, imported.Alias)
			case VSPACE_MODULE:
				for _, child := range module.Children {
					taken = taken || child.Name == imported.Alias
				}
			}
			for _, other := range module.Imports[:i] {
				taken = taken || (other.State == 2 && other.Alias == imported.Alias && other.Space == imported.Space)
			}
			if taken {
				vf_fail(context, imported.Token, 207, "use binding "+imported.Alias+" conflicts with a declaration or binding of the module [SPEC-module-use]")
			}
		}
	}
}

// vexpression_declared reports whether module declares name as F, C or V.
func vexpression_declared(module *VModule, name string) bool {
	for _, f := range module.Functions {
		if f.Name == name {
			return true
		}
	}
	return vnamed_value_find(module, name) != nil
}

// vpublic_type rejects a private nominal type exposed through a public declaration
// (SPEC-module-visibility), inside pointers, views, storage, slices, arrays and fn types.
func vpublic_type(context *VProgram, ty *Type, token *syntax.Token, seen map[*Type]bool) error {
	if ty == nil || ty.Kind <= TYPE_F64 || ty.Kind == TYPE_F32 || seen[ty] { // primitives, f32
		return nil
	}
	seen[ty] = true
	switch ty.Kind {
	case TYPE_RECORD, TYPE_FORWARD_RECORD:
		if ty.Visible == 0 {
			return vf_fail(context, token, 205, "a public declaration exposes the private type "+ty.Name+" [SPEC-module-visibility]")
		}
		for _, arg := range ty.TypeArgs {
			if err := vpublic_type(context, arg, token, seen); err != nil {
				return err
			}
		}
	case TYPE_FUNCTION:
		for _, parameter := range ty.Parameters {
			if err := vpublic_type(context, parameter, token, seen); err != nil {
				return err
			}
		}
		return vpublic_type(context, ty.Result, token, seen)
	default:
		return vpublic_type(context, ty.Target, token, seen)
	}
	return nil
}
