# JSON parser and formatter

`scarp/` parses a JSON file into a tree of records (object members in input order, numbers kept as
their validated text) and prints it formatted, compact (`--compact`) or only validated (`--check`).
`zig/` is a Zig implementation of the same tool for comparison; `fixtures/` holds inputs.

```sh
out/scarpc $(find examples/json/scarp -name '*.scarp') -o out/jsonfmt.o && cc -no-pie out/jsonfmt.o -o out/jsonfmt
out/jsonfmt examples/json/fixtures/representative.json
```

`tests/json_scarp_smoke.py` checks five small inputs. String escapes are kept as written; UTF-8 and
surrogate-pair validation is incomplete.
