package main

import (
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func bi(v int64) *big.Int { return big.NewInt(v) }

func bigIntStr(s string) *big.Int {
	v, ok := new(big.Int).SetString(s, 0)
	if !ok {
		panic("invalid big int: " + s)
	}
	return v
}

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
		{"add", "2 3 +", []any{bi(5)}, ""},
		{"subtract", "5 2 -", []any{bi(3)}, ""},
		{"subtract negative result", "0 1 -", []any{bi(-1)}, ""},
		{"multiply", "3 4 *", []any{bi(12)}, ""},
		{"divide", "10 2 /", []any{bi(5)}, ""},
		{"modulo", "10 3 %", []any{bi(1)}, ""},
		{"modulo signed", "-10 3 %", []any{bi(-1)}, ""},
		{"modulo u8", "5 u8 3 %", []any{uint8(2)}, ""},
		{"modulo float", "5.5 2.0 %", []any{float64(1.5)}, ""},
		{"exponent", "2 8 **", []any{bi(256)}, ""},
		{"big exponent", "2 100 **", []any{new(big.Int).Lsh(bi(1), 100)}, ""},

		// Number Bases
		{"hex add", "0x10 0x20 +", []any{bi(0x30)}, ""},
		{"bin add", "0b10 0b11 +", []any{bi(5)}, ""},
		{"hex float", "0x1.999999999999ap-4", []any{float64(0.1)}, ""},
		{"bin float", "0b1.1001100110011001100110011001101p-4", []any{float64(0.1)}, ""},

		// Floating Point & Mixed
		{"float add", "1.5 2.5 +", []any{float64(4.0)}, ""},
		{"mixed add", "10 1.5 +", []any{float64(11.5)}, ""},
		{"mixed u8 big add", "255 u8 1 +", []any{uint8(0)}, ""},
		{"mixed u8 neg add", "5 u8 -1 +", []any{int8(4)}, ""},

		// Type Conversions
		{"i32 conv", "3.14 i32", []any{int32(3)}, ""},
		{"u8 conv", "255 u8", []any{uint8(255)}, ""},
		{"f64 conv", "10 i32 f64", []any{float64(10)}, ""},
		{"int from u8", "255 u8 int 1 +", []any{bi(256)}, ""},
		{"int from i8", "-1 i8 int 1 -", []any{bi(-2)}, ""},
		{"int from float pos", "3.9 int", []any{bi(3)}, ""},
		{"int from float neg", "-3.9 int", []any{bi(-3)}, ""},
		{"int from neg zero", "-0.0 int", []any{bi(0)}, ""},
		{"int from huge float", "1e25 int", []any{bigIntStr("10000000000000000905969664")}, ""},
		{"int from bitstr", "0b1010:4 int", []any{bi(10)}, ""},
		{"int from >64 bitstr", "0x1" + strings.Repeat("0", 16) + ":68 int", []any{new(big.Int).Lsh(bi(1), 64)}, ""},
		{"int from empty bitstr", "0:0 int", []any{bi(0)}, ""},
		{"int nan error", "0.0 0.0 / int", nil, "cannot convert"},
		{"int inf error", "1.0 0.0 / int", nil, "cannot convert"},

		// Bitwise Operations
		{"and", "0x0f 0xf0 &", []any{bi(0)}, ""},
		{"or", "0x0f 0xf0 |", []any{bi(0xff)}, ""},
		{"xor", "0x55 0xff ^", []any{bi(0xaa)}, ""},
		{"not", "0xffffffffffffffff u64 ~", []any{uint64(0)}, ""},
		{"not int", "0 ~", []any{bi(-1)}, ""},
		{"not neg int", "-1 ~", []any{bi(0)}, ""},
		{"shl", "1 8 <<", []any{bi(256)}, ""},
		{"shl past 64", "1 64 <<", []any{new(big.Int).Lsh(bi(1), 64)}, ""},
		{"shr", "256 4 >>", []any{bi(16)}, ""},
		{"shr neg int", "-5 1 >>", []any{bi(-3)}, ""},

		// Unary Operations
		{"negate", "10 neg", []any{bi(-10)}, ""},
		{"negate zero float", "0.0 neg", []any{math.Copysign(0, -1)}, ""},

		// Float/Bits Conversion
		{"bits", "1.0 f64 bits", []any{uint64(0x3ff0000000000000)}, ""},
		{"bits neg int err", "-1 bits", nil, "bits requires finite width or non-negative int"},
		{"fbits", "0x3ff0000000000000 fbits", []any{float64(1.0)}, ""},

		// Comments
		{"comment", "1 2 + # comment", []any{bi(3)}, ""},
		{"line comment", "// ignore this\n" + "5 5 +", []any{bi(10)}, ""},
		{"trailing comment no space", "3.141592:=pi// Pi\npi", []any{float64(3.141592)}, ""},

		// Edge Cases & Errors
		{"stack underflow", "1 +", nil, "runtime error: index out of range"},
		{"undefined var", "1 foo", nil, `no such var: "foo"`},
		{"division by zero", "1 0 /", nil, "runtime error: integer divide by zero"},
		{"modulo by zero", "1 0 %", nil, "runtime error: integer divide by zero"},
		{"float division by zero", "1.0 0.0 /", []any{math.Inf(1)}, ""},
		{"uint8 overflow", "255 u8 1 +", []any{uint8(0)}, ""},
		{"int32 overflow", "0x7fffffff i32 1 +", []any{int32(math.MinInt32)}, ""},

		// Builtin stack depth variable ($#)
		{"depth empty", "$#", []any{bi(0)}, ""},
		{"depth non-empty", "10 20 30 $#", []any{bi(10), bi(20), bi(30), bi(3)}, ""},
		{"depth in block", "1 2 { $# } @", []any{bi(1), bi(2), bi(2)}, ""},
		{"depth with trailing comment", "1 2 $# # comment", []any{bi(1), bi(2), bi(2)}, ""},

		// Comparisons (==, !=, <, <=, >, >=)
		{"eq true", "5 5 ==", []any{bi(1)}, ""},
		{"eq false", "5 6 ==", []any{bi(0)}, ""},
		{"eq int uint", "-1 1 ==", []any{bi(0)}, ""},
		{"eq int uint same", "5 i32 5 u8 ==", []any{bi(1)}, ""},
		{"eq float int precision", "0x20000000000000 f64 0x20000000000001 ==", []any{bi(0)}, ""},
		{"eq float big int exact", "1 100 << f64 1 100 << ==", []any{bi(1)}, ""},
		{"eq float big int off by 1", "1 100 << f64 1 100 << 1 + ==", []any{bi(0)}, ""},
		{"ne true", "5 6 !=", []any{bi(1)}, ""},
		{"ne false", "5 5 !=", []any{bi(0)}, ""},
		{"lt uints", "3 5 <", []any{bi(1)}, ""},
		{"lt int vs uint", "-1 1 <", []any{bi(1)}, ""},
		{"lt u64max", "0xffffffffffffffff 1 - 0xffffffffffffffff <", []any{bi(1)}, ""},
		{"lt i64min i64max", "0x8000000000000000 i64 0x7fffffffffffffff i64 <", []any{bi(1)}, ""},
		{"le equal", "5 5 <=", []any{bi(1)}, ""},
		{"le false", "6 5 <=", []any{bi(0)}, ""},
		{"gt true", "5 3 >", []any{bi(1)}, ""},
		{"ge equal", "5 5 >=", []any{bi(1)}, ""},
		{"nan eq", "0.0 0.0 / :=n n n ==", []any{bi(0)}, ""},
		{"nan ne", "0.0 0.0 / :=n n n !=", []any{bi(1)}, ""},
		{"nan lt", "0.0 0.0 / 1 <", []any{bi(0)}, ""},
		{"nan le", "0.0 0.0 / 1 <=", []any{bi(0)}, ""},
		{"nan gt", "0.0 0.0 / 1 >", []any{bi(0)}, ""},
		{"nan ge", "0.0 0.0 / 1 >=", []any{bi(0)}, ""},

		// Conditional execution (@?)
		{"execute if false zero", "0 { 42 } @?", []any{}, ""},
		{"execute if false neg zero", "-0.0 { 42 } @?", []any{}, ""},
		{"execute if true positive", "5 { 42 } @?", []any{bi(42)}, ""},
		{"execute if true negative", "-5 { 42 } @?", []any{bi(42)}, ""},
		{"execute if true nan", "0.0 0.0 / { 42 } @?", []any{bi(42)}, ""},
		{"execute if true int64 min", "0x8000000000000000 i64 { 42 } @?", []any{bi(42)}, ""},
		{"execute if loop", "-3 { :=n n n 1 + :=m m m $_ @? } @", []any{bi(-3), bi(-2), bi(-1), bi(0)}, ""},

		// Call syntax (@(...), name(...)) & unified builtins
		{"anon call with args", "{ - } @(10 3)", []any{bi(7)}, ""},
		{"anon call zero args", "{ 42 } @()", []any{bi(42)}, ""},
		{"named call with args", "{ - } :=sub sub(10 3)", []any{bi(7)}, ""},
		{"named call zero args", "{ 42 } :=f f()", []any{bi(42)}, ""},
		{"partial call on stack", "{ - } :=sub 10 sub(3)", []any{bi(7)}, ""},
		{"nested calls", "{ - } :=sub { + } :=add sub(add(10 5) 3)", []any{bi(12)}, ""},
		{"args see existing f var", "99 :=f { + } :=add add(f 1)", []any{bi(100)}, ""},
		{"nested call inside block", "{ - } :=sub { sub(10 3) } @", []any{bi(7)}, ""},
		{"quote builtin and execute", "1 2 '+ @", []any{bi(3)}, ""},
		{"quote xor and execute", "3 5 '^ @", []any{bi(6)}, ""},
		{"call builtin with parens", "+(1 2)", []any{bi(3)}, ""},
		{"call conversion with parens", "u8(255)", []any{uint8(255)}, ""},
		{"call int with parens", "int(3.9)", []any{bi(3)}, ""},
		{"call builtin conditional op", "@?(1 { 42 })", []any{bi(42)}, ""},
		{"builtin conditional target", "1 { 1 2 } @? +", []any{bi(3)}, ""},
		{"builtin conditional op", "1 '+ @? 9", nil, "runtime error: index out of range"},
		{"self eval num var", "42 :=v v 'v +", []any{bi(84)}, ""},
		{"self eval bitstr var", "0b101:3 :=bs bs len", []any{bi(3)}, ""},
		{"var named d with slice", "123 :=d d:3", []any{mustBS("011")}, ""},
		{"var named x with slice", "0xdeadbeef u32 :=x x:32:1", []any{mustBS("1")}, ""},
		{"var named b with slice", "5 :=b b:2", []any{mustBS("01")}, ""},
		{"symbolic ident", "{ 1 + } :=inc! inc!(41)", []any{bi(42)}, ""},
		{"arrow symbolic ident", "{ 1 + } :=->inc ->inc(4)", []any{bi(5)}, ""},
		{"longest ident prefix", "{ 10 } :=a { 20 } :=ab a ab", []any{bi(10), bi(20)}, ""},
		{"x is normal variable", "10 20 :=x x", []any{bi(10), bi(20)}, ""},
		{"non-callable execute errors", "5 @", nil, "not callable"},
		{"unexpected close paren", ")", nil, "unexpected )"},
		{"unclosed call", "{ + } @(1 2", nil, "unclosed call"},

		// Lexical scoping, declarations (:=), updates (=), & closures
		{"lexical vs dynamic", "10 :=x { x } :=f { 99 :=x f } @", []any{bi(10)}, ""},
		{"closure factory", "{ :=x { x + } } :=make_adder make_adder(10) :=add10 make_adder(20) :=add20 add10(5) add20(5)", []any{bi(15), bi(25)}, ""},
		{"closure with $_ recursion", "{ :=step 0 3 { :=n step + n 1 - :=m m m 0 > $_ @? } @ :=unused } :=run_sum run_sum(10)", []any{bi(30)}, ""},
		{"update outer var in block", "10 :=x { 20 =x } @ x", []any{bi(20)}, ""},
		{"shadow outer var with :=", "10 :=x { 20 :=x x } @ x", []any{bi(20), bi(10)}, ""},
		{"stateful counter closure", "{ 0 :=c { c 1 + =c c } } :=make_counter make_counter :=c1 make_counter :=c2 c1 c1 c2 c1", []any{bi(1), bi(2), bi(1), bi(3)}, ""},
		{"redeclare in same scope", "10 :=x 20 :=x x", []any{bi(20)}, ""},
		{"destructure declare", "1 2 3 :=(a b c) a b c", []any{bi(1), bi(2), bi(3)}, ""},
		{"destructure update", "0 :=a 0 :=b 10 20 =(a b) a b", []any{bi(10), bi(20)}, ""},
		{"destructure empty", "42 :=() =()", []any{bi(42)}, ""},
		{"destructure lexical vs update", "1 :=a 2 :=b { 10 20 :=(a b) a b } @() a b", []any{bi(10), bi(20), bi(1), bi(2)}, ""},
		{"destructure unclosed", "1 2 :=(a b", nil, "unclosed var list"},
		{"destructure invalid item", "1 2 :=(a 123)", nil, "syntax error"},
		{"return current block direct", "{ 10 $^ @ 99 } @", []any{bi(10)}, ""},
		{"return current block cond", "{ 10 1 $^ @? 99 } @", []any{bi(10)}, ""},
		{"return via saved handle out of @?", "{ $^ :=ret 1 { 42 ret } @? 99 } @", []any{bi(42)}, ""},
		{"return via ret call syntax", "{ $^ :=ret 1 { ret(42) } @? 99 } @", []any{bi(42)}, ""},
		{"return drops pending call cleanly", "10 { $^ :=ret { +(1 ret(42)) } @() 99 } @", []any{bi(10), bi(1), bi(42)}, ""},
		{"return skips pending outer call", "10 { $^ :=ret { +(ret(42)) } @() 99 } @ +", []any{bi(52)}, ""},
		{"return in tail-recursive fn", "{ :=n $^ :=ret n 0 == { 77 ret } @? n 1 - $_ @ } :=f f(3)", []any{bi(77)}, ""},
		{"recursive distinct return handles", "{ :=n $^ :=ret n 0 == { 10 ret } @? n 1 - $_ @ 1 + } :=g g(2)", []any{bi(12)}, ""},
		{"return top-level errors", "$^", nil, "outside block"},
		{"this top-level errors", "$_", nil, "outside block"},
		{"stale return handle errors", "{ $^ } @ :=r 'r @", nil, "no longer active"},
		{"this alias removed", "{ 'this } @", nil, `no such var: "this"`},
		{"builtin var not shadowed by user", "99 :=^ { 10 $^ @ 20 } @ '^", []any{bi(10), bi(99)}, ""},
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
		} else if biexp, ok := expected.(*big.Int); ok {
			if bigot, ok2 := got.(*big.Int); ok2 {
				if biexp.Cmp(bigot) != 0 {
					t.Errorf("stack item %d: expected %s, but got %s", i, biexp.String(), bigot.String())
				}
			} else {
				t.Errorf("stack item %d: expected *big.Int, but got %T", i, got)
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
		{"dup alias", "1 2 .", []any{bi(1), bi(2), bi(2)}},
		{"mod alias", "10 3 mod", []any{bi(1)}},
		{"not alias", "0 not", []any{bi(1)}},
		{"call alias", "{ 7 } call", []any{bi(7)}},
		{"int8 max", "i8max", []any{int8(math.MaxInt8)}},
		{"int32 overflow", "i32max 1 +", []any{int32(math.MinInt32)}},
		{"lt u64max", "u64max 1 - u64max <", []any{bi(1)}},
		{"lt i64min i64max", "i64min i64max <", []any{bi(1)}},
		{"execute if int64 min", "i64min { 42 } @?", []any{bi(42)}},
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
		{"empty stack", "slurp sum", []any{bi(0)}},
		{"empty seq", "empty sum", []any{bi(0)}},
		{"single value", "42 slurp sum", []any{bi(42)}},
		{"single float32", "1.5 f32 slurp sum", []any{float32(1.5)}},
		{"multiple ints", "1 2 3 4 5 slurp sum", []any{bi(15)}},
		{"seq sum preserves below", "99 { 1 2 3 } seq sum", []any{bi(99), bi(6)}},
		{"negative ints", "10 -3 -2 slurp sum", []any{bi(5)}},
		{"mixed int and float", "1 2.5 3 slurp sum", []any{float64(6.5)}},
		{"typed int32", "10 i32 20 i32 30 i32 slurp sum", []any{int32(60)}},
		{"inside do_n", "0 do_n(3 { { 1 2 } seq sum + })", []any{bi(9)}},
	})
}

