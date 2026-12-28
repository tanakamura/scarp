# Machine instructions

```scarp
F popcnt(x: u64) -> u64 insn "r,m64: F3 REX.W 0F B8 /r" needs "popcnt"
F rdtsc() -> (u32, u32) attr(effect) insn "rax,rdx: 0F 31"
F sqrt(x: f64) -> f64 intrinsic "sqrt"
```

A call of such a function is the instruction itself, with its operands in the registers the compiler chooses. The
compiler has no table of instructions. The few it knows the meaning of are intrinsics; any other is declared by its
encoding, copied from the processor's manual.

## insn

`insn "operands: encoding"` follows the parameters, the result and `attr`.

**Operands** are the results, then the parameters: letters (`rvm`), or names between commas (`rax,r,m64`).

| Operand | Place |
|---|---|
| `r` | ModRM.reg |
| `m` | ModRM.rm, a register |
| `m32` `m64` `m128` `m256` | the same, or memory of that size when the value is there |
| `v` | VEX.vvvv |
| `i` | the immediate byte: the argument is a literal or a `C`, from -128 to 255 |
| `mem` | ModRM.rm, the memory that the pointer points at |
| `rax` … `r15`, `xmm0` … `xmm15` | that register; `rsp` and `rbp` cannot be operands |

A place that a result and a parameter share is one register, read and written (`rrm: F2 0F 5D /r`). A function with more
than one result gives a tuple. The types are `bool`, integers, floats, pointers and [vectors](vectors.md).

**The encoding** is in the manual's notation: the prefixes (`66 F2 F3 F0`), `REX.W`, the opcode, `/r` or `/0` to `/7`,
`ib`; or a VEX prefix (`vex.256.66.0f38.w0 b8 /r`). `~rdx` after it names a register that the instruction destroys.
EVEX, and immediates of more than a byte, are not there.

The compiler checks that the operands and the encoding fit each other and the types. It cannot check that the
instruction does what the declaration says: a wrong opcode is a wrong program.

## Effects

An instruction is taken to be a function of its operands: calls with the same operands may become one, a call whose result
is not used may go, and one in a loop may run before it, even if the loop would not have reached it.
It has an effect, and stays where it is and as often as it is, when it has a `mem` operand, has no result, or is declared
`attr(effect)`. **An instruction needs `attr(effect)` when it**

- **can fault (`div`),**
- touches memory other than by a `mem` operand (`rep movsb`, whose addresses are in `rsi` and `rdi`), or
- gives something else each time (`rdtsc`, `rdrand`), or reads or changes state that is no operand (`cpuid`, `ldmxcsr`).

## needs and --features

`needs "popcnt"` names a feature of the processor. `scarpc --features popcnt,bmi2` says which there are; `x86-64-v2` and
`x86-64-v3` stand for those of that level. None is assumed. The compiler does not look at the processor it runs on.

An `insn` may have a body:

```scarp
F popcnt(x: u64) -> u64 insn "r,m64: F3 REX.W 0F B8 /r" needs "popcnt":
	let n: u64 = 0
	while x != 0:
		x = x & (x - 1)
		n = n + 1
	ret n
```

Where the feature is missing, and on another target (wasm), a call is one of the body. Without a body it is an error, at the
call. The address of a function without a body cannot be taken. Which it is, is settled when it is compiled: to choose
at run time, compile two modules.

## intrinsic

| Name | Signature | On x86-64 |
|---|---|---|
| `sqrt` | `(x: T) -> T`, T is `f32` or `f64` | `sqrtss`, `sqrtsd` |
| `clz` `ctz` `popcount` | `(x: T) -> u32`, T is `u32` or `u64`; `clz` and `ctz` of 0 are the bits of T | `lzcnt`, `tzcnt` (feature `bmi1`), `popcnt` with those features, else a few instructions |
| `bswap` | `(x: T) -> T`, T is `u32` or `u64` | `bswap` |
| `mulhi` | `(a: T, b: T) -> T`, the high half of the product, T is `u64` or `i64` | `mul`, `imul` |
| `bits` | `(x: T) -> U`, the same bits as another type: numbers or [vectors](vectors.md) of one size, 4 bytes or more | a move, or nothing |
| `splat` | `(x: T) -> V`, each element of the [vector](vectors.md) V is x | |

All but `splat` are also there on wasm (`bits` of numbers). `clz`, `ctz`, `popcount` and `bswap` of a constant are constants.
