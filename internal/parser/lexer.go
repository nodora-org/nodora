package parser

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"nodora.org/nodora/internal/ast"
)

type lexer struct {
	input     string
	pos       int
	line      int
	col       int
	lastError string
	lexFailed bool
	result    *ast.Program
	tokLine   int
	tokCol    int
}

// readable names for tokens in syntax error messages
var tokenDisplay = map[string]string{
	"$end": "end of input", "$unk": "unknown token",
	"IDENT": "identifier", "STRING": "string", "NUMBER": "number",
	"LPAREN": "'('", "RPAREN": "')'", "LBRACE": "'{'", "RBRACE": "'}'",
	"LBRACKET": "'['", "RBRACKET": "']'", "COLON": "':'", "COMMA": "','",
	"QMARK": "'?'", "DOT": "'.'", "NAMESPACE": "'::'",
	"PLUS": "'+'", "MINUS": "'-'", "STAR": "'*'", "SLASH": "'/'", "MOD": "'%'",
	"GT": "'>'", "LT": "'<'", "GTE": "'>='", "LTE": "'<='", "EQ": "'=='", "NEQ": "'!='",
	"AND": "'&&'", "OR": "'||'", "NOT": "'!'", "ASSIGN": "'='", "FATARROW": "'=>'", "PIPE": "'|'",
	"DOTDOT": "'..'", "DOTDOTEQ": "'..='",
}

func init() {
	yyErrorVerbose = true
	for kw := range keywords {
		tokenDisplay[strings.ToUpper(kw)] = "'" + kw + "'"
	}
	for i, name := range yyToknames {
		if d, ok := tokenDisplay[name]; ok {
			yyToknames[i] = d
		}
	}
}

var keywords = map[string]int{
	"signal": SIGNAL,
	"rule":   RULE,
	"const":  CONST,
	"emit":   EMIT,
	"when":   WHEN,
	"out":    OUT,
	"in":     IN,
	"if":     IF,
	"then":   THEN,
	"else":   ELSE,
	"true":   TRUE,
	"false":  FALSE,
	"null":   NULL,
	"match":  MATCH,
	"for":    FOR,
}

// NewLexer creates a new lexer for the given input string.
func newLexer(input string) *lexer {
	return &lexer{input: input, line: 1, col: 0}
}

