# mmio_read and mmio_write

```scarp
F send(u: *Uart, byte: u8):
	let ready = mmio_read(&u.status)
	while ready & 1 == 0:
		ready = mmio_read(&u.status)
	mmio_write(&u.data, byte)
	ret
```

`mmio_read(p)` is the value at `p`, and `mmio_write(p, x)` writes `x` there: accesses that are made just as they are written, for the
registers of a device. `p` is a `*T` (for a read also a `*const T`), and `T` a number or a pointer.

- Each is done as often as it is reached, though the value is not used, or was read or written just before.
- Each is one access of the size of `T`, when `p` is aligned for it.
- The compiler moves no access of memory across one, neither another of these nor an ordinary one: what is written to
  memory before a `mmio_write` that starts a device is written before it.

An ordinary access has none of the three ([SPEC-memory-sharing](../language_spec/memory.md#spec-memory-sharing)).

The processor may still have an order of its own. On x86-64 a device's memory is as a rule mapped uncached, and accesses of it
keep their order; where it is mapped write-combining, an `sfence` ([insn](machine.md)) goes between. They are no fences
between threads either: those are `rmb`, `wmb` and `mb`.

The names are ordinary ones: a program that declares its own `mmio_read` has that. An address that is a number becomes a
pointer by [ptrcast](pointers.md).

## Other uses

They serve wherever an access must be there: a variable that a signal handler changes, a value to be seen in the debugger
(`mmio_read(&x)` reads `x` from the stack, where its address puts it), or a key to be erased:

```scarp
let i: usize = 0
while i < 4:
	mmio_write(&key[i], 0)
	i = i + 1
```

That erases the array. Copies the compiler made of its elements, in registers or in the stack, are not reached.
