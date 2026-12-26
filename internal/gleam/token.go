package gleam

import "fmt"

// TokenKind represents the lexical category of a Gleam token.
type TokenKind string

const (
	TokenEOF        TokenKind = "EOF"
	TokenIllegal    TokenKind = "ILLEGAL"
	TokenComment    TokenKind = "COMMENT"     // // ...
	TokenDocComment TokenKind = "DOC_COMMENT" // /// ...
	TokenModComment TokenKind = "MOD_COMMENT" // //// ...

	// Identifiers & Literals
	TokenIdent      TokenKind = "IDENT"       // lower_snake_case
	TokenDiscard    TokenKind = "DISCARD"     // _name or _
	TokenTypeIdent  TokenKind = "TYPE_IDENT"  // UpperCamelCase
	TokenInt        TokenKind = "INT"         // 42, 1_000, 0xFF, 0b101
	TokenFloat      TokenKind = "FLOAT"       // 3.14, 1.0e5
	TokenString     TokenKind = "STRING"      // "hello"

	// Keywords
	TokenAs       TokenKind = "as"
	TokenAssert   TokenKind = "assert"
	TokenAuto     TokenKind = "auto"
	TokenCase     TokenKind = "case"
	TokenConst    TokenKind = "const"
	TokenDelegate TokenKind = "delegate"
	TokenDerive   TokenKind = "derive"
	TokenEcho     TokenKind = "echo"
	TokenElse     TokenKind = "else"
	TokenFn       TokenKind = "fn"
	TokenIf       TokenKind = "if"
	TokenImplement TokenKind = "implement"
	TokenImport   TokenKind = "import"
	TokenLet      TokenKind = "let"
	TokenMacro    TokenKind = "macro"
	TokenOpaque   TokenKind = "opaque"
	TokenPanic    TokenKind = "panic"
	TokenPub      TokenKind = "pub"
	TokenTest     TokenKind = "test"
	TokenTodo     TokenKind = "todo"
	TokenType     TokenKind = "type"
	TokenUse      TokenKind = "use"

	// Operators & Punctuation
	TokenAt         TokenKind = "@"   // @external, @deprecated, @target
	TokenHash       TokenKind = "#"   // #(1, 2)
	TokenLParen     TokenKind = "("
	TokenRParen     TokenKind = ")"
	TokenLBrace     TokenKind = "{"
	TokenRBrace     TokenKind = "}"
	TokenLBracket   TokenKind = "["
	TokenRBracket   TokenKind = "]"
	TokenLtLt       TokenKind = "<<"
	TokenGtGt       TokenKind = ">>"
	TokenComma      TokenKind = ","
	TokenDot        TokenKind = "."
	TokenDotDot     TokenKind = ".."
	TokenColon      TokenKind = ":"
	TokenArrow      TokenKind = "->"
	TokenLArrow     TokenKind = "<-"
	TokenPipe       TokenKind = "|>"
	TokenBar        TokenKind = "|"
	TokenEq         TokenKind = "="
	TokenEqEq       TokenKind = "=="
	TokenNotEq      TokenKind = "!="
	TokenBang       TokenKind = "!"
	TokenAndAnd     TokenKind = "&&"
	TokenOrOr       TokenKind = "||"
	TokenLtGt       TokenKind = "<>"  // String concat
	TokenPlus       TokenKind = "+"
	TokenPlusDot    TokenKind = "+."
	TokenMinus      TokenKind = "-"
	TokenMinusDot   TokenKind = "-."
	TokenStar       TokenKind = "*"
	TokenStarDot    TokenKind = "*."
	TokenSlash      TokenKind = "/"
	TokenSlashDot   TokenKind = "/."
	TokenPercent    TokenKind = "%"
	TokenPercentDot TokenKind = "%."
	TokenLt         TokenKind = "<"
	TokenLtDot      TokenKind = "<."
	TokenLtEq       TokenKind = "<="
	TokenLtEqDot    TokenKind = "<=."
	TokenGt         TokenKind = ">"
	TokenGtDot      TokenKind = ">."
	TokenGtEq       TokenKind = ">="
	TokenGtEqDot    TokenKind = ">=."
)

var keywords = map[string]TokenKind{
	"as":        TokenAs,
	"assert":    TokenAssert,
	"auto":      TokenAuto,
	"case":      TokenCase,
	"const":     TokenConst,
	"delegate":  TokenDelegate,
	"derive":    TokenDerive,
	"echo":      TokenEcho,
	"else":      TokenElse,
	"fn":        TokenFn,
	"if":        TokenIf,
	"implement": TokenImplement,
	"import":    TokenImport,
	"let":       TokenLet,
	"macro":     TokenMacro,
	"opaque":    TokenOpaque,
	"panic":     TokenPanic,
	"pub":       TokenPub,
	"test":      TokenTest,
	"todo":      TokenTodo,
	"type":      TokenType,
	"use":       TokenUse,
}

// Position tracks 1-based line and column offsets plus 0-based byte offset.
type Position struct {
	Line   int `json:"line"`
	Column int `json:"column"`
	Offset int `json:"offset"`
}

// Span represents a range in a Gleam source file.
type Span struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

func (s Span) String() string {
	return fmt.Sprintf("%d:%d-%d:%d", s.Start.Line, s.Start.Column, s.End.Line, s.End.Column)
}

// Token is a single lexical token produced by Lexer.
type Token struct {
	Kind    TokenKind `json:"kind"`
	Literal string    `json:"literal"`
	Span    Span      `json:"span"`
}

// TargetMode represents the compilation and execution target for Gleam.
type TargetMode string

const (
	TargetBeam       TargetMode = "erlang"
	TargetJavaScript TargetMode = "javascript"
)

func NormalizeTarget(raw string) TargetMode {
	switch raw {
	case "javascript", "js", "JavaScript", "JS":
		return TargetJavaScript
	default:
		return TargetBeam
	}
}
