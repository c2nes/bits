# `bits`

RPN bit manipulation calculator.

## Installation

```
go install github.com/c2nes/bits@latest
```

## Usage

From command line arguments,

```
$ bits 1 1 +
type    uint64
dec     2
hex     0x0000000000000002
oct     0000000000000000000002
bin     0b0000000000000000000000000000000000000000000000000000000000000010
sigfigs 1 (bin), 1 (dec)
```

From stdin,

```
$ echo '1 1 +' | bits
type    uint64
dec     2
hex     0x0000000000000002
oct     0000000000000000000002
bin     0b0000000000000000000000000000000000000000000000000000000000000010
sigfigs 1 (bin), 1 (dec)
```

Interactively,

```
$ bits
> 1
> 1
> +
> print
2 (uint64)
> 1 1 + print
2 (uint64)
```

As a script interpreter,

```
$ cat example.bits
#!/usr/bin/env bits

# Compute 2^30 as an untyped integer.
1 30 <<

# Cast to an unsigned 32 bit integer.
u32

# Interpret those bits as a float.
fbits

$ ./example.bits
type    float32
dec     2
hex     0x1p+01
fixed   2.000000000e+00
json    2
ulp     2.3841858e-07
succ    2.0000002
pred    1.9999999
exact   2e0
bits    0x40000000
        0b0 10000000 00000000000000000000000
          +        1          0b1 (0x000000)
```

### Flags

| Flag | Default | Description |
| ---- | ------- | ----------- |
| `-f` | `false` | Read input from a file. |
| `-c` | `false` | Use command line arguments as input. |
| `-s` | `true`  | Load the built-in standard library (`stdlib.bits`). |
| `-i` | `true`  | Load `$XDG_CONFIG_HOME/bits/rc.bits` (or `~/.config/bits/rc.bits`). |
| `-q` | `false` | Skip automatic dumping of the stack on exit. |

## Number formats

`bits` supports signed and unsigned integers with widths of 8, 16, 32 and 64 bits as well as single and double precision floats (32 and 64 bits respectively).

Numbers may be input in decimal, hexadecimal, or binary. Examples,

<!-- higlight as c++ since it's close enough -->

```cpp
// Decimal integers
12345
-12345

// Decimal floats
123.45
0.5
.5
5.
5e10
5e-100

// Hex integers
0x1234
-0x1234

// Hex floats (exponent is decimal power of 2)
0x1.
0x0.5
0x1p40
-0x5.5p-2

// Binary integers
0b1001
-0b1001

// Binary floats (exponent is decimal power of 2)
0b10.01
-0b10.01
0b10.01p10
0b10.01p-5
```

## Bit strings

Arbitrary-width bit sequences (`bitstr[N]`, displayed MSB-to-LSB left-to-right, 1-based LSB indexing) preserve exact widths and leading zeros:

```
0b0010_1:5        // 5-bit bit string (leading zeros preserved via :5)
0b101:5           // 5-bit bit string zero-padded via :5 (0b00101:5)
0:0               // 0-bit empty bit string
0:5               // 5 zero bits (0b00000:5)
0x0f:8            // 8-bit bit string (0b00001111:8)
42::              // minimal-width unsigned bit string (0b101010:6)
42:8              // 8-bit bit string from decimal (0b00101010:8)
0xdeadbeef:16     // low 16 bits as bitstr[16] (0xbeef:16)
0xdeadbeef u32 ::16 // high 16 bits as bitstr[16] (0xdead:16)
0xdeadbeef:16:8   // 8 bits from 1-based bit 16 down through 9 (0xbe:8)
1.5 f32 ::        // convert float32 to bitstr[32] (:: N without space is ::N)
```

