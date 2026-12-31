# 実行ファイルを作る

```sh
out/scarp-driver main.scarp -o prog                  # C library を使う program
out/scarp-driver main.scarp foo.o -L lib -lfoo -lm -o prog
out/scarp-driver -static main.scarp -o prog          # C library も中に入れた、1 file で動く program
out/scarp-driver --libc=none main.scarp -o prog      # C library を使わない program
```

`make` が `out/scarpc` と `out/scarp-driver` を並べて作る。x86-64 の Linux と、aarch64 の Android の上で動き、互いの program も、x86-64 の FreeBSD と aarch64 の Linux の program も作れる。`cc prog.o -o prog` で link してもよい。

仕事は 2 つの command に分かれている。

| | scarp-driver | scarpc |
|---|---|---|
| すること | C library の start file と library を探し、順に並べて、scarpc を 1 回起動する | `.scarp` をコンパイルし、渡された ELF file と 1 回で link する |
| 知らないこと | 記号、relocation、section | 探す directory、`-l`、C library や GCC の置き場所 |

driver は scarpc に置き換わる（`exec`）ので、診断と終了状態は scarpc のもの。`cc`・`as`・`ld` は使わない。

## scarp-driver

| option | 意味 |
|---|---|
| `-o FILE` | 出力 |
| `-L DIR`、`-l NAME`、`-l:FILE` | `DIR` と system の directory から `libNAME.so`、なければ `libNAME.a`、または `FILE` そのものを探す |
| `-Bstatic`、`-Bdynamic` | 以後の `-l` で `.a` だけを使う、元に戻す |
| `-static` | C library も `.a` から link した静的な実行ファイル（[下](#静的-link)） |
| `--arch ARCH`、`--libc LIBC` | 作る program の machine（`x86_64`、`aarch64`）と C library（`glibc`、`musl`、`freebsd`、`android35` など）（[下](#ほかの-machine-と-c-library)）。`--libc=none` は C library なし（[下](#c-library-なし)） |
| `--target TRIPLE` | 上の 2 つをまとめた書き方 |
| `--sysroot DIR` | 作る program の system の `/` に当たる directory。`-L=DIR` はその中の `DIR` |
| `--gcc-dir DIR` | `crtbeginS.o` と `libgcc.a` のある directory。Android では `libclang_rt.builtins-ARCH-android.a` のある directory |
| `--dynamic-linker PATH` | 起動するときの動的リンカ。既定は machine と C library で決まる（`/lib64/ld-linux-x86-64.so.2` など） |
| `--scarpc PATH` | 使う scarpc。既定は driver の隣 |
| `-v`、`--dry-run` | 起動する command を出す、出すだけで起動しない |

それ以外の `-` で始まる引数は、その位置のまま scarpc へ渡す。値を取るものは `--name=value` の形で書く（`--link-map=prog.map`）。

並べる順は `cc` と同じ。

```text
Scrt1.o crti.o crtbeginS.o  <入力>  libgcc.a libgcc_s libc libgcc.a  crtendS.o crtn.o
```

- `Scrt1.o` などがなければ誤り（C library の開発用 package が要る）。GCC の file は、あれば一番新しい版を使い、なければ並べない（`-v` で、見つからなかったことを表示する）。
- `libc.so` のような linker script は、書かれた file に開いて渡す。読むのは `INPUT`・`GROUP`・`AS_NEEDED` だけ。
- `.scarp` は 1 つ。ほかの SCARP の program は、先に `scarpc -o` で object にして渡す。C++ の object には `-lstdc++ -lm` を付ける。

## ほかの machine と C library

作る program は、machine（`--arch`）と C library（`--libc`）で決まる。書かなければ、この system と同じもの。`--sysroot` を書けば、その中にあるもの。
`--target=aarch64-linux-musl` や `--target=x86_64-unknown-freebsd15.2` は、2 つをまとめた別の書き方。

```sh
scarp-driver --libc=musl main.scarp -o prog                               # musl
scarp-driver --sysroot=/srv/freebsd main.scarp -o prog                    # 別の system の / を写した directory
scarp-driver --arch=aarch64 main.scarp -o prog                            # aarch64 の Linux
scarp-driver --arch=aarch64 --libc=android35 --sysroot=$NDK/sysroot main.scarp -o prog      # Android
```

| | x86_64 | aarch64 |
|---|---|---|
| glibc | 作れる | 作れる |
| musl | 作れる | 作れるはず（動かして確かめていない） |
| freebsd | 作れる | file を並べるところまで |
| android | file を並べるところまで | 作れる |

- `--sysroot` を書かないと、`/`（`/usr/lib/aarch64-linux-gnu` など）、`/usr/aarch64-linux-gnu` のような cross compiler の package の directory の順に探す。
  Arch、Debian、Fedora、openSUSE の package がそのまま見つかる。C library 以外の library も使うときや、ほかの場所にあるときは `--sysroot` を書く。
- GCC の file（`crtbeginS.o`、`libgcc.a`）は sysroot の中、なければこの system の GCC のもの。別の場所なら `--gcc-dir`。
- 違う machine の library は飛ばして次の directory を探す（`-v` で表示する）。C library が見つからないときは止まり、この system のもので代えない。
- sysroot の中の linker script と symbolic link の絶対 path は、sysroot の下の path として読む。
- `--sysroot=ssh://…` はまだ使えない。

Android の program は、NDK の file から作る。

- `--sysroot` に、NDK の `toolchains/llvm/prebuilt/<host>/sysroot` を書く。clang の補助の library は、その隣の `lib/clang` から自動で取る。
- `--libc=android35` の数は Android の版（API）。start file と library が版ごとに違い、program はそれより古い Android では動かないことがあるので、必ず書く。
  `--target=aarch64-linux-android35` と書いてもよい。
- page が 16 KiB の端末でも 4 KiB の端末でも動く。
- `-static` で、thread-local のデータを使う object を link するときは `android29` 以上にする。

FreeBSD の sysroot は、配布物の `base.txz` を展開したものでよい。

探す順と理由は [driver の仕様](../implementation_note/driver.md)。

## scarpc の link

`--emit=exe` か `--emit=static-exe` を付けると、scarpc は object の代わりに実行ファイルを書く。
渡された file だけを読み、何も探さず、何も足さない。

| option | 意味 |
|---|---|
| `--emit=obj`（既定） | object |
| `--emit=exe` | 動的リンクの PIE。`--interp` が要る |
| `--emit=static-exe` | 動的リンカを使わない、固定 address の実行ファイル。`.so` は渡せない |
| `--interp PATH` | 動的リンカ |
| `--start-group` … `--end-group` | 間の archive を、新しく取るものがなくなるまで繰り返し探す |
| `--as-needed`、`--no-as-needed` | 以後の `.so` は、使う記号があるときだけ `NEEDED` に書く |
| `--whole-archive`、`--no-whole-archive` | 以後の archive の object を全部入れる |
| `--rpath DIR` | 起動するときに library を探す directory（`DT_RUNPATH`） |
| `--needed-name NAME` | 次の `.so` が自分の名前（soname）を持たないとき、`NEEDED` に書く名前。既定は渡された path |
| `--export-dynamic` | 実行ファイルの記号を、`dlopen` した library からも見えるようにする |
| `--builtin-start` | C library なしの `_start` と `scarp_syscall` を入れる。thread-local のデータと ifunc は使えない。Linux だけ |
| `--link-map FILE` | section と入力の配置、使った library、記号の出どころを書く |

- 入力は `.scarp`（0 個か 1 個）、`.o`、`.a`、`.so`。種類は中身で見分ける。順番に意味がある（archive は、それまでに足りない記号だけを補う）。
- 値を取る option は `--name value` と `--name=value` のどちらでも書ける。
- 足りない記号と、2 度定義された記号は、参照した file の名前とともに 50 件まで出す。link に失敗すると出力は残らない。
- 記号は起動時にすべて解決し、書けて実行できる memory は作らない（`BIND_NOW`、`GNU_RELRO`）。
- link できないもの：shared library を作ること、`-flto` の object、32 bit の object、`.ctors` を使う古い object（FreeBSD のように、start file が `.ctors` を実行するものは link する）。
  対応するものの一覧と、範囲の決め方は [リンカの範囲](../implementation_note/linker-scope.md)。
  未使用の section の削除と、文字列の統合はしない。zlib 以外で圧縮した debug 情報は、警告して除く。

## 静的 link

`-static` は、`crt1.o` と `libc.a` などの `.a` だけで、動的リンカの要らない固定 address の実行ファイルを作る。

```text
crt1.o crti.o crtbeginT.o  <入力>  --start-group libgcc.a libgcc_eh.a libc.a --end-group  crtend.o crtn.o
```

- `-l` は `.a` だけを探す。`.a` のない library は使えない。
- musl なら `-static --libc=musl`。
- glibc では、`dlopen`・`getaddrinfo`・`getpwnam`・`iconv` などが、静的 link しても起動した機械の shared library を要る
  （glibc の制約）。GNU ld はこれらを使うと警告するが、scarpc はしない。配る program には musl が向く。
- static PIE は作らない。

## C library なし

`--libc=none` では `_start` が `main(argc, argv, envp)` を呼び、結果を終了状態にする。system call は `scarp_syscall` で呼ぶ。
結果は kernel の返す値そのまま（誤りは負の errno）。

```scarp
unit hello

F scarp_syscall(number: i64, a: i64, b: i64, c: i64, d: i64, e: i64, f: i64) -> i64 extern "scarp_syscall"

F main() -> i32 export "main":
	let text = "hello\n"
	# write の番号は x86-64 では 1、aarch64 では 64。
	scarp_syscall(1, 1, cvt(i64, cvt(usize, text.data)), cvt(i64, text.len), 0, 0, 0)
	ret 0
```

C の object も一緒に link できるが、thread-local のデータと、library の関数（`memcpy` など、compiler が呼ぶものも）は
自分で用意する。GCC では `-ffreestanding -fno-stack-protector` を付ける。

## browser で動かす wasm の module

```sh
out/scarpc main.scarp --target wasm32 --emit=exe -o prog.wasm     # wasm64 も同じ
```

`scarp-driver` は使わない。1 つの `.scarp` の program だけから作り、ほかの object や library とは link しない。

- `export "f"` の関数は、すべて `f` の名前で module から export される。`export` の付いた変数は、その address を値に持つ global になる。
  `main` は自動では呼ばれない。WASI の `_start` もない。
- memory は `memory`、function pointer の表は、使っていれば `__indirect_function_table` の名前で export する。
- extern の関数は、`env` という module から import する。JavaScript から同じ名前の関数を渡す。extern の変数は使えない（誤り）。
- memory は、下から stack（1 MiB）、data、空き。stack があふれると data を壊さずに trap する。
  空きは `__heap_base`（extern の変数として宣言し、その address を使う）から始まり、`memory.grow` で増やせる。
- 関数の名前は name section に入るので、browser の開発者 tool の stack trace に出る。

```js
const env = { log: (x) => console.log(x) };
const { instance } = await WebAssembly.instantiateStreaming(fetch('prog.wasm'), { env });
instance.exports.f(1);
```
