# SCARP runtime

Runtime services for SCARP programs are implemented in SCARP; libc provides the OS
primitives. There are no C source files or C compilation steps here.

* `scarp_rt.scarp`: integer/character output and process exit for programs.
* `build.py`: compiles `scarp_rt.scarp` with a SCARP compiler and packages it with `ld -r`.

```sh
python3 runtime/build.py --out out/scarp_rt.o
python3 runtime/build.py --compiler out/no-binutils/scarpc --out out/scarp_rt.o
```

`--compiler` defaults to `out/scarpc` (`make`). Each invocation uses a fresh
temporary directory, so obsolete objects and concurrent builds cannot contaminate
its link input. The packaged object is published by rename only after a successful
build; failures preserve the prior output and temporary files are removed.

Link the resulting relocatable object alongside SCARP program objects using an
external C linker. The execution fixtures (`tests/run_tests.sh`) build it with the
compiler under test and cover signed/unsigned output extremes and buffered output on exit.

The target is Linux x86-64 with glibc.
