# Prototype v4: target・ABI・実行環境の契約

言語の正本は [language_spec](../language_spec/README.md)。この文書は target ごとに具体化する
データモデルと外部接続の契約であり、全項目が既存 compiler に実装済みという意味ではない。
コード生成方法・命令・object section を言語の意味そのものとはしない。

## 基準 target とデータモデル

prototype の基準は Linux x86-64、System V AMD64 ABI、little-endian、ELF。
他の target の幅・alignment・ABI をこの数値から暗黙に導かない。
別の target は、その profile を明示する。aarch64 は[下](#aarch64)、wasm32 と wasm64 は[その次](#wasm32-と-wasm64)。

| 型 | size | 自然 alignment |
|---|---|---|
| i8 / u8 / char / bool | 1 | 1 |
| i16 / u16 | 2 | 2 |
| i32 / u32 / f32 | 4 | 4 |
| i64 / u64 / f64 | 8 | 8 |
| usize | 8 | 8 |
| data pointer / function pointer | 8 | 8 |

usize はこの target では u64 の組込みの別名。整数と pointer の相互変換を許す理由にはしない。
整数の byte 列は little-endian、浮動小数点は binary32 / binary64 の表現を同じ byte order で保存する。
bool の有効表現は言語規則どおり0/1。無効な表現を通常の値として読める保証はない。

## Slice と aggregate ABI

slice T は言語で決めた len:usize / data:ptr T の宣言順と自然 alignment を使い、
基準 target では len offset=0、data offset=8、size=16、alignment=8。field 間の padding はない。
`sizeof slice T` / `alignof slice T` はこの具体値を返す。

extern / export と通常の SCARP call は System V AMD64 の C calling convention を使う。
f32 は C の float、f64 は double、usize はこの target の size_t に対応する。
言語上異なる型を ABI 表現が同じという理由で互換にはしない。

slice の値渡し・返り値は、size_t len と T* data をその順に持つ C struct 相当として分類する。
const 要素なら C 側も対応する const pointer の契約を満たす。
C の pointer parameter に slice を直接渡さず、必要な field を取り出して渡す。

固定長配列を値渡しする場合は、配列を一つの field に持つ C struct 相当で分類する。
C の配列 parameter の pointer への読み替えとは別契約。
データのない enum は usize として渡す。データのある enum は、データの型によらず、全 eightbyte を INTEGER とする C struct 相当で分類する（16 byte を超えれば memory）。
record / slice / array のレジスタ分類・stack 引数・隠れた返り値 pointer はこの ABI に従う。
GP と FP の引数 register bank を別に数える必要がある。
struct の align 属性を変えた場合も、この target の ABI 分類を再計算する。

`...` のある関数の呼び出し（[SPEC-call-variadic](../language_spec/symbols-and-calls.md#spec-call-variadic)）は、
固定の引数と続く引数をすべて同じ規則で register と stack に置き、`call` の直前に al（実際は eax 全体）へ
引数を運ぶ vector register の数を入れる。続く引数の型は C の既定の昇格で変わらない型に限るので、受け取る側の型と一致する。

`rmb`・`wmb`・`mb`（[SPEC-memory-sharing](../language_spec/memory.md#spec-memory-sharing)）は、この target では
x86-64 の memory 順序（TSO）により、`rmb`・`wmb` は命令を出さず compiler の順序だけを保つ。`mb` は `mfence` を出す。
大きさ 8 byte 以下で大きさの倍数の番地にある scalar の読み書きは、1 命令の 1 回のアクセスにする。

noreturn / returns_twice 属性は隠れた値引数や別の pointer 表現を追加しない。
ただし後者を呼ぶ側は、複数回復帰の値・寿命を満たすよう register allocation と control flow を扱う。
setjmp の保存 buffer の size / alignment・保存範囲は外部実装依存で、適当な byte 配列で代用しない。

## 浮動小数点環境と trap

言語の current rounding mode を、基準 target の thread の FP 制御状態へ対応付ける。
C の fenv API 等で変更する場合も、SCARP が使う演算経路の rounding state に反映する必要がある。
FP 例外 flag の具体的な変化は言語の保証外。例外 trap の外部での有効化や、
x86 の FTZ / DAZ の有効化は通常の言語環境の契約外とする。
通常環境では subnormal を保持し、言語が必須とした trap を hardware の設定任せにしない。

明示丸めの cvt は、専用命令または制御状態の一時変更と復元等で実装できる。
方式は選択できるが、operand の評価順、変換後の数学的な値域検査、current mode の保持を守る。
既存 backend の rtz 固定の変換を、そのまま丸め省略=current mode の実装とみなさない。

言語の trap に対して ud2 / signal / 終了 code / 診断をどう使うかは実装の選択。
既存 Linux テストが ud2 による SIGILL を検査する場合、その数値は言語仕様には昇格させない。

丸め名の対応の参考は [RISC-V F extension](https://docs.riscv.org/reference/isa/unpriv/f-st-ext.html)。
[関数属性の既存例](https://gcc.gnu.org/onlinedocs/gcc/Common-Attributes.html) と
[外部 setjmp / longjmp](https://sourceware.org/glibc/manual/2.33/html_node/Non_002dLocal-Details.html) も参照できるが、
SCARP の変換 trap や local の契約を特定 ISA / C 規則で置き換えない。

## Storage と入力・出力

不変な literal data 等を .rodata に置くのは ELF backend の選択。
const view を受け取っただけで、その背後の可変 storage を不変 section に移してはならない。
外部 V の宣言は storage を確保せず、実際の外部定義の section を変更しない。

local、配列 literal の backing storage、aggregate 一時値を stack / arena / 別の領域の
どこへ置くかは実装の選択。言語の寿命・アドレス安定性・コピーの観測結果を守る。
同じ array literal が繰り返し評価され、以前の要素 storage がまだ生存している場合は、
一つの固定 slot を無条件に上書きして再利用しない。寿命内の別々の storage の独立性を保つ。
これを slice の copy / subslice における暗黙の heap allocation と混同しない。

入力ファイル、relocatable .o、assembly、外部 cc による最終 link は [ビルドと実行](../user_guide/building.md)。
object は PIE にも PIE でない実行ファイルにも link できる。外の記号の address は GOT を通す。

## Value / storage / view 改訂の target 契約

以下は [新しい型モデル](../language_spec/types-and-memory.md) の target 契約。
ref を使用する既存 compiler の実装完了を意味しない。

基準 target の view X は size=8、alignment=8 の data pointer 表現とする。
view T は観測する T の表現のアドレス、view storage T はその storage のアドレス。
view view T は view T の8-byte表現へのアドレスであり、一段の view T と同一視しない。
view storage fn は function pointer の bit pattern を使用するが、型は ptr fn と区別する。
storage T 自体には保存用の size / alignment / ABI を定義しない。sizeof storage T は不正。
view storage Opaque も完全な view データ型であり、sizeof / alignof は同じ固定値を返す。
opaque 値そのものへの view Opaque を許す規則は追加しない。

SCARP 関数も extern / export も、view 引数・返り値を pointer として System V AMD64 で受け渡す。
view T は C 側では読み取り専用の T への pointer、view storage T は T への pointer に対応する。
対象の const と関数属性は保持する。view を含む struct / 配列の配置は pointer field の配置で分類する。
C 側のデータが view の有効対象・alignment・寿命の契約を満たすことは呼出し側の責任である。
C pointer との表現一致はソースでの暗黙変換の理由にはならない。

実装は view T を元対象への pointer、または観測用 snapshot の pointer で表せる。
後者も元対象より長い有効寿命を与えない。別の target が異なる view 表現を採用する際は、
size / alignment・外部 ABI・別 module 間の共有表現をその profile で一貫して定義する。
値ごとにサイズが変わる view や、共有配置が一致しない別 module を混在させない。

## aarch64

`aarch64-linux` と `aarch64-android`。型の size と alignment は基準 target と同じ。呼び出し規約は AAPCS64 で、C と相互に呼べる。

- 整数と pointer は `x0`–`x7`、浮動小数点は `v0`–`v7`。残りは stack に、8 byte ずつ置く。
- 同じ浮動小数点型だけの 4 個以下の aggregate（HFA）は `v` register に 1 個ずつ。ほかの 16 byte 以下の aggregate は `x` register 2 個まで。
  16 byte を超えるものは、呼び出し側が作った copy の address で渡す。
- 結果は同じ register で返す。16 byte を超える aggregate の置き場所は `x8` で渡す。
- 32 bit より狭い整数の上位 bit には依存しない。`...` に続く引数の置き方は、名前のある引数と同じ。
- `x16` は命令の組み立てに、`x18` は platform に空けておく。`x17` と `x30` は、呼び出しで失われる register として値を持つ（link の中継が
  `x17` を変えるのも、`x30` に戻り先が入るのも呼び出しのとき）。`x30` を使う関数は frame を作って戻り先を保存する。
- `v8`–`v15` は下位 64 bit だけが呼び出しを越えて残る。8 byte までの値だけを置き、使う関数は `d8`–`d15` を保存する。
- 整数の除算の 0 と overflow、範囲外の `cvt` は、命令が trap しないので検査して `udf`（SIGILL）で止める。
- `rmb` は `dmb ishld`、`wmb` は `dmb ishst`、`mb` は `dmb ish`。
- 実行ファイルの page は、`aarch64-linux` は 64 KiB、`aarch64-android` は 16 KiB。これより小さい page の機械でも動く。
- 機械語命令（`insn`）、DWARF、`scarpc debug` はまだない。

## wasm32 と wasm64

上の契約のうち、次を置き換える。基準は WebAssembly の tool-conventions（BasicCABI、Linking）で、clang と相互に呼べる。

| 型 | wasm32 | wasm64 |
|---|---|---|
| usize / isize | u32 / i32 と同じ型 | u64 / i64 と同じ型 |
| data pointer / function pointer / view | 4 | 8 |
| slice | size 8、alignment 4 | size 16、alignment 8 |
| enum の tag | 4 | 8 |

他の scalar の size と alignment は基準 target と同じ（i64・f64 の alignment はどちらも 8）。
size 型より小さい型の演算は size 型で計算するので、wasm32 では i32 の MIN / -1 が trap し、u32 のシフト量は 32 で剰余を取る。

- 引数と結果: bool と 32 bit 以下の整数は i32、64 bit の整数は i64、f32・f64 はそのまま。pointer は size 型と同じ。
  32 bit より狭い整数は符号またはゼロで拡張して渡す。C から受け取った値の上位 bit には依存しない。
- 中身が scalar 1 つだけで padding のない aggregate（入れ子の record、要素 1 個の配列、field 1 個の union、データのない enum）は、その scalar として渡す。
  それ以外の aggregate は、呼び出し側が作った copy の address で渡す。結果は、最初の引数で渡された address に書く。size 0 の aggregate は渡さない。
- `...` に続く引数は、呼び出し側の stack 上に自然 alignment（最小 4）で並べ、その address を最後の引数として渡す。続く引数がなければ 0。
- address を取る local と aggregate は、linear memory の stack に置く。`__stack_pointer` は 16 byte 境界を保つ。ほかの関数を呼ばず frame が 128 byte 以下なら動かさない。
- function pointer は `__indirect_function_table` の番号。型の違う関数の呼び出しは engine が trap する。
- 言語の trap は `unreachable` か、同じ条件で trap する命令（整数の除算、float から整数への変換）。
- 浮動小数点の丸めは常に最近接偶数で、current mode は変えられない。明示丸めの `cvt` は、最近接の結果の誤差を見て隣の値へ直す。
- `rmb`・`wmb`・`mb` は命令を出さず、compiler の順序だけを保つ。thread を使う module（shared memory、atomics）には対応しない。
- `returns_twice` の関数の呼び出しは診断にする。
- 使う拡張は bulk-memory、mutable-globals、sign-ext と、wasm64 の memory64。`target_features` に書く。

## compiler の中の分担

| 場所 | 役割 |
|---|---|
| `scarpc/base`、`scarpc/ast`、`scarpc/syntax` | 文字列・表・arena・thread、構文木と診断、構文解析と整形。`target` は性質だけを使う |
| `scarpc/target` | target の一覧と性質（pointer の幅、IR の最適化が仮定してよいこと） |
| `scarpc/check`、`scarpc/ir` | target の性質だけを見る。命令・register・object 形式は知らない |
| `scarpc/ir/ssa.scarp` | 最適化の順番（`ssa_optimize`）。target で行うかどうかが変わるものは、`Target` の性質（`mul_high`、`induction`、`selects`、`wide_copies`、`short_divide`、`wide_images`）で決める |
| `scarpc/ir/abi.scarp` | 引数と結果の置き場所の表現（`AbiPlan`）。中身は backend が決める |
| `scarpc/build` | 並列の task と compile cache。扱うコードは `CodeFragment` だけ |
| `scarpc/link/fragment.scarp` | 関数ごとのコードの共通の形（`CodeFragment`） |
| `scarpc/backend/fragment.scarp` | 関数 1 つの `CodeFragment` を作る |
| `scarpc/backend/dispatch.scarp` | target の backend を選ぶ唯一の場所 |
| `scarpc/backend/lir` | register を持つ機械に共通の部分：命令の表現（`LInst`）、命令選択の共通部分、register 割り当て、退避した値の読み直しの削減、block の並べ方。機械の違いは `LirMachine` の値と関数で渡す |
| `scarpc/backend/x86_64`、`scarpc/backend/aarch64`、`scarpc/backend/wasm` | architecture ごとの ABI・命令選択・符号化・assembly（wasm は object と module も）。wasm のほかは `--builtin-start` のコードも |
| `scarpc/link` | 配置と relocation。機械ごとの relocation は `x86_64.scarp` と `aarch64.scarp`。関数の断片と ELF file の section を同じ `LinkPiece` として並べる。object も実行ファイルもここを通り、link は 1 回。[範囲](linker-scope.md)は決めてあり、勝手に増やさない |
| `scarpc/elf` | ELF の読み（object・archive・shared library）と書き（object・実行ファイル・動的リンカ用の表） |
| `scarpc/query` | `refs`・`stmt`・`debug` の問い合わせ。`debug` は debug 情報のある x86-64 だけ |
| `scarpc/driver.scarp` | `scarp-driver`。file を探して並べ、scarpc を起動するだけで、`base` のほかの module は使わない |

architecture を足すときは、`target` に項目を、`backend/` に module を 1 つ加え、`dispatch.scarp` の各関数に分岐を足す。
Go の seed は x86-64 だけを扱う。