- Bitwise `&`, `|`, `^` and slicing (`:N`, `:hi:len` / `slice`) implicitly zero-pad above the MSB when widening (`:hi:len` requires `len <= hi`, while `::N` requires `N <= len(x)`).
- Arithmetic (`+`, `-`, `*`, `/`, `%`, `**`, `neg`, `succ`, `pred`, `ulp`) works on `bitstr` values and mixed `bitstr`/`Num` operands. Result width is `max(input widths, result.BitLen())` (wrapping negative `-` / `neg` / `pred` two's-complement to `max(input widths)`), and untyped non-float numbers convert via `bstr`/`::` at their minimal bit length (`max(BitLen(), 1)` for non-negative `int`, or minimal two's-complement width preserving the sign bit for negative `int`) while typed numbers keep their explicit width.
- Binary (`0b...`), hex (`0x...`), and decimal integer literals are arbitrary-precision untyped `int` values that never silently wrap or overflow (`0 1 -` is `-1`, `2 100 **` is `2^100`). Append `:N` or `::` (e.g. `0b0010_1:5` or `18446744073709551616::`) when you want a `bitstr[N]` value.
- Comparisons (`==`, `!=`, `<`, `<=`, `>`, `>=`) compare bit strings MSB-first lexicographically, breaking prefix ties by shorter length (`0b10:2 < 0b100:3`). Use `bs_ucmp` in `stdlib.bits` for zero-left-padded unsigned numeric comparison across mismatched widths.
- `~` preserves the bit string's width; on bit strings `<<` zero-pads and increases width by `n`, while `>>` drops the lowest `n` bits.
- `i8`–`i64` sign-extend (or truncate), `u8`–`u64` zero-extend/truncate, `int` converts any number (truncating finite floats toward zero) or `bitstr` to an arbitrary-precision untyped `int`, and `fbits` reinterprets 32- or 64-bit bit strings as floats.

## Variables and blocks

Builtins and user definitions share the same lexical namespace. Identifiers may contain letters, digits, underscores, and operator symbols (excluding whitespace, `{ } ( ) : $ # " ' , ;`, and `//`, and may not start with `0`–`9` or `=` except `==`...):

- `:=name` pops the top of the stack and declares (or redeclares) `name` in the current lexical scope. `:=(a b ...)` destructures multiple stack items in push order (`a` receives the deepest, rightmost name receives the top).
- `=name` pops the top of the stack and updates an existing `name` in the nearest enclosing lexical scope (errors if undeclared). `=(a b ...)` updates multiple variables in push order.
- `name` invokes `name` if it is a block or builtin, or pushes its value onto the stack if it is a number or bit string.
- `'name` pushes the value of `name` directly onto the stack without invoking it (Lisp-style quoting for blocks and builtins, e.g. `'+` or `'dup`).
- `@(args)` and `name(args)` pop/look up the callable, evaluate `args` left-to-right onto the stack, and invoke it (equivalent to `args { ... } @` / `args name`).
- `{ ... }` defines a block closure capturing its enclosing lexical scope without executing it yet. Tail calls (`@`, `)`, `@?`, or tail `name`) reuse the current call frame.

### Builtin variables

| Variable | Aliases | Description |
| -------- | ------- | ----------- |
| `$#`     |         | Current stack depth (as an untyped `int`). |
| `$_`     |         | The currently executing block (for anonymous recursion). |
| `$^`     |         | Return handle for the currently executing block (save as `$^ :=ret` to unwind nested `@?`/`while`). |

## Constants

Defined in [stdlib.bits](stdlib.bits):

| Constant        | Value                      |
| --------------- | -------------------------- |
| `false`         | `0`                        |
| `true`          | `1`                        |
| `i64min`        | `-9223372036854775808`     |
| `i64max`        | `9223372036854775807`      |
| `u64min`        | `0`                        |
| `u64max`        | `18446744073709551615`     |
| `i32min`        | `-2147483648`              |
| `i32max`        | `2147483647`               |
| `u32min`        | `0`                        |
| `u32max`        | `4294967295`               |
| `i16min`        | `-32768`                   |
| `i16max`        | `32767`                    |
| `u16min`        | `0`                        |
| `u16max`        | `65535`                    |
| `i8min`         | `-128`                     |
| `i8max`         | `127`                      |
| `u8min`         | `0`                        |
| `u8max`         | `255`                      |
| `f64minnorm`    | `2.2250738585072014e-308`  |
| `f64minsubnorm` | `5e-324`                   |
| `f64min`        | `-1.7976931348623157e+308` |
| `f64max`        | `1.7976931348623157e+308`  |
| `f32minnorm`    | `1.1754944e-38`            |
| `f32minsubnorm` | `1e-45`                    |
| `f32min`        | `-3.4028235e+38`           |
| `f32max`        | `3.4028235e+38`            |