func TestStdlibWhile(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"zero iterations", "0 :=i while({ i 0 > } { 1 + })", []any{}},
		{"countdown", "5 :=n while({ n 0 > } { n n 1 - =n })", []any{bi(5), bi(4), bi(3), bi(2), bi(1)}},
		{"negative count up", "-3 :=n while({ n 0 < } { n n 1 + =n })", []any{bi(-3), bi(-2), bi(-1)}},
		{"preserves stack below", "99 3 :=n while({ n 0 > } { n 1 - =n })", []any{bi(99)}},
		{"do_n negative", "99 do_n(-3 { 1 + })", []any{bi(99)}},
	})
}

func TestStdlibControlAndStack(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"ifelse true", "5 { 10 } { 20 } ifelse", []any{bi(10)}},
		{"ifelse false", "0 { 10 } { 20 } ifelse", []any{bi(20)}},
		{"ifelse negative", "-1 { 10 } { 20 } ifelse", []any{bi(10)}},
		{"ifelse bitstr false", "0:3 { 10 } { 20 } ifelse", []any{bi(20)}},
		{"ifelse bitstr true", "0b001:3 { 10 } { 20 } ifelse", []any{bi(10)}},
		{"is_bitstr on bitstr", "0b001:3 is_bitstr", []any{bi(1)}},
		{"is_bitstr on empty bitstr", "0:0 is_bitstr", []any{bi(1)}},
		{"is_bitstr on int", "1 100 << is_bitstr", []any{bi(0)}},
		{"is_bitstr on float", "1.5 is_bitstr", []any{bi(0)}},
		{"is_bitstr on nan", "0.0 0.0 / is_bitstr", []any{bi(0)}},
		{"execute unless zero", "0 { 42 } @!", []any{bi(42)}},
		{"execute unless neg zero", "-0.0 { 42 } @!", []any{bi(42)}},
		{"execute unless nonzero", "5 { 42 } @!", []any{}},
		{"execute unless nan", "0.0 0.0 / { 42 } @!", []any{}},
		{"execute unless bitstr empty", "0:0 { 42 } @!", []any{bi(42)}},
		{"execute unless bitstr wide zero", "0:3 { 42 } @!", []any{bi(42)}},
		{"execute unless bitstr nonzero", "0b001:3 { 42 } @!", []any{}},
		{"execute unless call syntax", "@!(0 { 42 })", []any{bi(42)}},
		{"execute unless quoted op", "0 { 1 2 } @! +", []any{bi(3)}},
		{"not zero", "0 !", []any{bi(1)}},
		{"not neg zero", "-0.0 !", []any{bi(1)}},
		{"not positive", "5 !", []any{bi(0)}},
		{"not nan", "0.0 0.0 / !", []any{bi(0)}},
		{"not bitstr empty", "0:0 !", []any{bi(1)}},
		{"not bitstr zero", "0:3 !", []any{bi(1)}},
		{"not bitstr nonzero", "0b001:3 !", []any{bi(0)}},
		{"drop", "1 2 drop", []any{bi(1)}},
		{"dup", "1 2 dup", []any{bi(1), bi(2), bi(2)}},
		{"dup callable", "{ 3 } dup @ swap @ +", []any{bi(6)}},
		{"swap", "1 2 swap", []any{bi(2), bi(1)}},
		{"swap callable", "{ 10 } { 20 } swap @ swap @", []any{bi(10), bi(20)}},
		{"over", "1 2 over", []any{bi(1), bi(2), bi(1)}},
		{"rot", "1 2 3 rot", []any{bi(2), bi(3), bi(1)}},
		{"nip", "1 2 nip", []any{bi(2)}},
		{"tuck", "1 2 tuck", []any{bi(2), bi(1), bi(2)}},
		{"clear", "1 2 3 clear", []any{}},
		{"clear empty", "clear", []any{}},
		{"prod empty", "empty prod", []any{bi(1)}},
		{"prod values", "2 3 4 slurp prod", []any{bi(24)}},
		{"reduce empty", "reduce(empty 99 { + })", []any{bi(99)}},
		{"reduce bitwise or", "1 2 4 slurp reduce(0 { | })", []any{bi(7)}},
		{"reduce quoted builtin", "1 2 3 slurp reduce(0 '+)", []any{bi(6)}},
		{"reduce quoted xor", "1 3 2 slurp reduce(0 '^)", []any{bi(0)}},
		{"avg empty", "empty avg", []any{bi(0)}},
		{"avg ints", "1 2 slurp avg", []any{float64(1.5)}},
		{"avg three", "10 20 30 slurp avg", []any{float64(20)}},
	})
}

