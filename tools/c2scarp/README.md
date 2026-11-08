# c2scarp

Generate a SCARP module containing C struct and union definitions and external function
bindings. Clang parses the headers; c2scarp checks every generated record's field
offsets, size and alignment against SCARP's layout rules before writing output.
It does not guess libc layouts or replace unsupported types with byte buffers.

## Requirements

- Python 3.11 or newer (`tomllib` is part of the standard library).
- A Clang driver, libclang shared library, and the LLVM Python `clang.cindex`
  bindings with matching major versions. Install these using your system's LLVM
  packages (for example, `clang`, `libclang`, and `python-clang`; package names
  vary). Python bindings alone do not provide the shared library.
- C headers and development libraries for the selected target. The initial
  supported target is Linux x86-64, little-endian, LP64, System V AMD64, matching
  the SCARP compilers' [target contract](../../docs/implementation_note/target-abi.md).

Use `--clang /path/to/clang` to select a driver. If the Python bindings cannot
find the corresponding library, set `LIBCLANG_LIBRARY_FILE=/path/to/libclang.so`.
The tool checks the driver/library major versions and obtains the driver's
resource directory and standard header search paths. It never installs packages.

## Configuration and generation

```toml
module = "libc"
headers = ["sys/stat.h", "time.h", "stdio.h"]
clang_args = ["-D_GNU_SOURCE"]

[structs]
Stat = "struct stat"
Timespec = "struct timespec"

[functions]
stat = "stat"
clock_gettime = "clock_gettime"
fopen = "fopen"
fclose = "fclose"
```

Table keys are SCARP names; values select C declarations. Selectors in `[structs]` are
`struct tag`, `union tag`, or a typedef naming a struct or union. Functions must name real externally
linked C functions, not macros or static/inline implementations. You may omit
either table, but must select at least one struct, union or function.

```sh
mkdir -p path/to/program/libc
tools/c2scarp/c2scarp tools/c2scarp/examples/libc.toml \
  -o path/to/program/libc/lib.scarp
```

The example also selects `exit`, demonstrating a generated `noreturn` declaration.
The output begins with `unit libc`. Import it using `mod libc` in the parent
module and call `libc::stat`, etc. All emitted types and functions are `pub`.
The destination directory must already exist. Omit `-o` to write to stdout.
Diagnostics go to stderr; a failure exits nonzero, emits no module, and leaves
an existing output file untouched. A successful file write uses atomic replacement.

Headers are included in the listed order with quoted includes. Local headers,
relative `-I`/`-include` paths, and other relative parsing paths are resolved from
the TOML directory, regardless of the caller's working directory. Output paths
are resolved from the caller's working directory. `clang_args` supports parsing
options such as `-I`, `-isystem`, `-D`, `-U`, `-include`, `-std=`, target/sysroot
options, and ordinary machine/language flags. Compiler actions, extra input
files, output flags, plugins, and module builds are not supported.

Regenerate with the same configuration and toolchain when headers change. Output
comments record Clang version, target, parsing arguments, headers, and, above each
complete record, its size/alignment and field offsets (a comment cannot stand among fields). There are no timestamps or
random generated names. Generation verifies the current headers; the generated
module is not a portable ABI promise across libc versions or feature macros.
Link the SCARP object with the C libraries used by the selected functions as
usual; this tool does not build or link a library.

## Types and dependencies

