# Isolated specification examples

Tags: specification, example, conformance, index

These examples isolate selected adopted rules rather than demonstrate a complete
application. They illustrate rules of the [language specification](../../docs/language_spec/README.md).
Expected outcomes come from the specification, independently of
current compiler acceptance. Do not turn a valid example into ng or add an
implementation exemption because a compiler rejects it.

## Layout and metadata

Primary cases use `examples/specs/<spec-name>/{ok,ng}-<number>.scarp`, where
`<spec-name>` is the basename of the canonical specification document. Numbering
starts at 0 independently for ok and ng within each directory. Case numbers are
addresses, not a requirement that every ok has an ng with the same number. An
explicit Pair field identifies a deliberate comparison. Keep existing numbers
stable when adding cases. Not every specification section needs a code example.
When adding a case, update this rule index and the owner's example link; keep the
source header as the authoritative expectation rather than copying case code into documentation.

Every primary source has a machine-readable comment header:

```text
# Spec: SPEC-values-access
# Kind: program
# Expect: run
# Syntax: accept
# Tags: storage, get, integer
# Focus: Arithmetic reads storage.
# Pair: ng-0.scarp
```

| Field | Meaning |
|---|---|
| Spec | One canonical SPEC ID; its owner document matches the directory |
| Kind: program | A complete program: its entry file, with the module files it names next to it |
| Kind: fragment | Top-level declarations without main, checked but not linked |
| Expect: run | Must check, compile, link and terminate with exit 0; assertions are in the source |
| Expect: check | Must pass check; use for declaration-only, nonterminating or external-signature examples without an execution claim |
| Expect: reject | Must fail check; no diagnostic code/message is prescribed by the example |
| Expect: trap | Must check/compile/link, then terminate abnormally or with nonzero status; signal and exit code are not prescribed |
| Syntax | Grammar expectation: accept or reject; semantic ng cases can be syntax-valid |
| Tags / Focus | Search terms and the one behavior this case distinguishes |
| Pair | Optional opposite-prefix source in the same directory |
| Companion | Optional local C source linked with a program; supplies the external API's actual types/layout, not extra SCARP semantics |

