# Fields, arrays, slices and strings


<a id="spec-aggregate-fields"></a>

## SPEC-aggregate-fields: Field paths

Tags: aggregate, field, storage, const, prefix

**Syntax**: `base.member.member`; a base that is not a name or a postfix expression is parenthesized.

**Types**

For a field declared F in record R:

| Base | Selected target | Normal expression type |
|---|---|---|
| `^R` | field value F | `^F` |
| `^const R` | field value (const F) | `^const F` |
| `^storage R` | field storage F | `^storage F` |
| `^storage const R` | field storage (const F) | `^storage const F` |

A base whose value is `*R` or `*[]T` is read and followed, one step: `p.f` selects the same field as `(*p).f`,
and its row is that of `^storage R`. The step comes from the type of the base; `**R` is not followed.

**Semantics**

The base is evaluated once; fields are selected left to right, each step applying
one automatic view. `s.a.b` and `(s.a).b` select the same target. Member names
belong to the record, not to locals.

**Constraints**

Except for that step through a pointer, no read, dereference or copy between steps. A value field gives no storage:
`&f().member` is invalid. `*p.member` dereferences the field `p.member`.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-aggregate-fields).

<a id="spec-aggregate-aref"></a>

## SPEC-aggregate-aref: Array, slice and pointer indexing

Tags: aggregate, array, slice, pointer, aref, bounds, trap

**Syntax**: `base[index]`.

**Types**

| Base | Index | Selected target | Normal expression type |
|---|---|---|---|
| `^[N]T` | unsigned integer | element value T | `^T` |
| `^storage [N]T` | unsigned integer | element storage T | `^storage T` |
| `^*T` | any integer | element storage T | `^storage T` |
| `^[]T` | unsigned integer | element storage T | `^storage T` |

Unsigned indexes widen to usize; a pointer's signed index widens to isize.

**Semantics**

Base, then index, are evaluated once. Array and slice indexes are checked against
N or len; out of range traps. Pointer indexing moves by `sizeof(T)` units without a
check. const propagates from array values/storage; `[]const T` and
`*const T` select const element storage.

**Constraints**

T must be complete. A slice or pointer held in storage is read first
([conversion](values-and-storage.md#spec-values-access)); fixed-array storage is indexed directly.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-aggregate-aref).

<a id="spec-aggregate-slices"></a>

## SPEC-aggregate-slices: Slice descriptors and shared elements

Tags: aggregate, slice, record, copy, const, lifetime

**Syntax**: type `[]T`, construction `[]T{len: count, data: pointer}`.

**Types**: a slice is a record with fields `len:usize` and `data:*T`, in that order.

**Semantics**

len counts elements; it proves neither allocation size nor lifetime. Copies copy
len/data only; elements are shared. Indexing selects element storage even from a value
descriptor. Descriptor and element lifetimes are independent.

**Constraints**

Fixed arrays and slices do not convert implicitly. Make a slice of array storage
`a` with `[]T{len: N, data: &a[0]}`. An empty slice has len 0 and
data null or a valid pointer.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-aggregate-slices).

<a id="spec-aggregate-subslice"></a>

## SPEC-aggregate-subslice: Subslice range and lifetime

Tags: aggregate, slice, subslice, bounds, trap, lifetime

**Syntax**: `subslice(s, start, end)`; s is `^[]T`, start and end unsigned integers.

**Semantics**

s, start and end are evaluated once in order. `start <= end <= len` is checked,
otherwise trap. The result has len end-start and data advanced by start elements;
nothing is copied. An empty range of a null slice keeps null.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-aggregate-subslice).

<a id="spec-aggregate-array-literals"></a>

## SPEC-aggregate-array-literals: Slice literals

Tags: aggregate, array, slice, literal, initialization, lifetime

**Syntax**: `[]T{e, ...}`; every element requires `^T`; the result is `^[]T`.

**Semantics**

Elements are evaluated and copied left to right into new storage that lives until
the end of the block evaluating the literal; each evaluation makes new storage.
`[]T` is an empty slice.

**Constraints**

A slice literal is not a fixed-array value. For array storage write
`let values: [3]i32 = zero([3]i32)` and assign its elements.

<a id="spec-aggregate-strings"></a>

## SPEC-aggregate-strings: String values, bytes and lifetime

Tags: aggregate, string, literal, slice, const, nul, lifetime

**Types**: a string literal is `^const []const char`.

**Semantics**

len is the decoded byte count; data points to immutable storage with program
lifetime. No NUL is appended; `"abc\0"` has len 4. Pointer equality is not content
comparison.

**Constraints**

`&"text"` is invalid. The data pointer is `"text".data`. C APIs that need a
terminator need an explicit `\0`.
