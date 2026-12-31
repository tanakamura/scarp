# scarp-driver の仕様

この文書は、driver が何を受け取り、何をどこから取り、どう並べるかを決める。
根拠にした実物の置き場所と、clang のやり方は [調べた結果](toolchain-layouts.md)。使い方は [user guide](../user_guide/linking.md)。
ssh の sysroot と Windows は、決めただけでまだ実装していない（[実装の状態](#実装の状態)）。

## 役割

driver は、C library と GCC の file を探し、入力の前後に並べ、scarpc を 1 回起動する（`exec`）。

- 知っていること：path、下の[表](#持っておく表)、file の先頭にある形式と machine、linker script の `INPUT`・`GROUP`・`AS_NEEDED`、ssh。
- 知らないこと：記号、relocation、section、scarpc がどの target を作れるか。
- 作れない target は scarpc が断る。driver は並べるところまで行う。

## 軸

| 軸 | 問い | 受け取る option | 書かないとき |
|---|---|---|---|
| arch | どの machine で動くか | `--arch` | `--sysroot` があれば、その中の crt の machine。なければ host（libc が `none` ならいつも host） |
| libc | どの C library を使うか | `--libc` | `--sysroot` があれば、その中のもの（両方あれば glibc）。なければ host と同じもの、見つからなければもう一方 |
| sysroot | target の `/` はどこか | `--sysroot` | host の `/` か、cross 用の package の directory |
| GCC | compiler の補助 file はどこか | `--gcc-dir` | sysroot の中、次に host |
| link の形 | 動的か static か | `-static` | 動的な PIE（libc が `none` ならいつも static） |

- 機械が推測できることは受け取らない。探せばわかることは表に持たない。
- OS は軸にしない。libc で決まる（glibc・musl は Linux、freebsd は FreeBSD、android は Android）。`none` だけは決まらず、今は Linux とする。ほかの OS の `none` が要るときに軸を足す。
- 避けられない依存が 2 つある。動的リンカの path は arch と libc の組で決まる。GCC の file は libc に合わせて作られている（「決める順」の 5）。
- Android の版（API）は軸にせず、libc の名前に含める。版ごとに別の libc（start file と、library の記号の一覧）が置かれていて、ほかの libc には意味がないため。
  古い Android で動くかどうかが変わるので推測せず、書いていなければ、sysroot にある版を並べて止まる。
- triple（`aarch64-linux-gnu`）は軸を混ぜた名前なので、directory を探すときの名前としてだけ使う。
- **C library の file は、必ず 1 つの sysroot から取る。** 別の場所から補うのは GCC の file だけ。host の C library に黙って落ちることはない。

## option

| option | 意味 |
|---|---|
| `--arch A` | `x86_64`、`aarch64` |
| `--libc L` | `glibc`、`musl`、`freebsd`、`android<API>`（`android35`）、`none`。`none` は[下](#libc-が-none-のとき) |
| `--target TRIPLE` | `--arch` と `--libc` の別表記。`ARCH[-VENDOR]-linux[-gnu\|-musl\|-android<API>]`、`ARCH[-VENDOR]-freebsd[版]`。vendor は無視する。`-gnu`・`-musl` がなければ libc は書かなかったのと同じ。`--arch`・`--libc` と食い違えば誤り。`none` は書けない |
| `--sysroot S` | directory、または `ssh://[USER@]HOST[:PORT][/PATH]`（ssh は未実装で、書くと誤り） |
| `--refresh-sysroot` | ssh の sysroot の一覧を取り直す。ほかの sysroot では誤り（未実装） |
| `--gcc-dir DIR` | `crtbeginS.o` と `libgcc.a` のある directory そのもの。Android では `libclang_rt.builtins-ARCH-android.a` のあるもの |
| `--dynamic-linker PATH` | target の上の path。存在は確かめない。static では誤り |
| `-L DIR`、`-l NAME`、`-l:FILE` | library。`-L=DIR` は sysroot の中の `DIR` |
| `-Bstatic`、`-Bdynamic` | 以後の `-l` で `.a` だけを探すか、`.so` を先に探すか。driver が後ろに足す library には効かない |
| `-static`、`--static` | 動的リンカを使わない実行ファイル。`-l` はいつも `.a` だけを探し、`-Bdynamic` は効かない |
| `-o FILE`、`--scarpc PATH`、`-v`、`--dry-run` | 出力、起動する scarpc、選んだものと command を出す、出すだけ |

長い option の値は `--name VALUE` と `--name=VALUE` のどちらでも書ける。`--arch`・`--libc`・`--target` は、同じことなら何度書いてもよく、違えば誤り。
ほかの `-` で始まる引数は、解釈せず順番のまま scarpc へ渡す。次の引数が値かどうかは知らないので、値は `=` で付ける。
明示した option は、探して決めたものより常に優先する。

## scarpc へ渡す command

driver がすることは、すべてこの 1 つの command に現れる（`--dry-run` で見える）。

```text
scarpc [--target=T] --emit=exe --interp=PATH  <前>  <入力>  [--no-whole-archive --no-as-needed]  <後>
scarpc [--target=T] --emit=static-exe         <前>  <入力>  [--no-whole-archive --no-as-needed]  <後>     # -static
scarpc [--target=T] --emit=static-exe --builtin-start  <入力>                                            # libc が none
```

- scarpc は `--scarpc`、なければ driver 自身と同じ directory の `scarpc`。`PATH` は探さない。
- `--target` は、scarpc が何も書かれないときに作るものと違うときだけ渡す。`<前>` と `<後>` は[下の表](#持っておく表)。
- 入力は書かれた順のまま。`-lNAME` は見つけた file の path に置き換わる。ELF の library の前には、それが soname を持たないときの名前を
  `--needed-name=` で渡す（`-lNAME` なら `libNAME.so`、`-l:FILE` なら path を除いた file の名前）。
- 入力に `--as-needed` か `--whole-archive` があれば、`<後>` に効かないよう元に戻す。
- `-lNAME` は、directory ごとに `libNAME.so`、なければ `libNAME.a` を見て、両方なければ次の directory へ進む。
- `.scarp` が 2 つあるなど、入力の誤りは scarpc が断る。

**linker script。** ELF でも archive でもない library と、command に書かれた `.so` は、linker script として中の file に開く。scarpc には渡さない。

- `INPUT(…)` は中の file、`GROUP(…)` はそれを `--start-group` と `--end-group` で囲んだもの（group の中なら囲まない）、
  `AS_NEEDED(…)` は `--as-needed` と `--no-as-needed` で囲んだもの（すでに効いていれば戻さない）になる。
- `OUTPUT_FORMAT(…)`、`OUTPUT_ARCH(…)`、`;`、comment は読み飛ばす。ほかの命令は誤り。
- 命令はこれで全部。増やす条件は [リンカの範囲](linker-scope.md)。
- 中の file がまた script なら同じように開く。深さは 8 まで。

## 持っておく表

source の中の表で、外の file にはしない。

**arch**：ELF の class と `e_machine`。`x86_64` は 64 と 62、`aarch64` は 64 と 183。

**libc**

| libc | 見分け方 | 前 | 後 |
|---|---|---|---|
| glibc | `libc.so` が linker script。`libc.so` がなく `libc.so.6` がある | `Scrt1.o`、`crti.o`、`crtbeginS.o` | `libgcc.a`、`libgcc_s`（as-needed）、libc、`libgcc.a`、`crtendS.o`、`crtn.o` |
| musl | `libc.so` が ELF | 同じ | 同じ |
| freebsd | `crt1.o` の `EI_OSABI` が 9。`libc.so.7` がある | 同じ | 同じ |
| android | `crtbegin_dynamic.o` がある | `crtbegin_dynamic.o` | builtins、`libunwind.a`、`libdl`、libc、builtins、`libunwind.a`、`crtend_android.o` |
| none | | なし | なし |

`-static` では `crt1.o`・`crtbeginT.o`・`crtend.o` と、`libgcc_s` の代わりに `libgcc_eh.a`。互いに要るので、`libgcc.a`・`libgcc_eh.a`・libc は group にする。
Android の `-static` は `crtbegin_static.o` で、後ろの builtins・`libunwind.a`・libc を group にし、`libdl` は入れない。builtins は `libclang_rt.builtins-ARCH-android.a` のことで、`-lgcc` もこれを指す。

**arch と libc の組**：動的リンカと、scarpc へ渡す target。

| | 動的リンカ | scarpc の target |
|---|---|---|
| `x86_64`、glibc | `/lib64/ld-linux-x86-64.so.2` | `x86_64-linux` |
| `aarch64`、glibc | `/lib/ld-linux-aarch64.so.1` | `aarch64-linux` |
| musl | `/lib/ld-musl-ARCH.so.1` | `ARCH-linux` |
| freebsd | `/libexec/ld-elf.so.1` | `ARCH-freebsd` |
| android | `/system/bin/linker64` | `ARCH-android` |

**場所**（`<machine>` は `ARCH-*linux*`、`ARCH-*freebsd*`）

```text
cross の sysroot   /usr/<machine>/{sys-root, sys-root/*, sysroot, libc, そのもの}
sysroot の中       usr/lib/<machine>  lib/<machine>  usr/lib64  lib64  usr/lib  lib  usr/lib/musl/lib
Android の sysroot  usr/lib/ARCH-linux-android/{API, そのもの}
GCC                {lib,lib64}/gcc/<machine>/<版>   lib/gcc-cross/<machine>/<版>
Android の builtins SYSROOT/../lib/clang/<版>/lib/linux、libunwind.a はその中の ARCH/
```

名前の順に見る。版は、中の数の並びで新しいものから（`14.4.1` は `14.2.0` より、`fc45` は `fc44` より先）。同じなら名前の順。

持たないもの：distribution の名前と見分け方、vendor の一覧、GCC や libc の版、library の一覧と依存関係。

## 決める順

**1. sysroot の候補。** `--sysroot` があれば、それだけ。なければ host の `/`、次に cross の sysroot の候補。

**2. arch。** `--arch`。なければ、`--sysroot` を書いたときはその中の `crt1.o` の machine（libc は問わない）、書かなければ host。
machine が 2 つ以上あるか、1 つもなければ、`--arch` を求めて止まる。

**3. libc と sysroot。** arch の合う `crt1.o` のある directory を、同じ directory の `libc.so`（なければ `libc.so.6`）で、どの libc のものかに分ける（表の「見分け方」）。
見分けられない directory は、`--libc` があればその libc とみなし、なければ使わない。

- 探す libc は、`--libc`。なければ、`--sysroot` を書いたときは表の順。書かなければ host 自身の libc、あとは表の順
  （host 自身の libc は、`/` の中の host の machine のもの。両方あれば glibc）。
- 1 つの libc について全部の候補を見てから、次の libc へ進む。最初に当たった候補が sysroot になる。
  package を足しただけで libc が変わらないようにするため。
- どれにも当たらなければ、見た場所と、`--sysroot`・`--libc` を案内して止まる。

Android では `crt1.o` の代わりに、書かれた版の directory の `crtbegin_dynamic.o` を探す。

crt と、driver が並べる libc は、当たった `crt1.o` と同じ directory から取る（Android の `libc.a` は版によらず 1 つで、その上の directory にある）。`-L` は見ない。その directory が 2 つ以上あれば、表の順で最初のもの。

**4. sysroot の中で見る directory。** 表の順。ただし、見分けた libc が target と違う directory は使わない。
libc のない directory（Debian の `usr/lib` など）は使う。machine の違いは file ごとに確かめる。

**5. GCC。** `--gcc-dir`。なければ、crt と同じ directory（FreeBSD）、sysroot の `/usr`、host の `/usr` の順で、先に見つかったほう。

- それぞれの中では、arch の合うもののうち libc も同じものを先にし、その中で一番新しい版。GCC の libc は `<machine>` の名前で決める。Linux と FreeBSD の GCC は互いの代わりにしない。`--gcc-dir` も親の directory の名前で決め、`<machine>` の形でなければ target と同じとみなす。
- Android には GCC の file がなく、代わりが NDK の clang の directory にある。`--gcc-dir`、なければ sysroot の隣の `lib/clang` の一番新しい版だけを見る（NDK の外の clang は、NDK の library と合うとは限らない）。
- 見つからなければ GCC の file を並べずに進む。`--gcc-dir` を書いたのに使える file がなければ誤り。
- libc の違う GCC しかないときと、`libgcc_s` が見つからないときは、`libgcc_s` の代わりに `libgcc_eh.a` を使う。
  新しい GCC の `libgcc_eh.a` は glibc 2.35 の `_dl_find_object` を使うので、musl や古い glibc では、例外を使う object の link が失敗することがある。

**6. library。** `-L`（書いた順）、GCC の directory、4 の directory の順で、名前と machine の合う最初の file。
ただし、`--sysroot` を書き、GCC を host から補ったときは、GCC の directory から表にある file だけを取り、`-l` では見ない。
書いた sysroot と host の GCC は別の環境のものなので、host の `libstdc++` などが黙って混ざらないようにする。`--gcc-dir` を書けば見る。

自動で見つけるのは、実物で確かめた配置だけ。C library 以外の library も使う cross や、知らない配置では `--sysroot` を書く。

### libc が none のとき

libc も crt も GCC の file も並べず、scarpc の `_start` を使う。いつも static で、`-static` を書いても同じ。arch は `--arch` か host。
sysroot を探さず、`-l` は `-L` だけを見て `.a` だけを使う。`--sysroot` は `-L=DIR` のためにだけ使う。`--gcc-dir`・`--dynamic-linker` は誤り。

書き方の例（Debian の host で aarch64 の musl）：

```sh
scarp-driver --arch=aarch64 --libc=musl main.scarp -o prog                                  # musl-dev:arm64 が入っている
scarp-driver --arch=aarch64 --libc=musl --sysroot=/srv/debian-arm64 main.scarp -o prog      # 別の directory の Debian
scarp-driver --libc=musl --sysroot=ssh://pi@board main.scarp -o prog                        # ssh の先の Debian。arch は向こうの crt から
```

## machine を確かめる

名前で見つけた file の先頭を読み、target のものでなければ飛ばして次の directory へ進む（ld と同じ）。crt と GCC の file も同じ。

- ELF は class と `e_machine`。`EI_OSABI` がほかの system のもの（GNU は 3、FreeBSD は 9）なら合わない。0 はどれにも合う。archive は、中で最初の ELF の member。それがない archive（空のもの、thin archive）は合うものとする。
- linker script は、中で最初に出てくる file（`-lNAME` は数えない）。それが合わなければ script ごと飛ばす。
- 飛ばしたものは `-v` で出す。`-l` の library が全部飛ばされて終わったら、誤りにその file を書く。
- command に path で書かれた入力は確かめない。違っていれば scarpc が断る。
- libc の違いは、ほかの library の file からはわからない。sysroot を 1 つに決め、4 の規則で directory を除くことで防ぐ。`-L` で書かれた directory は確かめない。

## sysroot の中の path

sysroot の下で見つけた linker script と symbolic link の中の絶対 path は、sysroot の下の path として読む（link は 1 段ずつ、40 段まで）。
`..` は sysroot より上へは行かない。そのまま開くと、host の同じ名前の file が黙って混ざる。

- そこになく、path が sysroot の directory から始まっていればそのまま使う（Debian の cross package）。どちらでもなければ誤り。
- sysroot の外で見つけたもの（`-L/opt/foo`、host の GCC）の中の絶対 path は、そのまま読む。
- script の中の名前だけのものは、script と同じ directory、次に 6 の順で探す。`-lNAME` は 6 の順だけ。`-lgcc` と `-lgcc_eh` は、いつも選んだ GCC のもの。

## ssh の sysroot

この節はまだ実装していない。

sysroot の読み方が違うだけで、探す順は手元の directory と同じ。

```sh
scarp-driver --sysroot=ssh://pi@raspberrypi main.scarp -lm -o prog
scarp-driver --sysroot=ssh://build/srv/arm64-root main.scarp -o prog     # 向こうの directory を sysroot にする
```

**取るもの。** driver が見る directory の一覧、候補の file の先頭（machine を確かめるため）、link に使う file だけ。`/usr/lib` の全体は写さない。symbolic link は「sysroot の中の path」の規則でたどり、指す先の中身を取る。

**接続。** host の `ssh` を起動する。鍵、`~/.ssh/config`、password の入力は ssh のもの。1 回の build で接続は 1 つで、build の終わりに切る。
足りないものがあるときだけ接続し、そのとき何をどこへ取るかを stderr に 1 行出す。向こうに書き込まない。

**向こうに要るもの。** Linux、`sh`・`find`・`stat -c`・`head -c`（busybox でよい）、C library の開発用 package（`Scrt1.o`・`libc.so`）。
GCC は向こうになければ host のものを使う（「決める順」の 5 のまま）。

**arch と libc。** 決め方は手元の directory と同じ。向こうの `uname` は使わない（`/PATH` の中身と違うことがあるため）。

**置き場所。** `$XDG_CACHE_HOME/scarp-driver/<USER・HOST・PORT・PATH>/`、なければ `~/.cache/scarp-driver/`。4 つのどれかが違えば別の directory になる（英数字以外は `%XX` で書き、区切りと混ざらないようにする）。

```text
index         見た directory の一覧（名前、種類、大きさ、時刻、link の指す先）と、確かめた machine
files/usr/…   取った file。大きさと時刻は一覧と同じ
```

**いつのものか。** 要るものがそろっていれば接続せず、向こうの更新にも気づかない。取り直すのは `--refresh-sysroot` のときだけで、
そのときも、大きさと時刻が同じ file は取り直さない。見た directory の一覧に名前がなければ、接続せずに「ない」とし、誤りで `--refresh-sysroot` を案内する。一覧にあって手元にない file を取りに行って、一覧と大きさか時刻が違えば、
更新前後の file が混ざるので止まり、`--refresh-sysroot` を案内する。
まだ見ていない directory があれば、接続して一覧を足す。接続したときは、すでに見た directory の時刻も確かめ、違えば同じように止まる。

**信用。** 向こうの file は link して使うものなので、中身は信用する。ただし向こうの答えで置き場所の外に書くことはない（一覧の名前に `/` や `..` があれば断る。link をたどった後の path が sysroot の外なら断る）。
host の名前が `-` で始まるものは断り、path は shell の 1 語にして渡す。

**同時に動くとき。** file も index も、別名で書いてから名前を変える。index が後勝ちで消えても、次に取り直すだけ。

## 出力と終了状態

- driver の誤りは `scarp-driver: …` を stderr に出し、終了状態 1。scarpc を起動した後は scarpc の診断と終了状態。
- 見つからない誤りには、何を探し、どこを見たかを書く。C library が見つからないときは、場所を言う option も書く。
- 引数が 1 つもなければ使い方を出し、終了状態 1。
- `-v` は、選んだ arch・libc・sysroot・GCC も出す。
- `-v` は command を stderr に出してから起動する。`--dry-run` は起動せず、command だけを stdout に出す。どちらも shell にそのまま貼れる形。ssh の file は、取らないと並びが決まらないので取る。

## Windows（msvcrt、ucrt）

最初の実装には入れない。軸はそのままで、表と形式の見分けを足せば済むことだけを確かめた。libc が 3 つ増える。

| `--libc` | 中身 | 取るところ |
|---|---|---|
| `msvcrt` | `msvcrt.dll` | mingw-w64 と GCC |
| `ucrt` | UCRT | 同じ。directory が違うだけ |
| `msvc` | UCRT と vcruntime | Visual C++ と Windows SDK |

**mingw は同じ形で済む。** `/usr/<machine>` を探し、GCC を別に探し、file を並べて渡す。driver に足すもの：

- `<machine>` の形（`ARCH-w64-mingw32`、`…ucrt`）と、sysroot の候補の `sys-root/mingw`。
- libc の見分け方、scarpc へ渡す target、`--target` で読める名前。
- 並べ方の表：`crt2.o`・`crtbegin.o`、入力、`mingw32`・`gcc`・`gcc_eh`・`mingwex`・`msvcrt`・`kernel32` など（group にする）、`crtend.o`。
- `-l NAME` の名前：`libNAME.dll.a`、`libNAME.a`。
- 動的リンカがない。machine は COFF の先頭 2 byte で確かめる。

**MSVC は探す場所だけ別に書く。** GCC の file はなく、代わりに sysroot が Visual C++・UCRT・SDK の 3 つに分かれる。Linux には決まった置き場所がないので、
探さずに `--sysroot`（clang の `/winsysroot` と同じ並び）で受ける。file 名の大文字小文字も違うことがある。
MSVC の object は、要る library の名前を自分の中に持つ（`/DEFAULTLIB`）。scarpc は探さない約束なので、driver が決まった組を先に渡し、
scarpc は渡されていない名前を誤りにする。

**重いのは driver でなく scarpc。** COFF の読み書き、PE と import table、import library、Windows x64 の呼び出し規約（引数の register、32 byte の shadow space、
`xmm6`–`xmm15` などの保存）、`.pdata`・`.xdata`、大きい stack frame の `__chkstk`、TLS。今の linker は ELF を前提にしている。

## 決めること

| | 案 | 別の選択 |
|---|---|---|
| A. 向こうの更新 | `--refresh-sysroot` のときだけ取り直す。普段は接続なしで速く、offline でも動く | 毎回接続して一覧を比べる |
| B. 向こうに `Scrt1.o` がない（開発用 package のない board） | 止まって、入れる package を案内する | host の cross compiler の `Scrt1.o` で補う。glibc の版が 2.34 をまたぐと constructor が呼ばれない組み合わせがある |
| C. 向こうに `libfoo.so.1` だけあって `libfoo.so` がない | `-lfoo` は見つからない（ld と同じ）。`-l:libfoo.so.1` と書く | 一番新しい `libfoo.so.*` を使う |

## 入れないもの

- program を向こうへ送って動かすこと。
- 向こうの `/usr/lib` 全体の同期、向こうの更新の自動検出。
- 設定 file。ssh の設定は `~/.ssh/config` に書く。
- wasm の program。browser 用の module は `scarpc --emit=exe` だけで作れる。WASI の program は作らない。
- 32 bit の target。

## 実装の状態

ssh の sysroot と `--refresh-sysroot`、Windows のほかは実装した（`--refresh-sysroot` は今は知らない option として scarpc へ渡り、scarpc が断る）。test は 3 つ。

- `tests/link.py` の `layout_…`：[調べた結果](toolchain-layouts.md)の表の配置を小さい directory に作り、`chroot` の中で driver を動かして並びを確かめる。
- `tests/freebsd.py`：FreeBSD の program を作り、仮想機械で動かして clang と lld のものと比べる。file を取ってくる必要があるので `make test` には入れない。
- `tests/android.py`：NDK の file で Android の program を作り、ssh で入れる端末で動かす。端末の上で scarpc が自分を作り直すことも確かめる。これも `make test` には入れない。
