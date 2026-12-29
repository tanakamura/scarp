# SCARP の書き方

正確な規則は [言語仕様](../language_spec/README.md)、構文の全体は [syntax-to-ast](../language_spec/syntax-to-ast.md)、
演算子の型は [operators](../language_spec/operators.md)。この文書は書くときの早見表。
名前の使用箇所と、ある行の文は `scarpc refs`・`scarpc stmt` で引ける（[query.md](query.md)）。

## プログラムの形

ファイルは `unit 名前` の行で始め（先頭にコメント行を置いてよい）、宣言を字下げなしで並べる。
本体は `:` で終わる行の次から、タブ 1 つ深く書く。字下げはタブだけで、スペースは使えない。
コンパイラには入口ファイルを 1 つ渡す。宣言の順序は自由。

```scarp
# 40 + 2 を表示する。
unit answer

F main() -> i32 export "main":
	let answer = 40 + 2
	scarp_print_u64(answer)
	scarp_newline()
	ret 0

F scarp_print_u64(value: u64) extern "scarp_print_u64"
F scarp_newline() extern "scarp_newline"
```

## module

| 書き方 | 意味 |
|---|---|
| `mod math`・`pub mod math` | 子 module。`math/lib.scarp`（`unit math` で始まる）を読む |
| `source sphere` | 同じ module の続き。`sphere.scarp`（名前なしの `unit` で始まる）を読む |
| `pub F ...`・`pub R ...` など | ほかの module から見える宣言。書かなければ module（と子孫）だけから見える |
| `math::vec3`・`super::Entry`・`root::math::Vec3`・`self::f` | ほかの module の宣言。名前を書く位置ならどこでも書ける |
| `use root::math`・`use store::Counter`・`use self::sorting::sort as sort_values` | module 内の別名。同じ module の名前は `use root::math::{sin, cos as c}` とまとめて書ける |

- 名前空間は module ごと。名前は今の module と use の別名だけから探し、親や兄弟の module は探さない。
- 子は親の private な宣言を `super::x` で使える。親は子の `pub` な宣言だけを使える。
- C の関数・データの extern は、使う module ごとに宣言する。
- 規則は [modules](../language_spec/modules.md)、例は [examples/specs/modules](../../examples/specs/modules)・[examples/porting/modules.scarp](../../examples/porting/modules.scarp)。

## 宣言