func TestStdlibSeq(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"empty count", "empty count", []any{bi(0)}},
		{"empty spread", "99 empty spread", []any{bi(99)}},
		{"cons", "cons(10 cons(20 empty)) spread", []any{bi(10), bi(20)}},
		{"slurp_n partial", "99 10 20 30 2 slurp_n spread", []any{bi(99), bi(10), bi(20), bi(30)}},
		{"slurp_n preserves bottom sum", "99 10 20 30 2 slurp_n sum", []any{bi(99), bi(10), bi(50)}},
		{"seq nested blocks", "{ { 1 } { 2 } } seq { @ } each", []any{bi(1), bi(2)}},
		{"seq empty", "{ } seq count", []any{bi(0)}},
		{"range empty", "range(5 5) count", []any{bi(0)}},
		{"range inverted", "range(5 2) count", []any{bi(0)}},
		{"range spread", "range(1 5) spread", []any{bi(1), bi(2), bi(3), bi(4)}},
		{"nats take", "nats(1) take(4) spread", []any{bi(1), bi(2), bi(3), bi(4)}},
		{"nats take zero", "nats(1) take(0) count", []any{bi(0)}},
		{"map", "range(1 4) map({ 10 * }) spread", []any{bi(10), bi(20), bi(30)}},
		{"filter", "nats(1) filter({ 2 % 0 == }) map({ dup * }) take(4) sum", []any{bi(120)}},
		{"filter all false", "range(1 5) filter({ 10 > }) count", []any{bi(0)}},
		{"filter persistent", "range(1 6) filter({ 2 % 0 == }) :=evens 'evens sum 'evens sum", []any{bi(6), bi(6)}},
		{"skip", "nats(1) skip(3) take(3) spread", []any{bi(4), bi(5), bi(6)}},
		{"skip past end", "range(1 3) skip(10) count", []any{bi(0)}},
		{"skip persistent", "range(1 5) skip(2) :=s 's sum 's sum", []any{bi(7), bi(7)}},
		{"zip", "zip(range(1 4) nats(10)) map({ @ + }) spread", []any{bi(11), bi(13), bi(15)}},
		{"zip uneven", "zip(range(1 6) range(10 12)) map({ @ * }) spread", []any{bi(10), bi(22)}},
		{"chain", "chain(range(1 3) range(10 12)) spread", []any{bi(1), bi(2), bi(10), bi(11)}},
		{"chain empty left", "chain(empty range(1 3)) spread", []any{bi(1), bi(2)}},
		{"each preserves stack", "100 { 1 2 3 } seq { + } each", []any{bi(106)}},
		{"each nested", "{ 1 2 } seq { :=a { 10 20 } seq { 'a + } each } each", []any{bi(11), bi(21), bi(12), bi(22)}},
		{"any true infinite", "nats(1) any({ 5 > })", []any{bi(1)}},
		{"any false finite", "range(1 5) any({ 10 > })", []any{bi(0)}},
		{"all false infinite", "nats(1) all({ 5 < })", []any{bi(0)}},
		{"all true finite", "range(1 5) all({ 0 > })", []any{bi(1)}},
		{"all empty", "empty all({ 0 > })", []any{bi(1)}},
		{"false and true constants", "false true", []any{bi(0), bi(1)}},
	})
}

