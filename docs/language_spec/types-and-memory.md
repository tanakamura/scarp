# Types, identity, const and layout


<a id="spec-types-kinds"></a>

## SPEC-types-kinds: Type kinds and identity

Tags: type, identity, primitive, pointer, view, storage, alias

**Syntax**

| Kind | Form | Identity |
|---|---|---|
| Integer | `i8 u8 i16 u16 i32 u32 i64 u64` | width and signedness |
| Size integers | `usize`, `isize` | aliases of the pointer-width unsigned/signed integer (u64/i64) |
| Byte | `char` | alias of u8 |
| Boolean | `bool` | |
| Float | `f32`, `f64` | IEEE 754 binary32/binary64 |
| Record / opaque | `R Name` name | declaration |
| Union | `U Name` name | declaration |
| Tuple | `(A, B, ...)`, two elements or more | element types in order |
| Fixed array | `[N]T` | element type and count |
| Slice | `[]T` | element type |
| Pointer | `*P` | target type |
| View | `^X` | observed target type |
| Storage | `storage T` | stored type; not copyable |
| Const | `const T` | qualified type |
| Function | `fn(A, ...) -> R [attr(...)]` | parameters, result, attributes |
| No result | `void` | |

**Semantics**

Signed integers are two's complement. `T Name = type` is a transparent alias.
Distinct R or U declarations are distinct types even with equal fields; a tuple type has no
declaration and is the same type wherever its elements are the same.

**Constraints**

Storage is not a data type: no field, element, parameter or result of storage type,
and let binds T, not storage T. `*storage T` and data storage of a bare function type are invalid.
void is only a result type or `*void`'s target.

<a id="spec-types-records"></a>

## SPEC-types-records: Records and opaque types

Tags: type, struct, opaque, recursion, alias

**Syntax**

```scarp
R Vec3:
	x: f64
	y: f64
	z: f64

R Ray:
	origin: Vec3
	direction: Vec3

R AlignedWord attr(align(64)):
	value: u64

R File
T RayPtr = *Ray
```

**Semantics**

Fields have complete copyable data types, views included. Recursion through
pointers, views and slices is allowed. `R File` is opaque: only its name, pointers
and storage selection are usable.

**Constraints**

Duplicate fields, void fields, infinite by-value layouts and alias cycles are
invalid. Opaque records cannot be generated, copied, read, written, projected or measured.

<a id="spec-types-generics"></a>

## SPEC-types-generics: Generic records and functions

Tags: type, generic, inference

**Syntax**

```scarp
R Vec[T]:
	data: *T
	len: isize

F vec_at[T](v: *Vec[T], i: isize) -> *T:
	ret ptrcast(*T, element(v, i))

let tokens: Vec[Token] = vec_new(cvt(isize, sizeof(Token)))
```

**Semantics**

A type parameter is an opaque record inside its declaration. A generic declaration is checked
once and has one definition in the object; a type argument changes no generated code and no layout.
`Vec[A]` and `Vec[A]` are the same type; `Vec[A]` and `Vec[B]` are different records.

The type arguments of a call are found from the type its position requires, then from its
arguments left to right, the literals last. A record literal `Vec{...}` takes its arguments from
the type its position requires. Inference stays within the call: a later use decides nothing.

**Constraints**

`T` stands only behind a pointer, a view or a slice: `*T`, `^T`, `[]T`, `Vec[T]`. A parameter,
result, local or field of type `T`, `[N]T`, `sizeof(T)`, a read of `*p` and an index on `*T` or
`[]T` are invalid, since `T` has no size. Code that needs the size of an element takes it as an
ordinary argument. A generic function has no address and no C symbol. A type parameter
not found by inference, and a generic record named without arguments outside a record literal, are
invalid. An instance held by value inside an instance of the same record has no layout, whatever
the arguments; behind a pointer, a view or a slice it is valid, even when each level has a new
argument (`R Box[T]:` with `next: *Box[*T]`). No depth of instances is a limit.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-types-generics).

