# Control flow, defer and reachability


<a id="spec-flow-structured"></a>

## SPEC-flow-structured: Blocks, if, while and return

Tags: control-flow, block, if, while, break, continue, ret

**Syntax**

```text
do:
	statement...
if condition:
	statement...
elif condition:
	statement...
else:
	statement...
while condition:
	statement...
break    continue    ret    ret expression
```

**Types**: conditions require `^bool` or `^const bool`. A nonvoid ret requires `^R` for
return type R; a void function's ret takes no value. Statements produce no value.

**Semantics**

A function body, each if branch, a while body and each `do` body are scopes. while
evaluates its condition before each iteration, and each test of the condition is a
block of its own: the values, storage and automatic views it generates end at the
next test or when the loop ends; break leaves the innermost while,
continue goes to its next condition check. ret ends the invocation and copies a
nonvoid result.

**Constraints**

break/continue outside while are invalid. A body is the lines one tab deeper than the line
ending in ':' that opens it ([syntax](syntax-to-ast.md#行とブロック)). Only calls may stand as
expression statements.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-flow-structured).

<a id="spec-flow-match"></a>

## SPEC-flow-match: Match

Tags: control-flow, match, enum, tagged-union

**Syntax**

```scarp
match e:
	case Shape::RECT(r):
		statement...
	case Shape::CIRCLE:
		statement...
	else:
		statement...
```

**Types**: `e` has type `E` or `*E` for an enum `E`, after its automatic read. For a variant with
datum type `T`, the binding in `case E::V(x)` has type `T` when `e` has type `E`, and `*T`
when `e` has type `*E`.

**Semantics**

`match` is a statement. It evaluates `e` once, then runs the body of the case of its variant,
or the `else` body when no case names it, and continues after the match; bodies do not fall
through. break and continue apply to the enclosing while. Each body is a scope, and `x` is a
local of that scope, as if the body began with one of:

| `e` | Binding |
|---|---|
| value of type `E` | `let x = datum`: a copy, and writing `x` leaves `e` as it was |
| value of type `*E` | `let x = &(*e).datum`: `x.f = v` writes the datum, as `p.f` does |

So `match &s:` changes the local `s`, and `match *p:` copies from a pointer. The operators stay
on the value, as they do in `let r = &s.x`. When the datum is itself a pointer, `match *p:` gives
`x` that pointer. `case E::V:` on a variant with data takes no binding.

A pointer binding is an ordinary pointer: after another variant is written to the enum, it
points at that variant's bytes, unchecked.

When the tag is not a variant of `E`, which only `ptrcast` or C can make, the `else` body runs;
without `else` the program traps.

**Constraints**

`e` of any other type, `**E` included, is invalid (E0501). So are a case not of `E`, a repeated
variant, a binding on a variant without data, and `else` after every variant has a case. Cases
that leave a variant out without `else` are invalid (E0501), and the diagnostic names the variants.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-flow-match).

<a id="spec-flow-defer"></a>

## SPEC-flow-defer: Defer

Tags: control-flow, defer, cleanup, scope, lifetime

**Syntax**

```text
defer call(...)
defer place = expression
defer:
	statement...
```

The one-line form is a body of that one statement.

**Semantics**

A defer statement does nothing where it stands. It gives its body to the block that holds it.
Each time the defer statement runs, its body runs once when control next leaves that block:
at the block's end, or by a break, continue or ret that leaves it. A block that holds several
runs their bodies the last first. A ret or break that leaves several blocks runs the bodies of
the innermost block first, then those of the next one out. A defer statement that control did
not reach gives nothing, so a loop body runs the bodies given in that iteration.

`ret e` evaluates e, and copies the result, before any body runs; a body cannot change the
returned value. A body reads and writes the locals it names as they are when it runs, not as
they were at the defer statement. The body is a block of its own; nested defer statements in
it run at its end.

In an inline expansion ([SPEC-attribute-inline](attributes.md#spec-attribute-inline)), a ret
leaves the callee's blocks and runs the callee's bodies, not the caller's.

No body runs when the program traps, when a noreturn call does not come back, or when control
leaves by longjmp or by ending the process.

**Constraints**

The body does not leave itself: ret in it is invalid, and break or continue in it must belong
to a while inside the body (E0508). The one-line form takes a call or an assignment; other
statements need `defer:` and a block (E0201).

```scarp
F copy(path: *const char) -> i32:
	let file = fopen(path, "rb\0".data)
	if file == null:
		ret 1
	defer fclose(file)
	let buffer = malloc(4096)
	if buffer == null:
		ret 1
	defer free(buffer)
	ret read_all(file, buffer)
```

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-flow-defer).

<a id="spec-flow-lifetime"></a>

## SPEC-flow-lifetime: Scope exit

Tags: control-flow, lifetime, cleanup, loop, defer

**Semantics**

Leaving a block ends the lifetimes of its bindings, and of the temporaries, views and
slice-literal backing storage it made: at its end, and by break, continue and ret, after its
defer bodies run. A while body is entered anew for each iteration; executing a declaration
again starts a new lifetime. Saved pointers and views do not extend lifetimes.

**Constraints**

No implicit free or close; cleanup is written with defer
([SPEC-flow-defer](#spec-flow-defer)) or ordinary statements. Nothing runs after a trap.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-flow-lifetime).

<a id="spec-flow-reachability"></a>

## SPEC-flow-reachability: Control-flow graph and function results

Tags: control-flow, reachability, ret, noreturn, defer

**Semantics**

Check function results on this graph: ordinary statements fall through; ret exits; a call
to a noreturn function, even inside an expression, does not continue; if leads to each branch
and then merges; while has condition, body, back edge, break and continue edges. Literal
`true`/`false` conditions keep only the matching edge. A defer statement falls through; the
graph does not follow its body to the exits that run it, so a body that traps leaves those
exits reachable.

A nonvoid function whose end is reachable is invalid; a void function reaching its
end returns. A match without `else` goes only to its cases, so one whose cases all ret does not
reach what follows it.

**Constraints**

Unreachable statements are still checked. A noreturn definition cannot reach an
ordinary ret or its end.

```scarp
F forever() -> u64:
	while true:
		wait()
```

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-flow-reachability).