| 書き方 | 意味 |
|---|---|
| `F name(a: T, b: U) -> R:` と本体 | 関数。`-> R` を省くと `void` |
| `F name(a: T) -> R export "sym":` と本体 | C から呼べる関数 |
| `F name(a: T) -> R extern "sym"` | C の関数 |
| `F name() attr(noreturn) extern "abort"` | 属性つき |
| `R Vec3:` と、1 段深い `x: f64` の行 | record。field を 1 行に 1 つ |
| `R File` | opaque |
| `U Word:` と、1 段深い `bits: u64`・`value: f64` の行 | union。field がすべて offset 0 に重なる。C の union との受け渡しに使う（[SPEC-types-unions](../language_spec/types-and-memory.md#spec-types-unions)） |
| `R Vec[T]:`・`F vec_at[T](v: *Vec[T], i: isize) -> *T:` | ジェネリクス。下の節 |
| `E Shape:` と、1 段深い `RECT(Rect)`・`EMPTY` の行 | enum。下の節 |
| `T Name = type` | 型の別名 |
| `C LIMIT: u64 = 1000` | 定数 |
| `C LEVEL = 2` | 型なしの定数。名前は整数リテラル `2` として扱う（置き場所はない）。`static_if` の条件と配列の要素数に使える |
| `V count: i64`・`V limit: i64 = 100` | 大域変数。プログラムが定義し、ずっと生きる。値を書かなければ 0 |
| `V shared: i32 = 0 export "shared"` | C から見える大域変数 |
| `V errno: i32 extern "errno"` | C のデータ |

## 型

`i8 u8 i16 u16 i32 u32 i64 u64 usize isize char bool f32 f64 void`、
`*T`（pointer）、`^T`（view）、`storage T`、`const T`、`[]T`（slice）、`[N]T`（配列）、`fn(A, B) -> R`、`(A, B)`（tuple。下の節）。
前置は右へ結合する：`*const char`、`[]const u8`。

## 文

| 書き方 | 意味 |
|---|---|
| `let x: T = e`・`let x = e` | 記憶域を作る。型は省略できる（整数リテラルだけなら usize）。引数も同じく記憶域 |
| `place = e` | 記憶域へ書く（`x += e` はない） |
| `if c:`・`elif c:`・`else:` | 分岐 |
| `while c:` | 繰り返し |
| `break` `continue` `ret` `ret e` | |
| `defer f(x)`・`defer p = e`・`defer:` | block を出るときに実行する後始末。下の節 |
| `do:` | 入れ子の scope |
| `match e:` と `case E::V(x):`・`else:` | enum の分岐。下の節 |
| `f(a, b)` | 呼び出し（値は捨てる） |
| `# ...` | コメント。宣言か文の位置に、行の先頭から書く |

`:` で終わる行の本体は次の行からタブ 1 つ深く書き、元の深さに戻ると終わる。`if c: ret 1` のように同じ行には書けない。
同じ名前を再定義できる：`let x = x + 1` は前の `x` を読んで新しい `x` を作る。

```scarp
F sum_to(limit: u64) -> u64:
	let index: u64 = 0
	let total: u64 = 0
	while index < limit:
		if index % 2 == 0:
			total = total + index
		elif index > 100:
			break
		index = index + 1
	ret total
```

## 後始末（defer）

```scarp
F copy(path: *const char) -> i32:
	let file = fopen(path, "rb\0".data)
	if file == null:
		ret 1
	defer fclose(file)
	let buffer = malloc(4096)
	if buffer == null:
		ret 1
	defer:
		free(buffer)
		log_done()
	ret read_all(file, buffer)
```

- `defer` の本体は、その文を含む block を出るときに実行する。block の終わり・`break`・`continue`・`ret` のどれで出ても実行する。同じ block の複数の `defer` は後に書いたものから実行する（[SPEC-flow-defer](../language_spec/control-flow.md#spec-flow-defer)）。
- 1 行で書けるのは呼び出しと代入だけ（`defer free(p)`、`defer depth = depth - 1`）。それ以外は `defer:` の下に本体を書く。
- 実行されるのは、`defer` の文まで実行が進んだときだけ。資源を取れたことを確かめた直後に書く。
- `ret e` は `e` を先に評価してから本体を実行する。本体で局所変数を書き換えても戻り値は変わらない。本体は実行するときの変数の値を読む。
- 本体の中に `ret` は書けない。`break`・`continue` は本体の中の `while` に対してだけ使える。
- loop の本体の `defer` は、その周回の終わりに実行する。
- trap・noreturn の呼び出し・`longjmp`・`exit` では実行しない。
- `goto` と label はない。複数の出口で同じ後始末をするときは `defer` を使う。

## 式

| 書き方 | 意味 |
|---|---|
| `s` | 記憶域 s。値が必要な位置では自動で読まれる |
| `@s` | 記憶域 s を明示して読む。`$@s`（値の view）のように、`$` の下でだけ必要 |
| `&s` `*p` | address、pointer の先の記憶域 |
| `$v` `^v` | view の値を作る、自動 view を付けない |
| `p.x.y` | field。`p` が pointer でも同じ（1 段だけ追う） |
| `t.0`・`t.1.0` | tuple の要素。`let (a, b) = f()` でまとめて受け取れる。要らない要素は `_`（[文字と分解](../language_v2/syntax.md)） |
| `a[i]` | 要素。配列と slice は範囲検査つき |
| `f(a, b)`・`(*fp)(a)` | 呼び出し |
| `a + b` ほか | 演算子（下の表） |
| `cvt(T, e)`・`cvt(T, e, rtz)` | 数値の変換。`cvt(usize, p)` は pointer のアドレス（逆は `ptrcast(*T, n)`） |
| `Vec3{x: 1.0, y: 2.0, z: 0.0}`・`(a, b)`・`zero(T)`・`[]T{a, b}` | 値を作る |
| `let a = uninit([4096]u8)` | 0 で埋めない配列・レコード。`let` の右辺だけに書ける。読む前に必ず書く（[uninit](../language_v2/uninit.md)） |
| `sizeof(T)` `alignof(T)` `ptrcast(*T, p)` `offset(p, n)` `subslice(s, a, b)` | |
| `'a'`・`'\n'`・`'\x7f'` | 1 byte の値を表す整数リテラル。`97` と書くのと同じ |
| `"text"` | `^const []const char`。C へ渡すデータは `"text\0".data` |

演算子：`+ - * / %`、`& | ^ ~ << >>`、`== != < <= > >=`、`&& || !`、単項の `-e`。
優先順位は Go と同じ（強い順に、後置、前置、`* / % << >> &`、`+ - | ^`、比較、`&&`、`||`）。
比較は連鎖しない（`a < b < c` は不可）。`&` と `<<` が `+` より強いのは C と違う。
迷ったら `( )` で囲む。`*p.x` は `*(p.x)`。

## ジェネリクス

`*void` と `ptrcast` の代わりに使う。型検査だけが見分け、コードは型引数によらず 1 つ（[SPEC-types-generics](../language_spec/types-and-memory.md#spec-types-generics)）。

```scarp
R Vec[T]:
	data: *T
	len: isize
	cap: isize
	size: isize

F vec_new[T](size: isize) -> Vec[T]:
	ret Vec{data: null, len: 0, cap: 0, size: size}

F vec_at[T](v: *Vec[T], i: isize) -> *T:
	ret ptrcast(*T, offset(ptrcast(*u8, v.data), i * v.size))

F caller():
	let tokens: Vec[Token] = vec_new(cvt(isize, sizeof(Token)))
	let kind = vec_at(&tokens, 0).kind
```

- `T` は `*T`・`[]T`・`Vec[T]` のように pointer の先でだけ使う。`x: T`、`sizeof(T)`、`*p` の読み書き、`p[i]` は書けない。要素の大きさは引数で渡す。
- 呼び出しの型引数は、位置が要求する型と引数から決まる。`let v = vec_new(8)` は決まらないので `let v: Vec[Token] = ...` と書く。`f[T](x)` という書き方はない。
- record リテラルは `Vec{...}` と書き、型引数は位置が要求する型から決まる。

## enum と match

```scarp
E Shape:
	RECT(Rect)
	CIRCLE(f64)
	EMPTY

F area(s: Shape) -> f64:
	match s:
		case Shape::RECT(r):
			ret r.w * r.h
		case Shape::CIRCLE(size):
			ret 3.14 * size * size
		case Shape::EMPTY:
			ret 0.0

F grow(p: *Shape):
	match p:
		case Shape::RECT(r):
			r.w = r.w * 2.0
		else:
			ret
```

- variant はデータなしか、データ 1 個。値は `Shape::EMPTY`・`Shape::RECT(e)`。名前は必ず `E` の名前を通す。tag は宣言の順に 0 からの `usize`。
- データなしだけの enum は `==`・`!=`・`cvt(usize, e)` ができる。データつきは `match` で読む。
- 束縛は `e` の型で決まる。`E` の値ならデータのコピー、`*E` の値ならデータへの pointer。ローカルを書きかえるのは `match &s:`、pointer の先のコピーは `match *p:`。
- 全 variant を尽くすか `else:` を書く。`case E::V:` はデータを受け取らない。

## tuple と複数の戻り値

```scarp
F divmod(a: i64, b: i64) -> (i64, i64):
	ret (a / b, a % b)

F caller() -> i64:
	let q = divmod(17, 5)
	let pair: (*Token, bool) = (token, true)
	ret q.0 + q.1
```

- `(A, B, ...)` は要素 2 つ以上の tuple 型で、field `0`・`1`… を持つ宣言なしの record（[SPEC-types-tuples](../language_spec/types-and-memory.md#spec-types-tuples)）。要素の型が同じなら同じ型。
- 複数の値は tuple で返す。要素は `q.0` のように field として読み書きする。`t.0.1` は `(t.0).1`。
- `(a, b)` の要素は、位置が要求する tuple 型の要素の型を取る。要求がなければ `let` と同じに推論する（整数の定数は `u64`）。
- 配置と C との受け渡しは、同じ field を同じ順に並べた record と同じ。`==` はない。`(T)` は括弧で、要素 1 つの tuple はない。

## 条件コンパイル（static_if）

```scarp
C DEBUG = 1
C LEVEL = 2

static_if DEBUG != 0:
	mod trace
	use trace::log
else:
	F log(msg: []const u8):
		ret

F work() -> i64:
	static_if LEVEL >= 2:
		let size: i64 = 4096
	else:
		let size: i64 = 64
	ret size
```

- 項目の位置（`F R U E T C V`・`mod`・`source`・`use`）と文の位置に置ける。`elif`・`else` も書ける。`unit` は枝に置けない（[SPEC-static-if](../language_spec/modules.md#spec-static-if)）。
- 条件は bool の定数：`true`・`false`、整数リテラルと型なしの C の比較、`&& || !`。`static_if DEBUG:` ではなく `static_if DEBUG != 0:` と書く。型つきの C・変数・関数は使えない。
- 選ばれた枝は、そこに書いたのと同じになる。文の位置では、枝の `let` は static_if の後でも見える。
- 選ばれなかった枝は構文だけ読む。名前の解決も型検査もせず、その `mod`・`source` のファイルも読まない。
- 項目の位置の条件で使える C は、その static_if が読まれるとき必ず読まれるものだけ。ほかの枝の中で宣言した C や、ほかの枝の `mod`・`use` を通る名前は使えない。

## inline 展開

```scarp
F clamp(v: i64, hi: i64) -> i64 attr(inline):
	if v > hi:
		ret hi
	ret v

F main() -> i32 export "main":
	# 展開される
	let x = inline clamp(500, 255)
	# 普通の呼び出し
	let y = clamp(7, 255)
	ret 0
```

- 展開するのは、呼び出しに `inline` を書き、関数に `attr(inline)` があるときだけ。`inline` だけで `attr(inline)` のない関数を呼ぶと誤り。`attr(inline)` の関数を `inline` なしで呼ぶのは普通の呼び出し（[SPEC-attribute-inline](../language_spec/attributes.md#spec-attribute-inline)）。
- 結果は普通に呼んだときと同じ。引数は左から 1 回ずつ評価して引数へ copy し、`ret` は展開の外へ値を返す。本体の名前は関数を定義した module で解決する。
- 展開を辿って自分に戻る `inline` 呼び出し（再帰）は誤り。再帰は `inline` なしで呼ぶ。
- 付けられるのは本体のある `F` だけ。extern・`R`・`fn(...)` 型、`returns_twice` との組み合わせは誤り。
- generic な `F`（`F at[T](...) attr(inline)`）も展開できる。型引数は普通の呼び出しと同じく決まる。`inline f(...)` は呼び出しと同じ式なので、`*inline at(&v, i) = x` のように演算子の operand にも書ける。
- trap や backtrace では、展開された関数も 1 つの frame として出る（[debugging](debugging.md)）。

## 大域変数

```scarp
V count: i64
V table: [256]u8
V limit: i64 = 100

F bump():
	count = count + 1
```

- `V name: T` はプログラムが定義する記憶域で、すべての関数から名前で読み書きできる。値を書かなければ全体が 0（pointer は null）で始まる（[SPEC-symbol-data](../language_spec/symbols-and-calls.md#spec-symbol-data)）。
- 書ける値は型に合う scalar のリテラルだけ（`C` と同じ）。record・配列は値を書けず、0 で始まる。式や関数で初期化はできない。必要なら `main` の始めで代入する。
- 定数には `C` を使う。`V` の型に `const` は付けられない。
- C から読ませるときは `export "sym"` を付ける。C のデータを使うときは `V name: T extern "sym"`。

## thread と共有メモリ

C（pthread など）で起こした thread は、大域変数とヒープを共有する。

```scarp
V data: [1000]i64
V ready: i32

F producer(arg: *void) -> *void:
	data[0] = 42
	wmb
	ready = 1
	ret null

F consumer() -> i64:
	while ready == 0:
		rmb
	rmb
	ret data[0]
```

- 8 byte 以下の scalar を、大きさに揃った番地で読み書きすると、値が途中で混ざらない。順序は保証されない（[SPEC-memory-sharing](../language_spec/memory.md#spec-memory-sharing)）。
- `wmb` は前の書き込みを後の書き込みより先に見せる。`rmb` は前の読み出しを後の読み出しより先に済ませ、後の読み出しで memory を読み直す。`mb` は前後のすべての読み書きを順序づける。
- 書く側はデータ、`wmb`、flag の順に書く。読む側は flag を `rmb` を含む loop で待ち、`rmb` してからデータを読む。fence のない待ち loop は終わらなくてもよい。
- atomic な加算・compare-and-swap・lock・thread local は言語にない。C の `__atomic_*` や pthread を extern で呼ぶ。

## 整数の演算で気をつけること

- 演算は size 型（64 bit）以上の幅で行う。`u8` 同士の `+` は `u64` になる。狭い型へ戻すときは `cvt(u8, a + b)`。
- 狭い符号なしどうしの引き算も 64 bit なので、0 を下回っても元の幅では一周しない。`now - then < 100`（`u32`）は `cvt(u32, now - then) < 100` と書く。
- 符号の違う整数どうしは演算できない。片方を `cvt` する。
- リテラルはもう一方の operand の型になる。両方リテラルならコンパイル時に計算する。
- `~15` は -16 のリテラルなので、符号なしの mask は `~cvt(usize, 15)` と書く。
- `-e` と `~e` は型を変えない。`-e` は符号付きと浮動小数だけ。
- 配列・slice の添字は符号なし整数、pointer の添字は任意の整数。

## よくある診断

構文の誤りは文ごとに回復するので、1 回の check でファイル内の誤りがまとめて出る。
誤りのある宣言は捨てられ、その名前の使用で E0204 を重ねて出さない。

| 診断 | 原因と直し方 |
|---|---|
| E0501 expression type mismatch; expected u8, actual ^u64 | 演算結果が 64 bit になった。`cvt(u8, ...)` で戻す |
| E0501 integer operands differ in signedness | 符号の違う整数。片方を `cvt` する |
| E0205 the type of this literal is not inferred | 浮動小数リテラルや `null` で初期化した。`let x: f64 = 0.0` と型を書く |
| E0205 float literal needs an f32 or f64 context | 型の決まらない位置の浮動小数リテラル。`cvt(f64, 1.5)` などで型を付ける |
| E0205 type parameter T has no size; keep it behind a pointer | ジェネリクスの本体で `T` の値や大きさを使った。`*T` で持ち、大きさは引数で渡す |
| E0501 this match has no case for X | variant X の `case` か `else:` を足す |
| E0205 type parameter T of f is not inferred | 引数からも位置からも `T` が決まらない。`let v: Vec[Token] = ...` と型を書く |
| E0201 indent with tabs only | 行頭にスペースがある。字下げはタブで書く |
| E0201 if ends its line with ':' and its body follows one tab deeper | `:` を書き忘れたか、本体を同じ行に書いた |
| E0201 unexpected indent: the line before does not end with ':' | `:` で終わらない行の次が深い。字下げを戻すか前の行に `:` を付ける |
| E0106 '(' at L:C is not closed before line N | L:C の `(` が閉じていない。L:C から N 行目の前までを見直す |
| E0201 ')' closes the '[' at L:C | 閉じ括弧の種類が開き括弧と合わない |
| E0201 comparisons do not chain | `a < b < c` は `a < b && b < c` と書く |
| E0201 a comment must be on a line of its own | 行末コメントは書けない。前の行に移す |
| E0206 offset is a keyword, so a function cannot be named offset | `offset`・`defer`・`cvt` などの keyword は関数名にできない（変数・field・型の名前にはできる）。`offset_` などに改名する |
| E0206 true is a literal and cannot be a name | `true false null nan inf` は名前にできない |
| E0204 unknown name x（`, used N times`） | 今の module に x がない。同じ名前のすべての使用で 1 件。書きかけのプログラムでは、まだ書いていない関数がこれで並ぶ。ほかの module の宣言なら `m::x`・`super::x` と書くか `use ...` する。`mod m` を書き忘れていないか |
| E0206 x is private to root::m; declare it pub | ほかの module の private な宣言。宣言を `pub F ...` にする |

## 警告

誤りではないが、思ったとおりでないかもしれない式には警告を出す。コンパイルは成功し、終了状態も変わらない。

| 警告 | 意味と消し方 |
|---|---|
| W0601 without parentheses C would group this otherwise | `n + 15 & m` は SCARP では `n + (15 & m)`、C では `(n + 15) & m`。どちらかの括弧を書く。`fmt` はこの括弧を消さない |
| W0602 this difference is one of u64 | 狭い符号なしどうしの差を、そのまま大小比較や（0 以外との）`==` に使っている。元の幅で一周させるなら `cvt(u32, a - b)`、64 bit のままでよいなら `cvt(usize, a) - b` と書く |

## C との連携

- 関数は `F name(params) -> R extern "sym"`、データは `V name: T extern "sym"`。
- `printf` のような可変長引数の関数は、最後の引数を `...` にして宣言する：`F printf(format: *const char, ...) -> i32 extern "printf"`（[SPEC-call-variadic](../language_spec/symbols-and-calls.md#spec-call-variadic)）。
  - `...` に渡せるのは `i32 u32 i64 u64 isize usize f64` と pointer。それ以外は `cvt(i32, c)`・`cvt(f64, x)` で変える。整数リテラルは `usize`（負なら `isize`）、浮動小数リテラルは `f64` になる。
  - 文字列は NUL を付けて `.data` を渡す：`printf("%d\n\0".data, x)`。
  - `...` は extern の `F` と `fn(...)` 型にだけ書ける。
- C の struct・union は `R`・`U` で同じ field を同じ順に書けば、同じ配置で値渡しもできる。ヘッダから生成するには `tools/c2scarp` を使う。
- union の field は整数・浮動小数・pointer と、それだけでできた配列・record・union。`U{f: e}` は f 以外の byte を 0 にする。
- 機械語命令は `F ... insn "符号化"`、`sqrt`・`popcount` などは `intrinsic` で宣言する（[機械語命令](../language_v2/machine.md)）。SIMD の型は `f32x8` など（[ベクトル](../language_v2/vectors.md)）。
- デバイスのレジスタは `mmio_read(p)`・`mmio_write(p, x)` で読み書きする（[MMIO](../language_v2/mmio.md)）。数値のアドレスは `ptrcast(*T, n)` でポインタにする。
- `malloc` の結果は `ptrcast(*u8, malloc(n))` のように型を付ける。
- 実行時の出力関数（`scarp_print_i64`・`scarp_print_u64`・`scarp_print_char`・`scarp_newline`・`scarp_exit`）は
  `runtime/scarp_rt.scarp` にある。使うときは extern で宣言し、runtime と一緒に link する（[ビルドと実行](building.md)）。
