package main

import (
	"bufio"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/big"
	"math/bits"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/chzyer/readline"
	"golang.org/x/term"
)

var reDecNumber = regexp.MustCompile(`(?i)^[+-]?(\d[\d_]*(\.[\d_]*)?|\.\d[\d_]*)(e[+-]?\d[\d_]*)?`)
var reHexNumber = regexp.MustCompile(`(?i)^[+-]?0x[0-9a-f][0-9a-f_]*(\.[0-9a-f_]*)?(p[+-]?\d[\d_]*)?`)
var reBinNumber = regexp.MustCompile(`(?i)^[+-]?0b[01][01_]*(\.[01_]*)?(p[+-]?\d[\d_]*)?`)
var reComment = regexp.MustCompile(`^(#|//)[^\n]*`)

var reSliceHigh = regexp.MustCompile(`^::\d+`)
var reSliceRange = regexp.MustCompile(`^:\d+:\d+`)
var reSliceLen = regexp.MustCompile(`^:\d+`)

type OpDeclVar string
type OpSetVar string
type OpUseVar string
type OpCallVar string
type OpBuiltinVar byte
type Op int

const (
	OpShl Op = iota
	OpShr
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpExp
	OpMul
	OpDiv
	OpMod
	OpSub
	OpAdd
	OpXor
	OpOr
	OpAnd
	OpNot
	OpNeg
	OpI8
	OpI16
	OpI32
	OpI64
	OpU8
	OpU16
	OpU32
	OpU64
	OpInt
	OpF32
	OpF64
	OpBits
	OpFloatFromBits
	OpBitStr
	OpLen
	OpConcat
	OpSlice
	OpSliceHigh
	OpZext
	OpSext
	OpFDec
	OpDump
	OpPrint
	OpList
	// Fast stdlib overrides injected at startup when stdlib is loaded
	OpPopCount
	OpBitLen
	OpClz
	OpCtz
	OpBswap16
	OpBswap32
	OpBswap64
	OpBitRev
	OpBPopCount
	OpBClz
	OpBCtz
	// Block {...} and call syntax
	OpStartBlock
	OpEndBlock
	OpExecute
	OpStartCall
	OpEndCall
	OpExecuteIf
)

var coreBuiltins = map[string]any{
	"<<":    OpShl,
	">>":    OpShr,
	"<=":    OpLe,
	"<":     OpLt,
	">=":    OpGe,
	">":     OpGt,
	"==":    OpEq,
	"!=":    OpNe,
	"**":    OpExp,
	"*":     OpMul,
	"/":     OpDiv,
	"%":     OpMod,
	"-":     OpSub,
	"++":    OpConcat,
	"+":     OpAdd,
	"^":     OpXor,
	"|":     OpOr,
	"&":     OpAnd,
	"~":     OpNot,
	"neg":   OpNeg,
	"i8":    OpI8,
	"i16":   OpI16,
	"i32":   OpI32,
	"i64":   OpI64,
	"u8":    OpU8,
	"u16":   OpU16,
	"u32":   OpU32,
	"u64":   OpU64,
	"int":   OpInt,
	"bits":  OpBits,
	"fbits": OpFloatFromBits,
	"len":   OpLen,
	"slice": OpSlice,
	"zext":  OpZext,
	"sext":  OpSext,
	"f32":   OpF32,
	"f64":   OpF64,
	"print": OpPrint,
	"dump":  OpDump,
	"list":  OpList,
	"@?":    OpExecuteIf,
	"@":     OpExecute,
}

var stdlibFastBuiltins = map[string]any{
	"popcount":  OpPopCount,
	"bitlen":    OpBitLen,
	"clz":       OpClz,
	"ctz":       OpCtz,
	"bswap16":   OpBswap16,
	"bswap32":   OpBswap32,
	"bswap64":   OpBswap64,
	"bswap":     OpBswap64,
	"bitrev":    OpBitRev,
	"bpopcount": OpBPopCount,
	"bclz":      OpBClz,
	"bctz":      OpBCtz,
	"fdec":      OpFDec,
}

var builtinScope = &Scope{vars: coreBuiltins}
var opNames = map[Op]string{
	OpBitStr: "::",
}

func init() {
	for name, v := range coreBuiltins {
		if op, ok := v.(Op); ok {
			opNames[op] = name
		}
	}
	for name, v := range stdlibFastBuiltins {
		if op, ok := v.(Op); ok {
			if _, exists := opNames[op]; !exists {
				opNames[op] = name
			}
		}
	}
}

func (op Op) String() string {
	if name, ok := opNames[op]; ok {
		return name
	}
	return fmt.Sprintf("op(%d)", int(op))
}

func parseBigInt(s string, base, prefixLen int) (any, error) {
	neg := strings.HasPrefix(s, "-")
	digits := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")[prefixLen:]
	if neg {
		digits = "-" + digits
	}
	v, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return nil, fmt.Errorf("invalid integer %q", s)
	}
	return v, nil
}

