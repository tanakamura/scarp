# scarpc

The compiler of SCARP, written in SCARP, with the Go seed that builds it the first time.

```sh
make            # out/scarpc, out/scarp-driver and out/scarp-run (needs go and cc)
out/scarpc check main.scarp
out/scarp-driver main.scarp -o prog                # an executable, without cc or ld
out/scarpc main.scarp -o prog.o && cc prog.o -o prog
out/scarpc main.scarp --target wasm32 -o prog.o     # or wasm64: an object for wasm-ld
out/scarpc main.scarp --target wasm32 --emit=exe -o prog.wasm   # a module for a browser, without wasm-ld
```

`make test` runs the test suites on `out/scarpc` (it also needs python3, and clang with its Python bindings
for c2scarp; the wasm targets are tested where clang, wasm-ld, llvm-objdump and wasmtime are found). `make bootstrap` builds only the seed (`out/bootstrap/scarpc`); `make scarpc` builds the seed, then scarpc in
three stages, and checks that scarpc builds itself to the same object.

| Directory | Contents |
|---|---|
| [docs/language_spec](docs/language_spec/README.md) | the language specification |
| [docs/language_v2](docs/language_v2/README.md) | additions in draft: machine instructions, vectors, characters |
| [docs/user_guide](docs/user_guide/README.md) | writing, building, debugging, `refs`/`stmt`/`debug` |
| [scarpc](scarpc) | the compiler, in SCARP: `syntax`, `check`, `ir` and `build` are shared by the targets (`target`), `backend/x86_64`, `backend/aarch64` and `backend/wasm` make their code, `link` and `elf` make objects and executables of it; `driver.scarp` is `scarp-driver` |
| [bootstrap/go](bootstrap/go) | the seed compiler, in Go (x86-64 only) |
| [examples](examples) | aobench, a JSON formatter, clox, ports, small programs, and the isolated examples of each rule ([specs](examples/specs/README.md)) |
| [tools/c2scarp](tools/c2scarp/README.md) | SCARP declarations of C structs, unions and functions from C headers |
| [emacs](emacs) | an Emacs mode |
| [tests](tests) | the test programs (`make test`) |
| [runtime](runtime) | output functions some examples and tests link |
