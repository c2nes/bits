package main

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

type Num struct {
	val   any
	typed bool
}

func (n Num) Bits() int {
	switch n.val.(type) {
	case int8, uint8:
		return 8
	case int16, uint16:
		return 16
	case int32, uint32, float32:
		return 32
	default:
		return 64
	}
}

func (n Num) WithBits(bits int) Num {
	if n.CanFloat() {
		switch bits {
		case 32:
			return Num{float32(n.Float()), n.typed}
		case 64:
			return Num{n.Float(), n.typed}
		default:
			panic("invalid float bits")
		}
	}
	if n.CanInt() {
		switch bits {
		case 8:
			return Num{int8(n.Int()), n.typed}
		case 16:
			return Num{int16(n.Int()), n.typed}
		case 32:
			return Num{int32(n.Int()), n.typed}
		case 64:
			return Num{n.Int(), n.typed}
		default:
			panic("invalid int bits")
		}
	}
	switch bits {
	case 8:
		return Num{uint8(n.Uint()), n.typed}
	case 16:
		return Num{uint16(n.Uint()), n.typed}
	case 32:
		return Num{uint32(n.Uint()), n.typed}
	case 64:
		return Num{n.Uint(), n.typed}
	default:
		panic("invalid uint bits")
	}
}

func (n Num) CanFloat() bool {
	switch n.val.(type) {
	case float32, float64:
		return true
	default:
		return false
	}
}

func (n Num) Float() float64 {
	switch val := n.val.(type) {
	case float32:
		return float64(val)
	case float64:
		return val
	default:
		panic("not a float")
	}
}

func (n Num) AsFloat() float64 {
	switch {
	case n.CanFloat():
		return n.Float()
	case n.CanInt():
		return float64(n.Int())
	case n.IsBigInt():
		f, _ := new(big.Float).SetInt(n.val.(*big.Int)).Float64()
		return f
	default:
		return float64(n.Uint())
	}
}

func (n Num) IsBigInt() bool {
	_, ok := n.val.(*big.Int)
	return ok
}

func (n Num) isSignedInt() bool {
	if n.CanInt() {
		return true
	}
	bi, ok := n.val.(*big.Int)
	return ok && bi.Sign() < 0
}

func low64(bi *big.Int) uint64 {
	u := bi.Uint64()
	if bi.Sign() < 0 {
		return -u
	}
	return u
}

func (n Num) toBigInt() *big.Int {
	switch val := n.val.(type) {
	case *big.Int:
		return val
	case int8:
		return big.NewInt(int64(val))
	case int16:
		return big.NewInt(int64(val))
	case int32:
		return big.NewInt(int64(val))
	case int64:
		return big.NewInt(val)
	case uint8:
		return new(big.Int).SetUint64(uint64(val))
	case uint16:
		return new(big.Int).SetUint64(uint64(val))
	case uint32:
		return new(big.Int).SetUint64(uint64(val))
	case uint64:
		return new(big.Int).SetUint64(val)
	default:
		panic(fmt.Sprintf("not an integer: %T(%#v)", n.val, n.val))
	}
}

func (n Num) CanInt() bool {
	switch n.val.(type) {
	case int8, int16, int32, int64:
		return true
	default:
		return false
	}
}

func (n Num) Int() int64 {
	switch val := n.val.(type) {
	case int8:
		return int64(val)
	case int16:
		return int64(val)
	case int32:
		return int64(val)
	case int64:
		return val
	default:
		panic("not an int")
	}
}

func (n Num) AsInt() int64 {
	switch {
	case n.CanFloat():
		return int64(n.Float())
	case n.CanInt():
		return n.Int()
	case n.IsBigInt():
		return int64(low64(n.val.(*big.Int)))
	default:
		return int64(n.Uint())
	}
}

func (n Num) CanUint() bool {
	switch n.val.(type) {
	case uint8, uint16, uint32, uint64:
		return true
	default:
		return false
	}
}

func (n Num) Uint() uint64 {
	switch val := n.val.(type) {
	case uint8:
		return uint64(val)
	case uint16:
		return uint64(val)
	case uint32:
		return uint64(val)
	case uint64:
		return val
	default:
		panic(fmt.Errorf("not an uint: %T(%#v)", n.val, n.val))
	}
}

func (n Num) AsUint() uint64 {
	switch {
	case n.CanFloat():
		return uint64(n.Float())
	case n.CanInt():
		return uint64(n.Int())
	case n.IsBigInt():
		return low64(n.val.(*big.Int))
	default:
		return n.Uint()
	}
}