func parseDec(s string) (any, error) {
	s = strings.ReplaceAll(s, "_", "")
	if strings.ContainsAny(s, ".eE") {
		return strconv.ParseFloat(s, 64)
	}
	return parseBigInt(s, 10, 0)
}

func parseHex(s string) (any, error) {
	s = strings.ReplaceAll(s, "_", "")
	neg := strings.HasPrefix(s, "-")
	float := strings.ContainsAny(s, ".pP")

	if !float {
		return parseBigInt(s, 16, 2)
	}

	idxWhole := 2
	if neg {
		idxWhole++
	}

	var exp int64
	idxExp := strings.IndexAny(s, "pP")
	if idxExp >= 0 {
		var err error
		exp, err = strconv.ParseInt(s[idxExp+1:], 10, 11)
		if err != nil {
			return nil, err
		}
		s = s[:idxExp]
	}

	var strWhole, strFrac string
	idxFrac := strings.Index(s, ".")
	if idxFrac >= 0 {
		strWhole = s[idxWhole:idxFrac]
		strFrac = s[idxFrac+1:]
	} else {
		strWhole = s[idxWhole:]
		strFrac = ""
	}

	strDigits := strWhole + strFrac
	mantissa, err := strconv.ParseUint(strDigits, 16, 64)
	if err != nil {
		return nil, err
	}
	exp -= int64(len(strFrac) * 4)
	sign := 1.0
	if neg {
		sign = -1.0
	}
	return math.Copysign(math.Ldexp(float64(mantissa), int(exp)), sign), nil
}

func parseBin(s string) (any, error) {
	s = strings.ReplaceAll(s, "_", "")
	neg := strings.HasPrefix(s, "-")
	float := strings.ContainsAny(s, ".pP")

	if !float {
		return parseBigInt(s, 2, 2)
	}

	idxWhole := 2
	if neg {
		idxWhole++
	}

	var exp int64
	idxExp := strings.IndexAny(s, "pP")
	if idxExp >= 0 {
		var err error
		exp, err = strconv.ParseInt(s[idxExp+1:], 10, 11)
		if err != nil {
			return nil, err
		}
		s = s[:idxExp]
	}

	var strWhole, strFrac string
	idxFrac := strings.Index(s, ".")
	if idxFrac >= 0 {
		strWhole = s[idxWhole:idxFrac]
		strFrac = s[idxFrac+1:]
	} else {
		strWhole = s[idxWhole:]
		strFrac = ""
	}

	strDigits := strWhole + strFrac
	mantissa, err := strconv.ParseUint(strDigits, 2, 64)
	if err != nil {
		return nil, err
	}
	exp -= int64(len(strFrac))
	sign := 1.0
	if neg {
		sign = -1.0
	}
	return math.Copysign(math.Ldexp(float64(mantissa), int(exp)), sign), nil
}

func syntaxError(script string) (any, string, error) {
	snippet := script
	if len(snippet) > 20 {
		snippet = snippet[:20] + "..."
	}
	return "", "", fmt.Errorf("syntax error at %q", snippet)
}

func hasTokenBoundary(script string, n int) bool {
	if n >= len(script) {
		return true
	}
	c := script[n]
	return !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '.')
}

func isIdentDelim(c byte) bool {
	switch c {
	case '{', '}', '(', ')', ':', '$', '#', '"', '\'', ',', ';':
		return true
	}
	return c <= ' '
}

func scanIdent(s string) string {
	if s == "" || (s[0] >= '0' && s[0] <= '9') || isIdentDelim(s[0]) {
		return ""
	}
	i := 0
	for i < len(s) && !isIdentDelim(s[i]) {
		if s[i] == '/' && i+1 < len(s) && s[i+1] == '/' {
			break
		}
		i++
	}
	return s[:i]
}

func parseVarList(script string, makeOp func(string) any) (any, string, error) {
	rest := script[1:] // skip opening '('
	var names []string
	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			return nil, "", fmt.Errorf("unclosed var list")
		}
		if comment := reComment.FindString(rest); comment != "" {
			rest = rest[len(comment):]
			continue
		}
		if strings.HasPrefix(rest, ")") {
			rest = rest[1:]
			break
		}
		name := scanIdent(rest)
		if name == "" {
			return syntaxError(rest)
		}
		names = append(names, name)
		rest = rest[len(name):]
	}
	ops := make([]any, len(names))
	for i, name := range names {
		ops[len(names)-1-i] = makeOp(name)
	}
	return ops, rest, nil
}

func parseBind(script, prefix string, makeOp func(string) any) (any, string, error) {
	rest := script[len(prefix):]
	if strings.HasPrefix(rest, "(") {
		return parseVarList(rest, makeOp)
	}
	name := scanIdent(rest)
	if name == "" {
		return syntaxError(script)
	}
	return makeOp(name), rest[len(name):], nil
}

