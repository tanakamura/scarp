# Values, storage and views


<a id="spec-values-results"></a>

## SPEC-values-results: Targets and automatic views

Tags: value, storage, view, prefix, copy

**Types**

An expression selects an existing target or generates a new target of type X.
Normal evaluation applies automatic view creation once, producing `^X`. This applies
equally to names, literals, operators, calls and field expressions. Generating a
view value `^X` therefore normally produces an expression of type `^^X`.
Void operations and statements have no result.

**Semantics**

Names, fields, indexing `a[i]`, `@` and pointer dereference select existing targets. Literals
and arithmetic generate values. Selection alone creates no copy, storage or new
independent lifetime. let, parameter binding, ret and assignment
perform explicit copies.

`^e` takes a value, reading storage, and suppresses its outer automatic view. It evaluates e once; inner operands
evaluate normally. It neither strips a view nor copies the target. `^^e` equals `^e`.

| Declared target | Expression | Normal type | Suppressed expression and type |
|---|---|---|---|
| `x: T` | `x` | `^storage T` | `^x`: T |
| `v: ^T` | `v` | `^storage ^T` | `^v`: ^T |
| `p: *T` | `p` | `^storage *T` | `^p`: *T |
| literal `3` in `i32` context | `3` | `^i32` | |

Operator rules give operand and result types **before** automatic view creation.
Function signatures give copied binding types.

**Constraints**

No recursive view unwrapping. For `v: ^i32`, `^v + 1` is valid and `v + 1` is invalid
because reading v yields a view of a view. `let x: i32 = 3` is valid;
`let x: i32 = ^3` is invalid.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-values-results).

