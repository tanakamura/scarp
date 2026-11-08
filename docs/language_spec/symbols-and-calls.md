# Names, function targets, calls and linkage


<a id="spec-symbol-namespaces"></a>

## SPEC-symbol-namespaces: Namespaces and shadowing

Tags: namespace, symbol, name, scope

**Semantics**

Each module ([modules](modules.md)) has one namespace per kind, shared by all its
files, in any order. A name resolves in the current module and its use bindings;
a path names a declaration of another module.

| Context | Resolution |
|---|---|
| Type | primitive, then T alias or R record/opaque of the module, or a path |
| Expression name | active local or parameter, then F/C/V of the module, or a path |
| Field member | the selected record type |

F, C and V share the expression namespace; T, R and the primitives share the type
namespace. Locals and parameters shadow F/C/V names. A call resolves its callee as
an ordinary expression.

**Constraints**

Unknown names and duplicate names in a module's namespace are invalid. Literal
words and path anchors are not names, and keywords do not name functions
([syntax](syntax-to-ast.md#予約語)).

<a id="spec-symbol-access"></a>

## SPEC-symbol-access: Function and external-data targets

Tags: symbol, function, storage, pointer, extern, lifetime

**Types**

A function F with signature S selects `storage S`, normally `^storage S`.
`&F` is `*S`. Dereferencing a function pointer selects `storage S`. A V,
`V name: T extern "sym"` or one the program defines ([SPEC-symbol-data](#spec-symbol-data)),
selects `storage T`.

**Semantics**

Functions and the V that the program defines live for the program; an extern V follows
its external definition. Naming a target reads nothing.

**Constraints**

No `@`, assignment or copy of a function body; no closures.

<a id="spec-symbol-data"></a>

## SPEC-symbol-data: Data that the program defines

Tags: symbol, storage, data, global, export, lifetime

**Syntax**: `V name: T`, `V name: T = literal`, either followed by `export "sym"`.

**Types**: the name selects `storage T`, as an extern V does.

**Semantics**

The program defines one object of T's size and alignment, which lives for the program
and is shared by every function and thread. Without a literal it starts as zero bytes:
integers and floats 0, bool false, pointers null, every field and element zero. With a
literal it starts with the literal's value, read as for `C name: T = literal`
([SPEC-values-constants](values-and-storage.md#spec-values-constants)). The value is in
the object before the program runs; no code runs to set it. Without export, C cannot name
the object. With export, C sees it as a data object under the symbol
([SPEC-symbol-linkage](#spec-symbol-linkage)).

**Constraints**

T has a size: not void, an opaque R, a fn type, a view or storage. T is not `const`; a
constant is a C. The literal is a scalar literal that matches T (integer, floating, bool
or null); a record, array, tuple or slice takes no literal and starts as zero. No other
initializer: no expression, string or call.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-symbol-data).

<a id="spec-call-evaluation"></a>

## SPEC-call-evaluation: Call typing, evaluation and copies

Tags: call, function, pointer, view, copy, evaluation-order

**Syntax**: `callee(arg, ...)`, where callee is a postfix expression: `f(a, b)`,
`(*fp)(a, b)`, `(*callback)(a)`.

**Types**

callee requires `^storage fn(A0, A1, ...) -> R`. Argument i requires `^Ai`.
A nonvoid call generates R, normally `^R`; a void call has no value.

| Callee | Type | Valid |
|---|---|---|
| function name f | `^storage fn()` | yes |
| fp of type `*fn()` | `^storage *fn()` | no; write `*fp` |
| `*fp` | `^storage fn()` | yes |
| `*cb` for storage cb | `^storage fn()` | yes |

**Semantics**

The callee is evaluated first, then each argument is evaluated and copied in order.
Parameters are storage. ret copies R into the caller's block. View arguments copy
access values only; slice arguments copy len/data. Recursion is allowed.

**Constraints**

Argument count and types must match; a function type with `...` takes more arguments
([SPEC-call-variadic](#spec-call-variadic)). No implicit dereference or conversion.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-call-evaluation).

<a id="spec-call-variadic"></a>

## SPEC-call-variadic: Calls of C functions with variable arguments

Tags: call, function, extern, variadic, abi

**Syntax**: `F name(p: T, ...) -> R extern "sym"`, the function type `fn(T, ...) -> R`.

**Types**

`...` ends the parameters and is part of the function type: `fn(*const char, ...) -> i32`
and `fn(*const char) -> i32` differ. A call gives the fixed arguments as usual, then any
number of further arguments. Each further argument has one of the types i32, u32, i64,
u64, isize, usize, f64, or a pointer type; C receives it as that type, since the C default
argument promotions leave these types unchanged. In that position an integer literal takes
the type a `let` without a type gives it (usize when it is 0 or more, isize when negative)
and a floating literal is f64.

**Semantics**

The further arguments are evaluated and copied after the fixed ones, left to right, and
passed as C passes the arguments of `...`: on x86-64 by the System V convention, with the
number of vector registers that carry arguments in al. What the callee reads is its own
contract, as for any extern function.

**Constraints**

Only an extern F and a function type have `...`; it is the last parameter. An F with a body
has a fixed list of parameters. A further argument of another type (bool, char, i8, u8, i16,
u16, f32, a record, array, tuple, slice or enum) is invalid: convert it with cvt. `null`
has no type there.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-call-variadic).

<a id="spec-symbol-linkage"></a>

## SPEC-symbol-linkage: C linkage

Tags: extern, export, linkage, symbol

**Syntax**: `F name(params) -> R extern "sym"`, `F name(params) -> R export "sym":` and a body,
`V name: T extern "sym"`, `V name: T [= literal] export "sym"`.

**Semantics**

extern declares a C function or data object by symbol; export makes a function or a V
that the program defines visible to C under the symbol. Only exported functions and data
are global in the object; other functions and data are local.

**Constraints**

A symbol name is a C identifier and appears in at most one extern or export of a program.