<a id="spec-types-enums"></a>

## SPEC-types-enums: Enums

Tags: type, enum, tagged-union, layout, generic

**Syntax**

```scarp
E Color:
	RED
	GREEN
	BLUE

E Shape:
	RECT(Rect)
	CIRCLE(Circle)
	EMPTY

E Option[T]:
	SOME(*T)
	NONE

let color = Color::RED
let shape = Shape::RECT(Rect{x: 0.0, y: 0.0, w: 2.0, h: 3.0})
```

**Semantics**

`E` declares a data type whose value is one of its variants. A variant has no data or one
datum of a complete copyable type; several data are a record. Variants are named through the
enum, with the enum's own path before them: `Color::RED`, `shapes::Shape::EMPTY`. A variant is
not an unqualified name, and `use` binds no variant. `pub E` makes its variants public.

`Shape::RECT(e)` makes a value and `e` takes the type of the datum as its required type. The
arguments of a generic enum are found as in a record literal, from the type the position
requires, and from `e`. `zero(E)` is the first variant with its datum all zero.

Each variant has the tag of its place in the declaration, from 0, stored as a `usize`. An enum
without data has size and alignment 8. Otherwise the alignment is the larger of 8 and the
largest alignment of the data; every datum stands at the same offset, 8 rounded up to the largest
alignment of the data; the size is that offset plus the largest size of the data, rounded up
to the alignment.