Supporting module files have `Kind: fixture-entry` (a child module's `lib.scarp`) or
`Kind: fixture-fragment` (a source fragment). They are dependencies, not independent
examples: they are checked only through the numbered entry that names them.

ok cases are valid uses; ng cases intentionally violate a rule or exercise a
mandatory runtime trap. A trap case evaluates the operation and then returns 0 if
it continues, so an ordinary numerical result cannot itself look like a trap.
Timeouts, compiler crashes and link failures do not satisfy rejection/trap expectations.
No example executes an operation whose only specified result is undefined behavior.
In particular, get-view snapshots and live references after mutation are not
assumed interchangeable: explicit let copies establish fixed values.

The union C case uses [types-and-memory/unions.c](types-and-memory/unions.c). The returns_twice cases share [attributes/returns_twice.c](attributes/returns_twice.c). Its system header
defines the jump buffer; SCARP refers to opaque external storage and calls
_setjmp directly while the saving invocation remains live. Earlier operand side
effects occur once. No expired-frame jump or read of changed, unreinitialized
local storage is executed as a test. Lifetime cases return access to caller-owned
targets; they do not assume returning an access value prolongs a callee local.

## Run the cases

```sh
python3 tests/spec_examples.py --validate-only
make spec_examples_metadata-test
python3 tests/spec_examples.py --compiler out/scarpc --report out/spec-examples/go.json
python3 tests/spec_examples.py --compiler out/scarpc --case values-and-storage/ok-0 --case values-and-storage/ng-0
make spec_examples-test
```

The semantic runner is strict: any mismatch exits nonzero and is retained in the
JSON report, with SPEC ID, source hashes, exact tool identity, commands and
diagnostics. It does not skip known implementation gaps. `make spec_examples-test`
runs it as part of `make test`.
Pass another exact executable with --compiler to compare implementations.
Every runner mode first checks index coverage, case links, indexed Kind/Expect/Focus,
canonical rule links, anchors, summary counts, and the corresponding SPEC section's
backlink. `--validate-only` performs these checks without either compiler.
`make spec_examples_metadata-test` exercises missing/stale/duplicate rows, misplaced
backlinks and portable support-page generation.

## Search

```sh
rg -l '^# Spec: SPEC-values-access$' examples/specs
rg -n '^# (Kind|Expect|Focus):' examples/specs/aggregates
rg -l '^# Expect: trap$' examples/specs
```

## Directory map

| Directory / specification | Focus |
|---|---|
| [aggregates](../../docs/language_spec/aggregates.md) | Value/storage field and element selection, index domains, descriptors, bounds and subslices |
| [attributes](../../docs/language_spec/attributes.md) | Live returns_twice resumption with a C-provided jump buffer; inline expansion |
| [control-flow](../../docs/language_spec/control-flow.md) | Defer at block exits, reinitialization, loop control and return reachability |
| [expressions](../../docs/language_spec/expressions.md) | Operand/argument observation, set-target ordering, integer conversions and short-circuiting |
| [floating_point](../../docs/language_spec/floating_point.md) | Rounding before range checks, NaN comparisons and conversion traps, literal spelling |
| [memory](../../docs/language_spec/memory.md) | Pointer/slice distinction, caller-owned pointer/view/slice target lifetimes and fences between threads |
| [modules](../../docs/language_spec/modules.md) | self/root/super paths, use aliases, visibility and source fragments |
| [symbols-and-calls](../../docs/language_spec/symbols-and-calls.md) | Explicit function-pointer dereference for call, data the program defines, calls with ... |
| [types-and-memory](../../docs/language_spec/types-and-memory.md) | Immediate pointee const addition versus removal |
| [values-and-storage](../../docs/language_spec/values-and-storage.md) | Direct values versus storage, view creation/suppression, copying and constant lifetime |

Primary cases: **202**; supporting module files: **13**; selected SPEC rules: **40**.

## Rule index

The file headers are the source of truth for case metadata; this index links to
each isolated case. All current cases are syntax-valid, including their semantic
rejection examples. The Syntax field keeps future lexical/grammar examples distinct.

<a id="spec-aggregate-aref"></a>

### SPEC-aggregate-aref: Array, slice and pointer indexing

Canonical rule: [SPEC-aggregate-aref](../../docs/language_spec/aggregates.md#spec-aggregate-aref).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [aggregates/ok-0](aggregates/ok-0.scarp) | program | run | Index array storage directly and read the selected element. |
| [aggregates/ok-1](aggregates/ok-1.scarp) | program | run | Indexing a fixed-array value already yields an element value view. |
| [aggregates/ok-2](aggregates/ok-2.scarp) | program | run | Pointer indexing requires an i64 index. |
| [aggregates/ok-3](aggregates/ok-3.scarp) | program | run | Indexing reads a stored slice descriptor to select element storage. |
| [aggregates/ok-4](aggregates/ok-4.scarp) | program | run | A slice value still selects writable element storage. |
| [aggregates/ng-0](aggregates/ng-0.scarp) | program | reject | get on an array base selects a value whose elements cannot be set. |
| [aggregates/ng-1](aggregates/ng-1.scarp) | fragment | reject | An element projected from a generated array is not storage for get. |
| [aggregates/ng-2](aggregates/ng-2.scarp) | program | reject | A stored value that is not an array, slice or pointer cannot be indexed. |
| [aggregates/ng-3](aggregates/ng-3.scarp) | program | trap | An out-of-bounds fixed-array index requires a runtime trap. |
| [aggregates/ng-4](aggregates/ng-4.scarp) | program | trap | A slice index equal to len requires a runtime trap. |
| [aggregates/ng-8](aggregates/ng-8.scarp) | program | trap | A loop bound one past the array leaves its index checked: the last turn traps. |
| [aggregates/ng-9](aggregates/ng-9.scarp) | program | trap | A masked index the array does not cover stays checked: i & 3 reaches 3 in an array of 3. |

<a id="spec-aggregate-fields"></a>

### SPEC-aggregate-fields: Field paths

Canonical rule: [SPEC-aggregate-fields](../../docs/language_spec/aggregates.md#spec-aggregate-fields).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [aggregates/ok-6](aggregates/ok-6.scarp) | program | run | A value field can be returned directly. |
| [aggregates/ok-7](aggregates/ok-7.scarp) | program | run | A field selected through a pointer follows the pointer, and a stored pointer is read first. |
| [aggregates/ng-5](aggregates/ng-5.scarp) | fragment | reject | A field follows one pointer, not a pointer to a pointer. |
| [aggregates/ng-6](aggregates/ng-6.scarp) | fragment | reject | A field follows only a pointer to a record or slice. |

<a id="spec-aggregate-slices"></a>

### SPEC-aggregate-slices: Slice descriptors and shared elements

Canonical rule: [SPEC-aggregate-slices](../../docs/language_spec/aggregates.md#spec-aggregate-slices).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [aggregates/ok-5](aggregates/ok-5.scarp) | program | run | record constructs a slice descriptor with explicit len and data. |

<a id="spec-aggregate-subslice"></a>

### SPEC-aggregate-subslice: Subslice range and lifetime

Canonical rule: [SPEC-aggregate-subslice](../../docs/language_spec/aggregates.md#spec-aggregate-subslice).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [aggregates/ok-8](aggregates/ok-8.scarp) | program | run | Subslice is half-open and shares element storage. |
| [aggregates/ng-7](aggregates/ng-7.scarp) | program | trap | A subslice end beyond the source len requires a runtime trap. |

<a id="spec-attribute-validation"></a>

### SPEC-attribute-validation: Attribute syntax and validation

Canonical rule: [SPEC-attribute-validation](../../docs/language_spec/attributes.md#spec-attribute-validation).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [attributes/ok-2](attributes/ok-2.scarp) | program | run | align sets a record's alignment. |

<a id="spec-attribute-returns-twice"></a>

### SPEC-attribute-returns-twice: Multiple returns from one call

Canonical rule: [SPEC-attribute-returns-twice](../../docs/language_spec/attributes.md#spec-attribute-returns-twice).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [attributes/ok-0](attributes/ok-0.scarp) | program | run | A second return resumes the same live call and initializes its result again. |
| [attributes/ok-1](attributes/ok-1.scarp) | program | run | A second return preserves a previously evaluated operand without repeating its side effect. |

<a id="spec-attribute-inline"></a>

### SPEC-attribute-inline: Inline expansion

Canonical rule: [SPEC-attribute-inline](../../docs/language_spec/attributes.md#spec-attribute-inline).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [attributes/ok-3](attributes/ok-3.scarp) | program | run | An inline call gives the call's result: arguments once, left to right, copied to the parameters; ret leaves the expansion from inside a loop. |
| [attributes/ok-4](attributes/ok-4.scarp) | program | run | Names in an inline body resolve where the callee is defined: its module's private names, never the caller's locals of the same names. |
| [attributes/ok-5](attributes/ok-5.scarp) | program | run | Each expansion has its own locals and defer bodies, and its ret runs the callee's bodies, not the caller's; the body can call itself without inline. |
| [attributes/ok-6](attributes/ok-6.scarp) | program | run | An inline call of a noreturn function does not continue: nothing after it is evaluated. |
| [attributes/ok-7](attributes/ok-7.scarp) | program | run | inline is a keyword only before a name; elsewhere it names a value, and a function with attr(inline) is an ordinary function to plain calls and pointers. |
| [attributes/ok-8](attributes/ok-8.scarp) | program | run | A parameter is a new local of the expansion even when the caller has a local of the same name: the argument reads the caller's local, and writes to the parameter leave the caller's local unchanged. |
| [attributes/ok-9](attributes/ok-9.scarp) | program | run | A generic F can be inline; its expansion takes the type arguments a call would, and is an operand like a call, under * on both sides of an assignment. |
| [attributes/ng-0](attributes/ng-0.scarp) | program | reject | An inline call of an F without attr(inline) is an error: both the call and the callee are marked. |
| [attributes/ng-1](attributes/ng-1.scarp) | program | reject | Inline calls that lead back to their caller are an error; the expansion would contain itself. |
| [attributes/ng-2](attributes/ng-2.scarp) | program | reject | inline belongs to an F with a body; an extern function cannot have it. |
| [attributes/ng-3](attributes/ng-3.scarp) | program | reject | inline is not part of a fn type. |
| [attributes/ng-4](attributes/ng-4.scarp) | program | reject | inline cannot be combined with returns_twice. |
| [attributes/ng-5](attributes/ng-5.scarp) | program | reject | An extern function cannot be expanded: an inline call names an F with a body and attr(inline). |
| [attributes/ng-6](attributes/ng-6.scarp) | program | trap | A run-time check in an expansion traps as in the call. |

<a id="spec-call-evaluation"></a>

### SPEC-call-evaluation: Call typing, evaluation and copies

Canonical rule: [SPEC-call-evaluation](../../docs/language_spec/symbols-and-calls.md#spec-call-evaluation).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [symbols-and-calls/ok-0](symbols-and-calls/ok-0.scarp) | program | run | Dereference a function pointer to select the function storage required by call. |
| [symbols-and-calls/ng-0](symbols-and-calls/ng-0.scarp) | fragment | reject | call does not implicitly dereference a function pointer. |

<a id="spec-call-variadic"></a>

### SPEC-call-variadic: Calls of C functions with variable arguments

Canonical rule: [SPEC-call-variadic](../../docs/language_spec/symbols-and-calls.md#spec-call-variadic).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [symbols-and-calls/ok-3](symbols-and-calls/ok-3.scarp) | program | run | A call of an extern F with ... passes each further argument as C receives it: integers, f64 and pointers, past the registers and through a function pointer. |
| [symbols-and-calls/ng-2](symbols-and-calls/ng-2.scarp) | program | reject | A further argument of a type that C would promote (u8 here) is invalid; convert it with cvt. |
| [symbols-and-calls/ng-3](symbols-and-calls/ng-3.scarp) | program | reject | A further argument needs a type that C receives; null has none there. |
| [symbols-and-calls/ng-4](symbols-and-calls/ng-4.scarp) | program | reject | ... is part of the function type: a pointer to a function with ... is not a pointer to one without it. |

<a id="spec-symbol-data"></a>

### SPEC-symbol-data: Data that the program defines

Canonical rule: [SPEC-symbol-data](../../docs/language_spec/symbols-and-calls.md#spec-symbol-data).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [symbols-and-calls/ok-1](symbols-and-calls/ok-1.scarp) | program | run | A V the program defines starts as zero or as its literal, and keeps what any function writes for the whole program. |
| [symbols-and-calls/ok-2](symbols-and-calls/ok-2.scarp) | program | run | export makes a V the program defines a C data object under its symbol; C reads and writes the same storage. |
| [symbols-and-calls/ng-1](symbols-and-calls/ng-1.scarp) | program | reject | A V the program defines is writable storage; a const type there is invalid, since a constant is a C. |
| [symbols-and-calls/ng-5](symbols-and-calls/ng-5.scarp) | program | reject | A record takes no literal; a V of a record type starts as zero only. |

<a id="spec-expression-bool"></a>

### SPEC-expression-bool: Boolean operators

Canonical rule: [SPEC-expression-bool](../../docs/language_spec/expressions.md#spec-expression-bool).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [expressions/ok-5](expressions/ok-5.scarp) | program | run | land and lor skip an unnecessary right-hand call. |
| [expressions/ng-1](expressions/ng-1.scarp) | program | reject | An integer is not implicitly a bool condition. |

<a id="spec-expression-evaluation"></a>

### SPEC-expression-evaluation: Operand evaluation and observation

Canonical rule: [SPEC-expression-evaluation](../../docs/language_spec/expressions.md#spec-expression-evaluation).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [expressions/ok-6](expressions/ok-6.scarp) | program | run | Observe the left arithmetic operand before the right operand changes storage. |
| [expressions/ok-7](expressions/ok-7.scarp) | program | run | Copy an earlier scalar argument before evaluating a later argument with side effects. |
| [expressions/ok-8](expressions/ok-8.scarp) | program | run | Fix the selected set target before the right-hand side redirects its source pointer. |

<a id="spec-expression-integers"></a>

### SPEC-expression-integers: Typed integer operators and conversions

Canonical rule: [SPEC-expression-integers](../../docs/language_spec/expressions.md#spec-expression-integers).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [expressions/ok-0](expressions/ok-0.scarp) | program | run | cvt names the destination before the source. |
| [expressions/ok-1](expressions/ok-1.scarp) | program | run | Explicit widening sign-extends a signed source before arithmetic. |
| [expressions/ok-2](expressions/ok-2.scarp) | program | run | Narrow integer conversion truncates modulo the destination width. |
| [expressions/ok-3](expressions/ok-3.scarp) | program | run | Unsigned addition wraps at the declared width. |
| [expressions/ok-4](expressions/ok-4.scarp) | program | run | A negative shift count uses its unsigned bit pattern modulo width. |
| [expressions/ok-9](expressions/ok-9.scarp) | program | run | Division by a constant truncates toward zero and the remainder keeps the dividend's sign, as by a run-time divisor. |
| [expressions/ok-10](expressions/ok-10.scarp) | program | run | The quotient and remainder of the same operands truncate toward zero together: a == a / b * b + a % b. |
| [expressions/ng-2](expressions/ng-2.scarp) | program | trap | Signed MIN % -1 traps even beside MIN / -1 of the same operands. |
| [expressions/ng-0](expressions/ng-0.scarp) | program | reject | Integer-to-integer cvt rejects a rounding suffix. |

<a id="spec-float-nan"></a>

### SPEC-float-nan: NaN and exceptional arithmetic

Canonical rule: [SPEC-float-nan](../../docs/language_spec/floating_point.md#spec-float-nan).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [floating_point/ok-3](floating_point/ok-3.scarp) | program | run | With a NaN operand != is true and every other comparison false, as a branch and as a value. |

<a id="spec-float-conversions"></a>

### SPEC-float-conversions: Explicit conversion and rounding suffixes

Canonical rule: [SPEC-float-conversions](../../docs/language_spec/floating_point.md#spec-float-conversions).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [floating_point/ok-0](floating_point/ok-0.scarp) | program | run | Explicit conversion modes distinguish truncation, ties-to-even and upward rounding. |
| [floating_point/ok-1](floating_point/ok-1.scarp) | program | run | Range checking follows rounding: -0.5 to u8 under rtz yields zero. |
| [floating_point/ok-4](floating_point/ok-4.scarp) | program | run | A u64 converts to f64 rounding to nearest whatever bounds a mask or a remainder puts on it, above 2^63 too. |
| [floating_point/ng-0](floating_point/ng-0.scarp) | program | trap | Converting NaN to an integer traps. |
| [floating_point/ng-1](floating_point/ng-1.scarp) | program | trap | Rounding -0.5 downward gives -1, which cannot fit u8. |

<a id="spec-float-literals"></a>

### SPEC-float-literals: Types and literal values

Canonical rule: [SPEC-float-literals](../../docs/language_spec/floating_point.md#spec-float-literals).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [floating_point/ok-2](floating_point/ok-2.scarp) | fragment | check | A floating literal has a floating token spelling. |
| [floating_point/ng-2](floating_point/ng-2.scarp) | fragment | reject | An integer literal is not reinterpreted as a floating literal. |

<a id="spec-flow-defer"></a>

### SPEC-flow-defer: Defer

Canonical rule: [SPEC-flow-defer](../../docs/language_spec/control-flow.md#spec-flow-defer).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [control-flow/ok-0](control-flow/ok-0.scarp) | program | run | Bodies run the last first at the end of their block, and a ret that leaves two blocks runs the inner block's bodies first. |
| [control-flow/ok-1](control-flow/ok-1.scarp) | program | run | break and continue run the bodies given in that iteration; a defer that control did not reach gives nothing. |
| [control-flow/ok-10](control-flow/ok-10.scarp) | program | run | ret e evaluates e and copies the result before the bodies run, so a body that changes the returned local does not change the result. |
| [control-flow/ok-11](control-flow/ok-11.scarp) | program | run | A body runs at each exit of its block; a string and a subslice in it give the same value at every exit. |
| [control-flow/ng-0](control-flow/ng-0.scarp) | program | reject | A defer body cannot ret. |
| [control-flow/ng-1](control-flow/ng-1.scarp) | program | reject | break in a defer body cannot leave a while outside the body. |
| [control-flow/ng-2](control-flow/ng-2.scarp) | program | reject | The body names the locals of the defer statement's position; a let after it is not one of them. |
| [control-flow/ng-5](control-flow/ng-5.scarp) | program | reject | continue in a defer body needs a while inside the body. |

<a id="spec-flow-lifetime"></a>

### SPEC-flow-lifetime: Scope exit

Canonical rule: [SPEC-flow-lifetime](../../docs/language_spec/control-flow.md#spec-flow-lifetime).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [control-flow/ok-2](control-flow/ok-2.scarp) | program | run | A while body is entered anew each iteration: its let starts a new lifetime, and the body's defer reads that iteration's local at the iteration's end. |

<a id="spec-flow-reachability"></a>

### SPEC-flow-reachability: Control-flow graph and function results

Canonical rule: [SPEC-flow-reachability](../../docs/language_spec/control-flow.md#spec-flow-reachability).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [control-flow/ok-3](control-flow/ok-3.scarp) | fragment | check | A literal true condition removes the missing-return edge. |
| [control-flow/ok-5](control-flow/ok-5.scarp) | fragment | check | A nonvoid infinite while true loop is valid without a return; only check it. |
| [control-flow/ng-3](control-flow/ng-3.scarp) | fragment | reject | A named true constant is not a literal condition for CFG edge pruning. |
| [control-flow/ng-6](control-flow/ng-6.scarp) | program | reject | Unreachable code still undergoes name and type checks. |

<a id="spec-flow-structured"></a>

### SPEC-flow-structured: Blocks, if, while and return

Canonical rule: [SPEC-flow-structured](../../docs/language_spec/control-flow.md#spec-flow-structured).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [control-flow/ok-4](control-flow/ok-4.scarp) | program | run | continue rechecks the innermost while condition and break leaves that loop. |
| [control-flow/ng-4](control-flow/ng-4.scarp) | program | reject | break requires an enclosing while. |

<a id="spec-flow-match"></a>

### SPEC-flow-match: Match

Canonical rule: [SPEC-flow-match](../../docs/language_spec/control-flow.md#spec-flow-match).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [control-flow/ok-6](control-flow/ok-6.scarp) | program | run | Matching a value binds a copy of the datum. |
| [control-flow/ok-7](control-flow/ok-7.scarp) | program | run | Matching a pointer binds a pointer to the datum, so match &s writes the local. |
| [control-flow/ok-8](control-flow/ok-8.scarp) | program | run | A match whose cases all return ends the function, and its bodies do not fall through. |
| [control-flow/ok-9](control-flow/ok-9.scarp) | program | run | break and continue in a case apply to the enclosing while, and a case may leave out its binding. |
| [control-flow/ng-7](control-flow/ng-7.scarp) | fragment | reject | Cases that leave a variant out need else. |
| [control-flow/ng-8](control-flow/ng-8.scarp) | fragment | reject | A pointer to a pointer to an enum is not matched. |
| [control-flow/ng-9](control-flow/ng-9.scarp) | fragment | reject | else after every variant is invalid. |
| [control-flow/ng-10](control-flow/ng-10.scarp) | fragment | reject | A variant has one case. |
| [control-flow/ng-11](control-flow/ng-11.scarp) | fragment | reject | A variant without data binds nothing. |
| [control-flow/ng-12](control-flow/ng-12.scarp) | fragment | reject | A case names a variant of the matched enum. |
| [control-flow/ng-13](control-flow/ng-13.scarp) | fragment | reject | Only an enum is matched. |
| [control-flow/ng-14](control-flow/ng-14.scarp) | program | trap | A tag that is no variant traps in a match without else. |

<a id="spec-memory-lifetime"></a>

### SPEC-memory-lifetime: Target and access-value lifetimes

Canonical rule: [SPEC-memory-lifetime](../../docs/language_spec/memory.md#spec-memory-lifetime).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [memory/ok-1](memory/ok-1.scarp) | program | run | A returned pointer remains usable while its caller-owned target is alive. |
| [memory/ok-2](memory/ok-2.scarp) | program | run | Returning a local slice descriptor copies metadata pointing at still-live caller storage. |
| [memory/ok-3](memory/ok-3.scarp) | program | run | Returning a copied view preserves access to the caller-owned value, not a callee local. |

<a id="spec-memory-pointers"></a>

### SPEC-memory-pointers: Pointer operations and conversions

Canonical rule: [SPEC-memory-pointers](../../docs/language_spec/memory.md#spec-memory-pointers).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [memory/ok-0](memory/ok-0.scarp) | program | run | ptrcast accepts the string data pointer, not its slice descriptor. |
| [memory/ok-7](memory/ok-7.scarp) | program | run | A read through a pointer sees the last write to its place, made through another pointer or in a call. |
| [memory/ok-8](memory/ok-8.scarp) | program | run | cvt(usize, p) is the address p holds: fields and offset differ by their bytes, and null is 0. |
| [memory/ng-0](memory/ng-0.scarp) | program | reject | A string slice is not a data pointer for ptrcast. |
| [memory/ng-1](memory/ng-1.scarp) | fragment | reject | A pointer converts only to usize, never to a narrower integer. |
| [memory/ng-2](memory/ng-2.scarp) | fragment | reject | No integer converts to a pointer. |

<a id="spec-memory-sharing"></a>

### SPEC-memory-sharing: Memory shared between threads

Canonical rule: [SPEC-memory-sharing](../../docs/language_spec/memory.md#spec-memory-sharing).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [memory/ok-4](memory/ok-4.scarp) | program | run | The writer stores the data, wmb, then the flag; the reader waits for the flag with rmb in the loop, then rmb, and reads all the data. |
| [memory/ok-5](memory/ok-5.scarp) | program | run | rmb, wmb and mb are statements wherever a statement stands; elsewhere the words are ordinary names. |
| [memory/ok-6](memory/ok-6.scarp) | program | run | No access of shared memory moves across a call; four threads add to a counter under a pthread mutex, with no fence, and no addition is lost. |

<a id="spec-module-composition"></a>

### SPEC-module-composition: Compilation units, modules and source fragments

Canonical rule: [SPEC-module-composition](../../docs/language_spec/modules.md#spec-module-composition).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [modules/ok-2](modules/ok-2.scarp) | program | run | source fragments share private declarations within one module. |
| [modules/ng-2](modules/ng-2.scarp) | program | reject | Declarations in different fragments of one module may not duplicate a name. |

<a id="spec-static-if"></a>

### SPEC-static-if: Conditional items and statements

Canonical rule: [SPEC-static-if](../../docs/language_spec/modules.md#spec-static-if).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [modules/ok-8](modules/ok-8.scarp) | program | run | At item position the first branch whose condition holds supplies the items, and branches may declare the same name. |
| [modules/ok-9](modules/ok-9.scarp) | program | run | A chosen mod and use act as if written outside the static_if; the files of a branch not chosen are not read. |
| [modules/ok-10](modules/ok-10.scarp) | program | run | At statement position the chosen statements stand in the enclosing block, so a let in them is visible after the static_if; a branch not chosen is not checked. |
| [modules/ng-9](modules/ng-9.scarp) | fragment | reject | An item-position condition cannot use a C declared in another static_if branch. |
| [modules/ng-10](modules/ng-10.scarp) | fragment | reject | A condition compares C without a type; a C with a type is a value of that type, not an integer constant. |
| [modules/ng-11](modules/ng-11.scarp) | fragment | reject | A condition is a bool constant; an integer constant alone is not one. |
| [modules/ng-12](modules/ng-12.scarp) | fragment | reject | The lets of a branch that is not chosen do not exist. |
| [modules/ok-11](modules/ok-11.scarp) | program | run | A condition reaches a C through a mod and a use read outside every static_if, by path or by alias. |
| [modules/ng-13](modules/ng-13.scarp) | program | reject | A condition cannot reach a C through a mod read in another static_if branch, though the branch is chosen. |
| [modules/ng-14](modules/ng-14.scarp) | program | reject | A condition sees only the C visible where it is written; a private C of a child is not. |
| [modules/ng-15](modules/ng-15.scarp) | program | reject | A condition cannot reach a C through a use read in another static_if branch, though the branch is chosen. |

That a branch not chosen is still read for syntax, and that `unit` is not an item of a
branch, is checked by `tests/syntax_recovery.py`.

<a id="spec-module-paths"></a>

### SPEC-module-paths: Paths

Canonical rule: [SPEC-module-paths](../../docs/language_spec/modules.md#spec-module-paths).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [modules/ok-6](modules/ok-6.scarp) | program | run | self, root and a one-level super anchor resolve explicit module locations. |
| [modules/ng-6](modules/ng-6.scarp) | program | reject | super cannot resolve above the program root. |
| [modules/ng-7](modules/ng-7.scarp) | program | reject | An unqualified child-module name does not search the parent module. |

<a id="spec-module-use"></a>

### SPEC-module-use: Private name aliases

Canonical rule: [SPEC-module-use](../../docs/language_spec/modules.md#spec-module-use).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [modules/ok-4](modules/ok-4.scarp) | program | run | A renamed function use is available throughout the module, even before the directive. |
| [modules/ok-5](modules/ok-5.scarp) | program | run | A module alias resolves the original child module and its public function. |
| [modules/ok-7](modules/ok-7.scarp) | program | run | A private use alias can be used inside its defining module. |
| [modules/ng-4](modules/ng-4.scarp) | program | reject | A use alias cannot collide with an existing declaration in the same namespace. |
| [modules/ng-5](modules/ng-5.scarp) | program | reject | use does not load an undeclared module even when its files exist. |
| [modules/ng-8](modules/ng-8.scarp) | program | reject | A private use alias is not a public re-export to its parent. |

<a id="spec-module-visibility"></a>

### SPEC-module-visibility: Private, pub and exposed types

Canonical rule: [SPEC-module-visibility](../../docs/language_spec/modules.md#spec-module-visibility).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [modules/ok-0](modules/ok-0.scarp) | program | run | A parent can call a public declaration in its child module. |
| [modules/ok-1](modules/ok-1.scarp) | program | run | A descendant may access a private ancestor declaration through root. |
| [modules/ok-3](modules/ok-3.scarp) | program | run | A public member behind a public intermediate module is reachable. |
| [modules/ng-0](modules/ng-0.scarp) | program | reject | A parent cannot call a private declaration in its child module. |
| [modules/ng-1](modules/ng-1.scarp) | program | reject | A sibling cannot call another module's private declaration. |
| [modules/ng-3](modules/ng-3.scarp) | program | reject | A public member does not bypass a private intermediate module. |

<a id="spec-types-enums"></a>

### SPEC-types-enums: Enums

Canonical rule: [SPEC-types-enums](../../docs/language_spec/types-and-memory.md#spec-types-enums).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [types-and-memory/ok-4](types-and-memory/ok-4.scarp) | program | run | An enum without data compares and converts to its tag, numbered from 0. |
| [types-and-memory/ok-5](types-and-memory/ok-5.scarp) | program | run | An enum holds a usize tag and every datum at one offset rounded to the largest data alignment. |
| [types-and-memory/ok-6](types-and-memory/ok-6.scarp) | program | run | An enum may hold itself through a pointer. |
| [types-and-memory/ok-7](types-and-memory/ok-7.scarp) | program | run | A generic enum takes its arguments from the position, then from the datum. |
| [types-and-memory/ng-9](types-and-memory/ng-9.scarp) | fragment | reject | An enum with data has no ==. |
| [types-and-memory/ng-10](types-and-memory/ng-10.scarp) | fragment | reject | An enum held by value in itself has no layout. |
| [types-and-memory/ng-11](types-and-memory/ng-11.scarp) | fragment | reject | A variant is named through its enum. |
| [types-and-memory/ng-12](types-and-memory/ng-12.scarp) | fragment | reject | T of a generic enum stands behind a pointer. |
| [types-and-memory/ng-13](types-and-memory/ng-13.scarp) | fragment | reject | A variant with data needs its argument. |
| [types-and-memory/ng-14](types-and-memory/ng-14.scarp) | fragment | reject | A variant without data takes no argument. |
| [types-and-memory/ng-15](types-and-memory/ng-15.scarp) | fragment | reject | An enum with data has no C form. |
| [types-and-memory/ng-16](types-and-memory/ng-16.scarp) | fragment | reject | No integer converts to an enum. |
| [types-and-memory/ng-17](types-and-memory/ng-17.scarp) | fragment | reject | Duplicate variants are invalid. |

<a id="spec-types-unions"></a>

### SPEC-types-unions: Unions

Canonical rule: [SPEC-types-unions](../../docs/language_spec/types-and-memory.md#spec-types-unions).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [types-and-memory/ok-12](types-and-memory/ok-12.scarp) | program | run | Every field of a union stands at offset 0; a field reads the bytes another wrote, and a write changes only its own bytes. |
| [types-and-memory/ok-13](types-and-memory/ok-13.scarp) | program | run | A union passes to and from C as the C union of the same fields. |
| [types-and-memory/ng-25](types-and-memory/ng-25.scarp) | fragment | reject | A union field is a type whose every bit pattern is a value; bool is not. |
| [types-and-memory/ng-26](types-and-memory/ng-26.scarp) | fragment | reject | A union literal names exactly one field. |
| [types-and-memory/ng-27](types-and-memory/ng-27.scarp) | fragment | reject | A view or a slice is not a union field. |
| [types-and-memory/ng-28](types-and-memory/ng-28.scarp) | fragment | reject | A union needs fields; U Name alone declares nothing. |

<a id="spec-types-tuples"></a>

### SPEC-types-tuples: Tuples

Canonical rule: [SPEC-types-tuples](../../docs/language_spec/types-and-memory.md#spec-types-tuples).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [types-and-memory/ok-8](types-and-memory/ok-8.scarp) | program | run | A function gives several results as a tuple, read and set by element. |
| [types-and-memory/ok-9](types-and-memory/ok-9.scarp) | program | run | Tuples with the same elements are one type, laid out as a record of those fields, and infer their elements as let does. |
| [types-and-memory/ok-10](types-and-memory/ok-10.scarp) | program | run | A tuple passes to and from C as the struct of its elements. |
| [types-and-memory/ok-11](types-and-memory/ok-11.scarp) | fragment | check | A tuple holds a pointer to a type parameter, and a call finds its argument through the tuple. |
| [types-and-memory/ng-18](types-and-memory/ng-18.scarp) | fragment | reject | An element index at or past the element count is an unknown field. |
| [types-and-memory/ng-19](types-and-memory/ng-19.scarp) | fragment | reject | Without a tuple type from its position, a float literal element has no type. |
| [types-and-memory/ng-20](types-and-memory/ng-20.scarp) | fragment | reject | A tuple cannot hold a type parameter by value. |
| [types-and-memory/ng-21](types-and-memory/ng-21.scarp) | fragment | reject | Tuples of different element counts are different types. |
| [types-and-memory/ng-22](types-and-memory/ng-22.scarp) | fragment | reject | Tuples have no ==. |
| [types-and-memory/ng-23](types-and-memory/ng-23.scarp) | fragment | reject | An element is a complete data type, never void. |
| [types-and-memory/ng-24](types-and-memory/ng-24.scarp) | fragment | reject | A tuple argument checked before its parameter's type is known takes the types of its own elements. |

<a id="spec-types-generics"></a>

### SPEC-types-generics: Generic records and functions

Canonical rule: [SPEC-types-generics](../../docs/language_spec/types-and-memory.md#spec-types-generics).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [types-and-memory/ok-1](types-and-memory/ok-1.scarp) | program | run | A generic record and functions keep the element type without a cast at the use, with one definition for every element type. |
| [types-and-memory/ok-2](types-and-memory/ok-2.scarp) | program | run | A generic record may name itself through a pointer, and a generic function may call another with its own parameter. |
| [types-and-memory/ok-3](types-and-memory/ok-3.scarp) | fragment | check | Behind a pointer, a view or a slice a record may name itself with a new argument at each level. |
| [types-and-memory/ng-1](types-and-memory/ng-1.scarp) | fragment | reject | A type parameter has no size, so sizeof cannot measure it. |
| [types-and-memory/ng-2](types-and-memory/ng-2.scarp) | fragment | reject | A record cannot hold a type parameter by value. |
| [types-and-memory/ng-3](types-and-memory/ng-3.scarp) | fragment | reject | Instances for different arguments are different records. |
| [types-and-memory/ng-4](types-and-memory/ng-4.scarp) | fragment | reject | A type parameter that neither the arguments nor the position decide is not inferred. |
| [types-and-memory/ng-5](types-and-memory/ng-5.scarp) | fragment | reject | An index on a slice of a type parameter needs the element size. |
| [types-and-memory/ng-6](types-and-memory/ng-6.scarp) | fragment | reject | Arguments of one type parameter must agree. |
| [types-and-memory/ng-7](types-and-memory/ng-7.scarp) | fragment | reject | A generic function has no single type, so it has no address. |
| [types-and-memory/ng-8](types-and-memory/ng-8.scarp) | fragment | reject | An instance held by value in an instance of the same record has no layout, though each level has a new argument. |

<a id="spec-types-const"></a>

### SPEC-types-const: Const, observation and qualification

Canonical rule: [SPEC-types-const](../../docs/language_spec/types-and-memory.md#spec-types-const).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [types-and-memory/ok-0](types-and-memory/ok-0.scarp) | program | run | A writable pointer may be copied into an immediate-const pointer parameter. |
| [types-and-memory/ng-0](types-and-memory/ng-0.scarp) | fragment | reject | Pointee const may not be removed implicitly when passing an argument. |

<a id="spec-values-access"></a>

### SPEC-values-access: Address, dereference, get, set and explicit view

Canonical rule: [SPEC-values-access](../../docs/language_spec/values-and-storage.md#spec-values-access).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [values-and-storage/ok-0](values-and-storage/ok-0.scarp) | program | run | Arithmetic reads storage. |
| [values-and-storage/ok-3](values-and-storage/ok-3.scarp) | program | run | Save a storage view with dollar and use it with caret. |
| [values-and-storage/ok-4](values-and-storage/ok-4.scarp) | program | run | Dereference reads a pointer held in storage. |
| [values-and-storage/ng-0](values-and-storage/ng-0.scarp) | program | reject | A view of storage is not converted to a view of its value. |
| [values-and-storage/ng-3](values-and-storage/ng-3.scarp) | program | reject | A stored storage-view value needs outer view suppression for set. |
| [values-and-storage/ng-4](values-and-storage/ng-4.scarp) | program | reject | Reading pointer storage gives the pointer; it is not dereferenced. |

<a id="spec-values-bindings"></a>

### SPEC-values-bindings: Let, storage and parameter bindings

Canonical rule: [SPEC-values-bindings](../../docs/language_spec/values-and-storage.md#spec-values-bindings).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [values-and-storage/ok-1](values-and-storage/ok-1.scarp) | program | run | Use a let value directly. |
| [values-and-storage/ng-1](values-and-storage/ng-1.scarp) | fragment | reject | get cannot read a generated value. |
| [values-and-storage/ng-5](values-and-storage/ng-5.scarp) | fragment | reject | A const binding cannot be assigned. |

<a id="spec-values-literals"></a>

### SPEC-values-literals: Literal constant types

Canonical rule: [SPEC-values-literals](../../docs/language_spec/values-and-storage.md#spec-values-literals).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [values-and-storage/ok-9](values-and-storage/ok-9.scarp) | program | run | One integer literal type serves as u8 and as u16 operands in different positions. |
| [values-and-storage/ng-8](values-and-storage/ng-8.scarp) | program | reject | An integer literal outside the required u8 range is rejected, not truncated. |

<a id="spec-values-constants"></a>

### SPEC-values-constants: Module constants and array counts

Canonical rule: [SPEC-values-constants](../../docs/language_spec/values-and-storage.md#spec-values-constants).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [values-and-storage/ok-8](values-and-storage/ok-8.scarp) | program | run | A returned view of a C constant still observes a program-lifetime target. |
| [values-and-storage/ok-10](values-and-storage/ok-10.scarp) | program | run | The name of a C without a type is the integer literal: it takes the type of each position, folds with literals, and counts an array. |
| [values-and-storage/ng-9](values-and-storage/ng-9.scarp) | fragment | reject | A C without a type is checked as its literal where it is used: it must fit the type the position requires. |
| [values-and-storage/ng-10](values-and-storage/ng-10.scarp) | fragment | reject | A C without a type has no storage, so its name has no address. |
| [values-and-storage/ng-11](values-and-storage/ng-11.scarp) | fragment | reject | A C without a type takes an integer literal only. |

<a id="spec-values-copy"></a>

### SPEC-values-copy: Copying, record and zero

Canonical rule: [SPEC-values-copy](../../docs/language_spec/values-and-storage.md#spec-values-copy).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [values-and-storage/ok-5](values-and-storage/ok-5.scarp) | program | run | let copies a value independently of later storage updates. |
| [values-and-storage/ok-6](values-and-storage/ok-6.scarp) | program | run | Initialize a view-bearing record from an explicit live view. |
| [values-and-storage/ok-11](values-and-storage/ok-11.scarp) | program | run | A record literal reads its fields before it is stored, even when they come from the target. |
| [values-and-storage/ng-6](values-and-storage/ng-6.scarp) | program | reject | zero cannot manufacture a view in an aggregate. |

<a id="spec-values-results"></a>

### SPEC-values-results: Targets and automatic views

Canonical rule: [SPEC-values-results](../../docs/language_spec/values-and-storage.md#spec-values-results).

| Case | Kind | Expected | Focus |
|---|---|---|---|
| [values-and-storage/ok-2](values-and-storage/ok-2.scarp) | program | run | Suppress the extra automatic view on a view parameter. |
| [values-and-storage/ok-7](values-and-storage/ok-7.scarp) | program | run | Repeated caret suppresses the same outer automatic view, not nested targets. |
| [values-and-storage/ng-2](values-and-storage/ng-2.scarp) | fragment | reject | A view parameter name normally yields a nested view. |
| [values-and-storage/ng-7](values-and-storage/ng-7.scarp) | program | reject | Suppressing a literal does not supply the view required for initialization. |
