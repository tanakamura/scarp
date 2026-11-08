.DEFAULT_GOAL := all

GO ?= go
CC ?= cc

BOOTSTRAP := $(CURDIR)/out/bootstrap/scarpc

.PHONY: all bootstrap scarpc clean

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

clean:
	rm -rf out