func TestStdlibMath(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"abs positive", "5 abs", []any{bi(5)}},
		{"abs negative", "-5 abs", []any{bi(5)}},
		{"abs float", "-1.5 abs", []any{float64(1.5)}},
		{"cmp lt", "3 5 cmp", []any{bi(-1)}},
		{"cmp eq", "5 5 cmp", []any{bi(0)}},
		{"cmp gt", "5 3 cmp", []any{bi(1)}},
		{"cmp u64max", "u64max 1 - u64max cmp", []any{bi(-1)}},
		{"min uints", "3 5 min", []any{bi(3)}},
		{"min uints reversed", "5 3 min", []any{bi(3)}},
		{"min signed", "i64min i64max min", []any{int64(math.MinInt64)}},
		{"min u64max", "u64max u64max 1 - min", []any{uint64(math.MaxUint64 - 1)}},
		{"max uints", "3 5 max", []any{bi(5)}},
		{"max signed", "-10 -3 max", []any{bi(-3)}},
		{"max u64max", "u64max 1 - u64max max", []any{uint64(math.MaxUint64)}},
		{"max typed i32", "10 i32 20 i32 max", []any{int32(20)}},
		{"mod", "10 3 mod", []any{bi(1)}},
		{"mod negative", "-10 3 mod", []any{bi(-1)}},
		{"gcd", "48 18 gcd", []any{bi(6)}},
		{"gcd zero", "48 0 gcd", []any{bi(48)}},
		{"gcd negative", "-48 18 gcd", []any{bi(6)}},
		{"fact 0", "0 fact", []any{bi(1)}},
		{"fact 5", "5 fact", []any{bi(120)}},
		{"fact 21 int", "21 fact", []any{bigIntStr("51090942171709440000")}},
	})
}

func TestStdlibPopcount(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"zero", "0 popcount", []any{bi(0)}},
		{"seven", "7 popcount", []any{bi(3)}},
		{"power of two", "1 30 << popcount", []any{bi(1)}},
		{"power of two >64", "1 100 << popcount", []any{bi(1)}},
		{"uint64 max", "u64max popcount", []any{bi(64)}},
		{"signed int8 -1", "-1 i8 popcount", []any{bi(8)}},
		{"signed int64 -1", "-1 i64 popcount", []any{bi(64)}},
		{"float64 1.5", "1.5 popcount", []any{bi(11)}},
		{"preserves stack below", "99 7 popcount", []any{bi(99), bi(3)}},
	})
}

func TestStdlibBitOps(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"parity even", "3 parity", []any{bi(0)}},
		{"parity odd", "7 parity", []any{bi(1)}},
		{"mask 0", "0 mask", []any{bi(0)}},
		{"mask 8", "8 mask", []any{bi(0xff)}},
		{"mask 64", "64 mask", []any{new(big.Int).SetUint64(math.MaxUint64)}},
		{"bitlen 0", "0 bitlen", []any{bi(0)}},
		{"bitlen 1", "1 bitlen", []any{bi(1)}},
		{"bitlen 7", "7 bitlen", []any{bi(3)}},
		{"bitlen >64", "1 100 << bitlen", []any{bi(101)}},
		{"bitlen u64max", "u64max bitlen", []any{bi(64)}},
		{"clz 0", "0 clz", []any{bi(64)}},
		{"clz 1", "1 clz", []any{bi(63)}},
		{"clz 7", "7 clz", []any{bi(61)}},
		{"clz u64max", "u64max clz", []any{bi(0)}},
		{"ctz 0", "0 ctz", []any{bi(64)}},
		{"ctz 1", "1 ctz", []any{bi(0)}},
		{"ctz 12", "12 ctz", []any{bi(2)}},
		{"ctz 1<<63", "1 63 << ctz", []any{bi(63)}},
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
		{"do_n", "0 do_n(5 { 2 + })", []any{bi(10)}},
		{"ifelse true", "ifelse(5 { 10 } { 20 })", []any{bi(10)}},
		{"ifelse false", "ifelse(0 { 10 } { 20 })", []any{bi(20)}},
		{"rotl full", "rotl(0x8000000000000001 1)", []any{uint64(3)}},
		{"rotl chained", "0x8000000000000001 rotl(1)", []any{uint64(3)}},
		{"nested min max", "min(10 max(2 8))", []any{bi(8)}},
		{"gcd", "gcd(48 18)", []any{bi(6)}},
		{"do_n lexical no shadow", "10 :=i 0 do_n(3 { i + })", []any{bi(30)}},
		{"while lexical no shadow", "42 :=block 0 3 :=k while({ k 0 > } { block + k 1 - =k })", []any{bi(126)}},
		{"ifelse lexical no shadow", "77 :=then ifelse(1 { then } { 0 })", []any{bi(77)}},
		{"accumulate outer var in do_n", "0 :=total do_n(5 { total 10 + =total }) total", []any{bi(50)}},
	})
}