## Commands

| Command | Aliases         | Description                                                           |
| ------- | --------------- | --------------------------------------------------------------------- |
| `<<`    |                 | Left shift (floats: multiply by $2^n$; `bitstr`: zero-pads and widens by `n`). |
| `>>`    |                 | Right shift (floats: divide by $2^n$; `bitstr`: drops the low `n` bits).      |
| `==`    |                 | Equal (`1` if true, `0` if false).                                    |
| `!=`    |                 | Not equal (`1` if true, `0` if false).                                |
| `<`     |                 | Less than (`1` if true, `0` if false).                                |
| `<=`    |                 | Less than or equal (`1` if true, `0` if false).                       |
| `>`     |                 | Greater than (`1` if true, `0` if false).                             |
| `>=`    |                 | Greater than or equal (`1` if true, `0` if false).                    |
| `**`    |                 | Exponentiation.                                                       |
| `*`     |                 | Multiplication.                                                       |
| `/`     |                 | Division.                                                             |
| `%`     | `mod`           | Remainder of division (`mod` alias in `stdlib.bits`).                 |
| `-`     |                 | Subtraction.                                                          |
| `+`     |                 | Addition.                                                             |
| `++`    |                 | Concatenate two bit strings.                                          |
| `neg`   |                 | Arithmetic negation.                                                  |
| `^`     |                 | Bitwise xor.                                                          |
| `\|`    |                 | Bitwise or.                                                           |
| `&`     |                 | Bitwise and.                                                          |
| `~`     |                 | Bitwise not.                                                          |
| `i8`    |                 | Convert to signed 8 bit integer.                                      |
| `i16`   |                 | Convert to signed 16 bit integer.                                     |
| `i32`   |                 | Convert to signed 32 bit integer.                                     |
| `i64`   |                 | Convert to signed 64 bit integer.                                     |
| `u8`    |                 | Convert to unsigned 8 bit integer.                                    |
| `u16`   |                 | Convert to unsigned 16 bit integer.                                   |
| `u32`   |                 | Convert to unsigned 32 bit integer.                                   |
| `u64`   |                 | Convert to unsigned 64 bit integer.                                   |
| `int`   |                 | Convert number (truncating finite floats toward zero) or `bitstr` to arbitrary-width untyped `int`. |
| `f32`   |                 | Convert to 32 bit float.                                              |
| `f64`   |                 | Convert to 64 bit float.                                              |
| `bits`  |                 | Convert input to bits (`Num` stays unsigned `Num`).                   |
| `fbits` | `floatfrombits` | Convert bit input (`Num` or 32/64-bit `bitstr`) to a float.           |
| `::`    | `bstr`          | Convert input to `bitstr` (`:: N` extracts high `N` bits; `bstr` in `stdlib.bits`). |
| `len`   |                 | Bit width of a `bitstr` as `int`.                                     |
| `slice` | `::N`, `:hi:len`| `x hi n slice`: extract `n` bits from 1-based LSB index `hi` down (`::N` = high `N`). |
| `zext`  | `:N`            | `bs w zext`: zero-extend or truncate `bs` (low `w` bits) to `w` bits. |
| `sext`  |                 | `bs w sext`: sign-extend or truncate `bs` to `w` bits.                |
| `print` | `p`             | Concisely print the value at the top of the stack.                    |
| `dump`  | `d`             | Verbosely print all values in the stack.                              |
| `list`  | `ls`, `l`       | Concisely print all values in the stack.                              |
| `{`     |                 | Start a block.                                                        |
| `}`     |                 | End a block.                                                          |
| `@`     | `call`          | Pop and execute a callable (`*Block` or builtin).                     |
| `@(...)`|                 | Pop a callable, evaluate `...` onto the stack, and invoke it.         |
| `@?`    |                 | Pop callable and value; execute if non-zero (for `bitstr`, any bit set). |

## Standard library (`stdlib.bits`)

