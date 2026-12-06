package main

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// floatEquals compares two floats for approximate equality.
func floatEquals(a, b float64) bool {
	const tolerance = 1e-9
	return math.Abs(a-b) < tolerance
}

func TestRun(t *testing.T) {
	testCases := []struct {
		name          string
		script        string
		expectedStack []any
		expectedErr   string
	}{
		// Basic Arithmetic
		{"add", "2 3 +", []any{uint64(5)}, ""},
		{"subtract", "5 2 -", []any{uint64(3)}, ""},
		{"multiply", "3 4 *", []any{uint64(12)}, ""},
		{"divide", "10 2 /", []any{uint64(5)}, ""},
		{"exponent", "2 8 **", []any{uint64(256)}, ""},

		// Number Bases
		{"hex add", "0x10 0x20 +", []any{uint64(0x30)}, ""},
		{"bin add", "0b10 0b11 +", []any{uint64(5)}, ""},
		{"hex float", "0x1.999999999999ap-4", []any{float64(0.1)}, ""},
		{"bin float", "0b1.1001100110011001100110011001101p-4", []any{float64(0.1)}, ""},

		// Floating Point & Mixed
		{"float add", "1.5 2.5 +", []any{float64(4.0)}, ""},
		{"mixed add", "10 1.5 +", []any{float64(11.5)}, ""},

		// Stack Manipulation
		{"dup", "1 2 dup", []any{uint64(1), uint64(2), uint64(2)}, ""},
		{"swap", "1 2 swap", []any{uint64(2), uint64(1)}, ""},
		{"drop", "1 2 drop", []any{uint64(1)}, ""},

		// Type Conversions
		{"i32 conv", "3.14 i32", []any{int32(3)}, ""},
		{"u8 conv", "255 u8", []any{uint8(255)}, ""},
		{"f64 conv", "10 i32 f64", []any{float64(10)}, ""},

		// Bitwise Operations
		{"and", "0x0f 0xf0 &", []any{uint64(0)}, ""},
		{"or", "0x0f 0xf0 |", []any{uint64(0xff)}, ""},
		{"xor", "0x55 0xff ^", []any{uint64(0xaa)}, ""},
		{"not", "0xffffffffffffffff ~", []any{uint64(0)}, ""},
		{"shl", "1 8 <<", []any{uint64(256)}, ""},
		{"shr", "256 4 >>", []any{uint64(16)}, ""},

		// Unary Operations
		{"negate", "10 !", []any{int64(-10)}, ""},

		// Float/Bits Conversion
		{"bits", "1.0 f64 bits", []any{uint64(0x3ff0000000000000)}, ""},
		{"fbits", "0x3ff0000000000000 fbits", []any{float64(1.0)}, ""},

		// Comments
		{"comment", "1 2 + # comment", []any{uint64(3)}, ""},
		{"line comment", "// ignore this\n" + "5 5 +", []any{uint64(10)}, ""},
		{"trailing comment no space", "3.141592:=pi// Pi\npi", []any{float64(3.141592)}, ""},

		// Edge Cases & Errors
		{"stack underflow", "1 +", nil, "runtime error: index out of range"},
		{"undefined var", "1 foo", nil, `no such var: "foo"`},
		{"division by zero", "1 0 /", nil, "runtime error: integer divide by zero"},
		{"float division by zero", "1.0 0.0 /", []any{math.Inf(1)}, ""},
		{"uint8 overflow", "255 u8 1 +", []any{uint8(0)}, ""},
		{"int32 overflow", "0x7fffffff i32 1 +", []any{int32(math.MinInt32)}, ""},

		// Builtin stack depth variable ($#)
		{"depth empty", "$#", []any{uint64(0)}, ""},
		{"depth non-empty", "10 20 30 $#", []any{uint64(10), uint64(20), uint64(30), uint64(3)}, ""},
		{"depth in block", "1 2 { $# } @", []any{uint64(1), uint64(2), uint64(2)}, ""},
		{"depth with trailing comment", "1 2 $# # comment", []any{uint64(1), uint64(2), uint64(2)}, ""},

		// Comparisons (==, !=, <, <=, >, >=)
		{"eq true", "5 5 ==", []any{uint64(1)}, ""},
		{"eq false", "5 6 ==", []any{uint64(0)}, ""},
		{"eq int uint", "-1 1 ==", []any{uint64(0)}, ""},
		{"eq int uint same", "5 i32 5 u8 ==", []any{uint64(1)}, ""},
		{"eq float int precision", "0x20000000000000 f64 0x20000000000001 ==", []any{uint64(0)}, ""},
		{"ne true", "5 6 !=", []any{uint64(1)}, ""},
		{"ne false", "5 5 !=", []any{uint64(0)}, ""},
		{"lt uints", "3 5 <", []any{uint64(1)}, ""},
		{"lt int vs uint", "-1 1 <", []any{uint64(1)}, ""},
		{"lt u64max", "0xffffffffffffffff 1 - 0xffffffffffffffff <", []any{uint64(1)}, ""},
		{"lt i64min i64max", "0x8000000000000000 i64 0x7fffffffffffffff i64 <", []any{uint64(1)}, ""},
		{"le equal", "5 5 <=", []any{uint64(1)}, ""},
		{"le false", "6 5 <=", []any{uint64(0)}, ""},
		{"gt true", "5 3 >", []any{uint64(1)}, ""},
		{"ge equal", "5 5 >=", []any{uint64(1)}, ""},
		{"nan eq", "0.0 0.0 / dup ==", []any{uint64(0)}, ""},
		{"nan ne", "0.0 0.0 / dup !=", []any{uint64(1)}, ""},
		{"nan lt", "0.0 0.0 / 1 <", []any{uint64(0)}, ""},
		{"nan le", "0.0 0.0 / 1 <=", []any{uint64(0)}, ""},
		{"nan gt", "0.0 0.0 / 1 >", []any{uint64(0)}, ""},
		{"nan ge", "0.0 0.0 / 1 >=", []any{uint64(0)}, ""},

		// Conditional execution (@=, @!, @<, @>)
		{"execute eq true", "0 { 42 } @=", []any{uint64(42)}, ""},
		{"execute eq false", "1 { 42 } @=", []any{}, ""},
		{"execute ne zero", "0 { 42 } @!", []any{}, ""},
		{"execute ne positive", "5 { 42 } @!", []any{uint64(42)}, ""},
		{"execute ne negative", "-5 { 42 } @!", []any{uint64(42)}, ""},
		{"execute ne int64 min", "0x8000000000000000 i64 { 42 } @!", []any{uint64(42)}, ""},
		{"execute ne loop", "-3 { dup 1 + dup $_ @! } @", []any{int64(-3), int64(-2), int64(-1), int64(0)}, ""},

		// Call syntax (@(...), name(...)) & unified builtins
		{"anon call with args", "{ - } @(10 3)", []any{uint64(7)}, ""},
		{"anon call zero args", "{ 42 } @()", []any{uint64(42)}, ""},
		{"named call with args", "{ - } :=sub sub(10 3)", []any{uint64(7)}, ""},
		{"named call zero args", "{ 42 } :=f f()", []any{uint64(42)}, ""},
		{"partial call on stack", "{ - } :=sub 10 sub(3)", []any{uint64(7)}, ""},
		{"nested calls", "{ - } :=sub { + } :=add sub(add(10 5) 3)", []any{uint64(12)}, ""},
		{"args see existing f var", "99 :=f { + } :=add add(f 1)", []any{uint64(100)}, ""},
		{"nested call inside block", "{ - } :=sub { sub(10 3) } @", []any{uint64(7)}, ""},
		{"quote builtin and execute", "1 2 $+ @", []any{uint64(3)}, ""},
		{"call builtin with parens", "+(1 2)", []any{uint64(3)}, ""},
		{"call conversion with parens", "u8(255)", []any{uint8(255)}, ""},
		{"call builtin conditional op", "@=(0 { 42 })", []any{uint64(42)}, ""},
		{"builtin conditional target", "0 { 1 2 } @= +", []any{uint64(3)}, ""},
		{"builtin conditional op", "0 $dup @= 9", nil, "runtime error: index out of range"},
		{"self eval num var", "42 :=v v $v +", []any{uint64(84)}, ""},
		{"self eval bitstr var", "b:101 :=bs bs len", []any{uint64(3)}, ""},
		{"symbolic ident", "{ 1 + } :=inc! inc!(41)", []any{uint64(42)}, ""},
		{"arrow symbolic ident", "{ 1 + } :=->inc ->inc(4)", []any{uint64(5)}, ""},
		{"longest ident prefix", "{ 10 } :=a { 20 } :=ab a ab", []any{uint64(10), uint64(20)}, ""},
		{"x is normal variable", "10 20 :=x x", []any{uint64(10), uint64(20)}, ""},
		{"non-callable execute errors", "5 @", nil, "not callable"},
		{"unexpected close paren", ")", nil, "unexpected )"},
		{"unclosed call", "{ + } @(1 2", nil, "unclosed call"},

		// Lexical scoping, declarations (:=), updates (=), & closures
		{"lexical vs dynamic", "10 :=x { x } :=f { 99 :=x f } @", []any{uint64(10)}, ""},
		{"closure factory", "{ :=x { x + } } :=make_adder make_adder(10) :=add10 make_adder(20) :=add20 add10(5) add20(5)", []any{uint64(15), uint64(25)}, ""},
		{"closure with $_ recursion", "{ :=step 0 3 { :=n step + n 1 - dup $_ @> } @ drop } :=run_sum run_sum(10)", []any{uint64(30)}, ""},
		{"update outer var in block", "10 :=x { 20 =x } @ x", []any{uint64(20)}, ""},
		{"shadow outer var with :=", "10 :=x { 20 :=x x } @ x", []any{uint64(20), uint64(10)}, ""},
		{"stateful counter closure", "{ 0 :=c { c 1 + =c c } } :=make_counter make_counter :=c1 make_counter :=c2 c1 c1 c2 c1", []any{uint64(1), uint64(2), uint64(1), uint64(3)}, ""},
		{"redeclare in same scope", "10 :=x 20 :=x x", []any{uint64(20)}, ""},
		{"update undeclared var fails", "10 =missing", nil, `no such var: "missing"`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var stack Stack
			vars := make(map[string]any)
			input := stringInput(tc.script)
			_, err := run(&stack, vars, input)
			assertRunResult(t, &stack, err, tc.expectedStack, tc.expectedErr)
		})
	}
}