func TestStdlibFastPathsMatchPureBits(t *testing.T) {
	cases := []string{
		"0 popcount",
		"-1 i8 popcount",
		"u64max popcount",
		"1 100 << popcount",
		"1.5 popcount",
		"0 bitlen",
		"-1 i8 bitlen",
		"0xdeadbeef bitlen",
		"1 100 << bitlen",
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
		"0b101101:6 bpopcount",
		"0b00101:5 bclz",
		"0:4 bclz",
		"0b10100:5 bctz",
		"0:4 bctz",
		"0.1 fdec",
		"-12.5 fdec",
		"1000.0 fdec",
		"0.0 fdec",
		"-0.0 fdec",
		"1.0 fdec",
		"2.0 fdec",
		"1.5 fdec",
		"0.3 f32 fdec",
		"0.3 f32 f64 fdec",
		"0x7f7fffff u32 fbits fdec",
		"0x00000001 u32 fbits fdec",
		"0x0000000000000001 fbits fdec",
		"0xffefffffffffffff fbits fdec",
		"5 fdec",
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
	case strings.HasPrefix(strings.ToLower(s), "0x"):
		s = s[2:]
		base, bpd = 16, 4
	case strings.HasPrefix(strings.ToLower(s), "0b"):
		s = s[2:]
	case strings.HasPrefix(strings.ToLower(s), "d:"):
		s = s[2:]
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
		// Literals, underscores, & width suffixes
		{"empty bitstr", "0:0", []any{mustBS("")}, ""},
		{"zero bitstr width", "0:5", []any{mustBS("00000")}, ""},
		{"bin underscores and width", "0b0010_1:5", []any{mustBS("00101")}, ""},
		{"bin padded width", "0b101:5", []any{mustBS("00101")}, ""},
		{"bin truncated width", "0b10110:3", []any{mustBS("110")}, ""},
		{"hex literal width", "0x0f:8", []any{mustBS("00001111")}, ""},
		{"hex width 5", "0x1f:5", []any{mustBS("11111")}, ""},
		{"hex 128 bit underscores", "0x0123_4567_89ab_cdef_fedc_ba98_7654_3210:128 len", []any{bi(128)}, ""},
		{"dec zero ::", "0::", []any{mustBS("0")}, ""},
		{"dec minimal width ::", "5::", []any{mustBS("101")}, ""},
		{"dec minimal width neg ::", "-1::", []any{mustBS("1")}, ""},
		{"dec minimal width neg -2 ::", "-2::", []any{mustBS("10")}, ""},
		{"dec minimal width neg -129 ::", "-129::", []any{mustBS("101111111")}, ""},
		{"dec padded width", "5:8", []any{mustBS("00000101")}, ""},
		{"dec truncated width", "256:8", []any{mustBS("00000000")}, ""},
		{"dec underscores", "1_000::", []any{mustBS("1111101000")}, ""},
		{"bin >64 bits stays int", "0b1" + strings.Repeat("0", 64), []any{new(big.Int).Lsh(bi(1), 64)}, ""},
		{"bin >64 explicit bitstr", "0b" + strings.Repeat("0", 65) + "1:66", []any{mustBS(strings.Repeat("0", 65) + "1")}, ""},
		{"hex >64 bits stays int", "0x1" + strings.Repeat("0", 16), []any{new(big.Int).Lsh(bi(1), 64)}, ""},
		{"neg hex >64 bits stays int", "-0x1" + strings.Repeat("0", 16), []any{new(big.Int).Neg(new(big.Int).Lsh(bi(1), 64))}, ""},
		{"dec >64 bits stays int", "18446744073709551616", []any{bigIntStr("18446744073709551616")}, ""},

		// Equality
		{"eq same", "0b00101:5 0b00101:5 ==", []any{bi(1)}, ""},
		{"eq diff len", "0b01:2 0b1:1 ==", []any{bi(0)}, ""},
		{"ne diff len", "0b01:2 0b1:1 !=", []any{bi(1)}, ""},

		// Bitwise & implicit left-zero padding
		{"not", "0b00101:5 ~", []any{mustBS("11010")}, ""},
		{"and mixed width", "0b1010:4 0b11:2 &", []any{mustBS("0010")}, ""},
		{"or mixed width", "0b1010:4 0b11:2 |", []any{mustBS("1011")}, ""},
		{"xor mixed width", "0b1010:4 0b11:2 ^", []any{mustBS("1001")}, ""},
		{"shl", "0b1011:4 1 <<", []any{mustBS("10110")}, ""},
		{"shl empty", "0:0 3 <<", []any{mustBS("000")}, ""},
		{"shr", "0b1011:4 1 >>", []any{mustBS("101")}, ""},
		{"shr drop all", "0b1011:4 4 >>", []any{mustBS("")}, ""},
		{"shr drop past len", "0b1011:4 10 >>", []any{mustBS("")}, ""},
		{"shl neg", "0b1011:4 -1 <<", []any{mustBS("101")}, ""},
		{"shr neg", "0b1011:4 -1 >>", []any{mustBS("10110")}, ""},

		// Structural ops (1-based LSB, hi:len)
		{"len", "0b00101:5 len", []any{bi(5)}, ""},
		{"concat", "0b1:1 0b010:3 ++", []any{mustBS("1010")}, ""},
		{"slice low", "0b11010:5 3 3 slice", []any{mustBS("010")}, ""},
		{"slice mid", "0b11010:5 4 3 slice", []any{mustBS("101")}, ""},
		{"slice high", "0b11010:5 5 2 slice", []any{mustBS("11")}, ""},
		{"zext grow", "0b101:3 6 zext", []any{mustBS("000101")}, ""},
		{"zext shrink", "0b11010:5 3 zext", []any{mustBS("010")}, ""},
		{"sext neg", "0b101:3 8 sext", []any{mustBS("11111101")}, ""},
		{"sext pos", "0b0101:4 8 sext", []any{mustBS("00000101")}, ""},

		// Trailing :N, ::N, :hi:len, :: slice & conversion syntax
		{"postfix :N on num", "0b10110:3", []any{mustBS("110")}, ""},
		{"postfix :N zero pad on num", "0b101:5", []any{mustBS("00101")}, ""},
		{"postfix :N zero pad on bitstr", "0b1001:4 :10", []any{mustBS("0000001001")}, ""},
		{"postfix :N zero pad on bitstr var", "0b1001:4 :=x x:10", []any{mustBS("0000001001")}, ""},
		{"postfix :N truncate on bitstr", "0b1001:4 :2", []any{mustBS("01")}, ""},
		{"postfix :hi:len on bitstr", "0b1001:4 :4:2", []any{mustBS("10")}, ""},
		{"postfix ::N on num", "0xdeadbeef u32 ::16", []any{mustBS("0xdead")}, ""},
		{"postfix ::N on f32", "1.5 f32 ::9", []any{mustBS("001111111")}, ""},
		{"postfix ::N on bitstr no space", "0b11010:5::2", []any{mustBS("11")}, ""},
		{"postfix ::N on var", "0b11010:5 :=x x::3", []any{mustBS("110")}, ""},
		{"postfix :: space N is bstr then push", "5 u8 :: 3", []any{mustBS("00000101"), bi(3)}, ""},
		{"postfix :hi:len on hex", "0xdeadbeef:16:8", []any{mustBS("0xbe")}, ""},
		{"postfix :hi:len on f32", "1.5 f32 :31:8", []any{mustBS("01111111")}, ""},
		{"postfix :hi:len on var", "0b11010:5 :=x x:4:3", []any{mustBS("101")}, ""},
		{"postfix :hi:len pad past msb", "0b101:3 :5:4", []any{mustBS("0010")}, ""},
		{"postfix :N:N pad", "0b101:3 :5:5", []any{mustBS("00101")}, ""},
		{"slice pad past msb", "0b101:3 4 2 slice", []any{mustBS("01")}, ""},
		{"slice pad all zero", "0b101:3 8 2 slice", []any{mustBS("00")}, ""},
		{"postfix :: on u8", "5 u8 ::", []any{mustBS("00000101")}, ""},
		{"postfix :: on f32", "2.0 f32 ::", []any{mustBS("0x40000000")}, ""},

		// Conversions to/from Num
		{"untyped zero bstr", "0 ::", []any{mustBS("0")}, ""},
		{"untyped num bstr", "5 ::", []any{mustBS("101")}, ""},
		{"typed num bstr preserves width", "5 u64 ::", []any{mustBS(strings.Repeat("0", 61) + "101")}, ""},
		{"to u8", "0b00001111:8 u8", []any{uint8(15)}, ""},
		{"to i8 sign ext", "0b1111:4 i8", []any{int8(-1)}, ""},
		{"to i64 sign ext", "0b1111:4 i64", []any{int64(-1)}, ""},
		{"to f32", "0x40000000:32 fbits", []any{float32(2.0)}, ""},
		{"to f64", "0x3ff0000000000000:64 fbits", []any{float64(1.0)}, ""},

		// Arithmetic & Comparisons
		{"add same width", "0b0001:4 0b0010:4 +", []any{mustBS("0011")}, ""},
		{"add carry grows width", "0b1111:4 0b0001:4 +", []any{mustBS("10000")}, ""},
		{"sub no borrow", "0b1010:4 0b0011:4 -", []any{mustBS("0111")}, ""},
		{"sub borrow wraps", "0:4 0b0001:4 -", []any{mustBS("1111")}, ""},
		{"mul grows width", "0b1111:4 0b1111:4 *", []any{mustBS("11100001")}, ""},
		{"mul keeps input width", "0b0010:4 0b0011:4 *", []any{mustBS("0110")}, ""},
		{"div", "0b1111:4 0b010:3 /", []any{mustBS("0111")}, ""},
		{"mod", "0b1010:4 3 %", []any{mustBS("0001")}, ""},
		{"exp grows width", "0b10:2 0b100:3 **", []any{mustBS("10000")}, ""},
		{"exp neg num", "0b101:3 -1 **", []any{mustBS("000")}, ""},
		{"negate", "0b0001:4 neg", []any{mustBS("1111")}, ""},
		{"negate zero", "0:4 neg", []any{mustBS("0000")}, ""},
		{"mixed add untyped", "0b101:3 1 +", []any{mustBS("110")}, ""},
		{"mixed add untyped reversed", "1 0b1111:4 +", []any{mustBS("10000")}, ""},
		{"mixed add >64 bit bitstr", "18446744073709551616:: 1 +", []any{mustBS("1" + strings.Repeat("0", 63) + "1")}, ""},
		{"mixed add typed u8", "0b101:3 1 u8 +", []any{mustBS("00000110")}, ""},
		{"mixed bitwise untyped", "0b101:3 1 &", []any{mustBS("001")}, ""},
		{"cmp lt lex", "0b01:2 0b1:1 <", []any{bi(1)}, ""},
		{"cmp lt prefix tiebreak", "0b10:2 0b100:3 <", []any{bi(1)}, ""},
		{"cmp lt empty prefix", "0:0 0:1 <", []any{bi(1)}, ""},
		{"cmp lt msb", "0b0010:4 0b11:2 <", []any{bi(1)}, ""},
		{"cmp mixed", "0b101:3 6 <", []any{bi(1)}, ""},
		{"cmp mixed eq same min width", "0b101:3 5 ==", []any{bi(1)}, ""},
		{"cmp mixed eq diff width", "0b0101:4 5 ==", []any{bi(0)}, ""},
		{"cmp mixed le", "0b0101:4 5 <=", []any{bi(1)}, ""},
		{"cmp mixed gt", "10 0b0101:4 >", []any{bi(1)}, ""},
		{"cmp mixed ge lex", "0b0101:4 5 >=", []any{bi(0)}, ""},
		{"cmp mixed gt lex prefix", "0b1010:4 5 >", []any{bi(1)}, ""},
		{"cond on bitstr empty", "0:0 { 42 } @?", []any{}, ""},
		{"cond on bitstr wide zero", "0:3 { 42 } @?", []any{}, ""},
		{"cond on bitstr nonzero", "0b001:3 { 42 } @?", []any{bi(42)}, ""},

		// Errors
		{"div by zero", "0b101:3 0:3 /", nil, "divide by zero"},
		{"mod by zero", "0b101:3 0:3 %", nil, "divide by zero"},
		{"slice high oob", "0b101:3 ::4", nil, "out of range"},
		{"slice len gt hi oob", "0b101:3 2 3 slice", nil, "out of range"},
		{"fbits bad len", "0b101:3 fbits", nil, "fbits requires 32 or 64 bits"},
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
		{"hi num", "hi(0xdeadbeef u32 16)", []any{mustBS("0xdead")}},
		{"hi bitstr", "hi(0b11010:5 2)", []any{mustBS("11")}},
		{"lo num", "lo(0xdeadbeef u32 16)", []any{mustBS("0xbeef")}},
		{"split", "split(0b11010:5 3)", []any{mustBS("11"), mustBS("010")}},
		{"repeat", "repeat(0b10:2 4)", []any{mustBS("10101010")}},
		{"bpopcount", "bpopcount(0b101101:6)", []any{bi(4)}},
		{"bclz nonzero", "bclz(0b00101:5)", []any{bi(2)}},
		{"bclz all zero", "bclz(0:4)", []any{bi(4)}},
		{"bctz nonzero", "bctz(0b10100:5)", []any{bi(2)}},
		{"bctz all zero", "bctz(0:4)", []any{bi(4)}},
		{"brotl", "brotl(0b10110:5 2)", []any{mustBS("11010")}},
		{"brotr", "brotr(0b10110:5 2)", []any{mustBS("10101")}},
		{"bbitrev", "bbitrev(0b11001:5)", []any{mustBS("10011")}},
		{"f32parts", "f32parts(-2.0)", []any{mustBS("1"), mustBS("10000000"), mustBS(strings.Repeat("0", 23))}},
		{"f32join", "f32join(0:1 0x80:8 0:1)", []any{float32(2.0)}},
		{"f64parts and join", "f64parts(1.5) f64join", []any{float64(1.5)}},
		{"fact bitstr", "fact(21::)", []any{mustBS("d:51090942171709440000")}},
		{"gcd bitstr", "gcd(100000000000000000000:: 25000000000000000000::)", []any{mustBS("d:25000000000000000000")}},
		{"gcd big int", "gcd(100000000000000000000 25000000000000000000)", []any{bigIntStr("25000000000000000000")}},
		{"mod bitstr", "mod(0b1010:4 3)", []any{mustBS("0001")}},
		{"u8 bstr", "5 u8 bstr", []any{mustBS("00000101")}},
		{"f32 bstr", "2.0 f32 bstr", []any{mustBS("0x40000000")}},
		{"at lsb", "0b1010:4 1 at", []any{uint64(0)}},
		{"at msb", "0b1010:4 4 at", []any{uint64(1)}},
		{"at num", "5 3 at", []any{uint64(1)}},
		{"succ bitstr keeps width", "0b0001:4 succ", []any{mustBS("0010")}},
		{"succ bitstr grows width", "0b1111:4 succ", []any{mustBS("10000")}},
		{"pred bitstr", "0b0010:4 pred", []any{mustBS("0001")}},
		{"pred bitstr wraps", "0:4 pred", []any{mustBS("1111")}},
		{"pred bitstr empty", "0:0 pred", []any{mustBS("")}},
		{"ulp bitstr", "0b0101:4 ulp", []any{mustBS("0001")}},
		{"ulp bitstr empty", "0:0 ulp", []any{mustBS("1")}},
		{"succ f32", "2.0 f32 succ", []any{float32(math.Nextafter32(2.0, float32(math.Inf(1))))}},
		{"pred f32", "2.0 f32 pred", []any{float32(math.Nextafter32(2.0, float32(math.Inf(-1))))}},
		{"ulp f32", "2.0 f32 ulp", []any{float32(math.Nextafter32(2.0, float32(math.Inf(1))) - 2.0)}},
		{"succ f64 +0", "0.0 succ", []any{float64(math.SmallestNonzeroFloat64)}},
		{"succ f64 -0", "-0.0 succ", []any{float64(math.SmallestNonzeroFloat64)}},
		{"pred f64 +0", "0.0 pred", []any{float64(-math.SmallestNonzeroFloat64)}},
		{"pred f64 +inf", "1.0 0.0 / pred", []any{float64(math.MaxFloat64)}},
		{"succ f64 -inf", "-1.0 0.0 / succ", []any{float64(-math.MaxFloat64)}},
		{"succ int wraps", "i8max after", []any{int8(math.MinInt8)}},
		{"pred uint wraps", "0 u8 prev", []any{uint8(math.MaxUint8)}},
		{"pred signed wraps", "i8min before", []any{int8(math.MaxInt8)}},
		{"ulp i32", "5 i32 ulp", []any{int32(1)}},
		{"ulp f64", "2.0 ulp", []any{float64(math.Nextafter(2.0, math.Inf(1)) - 2.0)}},
		{"bs_ucmp diff width", "bs_ucmp(0b0101:4 5)", []any{bi(0)}},
		{"bs_ucmp lt", "bs_ucmp(0b10:2 0b0100:4)", []any{bi(-1)}},
		{"succ nan", "0.0 0.0 / succ", []any{math.NaN()}},
		{"pred nan", "0.0 0.0 / pred", []any{math.NaN()}},
		{"ulp nan", "0.0 0.0 / ulp", []any{math.NaN()}},
	})

	for _, tc := range []struct {
		name        string
		script      string
		expectedErr string
	}{
		{"at oob", "0b101:3 4 at", "at_index_out_of_range"},
		{"at zero oob", "0b101:3 0 at", "at_index_out_of_range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stack Stack
			vars := make(map[string]any)
			if err := loadStdlib(&stack, vars); err != nil {
				t.Fatalf("loadStdlib failed: %v", err)
			}
			_, err := run(&stack, vars, stringInput(tc.script))
			assertRunResult(t, &stack, err, nil, tc.expectedErr)
		})
	}
}

