# uninit

```scarp
F checksum(p: *const u8, n: usize) -> u64:
	let block = uninit([4096]u8)
	let filled = read_block(&block[0], p, n)
	ret sum(&block[0], filled)
```

`let a = uninit(T)` declares `a`, of type `T`, and writes nothing to it: what `zero(T)` is without the cleaning. It is for a
large array of which the function writes what it reads.

- It is the whole value of a `let`, and stands nowhere else: not in an assignment, an argument or a larger expression.
  There is no value to copy. `let a: T = uninit(T)` is the same.
- `T` is an array or a record, and holds no view. For a number or a pointer write its value.
- An element or field read before it is written, and padding, has no value: the program is in error, though nothing says so
  ([SPEC-memory-validity](../language_spec/memory.md#spec-memory-validity)). What is read may differ from one read to
  the next.
- In a loop each turn declares `a` anew. It may hold what the turn before left, or not: the turn may not read that.

A global (`V`) has no `uninit`: it starts cleared, at no cost.

`uninit` is a word only before a parenthesis. It may name a variable, but a function of that name cannot be called.

## Finding a read that comes too early

`scarpc --fill-uninit` makes every `uninit(T)` write the byte `0xA5` all over `a`, at each `let`. A number read too early is then
large and odd (`0xA5A5A5A5` is 2779096485), a pointer goes to no memory, and each run does the same. A program that works
only without the option, or only with it, reads what it has not written. Without the option the memory holds
whatever was there, often zero, so the fault may not show.
