package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

func formatTable(kvs ...string) string {
	if len(kvs)%2 != 0 {
		panic("mismatched kv pair")
	}
	var out []string
	for i := 0; i < len(kvs); i += 2 {
		k := kvs[i]
		v := kvs[i+1]
		out = append(out, fmt.Sprintf("%-7s %s", k, v))
	}
	return strings.Join(out, "\n")
}

// f = sign * man * 2^exp
// sign is +-1
// man is a positive integer
// exp is signed
func floatDecimalExact(sign, man, exp int64) string {
	bigSign := big.NewInt(sign)
	bigMan := big.NewInt(man)
	num := new(big.Int)
	num.Mul(bigSign, bigMan)

	dec := new(big.Int)
	var decExp int64

	if exp >= 0 {
		bigExp := new(big.Int)
		bigExp.Exp(big.NewInt(2), big.NewInt(exp), nil)
		dec.Mul(num, bigExp)
	} else {
		// f = num / (2^(-exp))
		// f = (num*10^(-exp))/(2^(-exp)) * 10^exp
		// f = (num*5^(-exp)) * 10^exp
		decExp = exp
		scale := new(big.Int)
		scale.Exp(big.NewInt(5), big.NewInt(-exp), nil)
		dec.Mul(num, scale)
	}

	// {dec} * 10^{decExp}
	s := dec.String()
	t := strings.TrimRight(s, "0")
	decExp += int64(len(s) - len(t))
	s = t

	if sign > 0 && len(s) > 1 {
		return fmt.Sprintf("%s.%se%+d", s[0:1], s[1:], decExp+int64(len(s)-1))
	} else if sign < 0 && len(s) > 2 {
		return fmt.Sprintf("%s.%se%+d", s[0:2], s[2:], decExp+int64(len(s)-2))
	}

	return fmt.Sprintf("%se%d", s, decExp)
}

func f32Exact(f float32) string {
	if f == 0 {
		return "0"
	}
	if math.IsInf(float64(f), 0) {
		return fmt.Sprint(f)
	}
	bits := math.Float32bits(f)
	signBit := (bits >> 31) & 1
	expBits := int32((bits >> 23) & ((1 << 8) - 1))
	manBits := bits & ((1 << 23) - 1)

	sign := -2*int64(signBit) + 1
	var man, exp int64
	if expBits == 0 {
		man = int64(manBits)
		exp = -126 - 23
	} else {
		man = (1 << 23) | int64(manBits)
		exp = (int64(expBits) - 127) - 23
	}

	return floatDecimalExact(sign, man, exp)
}

func f64Exact(f float64) string {
	if f == 0 {
		return "0"
	}
	if math.IsInf(f, 0) {
		return fmt.Sprint(f)
	}
	bits := math.Float64bits(f)
	signBit := (bits >> 63) & 1
	expBits := int32((bits >> 52) & ((1 << 11) - 1))
	manBits := bits & ((1 << 52) - 1)

	sign := -2*int64(signBit) + 1
	var man, exp int64
	if expBits == 0 {
		man = int64(manBits)
		exp = -1022 - 52
	} else {
		man = (1 << 52) | int64(manBits)
		exp = (int64(expBits) - 1023) - 52
	}
	return floatDecimalExact(sign, man, exp)
}

func binSigFigsBig(n *big.Int) int {
	if n.Sign() == 0 {
		return 0
	}
	mag := new(big.Int).Abs(n)
	return mag.BitLen() - int(mag.TrailingZeroBits())
}

func decSigFigsBig(n *big.Int) int {
	if n.Sign() == 0 {
		return 0
	}
	mag := new(big.Int).Abs(n)
	return len(strings.TrimRight(mag.String(), "0"))
}