func assertRunResult(t *testing.T, stack *Stack, err error, expectedStack []any, expectedErr string) {
	t.Helper()
	if expectedErr != "" {
		if err == nil {
			t.Fatalf("expected error %q, but got none", expectedErr)
		}
		if !strings.Contains(err.Error(), expectedErr) {
			t.Fatalf("expected error to contain %q, but got %q", expectedErr, err.Error())
		}
		return
	}

	if err != nil && err != io.EOF {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(expectedStack) != stack.Len() {
		t.Fatalf("expected stack length %d, but got %d. Stack: %s", len(expectedStack), stack.Len(), stack.List())
	}

	for i, expected := range expectedStack {
		got := stack.s[i]
		if num, ok := got.(Num); ok {
			got = num.val
		}
		if bsexp, ok := expected.(BitString); ok {
			if bsgot, ok2 := got.(BitString); ok2 {
				if !bsexp.Equals(bsgot) {
					t.Errorf("stack item %d: expected %s, but got %s", i, bsexp.Short(), bsgot.Short())
				}
			} else {
				t.Errorf("stack item %d: expected BitString, but got %T", i, got)
			}
		} else if fexp, ok := expected.(float64); ok {
			if fgot, ok2 := got.(float64); ok2 {
				if math.IsNaN(fexp) {
					if !math.IsNaN(fgot) {
						t.Errorf("stack item %d: expected NaN, but got %v", i, fgot)
					}
				} else if math.IsInf(fexp, 0) {
					if fexp != fgot {
						t.Errorf("stack item %d: expected %v, but got %v", i, fexp, fgot)
					}
				} else if !floatEquals(fexp, fgot) {
					t.Errorf("stack item %d: expected %v, but got %v", i, fexp, fgot)
				}
			} else {
				t.Errorf("stack item %d: expected type float64, but got %T", i, got)
			}
		} else if !reflect.DeepEqual(expected, got) {
			t.Errorf("stack item %d: expected %v (%T), but got %v (%T)", i, expected, expected, got, got)
		}
	}
}

func runWithStdlib(t *testing.T, testCases []struct {
	name          string
	script        string
	expectedStack []any
}) {
	t.Helper()
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var stack Stack
			vars := make(map[string]any)
			if err := loadStdlib(&stack, vars); err != nil {
				t.Fatalf("failed to load stdlib.bits: %v", err)
			}

			_, err := run(&stack, vars, stringInput(tc.script))
			assertRunResult(t, &stack, err, tc.expectedStack, "")
		})
	}
}