func (n Num) AsBits() uint64 {
	switch val := n.val.(type) {
	case float32:
		return uint64(math.Float32bits(val))
	case float64:
		return math.Float64bits(n.AsFloat())
	default:
		return n.AsUint()
	}
}

func (n Num) OpInt() Num {
	if n.IsBigInt() {
		return Num{new(big.Int).Set(n.val.(*big.Int)), false}
	}
	if n.CanFloat() {
		f := n.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			panic(fmt.Sprintf("cannot convert %v to int", f))
		}
		bi, _ := new(big.Float).SetFloat64(f).Int(nil)
		return Num{bi, false}
	}
	return Num{n.toBigInt(), false}
}

func (n Num) OpI8() Num  { return Num{int8(n.AsInt()), true} }
func (n Num) OpI16() Num { return Num{int16(n.AsInt()), true} }
func (n Num) OpI32() Num { return Num{int32(n.AsInt()), true} }
func (n Num) OpI64() Num { return Num{int64(n.AsInt()), true} }
func (n Num) OpU8() Num  { return Num{uint8(n.AsUint()), true} }
func (n Num) OpU16() Num { return Num{uint16(n.AsUint()), true} }
func (n Num) OpU32() Num { return Num{uint32(n.AsUint()), true} }
func (n Num) OpU64() Num { return Num{uint64(n.AsUint()), true} }
func (n Num) OpF32() Num { return Num{float32(n.AsFloat()), true} }
func (n Num) OpF64() Num { return Num{float64(n.AsFloat()), true} }

type Integer64 interface{ int64 | uint64 }
type Num64 interface{ Integer64 | float64 }

type F64Binary func(x, y float64) float64
type I64Binary func(x, y int64) int64
type U64Binary func(x, y uint64) uint64
type BigBinary func(x, y *big.Int) *big.Int

func outBits(nums ...Num) (int, bool) {
	maxTyped := 0
	typed := false
	for _, num := range nums {
		bits := num.Bits()
		if num.typed {
			typed = true
			if bits > maxTyped {
				maxTyped = bits
			}
		}
	}
	if !typed {
		return 64, false
	}
	return maxTyped, typed
}

func dispatchBinary(n, m Num, fnF64 F64Binary, fnI64 I64Binary, fnU64 U64Binary, fnBig BigBinary) Num {
	w, typed := outBits(n, m)
	if n.CanFloat() || m.CanFloat() {
		return Num{fnF64(n.AsFloat(), m.AsFloat()), typed}.WithBits(w)
	}
	if n.IsBigInt() && m.IsBigInt() {
		return Num{fnBig(n.val.(*big.Int), m.val.(*big.Int)), false}
	}
	if n.isSignedInt() || m.isSignedInt() {
		return Num{fnI64(n.AsInt(), m.AsInt()), typed}.WithBits(w)
	}
	return Num{fnU64(n.AsUint(), m.AsUint()), typed}.WithBits(w)
}

func add[N Num64](n, m N) N         { return n + m }
func addBig(x, y *big.Int) *big.Int { return new(big.Int).Add(x, y) }

func (n Num) OpAdd(m Num) Num {
	return dispatchBinary(n, m, add[float64], add[int64], add[uint64], addBig)
}

func sub[N Num64](n, m N) N         { return n - m }
func subBig(x, y *big.Int) *big.Int { return new(big.Int).Sub(x, y) }

func (n Num) OpSub(m Num) Num {
	return dispatchBinary(n, m, sub[float64], sub[int64], sub[uint64], subBig)
}

func mul[N Num64](n, m N) N         { return n * m }
func mulBig(x, y *big.Int) *big.Int { return new(big.Int).Mul(x, y) }

func (n Num) OpMul(m Num) Num {
	return dispatchBinary(n, m, mul[float64], mul[int64], mul[uint64], mulBig)
}

func div[N Num64](n, m N) N { return n / m }
func divBig(x, y *big.Int) *big.Int {
	if y.Sign() == 0 {
		panic("runtime error: integer divide by zero")
	}
	return new(big.Int).Quo(x, y)
}

func (n Num) OpDiv(m Num) Num {
	return dispatchBinary(n, m, div[float64], div[int64], div[uint64], divBig)
}

func modInt[N Integer64](n, m N) N { return n % m }
func modBig(x, y *big.Int) *big.Int {
	if y.Sign() == 0 {
		panic("runtime error: integer divide by zero")
	}
	return new(big.Int).Rem(x, y)
}

func (n Num) OpMod(m Num) Num {
	return dispatchBinary(n, m, math.Mod, modInt[int64], modInt[uint64], modBig)
}

