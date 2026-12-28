# Vectors

```scarp
F all(x: f32) -> f32x8 intrinsic "splat"
F fma(s: f32x8, a: f32x8, b: f32x8) -> f32x8 insn "r,r,v,m256: vex.256.66.0f38.w0 b8 /r" needs "fma"

F scaled_sum(p: *f32, n: usize) -> f32x8:
	let s = zero(f32x8)
	let i: usize = 0
	while i < n:
		s = fma(s, *ptrcast(*f32x8, &p[i]), all(0.5))
		i = i + 8
	ret s
```

**Types.** `u8 i8 u16 i16 u32 i32 u64 i64 f32 f64`, `x`, the number of elements: 16 bytes (`u8x16`, `f32x4`, `f64x2`) or
32 (`u8x32`, `f32x8`, `f64x4`). They are on x86-64; those of 32 bytes need `--features avx2`. Wasm has none.

A vector is a value like a number: in variables, records, arrays, parameters and results. `zero(f32x8)` is the
vector of zeros. Its alignment is that of an element, so one can be read at any element of an array.

**Operators**, on each pair of elements. Both sides have one type; integers wrap.

| Elements | Operators |
|---|---|
| floats | `+ - * /` |
| integers | `+ - & \| ^` |
| 16-bit integers; 32-bit ones with the feature `sse4.1` | `*` |
| integers of 16 bits or more | `<<`, `>>` by a constant less than their bits; not `>>` of `i64` |

There is an operator where one instruction does it. The others (comparisons, `min`, shuffles, conversions) are an F with
[insn](machine.md) each, as `fma` above.

**Elements.** `intrinsic "splat"` makes a vector of one number, `intrinsic "bits"` a vector of another type from the same
bits. An element is read and written through memory: `ptrcast(*f32, &v)[i]`. A variable whose address is taken stays in
memory, so copy the result of a loop to another variable to look at its elements.

**Calls.** A vector goes to and from a C function as `__m128` and `__m256` do. A record or an array with a vector
in it goes through memory, which C does not do for a struct of only one vector: pass a pointer to C there.
