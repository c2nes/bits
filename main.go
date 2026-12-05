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
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/chzyer/readline"
	"golang.org/x/term"
)

var reHexBitStr = regexp.MustCompile(`(?i)^x:[0-9a-f_]*`)
var reBinBitStr = regexp.MustCompile(`(?i)^b:[01_]*`)
var reDecBitStr = regexp.MustCompile(`(?i)^d:[0-9_]*`)
var reDecNumber = regexp.MustCompile(`(?i)^[+-]?(\d+(\.\d*)?|\.\d+?)(e[+-]?\d+)?`)
var reHexNumber = regexp.MustCompile(`(?i)^[+-]?0x[0-9a-f]+(\.[0-9a-f]*)?(p[+-]?\d+)?`)
var reBinNumber = regexp.MustCompile(`(?i)^[+-]?0b[01]+(\.[01]*)?(p[+-]?\d+)?`)
var reComment = regexp.MustCompile(`^(#|//)[^\n]*`)

var reDeclVar = regexp.MustCompile(`^:=\w+`)
var reSetVar = regexp.MustCompile(`^=\w+`)
var reSliceHigh = regexp.MustCompile(`^::\d+`)
var reSliceRange = regexp.MustCompile(`^:\d+:\d+`)
var reSliceLen = regexp.MustCompile(`^:\d+`)
var reUseVar = regexp.MustCompile(`^\$(\w+|#)`)
var reExecVar = regexp.MustCompile(`^@\w+`)

type OpDeclVar string
type OpSetVar string
type OpUseVar string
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
	OpF32
	OpF64
	OpBits
	OpFloatFromBits
	OpBitStr
	OpLen
	OpConcat
	OpSlice
	OpSliceHigh
	OpAt
	OpZext
	OpSext
	OpSucc
	OpPred
	OpUlp
	OpDump
	OpPrint
	OpList
	OpDup
	OpSwap
	OpDrop
	// Block {...}
	OpStartBlock
	OpEndBlock
	OpExecute
	OpStartCall
	OpEndCall
	OpExecuteEq
	OpExecuteNe
	OpExecuteLt
	OpExecuteGt
)

