# Source → AST

SCARP のソースは、タブで字下げした行と infix の式で書く。parser（`scarpc/syntax/parser.scarp`）はソースから直接 [scarp.asdl](scarp.asdl) の AST を作る。
この文書は字句・行とブロック・文法と、それぞれの形がどの AST になるかを決める。AST の構造は ASDL だけに書き、型・演算子の意味は [operators.md](operators.md) と[言語仕様](README.md)の各章による。

## 字句

| 字句 | 形 |
|---|---|
| 名前 | `[A-Za-z_][A-Za-z0-9_]*`。module の path は `::` でつなげて 1 つの名前にする（`root::math::Vec3`、[SPEC-module-paths](modules.md#spec-module-paths)） |
| 整数 | `[0-9]+`、`0x[0-9A-Fa-f]+` |
| 浮動小数 | `D.D`、`D.De[+-]D`、`De[+-]D`（D は数字の列） |
| 文字列 | `"..."`。印字できる ASCII と `\\ \" \n \t \0 \xHH`。1 行に収める |
| 記号 | `...`、`-> << >> <= >= == != && \|\|` と `+ - * / % & \| ^ ~ ! < > = ( ) [ ] { } , : . @ $` |
| コメント | `#` で始まる行（次節） |

- 空白（スペース・タブ）は字句を区切るだけ。ただし行頭のタブは字下げで、次節の規則に従う。
- 符号は字句ではない。`-` が数値に空白をはさまず付き、その `-` が前置の位置（式の始まり）にあるとき、2 つで 1 つの literal（`Lit("-1")`）になる。`a -1` は減算。

## 行とブロック

- 行頭の字下げはタブだけで書く。行頭に空白があると誤り（`indent with tabs only`）で、その行と、それを含む宣言を捨てる。
- 項目（宣言・`mod`・`source`・`use`・`static_if`・コメント）は字下げなしで書く。項目の位置の `static_if` の枝の項目は、1 段深く書く。
- `:` で終わる行（`F` の行・`R` の行・`if`・`static_if`・`elif`・`else`・`while`・`do`）の次の行から、1 段（タブ 1 つ）深い行がその本体になる。本体の行がなければ本体は空。
- 浅い行が来るとブロックは閉じる。2 段以上深くする行と、開いているどのブロックの深さとも合わない行は誤り。
- `( )`・`[ ]`・`{ }` の中では改行と字下げを数えない。長い式は括弧の中で改行して続ける。
- 括弧が閉じないまま、項目か文の始まり（`F R T C V pub mod source use unit static_if let ret if elif else while break continue defer rmb wmb mb` で始まる行、またはコメント）の行が来たら、その括弧が閉じていない誤りとして、開いた位置を報告する。
- 空行は意味を持たない。

### コメント

コメントは空白として捨てず、AST に残す（`TopComment`・`Comment`）。`scarpc fmt` はそのまま書き出す。

- 行頭（字下げの後）の `#` から行末まで。同じ字下げで空行をはさまず続く `#` 行は 1 つのコメントになる。
- 置けるのは、項目の位置と、本体の文の位置だけ。字下げは文と同じ規則に従う。
- 行末のコメント（コードの後の `#`）、record の field の間のコメントは誤り。

## ファイル

ファイルは、先頭のコメント行、`unit` の行、項目の順に書く（[SPEC-module-composition](modules.md#spec-module-composition)）。

| 形 | AST |
|---|---|
| `unit name` | `CompilationUnit`（name あり）。module の入口 |
| `unit` | `CompilationUnit`（name なし）。`source name` で読まれる断片 |
| `mod name`・`pub mod name` | `Mod`。子 module。`name/lib.scarp` を読む |
| `source name` | `Fragment`。同じ module の断片。`name.scarp` を読む |
| `use path`・`use path as alias` | `Use`。module 内の private な別名 |
| `static_if c:` 項目 [`elif d:` 項目] … [`else:` 項目] | `StaticIfItems`。枝の項目は 1 段深い行。`elif` は、orelse が `StaticIfItems` 1 つだけであることの書き方（[SPEC-static-if](modules.md#spec-static-if)） |

`unit` の行より前のコメントは `CompilationUnit.header`、後のコメントは項目（`TopComment`）。

## 文法

`{x}` は 0 回以上、`[x]` は省略できる。`NL` は行の終わり、`INDENT`・`DEDENT` は 1 段深い行の始まりと、ブロックの終わり。

```text
file      = {COMMENT NL} "unit" [name] NL {item}
item      = COMMENT NL | ["pub"] decl | "source" name NL | "use" path ["as" name] NL
          | "static_if" expr ":" items {"elif" expr ":" items} ["else" ":" items]
items     = NL [INDENT item {item} DEDENT]
decl      = "F" name [tparams] "(" [param {"," param} [","]] ")" ["->" type] [attrs] ["export" STRING] ":" block
          | "F" name "(" [param {"," param} ["," "..."] [","] | "..."] ")" ["->" type] [attrs] "extern" STRING NL
          | "R" name [tparams] [attrs] ":" NL INDENT field {field} DEDENT
          | "R" name NL
          | "U" name [tparams] [attrs] ":" NL INDENT field {field} DEDENT
          | "E" name [tparams] ":" NL INDENT variant {variant} DEDENT
          | "T" name "=" type NL
          | "C" name [":" type] "=" literal NL
          | "V" name ":" type "extern" STRING NL
          | "V" name ":" type ["=" literal] ["export" STRING] NL
          | "mod" name NL
tparams   = "[" name {"," name} "]"
param     = name ":" type
field     = name ":" type NL
variant   = name ["(" type ")"] NL
attrs     = "attr" "(" attr {"," attr} ")"
attr      = "noreturn" | "returns_twice" | "inline" | "align" "(" INT ")"

type      = prim | path | "*" type | "^" type | "const" type | "storage" type
          | "[" "]" type | "[" (INT | path) "]" type
          | "fn" "(" [type {"," type} ["," "..."] | "..."] ")" ["->" type] [attrs] | "(" type ")"

block     = NL [INDENT stmt {stmt} DEDENT]
stmt      = COMMENT NL
          | "let" name [":" type] "=" expr NL
          | expr "=" expr NL
          | "ret" [expr] NL
          | "if" expr ":" block {"elif" expr ":" block} ["else" ":" block]
          | "static_if" expr ":" block {"elif" expr ":" block} ["else" ":" block]
          | "while" expr ":" block
          | "do" ":" block
          | "match" expr ":" NL INDENT case {case} ["else" ":" block] DEDENT
          | "break" NL | "continue" NL
          | "defer" ":" block | "defer" expr ["=" expr] NL      (* a call or an assignment *)
          | ("rmb" | "wmb" | "mb") NL
          | expr NL                                        (* a call *)

case      = "case" path ["(" name ")"] ":" block

expr      = or
or        = and {"||" and}
and       = compare {"&&" compare}
compare   = add [("==" | "!=" | "<" | "<=" | ">" | ">=") add]
add       = mul {("+" | "-" | "|" | "^") mul}
mul       = prefix {("*" | "/" | "%" | "<<" | ">>" | "&") prefix}
prefix    = ("-" | "~" | "!" | "&" | "*" | "$" | "^" | "@") prefix | postfix
postfix   = (primary | "inline" path "(" [expr {"," expr} [","]] ")") {"(" [expr {"," expr} [","]] ")" | "[" expr "]" | "." name {"." name}}
          | path "{" [init {"," init} [","]] "}"
primary   = INT | FLOAT | STRING | "true" | "false" | "null" | "nan" | "inf" | path | "(" expr ")"
          | "offset" "(" expr "," expr ")" | "subslice" "(" expr "," expr "," expr ")"
          | "ptrcast" "(" type "," expr ")" | "cvt" "(" type "," expr ["," rounding] ")"
          | ("sizeof" | "alignof" | "zero") "(" type ")"
          | "[" "]" type "{" [expr {"," expr} [","]] "}"
          | "[" "]" type "{" init {"," init} [","] "}"
init      = name ":" expr
rounding  = "rne" | "rtz" | "rdn" | "rup"
```

## 予約語

- `true false null nan inf` は literal、`root self super` は path の起点で、どこに置いても名前にならない。
- 次の語は、行頭・型の位置・`(` の前で形を表す（keyword）。それ以外の位置では普通の名前で、変数・引数・型・field の名前に使える（`let offset = 0`、`p.defer`）。

```text
F R U E T C V pub mod source use unit as  static_if let ret if elif else while do match case break continue defer rmb wmb mb
offset ptrcast sizeof alignof zero subslice cvt  const storage fn attr export extern
```

- 関数は名前の後に `(` を置いて呼ぶので、keyword を関数の名前にはできない。`F offset(...)` は E0206 で、`offset_` などに改名する。
- 文の始まりの keyword の後に `=`・`.`・`[` が続くときは、その語は名前で、行は代入か呼び出し（`defer = 3`）。
- `inline` は、すぐ後に名前が続くときだけ keyword で、inline 呼び出し `inline f(x)` を始める。それ以外の位置では普通の名前（`let inline = 1`）。
- `cvt` の丸め方 `rne rtz rdn rup` は `cvt` の 3 番目の引数の位置でだけ意味を持つ。

## 宣言

| 形 | AST |
|---|---|
| `F name(p: T, ...) -> R [attr(...)] [export "sym"]:` と本体 | `Func`。`-> R` を省くと `void` |
| `F name(p: T) -> R [attr(...)] extern "sym"` | `ExternFunc`。本体なし |
| `F name(p: T, ...) -> R extern "sym"` | `ExternFunc`（`variadic` が真）。最後の `...` は可変長の引数（[SPEC-call-variadic](symbols-and-calls.md#spec-call-variadic)） |
| `R Name [attr(...)]:` と、1 段深い `f: T` の行 | `Record`。field が 1 つ以上 |
| `R Name` | `Opaque` |
| `U Name [attr(...)]:` と、1 段深い `f: T` の行 | `Record`（`union` が真）。field が 1 つ以上（[SPEC-types-unions](types-and-memory.md#spec-types-unions)） |
| `E Name:` と、1 段深い `V`・`V(T)` の行 | `Enum`。variant が 1 つ以上 |
| `F name[T, U](...)`・`R Name[T]:`・`U Name[T]:`・`E Name[T]:` | `Func`・`Record`・`Enum` の `type_params`。C の記号は持てない |
| `T Name = type` | `Alias` |
| `C NAME: T = literal` | `Const` |
| `C NAME = literal` | `Const`。type なし。値は整数リテラルで、名前はリテラル型を持つ（[SPEC-values-constants](values-and-storage.md#spec-values-constants)） |
| `V name: T extern "sym"` | `ExternData` |
| `V name: T`、`V name: T = literal`、どちらにも続けて `export "sym"` | `Data`。プログラムが定義する記憶域（[SPEC-symbol-data](symbols-and-calls.md#spec-symbol-data)） |

- `attr(noreturn)`・`attr(returns_twice)`・`attr(inline)`・`attr(align(64))`。複数は `attr(noreturn, inline)`。
- `pub F ...`・`pub R ...`・`pub U ...`・`pub E ...`・`pub T ...`・`pub C ...`・`pub V ...` は公開する宣言（`pub` が真）。書かなければ module に private（[SPEC-module-visibility](modules.md#spec-module-visibility)）。
- 名前空間は module ごと（[SPEC-symbol-namespaces](symbols-and-calls.md#spec-symbol-namespaces)）。ほかの module の宣言は path（`math::vec3`、`super::Entry`）か `use` の別名で指す。

## 型

| 形 | AST |
|---|---|
| `void bool i8 u8 i16 u16 i32 u32 i64 u64 usize isize char f32 f64` | `Prim` |
| `Name`、`m::Name` | `Named` |
| `*T` | `Ptr` |
| `^T` | `View` |
| `storage T` | `Storage` |
| `const T` | `ConstOf` |
| `[]T` | `Slice` |
| `[N]T` | `Array`。N は整数か定数名 |
| `fn(A, B) -> R [attr(...)]` | `Fn`。`-> R` を省くと `void` |
| `fn(A, ...) -> R` | `Fn`（`variadic` が真） |
| `(A, B, ...)`（2 つ以上） | `Tuple`（[SPEC-types-tuples](types-and-memory.md#spec-types-tuples)） |

前置の型は右へ結合する：`*const char` は `Ptr(ConstOf(char))`、`[]const u8` は `Slice(ConstOf(u8))`。`( )` でまとめられる。`( )` の中に `,` があれば `Tuple`、なければまとめるだけ（要素 1 つの tuple はない）。

## 文

| 形 | AST |
|---|---|
| `let x: T = e`、`let x = e` | `Let` |
| `place = e` | `Set` |
| `ret`、`ret e` | `Ret` |
| `if c:` 本体 [`else:` 本体] | `If` |
| `if c:` 本体 `elif d:` 本体 … | `If`。`elif` は、else の本体が `If` 1 つだけであることの書き方 |
| `static_if c:` 本体 [`elif d:` 本体] … [`else:` 本体] | `StaticIf`。`elif` は `If` と同じ書き方。選ばれた本体の文は、囲むブロックの文になる（[SPEC-static-if](modules.md#spec-static-if)） |
| `while c:` 本体 | `While` |
| `break`、`continue` | `Break`、`Continue` |
| `defer:` 本体、`defer f(a)`、`defer p = e` | `Defer`。1 行の形は、その 1 文だけの本体（[SPEC-flow-defer](control-flow.md#spec-flow-defer)） |
| `do:` 本体 | `Nested` |
| `rmb`、`wmb`、`mb` | `Fence`（`Read`、`Write`、`Full`）（[SPEC-memory-sharing](memory.md#spec-memory-sharing)） |
| `match e:` と、1 段深い `case E::V(x):`・`case E::V:` と本体、[`else:` 本体] | `Match` |
| `f(a, ...)` | `Discard(Call(...))`。文として置ける式は呼び出しだけ |

- 代入は式ではなく文。`=` の左辺は場所（storage の名前、`*p`、`a[i]`、`a.f`）。`x += 1` のような複合代入はない。
- variant の値 `E::V`・`E::V(e)` は、構文の上では `Name`・`Call`（[SPEC-types-enums](types-and-memory.md#spec-types-enums)）。
- `let` の型は省略できる。省略したときは初期化式の型を使う（[operators.md](operators.md#型推論)）。

## 式

| 形 | AST |
|---|---|
| 整数・浮動小数・文字列・`true false null nan inf` | `Lit` |
| 名前、path | `Name` |
| `&e` `*e` `$e` `^e` `@e` | `AddrOf` `Deref` `ViewOf` `NoView` `Get` |
| `-e` `~e` `!e` | `Unary`（`Neg` `BitNot` `Not`） |
| `a op b` | `Binary` |
| `e.f`、`e.f.g` | `Field`。続けて書いた名前は 1 つの `Field` の path。`(a.b).c` は 2 つ |
| `e.0`、`e.1.0` | `Field`。tuple の要素。`.` の直後の 10 進の数字の並びは 1 つの添字で、浮動小数にならない（`t.0.1` は path `0`, `1`）。先頭の 0 は書けない |
| `e[i]` | `Index` |
| `f(a, ...)` | `Call`。関数ポインタは `(*fp)(a, b)` |
| `inline f(a, ...)` | `Call`（`inline` が真）。f は名前か path。展開される（[SPEC-attribute-inline](attributes.md#spec-attribute-inline)）。`inline f(x).y` は展開の結果の field |
| `offset(p, n)` | `Offset` |
| `ptrcast(T, e)` | `PtrCast` |
| `sizeof(T)` `alignof(T)` | `SizeOf` `AlignOf` |
| `Name{f: e, ...}` | `RecordLit` |
| `[]T{f: e, ...}` | `RecordLit`（slice の field `len`・`data` を与える） |
| `[]T{e, ...}` | `SliceLit` |
| `zero(T)` | `Zero` |
| `subslice(s, a, b)` | `Subslice` |
| `cvt(T, e)`、`cvt(T, e, rtz)` | `Cvt` |
| `(a, b, ...)`（2 つ以上） | `TupleLit`。`(e)` はまとめるだけ |

### 優先順位

強いものから順に、次のとおり（Go と同じ）。同じ段の 2 項演算子は左から結合する。

| 段 | 演算子 |
|---|---|
| 後置 | 呼び出し `f(...)`、`a[i]`、`.f`、`T{...}` |
| 前置 | `- ~ ! & * $ ^ @` |
| 5 | `* / % << >> &` |
| 4 | `+ - \| ^` |
| 3 | `== != < <= > >=`（連鎖しない：`a < b < c` は誤り） |
| 2 | `&&` |
| 1 | `\|\|` |

- 後置は前置より強い：`*p.x` は `Deref(Field(p, x))`、`@a[i]` は `Get(Index(a, i))`。
- `&` は `+` より強い（C と違う）：`a & mask == 0` は `(a & mask) == 0`。

## 誤りの扱い

- 字句・行・括弧・文法の誤りは位置を付けて報告し、次の文から読み続ける。誤りを含む宣言は捨て、その名前を使う箇所は名前の誤り（E0204）を出さない。
- よく書き間違える形には直し方を添える：`return`（`ret`）、`and`・`or`・`not`（`&&`・`||`・`!`）、`x += e`、`for`、`pass`、比較の連鎖、`:` のない行の後の字下げ、`:` の後に同じ行で続けた本体。
- 型の誤りは AST に対する checker が報告する。

## 例

```scarp
unit sieve

C LIMIT: u64 = 100

F main() -> i32 export "main":
	let flags = ptrcast(*u8, malloc(LIMIT + 1))
	let p = 2
	while p * p <= LIMIT:
		if flags[p] != 0:
			let multiple = p * p
			while multiple <= LIMIT:
				flags[multiple] = 0
				multiple = multiple + p
		p = p + 1
	free(ptrcast(*void, flags))
	ret 0

F malloc(bytes: usize) -> *void extern "malloc"
F free(memory: *void) extern "free"
```
