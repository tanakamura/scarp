# Strings, characters, let of a tuple, ret of a slice, and use of several names

## The text of a string
<a id="v2-string-text"></a>

```scarp
let greeting = "こんにちは"
```

A string holds UTF-8 text as it is written: `"é"` is `"\xc3\xa9"`, and `.len` counts bytes. What a reader would not see as it
is stays an escape: a control character (U+0000 to U+001F, U+007F to U+009F) and one that changes the direction of the text
around it (U+061C, U+200E, U+200F, U+202A to U+202E, U+2066 to U+2069) are errors, and so is a byte that is not UTF-8. Any
byte can be written `\xHH`. `\r` is the byte 13, in a string and in a character. Version 1 has only printable ASCII, and no `\r`.
Names stay ASCII, and a column of a diagnostic counts bytes.

## A character
<a id="v2-character"></a>

```scarp
C NEWLINE = '\n'

F digit(c: u8) -> bool:
	ret c >= '0' && c <= '9'
```

`'a'` is an integer literal: the value of the one byte between the quotes. It takes its type from where it stands, as `97`
does, so it is a `u8` next to a `u8` and a `usize` in `let n = 'a'`. The escapes are those of a string, and `\'`:
`\n \t \r \0 \\ \" \' \xHH`. A character of more than one byte in UTF-8 is an error, as `''` and `'ab'` are; write a string.

## let of a tuple
<a id="v2-tuple-let"></a>

```scarp
let (quotient, remainder) = divide(17, 5)
let (value, _) = lookup(key)
```

`let (a, b) = e` evaluates `e`, a tuple, once, and declares a local for each element, in order, with the element's type: what
`let t = e`, `let a = t.0` and `let b = t.1` do. There are as many names as elements, two or more, and no name twice.
`_` stands for an element that gets no name. The names have no types written and do not nest, and there is no assignment of
this form.

## ret of a slice
<a id="v2-ret-slice"></a>

```scarp
ret []const char{data: p, len: n}
```

The words of statements can name values, so `ret[i] = 1` assigns to a variable `ret`. `[]` is no index: `ret []T{...}` returns.

## use of several names
<a id="v2-use-names"></a>

```scarp
use super::base::{Arena, Vec as List, put}
use super::{check, json}
```

`use path::{a, b as c}` is `use path::a` and `use path::b as c`. The path is that of a module, and may be `root`, `self` or
`super` alone. Between the braces are one name or more, no paths, and maybe a comma after the last; lines may break there as in
any brackets. `scarpc fmt` writes it on one line, or, when that is longer than 120 columns, fills lines of their own. There is
still no use of all the names of a module: what a name is stays written in the module that uses it.