func popToken(script string) (any, string, error) {
	script = strings.TrimSpace(script)
	if script == "" {
		return "", "", nil
	}

	comment := reComment.FindString(script)
	if comment != "" {
		return "", script[len(comment):], nil
	}

	if num := reHexNumber.FindString(script); num != "" {
		if !hasTokenBoundary(script, len(num)) {
			return syntaxError(script)
		}
		val, err := parseHex(num)
		return val, script[len(num):], err
	}

	if num := reBinNumber.FindString(script); num != "" {
		if !hasTokenBoundary(script, len(num)) {
			return syntaxError(script)
		}
		val, err := parseBin(num)
		return val, script[len(num):], err
	}

	if num := reDecNumber.FindString(script); num != "" {
		if !hasTokenBoundary(script, len(num)) {
			return syntaxError(script)
		}
		val, err := parseDec(num)
		return val, script[len(num):], err
	}

	if strings.HasPrefix(script, ":=") {
		return parseBind(script, ":=", func(name string) any { return OpDeclVar(name) })
	}

	if strings.HasPrefix(script, "=") && (len(script) == 1 || script[1] != '=') {
		return parseBind(script, "=", func(name string) any { return OpSetVar(name) })
	}

	if s := reSliceHigh.FindString(script); s != "" {
		if !hasTokenBoundary(script, len(s)) {
			return syntaxError(script)
		}
		length, err := parseBigInt(s[2:], 10, 0)
		if err != nil {
			return nil, "", err
		}
		return []any{length, OpSliceHigh}, script[len(s):], nil
	}

	if s := reSliceRange.FindString(script); s != "" {
		if !hasTokenBoundary(script, len(s)) {
			return syntaxError(script)
		}
		parts := strings.Split(s[1:], ":")
		hi, err := parseBigInt(parts[0], 10, 0)
		if err != nil {
			return nil, "", err
		}
		length, err := parseBigInt(parts[1], 10, 0)
		if err != nil {
			return nil, "", err
		}
		return []any{hi, length, OpSlice}, script[len(s):], nil
	}

	if s := reSliceLen.FindString(script); s != "" {
		if !hasTokenBoundary(script, len(s)) {
			return syntaxError(script)
		}
		length, err := parseBigInt(s[1:], 10, 0)
		if err != nil {
			return nil, "", err
		}
		return []any{length, OpZext}, script[len(s):], nil
	}

	if strings.HasPrefix(script, "::") {
		return OpBitStr, script[2:], nil
	}

	if strings.HasPrefix(script, "'") {
		name := scanIdent(script[1:])
		if name == "" {
			return syntaxError(script)
		}
		return OpUseVar(name), script[1+len(name):], nil
	}

	if strings.HasPrefix(script, "$") {
		if len(script) > 1 && hasTokenBoundary(script, 2) {
			switch script[1] {
			case '#', '_', '^':
				return OpBuiltinVar(script[1]), script[2:], nil
			}
		}
		return syntaxError(script)
	}

	switch {
	case strings.HasPrefix(script, "{"):
		return OpStartBlock, script[1:], nil
	case strings.HasPrefix(script, "}"):
		return OpEndBlock, script[1:], nil
	case strings.HasPrefix(script, "@("):
		return OpStartCall, script[2:], nil
	case strings.HasPrefix(script, ")"):
		return OpEndCall, script[1:], nil
	}

	if name := scanIdent(script); name != "" {
		rest := script[len(name):]
		if strings.HasPrefix(rest, "(") {
			return []any{OpUseVar(name), OpStartCall}, rest[1:], nil
		}
		return OpCallVar(name), rest, nil
	}

	return syntaxError(script)
}

func tokenize(script string) ([]any, error) {
	tokens := []any{}
	for script != "" {
		var token any
		var err error
		token, script, err = popToken(script)
		if err != nil {
			return nil, err
		}
		if token != "" {
			if multi, ok := token.([]any); ok {
				tokens = append(tokens, multi...)
			} else {
				tokens = append(tokens, token)
			}

		}
	}
	return tokens, nil
}

type Block struct {
	body   []any
	closed bool
	env    *Scope
}

func (b *Block) String() string {
	return "{...}"
}

type Stack struct {
	s []any
}

func (s *Stack) Pop() any {
	n := s.s[len(s.s)-1]
	s.s = s.s[:len(s.s)-1]
	return n
}

func (s *Stack) PopNum() Num {
	_ = s.Top().(Num)
	return s.Pop().(Num)
}

func (s *Stack) PopBitStr() BitString {
	_ = s.Top().(BitString)
	return s.Pop().(BitString)
}

func asBitStr(v any, op string) BitString {
	switch x := v.(type) {
	case BitString:
		return x
	case Num:
		return x.OpBitStr()
	default:
		panic(fmt.Sprintf("unsupported operand for %s: %T", op, v))
	}
}

