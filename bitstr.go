package main

import (
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"strings"
)

type BitString struct {
	bits *big.Int
	len  int
}

func maskBig(n int) *big.Int {
	if n <= 0 {
		return big.NewInt(0)
	}
	m := new(big.Int).Lsh(big.NewInt(1), uint(n))
	return m.Sub(m, big.NewInt(1))
}

func newBitString(bits *big.Int, length int) BitString {
	if length < 0 {
		panic(fmt.Sprintf("invalid bitstring length: %d", length))
	}
	if length == 0 {
		return BitString{bits: big.NewInt(0), len: 0}
	}
	b := new(big.Int).And(bits, maskBig(length))
	return BitString{bits: b, len: length}
}

func parseBitString(s string, base, bitsPerDigit int) (BitString, error) {
	// Format: b:<digits>, x:<digits>, or d:<digits>
	_, digitsStr, ok := strings.Cut(s, ":")
	if !ok {
		return BitString{}, fmt.Errorf("invalid bitstring %q", s)
	}

	clean := strings.ReplaceAll(digitsStr, "_", "")
	if clean == "" {
		return newBitString(big.NewInt(0), 0), nil
	}

	val, ok := new(big.Int).SetString(clean, base)
	if !ok {
		return BitString{}, fmt.Errorf("invalid bitstring %q", s)
	}

	length := max(val.BitLen(), 1)
	if bitsPerDigit > 0 {
		length = len(clean) * bitsPerDigit
	}
	return newBitString(val, length), nil
}

func (n Num) OpBitStr() BitString {
	return newBitString(new(big.Int).SetUint64(n.AsBits()), n.Bits())
}

func (b BitString) Len() int {
	return b.len
}

func (b BitString) Equals(o BitString) bool {
	return b.len == o.len && b.bits.Cmp(o.bits) == 0
}

func (b BitString) OpNot() BitString {
	return newBitString(new(big.Int).Xor(maskBig(b.len), b.bits), b.len)
}

func (b BitString) OpAnd(o BitString) BitString {
	l := max(b.len, o.len)
	return newBitString(new(big.Int).And(b.bits, o.bits), l)
}

func (b BitString) OpOr(o BitString) BitString {
	l := max(b.len, o.len)
	return newBitString(new(big.Int).Or(b.bits, o.bits), l)
}

func (b BitString) OpXor(o BitString) BitString {
	l := max(b.len, o.len)
	return newBitString(new(big.Int).Xor(b.bits, o.bits), l)
}

func (b BitString) OpShl(m Num) BitString {
	shift := int(m.AsInt())
	if shift < 0 {
		return b.OpShr(Num{int64(-shift), false})
	}
	if shift >= b.len {
		return newBitString(big.NewInt(0), b.len)
	}
	return newBitString(new(big.Int).Lsh(b.bits, uint(shift)), b.len)
}

func (b BitString) OpShr(m Num) BitString {
	shift := int(m.AsInt())
	if shift < 0 {
		return b.OpShl(Num{int64(-shift), false})
	}
	if shift >= b.len {
		return newBitString(big.NewInt(0), b.len)
	}
	return newBitString(new(big.Int).Rsh(b.bits, uint(shift)), b.len)
}

func (b BitString) OpConcat(o BitString) BitString {
	out := new(big.Int).Lsh(b.bits, uint(o.len))
	out.Or(out, o.bits)
	return newBitString(out, b.len+o.len)
}

func (b BitString) OpSlice(hi, length int) BitString {
	if hi < 0 || length < 0 || length > hi {
		panic(fmt.Sprintf("slice [%d:%d] out of range for bitstr[%d]", hi, length, b.len))
	}
	lo := hi - length
	out := new(big.Int).Rsh(b.bits, uint(lo))
	return newBitString(out, length)
}

func (b BitString) OpAt(i int) Num {
	if i < 1 || i > b.len {
		panic(fmt.Sprintf("bit index %d out of range for bitstr[%d]", i, b.len))
	}
	return Num{uint64(b.bits.Bit(i - 1)), false}
}

func (b BitString) OpZext(w int) BitString {
	return newBitString(b.bits, w)
}

func (b BitString) OpSext(w int) BitString {
	if w < 0 {
		panic(fmt.Sprintf("invalid bitstring length: %d", w))
	}
	if w > b.len && b.len > 0 && b.bits.Bit(b.len-1) == 1 {
		fill := new(big.Int).Xor(maskBig(w), maskBig(b.len))
		return newBitString(fill.Or(fill, b.bits), w)
	}
	return newBitString(b.bits, w)
}

func (b BitString) PopCount() int {
	count := 0
	for _, word := range b.bits.Bits() {
		count += bits.OnesCount(uint(word))
	}
	return count
}

func (b BitString) OpU8() Num  { return Num{uint8(b.bits.Uint64()), true} }
func (b BitString) OpU16() Num { return Num{uint16(b.bits.Uint64()), true} }
func (b BitString) OpU32() Num { return Num{uint32(b.bits.Uint64()), true} }
func (b BitString) OpU64() Num { return Num{b.bits.Uint64(), true} }

func (b BitString) OpI8() Num  { return Num{int8(b.OpSext(8).bits.Uint64()), true} }
func (b BitString) OpI16() Num { return Num{int16(b.OpSext(16).bits.Uint64()), true} }
func (b BitString) OpI32() Num { return Num{int32(b.OpSext(32).bits.Uint64()), true} }
func (b BitString) OpI64() Num { return Num{int64(b.OpSext(64).bits.Uint64()), true} }

func (b BitString) OpFloatFromBits() Num {
	switch b.len {
	case 32:
		return Num{math.Float32frombits(uint32(b.bits.Uint64())), true}
	case 64:
		return Num{math.Float64frombits(b.bits.Uint64()), true}
	default:
		panic(fmt.Sprintf("fbits requires 32 or 64 bits, got %d", b.len))
	}
}