var tokenMap = []struct {
	s string
	v any
}{
	// Operators are tested in order. If one operator is the prefix of
	// another, the longer operator should come first (e.g. "**" should
	// come before "*").
	{"<<", OpShl},
	{">>", OpShr},
	{"<=", OpLe},
	{"<", OpLt},
	{">=", OpGe},
	{">", OpGt},
	{"==", OpEq},
	{"!=", OpNe},
	{"**", OpExp},
	{"*", OpMul},
	{"/", OpDiv},
	{"-", OpSub},
	{"++", OpConcat},
	{"+", OpAdd},
	{"^", OpXor},
	{"|", OpOr},
	{"&", OpAnd},
	{"~", OpNot},
	{"neg", OpNeg},
	{"!", OpNeg},
	{"i64min", Num{int64(math.MinInt64), true}},
	{"i64max", Num{int64(math.MaxInt64), true}},
	{"u64min", Num{uint64(0), true}},
	{"u64max", Num{uint64(math.MaxUint64), true}},
	{"i32min", Num{int32(math.MinInt32), true}},
	{"i32max", Num{int32(math.MaxInt32), true}},
	{"u32min", Num{uint32(0), true}},
	{"u32max", Num{uint32(math.MaxUint32), true}},
	{"i16min", Num{int16(math.MinInt16), true}},
	{"i16max", Num{int16(math.MaxInt16), true}},
	{"u16min", Num{uint16(0), true}},
	{"u16max", Num{uint16(math.MaxUint16), true}},
	{"i8max", Num{int8(math.MaxInt8), true}},
	{"i8min", Num{int8(math.MinInt8), true}},
	{"u8min", Num{uint8(0), true}},
	{"u8max", Num{uint8(math.MaxUint8), true}},
	{"f64minnorm", Num{float64(0x1p-1022), true}},
	{"f64minsubnorm", Num{float64(math.SmallestNonzeroFloat64), true}},
	{"f64min", Num{float64(-math.MaxFloat64), true}},
	{"f64max", Num{float64(math.MaxFloat64), true}},
	{"f32minnorm", Num{float32(0x1p-126), true}},
	{"f32minsubnorm", Num{float32(math.SmallestNonzeroFloat32), true}},
	{"f32min", Num{float32(-math.MaxFloat32), true}},
	{"f32max", Num{float32(math.MaxFloat32), true}},
	{"i8", OpI8},
	{"i16", OpI16},
	{"i32", OpI32},
	{"i64", OpI64},
	{"u8", OpU8},
	{"u16", OpU16},
	{"u32", OpU32},
	{"u64", OpU64},
	{"bits", OpBits},
	{"fbits", OpFloatFromBits},
	{"floatfrombits", OpFloatFromBits},
	{"bstr", OpBitStr},
	{"::", OpBitStr},
	{"slice", OpSlice},
	{"at", OpAt},
	{"zext", OpZext},
	{"sext", OpSext},
	{"succ", OpSucc},
	{"after", OpSucc},
	{"next", OpSucc},
	{"pred", OpPred},
	{"before", OpPred},
	{"prev", OpPred},
	{"ulp", OpUlp},
	{"f32", OpF32},
	{"f64", OpF64},
	{"drop", OpDrop},
	{"dup", OpDup},
	{".", OpDup},
	{"swap", OpSwap},
	{"%", OpSwap},
	{"x", OpSwap},
	{"print", OpPrint}, // Concisely print the top of the stack
	{"p", OpPrint},
	{"dump", OpDump}, // Verbosely print the entire stack
	{"d", OpDump},
	{"list", OpList}, // Concisely print the entire stack
	{"ls", OpList},
	{"len", OpLen},
	{"l", OpList},
	{"{", OpStartBlock},
	{"}", OpEndBlock},
	// Conditional execution
	{"@=", OpExecuteEq},
	{"@!", OpExecuteNe},
	{"@<", OpExecuteLt},
	{"@>", OpExecuteGt},
	// Unconditional execution
	{"@(", OpStartCall},
	{")", OpEndCall},
	{"call", OpExecute},
	{"@", OpExecute},
}

