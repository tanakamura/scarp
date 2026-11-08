# Executable porting recipes

These complete programs show C, libc and OS interop ([how to write SCARP](../../docs/user_guide/writing.md)).
Language meaning belongs to the linked SPEC rules. These are combined recipes, separate from the isolated
normative examples in [specs](../specs/README.md).

The headers use the same Spec/Kind/Expect/Syntax/Tags/Focus/Companion metadata as
spec examples. `python3 tests/porting_examples.py` (also in `make test`) checks, compiles,
links and runs every recipe with the shared spec-case runner. A nonzero exit is a
failure. `out/porting-examples.json` records commands and diagnostic output.

| Program (all expect exit 0) | Scope |
|---|---|
| [access.scarp](access.scarp) | Binding, pointer, field, fixed array, slice and stored-view access |
| [allocation-buffer.scarp](allocation-buffer.scarp) | Typed malloc, checked realloc, mutable byte buffer and descriptor |
| [zig-idioms.scarp](zig-idioms.scarp) | Numeric conversion, float object-byte copying, while/continue and if chains |
| [modules.scarp](modules.scarp) | mod/source files, pub boundary, qualified paths, use and super (with [store/](store/lib.scarp)) |
| [recovery.scarp](recovery.scarp) | Live `_setjmp`/`longjmp` recovery |
| [libc-files.scarp](libc-files.scarp) | Unique temporary file, read/write, rename, path, stat and directory access |
| [libc-process.scarp](libc-process.scarp) | `environ`, terminated argv, spawn/wait and monotonic clock |
| [float-returns.scarp](float-returns.scarp) | C, libc and SCARP f32/f64 results, including indirect calls |

OS/recovery examples require Linux x86-64 glibc LP64. Their
[C companion](linux-layout.c) only checks ABI facts against installed headers;
it implements no OS layer and contributes no executable helper functions.
The [float companion](float-returns.c) supplies an independent return-value oracle.
Run on a host with libc development headers, `cc`, and `true` on PATH.
These are small reference examples, not a reusable compiler runtime module.
