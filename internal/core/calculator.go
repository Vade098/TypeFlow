package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// FormulaEvaluationError is returned when formula evaluation fails or contains invalid syntax.
type FormulaEvaluationError struct {
	Message string
}

func (e *FormulaEvaluationError) Error() string {
	return e.Message
}

// Token types for formula lexer
type tokenType int

const (
	tokEOF tokenType = iota
	tokNumber
	tokIdent
	tokPlus
	tokMinus
	tokMul
	tokDiv
	tokFloorDiv
	tokMod
	tokPower
	tokLParen
	tokRParen
	tokComma
)

type token struct {
	typ tokenType
	val string
	num float64
}

// Lexer tokenizes formula strings safely.
type lexer struct {
	src []rune
	pos int
}

func newLexer(src string) *lexer {
	return &lexer{src: []rune(src), pos: 0}
}

func (l *lexer) nextToken() (token, error) {
	for l.pos < len(l.src) && unicode.IsSpace(l.src[l.pos]) {
		l.pos++
	}
	if l.pos >= len(l.src) {
		return token{typ: tokEOF}, nil
	}

	ch := l.src[l.pos]

	// Handle braces if formula passed with {var_name}
	if ch == '{' {
		l.pos++
		start := l.pos
		for l.pos < len(l.src) && l.src[l.pos] != '}' && (unicode.IsLetter(l.src[l.pos]) || unicode.IsDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
		ident := string(l.src[start:l.pos])
		if l.pos < len(l.src) && l.src[l.pos] == '}' {
			l.pos++
		}
		return token{typ: tokIdent, val: ident}, nil
	}

	// Numbers
	if unicode.IsDigit(ch) || (ch == '.' && l.pos+1 < len(l.src) && unicode.IsDigit(l.src[l.pos+1])) {
		start := l.pos
		hasDot := false
		for l.pos < len(l.src) {
			curr := l.src[l.pos]
			if curr == '.' {
				if hasDot {
					break
				}
				hasDot = true
				l.pos++
			} else if unicode.IsDigit(curr) {
				l.pos++
			} else if curr == 'e' || curr == 'E' {
				l.pos++
				if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
					l.pos++
				}
			} else {
				break
			}
		}
		rawNum := string(l.src[start:l.pos])
		val, err := strconv.ParseFloat(rawNum, 64)
		if err != nil {
			return token{}, &FormulaEvaluationError{Message: fmt.Sprintf("invalid number literal: %s", rawNum)}
		}
		return token{typ: tokNumber, val: rawNum, num: val}, nil
	}

	// Identifiers (variable names, functions)
	if unicode.IsLetter(ch) || ch == '_' {
		start := l.pos
		for l.pos < len(l.src) && (unicode.IsLetter(l.src[l.pos]) || unicode.IsDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
		ident := string(l.src[start:l.pos])
		return token{typ: tokIdent, val: ident}, nil
	}

	// Operators and punctuation
	l.pos++
	switch ch {
	case '+':
		return token{typ: tokPlus, val: "+"}, nil
	case '-':
		return token{typ: tokMinus, val: "-"}, nil
	case '*':
		if l.pos < len(l.src) && l.src[l.pos] == '*' {
			l.pos++
			return token{typ: tokPower, val: "**"}, nil
		}
		return token{typ: tokMul, val: "*"}, nil
	case '/':
		if l.pos < len(l.src) && l.src[l.pos] == '/' {
			l.pos++
			return token{typ: tokFloorDiv, val: "//"}, nil
		}
		return token{typ: tokDiv, val: "/"}, nil
	case '%':
		return token{typ: tokMod, val: "%"}, nil
	case '^':
		return token{typ: tokPower, val: "^"}, nil
	case '(':
		return token{typ: tokLParen, val: "("}, nil
	case ')':
		return token{typ: tokRParen, val: ")"}, nil
	case ',':
		return token{typ: tokComma, val: ","}, nil
	default:
		return token{}, &FormulaEvaluationError{Message: fmt.Sprintf("unsupported character: '%c'", ch)}
	}
}

// Parser implements safe recursive descent parsing of mathematical expressions.
type parser struct {
	lex       *lexer
	curr      token
	variables map[string]any
}

func newParser(formula string, variables map[string]any) (*parser, error) {
	lex := newLexer(formula)
	p := &parser{lex: lex, variables: variables}
	tok, err := lex.nextToken()
	if err != nil {
		return nil, err
	}
	p.curr = tok
	return p, nil
}

func (p *parser) advance() error {
	tok, err := p.lex.nextToken()
	if err != nil {
		return err
	}
	p.curr = tok
	return nil
}

func (p *parser) parseExpression() (float64, error) {
	return p.parseAddition()
}

func (p *parser) parseAddition() (float64, error) {
	left, err := p.parseMultiplication()
	if err != nil {
		return 0, err
	}

	for p.curr.typ == tokPlus || p.curr.typ == tokMinus {
		op := p.curr.typ
		if err := p.advance(); err != nil {
			return 0, err
		}
		right, err := p.parseMultiplication()
		if err != nil {
			return 0, err
		}
		if op == tokPlus {
			left = left + right
		} else {
			left = left - right
		}
	}
	return left, nil
}

func (p *parser) parseMultiplication() (float64, error) {
	left, err := p.parseUnary()
	if err != nil {
		return 0, err
	}

	for p.curr.typ == tokMul || p.curr.typ == tokDiv || p.curr.typ == tokFloorDiv || p.curr.typ == tokMod {
		op := p.curr.typ
		if err := p.advance(); err != nil {
			return 0, err
		}
		right, err := p.parseUnary()
		if err != nil {
			return 0, err
		}
		switch op {
		case tokMul:
			left = left * right
		case tokDiv:
			if right == 0.0 {
				left = 0.0 // Safe division by zero
			} else {
				left = left / right
			}
		case tokFloorDiv:
			if right == 0.0 {
				left = 0.0
			} else {
				left = math.Floor(left / right)
			}
		case tokMod:
			if right == 0.0 {
				left = 0.0
			} else {
				left = math.Mod(left, right)
			}
		}
	}
	return left, nil
}

func (p *parser) parseUnary() (float64, error) {
	if p.curr.typ == tokPlus {
		if err := p.advance(); err != nil {
			return 0, err
		}
		return p.parseUnary()
	}
	if p.curr.typ == tokMinus {
		if err := p.advance(); err != nil {
			return 0, err
		}
		// Unary minus binds outside power: -2 ** 3 is -(2 ** 3) = -8
		val, err := p.parsePower()
		if err != nil {
			return 0, err
		}
		return -val, nil
	}
	return p.parsePower()
}

func (p *parser) parsePower() (float64, error) {
	left, err := p.parsePrimary()
	if err != nil {
		return 0, err
	}

	if p.curr.typ == tokPower {
		if err := p.advance(); err != nil {
			return 0, err
		}
		// Power is right-associative: 2 ** 3 ** 2 = 2 ** 9
		right, err := p.parseUnary()
		if err != nil {
			return 0, err
		}
		return math.Pow(left, right), nil
	}
	return left, nil
}

func (p *parser) parsePrimary() (float64, error) {
	switch p.curr.typ {
	case tokNumber:
		val := p.curr.num
		if err := p.advance(); err != nil {
			return 0, err
		}
		return val, nil

	case tokLParen:
		if err := p.advance(); err != nil {
			return 0, err
		}
		val, err := p.parseExpression()
		if err != nil {
			return 0, err
		}
		if p.curr.typ != tokRParen {
			return 0, &FormulaEvaluationError{Message: "missing closing parenthesis ')'"}
		}
		if err := p.advance(); err != nil {
			return 0, err
		}
		return val, nil

	case tokIdent:
		ident := p.curr.val
		if err := p.advance(); err != nil {
			return 0, err
		}

		// Function call
		if p.curr.typ == tokLParen {
			if err := p.advance(); err != nil {
				return 0, err
			}
			var args []float64
			if p.curr.typ != tokRParen {
				for {
					arg, err := p.parseExpression()
					if err != nil {
						return 0, err
					}
					args = append(args, arg)
					if p.curr.typ == tokComma {
						if err := p.advance(); err != nil {
							return 0, err
						}
					} else {
						break
					}
				}
			}
			if p.curr.typ != tokRParen {
				return 0, &FormulaEvaluationError{Message: fmt.Sprintf("missing closing ')' for function '%s'", ident)}
			}
			if err := p.advance(); err != nil {
				return 0, err
			}
			return p.callFunction(ident, args)
		}

		// Constant or variable
		if strings.ToLower(ident) == "pi" {
			return math.Pi, nil
		}

		return p.resolveVariable(ident)

	default:
		return 0, &FormulaEvaluationError{Message: fmt.Sprintf("unexpected token: '%s'", p.curr.val)}
	}
}

func (p *parser) callFunction(name string, args []float64) (float64, error) {
	switch strings.ToLower(name) {
	case "round":
		if len(args) == 1 {
			return math.Round(args[0]), nil
		} else if len(args) == 2 {
			precision := int(args[1])
			factor := math.Pow(10, float64(precision))
			return math.Round(args[0]*factor) / factor, nil
		}
		return 0, &FormulaEvaluationError{Message: "round() requires 1 or 2 arguments"}
	case "sqrt":
		if len(args) != 1 {
			return 0, &FormulaEvaluationError{Message: "sqrt() requires exactly 1 argument"}
		}
		if args[0] < 0 {
			return 0.0, nil
		}
		return math.Sqrt(args[0]), nil
	case "abs":
		if len(args) != 1 {
			return 0, &FormulaEvaluationError{Message: "abs() requires exactly 1 argument"}
		}
		return math.Abs(args[0]), nil
	case "min":
		if len(args) == 0 {
			return 0, &FormulaEvaluationError{Message: "min() requires at least 1 argument"}
		}
		minVal := args[0]
		for _, v := range args[1:] {
			if v < minVal {
				minVal = v
			}
		}
		return minVal, nil
	case "max":
		if len(args) == 0 {
			return 0, &FormulaEvaluationError{Message: "max() requires at least 1 argument"}
		}
		maxVal := args[0]
		for _, v := range args[1:] {
			if v > maxVal {
				maxVal = v
			}
		}
		return maxVal, nil
	default:
		return 0, &FormulaEvaluationError{Message: fmt.Sprintf("unsupported or forbidden function: '%s'", name)}
	}
}

func (p *parser) resolveVariable(name string) (float64, error) {
	val, ok := p.variables[name]
	if !ok {
		// Try fallback to name + "_raw"
		rawKey := name + "_raw"
		if rawVal, okRaw := p.variables[rawKey]; okRaw {
			val = rawVal
			ok = true
		}
	}
	if !ok {
		return 0, &FormulaEvaluationError{Message: fmt.Sprintf("unknown variable: '%s'", name)}
	}

	return toFloat64(val, name)
}

func toFloat64(val any, name string) (float64, error) {
	switch v := val.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case string:
		cleaned := strings.TrimSpace(v)
		cleaned = strings.ReplaceAll(cleaned, ",", ".")
		f, err := strconv.ParseFloat(cleaned, 64)
		if err != nil {
			return 0, &FormulaEvaluationError{
				Message: fmt.Sprintf("variable '%s' value '%s' cannot be converted to float", name, v),
			}
		}
		return f, nil
	default:
		return 0, &FormulaEvaluationError{
			Message: fmt.Sprintf("unsupported type for variable '%s': %T", name, val),
		}
	}
}