func (s *Stack) PopAsBitStr(op string) BitString {
	return asBitStr(s.Pop(), op)
}

func (s *Stack) PopCallable() any {
	v := s.Pop()
	switch v.(type) {
	case *Block, Op, *ReturnTarget:
		return v
	default:
		panic(fmt.Sprintf("not callable: %T", v))
	}
}

func (s *Stack) Push(v any) {
	s.s = append(s.s, v)
}

func (s *Stack) Len() int {
	return len(s.s)
}

func (s *Stack) Empty() bool {
	return s.Len() == 0
}

func (s *Stack) Top() any {
	return s.s[s.Len()-1]
}

func formatShort(v any) string {
	switch x := v.(type) {
	case Num:
		if _, ok := x.val.(*big.Int); ok {
			return fmt.Sprintf("%v (int)", x.val)
		}
		return fmt.Sprintf("%v (%T)", x.val, x.val)
	case BitString:
		return x.Short()
	case Op:
		return fmt.Sprintf("%s (builtin)", x)
	case *ReturnTarget:
		return "(return)"
	default:
		return fmt.Sprintf("%v (%T)", x, x)
	}
}

func (s *Stack) Print() string {
	if s.Empty() {
		return "(empty)"
	}
	return formatShort(s.Top())
}

func (s *Stack) maxIndexWidth() int {
	width := 1
	for maxIndex := s.Len() - 1; maxIndex >= 10; maxIndex /= 10 {
		width++
	}
	return width
}

func (s *Stack) List() string {
	if s.Empty() {
		return "(empty)"
	}
	var out []string
	w := s.maxIndexWidth()
	for i, n := range s.s {
		out = append(out, fmt.Sprintf("%*d: %s", w, s.Len()-i-1, formatShort(n)))
	}
	return strings.Join(out, "\n")
}

func (s *Stack) Dump() string {
	if s.Empty() {
		return "(empty)"
	}
	var out []string
	w := s.maxIndexWidth()
	for i, n := range s.s {
		if i > 0 {
			out = append(out, "")
			out = append(out, strings.Repeat("-", 79))
		}
		lines := strings.Split(fmt.Sprint(n), "\n")
		out = append(out, fmt.Sprintf("%*d: %s", w, s.Len()-i-1, lines[0]))
		for _, line := range lines[1:] {
			out = append(out, fmt.Sprintf("%*s  %s", w, "", line))
		}
	}
	return strings.Join(out, "\n")
}

type Scope struct {
	vars   map[string]any
	parent *Scope
}

type ReturnTarget struct {
	active bool
}

func (r *ReturnTarget) String() string {
	return "(return)"
}

type Frame struct {
	code       []any
	pos        int
	scope      *Scope
	block      *Block
	ret        *ReturnTarget
	retTargets []*ReturnTarget
	callDepth  int
}

type CallStack struct {
	frames []*Frame
	stack  *Stack
}

func (s *CallStack) CurrentScope() *Scope {
	return s.frames[len(s.frames)-1].scope
}

func (s *CallStack) deactivateFrame(f *Frame) {
	for _, t := range f.retTargets {
		t.active = false
	}
}

func (s *CallStack) PushFrame(block *Block, callDepth int) {
	scope := &Scope{parent: block.env}
	if len(s.frames) > 1 {
		top := s.frames[len(s.frames)-1]
		if top.pos == len(top.code) {
			// Tail call optimization. Re-use current top frame while preserving its return targets.
			top.pos = 0
			top.code = block.body
			top.scope = scope
			top.block = block
			top.ret = nil
			return
		}
	}
	s.frames = append(s.frames, &Frame{code: block.body, scope: scope, block: block, callDepth: callDepth})
}

func (s *CallStack) ReturnTo(target *ReturnTarget, callTargets *[]any) {
	if !target.active {
		panic("return target is no longer active")
	}
	for i := len(s.frames) - 1; i >= 1; i-- {
		f := s.frames[i]
		for _, t := range f.retTargets {
			if t == target {
				for j := len(s.frames) - 1; j >= i; j-- {
					s.deactivateFrame(s.frames[j])
				}
				*callTargets = (*callTargets)[:f.callDepth]
				s.frames = s.frames[:i]
				return
			}
		}
	}
	panic("return target not on call stack")
}

func (s *CallStack) Return() {
	s.frames = s.frames[:len(s.frames)-1]
}

func (s *CallStack) Empty() bool {
	for _, frame := range s.frames {
		if frame.pos < len(frame.code) {
			return false
		}
	}
	return true
}

func (s *CallStack) NextToken() any {
	for {
		top := s.frames[len(s.frames)-1]
		if top.pos == len(top.code) {
			s.deactivateFrame(top)
			s.frames = s.frames[:len(s.frames)-1]
			continue
		}

		tok := top.code[top.pos]
		top.pos++
		return tok
	}
}