func (l *lexer) Lex(lval *yySymType) int {
	if l == nil {
		return 0
	}
	// skip whitespace and comments
	for {
		if l.pos >= len(l.input) {
			// an "unexpected end of input" error points at the end
			l.tokLine, l.tokCol = l.line, l.col
			return 0
		}
		c := l.input[l.pos]
		// whitespace
		if c == ' ' || c == '\t' || c == '\r' {
			l.pos++
			l.col++
			continue
		}
		if c == '\n' {
			l.pos++
			l.line++
			l.col = 0
			continue
		}
		// line comment // ...
		if c == '/' && l.pos+1 < len(l.input) && l.input[l.pos+1] == '/' {
			l.advance(2)
			for l.pos < len(l.input) && l.input[l.pos] != '\n' {
				l.advance(1)
			}
			continue
		}
		break
	}
	if l.pos >= len(l.input) {
		return 0
	}

	// Capture the start position of this token
	startLine := l.line
	startCol := l.col
	l.tokLine, l.tokCol = startLine, startCol

	// Helper to set span in lval
	setSpan := func() {
		lval.span.Start = ast.Position{Line: startLine, Col: startCol}
		lval.span.End = ast.Position{Line: l.line, Col: l.col}
	}

	// range operators: "..=" is inclusive, ".." exclusive. In "0..=>" the
	// '=' belongs to "=>", so that is an open range "0.." followed by "=>".
	if l.peek(0) == '.' && l.peek(1) == '.' {
		if l.peek(2) == '=' && l.peek(3) != '>' {
			l.advance(3)
			setSpan()
			return DOTDOTEQ
		}
		l.advance(2)
		setSpan()
		return DOTDOT
	}

	// two-char tokens
	if l.pos+1 < len(l.input) {
		two := l.input[l.pos : l.pos+2]
		switch two {
		case "&&":
			l.pos += 2
			l.col += 2
			setSpan()
			return AND
		case "||":
			l.pos += 2
			l.col += 2
			setSpan()
			return OR
		case "==":
			l.pos += 2
			l.col += 2
			setSpan()
			return EQ
		case "!=":
			l.pos += 2
			l.col += 2
			setSpan()
			return NEQ
		case ">=":
			l.pos += 2
			l.col += 2
			setSpan()
			return GTE
		case "<=":
			l.pos += 2
			l.col += 2
			setSpan()
			return LTE
		case "::":
			l.pos += 2
			l.col += 2
			setSpan()
			return NAMESPACE
		case "=>":
			l.pos += 2
			l.col += 2
			setSpan()
			return FATARROW
		}
	}

	ch := l.input[l.pos]

	// string literal; escapes are decoded while scanning
	if ch == '"' {
		l.pos++
		l.col++
		var b strings.Builder
		for l.pos < len(l.input) {
			c := l.input[l.pos]
			if c == '"' {
				lval.str = b.String()
				l.pos++
				l.col++
				setSpan()
				return STRING
			}
			if c == '\\' {
				val, n, err := readEscape(l.input[l.pos:])
				if err != "" {
					// report the error at the backslash
					l.tokLine, l.tokCol = l.line, l.col
					l.lexError(err)
					return 0
				}
				b.WriteString(val)
				l.pos += n
				l.col += n
				continue
			}
			if c == '\n' {
				l.line++
				l.col = 0
			} else {
				l.col++
			}
			b.WriteByte(c)
			l.pos++
		}
		l.lexError("unterminated string")
		return 0
	}

	// punctuation tokens
	switch ch {
	case '(':
		l.pos++
		l.col++
		setSpan()
		return LPAREN
	case ')':
		l.pos++
		l.col++
		setSpan()
		return RPAREN
	case '!':
		l.pos++
		l.col++
		setSpan()
		return NOT
	case '{':
		l.pos++
		l.col++
		setSpan()
		return LBRACE
	case '}':
		l.pos++
		l.col++
		setSpan()
		return RBRACE
	case '[':
		l.pos++
		l.col++
		setSpan()
		return LBRACKET
	case ']':
		l.pos++
		l.col++
		setSpan()
		return RBRACKET
	case '?':
		l.pos++
		l.col++
		setSpan()
		return QMARK
	case ':':
		l.pos++
		l.col++
		setSpan()
		return COLON
	case ',':
		l.pos++
		l.col++
		setSpan()
		return COMMA
	case '.':
		l.pos++
		l.col++
		setSpan()
		return DOT
	case '>':
		l.pos++
		l.col++
		setSpan()
		return GT
	case '<':
		l.pos++
		l.col++
		setSpan()
		return LT
	case '=':
		l.pos++
		l.col++
		setSpan()
		return ASSIGN
	case '+':
		l.pos++
		l.col++
		setSpan()
		return PLUS
	case '-':
		l.pos++
		l.col++
		setSpan()
		return MINUS
	case '*':
		l.pos++
		l.col++
		setSpan()
		return STAR
	case '/':
		l.pos++
		l.col++
		setSpan()
		return SLASH
	case '%':
		l.pos++
		l.col++
		setSpan()
		return MOD
	case '|':
		l.pos++
		l.col++
		setSpan()
		return PIPE
	}

	// identifiers or keywords
	if isAlpha(ch) {
		start := l.pos
		l.pos++
		l.col++
		for l.pos < len(l.input) {
			c := l.input[l.pos]
			if isAlphaNum(c) {
				l.pos++
				l.col++
			} else {
				break
			}
		}
		lit := l.input[start:l.pos]
		if tok, ok := keywords[lit]; ok {
			setSpan()
			return tok
		}
		lval.str = lit
		setSpan()
		return IDENT
	}

	// numbers
	if isDigit(ch) {
		start := l.pos
		if !l.scanDigits() {
			return 0
		}
		if l.peek(0) == '.' && isDigit(l.peek(1)) {
			l.advance(1)
			if !l.scanDigits() {
				return 0
			}
		}
		if c := l.peek(0); c == 'e' || c == 'E' {
			n := 1
			if s := l.peek(1); s == '+' || s == '-' {
				n = 2
			}
			if !isDigit(l.peek(n)) {
				l.numberError("exponent has no digits")
				return 0
			}
			l.advance(n)
			if !l.scanDigits() {
				return 0
			}
		}
		lval.str = l.input[start:l.pos]
		setSpan()
		return NUMBER
	}

	// unknown character
	l.pos++
	l.col++
	l.lexError("unexpected character: " + string(ch))
	return 0
}