func expFloat(n, m float64) float64 { return math.Pow(n, m) }
func expInt[N Integer64](n, m N) N {
	if n == 1 || m == 0 {
		return 1
	}
	if m < 0 {
		return 0
	}
	acc := N(1)
	for ; m > 0; m-- {
		acc *= n
	}
	return acc
}

func expBig(x, y *big.Int) *big.Int {
	if y.Sign() < 0 {
		return big.NewInt(0)
	}
	return new(big.Int).Exp(x, y, nil)
}

func (n Num) OpExp(m Num) Num {
	return dispatchBinary(n, m, expFloat, expInt[int64], expInt[uint64], expBig)
}

func (n Num) OpShl(m Num) Num {
	shift := int(m.AsInt())
	if bi, ok := n.val.(*big.Int); ok {
		if shift < 0 {
			return Num{new(big.Int).Rsh(bi, uint(-shift)), false}
		}
		return Num{new(big.Int).Lsh(bi, uint(shift)), false}
	}
	var val any
	if n.CanFloat() {
		val = math.Ldexp(n.Float(), shift)
	} else if n.CanInt() {
		if shift < 0 {
			val = n.Int() >> -shift
		} else {
			val = n.Int() << shift
		}
	} else {
		if shift < 0 {
			val = n.Uint() >> -shift
		} else {
			val = n.Uint() << shift
		}
	}
	return Num{val, n.typed}.WithBits(n.Bits())
}

func (n Num) OpShr(m Num) Num {
	shift := int(m.AsInt())
	if bi, ok := n.val.(*big.Int); ok {
		if shift < 0 {
			return Num{new(big.Int).Lsh(bi, uint(-shift)), false}
		}
		return Num{new(big.Int).Rsh(bi, uint(shift)), false}
	}
	var val any
	if n.CanFloat() {
		val = math.Ldexp(n.Float(), -shift)
	} else if n.CanInt() {
		if shift < 0 {
			val = n.Int() << -shift
		} else {
			val = n.Int() >> shift
		}
	} else {
		if shift < 0 {
			val = n.Uint() << -shift
		} else {
			val = n.Uint() >> shift
		}
	}
	return Num{val, n.typed}.WithBits(n.Bits())
}

func (n Num) OpNeg() Num {
	if bi, ok := n.val.(*big.Int); ok {
		return Num{new(big.Int).Neg(bi), false}
	}
	return n.OpMul(Num{big.NewInt(-1), false})
}

func dispatchBitwiseBinary(n, m Num, op func(x, y uint64) uint64, opBig BigBinary) Num {
	if n.CanFloat() || m.CanFloat() {
		x := n.AsBits()
		y := m.AsBits()
		out := op(x, y)
		nbits, typed := outBits(n, m)
		if nbits == 64 {
			return Num{math.Float64frombits(out), typed}
		} else {
			return Num{math.Float32frombits(uint32(out)), typed}
		}
	}
	if n.IsBigInt() && m.IsBigInt() {
		return Num{opBig(n.val.(*big.Int), m.val.(*big.Int)), false}
	}
	if n.isSignedInt() || m.isSignedInt() {
		x := n.AsUint()
		y := m.AsUint()
		val := Num{op(x, y), false}.AsInt()
		nbits, typed := outBits(n, m)
		return Num{val, typed}.WithBits(nbits)
	}
	x := n.AsUint()
	y := m.AsUint()
	nbits, typed := outBits(n, m)
	return Num{op(x, y), typed}.WithBits(nbits)
}

func dispatchBitwiseUnary(n Num, op func(x uint64) uint64, opBig func(*big.Int) *big.Int) Num {
	if bi, ok := n.val.(*big.Int); ok {
		return Num{opBig(bi), false}
	}
	if n.CanFloat() {
		x := math.Float64bits(n.Float())
		val := math.Float64frombits(op(x))
		return Num{val, n.typed}.WithBits(n.Bits())
	}
	if n.CanInt() {
		x := n.AsUint()
		val := Num{op(x), n.typed}.AsInt()
		return Num{val, n.typed}.WithBits(n.Bits())
	}
	return Num{op(n.Uint()), n.typed}.WithBits(n.Bits())
}

func (n Num) OpXor(m Num) Num {
	return dispatchBitwiseBinary(n, m, func(x, y uint64) uint64 {
		return x ^ y
	}, func(x, y *big.Int) *big.Int {
		return new(big.Int).Xor(x, y)
	})
}