**Related**: [const observation](types-and-memory.md#spec-types-const),
[lifetime](memory.md#spec-memory-lifetime).

<a id="spec-values-access"></a>

## SPEC-values-access: Address, dereference, @, assignment and explicit view

Tags: value, storage, view, get, set, pointer, prefix

**Syntax and Types**

| Operation | Operand | Selected/generated target | Normal expression type |
|---|---|---|---|
| `&e` | `^storage T` | `*T` | `^*T` |
| `*e` | `^*T` | `storage T` | `^storage T` |
| `$e` | `^X` | `^X` (view value) | `^^X` |
| `@e` | `^storage T` | `T` (existing stored value) | `^T` |
| `place = value` | `^storage T`, `^T` | no result | no result |

A view of storage converts to its value: where an operation requires a value, or a type
`T` that is not storage, an operand of type `^storage T` is read as `@` reads it. This is
the only conversion, and it depends on types alone. An operation with a signature for
storage (`&`, assignment's place, field and index selection of array storage) or for any
type (`$`, `^`) takes the storage itself. A function is not read.

**Semantics**

`&` obtains a storage address. `*` selects pointed-to storage without reading it.
`*&s` selects the same storage as s; `&*p` the same address as p.
`@` selects the stored value without making an independent copy; observing later
updates through that view is unspecified. Copy with let when a fixed value is needed.
Assignment evaluates the place, then the value, and copies the value into the storage.
`$` creates a view value of the same target; `let v: ^T = $x` binds it.

**Constraints**

`&3` and `&f()` are invalid: `&` takes storage only, and a literal or a result is a value.
`@` reads the binding p, not its target: select the target with `*p`.
`@` and assignment need complete data types; they cannot read or write a function or opaque R.
`*void` cannot be dereferenced. `$s` of storage views the storage: `let v: ^T = $@s` views
its value. A pointer in storage is read, not dereferenced.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-values-access).

**Related**: [const](types-and-memory.md#spec-types-const),
[pointer validity](memory.md#spec-memory-validity).

<a id="spec-values-bindings"></a>

## SPEC-values-bindings: Let, storage and parameter bindings

Tags: value, storage, let, parameter, scope, initialization, inference

**Syntax**: `let name: T = e`, `let name = e`, parameter `name:T`.

**Types**

| Binding | Initializer/argument | Bound target | Name expression |
|---|---|---|---|
| let | `^T` | storage T | `^storage T` |
| parameter | `^T` | storage T | `^storage T` |

Without `:T`, T is the initializer's type without its automatic view and outer const
(`^const T` gives T). An integer literal initializer gives `usize`, or `isize` if it is
negative. A float literal or `null` initializer needs `:T`.

**Semantics**

let creates storage initialized with a copy of T, a parameter with a copy of its argument;
with `x: const T` the binding cannot be assigned. A name becomes valid after
its initializer completes and stays valid until its block ends; parameters are valid
in the whole body. Re-executed loop declarations initialize anew.

A block scope may redefine a name already bound in the same or an outer scope; the
name then denotes the new binding and the earlier binding keeps its lifetime.
The initializer of a redefinition still sees the earlier binding: `let x = x + 1`.

**Constraints**

No uninitialized declarations. Parameters of one function have distinct names.
T cannot be storage or a bare function type.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-values-bindings).

**Related**: [copy rules](#spec-values-copy), [scope exit](control-flow.md#spec-flow-lifetime).

<a id="spec-values-copy"></a>

## SPEC-values-copy: Copying, record and zero

Tags: value, copy, initialization, record, zero, aggregate

**Syntax**: `T{field: e, ...}`, `zero(T)`.

**Types**

Each field initializer requires `^F` for the field's declared F. A record literal and zero
generate T; their normal expression type is `^T`.

**Semantics**

A record literal supplies every field exactly once and evaluates/copies fields in written
order, including slice descriptors. zero generates integer 0, bool false, pointer
null, float +0.0, recursively zeroed records/arrays, or a slice with len 0 and data null.
Record and array copies copy every field/element, not necessarily padding bytes.
Pointer/view copies copy the access value; slice copies copy len/data only.
ret copies R into a new value in the caller's block containing the call.

**Constraints**

A record literal rejects unknown, repeated or missing fields. zero needs a complete data type
and rejects views and aggregates containing views. No implicit aggregate comparison.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-values-copy).

**Related**: [calls](symbols-and-calls.md#spec-call-evaluation),
[lifetime](memory.md#spec-memory-lifetime).

<a id="spec-values-literals"></a>

## SPEC-values-literals: Literal constant types

Tags: value, literal, const, integer, pointer, range

**Types**

An integer literal has its own literal type, which cannot be written, stored or bound
as such; a [C without a type](#spec-values-constants) names a value of it. Where an
integer type T is required, the literal is a const value of T with
normal type `^const T`; the same literal can serve as different types in different
positions. Other scalar literals take the scalar type their position requires.
A bool literal requires bool. null is a pointer literal, not integer 0.

**Semantics**

Using an integer literal as T converts its exact value to T; it must fit T and is
never truncated. Operations whose operands are all integer literals fold at compile
time and give a literal ([literal folding](operators.md#整数リテラル)).

**Constraints**

A literal whose position fixes no type is invalid, except where
[operators](operators.md) or [binding inference](#spec-values-bindings) choose the size type.
An integer literal outside the required type's range is invalid.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-values-literals).

**Related**: [float literals](floating_point.md#spec-float-literals),
[operators](operators.md).

<a id="spec-values-constants"></a>

## SPEC-values-constants: Constants and array counts

Tags: value, constant, literal, array, lifetime

**Syntax**: `C name: T = literal`, `C name = integer literal`, fixed array `[N]T`.

**Types**: C with a type selects a const T target; its name expression is `^const T`.
C without a type names an integer literal: its name expression has
[literal type](#spec-values-literals), as the literal written in its place does.

**Semantics**

C with a type defines a scalar constant: integer, bool, null or float literal, checked
even when unused. Constant targets have program lifetime. C without a type has no
target and no storage; its value is checked even when unused. Array count N is a
positive integer literal, the name of a usize (u64) C constant, or the name of a C
without a type whose value is positive; it is not an evaluated expression.
[static_if](modules.md#spec-static-if) conditions compare C without a type.

**Constraints**

No aggregate C constants or compile-time execution. C without a type takes an integer
literal only; its name cannot be addressed or stored.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-values-constants).

**Related**: [layout](types-and-memory.md#spec-types-layout),
[name resolution](symbols-and-calls.md#spec-symbol-namespaces).