An enum without data supports `==`, `!=` and `cvt(usize, e)`. An enum with data supports neither,
and no integer converts to an enum. A datum is read only through
[match](control-flow.md#spec-flow-match).

**Constraints**

An enum without variants, duplicate variants, a `void` datum and an enum held by value in
itself are invalid (E0205); recursion through pointers, views and slices is allowed. `T` of a
generic enum stands only behind a pointer, a view or a slice, as in
[SPEC-types-generics](#spec-types-generics). A variant with data written without its
argument, and a variant without data given one, are invalid (E0501). A public enum naming a
private type is invalid, as a public record is. An enum with data cannot appear in an
`extern` or `export` signature (E0205); an enum without data appears as `usize`.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-types-enums).

<a id="spec-types-unions"></a>

## SPEC-types-unions: Unions

Tags: type, union, layout, abi, c

**Syntax**

```scarp
U Word:
	bits: u64
	value: f64
	bytes: [8]u8

U Wide attr(align(16)):
	word: u64

let w = Word{value: 1.0}
let z = zero(Word)
```

**Semantics**

`U` declares a union: a record whose fields all stand at offset 0. Its alignment is the largest
field alignment, or the align attribute; its size is the largest field size rounded up to the
alignment. Fields are named, read, written and addressed as record fields
([SPEC-aggregate-fields](aggregates.md#spec-aggregate-fields)).

Reading a field gives the bytes at offset 0, as many as the field's size, as a value of the
field's type, whichever field wrote them; the target is little-endian. Writing a field changes only its own bytes; the
other bytes keep their values. A union literal `U{f: e}` names exactly one field: that field holds
`e` and every other byte is zero. `zero(U)` is all zero bytes. A copy carries every byte of the
largest field. A union passes to and from C as the C union of the same fields, in the same order
([target ABI](../implementation_note/target-abi.md)). A union can take type parameters, as a
record does ([SPEC-types-generics](#spec-types-generics)).

**Constraints**

Every bit pattern of a field's bytes must be a value of its type, so a field is an integer, `char`,
`f32`, `f64`, a pointer (data or function), or an array, record, tuple or union made only of
these. `bool`, `const`, enums, views and slices are invalid fields (E0205). A union without
fields (`U Name` alone is not a declaration), duplicate fields, a union held by value in itself, and
a literal naming no field or more than one (E0503) are invalid. A union has no `==`.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-types-unions).

<a id="spec-types-tuples"></a>

## SPEC-types-tuples: Tuples

Tags: type, tuple, multiple-results, layout, generic

**Syntax**

```scarp
F divmod(a: i64, b: i64) -> (i64, i64):
	ret (a / b, a % b)

let q = divmod(17, 5)
let total = q.0 + q.1
let entry: (*Token, bool) = (token, true)
```

**Semantics**

`(A, B, ...)` with two elements or more is a tuple type: a record without a declaration whose
fields are named `0`, `1`, ... after the element types in order. Two tuple types with the same
element types are the same type. `(a, b, ...)` makes a tuple. Each element takes the
element type of the tuple type its position requires; without one, the tuple takes the types
of its elements, each inferred as `let` infers it: an integer constant is `u64`, or `i64` when
negative.

`e.0`, `e.1`, ... select an element as a field: everything [SPEC-aggregate-fields](aggregates.md#spec-aggregate-fields)
says of a field holds, so `t.1 = x` sets an element of a local and `p.0` follows a pointer `*(A, B)`.
After `.`, decimal digits are one index: `t.0.1` is `(t.0).1`, never a float. A function
gives several results by returning a tuple.

Layout, copying, `zero` and the calling convention are those of a record with the same fields
in the same order, so a tuple passes to and from C as the struct of those members.
`(T)` is a parenthesized type and `(e)` a parenthesized expression: there is no tuple of one
element and no empty tuple.

A tuple may hold `*T` of a type parameter, and the type arguments of a generic call are found
through it as through a generic record. A tuple argument checked before its parameter's type is
known takes the types of its own elements.

**Constraints**

An element type is a complete copyable data type: `void`, `storage T`, a function type, an
opaque record and a type parameter by value are invalid (E0205). An index at or past the
element count is an unknown field (E0503); an index with a leading zero is a syntax error
(E0201). A tuple whose element type is not inferred (a float literal, `null`, `nan`, `inf`,
without a tuple type from the position) is invalid (E0205). Tuples have no `==`, as records have none.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-types-tuples).

<a id="spec-types-layout"></a>

## SPEC-types-layout: Layout, sizeof and alignof

Tags: type, layout, alignment, sizeof, alignof, attribute

**Syntax**: `sizeof(T)`, `alignof(T)`, `R Name attr(align(N)):`, `U Name attr(align(N)):`.

**Semantics**

Fields keep declaration order. Each field is placed at the cursor rounded up to its
alignment; record alignment is the largest field alignment or the align attribute;
the size is rounded up to the alignment. A union places every field at 0
([SPEC-types-unions](#spec-types-unions)). An array is N times its element. Padding is
unspecified and not part of copies. Integer sizes are their widths/8; bool and char
are 1 byte; f32/f64 are 4/8. sizeof/alignof give usize and evaluate nothing.
Target details: [target ABI](../implementation_note/target-abi.md).

**Constraints**

align N is a power of two at least the largest field alignment, only on record and union
definitions. sizeof/alignof reject void, opaque and function types.

<a id="spec-types-const"></a>

## SPEC-types-const: Const, observation and qualification

Tags: type, const, copy, pointer, view, slice

**Syntax**: `const T`, `storage const T`, `*const T`, `const *T`, `const ^T`, `^const T`.

**Semantics**

const forbids rewriting its target; repeated const is one const. `^storage const T`
allows `@` but not assignment. Whole-value writeability follows record fields and array
elements, not pointer, view or slice targets. A copy's outer const comes from its
destination, so a const source initializes a non-const value. Adding const to the
immediate target is allowed:

| Allowed | Rejected |
|---|---|
| `*T` → `*const T` | the reverse |
| `^T` → `^const T` | the reverse |
| `^storage T` → `^storage const T` | the reverse |
| `[]T` → `[]const T` | `**T` → `**const T` |

**Constraints**

const qualifies data types, not storage: write `storage const T`.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-types-const).