func TestBitStringPrint(t *testing.T) {
	bs := mustBS("0x0f")
	if got := bs.Short(); got != "0b00001111:8 (bitstr[8])" {
		t.Errorf("Short() = %q", got)
	}
	out := bs.String()
	for _, want := range []string{"bitstr[8]", "0b00001111:8", "0x0f:8", "popcnt  4", "uint    15"} {
		if !strings.Contains(out, want) {
			t.Errorf("String() missing %q:\n%s", want, out)
		}
	}
	if got := mustBS("").Short(); got != "0:0 (bitstr[0])" {
		t.Errorf("empty Short() = %q", got)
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
			script:         "1_000 2 + 0x1_0 // comment\n-3.14",
			expectedTokens: []any{bi(1000), bi(2), OpCallVar("+"), bi(16), float64(-3.14)},
		},
		{
			name:           "multiline with later comment",
			script:         "1 2 +\n// comment\n3 +",
			expectedTokens: []any{bi(1), bi(2), OpCallVar("+"), bi(3), OpCallVar("+")},
		},
		{
			name:           "all operators",
			script:         "<< >> ** * / % - + ^ | & ~ == != < <= > >=",
			expectedTokens: []any{OpCallVar("<<"), OpCallVar(">>"), OpCallVar("**"), OpCallVar("*"), OpCallVar("/"), OpCallVar("%"), OpCallVar("-"), OpCallVar("+"), OpCallVar("^"), OpCallVar("|"), OpCallVar("&"), OpCallVar("~"), OpCallVar("=="), OpCallVar("!="), OpCallVar("<"), OpCallVar("<="), OpCallVar(">"), OpCallVar(">=")},
		},
		{
			name:           "conditional execute operators",
			script:         "@ @?",
			expectedTokens: []any{OpCallVar("@"), OpCallVar("@?")},
		},
		{
			name:           "call syntax",
			script:         "@(1 2) foo(3 4) +(5 6)",
			expectedTokens: []any{OpStartCall, bi(1), bi(2), OpEndCall, OpUseVar("foo"), OpStartCall, bi(3), bi(4), OpEndCall, OpUseVar("+"), OpStartCall, bi(5), bi(6), OpEndCall},
		},
		{
			name:           "variables and symbolic names",
			script:         ":=x =x 'x x d:3 '+ '^ :=empty? empty? :=(a b) =(a b) :=pi// Pi",
			expectedTokens: []any{OpDeclVar("x"), OpSetVar("x"), OpUseVar("x"), OpCallVar("x"), OpCallVar("d"), bi(3), OpZext, OpUseVar("+"), OpUseVar("^"), OpDeclVar("empty?"), OpCallVar("empty?"), OpDeclVar("b"), OpDeclVar("a"), OpSetVar("b"), OpSetVar("a"), OpDeclVar("pi")},
		},
		{
			name:           "bitstring tokens",
			script:         "0b01:2 0x0f:5 :4 ::4 :8:4 :: 4 :: ++ len slice at zext sext bstr",
			expectedTokens: []any{bi(1), bi(2), OpZext, bi(15), bi(5), OpZext, bi(4), OpZext, bi(4), OpSliceHigh, bi(8), bi(4), OpSlice, OpBitStr, bi(4), OpBitStr, OpCallVar("++"), OpCallVar("len"), OpCallVar("slice"), OpCallVar("at"), OpCallVar("zext"), OpCallVar("sext"), OpCallVar("bstr")},
		},
		{
			name:           "builtin vars with comment",
			script:         "1 $# $_ $^ # comment",
			expectedTokens: []any{bi(1), OpBuiltinVar('#'), OpBuiltinVar('_'), OpBuiltinVar('^')},
		},
		{
			name:        "quote syntax error",
			script:      "1 2 '",
			expectedErr: `syntax error at "'"`,
		},
		{
			name:        "builtin var syntax error",
			script:      "1 2 $dup",
			expectedErr: `syntax error at "$dup"`,
		},
		{
			name:        "invalid bin digits require whitespace",
			script:      "0b123123",
			expectedErr: `syntax error at "0b123123"`,
		},
		{
			name:        "invalid hex literal suffix",
			script:      "0x1g",
			expectedErr: `syntax error at "0x1g"`,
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
		if got, ok := vars["answer"].(Num); !ok || got.toBigInt().Cmp(bi(42)) != 0 {
			t.Fatalf("expected $answer = 42, got %#v", vars["answer"])
		}
	})
}

