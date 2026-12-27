package gleam

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Lexer tokenizes Gleam source code with exact line/column spans.
type Lexer struct {
	src        string
	offset     int
	line       int
	col        int
	Diagnostic []Diagnostic
}

// NewLexer creates a Lexer for a Gleam source buffer.
func NewLexer(src string) *Lexer {
	return &Lexer{
		src:    src,
		offset: 0,
		line:   1,
		col:    1,
	}
}

// Tokenize scans all tokens from the input source, optionally preserving comments.
func Tokenize(src string, includeComments bool) ([]Token, []Diagnostic) {
	l := NewLexer(src)
	var tokens []Token
	for {
		tok := l.NextToken()
		if !includeComments && (tok.Kind == TokenComment || tok.Kind == TokenDocComment || tok.Kind == TokenModComment) {
			continue
		}
		tokens = append(tokens, tok)
		if tok.Kind == TokenEOF {
			break
		}
	}
	return tokens, l.Diagnostic
}

func (l *Lexer) pos() Position {
	return Position{Line: l.line, Column: l.col, Offset: l.offset}
}

func (l *Lexer) peek() rune {
	if l.offset >= len(l.src) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.src[l.offset:])
	return r
}

func (l *Lexer) peekAt(ahead int) byte {
	idx := l.offset + ahead
	if idx >= len(l.src) {
		return 0
	}
	return l.src[idx]
}

func (l *Lexer) advance() rune {
	if l.offset >= len(l.src) {
		return 0
	}
	r, w := utf8.DecodeRuneInString(l.src[l.offset:])
	l.offset += w
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return r
}

func (l *Lexer) skipWhitespace() {
	for l.offset < len(l.src) {
		r := l.peek()
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			l.advance()
		} else {
			break
		}
	}
}

