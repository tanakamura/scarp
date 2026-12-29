# リンカの範囲

scarpc のリンカ（`scarpc/link`、`scarpc/elf`）と scarp-driver が、何をして何をしないかを決める。
使い方は [user guide](../user_guide/linking.md)、driver が file を探す順は [driver の仕様](driver.md)。

## 基準

1. **目的は 1 つ。** SCARP の program を、GCC と clang が普通の option で作った C・C++ の object と、system の library に link して、実行ファイルを作る。
   `ld` の代わりにはしない。`ld` にあるという理由では足さない。
2. **範囲の外は誤りにする。** 何が扱えないのかを、file と名前（番号）を付けて出し、出力を書かない。黙って無視してよいのは、[下](#無視するもの)に書いたものだけ。
3. **逃げ道は `ld`。** 範囲の外のものが要る program は、`scarpc main.scarp -o main.o` で object を作り、`cc` や `ld` で link する。
   だから、ここにないことは不具合ではない。

## 範囲を変えるとき

下の一覧は、実装と**ちょうど同じ**でなければならない。`tests/link.py` の `scope_…` が比べ、多くても少なくても落ちる（`make test` に入っている）。

足してよいのは、次の全部を満たし、**持ち主が承認した**ときだけ。テストを通すために一覧を書き換えてはならない。

- 基準 1 の目的に当たり、それがないと link できない実物（compiler の普通の出力か、配布されている library）がある。何のどの版かを下の記録に書ける。
- 逃げ道では済まない理由がある。
- `cc` で link したものと同じに動くことを確かめるテストを足す。

| 日付 | 足したもの | 要る実物と理由 |
|---|---|---|
| 2026-12-29 | 最初の一覧 | それまでに実装してあったもの |

## 一覧

### scarpc の link の option

```text scarpc-options
--emit --interp --rpath --export-dynamic --builtin-start --link-map --needed-name
--as-needed --no-as-needed --whole-archive --no-whole-archive --start-group --end-group
```

### scarp-driver の option

ほかの `-` で始まるものは、scarpc へそのまま渡す。

```text driver-options
-o -L -l -Bstatic -Bdynamic -static --static -v --dry-run
--arch --libc --target --sysroot --gcc-dir --dynamic-linker --scarpc
```

### linker script の命令

library の代わりに置かれた script を、中の file に開くためだけのもの。番地を決める script（`-T`、`SECTIONS`）は扱わない。
glibc、ncurses、binutils、GCC、FreeBSD、Android の NDK の実物は、この中で足りる（2026-12-29 に調べた）。

```text script-commands
INPUT GROUP AS_NEEDED OUTPUT_FORMAT OUTPUT_ARCH
```

### object の section の種類

```text section-types
NULL PROGBITS SYMTAB STRTAB RELA NOTE NOBITS INIT_ARRAY FINI_ARRAY PREINIT_ARRAY GROUP SYMTAB_SHNDX X86_64_UNWIND
```

圧縮した debug 情報は zlib だけ。

### relocation

object の中にあってよいもの。`COPY` や `RELATIVE` のように、実行ファイルに書くだけのものは含まない。

```text R_X86_64
NONE 64 PC32 PLT32 GOTPCREL 32 32S 16 PC16 8 PC8
DTPOFF64 TPOFF64 TLSGD TLSLD DTPOFF32 GOTTPOFF TPOFF32
PC64 GOTOFF64 GOTPC32 GOTPCREL64 GOTPC64 SIZE32 SIZE64
GOTPC32_TLSDESC TLSDESC_CALL GOTPCRELX REX_GOTPCRELX
```

```text R_AARCH64
NONE ABS64 ABS32 ABS16 PREL64 PREL32 PREL16 PLT32 GOTPCREL32
MOVW_UABS_G0 MOVW_UABS_G0_NC MOVW_UABS_G1 MOVW_UABS_G1_NC MOVW_UABS_G2 MOVW_UABS_G2_NC MOVW_UABS_G3
LD_PREL_LO19 ADR_PREL_LO21 ADR_PREL_PG_HI21 ADR_PREL_PG_HI21_NC ADD_ABS_LO12_NC
LDST8_ABS_LO12_NC LDST16_ABS_LO12_NC LDST32_ABS_LO12_NC LDST64_ABS_LO12_NC LDST128_ABS_LO12_NC
TSTBR14 CONDBR19 JUMP26 CALL26
GOT_LD_PREL19 ADR_GOT_PAGE LD64_GOT_LO12_NC LD64_GOTPAGE_LO15
TLSGD_ADR_PREL21 TLSGD_ADR_PAGE21 TLSGD_ADD_LO12_NC TLSIE_ADR_GOTTPREL_PAGE21 TLSIE_LD64_GOTTPREL_LO12_NC
TLSLE_MOVW_TPREL_G2 TLSLE_MOVW_TPREL_G1 TLSLE_MOVW_TPREL_G1_NC TLSLE_MOVW_TPREL_G0 TLSLE_MOVW_TPREL_G0_NC
TLSLE_ADD_TPREL_HI12 TLSLE_ADD_TPREL_LO12 TLSLE_ADD_TPREL_LO12_NC
TLSLE_LDST8_TPREL_LO12 TLSLE_LDST8_TPREL_LO12_NC TLSLE_LDST16_TPREL_LO12 TLSLE_LDST16_TPREL_LO12_NC
TLSLE_LDST32_TPREL_LO12 TLSLE_LDST32_TPREL_LO12_NC TLSLE_LDST64_TPREL_LO12 TLSLE_LDST64_TPREL_LO12_NC
TLSLE_LDST128_TPREL_LO12 TLSLE_LDST128_TPREL_LO12_NC
TLSDESC_ADR_PAGE21 TLSDESC_LD64_LO12 TLSDESC_ADD_LO12 TLSDESC_CALL
```

## 縛らないもの

リンカが定義する記号（`_end`、`etext`、`__bss_start`、`__init_array_start`、`__dso_handle` など。`scarpc/link/resolve.scarp`）は、一覧にせず、検査もしない。
何が要るかは C library とその版が決めるので、要るものに当たったら、上の承認なしに足してよい。足りなければ「未定義の記号」の誤りになり、黙って壊れることはない。
足すのは名前と、その指す場所だけ。記号のために option や script の命令を増やすことはしない。

## 無視するもの

- `.note.GNU-stack`（実行できる stack を求めるものは誤り）、`.note.gnu.property`、`.sframe`、`SHF_EXCLUDE` の section。
- memory に載らない section のうち、`.debug_` で始まらないもの。
- zlib 以外で圧縮した debug 情報。警告を 1 回出す。
- linker script の `OUTPUT_FORMAT` と `OUTPUT_ARCH`。合わない machine の file は、file そのものを見て断る。

## 入れないと決めたもの

頼まれても、まず逃げ道を案内する。

| もの | 理由 |
|---|---|
| `-T` の linker script | 配置の言語を丸ごと持つことになる。kernel や組み込みの link は `ld` の仕事 |
| `-shared`、`-r` | 目的は実行ファイル |
| LTO の object | compiler の中間表現を読むことになる |
| 32 bit、big endian、ほかの machine | scarpc がコードを作らない |
| `--gc-sections`、文字列の統合、同じ関数の統合 | なくても動く。大きさのためだけのもの |
| 記号の書き換え（`--wrap`、`--defsym`、version script） | 実行ファイルを作るだけなら要らない |
