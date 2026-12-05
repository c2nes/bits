package main

import (
	"io"
	"math"
	"os"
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
		{"dup alias", "1 2 .", []any{uint64(1), uint64(2), uint64(2)}, ""},
		{"swap", "1 2 swap", []any{uint64(2), uint64(1)}, ""},
		{"swap alias", "1 2 x", []any{uint64(2), uint64(1)}, ""},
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
		{"negate", "10 neg", []any{int64(-10)}, ""},
		{"negate alias", "10 !", []any{int64(-10)}, ""},

		// Float/Bits Conversion
		{"bits", "1.0 f64 bits", []any{uint64(0x3ff0000000000000)}, ""},
		{"fbits", "0x3ff0000000000000 fbits", []any{float64(1.0)}, ""},

		// Comments
		{"comment", "1 2 + # comment", []any{uint64(3)}, ""},
		{"line comment", "// ignore this\n" + "5 5 +", []any{uint64(10)}, ""},

		// Edge Cases & Errors
		{"stack underflow", "1 +", nil, "runtime error: index out of range"},
		{"syntax error", "1 foo", nil, `syntax error at "foo"`},
		{"division by zero", "1 0 /", nil, "runtime error: integer divide by zero"},
		{"float division by zero", "1.0 0.0 /", []any{math.Inf(1)}, ""},
		{"uint8 overflow", "255 u8 1 +", []any{uint8(0)}, ""},
		{"int8 max", "i8max", []any{int8(math.MaxInt8)}, ""},
		{"int32 overflow", "i32max 1 +", []any{int32(math.MinInt32)}, ""},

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
		{"lt u64max", "u64max 1 - u64max <", []any{uint64(1)}, ""},
		{"lt i64min i64max", "i64min i64max <", []any{uint64(1)}, ""},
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
		{"execute ne int64 min", "i64min { 42 } @!", []any{uint64(42)}, ""},
		{"execute ne loop", "-3 { dup 1 + dup $_ @! } @", []any{int64(-3), int64(-2), int64(-1), int64(0)}, ""},

		// Call syntax (@(...), @name(...))
		{"anon call with args", "{ - } @(10 3)", []any{uint64(7)}, ""},
		{"anon call zero args", "{ 42 } @()", []any{uint64(42)}, ""},
		{"named call with args", "{ - } :=sub @sub(10 3)", []any{uint64(7)}, ""},
		{"named call zero args", "{ 42 } :=f @f()", []any{uint64(42)}, ""},
		{"partial call on stack", "{ - } :=sub 10 @sub(3)", []any{uint64(7)}, ""},
		{"nested calls", "{ - } :=sub { + } :=add @sub(@add(10 5) 3)", []any{uint64(12)}, ""},
		{"args see existing f var", "99 :=f { + } :=add @add($f 1)", []any{uint64(100)}, ""},
		{"nested call inside block", "{ - } :=sub { @sub(10 3) } @", []any{uint64(7)}, ""},
		{"unexpected close paren", ")", nil, "unexpected )"},
		{"unclosed call", "{ + } @(1 2", nil, "unclosed call"},

		// Lexical scoping, declarations (:=), updates (=), & closures
		{"lexical vs dynamic", "10 :=x { $x } :=f { 99 :=x @f } @", []any{uint64(10)}, ""},
		{"closure factory", "{ :=x { $x + } } :=make_adder @make_adder(10) :=add10 @make_adder(20) :=add20 @add10(5) @add20(5)", []any{uint64(15), uint64(25)}, ""},
		{"closure with $_ recursion", "{ :=step 0 3 { :=n $step + $n 1 - . $_ @> } @ drop } :=run_sum @run_sum(10)", []any{uint64(30)}, ""},
		{"update outer var in block", "10 :=x { 20 =x } @ $x", []any{uint64(20)}, ""},
		{"shadow outer var with :=", "10 :=x { 20 :=x $x } @ $x", []any{uint64(20), uint64(10)}, ""},
		{"stateful counter closure", "{ 0 :=c { $c 1 + =c $c } } :=make_counter @make_counter :=c1 @make_counter :=c2 @c1 @c1 @c2 @c1", []any{uint64(1), uint64(2), uint64(1), uint64(3)}, ""},
		{"redeclare in same scope", "10 :=x 20 :=x $x", []any{uint64(20)}, ""},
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
		if fexp, ok := expected.(float64); ok {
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
			if _, err := run(&stack, vars, stringInput(stdlibScript)); err != nil {
				t.Fatalf("failed to load stdlib.bits: %v", err)
			}

			_, err := run(&stack, vars, stringInput(tc.script))
			assertRunResult(t, &stack, err, tc.expectedStack, "")
		})
	}
}