func TestStdlibAliasesAndConstants(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"dup alias", "1 2 .", []any{uint64(1), uint64(2), uint64(2)}},
		{"swap alias", "1 2 %", []any{uint64(2), uint64(1)}},
		{"neg alias", "10 neg", []any{int64(-10)}},
		{"call alias", "{ 7 } call", []any{uint64(7)}},
		{"int8 max", "i8max", []any{int8(math.MaxInt8)}},
		{"int32 overflow", "i32max 1 +", []any{int32(math.MinInt32)}},
		{"lt u64max", "u64max 1 - u64max <", []any{uint64(1)}},
		{"lt i64min i64max", "i64min i64max <", []any{uint64(1)}},
		{"execute ne int64 min", "i64min { 42 } @!", []any{uint64(42)}},
		{"f32max", "f32max", []any{float32(math.MaxFloat32)}},
		{"f64minnorm", "f64minnorm", []any{float64(0x1p-1022)}},
	})
}

func TestStdlibSum(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"empty stack", "sum", []any{uint64(0)}},
		{"single value", "42 sum", []any{uint64(42)}},
		{"single float32", "1.5 f32 sum", []any{float32(1.5)}},
		{"multiple ints", "1 2 3 4 5 sum", []any{uint64(15)}},
		{"negative ints", "10 -3 -2 sum", []any{int64(5)}},
		{"mixed int and float", "1 2.5 3 sum", []any{float64(6.5)}},
		{"typed int32", "10 i32 20 i32 30 i32 sum", []any{int32(60)}},
		{"inside do_n", "3 { 1 2 sum } do_n", []any{uint64(9)}},
	})
}

func TestStdlibWhile(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"zero iterations", "0 :=i while({ i 0 > } { 1 + })", []any{}},
		{"countdown", "5 :=n while({ n 0 > } { n n 1 - =n })", []any{uint64(5), uint64(4), uint64(3), uint64(2), uint64(1)}},
		{"negative count up", "-3 :=n while({ n 0 < } { n n 1 + =n })", []any{int64(-3), int64(-2), int64(-1)}},
		{"preserves stack below", "99 3 :=n while({ n 0 > } { n 1 - =n })", []any{uint64(99)}},
		{"do_n negative", "99 do_n(-3 { 1 + })", []any{uint64(99)}},
	})
}

func TestStdlibControlAndStack(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"ifelse true", "5 { 10 } { 20 } ifelse", []any{uint64(10)}},
		{"ifelse false", "0 { 10 } { 20 } ifelse", []any{uint64(20)}},
		{"ifelse negative", "-1 { 10 } { 20 } ifelse", []any{uint64(10)}},
		{"over", "1 2 over", []any{uint64(1), uint64(2), uint64(1)}},
		{"rot", "1 2 3 rot", []any{uint64(2), uint64(3), uint64(1)}},
		{"nip", "1 2 nip", []any{uint64(2)}},
		{"tuck", "1 2 tuck", []any{uint64(2), uint64(1), uint64(2)}},
		{"clear", "1 2 3 clear", []any{}},
		{"clear empty", "clear", []any{}},
		{"prod empty", "prod", []any{uint64(1)}},
		{"prod values", "2 3 4 prod", []any{uint64(24)}},
		{"reduce empty", "reduce(99 { + })", []any{uint64(99)}},
		{"reduce bitwise or", "1 2 4 reduce(0 { | })", []any{uint64(7)}},
		{"reduce quoted builtin", "1 2 3 reduce(0 $+)", []any{uint64(6)}},
		{"avg empty", "avg", []any{uint64(0)}},
		{"avg ints", "1 2 avg", []any{float64(1.5)}},
		{"avg three", "10 20 30 avg", []any{float64(20)}},
	})
}

func TestStdlibMath(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"abs positive", "5 abs", []any{uint64(5)}},
		{"abs negative", "-5 abs", []any{int64(5)}},
		{"abs float", "-1.5 abs", []any{float64(1.5)}},
		{"cmp lt", "3 5 cmp", []any{int64(-1)}},
		{"cmp eq", "5 5 cmp", []any{uint64(0)}},
		{"cmp gt", "5 3 cmp", []any{uint64(1)}},
		{"cmp u64max", "u64max 1 - u64max cmp", []any{int64(-1)}},
		{"min uints", "3 5 min", []any{uint64(3)}},
		{"min uints reversed", "5 3 min", []any{uint64(3)}},
		{"min signed", "i64min i64max min", []any{int64(math.MinInt64)}},
		{"min u64max", "u64max u64max 1 - min", []any{uint64(math.MaxUint64 - 1)}},
		{"max uints", "3 5 max", []any{uint64(5)}},
		{"max signed", "-10 -3 max", []any{int64(-3)}},
		{"max u64max", "u64max 1 - u64max max", []any{uint64(math.MaxUint64)}},
		{"max typed i32", "10 i32 20 i32 max", []any{int32(20)}},
		{"mod", "10 3 mod", []any{uint64(1)}},
		{"mod negative", "-10 3 mod", []any{int64(-1)}},
		{"gcd", "48 18 gcd", []any{uint64(6)}},
		{"gcd zero", "48 0 gcd", []any{uint64(48)}},
		{"gcd negative", "-48 18 gcd", []any{int64(6)}},
		{"fact 0", "0 fact", []any{uint64(1)}},
		{"fact 5", "5 fact", []any{uint64(120)}},
	})
}