func TestFDec(t *testing.T) {
	testCases := []struct {
		name          string
		script        string
		expectedStack []any
		expectedErr   string
	}{
		{"0.1", "0.1 fdec", []any{int64(1), int64(-1), uint64(1)}, ""},
		{"-12.5", "-12.5 fdec", []any{int64(-1), int64(-1), uint64(125)}, ""},
		{"1000.0", "1000.0 fdec", []any{int64(1), int64(3), uint64(1)}, ""},
		{"+0.0", "0.0 fdec", []any{int64(1), int64(0), uint64(0)}, ""},
		{"-0.0", "-0.0 fdec", []any{int64(-1), int64(0), uint64(0)}, ""},
		{"f32 0.3 shortest", "0.3 f32 fdec", []any{int64(1), int64(-1), uint64(3)}, ""},
		{"f32 widened to f64", "0.3 f32 f64 fdec", []any{int64(1), int64(-17), uint64(30000001192092896)}, ""},
		{"f64 min subnorm", "0x0000000000000001 fbits fdec", []any{int64(1), int64(-324), uint64(5)}, ""},
		{"-f64 max", "0xffefffffffffffff fbits fdec", []any{int64(-1), int64(292), uint64(17976931348623157)}, ""},
		{"int promotes to f64", "5 fdec", []any{int64(1), int64(0), uint64(5)}, ""},
		{"+inf error", "1.0 0.0 / fdec", nil, "finite float"},
		{"-inf error", "-1.0 0.0 / fdec", nil, "finite float"},
		{"nan error", "0.0 0.0 / fdec", nil, "finite float"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var stack Stack
			vars := make(map[string]any)
			if err := loadStdlib(&stack, vars); err != nil {
				t.Fatalf("loadStdlib failed: %v", err)
			}
			_, err := run(&stack, vars, stringInput(tc.script))
			assertRunResult(t, &stack, err, tc.expectedStack, tc.expectedErr)
		})
	}
}

