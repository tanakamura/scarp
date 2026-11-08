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
# where it crashed.
scarpc: bootstrap
	mkdir -p out/stage1
	$(BOOTSTRAP) scarpc/main.scarp -o out/stage1/scarpc.o
	$(CC) -no-pie out/stage1/scarpc.o -lm -o out/stage1/scarpc
	out/stage1/scarpc scarpc/main.scarp -o out/scarpc.o
	$(CC) -no-pie out/scarpc.o -lm -o out/scarpc
	out/scarpc scarpc/cmd/scarp-run/main.scarp -o out/scarp-run.o
	$(CC) -no-pie out/scarp-run.o -o out/scarp-run
	out/scarpc scarpc/main.scarp -o out/stage3.o
	cmp out/scarpc.o out/stage3.o

# out/scarpc, with as, ld and objcopy guarded and every compile's debug information checked, passes the
# fixtures (one thread and 16) and the test suites; gives the same output whatever its threads, the order of
# its tasks and its cache; stops on a source changed during the build; and gives back all the memory it takes.
test: scarpc
	$(PYTHON) tests/spec_examples_metadata.py
	$(PYTHON) tests/spec_examples.py --validate-only
	$(PYTHON) tests/acceptance.py --compiler out/scarpc --runner out/scarp-run
	$(PYTHON) tests/schedule_determinism.py --compiler out/scarpc
	$(PYTHON) tests/compile_cache.py --compiler out/scarpc
	$(PYTHON) tests/source_changed.py --compiler out/scarpc
	$(PYTHON) tests/check_leaks.py --compiler out/scarpc

clean:
	rm -rf out
