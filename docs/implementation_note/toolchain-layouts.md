# C library と GCC の置き場所：調べた結果

2026-12-29 の調査。[driver.md](driver.md) の決まりの根拠。「実物」は container か手元で file を見たもの、「source」は source を読んだもの。

## distribution ごとの置き場所

| 環境（すべて実物） | target | C library | GCC の file | `libc.so` の中の path |
|---|---|---|---|---|
| Arch | x86_64 glibc | `/usr/lib` | `/usr/lib/gcc/x86_64-pc-linux-gnu/16` | `/usr/lib/…` |
| Arch、32 bit | i386 glibc | `/usr/lib32` | | |
| Arch、cross | aarch64 glibc | `/usr/aarch64-linux-gnu/lib` | `/usr/lib/gcc/aarch64-linux-gnu/16.2.0` | `/lib/…`（sysroot の中の path） |
| Debian 13 | x86_64 glibc | `/usr/lib/x86_64-linux-gnu` | `/usr/lib/gcc/x86_64-linux-gnu/14` | `/lib/x86_64-linux-gnu/…` |
| Debian 13、cross package | aarch64 glibc | `/usr/aarch64-linux-gnu/lib` | `/usr/lib/gcc-cross/aarch64-linux-gnu/14` | `/usr/aarch64-linux-gnu/lib/…`（**host の path**） |
| Debian 13、multiarch | aarch64 glibc | `/usr/lib/aarch64-linux-gnu` | （別 package） | `/lib/aarch64-linux-gnu/…` |
| Debian 13、multiarch | musl | `/usr/lib/ARCH-linux-musl` | glibc 用のもの | script でなく ELF |
| Fedora 45 | x86_64 glibc | `/usr/lib64` | `/usr/lib/gcc/x86_64-redhat-linux/16` | `/lib64/…` |
| Fedora 45、32 bit | i386 glibc | **`/usr/lib`** | `/usr/lib/gcc/x86_64-redhat-linux/16/32` | `/lib/…` |
| Fedora 45、cross | aarch64 glibc | `/usr/aarch64-redhat-linux/sys-root/fc45/usr/lib64` | `/usr/lib/gcc/aarch64-linux-gnu/16` | `/usr/lib64/…`（sysroot の中の path） |
| openSUSE Tumbleweed、cross | aarch64 glibc | `/usr/aarch64-suse-linux/sys-root/usr/lib64` | `/usr/lib64/gcc/aarch64-suse-linux/16` | |
| Alpine 3.25 | x86_64 musl | `/usr/lib` | `/usr/lib/gcc/x86_64-alpine-linux-musl/15.2.0` | script でなく ELF |
| FreeBSD 15.2（`base.txz`） | x86_64 freebsd | `/usr/lib`、`.so` の実体は `/lib` | **`/usr/lib`**（C library と同じ） | `/lib/libc.so.7`、`/usr/lib/libc_nonshared.a` |
| Debian 13、mingw | Windows msvcrt | `/usr/x86_64-w64-mingw32/lib` | `/usr/lib/gcc/x86_64-w64-mingw32/14-win32`、`14-posix` | script なし |
| Debian 13、mingw | Windows ucrt | `/usr/x86_64-w64-mingw32ucrt/lib` | `/usr/lib/gcc/x86_64-w64-mingw32ucrt/14` | |
| Fedora 45、mingw | 上の 2 つ | `/usr/<machine>/sys-root/mingw/lib` | `/usr/lib/gcc/<machine>/16.2.1` | |

わかること：

- directory の名前から中身は決まらない。`/usr/lib` は Arch で 64 bit、Fedora で 32 bit、Alpine で musl。
- 同じ target でも名前が割れる。Fedora の cross では、GCC（`aarch64-linux-gnu`）と sysroot（`aarch64-redhat-linux`）の名前が違う。
- `/usr/<machine>` は sysroot とは限らない。Debian のものは host の `/` を基準に書かれている。
- GCC の版の directory は数だけとは限らない（`14-win32`）。

## FreeBSD で違ったこと

呼び出し規約と object の形式は Linux と同じ。scarpc の linker で直したのは次の 3 つで、どれも FreeBSD だけの決まりではない。

- 動的リンカが、関数の再配置（`JUMP_SLOT`）を `DT_RELA` の表に入れると断る。`.rela.plt`（`DT_JMPREL`）に分けた。glibc と musl はどちらでも受ける。
- `crtbeginS.o` が、中身が −1 の `.ctors` を持ち、自分で実行する。この印があるときだけ `.ctors` を link する。
- `libc.a` の索引に `openat@@FBSD_1.2` のような版の付いた名前がある。`@@` は既定の版なので、`openat` として引く。

kernel は `crt1.o` の `.note.tag` で FreeBSD の program と見分けるので、ELF header の印は要らなかった。

## 直す前の driver の結果

static link した driver と scarpc を container に入れて動かした。aarch64 は並びだけ（`--dry-run`）、x86_64 は実行まで。

| 環境 | 結果 |
|---|---|
| Debian、Fedora（32 bit の開発用 file も入れた状態）の x86_64。PIE と `-static` | 動く |
| Debian の aarch64：cross package、multiarch の glibc、multiarch の musl | 並ぶ |
| Fedora の aarch64 | **失敗**。sysroot が `sys-root/fc45` と 1 段深い |
| Alpine の x86_64、`--target` なし | **動かない program ができる**。host を glibc と決めている |
| Alpine の x86_64、`--target=x86_64-linux-musl` | **失敗**。musl をいつも host の外のものとして探す |
| Alpine の x86_64、`-static` | 動く |
| Arch で `-L/usr/lib32 -lm` | **失敗**。32 bit の `libm.so` を選ぶ。`cc` は飛ばして成功する |