[stdlib.bits](stdlib.bits) is embedded into the binary and loaded by default (disable with `-s=false`). Some loop-heavy stdlib functions (`popcount`, `bitlen`, `clz`, `ctz`, `bswap*`, `bitrev`, `bpopcount`, `bclz`, `bctz`, `fdec`) are backed by fast Go implementations injected at startup when stdlib is enabled:

| Function    | Stack / Arguments       | Description                                                         |
| ----------- | ----------------------- | ------------------------------------------------------------------- |
| `@!`        | `x { block } @! `       | Execute `block` if `x` is falsy (`0` or all-zero `bitstr`).         |
| `!`         | `x !` / `x not`         | Logical NOT (`1` if falsy, `0` otherwise).                          |
| `do_n`      | `n { block } do_n`      | Execute `block` `n` times.                                          |
| `while`     | `{ cond } { block } while` | Execute `block` repeatedly while `cond` is non-zero.             |
| `ifelse`    | `c { t } { e } ifelse`  | Execute `t` if `c` is truthy, otherwise execute `e`.                |
| `drop`      | `x drop`                | Drop the top item from the stack.                                   |
| `dup`       | `x dup` / `x .`         | Duplicate the top item on the stack.                                |
| `swap`      | `a b swap`              | Swap the top two items on the stack.                                |
| `over`      | `a b over`              | Duplicate the second item onto the top (`a b a`).                   |
| `rot`       | `a b c rot`             | Rotate the top three items left (`b c a`).                          |
| `nip`       | `a b nip`               | Drop the second item (`b`).                                         |
| `tuck`      | `a b tuck`              | Copy the top item below the second (`b a b`).                       |
| `clear`     | `clear`                 | Drop all values from the stack.                                     |
| `empty`     | `empty`                 | Push an empty sequence generator.                                   |
| `cons`      | `x gen cons`            | Prepend `x` to sequence `gen`.                                      |
| `slurp`     | `slurp`                 | Pop all items on the stack into a sequence (preserving push order). |
| `slurp_n`   | `n slurp_n`             | Pop top `n` items from the stack into a sequence.                   |
| `seq`       | `{ ... } seq`           | Execute block and return its pushed items as a sequence.            |
| `range`     | `lo hi range`           | Lazy half-open integer sequence `[lo, hi)`.                         |
| `nats`      | `start nats`            | Infinite lazy integer sequence starting at `start`.                 |
| `map`       | `gen { fn } map`        | Lazily transform each element of `gen` with `fn`.                   |
| `filter`    | `gen { pred } filter`   | Lazily keep elements of `gen` matching `pred`.                      |
| `take`      | `gen n take`            | Lazily take at most `n` elements from `gen`.                        |
| `skip`      | `gen n skip`            | Lazily drop the first `n` elements of `gen`.                        |
| `zip`       | `a b zip`               | Lazily pair elements of `a` and `b` as two-item blocks `{ 'x 'y }`. |
| `chain`     | `a b chain`             | Lazily concatenate `a` followed by `b`.                             |
| `each`      | `gen { body } each`     | Execute `body` with each element of `gen` pushed onto the stack.    |
| `reduce`    | `gen init { op } reduce`| Fold elements of `gen` from `init` using `op`.                      |
| `sum`       | `gen sum`               | Sum all elements of `gen` (`0` if empty).                           |
| `prod`      | `gen prod`              | Multiply all elements of `gen` (`1` if empty).                      |
| `avg`       | `gen avg`               | Arithmetic mean of `gen` (`0` if empty).                            |
| `count`     | `gen count`             | Count elements in `gen`.                                            |
| `any`       | `gen { pred } any`      | `1` if any element of `gen` satisfies `pred` (`0` otherwise).       |
| `all`       | `gen { pred } all`      | `1` if all elements of `gen` satisfy `pred` (`0` otherwise).        |
| `spread`    | `gen spread`            | Push all elements of `gen` onto the stack.                          |
| `abs`       | `x abs`                 | Absolute value of `x`.                                              |
| `cmp`       | `a b cmp`               | `-1` if `a < b`, `0` if `a == b`, `1` if `a > b`.                   |
| `min`       | `a b min`               | Smaller of `a` and `b`.                                             |
| `max`       | `a b max`               | Larger of `a` and `b`.                                              |
| `mod`       | `a b mod`               | Remainder of division (alias for `%`).                              |
| `gcd`       | `a b gcd`               | Greatest common divisor of `a` and `b`.                             |
| `fact`      | `n fact`                | Factorial `n!`.                                                     |
| `bs_ucmp`   | `a b bs_ucmp`           | Unsigned numeric comparison across bit strings (`-1`, `0`, `1`).    |
| `popcount`  | `x popcount`            | Count set bits in `x`.                                              |
| `parity`    | `x parity`              | `1` if `popcount(x)` is odd, `0` if even.                           |
| `mask`      | `n mask`                | Bitmask with the lowest `n` bits set.                               |
| `bitlen`    | `x bitlen`              | Minimum number of bits to represent unsigned `x`.                   |
| `clz`       | `x clz`                 | Count leading zero bits in 64-bit representation.                   |
| `ctz`       | `x ctz`                 | Count trailing zero bits (`64` for `0`).                            |
| `rotl`      | `x k rotl`              | Rotate 64-bit `x` left by `k` bits.                                 |
| `rotr`      | `x k rotr`              | Rotate 64-bit `x` right by `k` bits.                                |
| `bswap16`   | `x bswap16`             | Swap byte order of low 16 bits as `uint16`.                         |
| `bswap32`   | `x bswap32`             | Swap byte order of low 32 bits as `uint32`.                         |
| `bswap64`   | `x bswap64`             | Swap byte order of 64 bits as `uint64` (alias: `bswap`).            |
| `bitrev`    | `x bitrev`              | Reverse all 64 bits.                                                |
| `hi`        | `x n hi`                | Top (most significant) `n` bits of `x`.                             |
| `lo`        | `x n lo`                | Bottom (least significant) `n` bits of `x`.                         |
| `split`     | `bs k split`            | Split `bitstr` into upper bits and low `k` bits.                    |
| `repeat`    | `bs n repeat`           | Concatenate `n` copies of `bitstr` `bs`.                            |
| `bpopcount` | `bs bpopcount`          | Count set bits in `bitstr` `bs`.                                    |
| `bclz`      | `bs bclz`               | Count leading zero bits in `bitstr` `bs`.                           |
| `bctz`      | `bs bctz`               | Count trailing zero bits in `bitstr` `bs`.                          |
| `brotl`     | `bs k brotl`            | Rotate `bitstr` `bs` left by `k` bits.                              |
| `brotr`     | `bs k brotr`            | Rotate `bitstr` `bs` right by `k` bits.                             |
| `bbitrev`   | `bs bbitrev`            | Reverse all bits in `bitstr` `bs`.                                  |
| `bstr`      | `x bstr`                | Convert input to `bitstr` (alias for `::`).                         |
| `at`        | `x i at`                | Get bit at 1-based LSB index `i` (`0` or `1`).                      |
| `is_bitstr` | `x is_bitstr`           | `1` if `x` is a `bitstr`, `0` otherwise.                            |
| `is_float`  | `x is_float`            | `1` if `x` is `float32` or `float64`, `0` otherwise.                |
| `succ`      | `x succ` (`after`, `next`) | Next representable value toward +inf.                            |
| `pred`      | `x pred` (`before`, `prev`) | Previous representable value toward -inf.                       |
| `ulp`       | `x ulp`                 | Unit in the last place (`1` for integers and bit strings).          |
| `f32parts`  | `x f32parts`            | Split `float32` into `(sign[1], exp[8], man[23])` bit strings.      |
| `f32join`   | `s e m f32join`         | Assemble `(sign, exp, man)` bit strings into a `float32`.           |
| `f64parts`  | `x f64parts`            | Split `float64` into `(sign[1], exp[11], man[52])` bit strings.     |
| `f64join`   | `s e m f64join`         | Assemble `(sign, exp, man)` bit strings into a `float64`.           |
| `fdec`      | `x fdec`                | Split finite float into shortest round-trip `(sign, exp10, mantissa)`.|
| `decinf_enc`| `x decinf_enc`          | Encode float/int into order-preserving `decimalInfinite` bit string.|