func TestStdlibPopcount(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"zero", "0 popcount", []any{uint64(0)}},
		{"seven", "7 popcount", []any{uint64(3)}},
		{"power of two", "1 30 << popcount", []any{uint64(1)}},
		{"uint64 max", "u64max popcount", []any{uint64(64)}},
		{"signed int8 -1", "-1 i8 popcount", []any{uint64(8)}},
		{"signed int64 -1", "-1 popcount", []any{uint64(64)}},
		{"float64 1.5", "1.5 popcount", []any{uint64(11)}},
		{"preserves stack below", "99 7 popcount", []any{uint64(99), uint64(3)}},
	})
}

func TestStdlibBitOps(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"parity even", "3 parity", []any{uint64(0)}},
		{"parity odd", "7 parity", []any{uint64(1)}},
		{"mask 0", "0 mask", []any{uint64(0)}},
		{"mask 8", "8 mask", []any{uint64(0xff)}},
		{"mask 64", "64 mask", []any{uint64(math.MaxUint64)}},
		{"bitlen 0", "0 bitlen", []any{uint64(0)}},
		{"bitlen 1", "1 bitlen", []any{uint64(1)}},
		{"bitlen 7", "7 bitlen", []any{uint64(3)}},
		{"bitlen u64max", "u64max bitlen", []any{uint64(64)}},
		{"clz 0", "0 clz", []any{uint64(64)}},
		{"clz 1", "1 clz", []any{uint64(63)}},
		{"clz 7", "7 clz", []any{uint64(61)}},
		{"clz u64max", "u64max clz", []any{uint64(0)}},
		{"ctz 0", "0 ctz", []any{uint64(64)}},
		{"ctz 1", "1 ctz", []any{uint64(0)}},
		{"ctz 12", "12 ctz", []any{uint64(2)}},
		{"ctz 1<<63", "1 63 << ctz", []any{uint64(63)}},
		{"rotl", "0x8000000000000001 1 rotl", []any{uint64(3)}},
		{"rotl 0", "0x1234 0 rotl", []any{uint64(0x1234)}},
		{"rotr", "0x8000000000000001 1 rotr", []any{uint64(0xc000000000000000)}},
		{"rotr 64", "0x1234 64 rotr", []any{uint64(0x1234)}},
		{"bswap16", "0x1234 bswap16", []any{uint16(0x3412)}},
		{"bswap32", "0x12345678 bswap32", []any{uint32(0x78563412)}},
		{"bswap64", "0x0102030405060708 bswap64", []any{uint64(0x0807060504030201)}},
		{"bswap alias", "0x0102030405060708 bswap", []any{uint64(0x0807060504030201)}},
		{"bitrev", "0x8000000000000001 bitrev", []any{uint64(0x8000000000000001)}},
		{"bitrev 0x0f", "0x0f bitrev", []any{uint64(0xf000000000000000)}},
	})
}

func TestStdlibCallSyntax(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"do_n", "0 do_n(5 { 2 + })", []any{uint64(10)}},
		{"ifelse true", "ifelse(5 { 10 } { 20 })", []any{uint64(10)}},
		{"ifelse false", "ifelse(0 { 10 } { 20 })", []any{uint64(20)}},
		{"rotl full", "rotl(0x8000000000000001 1)", []any{uint64(3)}},
		{"rotl chained", "0x8000000000000001 rotl(1)", []any{uint64(3)}},
		{"nested min max", "min(10 max(2 8))", []any{uint64(8)}},
		{"gcd", "gcd(48 18)", []any{uint64(6)}},
		{"do_n lexical no shadow", "10 :=i 0 do_n(3 { i + })", []any{uint64(30)}},
		{"while lexical no shadow", "42 :=block 0 3 :=k while({ k 0 > } { block + k 1 - =k })", []any{uint64(126)}},
		{"ifelse lexical no shadow", "77 :=then ifelse(1 { then } { 0 })", []any{uint64(77)}},
		{"accumulate outer var in do_n", "0 :=total do_n(5 { total 10 + =total }) total", []any{uint64(50)}},
	})
}

func TestStdlibFastPathsMatchPureBits(t *testing.T) {
	cases := []string{
		"0 popcount",
		"-1 i8 popcount",
		"u64max popcount",
		"1.5 popcount",
		"0 bitlen",
		"-1 i8 bitlen",
		"0xdeadbeef bitlen",
		"0 clz",
		"-1 i8 clz",
		"7 clz",
		"0 ctz",
		"-1 i8 ctz",
		"12 ctz",
		"0x1234 bswap16",
		"0x12345678 bswap32",
		"0x0102030405060708 bswap64",
		"0x0102030405060708 bswap",
		"0x0f bitrev",
		"b:101101 bpopcount",
		"b:00101 bclz",
		"b:0000 bclz",
		"b:10100 bctz",
		"b:0000 bctz",
	}
	for _, script := range cases {
		t.Run(script, func(t *testing.T) {
			var pureStack, fastStack Stack
			pureVars := make(map[string]any)
			if _, err := run(&pureStack, pureVars, stringInput(stdlibScript)); err != nil {
				t.Fatalf("pure stdlib load failed: %v", err)
			}
			fastVars := make(map[string]any)
			if err := loadStdlib(&fastStack, fastVars); err != nil {
				t.Fatalf("fast stdlib load failed: %v", err)
			}

			if _, err := run(&pureStack, pureVars, stringInput(script)); err != nil {
				t.Fatalf("pure run(%q) failed: %v", script, err)
			}
			if _, err := run(&fastStack, fastVars, stringInput(script)); err != nil {
				t.Fatalf("fast run(%q) failed: %v", script, err)
			}
			var expected []any
			for _, v := range pureStack.s {
				if n, ok := v.(Num); ok {
					expected = append(expected, n.val)
				} else {
					expected = append(expected, v)
				}
			}
			assertRunResult(t, &fastStack, nil, expected, "")
		})
	}
}

