# Evaluation, operators and failures

The operator spellings, operand typing and literal folding are in [operators.md](operators.md).
This chapter gives evaluation order, the meaning of integer and boolean operations and failures.


<a id="spec-expression-evaluation"></a>

## SPEC-expression-evaluation: Operand evaluation and observation

Tags: expression, evaluation-order, view, copy, short-circuit

**Semantics**

Evaluate operands left to right. Observe the value an operation needs immediately
after each operand is evaluated, before the next operand; later side effects cannot
change an observed operand. Copying a view fixes the view value, not a snapshot of
its target. An assignment selects its place before evaluating the value. A call evaluates the
callee before the arguments; field and index evaluate the base before the index; subslice
evaluates base, start, end. Selecting storage by `&`, `*`, field or index does not read it.
`&&` and `||` evaluate the right operand only when needed.

**Types**

Integer operands of one operator are widened to the size type of their signedness
or wider ([operators](operators.md)). No other implicit numeric conversion exists.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-expression-evaluation).

**Related**: [automatic views](values-and-storage.md#spec-values-results),
[call](symbols-and-calls.md#spec-call-evaluation).

<a id="spec-expression-integers"></a>

## SPEC-expression-integers: Integer operators and conversions

Tags: expression, integer, operator, cvt, shift, trap

**Syntax and Types**: [operators](operators.md#整数). Operands must agree in signedness;
the operation runs in `usize`/`isize` (64 bits on x86-64 and wasm64, 32 on wasm32) or the wider operand type.

**Semantics**

`+ - *` and `<<` wrap at the computation width. The shift count is reduced modulo
that width; `>>` is arithmetic for signed and logical for unsigned operands.
`/ %` truncate toward zero; the remainder has the dividend's sign. Division by zero
traps; at the computation width, signed MIN `/` -1 and MIN `%` -1 trap.
`-e` and `~e` keep e's type and wrap at its width.

`cvt(T, e)` between integers truncates to T's width and reinterprets T's signedness;
widening sign- or zero-extends according to e's signedness.

**Constraints**

Integer/integer cvt takes no rounding mode. Different signedness needs a cvt.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-expression-integers).

**Related**: [float conversions](floating_point.md#spec-float-conversions),
[boolean operators](#spec-expression-bool), [pointer equality](memory.md#spec-memory-pointers).

<a id="spec-expression-bool"></a>

## SPEC-expression-bool: Boolean operators

Tags: expression, bool, operator, short-circuit

**Types**: `a == b`, `a != b`, `a && b`, `a || b` take `^bool`; `!e` takes
`^bool` or a number; all give bool.

**Semantics**

`&&` skips its right operand when the left is false; `||` when the left is true.
`!e` negates a bool and is `e == 0` for a number.

**Constraints**

Conditions require `^bool` or `^const bool`. Integers and pointers are not implicitly
bool; write `x != 0` or `p != null`.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-expression-bool).

**Related**: [if/while](control-flow.md#spec-flow-structured).

<a id="spec-expression-extern"></a>

## SPEC-expression-extern: External call contracts

Tags: expression, extern, export, abi

**Semantics**

extern and export use the target's C ABI ([target ABI](../implementation_note/target-abi.md)).
Declared parameter/return types must match the external function. Results,
pointer-mediated effects and external state follow that API's contract.

<a id="spec-expression-failures"></a>

## SPEC-expression-failures: Traps, undefined behavior and recoverable errors

Tags: expression, trap, error, undefined-behavior, cleanup

**Semantics**

| Condition | Result |
|---|---|
| Integer division by zero, signed division/remainder overflow | trap |
| Array/slice index out of bounds | trap |
| Invalid subslice range | trap |
| Invalid float-to-integer conversion | trap |
| Invalid pointer/view/memory use | undefined behavior; no required trap |

A trap terminates execution with no cleanup, unwind, signal number or exit code
guaranteed. Recoverable failures use ordinary return values and explicit checks;
return a record when both data and an error are needed.

**Constraints**

No implicit failure propagation, `?` or special error-return syntax.

**Related**: [memory validity](memory.md#spec-memory-validity),
[cleanup](control-flow.md#spec-flow-lifetime).