func (s *CallStack) DeclVar(name string, value any) {
	scope := s.CurrentScope()
	if scope.vars == nil {
		scope.vars = make(map[string]any)
	}
	scope.vars[name] = value
}

func (s *CallStack) SetVar(name string, value any) {
	for scope := s.CurrentScope(); scope != nil && scope != builtinScope; scope = scope.parent {
		if _, ok := scope.vars[name]; ok {
			scope.vars[name] = value
			return
		}
	}
	panic(fmt.Sprintf("no such var: %q", name))
}

func (s *CallStack) GetVar(name string) any {
	top := s.frames[len(s.frames)-1]
	for scope := top.scope; scope != nil; scope = scope.parent {
		if val, ok := scope.vars[name]; ok {
			return val
		}
	}
	panic(fmt.Sprintf("no such var: %q", name))
}

func (s *CallStack) GetBuiltin(b OpBuiltinVar) any {
	top := s.frames[len(s.frames)-1]
	switch b {
	case '#':
		return Num{big.NewInt(int64(s.stack.Len())), false}
	case '_':
		if len(s.frames) <= 1 {
			panic("$_ used outside block")
		}
		return top.block
	case '^':
		if len(s.frames) <= 1 {
			panic("$^ used outside block")
		}
		if top.ret == nil {
			top.ret = &ReturnTarget{active: true}
			top.retTargets = append(top.retTargets, top.ret)
		}
		return top.ret
	default:
		panic(fmt.Sprintf("unknown builtin var: $%c", b))
	}
}

func dispatchBinaryOp[R any](stack *Stack, op string, numFn func(Num, Num) Num, bsFn func(BitString, BitString) R) {
	x := stack.Pop()
	y := stack.Pop()
	if yn, ok := y.(Num); ok {
		if xn, ok := x.(Num); ok {
			stack.Push(numFn(yn, xn))
			return
		}
	}
	stack.Push(bsFn(asBitStr(y, op), asBitStr(x, op)))
}

func dispatchUnaryOp[R any](stack *Stack, op string, numFn func(Num) Num, bsFn func(BitString) R) {
	switch x := stack.Pop().(type) {
	case Num:
		stack.Push(numFn(x))
	case BitString:
		stack.Push(bsFn(x))
	default:
		panic(fmt.Sprintf("unsupported operand for %s: %T", op, x))
	}
}

func popConditionTruthy(stack *Stack) bool {
	zero := Num{big.NewInt(0), false}
	switch x := stack.Pop().(type) {
	case Num:
		return x.OpNe(zero).AsUint() != 0
	case BitString:
		return x.bits.Sign() != 0
	default:
		panic(fmt.Sprintf("unsupported condition operand: %T", x))
	}
}

func execCallable(target any, stack *Stack, callStack *CallStack, callTargets *[]any) bool {
	switch fn := target.(type) {
	case *Block:
		callStack.PushFrame(fn, len(*callTargets))
		return false
	case Op:
		return runOp(fn, stack, callStack, callTargets)
	case *ReturnTarget:
		callStack.ReturnTo(fn, callTargets)
		return false
	default:
		panic(fmt.Sprintf("not callable: %T", target))
	}
}

