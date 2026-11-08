# Memory and lifetime contracts


<a id="spec-memory-lifetime"></a>

## SPEC-memory-lifetime: Target and access-value lifetimes

Tags: memory, lifetime, storage, view, pointer, copy

**Semantics**

New values, storage and automatic views live until the end of the block that
generates them; a while condition is a block of its own on each test
([while](control-flow.md#spec-flow-structured)). A let binding lives from initialization to the end of its
block; a returned value is copied into the caller's block. Selecting a target and
copying an access value do not extend lifetimes. A view of a local becomes invalid
when the function ends. Addresses of live storage are stable. Functions, C constants,
string data and the V that the program defines live for the program; an extern V and heap
storage follow external contracts.

**Constraints**

Returning a view, pointer or slice does not keep a local or a slice literal's
storage alive. No automatic free accompanies scope exit.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-memory-lifetime).

<a id="spec-memory-pointers"></a>

## SPEC-memory-pointers: Pointer operations and conversions

Tags: memory, pointer, ptrcast, offset, equality, const

**Syntax and Types**

| Operation | Operands | Result |
|---|---|---|
| `ptrcast(*U, e)` | `^*V` data pointer | `^*U` |
| `offset(p, n)` | `^*T`, any integer | `^*T` |
| `cvt(usize, p)` | `^*T`, data or function pointer | `^usize` |
| `a == b`, `a != b` | pointers of compatible type | `^bool` |

**Semantics**

ptrcast changes the pointer type without changing the address; it guarantees no
size, alignment or lifetime and may remove const (writing immutable storage is still
undefined). offset moves by `sizeof(T)` units. null takes the other operand's pointer type.
`cvt(usize, p)` is the address p holds, as an unsigned integer (null is 0); it is for
alignment checks, hashing and printing, and nothing converts it back to a pointer.

**Constraints**

No ptrcast to or from function pointers or views and no pointer ordering. A pointer converts
only to usize, never to another integer type, and no integer converts to a pointer. Integer 0 is not a pointer.

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-memory-pointers).

<a id="spec-memory-validity"></a>

## SPEC-memory-validity: Valid memory and undefined behavior

Tags: memory, pointer, view, lifetime, undefined-behavior, alignment

**Constraints**

Dereferencing an invalid target, using an expired view, reading uninitialized or
misrepresented values, writing read-only storage and calling an invalid function
pointer are undefined behavior: no check or trap is required. Storing a pointer or
comparing it with null is not an access. There is no borrow checker, ownership or
automatic deallocation.

<a id="spec-memory-sharing"></a>

## SPEC-memory-sharing: Memory shared between threads

Tags: memory, thread, fence, ordering, data-race, call

**Syntax**: the statements `rmb`, `wmb` and `mb`.

**Semantics**

Threads that the program starts through C share its memory: the V it defines, the heap,
and any storage whose address another thread holds.

- A read or a write of a scalar (integer, bool, char, floating or pointer) whose size is at
  most 8 bytes, at an address that is a multiple of its size, is one access: another thread
  sees the whole old value or the whole new value. Other reads and writes (a record, array,
  tuple or slice, or a misaligned address) may be made of several accesses.
- Without a fence, other threads may see a thread's writes in any order, and the compiler may
  keep a value in a register, merge accesses or move them. A loop that waits for another
  thread's write and has no fence in it need not end.
- `wmb`: the writes before it become visible to other threads before the writes after it.
- `rmb`: the reads before it complete before the reads after it, and the reads after it read
  memory again.
- `mb`: every read and write before it completes before every read and write after it,
  including a write before it and a read after it.
- The compiler moves no access of memory that another thread can reach across a fence. A
  local whose address is never taken is not shared.
- Nor does it move such an access across a call, of an extern function, of an F or through a
  function pointer: the accesses before the call complete before it, and the accesses after it
  read and write memory again. A function that C defines to order memory (`pthread_mutex_lock`,
  `pthread_mutex_unlock`, `pthread_join` and the other functions POSIX names for memory
  synchronization, the `__atomic` functions) thus orders the SCARP accesses around its call,
  with no fence written. An inline expansion is not a call; the calls in its body are.
- Two threads may read and write the same place without a fence; this is not undefined
  behavior. A read gives a value that some write stored there (whole, as above); which one
  is fixed only by the fences.

The usual pairing: the writer stores the data, then `wmb`, then stores a flag; the reader
reads the flag in a loop with `rmb` in its body until the flag is set, then `rmb`, then
reads the data.
With a lock, the data is read and written between `pthread_mutex_lock` and
`pthread_mutex_unlock`, and no fence is written.

**Constraints**

The fences order memory between threads; they say nothing of devices. The language has no
atomic read-modify-write (add, exchange, compare-and-swap), no lock and no thread-local
storage: call C for them (the `__atomic` functions, pthread).

**Examples**: [Isolated examples](../../examples/specs/README.md#spec-memory-sharing).