func (s Num) String() string {
	jsonNumBytes, err := json.Marshal(s.val)
	var jsonNum string
	if err != nil {
		jsonNum = err.Error()
	} else {
		jsonNum = string(jsonNumBytes)
	}

	if f, ok := s.val.(float64); ok {
		bits := math.Float64bits(f)
		signBit := (bits >> 63) & 1
		expBits := int32((bits >> 52) & ((1 << 11) - 1))
		manBits := bits & ((1 << 52) - 1)
		succ := math.Nextafter(f, math.Inf(1))
		pred := math.Nextafter(f, math.Inf(-1))
		ulp := succ - f

		sign := "+"
		if signBit == 1 {
			sign = "-"
		}
		var man string
		switch expBits {
		case 0:
			// Zero or subnormal
			if manBits == 0 {
				man = "0"
			} else {
				man = fmt.Sprintf("0b0.%052b", manBits)
			}
		case (1 << 11) - 1:
			// Inf or NaN
			if manBits == 0 {
				man = "Inf"
			} else {
				man = "NaN"
			}
		default:
			// Normal
			man = fmt.Sprintf("0b1.%052b", manBits)
		}
		man = strings.TrimRight(strings.TrimRight(man, "0"), ".")
		man = fmt.Sprintf("%s (%#013x)", man, manBits)
		return formatTable(
			"type", fmt.Sprintf("%T", s.val),
			"dec", fmt.Sprintf("%g", f),
			"hex", fmt.Sprintf("%x", f),
			"fixed", fmt.Sprintf("%.17e", f),
			"json", jsonNum,
			"ulp", fmt.Sprintf("%g", ulp),
			"succ", fmt.Sprintf("%g", succ),
			"pred", fmt.Sprintf("%g", pred),
			"exact", f64Exact(f),
			"bits", fmt.Sprintf("%#016x", bits),
			"", fmt.Sprintf("0b%01b %011b %052b", signBit, expBits, manBits),
			"", fmt.Sprintf("  %s %11d %52s", sign, expBits-1023, man),
		)
	}

	if f, ok := s.val.(float32); ok {
		bits := math.Float32bits(f)
		signBit := (bits >> 31) & 1
		expBits := int32((bits >> 23) & ((1 << 8) - 1))
		manBits := bits & ((1 << 23) - 1)
		succ := math.Nextafter32(f, float32(math.Inf(1)))
		pred := math.Nextafter32(f, float32(math.Inf(-1)))
		ulp := succ - f

		sign := "+"
		if signBit == 1 {
			sign = "-"
		}
		var man string
		switch expBits {
		case 0:
			// Zero or subnormal
			if manBits == 0 {
				man = "0"
			} else {
				man = fmt.Sprintf("0b0.%023b", manBits)
			}
		case (1 << 8) - 1:
			// Inf or NaN
			if manBits == 0 {
				man = "Inf"
			} else {
				man = "NaN"
			}
		default:
			// Normal
			man = fmt.Sprintf("0b1.%023b", manBits)
		}
		man = strings.TrimRight(strings.TrimRight(man, "0"), ".")
		man = fmt.Sprintf("%s (%#06x)", man, manBits)
		return formatTable(
			"type", fmt.Sprintf("%T", s.val),
			"dec", fmt.Sprintf("%g", f),
			"hex", fmt.Sprintf("%x", f),
			"fixed", fmt.Sprintf("%.9e", f),
			"json", jsonNum,
			"ulp", fmt.Sprintf("%g", ulp),
			"succ", fmt.Sprintf("%g", succ),
			"pred", fmt.Sprintf("%g", pred),
			"exact", f32Exact(f),
			"bits", fmt.Sprintf("%#08x", bits),
			"", fmt.Sprintf("0b%01b %08b %023b", signBit, expBits, manBits),
			"", fmt.Sprintf("  %s %8d %23s", sign, expBits-127, man),
		)
	}

	if bi, ok := s.val.(*big.Int); ok {
		return formatTable(
			"type", "int",
			"dec", bi.String(),
			"hex", fmt.Sprintf("%#x", bi),
			"oct", fmt.Sprintf("%#o", bi),
			"bin", fmt.Sprintf("%#b", bi),
			"sigfigs", fmt.Sprintf("%d (bin), %d (dec)", binSigFigsBig(bi), decSigFigsBig(bi)),
		)
	}

	var val any
	var mag *big.Int
	if s.CanInt() {
		d := s.Int()
		val = d
		mag = big.NewInt(d)
	} else {
		d := s.Uint()
		val = d
		mag = new(big.Int).SetUint64(d)
	}

	return formatTable(
		"type", fmt.Sprintf("%T", s.val),
		"dec", fmt.Sprintf("%d", val),
		"hex", fmt.Sprintf("%#0*x", s.Bits()/4, val),
		"oct", fmt.Sprintf("%#0*o", (s.Bits()+2)/3, val),
		"bin", fmt.Sprintf("%#0*b", s.Bits(), val),
		"sigfigs", fmt.Sprintf("%d (bin), %d (dec)", binSigFigsBig(mag), decSigFigsBig(mag)),
	)
}

func (b BitString) Bin() string {
	if b.len == 0 {
		return "0:0"
	}
	s := b.bits.Text(2)
	if len(s) < b.len {
		s = strings.Repeat("0", b.len-len(s)) + s
	}
	return fmt.Sprintf("0b%s:%d", s, b.len)
}

func (b BitString) Short() string {
	return fmt.Sprintf("%s (bitstr[%d])", b.Bin(), b.len)
}

func (b BitString) String() string {
	kvs := []string{
		"type", fmt.Sprintf("bitstr[%d]", b.len),
		"bin", b.Bin(),
	}
	if b.len > 0 && b.len%4 == 0 {
		hexStr := b.bits.Text(16)
		hexDigits := b.len / 4
		if len(hexStr) < hexDigits {
			hexStr = strings.Repeat("0", hexDigits-len(hexStr)) + hexStr
		}
		kvs = append(kvs, "hex", fmt.Sprintf("0x%s:%d", hexStr, b.len))
	}
	kvs = append(kvs, "popcnt", strconv.Itoa(b.PopCount()))
	if b.len > 0 && b.len <= 64 {
		kvs = append(kvs, "uint", strconv.FormatUint(b.bits.Uint64(), 10))
	}
	return formatTable(kvs...)
}
