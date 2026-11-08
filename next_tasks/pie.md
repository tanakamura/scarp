# PIE で link できるようにする（`-no-pie` をなくす）

## いまの制限

`cc` の既定は PIE（位置独立実行ファイル）。scarpc が書く object は、次のどちらかを含むと PIE に link できない。

| 書いたもの | 今の命令と relocation | ld の誤り |
|---|---|---|
| C の関数の address（`&puts`、`*fn` に入れる） | `lea rax, [rip+puts]`・`R_X86_64_PC32` | `relocation R_X86_64_PC32 against symbol 'puts' can not be used when making a PIE object` |
| C のデータ（`V stdout: *u8 extern "stdout"`）の読み書き・address | `[rip+stdout]`・`R_X86_64_PC32` | 同じ |

shared library の記号の address は load するまで決まらないので、GOT（global offset table）を通して読む必要がある。
呼び出し（`call puts`）は `R_X86_64_PLT32` で、PIE でも問題ない。program の中で定義した記号（関数、`V` の定義、
`.rodata`、label）への `R_X86_64_PC32` もそのままでよい。

確かめたこと：scarpc 自身と aobench は今でも `-no-pie` なしで link でき、動く（外の関数の address も外のデータも使わない）。
`&puts` を取る program は上の誤りで link できない。言語仕様と target ABI（`docs/implementation_note/target-abi.md`）は
`-no-pie` を求めていない。制限は実装（codegen と object の書き出し）だけにある。

## 変えること

外の記号（その object で定義していない関数と `V ... extern`）の address を、GOT から読む形にする。

```text
今:   lea rax, [rip+sym]                 R_X86_64_PC32  sym-4
後:   mov rax, [rip+sym@GOTPCREL]         R_X86_64_REX_GOTPCRELX  sym-4   (REX.W 付きの mov なので REX_GOTPCRELX = 42)
```

外のデータの読み書きは、上で address を register に入れてから、その register で読み書きする。`[rip+sym]` を
直接 load・store の operand にしない。

GNU as は `mov rax, QWORD PTR [rip+sym@GOTPCREL]` に `R_X86_64_REX_GOTPCRELX` を出す（`-mrelax-relocations=yes` が既定）。
`tests/object_elf.py` は as の出力と relocation を比べるので、同じ型にそろえる。ld はこれを、静的に解決できるときは
`lea` に緩和する。

### scarpc（scarpc/）

1. **どれが外の記号か**：関数は `extern` の F（定義のない function、label が C の記号）、データは `VExternalData` で
   `defined` が false のもの。export した F・定義した V は中の記号のまま。
2. **IR**（`ir/irgen.scarp`）：外の記号の address は今 `ig_sym_addr`（`IR_SYM_ADDR`）で作る
   （`irgen.scarp` の 361 行付近の外のデータ、420・506 行付近の関数の address）。外の記号用に GOT から読む値を作る
   （例：`IR_GOT_ADDR` を足す、または `IR_SYM_ADDR` に外かどうかの印を付ける）。
3. **命令選択**（`backend/isel.scarp`）：`IR_SYM_ADDR` を load・store の address に畳み込む所（`isel.scarp` 75・127 行付近）は、
   外の記号では畳み込まない。GOT から読む値は `mov r64, [rip+sym@GOTPCREL]` にする。
4. **operand と encoder**（`backend/mir.scarp`・`backend/encode.scarp`）：rip 相対の operand に「GOT を通す」印を足す。
   encoder は `enc_field` に relocation の種類（今は `plt: bool`）を渡しているので、PC32・PLT32・REX_GOTPCRELX の
   3 つを持てるようにする（`Relocation.plt` を種類の数に変える）。
5. **object**（`backend/object.scarp`）：`R_X86_64_REX_GOTPCRELX`（42）を書く。`R_X86_64_PC32`・`PLT32` の定数の隣に足す。
6. **assembly**（`backend/asm.scarp`、`-S`）：`[rip+sym@GOTPCREL]` と書く。
7. **debug 情報・`scarpc debug`**（`backend/debug.scarp`、`query/query_core.scarp` の命令の綴り）：新しい operand を綴れるようにする。
   PIE の binary は link した address とは別の所に load される。`scarpc debug` は `--core`・`--pid` で実際の address を
   読む（`docs/user_guide/debugging.md` にある）。`scarp-run` が core の load 位置を正しく渡すことを確かめる。

### Go の種（bootstrap/go/）

scarpc と同じものを持たせる（scarpc の stage 1 を作るのに使い、test も同じ suite が通る必要がある）。

- `backend/codegen.go`：外の記号の address は `vm_emit(context, VM_LEA, ..., vm_rip(...))` で作っている
  （187 行付近の `vaglobal_label` で外のデータ、967・1059 行付近の関数の address）。外のときは GOT から `mov` する。
  外のデータの読み書きもこの address を通す。
- `backend/encode.go`：`field(target, plt)` と `relocation.plt` を relocation の種類にする（447–451 行付近）。
- `backend/object.go`：`rX8664PLT32` の隣に REX_GOTPCRELX を足す（139–143 行付近）。
- `backend/asm.go`：`-S` の綴り。
- `query/`：命令の綴り。

## 確かめ方

1. **新しい例**：`&puts` を `*fn` に入れて呼ぶ、`V stdout: *u8 extern "stdout"` を読んで `fflush(stdout)` する program を
   `examples/specs` の ok 例か `tests/run/` の fixture に足す。`cc` の既定（PIE）で link して動くこと。
2. **as との一致**：`tests/object_elf.py`・`tests/object_layout.py` が、新しい命令と relocation でも as の出力と一致すること
   （両方とも `-S` を as にかけた object と、直接書いた object を比べている）。
3. **PIE で全部**：下の `-no-pie` をすべて外して `make test` が通ること。scarpc 自身も PIE で作り、
   stage 2 と stage 3 の object が一致すること。
4. **速さ**：外の記号の address は 1 回の load が増える。scarpc の自己 build の時間と aobench の時間が変わらないことを見る
   （外の関数の address を取る所・外のデータを読む所はどちらにもほとんどない）。

## `-no-pie` を外す所

```sh
grep -rn -- '-no-pie' Makefile tests docs examples runtime tools README.md
```

- `Makefile`（scarpc・scarp-run の link）
- `tests/`：`run_tests.sh`、`integer_ops.py`、`float_conversion.py`、`spec_examples.py`、`json_scarp_smoke.py`、`nesting.py`、
  `c2scarp.py`、`debug_server.py`、`compile_cache.py`、`check_leaks.py`
- `docs/user_guide/building.md`（`cc -no-pie prog.o -o prog`）、`README.md`、`examples/json/README.md`
- `docs/user_guide/debugging.md` の PIE についての注意は、PIE が普通になるので書き直す

## 仕様

言語仕様は変えない。`docs/implementation_note/target-abi.md` に「object は PIE にも PIE でない実行ファイルにも link できる。
外の記号の address は GOT を通す」と 1 行足す。
