# Floating-point values, operations and conversions


<a id="spec-float-literals"></a>

## SPEC-float-literals: Types and literal values

Tags: float, type, literal, nan, infinity, rounding

**Types**: f32 is IEEE 754 binary32 (4 bytes); f64 is binary64 (8 bytes). No implicit
conversion between integers, f32 and f64.

**Semantics**

A float literal (`1.5`, `-0.0`, `1e-4`) takes the f32/f64 type its position requires
and rounds once to it at compile time (rne; f32 does not round through f64).
Underflow gives a subnormal or signed zero. `nan` is the quiet NaN 0x7fc00000 /
0x7ff8000000000000; `inf` is positive infinity; `-inf` is negative infinity.

**Constraints**

A float literal without a required type is invalid; a float `let` needs `:f32` or
`:f64`. Finite literals that overflow are invalid. No NaN-payload literal.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-float-literals).

<a id="spec-float-rounding"></a>

## SPEC-float-rounding: Rounding modes and execution environment

Tags: float, rounding, rne, rtz, rdn, rup, current-mode

**Semantics**

| Mode | Direction |
|---|---|
| rne | nearest, ties to even |
| rtz | toward zero |
| rdn | toward negative infinity |
| rup | toward positive infinity |

The current mode is the thread's floating-point rounding mode; programs start in rne
and function entry does not change it. There is no mode-changing syntax.

<a id="spec-float-operators"></a>

## SPEC-float-operators: Floating-point operators

Tags: float, operator, evaluation-order, rounding

**Types**: `+ - * /`, `-e` and comparisons ([operators](operators.md#浮動小数)); both
operands have the same float type.

**Semantics**

Each operation rounds once under the current mode. No extended precision,
reassociation, fused multiply-add or rewrites that ignore NaN or signed zero.
Subnormals are kept. `-e` flips only the sign bit, NaNs included.

**Constraints**

No float `%`, bitwise or shift operators.

<a id="spec-float-nan"></a>

## SPEC-float-nan: NaN and exceptional arithmetic

Tags: float, nan, trap, infinity, representation, copy

**Semantics**

Invalid operations (0/0, inf-inf, 0*inf) give a quiet NaN; nonzero/zero gives a
signed infinity; overflow gives infinity or the largest finite value by mode.
+0 equals -0. With a NaN operand `!=` is true and every other comparison false, so
`x != x` tests NaN. Signaling NaNs are treated as quiet. Copies keep the bits.
Converting NaN, infinity or an out-of-range value to an integer traps.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-float-nan).

<a id="spec-float-conversions"></a>

## SPEC-float-conversions: Explicit conversion and rounding

Tags: float, cvt, rounding, rne, rtz, rdn, rup, trap

**Syntax**: `cvt(T, e)`, `cvt(T, e, rne|rtz|rdn|rup)`; the source type is e's type.

**Semantics**

Without a mode the current mode is used, read after e is evaluated; an explicit mode
applies to this conversion only.

| Conversion | Meaning |
|---|---|
| integer → float | round the integer to T |
| float → integer | round to an integer, then check T's range; out of range traps |
| float → float | round once to T; NaN stays NaN (quiet) |

2.5 converts to 2 under rne/rtz/rdn and to 3 under rup; -0.5 to u8 under rtz is 0,
under rdn it is -1 and traps. A float literal needs a type first:
`cvt(i32, cvt(f64, 2.5), rtz)`.

**Constraints**

A mode is allowed only when e or T is a float type.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-float-conversions).

<a id="spec-float-interop"></a>

## SPEC-float-interop: Functions and memory

Tags: float, abi, extern, memory, copy

**Semantics**

f32/f64 parameters, results, fields and storage follow the target ABI
([target ABI](../implementation_note/target-abi.md)); copies keep the bits.