func runOp(v Op, stack *Stack, callStack *CallStack, callTargets *[]any) bool {
	printed := false
	switch v {
	// Arithmetic
	case OpAdd:
		dispatchBinaryOp(stack, "+", Num.OpAdd, BitString.OpAdd)
	case OpSub:
		dispatchBinaryOp(stack, "-", Num.OpSub, BitString.OpSub)
	case OpMul:
		dispatchBinaryOp(stack, "*", Num.OpMul, BitString.OpMul)
	case OpDiv:
		dispatchBinaryOp(stack, "/", Num.OpDiv, BitString.OpDiv)
	case OpMod:
		dispatchBinaryOp(stack, "%", Num.OpMod, BitString.OpMod)
	case OpExp:
		if stack.Len() >= 2 {
			if exp, ok := stack.Top().(Num); ok && exp.isSignedInt() && exp.toBigInt().Sign() < 0 {
				if bs, ok := stack.s[len(stack.s)-2].(BitString); ok {
					stack.Pop()
					stack.Pop()
					stack.Push(bs.zeroed())
					break
				}
			}
		}
		dispatchBinaryOp(stack, "**", Num.OpExp, BitString.OpExp)
	case OpShl:
		shift := stack.PopNum()
		dispatchUnaryOp(stack, "<<", func(n Num) Num { return n.OpShl(shift) }, func(b BitString) BitString { return b.OpShl(shift) })
	case OpShr:
		shift := stack.PopNum()
		dispatchUnaryOp(stack, ">>", func(n Num) Num { return n.OpShr(shift) }, func(b BitString) BitString { return b.OpShr(shift) })
	case OpEq:
		dispatchBinaryOp(stack, "==", Num.OpEq, BitString.OpEq)
	case OpNe:
		dispatchBinaryOp(stack, "!=", Num.OpNe, BitString.OpNe)
	case OpLt:
		dispatchBinaryOp(stack, "<", Num.OpLt, BitString.OpLt)
	case OpLe:
		dispatchBinaryOp(stack, "<=", Num.OpLe, BitString.OpLe)
	case OpGt:
		dispatchBinaryOp(stack, ">", Num.OpGt, BitString.OpGt)
	case OpGe:
		dispatchBinaryOp(stack, ">=", Num.OpGe, BitString.OpGe)
	case OpNeg:
		dispatchUnaryOp(stack, "neg", Num.OpNeg, BitString.OpNeg)
	// Bitwise operations
	case OpXor:
		dispatchBinaryOp(stack, "^", Num.OpXor, BitString.OpXor)
	case OpAnd:
		dispatchBinaryOp(stack, "&", Num.OpAnd, BitString.OpAnd)
	case OpOr:
		dispatchBinaryOp(stack, "|", Num.OpOr, BitString.OpOr)
	case OpNot:
		dispatchUnaryOp(stack, "~", Num.OpNot, BitString.OpNot)
	// Conversions
	case OpI8:
		dispatchUnaryOp(stack, "i8", Num.OpI8, BitString.OpI8)
	case OpI16:
		dispatchUnaryOp(stack, "i16", Num.OpI16, BitString.OpI16)
	case OpI32:
		dispatchUnaryOp(stack, "i32", Num.OpI32, BitString.OpI32)
	case OpI64:
		dispatchUnaryOp(stack, "i64", Num.OpI64, BitString.OpI64)
	case OpU8:
		dispatchUnaryOp(stack, "u8", Num.OpU8, BitString.OpU8)
	case OpU16:
		dispatchUnaryOp(stack, "u16", Num.OpU16, BitString.OpU16)
	case OpU32:
		dispatchUnaryOp(stack, "u32", Num.OpU32, BitString.OpU32)
	case OpU64:
		dispatchUnaryOp(stack, "u64", Num.OpU64, BitString.OpU64)
	case OpInt:
		dispatchUnaryOp(stack, "int", Num.OpInt, BitString.OpInt)
	case OpF32:
		stack.Push(stack.PopNum().OpF32())
	case OpF64:
		stack.Push(stack.PopNum().OpF64())
	// Float & bitstring operations
	case OpBits:
		switch x := stack.Pop().(type) {
		case Num:
			stack.Push(x.OpBits())
		case BitString:
			stack.Push(x)
		default:
			panic(fmt.Sprintf("unsupported operand for bits: %T", x))
		}
	case OpFloatFromBits:
		dispatchUnaryOp(stack, "fbits", Num.OpFloatFromBits, BitString.OpFloatFromBits)
	case OpBitStr:
		stack.Push(stack.PopAsBitStr("bstr"))
	case OpLen:
		stack.Push(Num{big.NewInt(int64(stack.PopBitStr().Len())), false})
	case OpConcat:
		x := stack.PopBitStr()
		y := stack.PopBitStr()
		stack.Push(y.OpConcat(x))
	case OpSlice:
		n := stack.PopNum()
		hi := stack.PopNum()
		bs := stack.PopAsBitStr("slice")
		stack.Push(bs.OpSlice(int(hi.AsInt()), int(n.AsInt())))
	case OpSliceHigh:
		n := stack.PopNum()
		bs := stack.PopAsBitStr("::")
		stack.Push(bs.OpSlice(bs.Len(), int(n.AsInt())))
	case OpZext:
		w := stack.PopNum()
		bs := stack.PopAsBitStr("zext")
		stack.Push(bs.OpZext(int(w.AsInt())))
	case OpSext:
		w := stack.PopNum()
		bs := stack.PopBitStr()
		stack.Push(bs.OpSext(int(w.AsInt())))
	case OpFDec:
		s, e, m := stack.PopNum().OpFDec()
		stack.Push(s)
		stack.Push(e)
		stack.Push(m)
	// Fast stdlib operations
	case OpPopCount:
		n := stack.PopNum().OpBits()
		if bi, ok := n.val.(*big.Int); ok {
			count := 0
			for _, word := range bi.Bits() {
				count += bits.OnesCount(uint(word))
			}
			stack.Push(Num{big.NewInt(int64(count)), false})
		} else {
			stack.Push(Num{big.NewInt(int64(bits.OnesCount64(n.AsBits()))), false})
		}
	case OpBitLen:
		n := stack.PopNum().OpBits()
		if bi, ok := n.val.(*big.Int); ok {
			stack.Push(Num{big.NewInt(int64(bi.BitLen())), false})
		} else {
			stack.Push(Num{big.NewInt(int64(bits.Len64(n.AsBits()))), false})
		}
	case OpClz:
		stack.Push(Num{big.NewInt(int64(bits.LeadingZeros64(stack.PopNum().OpBits().AsBits()))), false})
	case OpCtz:
		stack.Push(Num{big.NewInt(int64(bits.TrailingZeros64(stack.PopNum().OpBits().AsBits()))), false})
	case OpBswap16:
		stack.Push(Num{bits.ReverseBytes16(uint16(stack.PopNum().AsUint())), true})
	case OpBswap32:
		stack.Push(Num{bits.ReverseBytes32(uint32(stack.PopNum().AsUint())), true})
	case OpBswap64:
		stack.Push(Num{bits.ReverseBytes64(stack.PopNum().AsUint()), true})
	case OpBitRev:
		stack.Push(Num{bits.Reverse64(stack.PopNum().AsBits()), true})
	case OpBPopCount:
		stack.Push(Num{big.NewInt(int64(stack.PopBitStr().PopCount())), false})
	case OpBClz:
		bs := stack.PopBitStr()
		stack.Push(Num{big.NewInt(int64(bs.Len() - bs.bits.BitLen())), false})
	case OpBCtz:
		bs := stack.PopBitStr()
		if bs.bits.Sign() == 0 {
			stack.Push(Num{big.NewInt(int64(bs.Len())), false})
		} else {
			stack.Push(Num{big.NewInt(int64(bs.bits.TrailingZeroBits())), false})
		}
	// Printing
	case OpPrint:
		fmt.Println(stack.Print())
		printed = true
	case OpList:
		fmt.Println(stack.List())
		printed = true
	case OpDump:
		fmt.Println(stack.Dump())
		printed = true
	case OpStartBlock:
		stack.Push(&Block{})
	case OpExecute:
		printed = execCallable(stack.PopCallable(), stack, callStack, callTargets)
	case OpStartCall:
		*callTargets = append(*callTargets, stack.PopCallable())
	case OpEndCall:
		if len(*callTargets) == 0 {
			panic("unexpected )")
		}
		target := (*callTargets)[len(*callTargets)-1]
		*callTargets = (*callTargets)[:len(*callTargets)-1]
		printed = execCallable(target, stack, callStack, callTargets)
	case OpExecuteIf:
		target := stack.PopCallable()
		if popConditionTruthy(stack) {
			printed = execCallable(target, stack, callStack, callTargets)
		}
	}
	return printed
}

