.DEFAULT_GOAL := all

GO ?= go
CC ?= cc
PYTHON ?= python3

BOOTSTRAP := $(CURDIR)/out/bootstrap/scarpc

.PHONY: all bootstrap scarpc test clean

all: scarpc

# The seed compiler, written in Go (bootstrap/go).
bootstrap:
	mkdir -p out/bootstrap
	$(GO) -C bootstrap/go build -o $(BOOTSTRAP) .

# scarpc (scarpc/, written in SCARP) in three stages: the seed builds stage 1, stage 1 builds the compiler
# out/scarpc, and out/scarpc must build itself to the same object. out/scarp-run runs a program and reports
# where it crashed; out/scarp-driver links programs with out/scarpc.
scarpc: bootstrap
	mkdir -p out/stage1
	$(BOOTSTRAP) scarpc/main.scarp -o out/stage1/scarpc.o
	$(CC) out/stage1/scarpc.o -lm -o out/stage1/scarpc
	out/stage1/scarpc scarpc/main.scarp -o out/scarpc.o
	$(CC) out/scarpc.o -lm -o out/scarpc
	out/scarpc scarpc/cmd/scarp-run/main.scarp -o out/scarp-run.o
	$(CC) out/scarp-run.o -o out/scarp-run
	out/scarpc scarpc/driver.scarp -o out/scarp-driver.o
	$(CC) out/scarp-driver.o -o out/scarp-driver
	out/scarpc scarpc/main.scarp -o out/stage3.o
	cmp out/scarpc.o out/stage3.o

# out/scarpc, with as, ld and objcopy guarded and every compile's debug information checked, passes the
# fixtures (one thread and 16) and the test suites; gives the same output whatever its threads, the order of
# its tasks and its cache; stops on a source changed during the build; gives back all the memory it takes;
# links programs that run as those cc links do; and compiles functions of thousands of lines in time and memory in
# proportion. tests/bench/bench.py measures the code it makes, beside clang's.
test: scarpc
	$(PYTHON) tests/spec_examples_metadata.py
	$(PYTHON) tests/spec_examples.py --validate-only
	$(PYTHON) tests/acceptance.py --compiler out/scarpc --runner out/scarp-run
	$(PYTHON) tests/schedule_determinism.py --compiler out/scarpc
	$(PYTHON) tests/wasm.py --compiler out/scarpc
	$(PYTHON) tests/wasm_module.py --compiler out/scarpc
	$(PYTHON) tests/insn.py --compiler out/scarpc
	$(PYTHON) tests/hints.py --compiler out/scarpc
	$(PYTHON) tests/seed.py --seed $(BOOTSTRAP) --compiler out/scarpc
	$(PYTHON) tests/link.py --compiler out/scarpc --driver out/scarp-driver
	$(PYTHON) tests/compile_cache.py --compiler out/scarpc
	$(PYTHON) tests/source_changed.py --compiler out/scarpc
	$(PYTHON) tests/check_leaks.py --compiler out/scarpc
	$(PYTHON) tests/large.py --compiler out/scarpc --seed $(BOOTSTRAP)

clean:
	rm -rf out
