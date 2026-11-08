# Debugging

> scarpc v1 optimizes the code: a value it keeps only in a register, or computes away, may be missing from `values`
> and from the backtrace (shown as optimized out). The values it does show are right. A local the code never reads
> or writes has no place: its entry in `locals` has `"optimized_out": true` and no `location` or `address`.
> A small function that calls nothing and needs no stack has no frame: no prologue, its CFA is `rsp+8`, and its
> locals are optimized out; the backtrace still finds its caller.

## scarp-run

Run a program through `scarp-run` to see why it crashes. If it does not crash, its output and exit status are unchanged.
On a signal it writes a core file and prints to stderr the failed check, the calls, and the values of the expressions
there; the exit status is 128+signal.

```sh
scarp-run --entry src ./p args...        # --entry: the program's entry file or directory
```

```
scarp-run: ./p killed by SIGILL (a run-time check failed); core in /tmp/scarp-run-573993.core
backtrace: 2 frames
  #0 0x4012c5 scan+0x1a5  ud2  # src/main.scarp:8:16 Index trap  values[i * 2]
     locals limit:u64 @0x7fff7ef6fff0, values:[i32;4] @0x7fff7ef6ffe0, i:u64 @0x7fff7ef6ffd8, sum:i32 @0x7fff7ef6ffd0
  #1 0x4012fa main+0x2a  call .Lscarp_fn_0  # src/main.scarp:14:6 Call code  scan(9)
  then 0x7facce627781, outside the program's code
values frame #0 0x4012c5 scan+0x1a5: ud2, in src/main.scarp:8:3
  src/main.scarp:8:16 Name values = at 0x7fff7ef6ffe0  (^storage [i32;4], [rbp-320])
  src/main.scarp:8:23 Name i = 2  (u64, [rbp-304])
  src/main.scarp:8:23 Binary i * 2 = 4  (u64, rax)
```

Code expanded from an inline call (`inline f(x)`) shows as frames of its own, marked `[inlined f]`, above the frame
that holds it; they share its address, and each lists its own locals:

```
  #0 0x401624 main+0x294 [inlined at]  ud2  # t.scarp:5:6 Index trap context 3  s[k]
  #1 0x401624 main+0x294 [inlined get]  ud2  # t.scarp:9:13 Call code context 2  inline at(s, i)
  #2 0x401624 main+0x294  ud2  # t.scarp:14:15 Call code  inline get(s, n)
```

Positions are `file:line:column`: `scarpc stmt src src/main.scarp:8:16 --context 2` shows the code. The binary must be
built from the files as they are: after changing them, build again, or the answer is `BINARY_MISMATCH`.

## scarpc debug

`scarpc debug [--json] ENTRY OP --option value...` maps addresses to code by generating the program again from its
files; nothing is embedded in the binary (design: [debug_server.md](../iter2/debug_server.md)). `--at` takes a name or
`file:line[:col]`.

| Request | Result |
|---|---|
| `locate --binary B --address 0x41446c`, or `locate --function F --offset N` | the instruction, the node it came from (a run-time check's `ud2` gives the check's node, role `trap`), the frame layout, the visible locals with their places |
| `instructions --at X [--binary B] [--limit N]` | the node and the instructions made from it, with addresses (for gdb's `break *0x...`); a node without instructions gives the reason |
| `backtrace --binary B --core C [--limit 64]` | the frames of a core file: instruction, node, addresses of the visible locals |
| `values --binary B --core C [--frame N] [--at X]` | the results of the subexpressions already computed in the frame's statement (or in X) |

- A PIE binary (the `cc` default) is loaded elsewhere than linked: pass `--core C` or `--pid N` to get its addresses;
  without them addresses are link-time ones (as `objdump -d`).
- Make a core with gdb's `gcore` or `coredumpctl dump -o core`.
- `values` shows only results still in a register or the frame: not those of earlier loop iterations or overwritten
  registers. Aggregates, storage and views show their address (`at 0x...`). In a caller's frame only results stored
  in the frame are shown. `--frame N` counts the frames as `backtrace` lists them, inlined ones included.
