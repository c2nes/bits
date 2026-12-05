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

## Variables and blocks

- `=name` pops the top of the stack and stores it in `name` on the current call frame (`name` matches `[0-9A-Za-z_]+`).
- `$name` pushes the value of `name`, searching from the innermost call frame outward.
- `@name` is shorthand for `$name @` (pushes and executes a block variable).
- `{ ... }` defines a block value on the stack without executing it. Tail calls (`@`, `@=`, `@!`, `@<`, `@>` as the last token in a block) reuse the current frame.

### Builtin variables

| Variable | Aliases | Description |
| -------- | ------- | ----------- |
| `$#`     |         | Current stack depth (as an untyped `uint64`). |
| `$_`     | `$this` | The currently executing block (for anonymous recursion). |

## Constants

| Constant        | Value                      |
| --------------- | -------------------------- |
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
| `<<`    |                 | Left shift. For floats interpreted as multiplication by a power of 2. |
| `>>`    |                 | Right shift. For floats interpreted as division by a power of 2.      |
| `**`    |                 | Exponentiation.                                                       |
| `*`     |                 | Multiplication.                                                       |
| `/`     |                 | Division.                                                             |
| `-`     |                 | Subtraction.                                                          |
| `+`     |                 | Addition.                                                             |
| `!`     | `neg`           | Negation.                                                             |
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
| `f32`   |                 | Convert to 32 bit float.                                              |
| `f64`   |                 | Convert to 64 bit float.                                              |
| `bits`  |                 | Convert input to bits.                                                |
| `fbits` | `floatfrombits` | Convert bit input to a float.                                         |
| `succ`  | `after`, `next` | Next representable value toward +inf.                                 |
| `pred`  | `before`, `prev`| Previous representable value toward -inf.                             |
| `ulp`   |                 | Unit in the last place (`1` for integers).                            |
| `drop`  |                 | Drop the entry at the top of the stack.                               |
| `dup`   | `.`             | Duplicate the entry at the top of the stack.                          |
| `swap`  | `%`, `x`        | Swap the two elements at the top of the stack.                        |
| `print` | `p`             | Concisely print the value at the top of the stack.                    |
| `dump`  | `d`             | Verbosely print all values in the stack.                              |
| `list`  | `ls`, `l`       | Concisely print all values in the stack.                              |
| `{`     |                 | Start a block.                                                        |
| `}`     |                 | End a block.                                                          |
| `@`     | `call`          | Pop and execute a block.                                              |
| `@=`    |                 | Pop block and number; execute block if number `== 0`.                 |
| `@!`    |                 | Pop block and number; execute block if number `!= 0`.                 |
| `@<`    |                 | Pop block and number; execute block if number `< 0`.                  |
| `@>`    |                 | Pop block and number; execute block if number `> 0`.                  |

## Standard library (`stdlib.bits`)

[stdlib.bits](stdlib.bits) defines additional helper functions that can be loaded from `rc.bits`:

| Function    | Stack / Arguments       | Description                                                         |
| ----------- | ----------------------- | ------------------------------------------------------------------- |
| `@do_n`     | `n { block } @do_n`     | Execute `block` `n` times.                                          |
| `@while`    | `x { block } @while`    | Execute `block` repeatedly until the top of the stack is `0`.       |
| `@ifelse`   | `c { t } { e } @ifelse` | Execute `t` if `c != 0`, otherwise execute `e`.                     |
| `@over`     | `a b @over`             | Duplicate the second item onto the top (`a b a`).                   |
| `@rot`      | `a b c @rot`            | Rotate the top three items left (`b c a`).                          |
| `@nip`      | `a b @nip`              | Drop the second item (`b`).                                         |
| `@tuck`     | `a b @tuck`             | Copy the top item below the second (`b a b`).                       |
| `@clear`    | `@clear`                | Drop all values from the stack.                                     |
| `@sum`      | `@sum`                  | Sum all values on the stack (`0` if empty).                         |
| `@prod`     | `@prod`                 | Multiply all values on the stack (`1` if empty).                    |
| `@avg`      | `@avg`                  | Arithmetic mean of all values on the stack (`0` if empty).          |
| `@abs`      | `x @abs`                | Absolute value of `x`.                                              |
| `@min`      | `a b @min`              | Smaller of `a` and `b`.                                             |
| `@max`      | `a b @max`              | Larger of `a` and `b`.                                              |
| `@mod`      | `a b @mod`              | Remainder of integer division `a / b`.                              |
| `@gcd`      | `a b @gcd`              | Greatest common divisor of `a` and `b`.                             |
| `@fact`     | `n @fact`               | Factorial `n!`.                                                     |
| `@fib`      | `n @fib`                | Compute the `n`th Fibonacci number.                                 |
| `@popcount` | `x @popcount`           | Count set bits in `x`.                                              |
| `@parity`   | `x @parity`             | `1` if `popcount(x)` is odd, `0` if even.                           |
| `@mask`     | `n @mask`               | Bitmask with the lowest `n` bits set.                               |
| `@bitlen`   | `x @bitlen`             | Minimum number of bits to represent unsigned `x`.                   |
| `@clz`      | `x @clz`                | Count leading zero bits in 64-bit representation.                   |
| `@ctz`      | `x @ctz`                | Count trailing zero bits (`64` for `0`).                            |
| `@rotl`     | `x k @rotl`             | Rotate 64-bit `x` left by `k` bits.                                 |
| `@rotr`     | `x k @rotr`             | Rotate 64-bit `x` right by `k` bits.                                |
| `@bswap16`  | `x @bswap16`            | Swap byte order of low 16 bits as `uint16`.                         |
| `@bswap32`  | `x @bswap32`            | Swap byte order of low 32 bits as `uint32`.                         |
| `@bswap64`  | `x @bswap64`            | Swap byte order of 64 bits as `uint64` (alias: `@bswap`).           |
| `@bitrev`   | `x @bitrev`             | Reverse all 64 bits.                                                |
