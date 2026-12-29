# A pointer from an address

```scarp
let device = ptrcast(*Device, 0xFEE00000)
let next = ptrcast(*u8, (cvt(usize, p) + 15) & ~cvt(usize, 15))
```

`ptrcast(*T, n)`, where `n` is a `usize` or an integer literal that fits one, is the pointer that holds the address `n`: the
way back from `cvt(usize, p)`. Other integers convert to `usize` first. There is none for a function pointer.
Version 1 has only the ptrcast of a pointer ([SPEC-memory-pointers](../language_spec/memory.md#spec-memory-pointers));
`cvt(*T, n)` is still an error.

The pointer may point at anything whose address the program has taken, whatever `n` was computed from, and at memory the
program does not define. Whether there is an object of type `T` there is the program's to know
([SPEC-memory-validity](../language_spec/memory.md#spec-memory-validity)).

This says nothing of when the memory is accessed: the compiler may do an ordinary read or write of it once for two, or
not at all when its value is not used. A device's registers are for [mmio_read and mmio_write](mmio.md).
