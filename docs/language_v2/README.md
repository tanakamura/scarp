# SCARP version 2, draft

[Version 1](../language_spec/README.md) is frozen. These are additions to it, which `out/scarpc` has; they may change.
The seed (`bootstrap/go`) has them but for those of [machine.md](machine.md) and [vectors.md](vectors.md), and gives no
warnings. A program of version 1 keeps its meaning, but for these names, which are
now those of types: `u8x16`, `f32x4` and the others of [vectors.md](vectors.md).

| Document | Content |
|---|---|
| [machine.md](machine.md) | functions that are one machine instruction: `insn`, `intrinsic`, `needs`, `--features` |
| [syntax.md](syntax.md) | characters `'a'`, and `let (a, b) = e` |
| [pointers.md](pointers.md) | `ptrcast` from an address |
| [mmio.md](mmio.md) | `mmio_read` and `mmio_write`: accesses made just as written |
| [vectors.md](vectors.md) | vector types of 16 and 32 bytes and their operators |
