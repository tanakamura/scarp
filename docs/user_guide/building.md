# ビルドと実行

```sh
make                                   # out/scarpc を作る（go と cc が必要）
out/scarpc check main.scarp            # 検査だけ。成功すると何も出さない
out/scarpc main.scarp -o prog.o        # ELF object を直接書く（as・ld は使わない）
out/scarpc main.scarp -S -o prog.s     # 同じコードの assembly
cc prog.o -o prog                       # C の linker で実行ファイルにする
out/scarpc fmt a.scarp                 # 標準の整形で出力する
```

- 引数は入口ファイル 1 つ。そこから `mod name` が `name/lib.scarp` を、`source name` が `name.scarp` を読み、
  読んだファイル全部が 1 つのプログラムになる（[module](writing.md#module)）。
- 診断は既定で stderr に JSON。`--diagnostic-format=plain` で `file:line:col: error E0501: ...` の形になる。
  どちらも、その行と前の 2 行に、桁を指す `^` を付けて出す（JSON では `context`）。
- 同じ名前の unknown name は、最初の使用に 1 件だけ出し、`used N times` と使用の数を書く。
- runtime の出力関数を使うときは `python3 runtime/build.py --out out/scarp_rt.o` で作った object も link する。
- `libm` の関数（`sqrt` など）は extern で宣言し、`cc ... -lm` で link する。

## 作り方と option

`make` は Go で書いた種（`out/bootstrap/scarpc`、`make bootstrap` で作るもの）で SCARP で書いた compiler を作り、
それで自分自身をもう一度作って `out/scarpc` にする（同じ object になることも確かめる）。`out/scarpc` には次の option もある。

| option | 意味 |
|---|---|
| `--jobs N` | 使う thread の数。既定は CPU の数 |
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
            # c2scarp。thread・task の順・cache で出力が変わらないこと、memory をすべて返すことも確かめる
```
