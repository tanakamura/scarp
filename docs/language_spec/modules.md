# Modules, paths and visibility


<a id="spec-module-composition"></a>

## SPEC-module-composition: Compilation units, modules and source fragments

Tags: module, source, fragment, unit, declaration

**Syntax**

```text
unit name          a module entry: the first line after the leading comments
unit               a source fragment
mod child    pub mod child    source fragment
```

A file is a `unit` line and items, after optional comment lines. Its items are
declarations (`F R T C V`, optionally `pub`), comments, the directives `mod`,
`source` and `use`, and [static_if](#spec-static-if). Directives are items of a unit,
or of a static_if branch at item position.

**Semantics**

The compiler is given one entry file; its unit names the program's root module.
`mod child` adds the child module whose entry is `child/lib.scarp`, relative to the
directory of the file holding the directive; that unit's name must be `child`.
`source fragment` adds the items of `fragment.scarp` in the same directory to the
current module; a fragment's unit has no name. All files of a module share its
declarations, private ones included, and its directives. A fragment is not textual
insertion. Items are order-independent: file arrangement and loading order do not
alter visibility or identity. mod and source targets are single names.

| Directive | Reads | Belongs to |
|---|---|---|
| `mod math` | `math/lib.scarp` next to the directive's file | the child module math |
| `source sphere` | `sphere.scarp` next to the directive's file | the current module |
| `use root::math` | nothing | a private alias of the existing math |

**Constraints**

Duplicate mod names in a module, unreadable files, a fragment included twice in
one module, a module entry naming itself through its ancestors (a filesystem cycle),
a fragment with a name and a module entry without one, and an entry name that differs
from its mod are invalid. Symbol references between modules may form cycles.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-module-composition).

<a id="spec-static-if"></a>

## SPEC-static-if: Conditional items and statements

Tags: static_if, conditional, constant, literal, module, source

**Syntax**

```text
static_if cond:      the items or statements of the branch, one tab deeper
elif cond:
else:
```

At item position the branches hold items: declarations, comments, `mod`, `source`,
`use` and static_if; `unit` is not an item. At statement position they hold statements.
`elif` and `else` after the branch of a static_if belong to it.

**Types**

