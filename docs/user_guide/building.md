# ビルドと実行

```sh
make                                   # out/scarpc を作る（go と cc が必要）
out/scarpc check main.scarp            # 検査だけ。成功すると何も出さない
out/scarpc main.scarp -o prog.o        # ELF object を直接書く（as・ld は使わない）
out/scarpc main.scarp -S -o prog.s     # 同じコードの assembly
cc prog.o -o prog                       # C の linker で実行ファイルにする
out/scarp-driver main.scarp -lm -o prog # 1 回で実行ファイルまで作る（cc・ld は使わない）
out/scarpc fmt a.scarp                 # 標準の整形で出力する
```

- 引数は入口ファイル 1 つ。そこから `mod name` が `name/lib.scarp` を、`source name` が `name.scarp` を読み、
  読んだファイル全部が 1 つのプログラムになる（[module](writing.md#module)）。
- 診断は既定で stderr に JSON。`--diagnostic-format=plain` で `file:line:col: error E0501: ...` の形になる。
  どちらも、その行と前の 2 行に、桁を指す `^` を付けて出す（JSON では `context`）。
- 警告は `warning W0601: ...`（JSON では `severity` が `warning`）と出る。警告だけなら終了状態は 0（[警告](writing.md#警告)）。
- 同じ名前の unknown name は、最初の使用に 1 件だけ出し、`used N times` と使用の数を書く。
- runtime の出力関数を使うときは `python3 runtime/build.py --out out/scarp_rt.o` で作った object も link する。
- `libm` の関数（`sqrt` など）は extern で宣言し、`-lm` を付けて link する。
- `scarp-driver` と、scarpc に実行ファイルを書かせる `--emit=exe` は [実行ファイルを作る](linking.md)。

## target

`--target` で、コードを作る対象を選ぶ。既定は scarpc を動かしている機械。`check` にも付けられる（`usize` の幅で結果が変わるため）。

| `--target` | 出力 | pointer・`usize` |
|---|---|---|
| `x86_64-linux`、`x86_64-freebsd` | ELF object、`-S` は GNU as の Intel 記法 | 64 bit |
| `aarch64-linux`、`aarch64-android` | ELF object、`-S` は GNU as の記法 | 64 bit |
| `wasm32` | wasm の relocatable object、`--emit=exe` で module、`-S` は LLVM の記法 | 32 bit |
| `wasm64` | 同上（memory64） | 64 bit |

```sh
out/scarpc main.scarp --target wasm32 --emit=exe -o prog.wasm   # browser で動く module（linker は使わない）
out/scarpc main.scarp --target wasm32 -o prog.o                 # C などと link する object
clang --target=wasm32 -nostdlib -Wl,--no-entry -Wl,--export=f prog.o -o prog.wasm   # export "f" の関数を外へ出す
```

- `--emit=exe` は `.scarp` だけから module を作る（[browser で動かす module](linking.md#browser-で動かす-wasm-の-module)）。ほかの object や C の library と合わせるときは、object を `wasm-ld` か clang で link する。
- C の library を使うプログラムは、その target 用の libc（wasi-libc など）と link する。`main` の symbol は clang と同じで、
  引数が 2 個なら `__main_argc_argv`、0 個なら `main` と `__main_void`。結果の型は `i32` にする。
- wasm の関数は型まで一致しないと link できない。extern の宣言は C の宣言と同じ幅にする（`size_t` は `usize`。wasm32 で `u64` にすると誤り）。
- wasm32 では `usize` は `u32` と同じ型になる。`u64` の値を `usize` の所に置くには `cvt` が要る。
- `returns_twice` の関数（`setjmp`）の呼び出しは、wasm では誤りになる。
- `scarpc debug`・`refs`・`stmt` と `--verify-debug` は x86-64 だけ。aarch64 と wasm の object に DWARF は付かない。
- [機械語命令](../language_v2/machine.md)（`insn`）は x86-64 だけ。aarch64 と wasm では誤りになる。
- `call_indirect` を含む wasm64 の `-S` は、LLVM 23 の assembler では組み立てられない（clang 自身の `-S` も同じ）。object を使う。

配置と呼び出し規約は [target ABI](../implementation_note/target-abi.md)。

## 作り方と option

`make` は Go で書いた種（`out/bootstrap/scarpc`、`make bootstrap` で作るもの）で SCARP で書いた compiler を作り、
それで自分自身をもう一度作って `out/scarpc` にする（同じ object になることも確かめる）。`out/scarpc` には次の option もある。

| option | 意味 |
|---|---|
| `--target NAME` | コードを作る対象（[target](#target)） |
| `--features LIST` | x86-64 で使ってよい命令の拡張（`popcnt,bmi2` など。`x86-64-v2`・`x86-64-v3` はその水準の全部）。既定はなし（[機械語命令](../language_v2/machine.md)） |
| `--fill-uninit` | [`uninit(T)`](../language_v2/uninit.md) の変数を、宣言のたびに `0xA5` で埋める。書く前に読む誤りを、目立つ値として見つけやすくする |
| `--jobs N` | 使う thread の数。既定は CPU の数。cache があるときは 8 本までで始め、作り直す関数が多ければ残りも使う |
| `--cache-dir DIR` | compile cache の置き場所。既定は `$XDG_CACHE_HOME/scarpc`、なければ `~/.cache/scarpc` |
| `--no-cache` | cache を読まず、書かない |
| `--verify-cache` | cache から取る関数も作り直し、保存した結果と違えば誤りにする（cache の不具合を探す） |
| `--task-log FILE` | task ごとの実行の記録（種類、鍵、worker、時刻、前提、cache の緑・赤）を書く |
| `--trace FILE` | compile 全体と task ごとの時間を Chrome trace の形式で書く。Perfetto（ui.perfetto.dev）で開ける |
| `--schedule-seed N` | task を実行する順を乱数で決める（並列の不具合の切り分け） |
| `--verify-debug` | debug 情報の整合性も検査する（`make test` が使う） |
| `--stats` | 時間と、確保した memory（持ち主の種類ごとの量と、最大）を JSON で標準出力に書く |
| `--check-leaks` | どの command でも、終わりに、確保した memory がすべて返されたことを確かめる。残っていれば種類ごとの量を出し、終了状態 3 で終わる（`make test` が使う） |
| `--poison-free` | 返した memory を決まった byte で埋める。返した後の読み書きを、壊れた値として見つけやすくする |

- 出力は `--jobs`、`--schedule-seed`、cache によらず同じ。
- cache は、関数ごとに、検査と codegen の結果と、そのとき読んだ名前・型・定数の指紋を保存する。
  次の build で指紋が全部同じ関数は、保存した結果を使う。`-S`、`check`、`--verify-debug` では使わない。

## テスト

```sh
make test   # out/scarpc で、実行 fixture、整数・浮動小数の変換、object 形式、examples、仕様の例、refs・stmt・debug、
            # c2scarp、実行ファイルの link（cc の結果との比較）、wasm32・wasm64（clang・wasm-ld・llvm-objdump・wasmtime があるときだけ。`--emit=exe` の module は node があるとき）。thread・task の順・cache で出力が変わらないこと、memory をすべて返すことも確かめる
```