func mustBS(s string) BitString {
	base, bpd := 2, 1
	switch {
	case strings.HasPrefix(strings.ToLower(s), "x:"):
		base, bpd = 16, 4
	case strings.HasPrefix(strings.ToLower(s), "d:"):
		base, bpd = 10, 0
	}
	bs, err := parseBitString(s, base, bpd)
	if err != nil {
		panic(err)
	}
	return bs
}

func TestBitString(t *testing.T) {
	testCases := []struct {
		name          string
		script        string
		expectedStack []any
		expectedErr   string
	}{
		// Literals & width suffixes
		{"empty bin", "b:", []any{mustBS("b:")}, ""},
		{"empty bin width", "b::5", []any{mustBS("b:00000")}, ""},
		{"bin leading zeros", "b:0010_1", []any{mustBS("b:00101")}, ""},
		{"bin padded width", "b:101:5", []any{mustBS("b:00101")}, ""},
		{"bin truncated width", "b:10110:3", []any{mustBS("b:110")}, ""},
		{"hex literal", "x:0f", []any{mustBS("b:00001111")}, ""},
		{"hex width 5", "x:1f:5", []any{mustBS("b:11111")}, ""},
		{"hex 128 bit", "x:0123_4567_89ab_cdef_fedc_ba98_7654_3210 len", []any{uint64(128)}, ""},
		{"empty dec", "d:", []any{mustBS("b:")}, ""},
		{"empty dec width", "d::5", []any{mustBS("b:00000")}, ""},
		{"dec zero", "d:0", []any{mustBS("b:0")}, ""},
		{"dec minimal width", "d:5", []any{mustBS("b:101")}, ""},
		{"dec padded width", "d:5:8", []any{mustBS("b:00000101")}, ""},
		{"dec truncated width", "d:256:8", []any{mustBS("b:00000000")}, ""},
		{"dec underscores", "d:1_000", []any{mustBS("b:1111101000")}, ""},
		{"bin 64 bit stays num", "0b" + strings.Repeat("1", 64), []any{uint64(math.MaxUint64)}, ""},
		{"bin >64 bits auto bitstr", "0b1" + strings.Repeat("0", 64), []any{mustBS("b:1" + strings.Repeat("0", 64))}, ""},
		{"bin >64 leading zeros auto bitstr", "0b" + strings.Repeat("0", 65) + "1", []any{mustBS("b:" + strings.Repeat("0", 65) + "1")}, ""},
		{"hex >64 bits auto bitstr", "0x1" + strings.Repeat("0", 16), []any{mustBS("x:1" + strings.Repeat("0", 16))}, ""},
		{"dec uint64 max stays num", "18446744073709551615", []any{uint64(math.MaxUint64)}, ""},
		{"dec >64 bits auto bitstr", "18446744073709551616", []any{mustBS("b:1" + strings.Repeat("0", 64))}, ""},

		// Equality
		{"eq same", "b:00101 b:00101 ==", []any{uint64(1)}, ""},
		{"eq diff len", "b:01 b:1 ==", []any{uint64(0)}, ""},
		{"ne diff len", "b:01 b:1 !=", []any{uint64(1)}, ""},

		// Bitwise & implicit left-zero padding
		{"not", "b:00101 ~", []any{mustBS("b:11010")}, ""},
		{"and mixed width", "b:1010 b:11 &", []any{mustBS("b:0010")}, ""},
		{"or mixed width", "b:1010 b:11 |", []any{mustBS("b:1011")}, ""},
		{"xor mixed width", "b:1010 b:11 ^", []any{mustBS("b:1001")}, ""},
		{"shl", "b:1011 1 <<", []any{mustBS("b:0110")}, ""},
		{"shr", "b:1011 1 >>", []any{mustBS("b:0101")}, ""},

		// Structural ops (1-based LSB, hi:len)
		{"len", "b:00101 len", []any{uint64(5)}, ""},
		{"concat", "b:1 b:010 ++", []any{mustBS("b:1010")}, ""},
		{"slice low", "b:11010 3 3 slice", []any{mustBS("b:010")}, ""},
		{"slice mid", "b:11010 4 3 slice", []any{mustBS("b:101")}, ""},
		{"slice high", "b:11010 5 2 slice", []any{mustBS("b:11")}, ""},
		{"at lsb", "b:1010 1 at", []any{uint64(0)}, ""},
		{"at msb", "b:1010 4 at", []any{uint64(1)}, ""},
		{"at num", "5 3 at", []any{uint64(1)}, ""},
		{"zext grow", "b:101 6 zext", []any{mustBS("b:000101")}, ""},
		{"zext shrink", "b:11010 3 zext", []any{mustBS("b:010")}, ""},
		{"sext neg", "b:101 8 sext", []any{mustBS("b:11111101")}, ""},
		{"sext pos", "b:0101 8 sext", []any{mustBS("b:00000101")}, ""},

		// Trailing :N, ::N, :hi:len, :: slice & conversion syntax
		{"postfix :N on num", "0b10110:3", []any{mustBS("b:110")}, ""},
		{"postfix :N zero pad on num", "0b101:5", []any{mustBS("b:00101")}, ""},
		{"postfix :N zero pad on bitstr", "b:1001:10", []any{mustBS("b:0000001001")}, ""},
		{"postfix :N space eq on bitstr", "b:1001 :10", []any{mustBS("b:0000001001")}, ""},
		{"postfix :N truncate on bitstr", "b:1001:2", []any{mustBS("b:01")}, ""},
		{"postfix :hi:len directly on bitstr", "b:1001:4:2", []any{mustBS("b:10")}, ""},
		{"postfix ::N on num", "0xdeadbeef u32 ::16", []any{mustBS("x:dead")}, ""},
		{"postfix ::N on f32", "1.5 f32 ::9", []any{mustBS("b:001111111")}, ""},
		{"postfix ::N on bitstr no space", "b:11010::2", []any{mustBS("b:11")}, ""},
		{"postfix ::N on var", "b:11010 :=x $x::3", []any{mustBS("b:110")}, ""},
		{"postfix :: space N is bstr then push", "5 u8 :: 3", []any{mustBS("b:00000101"), uint64(3)}, ""},
		{"postfix :hi:len on hex", "0xdeadbeef:16:8", []any{mustBS("x:be")}, ""},
		{"postfix :hi:len on f32", "1.5 f32 :31:8", []any{mustBS("b:01111111")}, ""},
		{"postfix :hi:len on var", "b:11010 :=x $x:4:3", []any{mustBS("b:101")}, ""},
		{"postfix :hi:len pad past msb", "b:101:5:4", []any{mustBS("b:0010")}, ""},
		{"postfix :N:N pad", "b:101:5:5", []any{mustBS("b:00101")}, ""},
		{"slice pad past msb", "b:101 4 2 slice", []any{mustBS("b:01")}, ""},
		{"slice pad all zero", "b:101 8 2 slice", []any{mustBS("b:00")}, ""},
		{"postfix :: on u8", "5 u8 ::", []any{mustBS("b:00000101")}, ""},
		{"postfix :: on f32", "2.0 f32 ::", []any{mustBS("x:40000000")}, ""},

		// Conversions to/from Num
		{"untyped zero bstr", "0 ::", []any{mustBS("b:0")}, ""},
		{"untyped num bstr", "5 ::", []any{mustBS("b:101")}, ""},
		{"typed num bstr preserves width", "5 u64 ::", []any{mustBS("b:" + strings.Repeat("0", 61) + "101")}, ""},
		{"u8 bstr", "5 u8 bstr", []any{mustBS("b:00000101")}, ""},
		{"f32 bstr", "2.0 f32 bstr", []any{mustBS("x:40000000")}, ""},
		{"to u8", "b:00001111 u8", []any{uint8(15)}, ""},
		{"to i8 sign ext", "b:1111 i8", []any{int8(-1)}, ""},
		{"to i64 sign ext", "b:1111 i64", []any{int64(-1)}, ""},
		{"to f32", "x:40000000 fbits", []any{float32(2.0)}, ""},
		{"to f64", "x:3ff0000000000000 fbits", []any{float64(1.0)}, ""},

		// Arithmetic & Comparisons
		{"add same width", "b:0001 b:0010 +", []any{mustBS("b:0011")}, ""},
		{"add carry grows width", "b:1111 b:0001 +", []any{mustBS("b:10000")}, ""},
		{"sub no borrow", "b:1010 b:0011 -", []any{mustBS("b:0111")}, ""},
		{"sub borrow wraps", "b:0000 b:0001 -", []any{mustBS("b:1111")}, ""},
		{"mul grows width", "b:1111 b:1111 *", []any{mustBS("b:11100001")}, ""},
		{"mul keeps input width", "b:0010 b:0011 *", []any{mustBS("b:0110")}, ""},
		{"div", "b:1111 b:010 /", []any{mustBS("b:0111")}, ""},
		{"exp grows width", "b:10 b:100 **", []any{mustBS("b:10000")}, ""},
		{"exp neg num", "b:101 -1 **", []any{mustBS("b:000")}, ""},
		{"negate", "b:0001 !", []any{mustBS("b:1111")}, ""},
		{"negate zero", "b:0000 !", []any{mustBS("b:0000")}, ""},
		{"succ keeps width", "b:0001 succ", []any{mustBS("b:0010")}, ""},
		{"succ grows width", "b:1111 succ", []any{mustBS("b:10000")}, ""},
		{"pred", "b:0010 pred", []any{mustBS("b:0001")}, ""},
		{"pred wraps", "b:0000 pred", []any{mustBS("b:1111")}, ""},
		{"ulp", "b:0101 ulp", []any{mustBS("b:0001")}, ""},
		{"mixed add untyped", "b:101 1 +", []any{mustBS("b:110")}, ""},
		{"mixed add untyped reversed", "1 b:1111 +", []any{mustBS("b:10000")}, ""},
		{"mixed add overflow uint64", "18446744073709551616 1 +", []any{mustBS("b:1" + strings.Repeat("0", 63) + "1")}, ""},
		{"mixed add typed u8", "b:101 1 u8 +", []any{mustBS("b:00000110")}, ""},
		{"mixed bitwise untyped", "b:101 1 &", []any{mustBS("b:001")}, ""},
		{"cmp lt", "b:0010 b:11 <", []any{uint64(1)}, ""},
		{"cmp mixed", "b:101 6 <", []any{uint64(1)}, ""},
		{"cmp mixed eq same min width", "b:101 5 ==", []any{uint64(1)}, ""},
		{"cmp mixed eq diff width", "b:0101 5 ==", []any{uint64(0)}, ""},
		{"cmp mixed le", "b:0101 5 <=", []any{uint64(1)}, ""},
		{"cmp mixed gt", "10 b:0101 >", []any{uint64(1)}, ""},
		{"cmp mixed ge", "b:0101 5 >=", []any{uint64(1)}, ""},
		{"cond on bitstr zero", "b:000 { 42 } @=", []any{uint64(42)}, ""},
		{"cond on bitstr nonzero", "b:001 { 42 } @!", []any{uint64(42)}, ""},

		// Errors
		{"div by zero", "b:101 b:000 /", nil, "divide by zero"},
		{"slice high oob", "b:101 ::4", nil, "out of range"},
		{"slice len gt hi oob", "b:101 2 3 slice", nil, "out of range"},
		{"at oob", "b:101 4 at", nil, "out of range"},
		{"at zero oob", "b:101 0 at", nil, "out of range"},
		{"fbits bad len", "b:101 fbits", nil, "fbits requires 32 or 64 bits"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var stack Stack
			vars := make(map[string]any)
			_, err := run(&stack, vars, stringInput(tc.script))
			assertRunResult(t, &stack, err, tc.expectedStack, tc.expectedErr)
		})
	}
}

