# A pointer from an address

```scarp
let device = ptrcast(*Device, 0xFEE00000)
let next = ptrcast(*u8, (cvt(usize, p) + 15) & ~cvt(usize, 15))
```

`ptrcast(*T, n)`, where `n` is a `usize` or an integer literal that fits one, is the pointer that holds the address `n`: the
way back from `cvt(usize, p)`. Other integers convert to `usize` first.
Version 1 has only the ptrcast of a pointer ([SPEC-memory-pointers](../language_spec/memory.md#spec-memory-pointers));
`cvt(*T, n)` is still an error.

The pointer may point at anything whose address the program has taken, whatever `n` was computed from, and at memory the
program does not define. Whether there is an object of type `T` there is the program's to know
([SPEC-memory-validity](../language_spec/memory.md#spec-memory-validity)).

This says nothing of when the memory is accessed: the compiler may do an ordinary read or write of it once for two, or
not at all when its value is not used. A device's registers are for [mmio_read and mmio_write](mmio.md).

## A function pointer

```scarp
T Handler = *fn(i32) -> void

let ignore = ptrcast(Handler, 1)
let run = ptrcast(*fn(i64) -> i64, cvt(usize, code))
```

A function pointer is made from an address too, for the values that a C interface gives a meaning of their own (`SIG_IGN` is 1)
and for functions that the program found or wrote itself (`dlsym`, a JIT). To call one that is no function of its type is
undefined behavior. Between a data pointer and a function pointer the way is through the address, `cvt(usize, p)`; `ptrcast`
from one to the other, or from one function type to another, is still an error. On WebAssembly the address of a function is its
index in the table.