func (l *lexer) peek(n int) byte {
	if l.pos+n < len(l.input) {
		return l.input[l.pos+n]
	}
	return 0
}

func (l *lexer) advance(n int) {
	l.pos += n
	l.col += n
}

func (l *lexer) scanDigits() bool {
	for {
		for isDigit(l.peek(0)) {
			l.advance(1)
		}
		if l.peek(0) != '_' {
			return true
		}
		if !isDigit(l.peek(1)) {
			l.numberError("'_' must be between digits")
			return false
		}
		l.advance(1)
	}
}

func (l *lexer) numberError(msg string) {
	l.tokLine, l.tokCol = l.line, l.col
	l.lexError("invalid number: " + msg)
}

func (l *lexer) lexError(s string) {
	l.lastError = s
	l.lexFailed = true
}

func (l *lexer) Error(s string) {
	if !l.lexFailed {
		l.lastError = s
	}
}

// Helpers
func isAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isAlphaNum(b byte) bool {
	return isAlpha(b) || (b >= '0' && b <= '9')
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

func readEscape(s string) (string, int, string) {
	if len(s) < 2 {
		return "", 0, "unterminated string"
	}
	switch s[1] {
	case 'n':
		return "\n", 2, ""
	case 't':
		return "\t", 2, ""
	case 'r':
		return "\r", 2, ""
	case '"':
		return `"`, 2, ""
	case '\\':
		return `\`, 2, ""
	case 'u':
		var hex string
		var n int
		if len(s) > 2 && s[2] == '{' {
			end := strings.IndexByte(s, '}')
			if end < 4 || end > 9 || !isHex(s[3:end]) {
				return "", 0, `invalid unicode escape: '\u{' must be followed by 1 to 6 hex digits and '}'`
			}
			hex, n = s[3:end], end+1
		} else {
			if len(s) < 6 || !isHex(s[2:6]) {
				return "", 0, `invalid unicode escape: '\u' must be followed by 4 hex digits, or use '\u{...}'`
			}
			hex, n = s[2:6], 6
		}
		v, _ := strconv.ParseUint(hex, 16, 32)
		if v > utf8.MaxRune {
			return "", 0, fmt.Sprintf(`invalid unicode escape: U+%X is out of range`, v)
		}
		if v >= 0xD800 && v <= 0xDFFF {
			return "", 0, fmt.Sprintf(`invalid unicode escape: U+%X is a surrogate, use '\u{...}' with the full code point`, v)
		}
		return string(rune(v)), n, ""
	}
	r, _ := utf8.DecodeRuneInString(s[1:])
	if !unicode.IsPrint(r) {
		// a line break or tab after the backslash would break the message
		return "", 0, fmt.Sprintf(`invalid escape sequence: '\' followed by U+%04X (use '\\' for a backslash)`, r)
	}
	return "", 0, fmt.Sprintf(`invalid escape sequence '\%c' (use '\\' for a backslash)`, r)
}