func run(stack *Stack, globals map[string]any, input func() (string, error)) (skipOutput bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	skipOutput = false
	var callTargets []any

	for {
		var src string
		src, err = input()
		if err != nil {
			if err == io.EOF {
				if len(callTargets) > 0 {
					err = fmt.Errorf("unclosed call")
				} else {
					err = nil
				}
				return
			}
			return
		}

		var tokens []any
		tokens, err = tokenize(src)
		if err != nil {
			return
		}

		callStack := &CallStack{
			frames: []*Frame{{code: tokens, scope: &Scope{vars: globals, parent: builtinScope}}},
			stack:  stack,
		}

		for !callStack.Empty() {
			tok := callStack.NextToken()
			printed := false

			// Wrap numbers
			switch v := tok.(type) {
			case int8, int16, int32, int64,
				uint8, uint16, uint32, uint64,
				float32, float64, *big.Int:
				tok = Num{v, false}
			}

			if !stack.Empty() {
				if block, ok := stack.Top().(*Block); ok && !block.closed {
					if tok == OpStartBlock {
						stack.Push(&Block{})
					} else if tok == OpEndBlock {
						block.closed = true
						closed := stack.Pop().(*Block)
						if !stack.Empty() {
							if outer, ok := stack.Top().(*Block); ok && !outer.closed {
								outer.body = append(outer.body, closed)
								continue
							}
						}
						closed.env = callStack.CurrentScope()
						stack.Push(closed)
						continue
					} else {
						block.body = append(block.body, tok)
					}
					continue
				}
			}

			switch v := tok.(type) {
			case Num, BitString:
				stack.Push(v)
			case *Block:
				stack.Push(&Block{
					body:   v.body,
					closed: v.closed,
					env:    callStack.CurrentScope(),
				})
			case Op:
				printed = runOp(v, stack, callStack, &callTargets)
			case OpDeclVar:
				callStack.DeclVar(string(v), stack.Pop())
			case OpSetVar:
				callStack.SetVar(string(v), stack.Pop())
			case OpUseVar:
				stack.Push(callStack.GetVar(string(v)))
			case OpBuiltinVar:
				stack.Push(callStack.GetBuiltin(v))
			case OpCallVar:
				val := callStack.GetVar(string(v))
				switch fn := val.(type) {
				case *Block:
					callStack.PushFrame(fn, len(callTargets))
				case Op:
					printed = runOp(fn, stack, callStack, &callTargets)
				case *ReturnTarget:
					callStack.ReturnTo(fn, &callTargets)
				default:
					stack.Push(val)
				}
			}
			skipOutput = printed
		}
	}
}