func TestStdlibSum(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"empty stack", "@sum", []any{uint64(0)}},
		{"single value", "42 @sum", []any{uint64(42)}},
		{"single float32", "1.5 f32 @sum", []any{float32(1.5)}},
		{"multiple ints", "1 2 3 4 5 @sum", []any{uint64(15)}},
		{"negative ints", "10 -3 -2 @sum", []any{int64(5)}},
		{"mixed int and float", "1 2.5 3 @sum", []any{float64(6.5)}},
		{"typed int32", "10 i32 20 i32 30 i32 @sum", []any{int32(60)}},
		{"inside do_n", "3 { 1 2 @sum } @do_n", []any{uint64(9)}},
	})
}

func TestStdlibWhile(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"zero iterations", "0 :=i @while({ $i 0 > } { 1 + })", []any{}},
		{"countdown", "5 :=n @while({ $n 0 > } { $n $n 1 - =n })", []any{uint64(5), uint64(4), uint64(3), uint64(2), uint64(1)}},
		{"negative count up", "-3 :=n @while({ $n 0 < } { $n $n 1 + =n })", []any{int64(-3), int64(-2), int64(-1)}},
		{"preserves stack below", "99 3 :=n @while({ $n 0 > } { $n 1 - =n })", []any{uint64(99)}},
		{"do_n negative", "99 @do_n(-3 { 1 + })", []any{uint64(99)}},
	})
}

func TestStdlibControlAndStack(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"ifelse true", "5 { 10 } { 20 } @ifelse", []any{uint64(10)}},
		{"ifelse false", "0 { 10 } { 20 } @ifelse", []any{uint64(20)}},
		{"ifelse negative", "-1 { 10 } { 20 } @ifelse", []any{uint64(10)}},
		{"over", "1 2 @over", []any{uint64(1), uint64(2), uint64(1)}},
		{"rot", "1 2 3 @rot", []any{uint64(2), uint64(3), uint64(1)}},
		{"nip", "1 2 @nip", []any{uint64(2)}},
		{"tuck", "1 2 @tuck", []any{uint64(2), uint64(1), uint64(2)}},
		{"clear", "1 2 3 @clear", []any{}},
		{"clear empty", "@clear", []any{}},
		{"prod empty", "@prod", []any{uint64(1)}},
		{"prod values", "2 3 4 @prod", []any{uint64(24)}},
		{"reduce empty", "@reduce(99 { + })", []any{uint64(99)}},
		{"reduce bitwise or", "1 2 4 @reduce(0 { | })", []any{uint64(7)}},
		{"avg empty", "@avg", []any{uint64(0)}},
		{"avg ints", "1 2 @avg", []any{float64(1.5)}},
		{"avg three", "10 20 30 @avg", []any{float64(20)}},
	})
}

func TestStdlibMath(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"abs positive", "5 @abs", []any{uint64(5)}},
		{"abs negative", "-5 @abs", []any{int64(5)}},
		{"abs float", "-1.5 @abs", []any{float64(1.5)}},
		{"cmp lt", "3 5 @cmp", []any{int64(-1)}},
		{"cmp eq", "5 5 @cmp", []any{uint64(0)}},
		{"cmp gt", "5 3 @cmp", []any{uint64(1)}},
		{"cmp u64max", "u64max 1 - u64max @cmp", []any{int64(-1)}},
		{"min uints", "3 5 @min", []any{uint64(3)}},
		{"min uints reversed", "5 3 @min", []any{uint64(3)}},
		{"min signed", "i64min i64max @min", []any{int64(math.MinInt64)}},
		{"min u64max", "u64max u64max 1 - @min", []any{uint64(math.MaxUint64 - 1)}},
		{"max uints", "3 5 @max", []any{uint64(5)}},
		{"max signed", "-10 -3 @max", []any{int64(-3)}},
		{"max u64max", "u64max 1 - u64max @max", []any{uint64(math.MaxUint64)}},
		{"max typed i32", "10 i32 20 i32 @max", []any{int32(20)}},
		{"mod", "10 3 @mod", []any{uint64(1)}},
		{"mod negative", "-10 3 @mod", []any{int64(-1)}},
		{"gcd", "48 18 @gcd", []any{uint64(6)}},
		{"gcd zero", "48 0 @gcd", []any{uint64(48)}},
		{"gcd negative", "-48 18 @gcd", []any{int64(6)}},
		{"fact 0", "0 @fact", []any{uint64(1)}},
		{"fact 5", "5 @fact", []any{uint64(120)}},
	})
}

func TestStdlibPopcount(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"zero", "0 @popcount", []any{uint64(0)}},
		{"seven", "7 @popcount", []any{uint64(3)}},
		{"power of two", "1 30 << @popcount", []any{uint64(1)}},
		{"uint64 max", "u64max @popcount", []any{uint64(64)}},
		{"signed int8 -1", "-1 i8 @popcount", []any{uint64(8)}},
		{"signed int64 -1", "-1 @popcount", []any{uint64(64)}},
		{"float64 1.5", "1.5 @popcount", []any{uint64(11)}},
		{"preserves stack below", "99 7 @popcount", []any{uint64(99), uint64(3)}},
	})
}