// EvaluateFormula safely evaluates a mathematical formula with variables.
func EvaluateFormula(formula string, variables map[string]any) (float64, error) {
	cleaned := strings.TrimSpace(formula)
	if cleaned == "" {
		return 0.0, nil
	}

	vars := variables
	if vars == nil {
		vars = make(map[string]any)
	}

	p, err := newParser(cleaned, vars)
	if err != nil {
		return 0, err
	}

	res, err := p.parseExpression()
	if err != nil {
		return 0, err
	}

	if p.curr.typ != tokEOF {
		return 0, &FormulaEvaluationError{Message: fmt.Sprintf("unexpected token at end of formula: '%s'", p.curr.val)}
	}

	return res, nil
}

// CalcEllipsoidVolume calculates volume of an ellipsoid: V = (pi / 6) * a * b * c.
func CalcEllipsoidVolume(a, b, c float64, unitIn, unitOut string) float64 {
	vol := (math.Pi / 6.0) * a * b * c
	if unitIn == "mm" && unitOut == "cm3" {
		vol = vol / 1000.0
	} else if unitIn == "cm" && unitOut == "mm3" {
		vol = vol * 1000.0
	}
	return vol
}

// CalcNascet calculates arterial stenosis percentage according to NASCET criteria.
func CalcNascet(dStenosis, dNormal float64) float64 {
	if dNormal <= 0 {
		return 0.0
	}
	stenosis := ((dNormal - dStenosis) / dNormal) * 100.0
	if stenosis < 0.0 {
		return 0.0
	}
	if stenosis > 100.0 {
		return 100.0
	}
	return stenosis
}

