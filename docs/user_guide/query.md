# scarpc refs and stmt

`scarpc refs` lists where a name is used, by name resolution: a same-named local, a field of another record or the
text of a string or comment does not count. `scarpc stmt` shows the statement at a position with its neighbours.
Both read the program from its files each time and name code by `file:line:column`, as `scarpc check` and `rg` do.
Rules in detail: [spec](../iter2/query.md). Crashes: [debugging.md](debugging.md).

```sh
scarpc refs src/main.scarp report_error          # a declaration's name or module path (util::base)
scarpc refs src/main.scarp src/vm.scarp:42:17    # the name written at that position
scarpc stmt src/main.scarp src/vm.scarp:42 --context 2
```

| Question | Text tools | Command |
|---|---|---|
| uses of a function, type or constant | `rg -n 'name'` (also same-named locals, fields, strings) | `scarpc refs ENTRY name` |
| uses of a local, parameter or field | | `scarpc refs ENTRY file:line:col` at its declaration or a use |
| the statement at a diagnostic's line | `sed -n 40,46p f.scarp` | `scarpc stmt ENTRY f.scarp:42 --context 3` |

```
$ scarpc refs src sum
refs: 4 found
  src/main.scarp:6:6 Let (declaration) in scan  let sum: i32 = 0
  src/main.scarp:9:3 Name in scan  sum = cvt(i32, sum + x)
  src/main.scarp:9:18 Name in scan  sum = cvt(i32, sum + x)
  src/main.scarp:11:6 Name in scan  ret sum
$ scarpc stmt src src/main.scarp:8:16 --context 1
stmt src/main.scarp:8:3 Let, statement 1 of 3
>     8  		let x: i32 = values[i * 2]
      9  		sum = cvt(i32, sum + x)
```

- `refs` shows 50 uses and then says `50 shown of 462 found`; raise `--limit N`.
- A name no declaration has means the one parameter, field or local so called; if several have it, the reply lists
  them and a position picks one.
- `--json` prints the reply as JSON: `{"results": [{"op", "ok", "found": [{"at", "kind", "decl", "text"}]}], "text"}`.
  A failure has `"ok": false` with `code` and `message`, and the exit status is 1.