The condition is a bool constant: `true`, `false`, and comparisons (`== != < <= > >=`)
of integer constants, combined with `&& || !`. An integer constant is an integer literal,
a [C without a type](values-and-storage.md#spec-values-constants), or their
[literal folding](operators.md#整数リテラル). No other value, name, call or type
takes part.

**Semantics**

One branch is chosen: the first whose condition holds, else the `else` branch, else
none. The items of the chosen branch are items of its file, and its directives act as
if written outside it. The statements of the chosen branch are statements of the
enclosing block, in its scope: a let in it is visible after the static_if. A branch that
is not chosen is read for syntax only: its names are not resolved, its types are not
checked, and the files its `mod` and `source` name are not read. Different branches
may declare the same name.

At item position a name in a condition is resolved as in its module, and must name a
C without a type that is read whenever the static_if is: one declared outside every
static_if branch, or in a branch that holds this static_if, and not reached through a
`mod`, `source` or `use` read in another branch. A condition thus depends only on
declarations that exist before any branch is chosen, other than those of the branches
holding it, so choices do not depend on the order in which they are made. At
statement position a name resolves as in its function (a local shadows it) and must
name a C without a type.

**Constraints**

A condition that is not such a bool constant, a name in it that is not such a C, `unit`
in a branch, and `pub` before static_if are invalid.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-static-if).

**Related**: [constants](values-and-storage.md#spec-values-constants),
[literal types](values-and-storage.md#spec-values-literals),
[blocks](control-flow.md#spec-flow-structured).

<a id="spec-module-identity"></a>

## SPEC-module-identity: Module and nominal type identity

Tags: module, identity, type, alias

**Semantics**

A module's identity is its path of mod names from the root, as `root::math`,
independent of physical paths and loading order; source fragments add no identity.
A record's identity is (module, name): every module naming `root::math::Vec3` names
the same type, and identically shaped records of different modules are distinct.
T aliases and use bindings add no identity. One file loaded under two mod paths is
two modules with distinct types.

<a id="spec-module-paths"></a>

## SPEC-module-paths: Paths

Tags: module, path, root, self, super, namespace

**Syntax**: `[anchor::]name::...::name` as one atom, with the anchor `root`, `self`
or one or more `super`: `math::vec3`, `root::math::Vec3`, `super::super::secret`.

**Semantics**

| Start | Resolution |
|---|---|
| `self::` | the current module |
| `super::`, `super::super::` | the parent, the grandparent, ... |
| `root::` | the program's root module |
| no anchor | a child or a use-bound module of the current module |

Segments before the last are modules; the last resolves in the namespace its
position needs: a type, an F/C/V name or a module. A segment after an enum's name is one of its
[variants](types-and-memory.md#spec-types-enums). An unqualified name resolves in
the current module and its use bindings, after active locals and parameters; parents
and siblings are not searched. A path never names a local. Paths stand wherever the
named declaration may: types, array counts, calls, `&`, record and zero types,
values, and the base of a field path (`math::origin.x`).

**Constraints**

Going above the root is invalid. `root`, `self` and `super` are not names of
declarations, parameters, locals, fields, labels or aliases. Field members and
declarations take single names.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-module-paths).

<a id="spec-module-use"></a>

## SPEC-module-use: Private name aliases

Tags: module, use, alias, namespace, visibility

**Syntax**: `use path`, `use path as alias`.

**Semantics**

use binds the path's last name, or alias, in the namespace of its target: a module,
a type, or an F/C/V declaration. It copies nothing, creates no type and redeclares no
extern. A binding applies to its whole module, fragments and items before it
included. It is private to its module.

**Constraints**

A binding whose name a declaration or another binding of the module has in the same
namespace, an unknown target, a path naming more than one namespace and cyclic
bindings are invalid; for an ambiguous path, bind its module and write a path.
There is no pub use, glob or prelude. use reads no file and does not replace mod.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-module-use).

<a id="spec-module-visibility"></a>

## SPEC-module-visibility: Private, pub and exposed types

Tags: module, visibility, pub, private, export, opaque

**Syntax**: `pub F ...`, `pub R ...`, `pub T ...`, `pub C ...`, `pub V ...`,
`pub mod child`; without pub a declaration is private.

**Semantics**

| Referrer | May name a private declaration? |
|---|---|
| its module, any fragment of it | yes |
| a descendant of its module | yes, through a path |
| the parent, a sibling or an unrelated module | no |

Every segment of a path is checked: a pub member behind a private module is not
reachable from outside it. pub R publishes all its fields; pub T a transparent alias;
pub C its type and value; pub F its signature; pub V its data type and linkage.
pub and C linkage are independent: a private main may ``, and pub adds
no symbol.

**Constraints**

A public signature, field, alias or external data type must expose only public
records, inside pointers, views, storage, slices, arrays and fn types too. A private
alias of a public type is allowed; a public alias cannot hide a private record.
Publish a handle with `pub R Name` (opaque).

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-module-visibility).

<a id="spec-module-linkage"></a>

## SPEC-module-linkage: Reference cycles and external symbols

Tags: module, linkage, extern, export

**Semantics**

mod membership is a tree. References, mutual recursion and pointer-recursive types
across modules are allowed and checked from signatures. By-value layout cycles and
alias cycles remain invalid. Each module declares the extern functions and data it
uses; C names are matched across the whole program, and private functions of the same
name in different modules do not collide.

| Same C name | Required agreement |
|---|---|
| extern declarations in several modules | the same kind: function or data |
| function externs, or an extern and an export | the same signature and attributes |
| data externs, or a data extern and a data export | the same stored type, const included |

**Constraints**

At most one export per C name, and no function sharing a C name with data. C names are
unique within one module.