## cross GCC 自身が答える場所

`aarch64-…-gcc` の `-print-sysroot` と `-print-file-name`、実際の link、今の driver（`--dry-run`）を比べた。

| 環境 | `-print-sysroot` | GCC の link | GCC の `-lz` | driver | driver の `-lz` |
|---|---|---|---|---|---|
| Arch | `/usr/aarch64-linux-gnu` | （以前に確認） | file がない | 並ぶ | file がない |
| Debian、cross package と `zlib1g-dev:arm64` | `/` | できる | **できる** | 並ぶ | **見つからない** |
| Fedora、`sysroot-aarch64-fc45-glibc` | `/usr/aarch64-linux-gnu/sys-root`（中に C library がない） | **できない** | できない | 見つからない | 見つからない |
| openSUSE | `/usr/aarch64-suse-linux/sys-root` | できる | file がない | 並ぶ | file がない |

- Debian は cross package（C library）と multiarch（ほかの library、`zlib1g-dev:arm64` が連れてくる C library）の 2 か所に分かれる。
  GCC は両方を見る。driver は cross package を先に選び、そこだけを見る。
- Fedora は GCC 自身も自分の sysroot package を見つけない。`--sysroot` を書いて使うもの。
- cross 用の directory には C library と GCC のものしかない。ほかの library が package で入るのは Debian の multiarch だけだった。

## Android の NDK

NDK r29 の `toolchains/llvm/prebuilt/linux-x86_64`。

```text
sysroot/usr/lib/<ARCH>-linux-android/<API>/   crtbegin_dynamic.o crtbegin_static.o crtend_android.o libc.so libm.so libdl.so …（21 から 35）
sysroot/usr/lib/<ARCH>-linux-android/         libc.a libm.a libc++_static.a libc++abi.a libc++_shared.so（版によらない）
lib/clang/21/lib/linux/                       libclang_rt.builtins-<ARCH>-android.a
lib/clang/21/lib/linux/<ARCH>/                libunwind.a
```

- `crt1.o`・`crti.o`・`crtn.o`・`libgcc` はない。`.so` は linker script でなく、記号の一覧だけの ELF。
- 動的リンカは `/system/bin/linker64`。thread-local のデータの segment は 64 byte に揃っていなければ起動を断られる。揃えるのは API 29 以上の `crtbegin_*.o`。
- 端末には開発用の file がない。scarpc を端末で使うときは、NDK の上の file を写す。
- 静的な library の debug 情報は zstd で圧縮してある。

## clang の driver

clang 23.1.7 の動作と、同じ版の `clang/lib/Driver/ToolChains/{Gnu,Linux,MinGW,MSVC}.cpp`。

- distribution を見分けて directory を選ぶことはしない。候補を順に試し、あるものを全部 `-L` に入れる。
  `Distro` の判定は、この範囲では `-z relro`・`--hash-style` などの linker の option に使う。
- 順は、GCC の directory、GCC から相対の `<triple>/lib`、sysroot の `lib/<multiarch>`、`lib64`、`usr/lib/<multiarch>`、`usr/lib64`、`lib`、`usr/lib`。
- GCC は、`--gcc-install-dir`、`--gcc-toolchain`、sysroot の中、clang の隣、`/usr` の順。見つかった場所で止まり、その中で一番新しい版。
  `<triple>` の別名は表で持つ。表には「これ以上足さないで」とある。
- machine の違う file を飛ばすのは linker（`skipping incompatible`）。clang は中身を見ない。
- `--sysroot` が GCC を含まないとき、`Scrt1.o` は sysroot でなく GCC の隣の `<triple>/lib` から取る。sysroot と host の C library が混ざる。
  `aarch64-linux-gnu-gcc` は、sysroot に GCC があっても host のものを使う。
- C library が見つからなくても止まらない。`--target=aarch64-linux-musl` は host の `/lib/Scrt1.o`（x86-64）を選んだ。
- MinGW：`<triple>`・`ARCH-w64-mingw32`・`ARCH-w64-mingw32ucrt` を探し、`sys-root/mingw/lib`（Fedora、openSUSE）・`lib`・`mingw/lib`（Gentoo）を見る。
  `-lucrt…`・`-lmsvcr…` を書くと、既定の `-lmsvcrt` の代わりになる。
- MSVC：`/winsysroot`、`/vctoolsdir`、`/winsdkdir` と版の option で場所を受け、Visual C++・UCRT・Windows SDK の 3 つの directory を `-libpath:` で渡す。
  GCC の file は使わない。

## mingw の試し

Debian の mingw の file を取り出し、clang で作った COFF object と、**探索 path なしで file を全部書いて** `ld.lld -m i386pep` で link した。

```text
crt2.o crtbegin.o h.o libmingw32.a libgcc.a libgcc_eh.a libmingwex.a libmsvcrt.a
libkernel32.a libadvapi32.a libshell32.a libuser32.a crtend.o
```

msvcrt 版（`msvcrt.dll` を import）も ucrt 版（`api-ms-win-crt-*.dll` を import）も link でき、`printf`・`sin`・`malloc` を使う program が wine で正しく動いた。
違いは `libmsvcrt.a` などを取る directory だけ。
`.dll` に当たるものは archive（import library）で、`libmsvcrt.a` には同じ仕事をする普通の object も混ざっている。
`gcc` は library の並びを 2 回書く。lld は順を気にしないが、左から解決する linker では繰り返しか group が要る。

## 確かめていないこと

- Arch の mingw package、Gentoo、NixOS、Arm の配布物、crosstool-NG の実物。
- MSVC と Windows SDK の実物。
- aarch64 の musl の program を動かすこと。