// CalcBMI calculates Body Mass Index (BMI).
func CalcBMI(weightKg, height float64) float64 {
	if height <= 0 || weightKg <= 0 {
		return 0.0
	}
	h := height
	if h > 3.0 {
		h = h / 100.0
	}
	return weightKg / (h * h)
}

// CalcAdrenalAPW calculates Absolute Percentage Washout (APW) for adrenal lesions in CT.
func CalcAdrenalAPW(enhanced, delayed, unenhanced float64) float64 {
	denom := enhanced - unenhanced
	if denom == 0 {
		return 0.0
	}
	return ((enhanced - delayed) / denom) * 100.0
}

// CalcAdrenalRPW calculates Relative Percentage Washout (RPW) for adrenal lesions in CT.
func CalcAdrenalRPW(enhanced, delayed float64) float64 {
	if enhanced == 0 {
		return 0.0
	}
	return ((enhanced - delayed) / enhanced) * 100.0
}

// CalcRECIST calculates RECIST 1.1 sum of diameters.
func CalcRECIST(lesions any) float64 {
	total := 0.0
	if slice, ok := lesions.([]float64); ok {
		for _, v := range slice {
			total += v
		}
		return total
	}
	if slice, ok := lesions.([]any); ok {
		for _, item := range slice {
			if f, err := toFloat64(item, "lesion"); err == nil {
				total += f
			}
		}
		return total
	}
	return total
}

