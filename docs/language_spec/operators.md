# 演算子・変換・束縛の規則

演算子は型ごとの綴りを持たず、一般的な言語と同じ記号を operand の型でオーバーロードする。

演算子の operand と結果には、自動 view の規則（[values-and-storage](values-and-storage.md#spec-values-results)）が掛かる。
以下の表の「型」は view を外した型で書く。operand の評価順は左から右（短絡する `&&`・`||` を除く）。

## 一覧

| 記号 | 種類 | 適用できる型 |
|---|---|---|
| `+ - * /` | 算術 | 整数、浮動小数 |
| `%` | 剰余 | 整数 |
| `& \| ^` | ビット演算 | 整数 |
| `<< >>` | シフト | 整数 |
| `== !=` | 等値 | 整数、浮動小数、bool、pointer |
| `< <= > >=` | 順序 | 整数、浮動小数 |
| `&& \|\|` | 論理（短絡） | bool |
| `-e` | 符号反転 | 符号付き整数、浮動小数 |
| `~e` | ビット反転 | 整数 |
| `!e` | 否定 | bool、整数、浮動小数 |

すべて 2 項（`-e`・`~e`・`!e` を除く）。`a + b + c` は `(a + b) + c`。優先順位は [syntax-to-ast](syntax-to-ast.md#優先順位)。

## 整数

### 計算する型

2 項演算（算術・剰余・ビット演算・順序・等値）は、operand の符号が一致していなければならない。一致しなければ型の誤り。

計算は、次のうち最も大きい型で行う。

- 左の operand の型
- 右の operand の型
- size 型：符号なしなら `usize`、符号付きなら `isize`

つまり、size 型より小さい型での演算は存在しない。x86-64 では、符号なしの演算はすべて `u64`（= `usize`）、符号付きはすべて `i64`（= `isize`）で行われる。wasm32 では size 型が 32 bit なので、32 bit 以下どうしの演算は 32 bit、64 bit の operand があれば 64 bit で行われる。

| 演算 | 結果の型 |
|---|---|
| 算術・剰余・ビット演算 | 計算する型 |
| 順序・等値 | `bool` |

狭い型へ戻すには `cvt` を書く：`b = cvt(u8, b + 1)`。

### 意味

[SPEC-expression-integers](expressions.md#spec-expression-integers) の規則を、計算する型の幅で適用する。

- `+ - *` は計算する型の幅で wrap する。
- `/ %` は 0 で割ると trap。符号付きで MIN / -1、MIN % -1 も trap（計算する型の MIN、つまり x86-64 では i64 の MIN）。商は 0 方向に切り捨て、剰余の符号は被除数に合わせる。
- `^` は排他的論理和。

### シフト

- 右の operand（シフト量）は符号なし整数でなければならない。幅は問わない。
- 左の operand は、自身の型と size 型の大きいほうへ拡張して計算する。結果はその型。
- `>>` は左の operand の符号に従う（符号付きは算術シフト、符号なしは論理シフト）。
- シフト量は計算する型のビット幅で剰余を取る。
- 左の operand がリテラルで右が型を持つときは、左は size 型（値が 0 以上なら `usize`、負なら `isize`）になる：`1 << n` は `usize`。

### 整数リテラル

整数リテラルはリテラル型を持つ（[SPEC-values-literals](values-and-storage.md#spec-values-literals)）。型を書かない C（`C N = 4`）の名前も、書いた値のリテラルとして扱う（[SPEC-values-constants](values-and-storage.md#spec-values-constants)）。

- もう一方の operand が型を持つ整数なら、リテラルはその型として扱う。値がその型の範囲に入らなければ誤り。
- `let`・代入・引数などの位置では、その位置が要求する型になる。
- 両方の operand がリテラルなら、コンパイル時に計算し、結果もリテラル型になる（`1 + 2` は 3 のリテラル）。
  - 計算は数学的な整数で行い、結果を 64 bit の 2 の補数で wrap する（-2^63 〜 2^63-1）。ターゲットによらない。
  - `/`・`%` は 0 方向への切り捨て、`>>` は算術シフト、比較は bool の定数になる。0 で割るのはコンパイル時の誤り。
  - 書いたままのリテラル（`0xffffffffffffffff` など）は wrap しない。wrap するのは演算の結果だけ。

## 浮動小数

- 算術 `+ - * /` と順序・等値が使える。`%`・ビット演算・シフトは使えない。
- 2 つの operand は同じ型（`f32` 同士か `f64` 同士）でなければならない。拡張はしない。
- 丸め・NaN・評価順は [floating_point](floating_point.md) に従う。並べ替え・融合はしない。

## 単項演算

- `-e`：符号付き整数と浮動小数だけに使える。型は変えない（i8 なら i8 で wrap、浮動小数は符号ビットだけ反転）。
- `~e`：整数のビットを反転する。型は変えない（u8 なら u8）。
- `!e`：`!= 0` が計算できる型（整数、浮動小数）に使え、`e == 0` と同じ値の `bool` を返す。`bool` には論理否定。

## bool と pointer

- `bool` は `==`・`!=`・`&&`・`||`・`!` だけ。整数・pointer は暗黙に bool にならない。条件には `x != 0` を書く。
- データのない enum は `==`・`!=` で比較する（[SPEC-types-enums](types-and-memory.md#spec-types-enums)）。
- pointer は `==`・`!=` で比較する。const は [SPEC-types-const](types-and-memory.md#spec-types-const) に従う。`null` はもう一方の型になる。

## 変換：`cvt`

```text
cvt(T, e)          現在の丸めモード
cvt(T, e, rtz)     rne / rtz / rdn / rup
```

変換元の型は `e` の型から決まるので書かない。データのない enum は `usize` へ変換できる。逆はない。
pointer は `usize` へだけ変換でき、値はそのアドレスになる（[SPEC-memory-pointers](memory.md#spec-memory-pointers)）。逆はない。

- `e` が整数リテラル（とその定数計算）のときは、値をそのまま `T` へ変換する。整数の `T` へは下位ビットを残して切り詰め（`cvt(u8, 300)` は 44）、浮動小数の `T` へは丸める。
- 浮動小数リテラルには型がないので、整数へ変換するときはまず浮動小数の型を付ける：`cvt(i32, cvt(f64, 2.5), rtz)`。浮動小数の `T` へは `cvt(f32, 1.5)` と書ける。変換の意味（切り詰め、拡張、範囲外の trap、丸め）は [SPEC-expression-integers](expressions.md#spec-expression-integers) と [SPEC-float-conversions](floating_point.md#spec-float-conversions) に従う。

## 添字

- `a[i]`（配列・slice）：`i` は符号なし整数。幅は問わず、`usize` へ拡張する。
- `p[i]`・`offset(p, i)`（pointer）：`i` は整数。符号付きは `isize`、符号なしは `usize` へ拡張する。

## 局所の束縛

### 型推論

`let` の型は省略できる：`let x = e`、`let n = p * p`。

- 省略したときの型は、初期化式の型から自動 view と外側の `const` を外したもの。初期化式が `^T` なら T、`^const T` でも T。
- 初期化式がリテラル型（整数リテラルとその定数演算）のときは size 型になる。値が 0 以上なら `usize`、負なら `isize`：`let i = 0` は `usize`、`let d = -1` は `isize`。ほかの型にしたいときは型を書く：`let i: u32 = 0`。
- 浮動小数リテラル、`null` のときは型が決まらないので、型を書く：`let x: f64 = 0.0`。
- 推論は 1 つの束縛の中だけで行う。後の使い方から型を決めることはしない。関数の引数・戻り値・record の field・`C`・`V` の型は省略できない。

### scope と再定義

- 局所名は block scope を持つ。関数本体、`if` の各本体、`while` の本体、`do` の本体がそれぞれ scope になる。
- 同じ名前を内側の scope でも、同じ scope でも再定義できる（Rust の shadowing と同じ）。再定義の後はその名前は新しい束縛を指し、前の束縛は名前では参照できなくなる。前の束縛の寿命は変わらない。
