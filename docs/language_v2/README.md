# SCARP version 2, draft

[Version 1](../language_spec/README.md) is frozen. These are additions to it, which `out/scarpc` has and the seed
(`bootstrap/go`) does not; they may change. A program of version 1 keeps its meaning, but for these names, which are
now those of types: `u8x16`, `f32x4` and the others of [vectors.md](vectors.md).

| Document | Content |
|---|---|
| [machine.md](machine.md) | functions that are one machine instruction: `insn`, `intrinsic`, `needs`, `--features` |
| [pointers.md](pointers.md) | `ptrcast` from an address |
| [mmio.md](mmio.md) | `mmio_read` and `mmio_write`: accesses made just as written |
| [vectors.md](vectors.md) | vector types of 16 and 32 bytes and their operators |