// NextToken returns the next token in the stream.
func (l *Lexer) NextToken() Token {
	l.skipWhitespace()
	start := l.pos()
	if l.offset >= len(l.src) {
		return Token{Kind: TokenEOF, Literal: "", Span: Span{Start: start, End: start}}
	}

	ch := l.src[l.offset]

	// Comments: ////, ///, //
	if ch == '/' && l.peekAt(1) == '/' {
		kind := TokenComment
		if l.peekAt(2) == '/' {
			if l.peekAt(3) == '/' {
				kind = TokenModComment
			} else {
				kind = TokenDocComment
			}
		}
		startOff := l.offset
		for l.offset < len(l.src) && l.peek() != '\n' {
			l.advance()
		}
		lit := strings.TrimRight(l.src[startOff:l.offset], "\r")
		return Token{Kind: kind, Literal: lit, Span: Span{Start: start, End: l.pos()}}
	}

	// String literal
	if ch == '"' {
		return l.readString(start)
	}

	// Numbers
	if ch >= '0' && ch <= '9' {
		return l.readNumber(start)
	}

	// Identifiers, Type Identifiers, Discard Identifiers, Keywords
	r := l.peek()
	if r == '_' || unicode.IsLetter(r) {
		return l.readIdentifier(start)
	}

	// Operators & Punctuation
	l.advance()
	switch ch {
	case '@':
		return l.makeTok(TokenAt, "@", start)
	case '#':
		return l.makeTok(TokenHash, "#", start)
	case '(':
		return l.makeTok(TokenLParen, "(", start)
	case ')':
		return l.makeTok(TokenRParen, ")", start)
	case '{':
		return l.makeTok(TokenLBrace, "{", start)
	case '}':
		return l.makeTok(TokenRBrace, "}", start)
	case '[':
		return l.makeTok(TokenLBracket, "[", start)
	case ']':
		return l.makeTok(TokenRBracket, "]", start)
	case ',':
		return l.makeTok(TokenComma, ",", start)
	case ':':
		return l.makeTok(TokenColon, ":", start)
	case '.':
		if l.peek() == '.' {
			l.advance()
			return l.makeTok(TokenDotDot, "..", start)
		}
		return l.makeTok(TokenDot, ".", start)
	case '=':
		if l.peek() == '=' {
			l.advance()
			return l.makeTok(TokenEqEq, "==", start)
		}
		return l.makeTok(TokenEq, "=", start)
	case '!':
		if l.peek() == '=' {
			l.advance()
			return l.makeTok(TokenNotEq, "!=", start)
		}
		return l.makeTok(TokenBang, "!", start)
	case '&':
		if l.peek() == '&' {
			l.advance()
			return l.makeTok(TokenAndAnd, "&&", start)
		}
	case '|':
		if l.peek() == '>' {
			l.advance()
			return l.makeTok(TokenPipe, "|>", start)
		}
		if l.peek() == '|' {
			l.advance()
			return l.makeTok(TokenOrOr, "||", start)
		}
		return l.makeTok(TokenBar, "|", start)
	case '+':
		if l.peek() == '.' {
			l.advance()
			return l.makeTok(TokenPlusDot, "+.", start)
		}
		return l.makeTok(TokenPlus, "+", start)
	case '-':
		if l.peek() == '>' {
			l.advance()
			return l.makeTok(TokenArrow, "->", start)
		}
		if l.peek() == '.' {
			l.advance()
			return l.makeTok(TokenMinusDot, "-.", start)
		}
		return l.makeTok(TokenMinus, "-", start)
	case '*':
		if l.peek() == '.' {
			l.advance()
			return l.makeTok(TokenStarDot, "*.", start)
		}
		return l.makeTok(TokenStar, "*", start)
	case '/':
		if l.peek() == '.' {
			l.advance()
			return l.makeTok(TokenSlashDot, "/.", start)
		}
		return l.makeTok(TokenSlash, "/", start)
	case '%':
		if l.peek() == '.' {
			l.advance()
			return l.makeTok(TokenPercentDot, "%.", start)
		}
		return l.makeTok(TokenPercent, "%", start)
	case '<':
		switch l.peek() {
		case '<':
			l.advance()
			return l.makeTok(TokenLtLt, "<<", start)
		case '>':
			l.advance()
			return l.makeTok(TokenLtGt, "<>", start)
		case '-':
			l.advance()
			return l.makeTok(TokenLArrow, "<-", start)
		case '=':
			l.advance()
			if l.peek() == '.' {
				l.advance()
				return l.makeTok(TokenLtEqDot, "<=.", start)
			}
			return l.makeTok(TokenLtEq, "<=", start)
		case '.':
			l.advance()
			return l.makeTok(TokenLtDot, "<.", start)
		default:
			return l.makeTok(TokenLt, "<", start)
		}
	case '>':
		switch l.peek() {
		case '>':
			l.advance()
			return l.makeTok(TokenGtGt, ">>", start)
		case '=':
			l.advance()
			if l.peek() == '.' {
				l.advance()
				return l.makeTok(TokenGtEqDot, ">=.", start)
			}
			return l.makeTok(TokenGtEq, ">=", start)
		case '.':
			l.advance()
			return l.makeTok(TokenGtDot, ">.", start)
		default:
			return l.makeTok(TokenGt, ">", start)
		}
	}

	lit := l.src[start.Offset:l.offset]
	span := Span{Start: start, End: l.pos()}
	l.Diagnostic = append(l.Diagnostic, Diagnostic{
		Severity: SeverityError,
		Code:     "E0001",
		Message:  "Unexpected character: " + lit,
		Span:     span,
	})
	return Token{Kind: TokenIllegal, Literal: lit, Span: span}
}

func (l *Lexer) makeTok(kind TokenKind, lit string, start Position) Token {
	return Token{Kind: kind, Literal: lit, Span: Span{Start: start, End: l.pos()}}
}