func TestStdlibBitString(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"hi num", "hi(0xdeadbeef u32 16)", []any{mustBS("x:dead")}},
		{"hi bitstr", "hi(b:11010 2)", []any{mustBS("b:11")}},
		{"lo num", "lo(0xdeadbeef u32 16)", []any{mustBS("x:beef")}},
		{"split", "split(b:11010 3)", []any{mustBS("b:11"), mustBS("b:010")}},
		{"repeat", "repeat(b:10 4)", []any{mustBS("b:10101010")}},
		{"bpopcount", "bpopcount(b:101101)", []any{uint64(4)}},
		{"bclz nonzero", "bclz(b:00101)", []any{uint64(2)}},
		{"bclz all zero", "bclz(b:0000)", []any{uint64(4)}},
		{"bctz nonzero", "bctz(b:10100)", []any{uint64(2)}},
		{"bctz all zero", "bctz(b:0000)", []any{uint64(4)}},
		{"brotl", "brotl(b:10110 2)", []any{mustBS("b:11010")}},
		{"brotr", "brotr(b:10110 2)", []any{mustBS("b:10101")}},
		{"bbitrev", "bbitrev(b:11001)", []any{mustBS("b:10011")}},
		{"f32parts", "f32parts(-2.0)", []any{mustBS("b:1"), mustBS("b:10000000"), mustBS("b:" + strings.Repeat("0", 23))}},
		{"f32join", "f32join(b:0 x:80:8 b:0)", []any{float32(2.0)}},
		{"f64parts and join", "f64parts(1.5) f64join", []any{float64(1.5)}},
		{"fact bitstr", "fact(d:21)", []any{mustBS("d:51090942171709440000")}},
		{"gcd bitstr", "gcd(d:100000000000000000000 d:25000000000000000000)", []any{mustBS("d:25000000000000000000")}},
		{"mod bitstr", "mod(b:1010 3)", []any{mustBS("b:0001")}},
	})
}

