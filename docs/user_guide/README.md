# User guide

| Guide | Use it for |
|---|---|
| [writing.md](writing.md) | Writing SCARP: declarations, statements, expressions, integer rules, common diagnostics, C interop |
| [building.md](building.md) | Compiling, linking, running and testing |
| [linking.md](linking.md) | Making executables: `scarp-driver`, C libraries, programs without one, and `scarpc --emit=exe` |
| [query.md](query.md) | Uses of a name by resolution (`scarpc refs`) and the statement at a position (`scarpc stmt`) |
| [debugging.md](debugging.md) | Why a program crashes: `scarp-run`, and `scarpc debug` for addresses, backtraces and values |

Start with [writing.md](writing.md).

## Tools

`make` builds them into `out/`; a prepared workspace has them in `bin/`, on `PATH`.

| Tool | Use |
|---|---|
| `scarpc` | the compiler (`scarpc check ENTRY.scarp`, `-o FILE.o`), the formatter (`scarpc fmt`) and its questions (`scarpc refs`, `stmt`, `debug`) |
| `scarp-driver` | makes an executable: finds the C library and the `-l` libraries and has `scarpc` compile and link ([linking.md](linking.md)) |
| `scarp-run` | run a program; when it dies on a signal, it reports the failed check, the calls and the values of the expressions ([debugging.md](debugging.md)) |

The rules behind them are in the [language specification](../language_spec/README.md).
Complete programs are in [examples](../../examples), one rule per case in [examples/specs](../../examples/specs/README.md).