func parseDec(s string) (any, error) {
	float := strings.ContainsAny(s, ".eE")
	if float {
		return strconv.ParseFloat(s, 64)
	}
	neg := strings.HasPrefix(s, "-")
	if neg {
		return strconv.ParseInt(s, 10, 64)
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if errors.Is(err, strconv.ErrRange) {
		return parseBitString("d:"+strings.TrimPrefix(s, "+"), 10, 0)
	}
	return v, err
}

func parseHex(s string) (any, error) {
	neg := strings.HasPrefix(s, "-")
	float := strings.ContainsAny(s, ".pP")

	if !float {
		if neg {
			return strconv.ParseInt(s, 0, 64)
		}
		digits := strings.TrimPrefix(s, "+")[2:]
		if len(digits) > 16 {
			return parseBitString("x:"+digits, 16, 4)
		}
		return strconv.ParseUint(s, 0, 64)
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
	neg := strings.HasPrefix(s, "-")
	float := strings.ContainsAny(s, ".pP")

	if !float {
		if neg {
			return strconv.ParseInt(s, 0, 64)
		}
		digits := strings.TrimPrefix(s, "+")[2:]
		if len(digits) > 64 {
			return parseBitString("b:"+digits, 2, 1)
		}
		return strconv.ParseUint(s, 0, 64)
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

func popToken(script string) (any, string, error) {
	script = strings.TrimSpace(script)
	if script == "" {
		return "", "", nil
	}

	comment := reComment.FindString(script)
	if comment != "" {
		return "", script[len(comment):], nil
	}

	if bs := reHexBitStr.FindString(script); bs != "" {
		if !hasTokenBoundary(script, len(bs)) {
			return syntaxError(script)
		}
		val, err := parseBitString(bs, 16, 4)
		return val, script[len(bs):], err
	}

	if bs := reBinBitStr.FindString(script); bs != "" {
		if !hasTokenBoundary(script, len(bs)) {
			return syntaxError(script)
		}
		val, err := parseBitString(bs, 2, 1)
		return val, script[len(bs):], err
	}

	if bs := reDecBitStr.FindString(script); bs != "" {
		if !hasTokenBoundary(script, len(bs)) {
			return syntaxError(script)
		}
		val, err := parseBitString(bs, 10, 0)
		return val, script[len(bs):], err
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

	declVar := reDeclVar.FindString(script)
	if declVar != "" {
		return OpDeclVar(declVar[2:]), script[len(declVar):], nil
	}

	setVar := reSetVar.FindString(script)
	if setVar != "" {
		return OpSetVar(setVar[1:]), script[len(setVar):], nil
	}

	if s := reSliceHigh.FindString(script); s != "" {
		if !hasTokenBoundary(script, len(s)) {
			return syntaxError(script)
		}
		length, err := strconv.ParseUint(s[2:], 10, 64)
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
		hi, err := strconv.ParseUint(parts[0], 10, 64)
		if err != nil {
			return nil, "", err
		}
		length, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			return nil, "", err
		}
		return []any{hi, length, OpSlice}, script[len(s):], nil
	}

	if s := reSliceLen.FindString(script); s != "" {
		if !hasTokenBoundary(script, len(s)) {
			return syntaxError(script)
		}
		length, err := strconv.ParseUint(s[1:], 10, 64)
		if err != nil {
			return nil, "", err
		}
		return []any{length, OpZext}, script[len(s):], nil
	}

	useVar := reUseVar.FindString(script)
	if useVar != "" {
		return OpUseVar(useVar[1:]), script[len(useVar):], nil
	}

	execVar := reExecVar.FindString(script)
	if execVar != "" {
		rest := script[len(execVar):]
		if strings.HasPrefix(rest, "(") {
			return []any{OpUseVar(execVar[1:]), OpStartCall}, rest[1:], nil
		}
		return []any{OpUseVar(execVar[1:]), OpExecute}, rest, nil
	}

	for _, e := range tokenMap {
		if strings.HasPrefix(script, e.s) {
			last := e.s[len(e.s)-1]
			isWord := (last >= 'a' && last <= 'z') || (last >= 'A' && last <= 'Z') || (last >= '0' && last <= '9')
			if !isWord || hasTokenBoundary(script, len(e.s)) {
				return e.v, script[len(e.s):], nil
			}
		}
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

func (s *Stack) PopAsBitStr(op string) BitString {
	switch x := s.Pop().(type) {
	case BitString:
		return x
	case Num:
		return x.OpBitStr()
	default:
		panic(fmt.Sprintf("unsupported operand for %s: %T", op, x))
	}
}

func (s *Stack) PopBlock() *Block {
	_ = s.Top().(*Block)
	return s.Pop().(*Block)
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
		return fmt.Sprintf("%v (%T)", x.val, x.val)
	case BitString:
		return x.Short()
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

type Frame struct {
	code  []any
	pos   int
	scope *Scope
	block *Block
}

type CallStack struct {
	frames []*Frame
	stack  *Stack
}

func (s *CallStack) CurrentScope() *Scope {
	return s.frames[len(s.frames)-1].scope
}

func (s *CallStack) PushFrame(block *Block) {
	scope := &Scope{parent: block.env}
	if len(s.frames) > 1 {
		top := s.frames[len(s.frames)-1]
		if top.pos == len(top.code) {
			// Tail call optimization. Re-use current top frame.
			top.pos = 0
			top.code = block.body
			top.scope = scope
			top.block = block
			return
		}
	}
	s.frames = append(s.frames, &Frame{block.body, 0, scope, block})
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
	for scope := s.CurrentScope(); scope != nil; scope = scope.parent {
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
	if (name == "_" || name == "this") && len(s.frames) > 1 {
		return top.block
	}
	if name == "#" {
		return Num{uint64(s.stack.Len()), false}
	}
	panic(fmt.Sprintf("no such var: %q", name))
}

func popAndDispatchBitwise(stack *Stack, numFn func(Num, Num) Num, bsFn func(BitString, BitString) BitString) {
	x := stack.Pop()
	y := stack.Pop()
	switch yv := y.(type) {
	case Num:
		stack.Push(numFn(yv, x.(Num)))
	case BitString:
		stack.Push(bsFn(yv, x.(BitString)))
	default:
		panic(fmt.Sprintf("unsupported operand: %T", y))
	}
}

func popAndConvert(stack *Stack, numFn func(Num) Num, bsFn func(BitString) Num) {
	switch x := stack.Pop().(type) {
	case Num:
		stack.Push(numFn(x))
	case BitString:
		stack.Push(bsFn(x))
	default:
		panic(fmt.Sprintf("unsupported operand: %T", x))
	}
}

func run(stack *Stack, globals map[string]any, input func() (string, error)) (skipOutput bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	skipOutput = false
	var callBlocks []*Block

	for {
		var src string
		src, err = input()
		if err != nil {
			if err == io.EOF {
				if len(callBlocks) > 0 {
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
			frames: []*Frame{{code: tokens, scope: &Scope{vars: globals}}},
			stack:  stack,
		}

		for !callStack.Empty() {
			tok := callStack.NextToken()
			printed := false

			// Wrap numbers
			switch v := tok.(type) {
			case int8, int16, int32, int64,
				uint8, uint16, uint32, uint64,
				float32, float64:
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
				switch v {
				// Arithmetic
				case OpAdd:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpAdd(x))
				case OpSub:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpSub(x))
				case OpMul:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpMul(x))
				case OpDiv:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpDiv(x))
				case OpExp:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpExp(x))
				case OpShl:
					shift := stack.PopNum()
					switch y := stack.Pop().(type) {
					case Num:
						stack.Push(y.OpShl(shift))
					case BitString:
						stack.Push(y.OpShl(shift))
					default:
						panic(fmt.Sprintf("unsupported operand for <<: %T", y))
					}
				case OpShr:
					shift := stack.PopNum()
					switch y := stack.Pop().(type) {
					case Num:
						stack.Push(y.OpShr(shift))
					case BitString:
						stack.Push(y.OpShr(shift))
					default:
						panic(fmt.Sprintf("unsupported operand for >>: %T", y))
					}
				case OpEq:
					x := stack.Pop()
					y := stack.Pop()
					switch yv := y.(type) {
					case Num:
						stack.Push(yv.OpEq(x.(Num)))
					case BitString:
						stack.Push(boolNum(yv.Equals(x.(BitString))))
					default:
						panic(fmt.Sprintf("unsupported operand for ==: %T", y))
					}
				case OpNe:
					x := stack.Pop()
					y := stack.Pop()
					switch yv := y.(type) {
					case Num:
						stack.Push(yv.OpNe(x.(Num)))
					case BitString:
						stack.Push(boolNum(!yv.Equals(x.(BitString))))
					default:
						panic(fmt.Sprintf("unsupported operand for !=: %T", y))
					}
				case OpLt:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpLt(x))
				case OpLe:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpLe(x))
				case OpGt:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpGt(x))
				case OpGe:
					x := stack.PopNum()
					y := stack.PopNum()
					stack.Push(y.OpGe(x))
				case OpNeg:
					x := stack.PopNum()
					stack.Push(x.OpNeg())
				// Bitwise operations
				case OpXor:
					popAndDispatchBitwise(stack, Num.OpXor, BitString.OpXor)
				case OpAnd:
					popAndDispatchBitwise(stack, Num.OpAnd, BitString.OpAnd)
				case OpOr:
					popAndDispatchBitwise(stack, Num.OpOr, BitString.OpOr)
				case OpNot:
					switch x := stack.Pop().(type) {
					case Num:
						stack.Push(x.OpNot())
					case BitString:
						stack.Push(x.OpNot())
					default:
						panic(fmt.Sprintf("unsupported operand for ~: %T", x))
					}
				// Conversions
				case OpI8:
					popAndConvert(stack, Num.OpI8, BitString.OpI8)
				case OpI16:
					popAndConvert(stack, Num.OpI16, BitString.OpI16)
				case OpI32:
					popAndConvert(stack, Num.OpI32, BitString.OpI32)
				case OpI64:
					popAndConvert(stack, Num.OpI64, BitString.OpI64)
				case OpU8:
					popAndConvert(stack, Num.OpU8, BitString.OpU8)
				case OpU16:
					popAndConvert(stack, Num.OpU16, BitString.OpU16)
				case OpU32:
					popAndConvert(stack, Num.OpU32, BitString.OpU32)
				case OpU64:
					popAndConvert(stack, Num.OpU64, BitString.OpU64)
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
					popAndConvert(stack, Num.OpFloatFromBits, BitString.OpFloatFromBits)
				case OpBitStr:
					stack.Push(stack.PopAsBitStr("bstr"))
				case OpLen:
					stack.Push(Num{uint64(stack.PopBitStr().Len()), false})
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
				case OpAt:
					i := stack.PopNum()
					bs := stack.PopAsBitStr("at")
					stack.Push(bs.OpAt(int(i.AsInt())))
				case OpZext:
					w := stack.PopNum()
					bs := stack.PopAsBitStr("zext")
					stack.Push(bs.OpZext(int(w.AsInt())))
				case OpSext:
					w := stack.PopNum()
					bs := stack.PopBitStr()
					stack.Push(bs.OpSext(int(w.AsInt())))
				case OpSucc:
					x := stack.PopNum()
					stack.Push(x.OpSucc())
				case OpPred:
					x := stack.PopNum()
					stack.Push(x.OpPred())
				case OpUlp:
					x := stack.PopNum()
					stack.Push(x.OpUlp())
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
				// Stack manipulation
				case OpDrop:
					if stack.Empty() {
						fmt.Println("(empty)")
					} else {
						stack.Pop()
					}
				case OpSwap:
					x := stack.Pop()
					y := stack.Pop()
					stack.Push(x)
					stack.Push(y)
				case OpDup:
					x := stack.Pop()
					stack.Push(x)
					stack.Push(x)
				case OpStartBlock:
					stack.Push(&Block{})
				case OpExecute:
					callStack.PushFrame(stack.PopBlock())
				case OpStartCall:
					callBlocks = append(callBlocks, stack.PopBlock())
				case OpEndCall:
					if len(callBlocks) == 0 {
						panic("unexpected )")
					}
					block := callBlocks[len(callBlocks)-1]
					callBlocks = callBlocks[:len(callBlocks)-1]
					callStack.PushFrame(block)
				case OpExecuteEq:
					block := stack.PopBlock()
					if stack.PopNum().AsFloat() == 0 {
						callStack.PushFrame(block)
					}
				case OpExecuteNe:
					block := stack.PopBlock()
					if stack.PopNum().AsFloat() != 0 {
						callStack.PushFrame(block)
					}
				case OpExecuteLt:
					block := stack.PopBlock()
					if stack.PopNum().AsFloat() < 0 {
						callStack.PushFrame(block)
					}
				case OpExecuteGt:
					block := stack.PopBlock()
					if stack.PopNum().AsFloat() > 0 {
						callStack.PushFrame(block)
					}
				}
			case OpDeclVar:
				callStack.DeclVar(string(v), stack.Pop())
			case OpSetVar:
				callStack.SetVar(string(v), stack.Pop())
			case OpUseVar:
				stack.Push(callStack.GetVar(string(v)))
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
		if _, err := run(&stack, vars, stringInput(stdlibScript)); err != nil {
			log.Fatalf("error: while loading stdlib: %v\n", err)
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
