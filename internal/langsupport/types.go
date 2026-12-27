package langsupport

import (
	"gleam-ide/internal/gleam"
)

// SymbolItem describes a top-level declaration in a JavaScript or Erlang source file
// for the Outline panel, Breadcrumbs, and Visual Structure Map.
type SymbolItem struct {
	Name      string     `json:"name"`
	Kind      string     `json:"kind"`      // "function", "export", "class", "const", "import", "module", "attribute", "record", "macro", "type"
	Signature string     `json:"signature"` // e.g. "export async function fetchData(url)" or "runtime_info/0"
	Arity     int        `json:"arity,omitempty"`
	Exported  bool       `json:"exported"`
	Async     bool       `json:"async,omitempty"`
	Clauses   int        `json:"clauses,omitempty"`
	Doc       string     `json:"doc,omitempty"`
	FFILinks  []string   `json:"ffiLinks,omitempty"` // Gleam functions referencing this symbol via @external
	Line      int        `json:"line"`
	EndLine   int        `json:"endLine"`
	Span      gleam.Span `json:"span"`
}

// FFILink describes a Gleam @external(...) binding pointing to a JS or Erlang function.
type FFILink struct {
	GleamFile     string `json:"gleamFile"`
	GleamModule   string `json:"gleamModule"`
	GleamFunction string `json:"gleamFunction"`
	Arity         int    `json:"arity"`
	TargetFunc    string `json:"targetFunc"`
	Line          int    `json:"line"`
	FoundInTarget bool   `json:"foundInTarget"`
}

// FileAnalysis holds comprehensive syntax validation, lint diagnostics, outline symbols,
// module summary, and Gleam FFI cross-links for a JavaScript or Erlang file.
type FileAnalysis struct {
	Language     string             `json:"language"`   // "javascript" | "typescript" | "erlang"
	ModuleKind   string             `json:"moduleKind"` // e.g. "ES Module", "CommonJS", "TypeScript", "Erlang Module", "OTP gen_server", "Erlang Header"
	ModuleName   string             `json:"moduleName"`
	ValidSyntax  bool               `json:"validSyntax"`
	Engine       string             `json:"engine"` // e.g. "Built-in + Node.js V8" or "Built-in + Erlang/OTP erlc"
	ErrorCount   int                `json:"errorCount"`
	WarningCount int                `json:"warningCount"`
	ExportsCount int                `json:"exportsCount"`
	FuncsCount   int                `json:"funcsCount"`
	Imports      []string           `json:"imports"`
	Behaviours   []string           `json:"behaviours,omitempty"`
	Symbols      []SymbolItem       `json:"symbols"`
	FFILinks     []FFILink          `json:"ffiLinks"`
	Diagnostics  []gleam.Diagnostic `json:"diagnostics"`
}

func makeSpan(line1, col1, line2, col2 int) gleam.Span {
	if line1 < 1 {
		line1 = 1
	}
	if col1 < 1 {
		col1 = 1
	}
	if line2 < line1 {
		line2 = line1
	}
	if line2 == line1 && col2 <= col1 {
		col2 = col1 + 1
	}
	return gleam.Span{
		Start: gleam.Position{Line: line1, Column: col1},
		End:   gleam.Position{Line: line2, Column: col2},
	}
}