func sanitizeArgs() {
	for i := 1; i < len(os.Args); i++ {
		arg := os.Args[i]
		if arg == "--" {
			return
		}
		// Add "--" before the first non-flag
		if len(arg) == 0 ||
			arg[0] != '-' ||
			// negative numbers
			(len(arg) > 1 && arg[1] >= '0' && arg[1] <= '9') {
			var patched []string
			patched = append(patched, os.Args[:i]...)
			patched = append(patched, "--")
			patched = append(patched, os.Args[i:]...)
			os.Args = patched
			return
		}
	}
}

func fileInput(fns ...string) (input func() (string, error), cleanup func()) {
	var f *os.File
	var sc *bufio.Scanner
	input = func() (string, error) {
		for {
			if sc != nil {
				if sc.Scan() {
					return sc.Text(), nil
				}
				if err := sc.Err(); err != nil {
					return "", err
				}
			}
			f.Close()
			f = nil
			if len(fns) == 0 {
				return "", io.EOF
			}
			var err error
			fn := fns[0]
			fns = fns[1:]
			f, err = os.Open(fn)
			if err != nil {
				return "", err
			}
			sc = bufio.NewScanner(f)
		}
	}
	cleanup = func() {
		if f != nil {
			f.Close()
		}
	}
	return
}

func stringInput(script string) func() (string, error) {
	return func() (string, error) {
		if script == "" {
			return "", io.EOF
		}
		s := script
		script = ""
		return s, nil
	}
}

func fileExists(fn string) bool {
	_, err := os.Stat(fn)
	return err == nil
}

func loadRcFile(stack *Stack, vars map[string]any, rc string) error {
	if _, err := os.Stat(rc); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	input, cleanup := fileInput(rc)
	defer cleanup()
	if _, err := run(stack, vars, input); err != nil {
		return fmt.Errorf("while loading rc: %w", err)
	}
	return nil
}

//go:embed stdlib.bits
var stdlibScript string

func loadStdlib(stack *Stack, vars map[string]any) error {
	if _, err := run(stack, vars, stringInput(stdlibScript)); err != nil {
		return fmt.Errorf("while loading stdlib: %w", err)
	}
	for name, fn := range stdlibFastBuiltins {
		vars[name] = fn
	}
	return nil
}

func main() {
	sanitizeArgs()
	useFile := flag.Bool("f", false, `read input from a file`)
	useArgs := flag.Bool("c", false, `use command line arguments as input`)
	useStdlib := flag.Bool("s", true, `load the builtin stdlib`)
	useRc := flag.Bool("i", true, `load the rc.bits file`)
	quiet := flag.Bool("q", false, `skip automatic dumping of the stack on exit`)
	flag.Parse()

	var input func() (string, error)
	args := flag.Args()
	continueOnError := false
	if *useFile || (!*useArgs && len(args) == 1 && fileExists(args[0])) {
		var cleanup func()
		input, cleanup = fileInput(args...)
		defer cleanup()
	} else if *useArgs || len(args) > 0 {
		input = stringInput(strings.Join(args, " "))
	} else if term.IsTerminal(int(os.Stdin.Fd())) {
		historyFile, err := HistoryFile()
		if err != nil {
			historyFile = ""
			log.Printf("warn: %v", err)
		}
		rl, err := readline.NewEx(&readline.Config{
			Prompt:      "> ",
			HistoryFile: historyFile,
		})
		if err != nil {
			log.Fatal(err)
		}
		defer rl.Close()
		rl.CaptureExitSignal()
		input = rl.Readline
		continueOnError = true
	} else {
		scan := bufio.NewScanner(os.Stdin)
		input = func() (string, error) {
			if scan.Scan() {
				return scan.Text(), nil
			}
			if scan.Err() == nil {
				return "", io.EOF
			}
			return "", scan.Err()
		}
	}

	var stack Stack
	vars := make(map[string]any)

	if *useStdlib {
		if err := loadStdlib(&stack, vars); err != nil {
			log.Fatalf("error: %v\n", err)
		}
	}

	if *useRc {
		rc, err := RcFile()
		if err != nil {
			log.Fatalf("error: %v\n", err)
		}
		if err := loadRcFile(&stack, vars, rc); err != nil {
			log.Fatalf("error: %v\n", err)
		}
	}

	var skipOutput bool
	var err error

	for {
		skipOutput, err = run(&stack, vars, input)
		if err == nil || err == io.EOF {
			break
		}
		if continueOnError {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		} else {
			log.Fatalf("error: %v\n", err)
		}
	}
	if !*quiet && !skipOutput {
		if stack.Len() == 1 {
			fmt.Println(stack.Top())
		} else {
			fmt.Println(stack.Dump())
		}
	}
}