- Explicitly selected structs and unions and those required by value get full definitions:
  `pub R Name:` for a struct, `pub U Name:` for a union
  ([SPEC-types-unions](../../docs/language_spec/types-and-memory.md#spec-types-unions)).
  Records used only through pointers get opaque `pub R Name` declarations unless
  explicitly selected. For example, `fopen`/`fclose` share an opaque `_IO_FILE`.
  An unsupported field inside an opaque struct does not prevent generation.
- Typedefs are resolved using Clang's semantic types. Integer widths and signedness
  come from Clang, rather than names such as `size_t` or `long`. Plain C `char`
  is usually signed on this target and therefore becomes `i8`; SCARP `char` is
  `u8`. Pass string data through an explicit `ptrcast(*const i8, "text\0".data)` when needed.
- `_Bool`, supported integers through 64 bits, `float`, `double`, enum integer
  representations, `const`, data pointers, fixed arrays and fixed-signature
  function pointers are supported. C array parameters use their adjusted pointer
  types. `restrict` does not introduce a SCARP qualifier. No implicit string,
  slice, ownership or lifetime conversions are generated.
- Pointer qualifiers retain their level: `const int *` becomes `*const i32`,
  while `int *const` becomes `const *i32`.
- A union field must be a type whose every bit pattern is a value: integers, floats,
  pointers, and arrays, structs and unions made only of them. A union holding `_Bool`,
  a `const` member or such a struct is rejected.
- Each C struct or union has one nominal SCARP definition. Explicit names take precedence;
  additional selected names for the same C type become transparent `pub T`
  aliases. Dependency names use C tags, with deterministic numeric suffixes on
  collisions. Anonymous typedef structs receive a generated name unless selected.
  Named fields of unnamed struct and union types are supported. Reserved field names are prefixed with `c_`, repeatedly if necessary to avoid
  collisions; comments retain original field names. Parameters keep their C names when
  those are valid SCARP names, else they are `argN`.
- Struct layout follows [SPEC-types-layout](../../docs/language_spec/types-and-memory.md#spec-types-layout).
  Compatible stronger alignment uses `attr(align(N))`; every field offset and the
  final size/alignment must match Clang. Generated record fields preserve their
  actual types, including for aggregate parameter/return ABI classification.
- A variadic function ends its parameters with `...`
  ([SPEC-call-variadic](../../docs/language_spec/symbols-and-calls.md#spec-call-variadic)).
- `noreturn` and `returns_twice` are preserved from Clang types and AST attributes,
  including macro-expanded header declarations. C assembly-label/feature-macro
  redirects determine the `extern` symbol, which can differ from the source name.

## Rejections and boundaries

Bitfields, packed records, flexible/zero-length arrays, anonymous
struct/union fields, empty structs, unsupported numeric types (including
`long double`, `__int128`, complex and vector types), volatile/atomic access,
field alignment attributes, and layouts SCARP cannot represent cause errors.
The tool does not generate C wrappers, padding substitutes, field accessors,
macros, enum constants, external variables, or compiler/language extensions.

Functions without a prototype, non-C calling conventions,
unhandled ABI/control-flow attributes and parameter ABI attributes also cause
errors. Other recognized function attributes that do not affect SCARP ABI or
control flow (such as `nonnull`, `malloc`, `format`, and `nothrow`) do not become
SCARP attributes. The caller still must honor the C API's runtime contract.
Requested symbols must exist, output names must be valid SCARP identifiers, and
duplicate linkage symbols are rejected. Unsupported declarations unrelated to
the requested dependency closure are not translated; all included headers must
nevertheless parse successfully.

Errors identify the selected declaration and dependency path, and include a
header location when available. Warnings from Clang are reported on stderr.

The output follows the language specification; compiler acceptance is a separate
check. In particular, both compilers (bootstrap/go and scarpc) reject a record containing
a function pointer whose signature passes that same record by value, even though
[SPEC-types-records](../../docs/language_spec/types-and-memory.md#spec-types-records)
permits recursion through pointers. c2scarp generates and validates that layout;
its tests keep this generation case separate from the executable compiler cases.

## Tests

```sh
make test   # c2scarp is one of its suites
# Or use an already-built compiler:
python3 tests/c2scarp.py --compiler out/scarpc
```

The suite checks deterministic generation, qualifiers, dependency naming and
opaque types, rejected declarations and preserved output, then compiles and
executes generated SCARP with C. It compares sizes/alignments, exercises C
`offsetof` locations through actual SCARP field writes, aggregate arguments and
returns (structs and unions), variadic calls, callbacks and symbol aliases. The glibc test reads `stat` and `timespec`
fields and opens/closes `/dev/null` through the generated opaque FILE pointer.

Implementation references: LLVM's [libclang C API](https://clang.llvm.org/doxygen/group__CINDEX.html)
provides semantic type/layout queries; the [Clang AST](https://clang.llvm.org/docs/IntroductionToTheClangAST.html)
provides supplementary declaration attributes.
