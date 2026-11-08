# Attributes


<a id="spec-attribute-validation"></a>

## SPEC-attribute-validation: Attribute syntax and validation

Tags: attribute, align, noreturn, returns_twice, inline, grammar

**Syntax**: one `attr(...)` list after a function's return type, after a record's or union's name,
or at the end of a `fn(...)` type.

| Attribute | Applies to | Contract |
|---|---|---|
| `align(N)` | record or union definition | stronger record alignment |
| `noreturn` | F, fn | no ordinary return |
| `returns_twice` | F, fn | one call may return more than once |
| `inline` | F with a body | calls written `inline f(...)` expand its body ([SPEC-attribute-inline](#spec-attribute-inline)) |

**Constraints**

Empty, repeated or unknown attributes and wrong targets are errors. noreturn and
returns_twice cannot be combined, nor inline and returns_twice.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-attribute-validation).

<a id="spec-attribute-function-types"></a>

## SPEC-attribute-function-types: Attributes in types and linkage

Tags: attribute, function, type, identity, linkage

**Types**

Function attributes are part of the fn type: `F abort() attr(noreturn) extern "abort"`
has type `fn() attr(noreturn)`. They survive aliases, pointers and indirect calls.
`inline` is the exception: it belongs to the definition, not to the fn type, so
`fn(...) attr(inline)` is an error and an F with and without it can have the same type.

**Constraints**

No implicit addition or removal of attributes in pointer conversions. External
functions must really satisfy their declared attributes.

<a id="spec-attribute-noreturn"></a>

## SPEC-attribute-noreturn: No ordinary return

Tags: attribute, noreturn, call, reachability, undefined-behavior

**Semantics**

A noreturn call does not return normally; termination, trap, an endless loop or a
nonlocal jump satisfies the contract, and an ordinary return is undefined behavior.
Callee and arguments are evaluated as usual; nothing after the call is evaluated.

**Constraints**

A noreturn definition cannot reach an ordinary ret or its end. noreturn is never
inferred from names or behavior.

**Related**: [reachability](control-flow.md#spec-flow-reachability).

<a id="spec-attribute-returns-twice"></a>

## SPEC-attribute-returns-twice: Multiple returns from one call

Tags: attribute, returns_twice, call, lifetime, initialization, undefined-behavior

**Semantics**

After the first normal return, another operation may make the same call return
again, as with setjmp. The attribute saves nothing; the external API does. Callee
and arguments are evaluated once; later returns resume where the call yields its
result. The invocation and the blocks containing the call must still be live;
returning into a finished invocation or a left block is undefined behavior.
Bindings not active at the resumed point end. Reading local storage changed
between the first and a later return, without setting it again, is undefined
behavior; unchanged locals and the call's new result can be read. Operands
evaluated before the call keep their values and their side effects are not repeated.

**Constraints**

No implicit volatile.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-attribute-returns-twice).

<a id="spec-attribute-inline"></a>

## SPEC-attribute-inline: Inline expansion

Tags: attribute, inline, call, expansion, scope, evaluation, lifetime, dependency

**Syntax**

The callee is declared `F name(...) -> R attr(inline):` with a body; a generic F, `F name[T](...)
-> R attr(inline):`, can have it as well. The call is written `inline f(a, b)`, where f names the
function by a name, a path or a use alias; it stands wherever a call can, as an expression or as
a statement, and so is an operand like a call: `*inline at(&v, i)` reads, and
`*inline at(&v, i) = x` writes, the place the call's result points to. A generic callee's type
arguments come from the position and the arguments as for a call (SPEC-types-generics).
`inline` is a keyword only when a name follows it; elsewhere it is an ordinary name. AST:
`Call(..., inline=true)` and the `Inline` attr.

**Semantics**

An inline call is always expanded: its code is the callee's body, made part of the caller.
It is a contract, not a hint. The expansion behaves as the call would:

- The callee and its type, the argument count and types, and the generic inference are
  those of the call.
- The arguments are evaluated once, left to right, and each is copied to its parameter
  before the next is evaluated.
- The parameters and the locals, storage and labels of the body are new for each
  expansion; their lifetimes end when the expansion ends, as a call's would.
- `ret` leaves the expansion with its value.
- A noreturn callee's expansion does not continue: nothing after it is evaluated.
- Names in the body mean what they mean at the definition. They resolve in the callee's
  module, with its private names, its use aliases and its chosen static_if branches, and
  never in the caller's scope.

An F with attr(inline) is still an ordinary function. Calls written without `inline`,
`&f` and function pointers use it. No call is expanded unless it is written `inline`.

**Constraints**

- An `inline` call of anything else is an error: an F without attr(inline), an extern
  function, a function pointer or another value, or a variant.
- So is attr(inline) on an extern F, on R or in a fn type, and with returns_twice.
- Inline calls must not lead back to their caller. A chain of inline calls from f's body
  that reaches f again, including f's own inline call of itself, is an error at each
  inline call on the chain. A call written without `inline` can recurse as usual.

**Dependencies**

Only an inline call depends on the callee's body; every other call depends on its
signature. The dependency is written at the call.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-attribute-inline).