func (n Num) OpOr(m Num) Num {
	return dispatchBitwiseBinary(n, m, func(x, y uint64) uint64 {
		return x | y
	}, func(x, y *big.Int) *big.Int {
		return new(big.Int).Or(x, y)
	})
}

func (n Num) OpAnd(m Num) Num {
	return dispatchBitwiseBinary(n, m, func(x, y uint64) uint64 {
		return x & y
	}, func(x, y *big.Int) *big.Int {
		return new(big.Int).And(x, y)
	})
}

func (n Num) OpNot() Num {
	return dispatchBitwiseUnary(n, func(x uint64) uint64 {
		return ^x
	}, func(x *big.Int) *big.Int {
		return new(big.Int).Not(x)
	})
}

func (n Num) OpBits() Num {
	if bi, ok := n.val.(*big.Int); ok {
		if bi.Sign() < 0 {
			panic("bits requires finite width or non-negative int")
		}
		return Num{new(big.Int).Set(bi), false}
	}
	return Num{n.AsBits(), n.typed}.WithBits(n.Bits())
}

func (n Num) OpFloatFromBits() Num {
	switch n.Bits() {
	case 64:
		return Num{math.Float64frombits(n.AsBits()), n.typed}
	default:
		return Num{math.Float32frombits(uint32(n.AsBits())), n.typed}
	}
}

func cmpFloatInt(f float64, m Num) (int, bool) {
	if math.IsNaN(f) {
		return 0, false
	}
	if math.IsInf(f, 1) {
		return 1, true
	}
	if math.IsInf(f, -1) {
		return -1, true
	}
	bf := new(big.Float).SetFloat64(f)
	bi := new(big.Float).SetInt(m.toBigInt())
	return bf.Cmp(bi), true
}

func cmpNum(n, m Num) (int, bool) {
	switch {
	case n.CanFloat() && m.CanFloat():
		x, y := n.Float(), m.Float()
		if math.IsNaN(x) || math.IsNaN(y) {
			return 0, false
		}
		if x < y {
			return -1, true
		}
		if x > y {
			return 1, true
		}
		return 0, true
	case n.CanFloat():
		return cmpFloatInt(n.Float(), m)
	case m.CanFloat():
		c, ok := cmpFloatInt(m.Float(), n)
		return -c, ok
	default:
		return n.toBigInt().Cmp(m.toBigInt()), true
	}
}

func boolNum(b bool) Num {
	if b {
		return Num{big.NewInt(1), false}
	}
	return Num{big.NewInt(0), false}
}

func (n Num) OpEq(m Num) Num { c, ok := cmpNum(n, m); return boolNum(ok && c == 0) }
func (n Num) OpNe(m Num) Num { c, ok := cmpNum(n, m); return boolNum(!ok || c != 0) }
func (n Num) OpLt(m Num) Num { c, ok := cmpNum(n, m); return boolNum(ok && c < 0) }
func (n Num) OpLe(m Num) Num { c, ok := cmpNum(n, m); return boolNum(ok && c <= 0) }
func (n Num) OpGt(m Num) Num { c, ok := cmpNum(n, m); return boolNum(ok && c > 0) }
func (n Num) OpGe(m Num) Num { c, ok := cmpNum(n, m); return boolNum(ok && c >= 0) }

// OpFDec decomposes a finite float into shortest round-trip decimal parts:
// (sign in {-1, +1}, base-10 exponent, unsigned mantissa) where value = sign * man * 10^exp10.
func (n Num) OpFDec() (Num, Num, Num) {
	f := n.AsFloat()
	bitSize := 64
	if _, ok := n.val.(float32); ok {
		bitSize = 32
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		panic(fmt.Sprintf("fdec requires finite float, got %v", n.val))
	}
	sign := int64(1)
	if math.Signbit(f) {
		sign = -1
		f = math.Abs(f)
	}
	if f == 0 {
		return Num{sign, false}, Num{int64(0), false}, Num{uint64(0), false}
	}

	s := strconv.FormatFloat(f, 'e', -1, bitSize)
	mantStr, expStr, ok := strings.Cut(s, "e")
	if !ok {
		panic(fmt.Sprintf("fdec: unexpected format %q", s))
	}
	exp10, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil {
		panic(err)
	}
	intPart, fracPart, hasDot := strings.Cut(mantStr, ".")
	digits := intPart + fracPart
	if hasDot {
		exp10 -= int64(len(fracPart))
	}
	trimmed := strings.TrimRight(digits, "0")
	exp10 += int64(len(digits) - len(trimmed))
	man, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil {
		panic(err)
	}
	return Num{sign, false}, Num{exp10, false}, Num{man, false}
}