func (l *Lexer) readString(start Position) Token {
	l.advance() // consume opening "
	var sb strings.Builder
	terminated := false
	for l.offset < len(l.src) {
		r := l.advance()
		if r == '"' {
			terminated = true
			break
		}
		if r == '\\' && l.offset < len(l.src) {
			esc := l.advance()
			switch esc {
			case 'n':
				sb.WriteByte('\n')
			case 'r':
				sb.WriteByte('\r')
			case 't':
				sb.WriteByte('\t')
			case 'e':
				sb.WriteByte(0x1b)
			case 'f':
				sb.WriteByte('\f')
			case '\\':
				sb.WriteByte('\\')
			case '"':
				sb.WriteByte('"')
			case 'u':
				if l.peek() == '{' {
					l.advance() // consume '{'
					var hexDigits strings.Builder
					closed := false
					for l.offset < len(l.src) {
						ch := l.advance()
						if ch == '}' {
							closed = true
							break
						}
						hexDigits.WriteRune(ch)
					}
					if closed && hexDigits.Len() > 0 {
						if cp, err := parseHexRune(hexDigits.String()); err == nil {
							sb.WriteRune(cp)
							continue
						}
					}
					sb.WriteString(`\u{` + hexDigits.String() + `}`)
				} else {
					sb.WriteString(`\u`)
				}
			default:
				sb.WriteRune('\\')
				sb.WriteRune(esc)
			}
			continue
		}
		sb.WriteRune(r)
	}
	span := Span{Start: start, End: l.pos()}
	if !terminated {
		l.Diagnostic = append(l.Diagnostic, Diagnostic{
			Severity: SeverityError,
			Code:     "E0002",
			Message:  "Unterminated string literal",
			Span:     span,
		})
	}
	return Token{Kind: TokenString, Literal: sb.String(), Span: span}
}

func (l *Lexer) readNumber(start Position) Token {
	startOff := l.offset
	isFloat := false

	// Hex, binary, octal prefixes
	if l.src[l.offset] == '0' && l.offset+1 < len(l.src) {
		p := l.src[l.offset+1]
		if p == 'x' || p == 'X' || p == 'b' || p == 'B' || p == 'o' || p == 'O' {
			l.advance()
			l.advance()
			for l.offset < len(l.src) {
				r := l.peek()
				if unicode.IsDigit(r) || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') || r == '_' {
					l.advance()
				} else {
					break
				}
			}
			return Token{Kind: TokenInt, Literal: l.src[startOff:l.offset], Span: Span{Start: start, End: l.pos()}}
		}
	}

	for l.offset < len(l.src) {
		r := l.peek()
		if (r >= '0' && r <= '9') || r == '_' {
			l.advance()
		} else {
			break
		}
	}

	if l.offset < len(l.src) && l.peek() == '.' {
		next := l.peekAt(1)
		if next >= '0' && next <= '9' {
			isFloat = true
			l.advance() // '.'
			for l.offset < len(l.src) {
				r := l.peek()
				if (r >= '0' && r <= '9') || r == '_' {
					l.advance()
				} else {
					break
				}
			}
		}
	}

	// Scientific exponent
	if l.offset < len(l.src) && (l.peek() == 'e' || l.peek() == 'E') {
		isFloat = true
		l.advance()
		if l.offset < len(l.src) && (l.peek() == '+' || l.peek() == '-') {
			l.advance()
		}
		for l.offset < len(l.src) {
			r := l.peek()
			if (r >= '0' && r <= '9') || r == '_' {
				l.advance()
			} else {
				break
			}
		}
	}

	kind := TokenInt
	if isFloat {
		kind = TokenFloat
	}
	return Token{Kind: kind, Literal: l.src[startOff:l.offset], Span: Span{Start: start, End: l.pos()}}
}

func (l *Lexer) readIdentifier(start Position) Token {
	startOff := l.offset
	first := l.advance()
	for l.offset < len(l.src) {
		r := l.peek()
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			l.advance()
		} else {
			break
		}
	}
	lit := l.src[startOff:l.offset]
	span := Span{Start: start, End: l.pos()}

	if first == '_' {
		return Token{Kind: TokenDiscard, Literal: lit, Span: span}
	}
	if unicode.IsUpper(first) {
		return Token{Kind: TokenTypeIdent, Literal: lit, Span: span}
	}
	if kw, ok := keywords[lit]; ok {
		return Token{Kind: kw, Literal: lit, Span: span}
	}
	return Token{Kind: TokenIdent, Literal: lit, Span: span}
}

func parseHexRune(hexStr string) (rune, error) {
	v, err := strconv.ParseUint(strings.ReplaceAll(hexStr, "_", ""), 16, 32)
	if err != nil || v > unicode.MaxRune {
		return 0, strconv.ErrSyntax
	}
	return rune(v), nil
}