func TestStdlibBitOps(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"parity even", "3 @parity", []any{uint64(0)}},
		{"parity odd", "7 @parity", []any{uint64(1)}},
		{"mask 0", "0 @mask", []any{uint64(0)}},
		{"mask 8", "8 @mask", []any{uint64(0xff)}},
		{"mask 64", "64 @mask", []any{uint64(math.MaxUint64)}},
		{"bitlen 0", "0 @bitlen", []any{uint64(0)}},
		{"bitlen 1", "1 @bitlen", []any{uint64(1)}},
		{"bitlen 7", "7 @bitlen", []any{uint64(3)}},
		{"bitlen u64max", "u64max @bitlen", []any{uint64(64)}},
		{"clz 0", "0 @clz", []any{uint64(64)}},
		{"clz 1", "1 @clz", []any{uint64(63)}},
		{"clz 7", "7 @clz", []any{uint64(61)}},
		{"clz u64max", "u64max @clz", []any{uint64(0)}},
		{"ctz 0", "0 @ctz", []any{uint64(64)}},
		{"ctz 1", "1 @ctz", []any{uint64(0)}},
		{"ctz 12", "12 @ctz", []any{uint64(2)}},
		{"ctz 1<<63", "1 63 << @ctz", []any{uint64(63)}},
		{"rotl", "0x8000000000000001 1 @rotl", []any{uint64(3)}},
		{"rotl 0", "0x1234 0 @rotl", []any{uint64(0x1234)}},
		{"rotr", "0x8000000000000001 1 @rotr", []any{uint64(0xc000000000000000)}},
		{"rotr 64", "0x1234 64 @rotr", []any{uint64(0x1234)}},
		{"bswap16", "0x1234 @bswap16", []any{uint16(0x3412)}},
		{"bswap32", "0x12345678 @bswap32", []any{uint32(0x78563412)}},
		{"bswap64", "0x0102030405060708 @bswap64", []any{uint64(0x0807060504030201)}},
		{"bswap alias", "0x0102030405060708 @bswap", []any{uint64(0x0807060504030201)}},
		{"bitrev", "0x8000000000000001 @bitrev", []any{uint64(0x8000000000000001)}},
		{"bitrev 0x0f", "0x0f @bitrev", []any{uint64(0xf000000000000000)}},
	})
}

func TestStdlibCallSyntax(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"do_n", "0 @do_n(5 { 2 + })", []any{uint64(10)}},
		{"ifelse true", "@ifelse(5 { 10 } { 20 })", []any{uint64(10)}},
		{"ifelse false", "@ifelse(0 { 10 } { 20 })", []any{uint64(20)}},
		{"rotl full", "@rotl(0x8000000000000001 1)", []any{uint64(3)}},
		{"rotl chained", "0x8000000000000001 @rotl(1)", []any{uint64(3)}},
		{"nested min max", "@min(10 @max(2 8))", []any{uint64(8)}},
		{"gcd", "@gcd(48 18)", []any{uint64(6)}},
		{"do_n lexical no shadow", "10 :=i 0 @do_n(3 { $i + })", []any{uint64(30)}},
		{"while lexical no shadow", "42 :=block 0 3 :=k @while({ $k 0 > } { $block + $k 1 - =k })", []any{uint64(126)}},
		{"ifelse lexical no shadow", "77 :=then @ifelse(1 { $then } { 0 })", []any{uint64(77)}},
		{"accumulate outer var in do_n", "0 :=total @do_n(5 { $total 10 + =total }) $total", []any{uint64(50)}},
	})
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
			expectedTokens: []any{uint64(1), uint64(2), OpAdd, uint64(16), float64(-3.14)},
		},
		{
			name:           "multiline with later comment",
			script:         "1 2 +\n// comment\n3 +",
			expectedTokens: []any{uint64(1), uint64(2), OpAdd, uint64(3), OpAdd},
		},
		{
			name:           "all operators",
			script:         "<< >> ** * / - + ^ | & ~ ! == != < <= > >=",
			expectedTokens: []any{OpShl, OpShr, OpExp, OpMul, OpDiv, OpSub, OpAdd, OpXor, OpOr, OpAnd, OpNot, OpNeg, OpEq, OpNe, OpLt, OpLe, OpGt, OpGe},
		},
		{
			name:           "conditional execute operators",
			script:         "@ @= @! @< @>",
			expectedTokens: []any{OpExecute, OpExecuteEq, OpExecuteNe, OpExecuteLt, OpExecuteGt},
		},
		{
			name:           "call syntax",
			script:         "@(1 2) @foo(3 4)",
			expectedTokens: []any{OpStartCall, uint64(1), uint64(2), OpEndCall, OpUseVar("foo"), OpStartCall, uint64(3), uint64(4), OpEndCall},
		},
		{
			name:           "variables",
			script:         ":=x =x $x @x",
			expectedTokens: []any{OpDeclVar("x"), OpSetVar("x"), OpUseVar("x"), OpUseVar("x"), OpExecute},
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