func TestDecInfEnc(t *testing.T) {
	runWithStdlib(t, []struct {
		name          string
		script        string
		expectedStack []any
	}{
		{"+0", "0.0 decinf_enc", []any{mustBS("10")}},
		{"-0", "-0.0 decinf_enc", []any{mustBS("01")}},
		{"+inf", "1.0 0.0 / decinf_enc", []any{mustBS("11")}},
		{"-inf", "-1.0 0.0 / decinf_enc", []any{mustBS("00")}},
		{"nan", "0.0 0.0 / decinf_enc", []any{mustBS("111")}},
		{"1.0", "1.0 decinf_enc", []any{mustBS("101000001")}},
		{"42", "42 decinf_enc", []any{mustBS("1010101000011001000")}},
		{"-42", "-42 decinf_enc", []any{mustBS("0001001011100100000")}},
		{"1.23", "1.23 decinf_enc", []any{mustBS("1010000010011100110")}},
		{"0.1", "0.1 decinf_enc", []any{mustBS("100100001")}},
		{"-0.1", "-0.1 decinf_enc", []any{mustBS("001011001")}},
		{"-9.99", "-9.99 decinf_enc", []any{mustBS("0001100000000001010")}},
		{"f32 0.3", "0.3 f32 decinf_enc", []any{mustBS("100100011")}},
	})

	// Verify native BitString lexicographical order across sorted values,
	// running with pure stdlibScript (no Go fast paths) to test pure-bits end-to-end too.
	orderedExprs := []string{
		"-1.0 0.0 /",          // -Inf
		"f64min",              // ~-1.8e308
		"-1000.0",             // negative E > 0
		"-42.0",               // negative integer
		"-9.99",               // leading zero after 10 - m
		"-4.1",                // shorter prefix than -4.0999
		"-4.0999",             // 2-declet extension after -4.1
		"-1.23",               // negative fractional
		"-1.001",              // close negative boundary
		"-1.0",                // exact power of 10 negative
		"-0.1",                // negative E = -1
		"-0.01",               // negative E = -2
		"-0.0000000000000001", // negative tiny
		"f64minsubnorm neg",   // -5e-324
		"-0.0",                // -0
		"0.0",                 // +0
		"f64minsubnorm",       // 5e-324
		"0.0000000000000001",  // positive tiny
		"0.01",                // positive E = -2
		"0.1",                 // positive E = -1
		"1.0",                 // exact power of 10
		"1.0001",              // 2 declets
		"1.001",               // close boundary
		"1.23",                // 1 declet
		"4.2",                 // 1 fractional digit
		"42.0",                // positive E = 1
		"1000.0",              // positive E = 3
		"f64max",              // ~1.8e308
		"1.0 0.0 /",           // +Inf
		"0.0 0.0 /",           // NaN (sorts after +Inf in Figure 11)
	}

	encodeAll := func(t *testing.T, withFast bool) []BitString {
		t.Helper()
		var stack Stack
		vars := make(map[string]any)
		if withFast {
			if err := loadStdlib(&stack, vars); err != nil {
				t.Fatalf("loadStdlib failed: %v", err)
			}
		} else {
			if _, err := run(&stack, vars, stringInput(stdlibScript)); err != nil {
				t.Fatalf("stdlibScript failed: %v", err)
			}
		}
		out := make([]BitString, len(orderedExprs))
		for i, expr := range orderedExprs {
			stack.s = nil
			if _, err := run(&stack, vars, stringInput(expr+" decinf_enc")); err != nil {
				t.Fatalf("encode(%q) failed: %v", expr, err)
			}
			if stack.Len() != 1 {
				t.Fatalf("encode(%q) stack len = %d, want 1", expr, stack.Len())
			}
			bs, ok := stack.Top().(BitString)
			if !ok {
				t.Fatalf("encode(%q) got %T, want BitString", expr, stack.Top())
			}
			out[i] = bs
		}
		return out
	}

	fastEnc := encodeAll(t, true)
	pureEnc := encodeAll(t, false)
	for i := range orderedExprs {
		if !fastEnc[i].Equals(pureEnc[i]) {
			t.Fatalf("%q mismatch: fast=%s pure=%s", orderedExprs[i], fastEnc[i].Short(), pureEnc[i].Short())
		}
		if i > 0 && fastEnc[i-1].OpLt(fastEnc[i]).AsUint() != 1 {
			t.Fatalf("order violated for %q (%s) < %q (%s)",
				orderedExprs[i-1], fastEnc[i-1].Short(), orderedExprs[i], fastEnc[i].Short())
		}
	}
}