func TestBitStringPrint(t *testing.T) {
	bs := mustBS("x:0f")
	if got := bs.Short(); got != "b:00001111 (bitstr[8])" {
		t.Errorf("Short() = %q", got)
	}
	out := bs.String()
	for _, want := range []string{"bitstr[8]", "b:00001111", "x:0f", "popcnt  4", "uint    15"} {
		if !strings.Contains(out, want) {
			t.Errorf("String() missing %q:\n%s", want, out)
		}
	}
}

func TestTokenize(t *testing.T) {
	testCases := []struct {
		name           string
		script         string
		expectedTokens []any
		expectedErr    string
	}{
		{
			name:           "basic with comment",
			script:         "1 2 + 0x10 // comment\n-3.14",
			expectedTokens: []any{uint64(1), uint64(2), OpCallVar("+"), uint64(16), float64(-3.14)},
		},
		{
			name:           "multiline with later comment",
			script:         "1 2 +\n// comment\n3 +",
			expectedTokens: []any{uint64(1), uint64(2), OpCallVar("+"), uint64(3), OpCallVar("+")},
		},
		{
			name:           "all operators",
			script:         "<< >> ** * / - + ^ | & ~ ! == != < <= > >=",
			expectedTokens: []any{OpCallVar("<<"), OpCallVar(">>"), OpCallVar("**"), OpCallVar("*"), OpCallVar("/"), OpCallVar("-"), OpCallVar("+"), OpCallVar("^"), OpCallVar("|"), OpCallVar("&"), OpCallVar("~"), OpCallVar("!"), OpCallVar("=="), OpCallVar("!="), OpCallVar("<"), OpCallVar("<="), OpCallVar(">"), OpCallVar(">=")},
		},
		{
			name:           "conditional execute operators",
			script:         "@ @= @! @< @>",
			expectedTokens: []any{OpCallVar("@"), OpCallVar("@="), OpCallVar("@!"), OpCallVar("@<"), OpCallVar("@>")},
		},
		{
			name:           "call syntax",
			script:         "@(1 2) foo(3 4) +(5 6)",
			expectedTokens: []any{OpStartCall, uint64(1), uint64(2), OpEndCall, OpUseVar("foo"), OpStartCall, uint64(3), uint64(4), OpEndCall, OpUseVar("+"), OpStartCall, uint64(5), uint64(6), OpEndCall},
		},
		{
			name:           "variables and symbolic names",
			script:         ":=x =x $x x $+ :=empty? empty? :=pi// Pi",
			expectedTokens: []any{OpDeclVar("x"), OpSetVar("x"), OpUseVar("x"), OpCallVar("x"), OpUseVar("+"), OpDeclVar("empty?"), OpCallVar("empty?"), OpDeclVar("pi")},
		},
		{
			name:           "bitstring tokens",
			script:         "b:01 x:0f:5 d:5:4 :4 ::4 :8:4 :: 4 :: ++ len slice at zext sext bstr",
			expectedTokens: []any{mustBS("b:01"), mustBS("x:0f"), uint64(5), OpZext, mustBS("d:5"), uint64(4), OpZext, uint64(4), OpZext, uint64(4), OpSliceHigh, uint64(8), uint64(4), OpSlice, OpBitStr, uint64(4), OpBitStr, OpCallVar("++"), OpCallVar("len"), OpCallVar("slice"), OpCallVar("at"), OpCallVar("zext"), OpCallVar("sext"), OpCallVar("bstr")},
		},
		{
			name:           "stack depth var with comment",
			script:         "1 $# # comment",
			expectedTokens: []any{uint64(1), OpUseVar("#")},
		},
		{
			name:        "syntax error",
			script:      "1 2 $",
			expectedErr: `syntax error at "$"`,
		},
		{
			name:        "invalid bin digits require whitespace",
			script:      "0b123123",
			expectedErr: `syntax error at "0b123123"`,
		},
		{
			name:        "invalid bin bitstr digits require whitespace",
			script:      "b:12312312",
			expectedErr: `syntax error at "b:12312312"`,
		},
		{
			name:        "invalid hex literal suffix",
			script:      "0x1g",
			expectedErr: `syntax error at "0x1g"`,
		},
		{
			name:        "invalid hex bitstr suffix",
			script:      "x:0fz",
			expectedErr: `syntax error at "x:0fz"`,
		},
		{
			name:        "invalid dec bitstr suffix",
			script:      "d:12a",
			expectedErr: `syntax error at "d:12a"`,
		},
		{
			name:        "invalid dec suffix",
			script:      "12abc",
			expectedErr: `syntax error at "12abc"`,
		},
		{
			name:        "invalid slice suffix",
			script:      "0b101 :4abc",
			expectedErr: `syntax error at ":4abc"`,
		},
		{
			name:           "empty script",
			script:         "",
			expectedTokens: []any{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := tokenize(tc.script)

			if tc.expectedErr != "" {
				if err == nil {
					t.Fatalf("expected error %q, but got none", tc.expectedErr)
				}
				if !strings.Contains(err.Error(), tc.expectedErr) {
					t.Fatalf("expected error to contain %q, but got %q", tc.expectedErr, err.Error())
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(tc.expectedTokens, tokens) {
				t.Errorf("expected tokens %v (%T), but got %v (%T)", tc.expectedTokens, tc.expectedTokens, tokens, tokens)
			}
		})
	}
}

func TestParseHexFloat(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected float64
	}{
		{"simple", "0x1p0", 1.0},
		{"fraction", "0x0.8p0", 0.5},
		{"exponent", "0x1p10", 1024.0},
		{"negative exponent", "0x1p-1", 0.5},
		{"complex", "0x1.8p1", 3.0},
		{"negative", "-0x1p0", -1.0},
		{"from test", "0x1.999999999999ap-4", 0.1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			val, err := parseHex(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			fval, ok := val.(float64)
			if !ok {
				t.Fatalf("expected float64, but got %T", val)
			}
			if !floatEquals(tc.expected, fval) {
				t.Fatalf("expected %f, but got %f", tc.expected, fval)
			}
		})
	}
}

func TestSanitizeArgs(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()

	testCases := []struct {
		name     string
		args     []string
		expected []string
	}{
		{"no args", []string{"bits"}, []string{"bits"}},
		{"flag only", []string{"bits", "-q"}, []string{"bits", "-q"}},
		{"number", []string{"bits", "1"}, []string{"bits", "--", "1"}},
		{"negative number", []string{"bits", "-1"}, []string{"bits", "--", "-1"}},
		{"flag then number", []string{"bits", "-q", "1"}, []string{"bits", "-q", "--", "1"}},
		{"number then flag", []string{"bits", "1", "-q"}, []string{"bits", "--", "1", "-q"}},
		{"-- already present", []string{"bits", "--", "1"}, []string{"bits", "--", "1"}},
		{"-- with flag", []string{"bits", "-q", "--", "1"}, []string{"bits", "-q", "--", "1"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			os.Args = tc.args
			sanitizeArgs()
			if !reflect.DeepEqual(os.Args, tc.expected) {
				t.Errorf("expected args %v, but got %v", tc.expected, os.Args)
			}
		})
	}
}

func TestIntStringSigFigs(t *testing.T) {
	testCases := []struct {
		name           string
		num            Num
		expectedSigFig string
	}{
		{"zero uint64", Num{uint64(0), false}, "sigfigs 0 (bin), 0 (dec)"},
		{"zero int32", Num{int32(0), true}, "sigfigs 0 (bin), 0 (dec)"},
		{"12 uint64", Num{uint64(12), false}, "sigfigs 2 (bin), 2 (dec)"},
		{"123400 uint64", Num{uint64(123400), false}, "sigfigs 14 (bin), 4 (dec)"},
		{"2^30 uint32", Num{uint32(1 << 30), true}, "sigfigs 1 (bin), 10 (dec)"},
		{"-12 int64", Num{int64(-12), false}, "sigfigs 2 (bin), 2 (dec)"},
		{"int8 min", Num{int8(math.MinInt8), true}, "sigfigs 1 (bin), 3 (dec)"},
		{"int64 min", Num{int64(math.MinInt64), true}, "sigfigs 1 (bin), 19 (dec)"},
		{"uint64 max", Num{uint64(math.MaxUint64), true}, "sigfigs 64 (bin), 20 (dec)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			out := tc.num.String()
			if !strings.Contains(out, tc.expectedSigFig) {
				t.Errorf("expected output to contain %q, got:\n%s", tc.expectedSigFig, out)
			}
		})
	}
}

func TestLoadRcFile(t *testing.T) {
	dir := t.TempDir()

	t.Run("missing rc file is ignored", func(t *testing.T) {
		var stack Stack
		vars := make(map[string]any)
		if err := loadRcFile(&stack, vars, filepath.Join(dir, "missing.bits")); err != nil {
			t.Fatalf("unexpected error for missing rc file: %v", err)
		}
		if !stack.Empty() {
			t.Fatalf("expected empty stack, got %v", stack)
		}
	})

	t.Run("existing rc file executes", func(t *testing.T) {
		rc := filepath.Join(dir, "rc.bits")
		if err := os.WriteFile(rc, []byte("42 :=answer"), 0644); err != nil {
			t.Fatal(err)
		}
		var stack Stack
		vars := make(map[string]any)
		if err := loadRcFile(&stack, vars, rc); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got, ok := vars["answer"].(Num); !ok || got.val != uint64(42) {
			t.Fatalf("expected $answer = 42, got %#v", vars["answer"])
		}
	})
}
