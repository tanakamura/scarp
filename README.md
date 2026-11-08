# scarpc

The compiler of SCARP, written in SCARP, with the Go seed that builds it the first time.

```sh
make            # out/scarpc and out/scarp-run (needs go and cc)
out/scarpc check main.scarp
out/scarpc main.scarp -o prog.o && cc -no-pie prog.o -o prog
```

`make test` runs the test suites on `out/scarpc` (it also needs python3, and clang with its Python bindings
for c2scarp). `make bootstrap` builds only the seed (`out/bootstrap/scarpc`); `make scarpc` builds the seed, then scarpc in
three stages, and checks that scarpc builds itself to the same object.

| Directory | Contents |
|---|---|
| [docs/language_spec](docs/language_spec/README.md) | the language specification |
| [docs/user_guide](docs/user_guide/README.md) | writing, building, debugging, `refs`/`stmt`/`debug` |
| [scarpc](scarpc) | the compiler, in SCARP |
| [bootstrap/go](bootstrap/go) | the seed compiler, in Go |
| [examples](examples) | aobench, a JSON formatter, clox, ports, small programs, and the isolated examples of each rule ([specs](examples/specs/README.md)) |
| [tools/c2scarp](tools/c2scarp/README.md) | SCARP declarations of C structs, unions and functions from C headers |
| [emacs](emacs) | an Emacs mode |
| [tests](tests) | the test programs (`make test`) |
| [runtime](runtime) | output functions some examples and tests link |