func getVarFloat(v map[string]any, key string) float64 {
	if val, ok := v[key]; ok {
		f, _ := toFloat64(val, key)
		return f
	}
	return 0.0
}

// Calculate runs calculation either by preset key or custom formula, optionally rounding to precision.
func Calculate(formulaOrPreset string, variables map[string]any, precision *int) (float64, error) {
	vars := variables
	if vars == nil {
		vars = make(map[string]any)
	}

	key := strings.TrimSpace(formulaOrPreset)
	var res float64
	var err error

	switch key {
	case "ellipsoid_cm":
		res = CalcEllipsoidVolume(getVarFloat(vars, "a"), getVarFloat(vars, "b"), getVarFloat(vars, "c"), "cm", "cm3")
	case "ellipsoid_mm":
		res = CalcEllipsoidVolume(getVarFloat(vars, "a"), getVarFloat(vars, "b"), getVarFloat(vars, "c"), "mm", "cm3")
	case "nascet":
		res = CalcNascet(getVarFloat(vars, "d_stenosis"), getVarFloat(vars, "d_normal"))
	case "bmi":
		res = CalcBMI(getVarFloat(vars, "weight"), getVarFloat(vars, "height"))
	case "adrenal_apw":
		res = CalcAdrenalAPW(getVarFloat(vars, "enhanced"), getVarFloat(vars, "delayed"), getVarFloat(vars, "unenhanced"))
	case "adrenal_rpw":
		res = CalcAdrenalRPW(getVarFloat(vars, "enhanced"), getVarFloat(vars, "delayed"))
	case "recist":
		res = CalcRECIST(vars["lesions"])
	default:
		res, err = EvaluateFormula(key, vars)
		if err != nil {
			return 0, err
		}
	}

	if precision != nil {
		factor := math.Pow(10, float64(*precision))
		res = math.Round(res*factor) / factor
	}

	return res, nil
}
