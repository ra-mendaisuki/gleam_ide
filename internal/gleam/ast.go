package gleam

// Severity represents diagnostic severity levels matching LSP conventions.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
	SeverityHint    Severity = "hint"
)

// QuickFix describes an automated source edit suggestion for a diagnostic.
type QuickFix struct {
	Title       string `json:"title"`
	Span        Span   `json:"span"`
	Replacement string `json:"replacement"`
	SwitchMode  string `json:"switchMode,omitempty"`
}

// Diagnostic represents a compiler, type-checker, or target compatibility diagnostic.
type Diagnostic struct {
	File       string     `json:"file,omitempty"`
	Severity   Severity   `json:"severity"`
	Code       string     `json:"code"`
	Message    string     `json:"message"`
	Hint       string     `json:"hint,omitempty"`
	Target     string     `json:"target,omitempty"`
	Span       Span       `json:"span"`
	QuickFixes []QuickFix `json:"quickFixes,omitempty"`
}

// ExternalAttr represents @external(erlang|javascript, "module", "function").
type ExternalAttr struct {
	Target   TargetMode `json:"target"`
	Module   string     `json:"module"`
	Function string     `json:"function"`
	Span     Span       `json:"span"`
}

// Module is the root AST node for a .gleam file.
type Module struct {
	Name       string       `json:"name"`
	File       string       `json:"file"`
	ModDocs    []string     `json:"modDocs,omitempty"`
	Imports    []*Import    `json:"imports"`
	Types      []*TypeDecl  `json:"types"`
	Consts     []*ConstDecl `json:"consts"`
	Functions  []*FnDecl    `json:"functions"`
}

// ImportItem represents an unqualified imported value or type: .{type Option, Some, None}.
type ImportItem struct {
	IsType bool   `json:"isType"`
	Name   string `json:"name"`
	Alias  string `json:"alias,omitempty"`
	Span   Span   `json:"span"`
}

// Import represents `import gleam/io` or `import gleam/list as l`.
type Import struct {
	ModulePath string       `json:"modulePath"`
	Alias      string       `json:"alias"`
	Unqual     []ImportItem `json:"unqual,omitempty"`
	TargetGate string       `json:"targetGate,omitempty"` // @target(erlang|javascript)
	Span       Span         `json:"span"`
	Used       bool         `json:"-"`
}

// TypeExpr represents a Gleam type annotation.
type TypeExpr struct {
	Kind       string      `json:"kind"` // "named", "tuple", "fn", "var", "hole"
	Module     string      `json:"module,omitempty"`
	Name       string      `json:"name,omitempty"`
	Args       []*TypeExpr `json:"args,omitempty"`
	Params     []*TypeExpr `json:"params,omitempty"`
	ReturnType *TypeExpr   `json:"returnType,omitempty"`
	Span       Span        `json:"span"`
}

// VariantField is a field in an ADT constructor: `User(name: String, age: Int)`.
type VariantField struct {
	Label string    `json:"label,omitempty"`
	Type  *TypeExpr `json:"type"`
	Span  Span      `json:"span"`
}

// Variant is a single constructor of a custom Gleam type.
type Variant struct {
	Name   string         `json:"name"`
	Fields []VariantField `json:"fields"`
	Docs   string         `json:"docs,omitempty"`
	Span   Span           `json:"span"`
}

// TypeDecl represents `pub type ...` or `pub opaque type ...` or type alias `pub type Id = Int`.
type TypeDecl struct {
	Name       string         `json:"name"`
	NameSpan   Span           `json:"nameSpan"`
	Public     bool           `json:"public"`
	Opaque     bool           `json:"opaque"`
	TypeParams []string       `json:"typeParams,omitempty"`
	Alias      *TypeExpr      `json:"alias,omitempty"`
	Variants   []Variant      `json:"variants,omitempty"`
	Externals  []ExternalAttr `json:"externals,omitempty"`
	TargetGate string         `json:"targetGate,omitempty"`
	Deprecated string         `json:"deprecated,omitempty"`
	Docs       string         `json:"docs,omitempty"`
	Span       Span           `json:"span"`
}

// ConstDecl represents `pub const answer: Int = 42`.
type ConstDecl struct {
	Name       string    `json:"name"`
	NameSpan   Span      `json:"nameSpan"`
	Public     bool      `json:"public"`
	Type       *TypeExpr `json:"type,omitempty"`
	Value      Expr      `json:"value"`
	TargetGate string    `json:"targetGate,omitempty"`
	Deprecated string    `json:"deprecated,omitempty"`
	Docs       string    `json:"docs,omitempty"`
	Span       Span      `json:"span"`
}

// Param represents a function parameter: `fn greet(to name: String)`.
type Param struct {
	Label    string    `json:"label,omitempty"`
	Name     string    `json:"name"`
	NameSpan Span      `json:"nameSpan"`
	Discard  bool      `json:"discard,omitempty"`
	Type     *TypeExpr `json:"type,omitempty"`
	Span     Span      `json:"span"`
}

// FnDecl represents a top-level function declaration.
type FnDecl struct {
	Name       string         `json:"name"`
	NameSpan   Span           `json:"nameSpan"`
	Public     bool           `json:"public"`
	Params     []Param        `json:"params"`
	ReturnType *TypeExpr      `json:"returnType,omitempty"`
	Body       *BlockExpr     `json:"body,omitempty"` // nil if @external-only
	Externals  []ExternalAttr `json:"externals,omitempty"`
	TargetGate string         `json:"targetGate,omitempty"`
	Deprecated string         `json:"deprecated,omitempty"`
	Docs       string         `json:"docs,omitempty"`
	Span       Span           `json:"span"`
}

// Expr is implemented by all Gleam expression AST nodes.
type Expr interface {
	exprNode()
	GetSpan() Span
}

type BlockExpr struct {
	Stmts []Expr `json:"stmts"`
	Span  Span   `json:"span"`
}

func (*BlockExpr) exprNode()          {}
func (e *BlockExpr) GetSpan() Span    { return e.Span }

type LetExpr struct {
	Assert          bool      `json:"assert"`
	ShorthandAssert bool      `json:"shorthandAssert,omitempty"`
	Pattern         Pattern   `json:"pattern"`
	Type            *TypeExpr `json:"type,omitempty"`
	Value           Expr      `json:"value"`
	Message         Expr      `json:"message,omitempty"`
	Span            Span      `json:"span"`
}

func (*LetExpr) exprNode()       {}
func (e *LetExpr) GetSpan() Span { return e.Span }

type UseExpr struct {
	Patterns []Pattern `json:"patterns"`
	Call     Expr      `json:"call"`
	Span     Span      `json:"span"`
}

func (*UseExpr) exprNode()       {}
func (e *UseExpr) GetSpan() Span { return e.Span }

type IntLit struct {
	Raw   string `json:"raw"`
	Value int64  `json:"value"`
	Span  Span   `json:"span"`
}

func (*IntLit) exprNode()       {}
func (e *IntLit) GetSpan() Span { return e.Span }

type FloatLit struct {
	Raw   string  `json:"raw"`
	Value float64 `json:"value"`
	Span  Span    `json:"span"`
}

func (*FloatLit) exprNode()       {}
func (e *FloatLit) GetSpan() Span { return e.Span }

type StringLit struct {
	Value string `json:"value"`
	Span  Span   `json:"span"`
}

func (*StringLit) exprNode()       {}
func (e *StringLit) GetSpan() Span { return e.Span }

type BoolLit struct {
	Value bool `json:"value"`
	Span  Span `json:"span"`
}

func (*BoolLit) exprNode()       {}
func (e *BoolLit) GetSpan() Span { return e.Span }

type NilLit struct {
	Span Span `json:"span"`
}

func (*NilLit) exprNode()       {}
func (e *NilLit) GetSpan() Span { return e.Span }

type VarExpr struct {
	Name          string `json:"name"`
	IsConstructor bool   `json:"isConstructor"`
	Span          Span   `json:"span"`
}

func (*VarExpr) exprNode()       {}
func (e *VarExpr) GetSpan() Span { return e.Span }

type DiscardExpr struct {
	Name string `json:"name"` // "_" (used in function captures!)
	Span Span   `json:"span"`
}

func (*DiscardExpr) exprNode()       {}
func (e *DiscardExpr) GetSpan() Span { return e.Span }

type UnaryExpr struct {
	Op   string `json:"op"` // "-" or "-." or "!"
	Expr Expr   `json:"expr"`
	Span Span   `json:"span"`
}

func (*UnaryExpr) exprNode()       {}
func (e *UnaryExpr) GetSpan() Span { return e.Span }

type BinaryExpr struct {
	Op    string `json:"op"`
	Left  Expr   `json:"left"`
	Right Expr   `json:"right"`
	Span  Span   `json:"span"`
}

func (*BinaryExpr) exprNode()       {}
func (e *BinaryExpr) GetSpan() Span { return e.Span }

type PipeExpr struct {
	Left  Expr `json:"left"`
	Right Expr `json:"right"`
	Span  Span `json:"span"`
}

func (*PipeExpr) exprNode()       {}
func (e *PipeExpr) GetSpan() Span { return e.Span }

type CallArg struct {
	Label   string `json:"label,omitempty"`
	Value   Expr   `json:"value"`
	Capture bool   `json:"capture,omitempty"`
	Span    Span   `json:"span"`
}

type CallExpr struct {
	Callee     Expr      `json:"callee"`
	Args       []CallArg `json:"args"`
	HasCapture bool      `json:"hasCapture,omitempty"`
	Span       Span      `json:"span"`
}

func (*CallExpr) exprNode()       {}
func (e *CallExpr) GetSpan() Span { return e.Span }

type FieldAccessExpr struct {
	Target        Expr   `json:"target"`
	Field         string `json:"field"`
	IsTupleIndex  bool   `json:"isTupleIndex,omitempty"`
	TupleIndex    int    `json:"tupleIndex,omitempty"`
	IsConstructor bool   `json:"isConstructor,omitempty"`
	FieldSpan     Span   `json:"fieldSpan"`
	Span          Span   `json:"span"`
}

func (*FieldAccessExpr) exprNode()       {}
func (e *FieldAccessExpr) GetSpan() Span { return e.Span }

type RecordUpdateField struct {
	Label string `json:"label"`
	Value Expr   `json:"value"`
	Span  Span   `json:"span"`
}

type RecordUpdateExpr struct {
	Module      string              `json:"module,omitempty"`
	Constructor string              `json:"constructor"`
	Spread      Expr                `json:"spread"`
	Fields      []RecordUpdateField `json:"fields"`
	Span        Span                `json:"span"`
}

func (*RecordUpdateExpr) exprNode()       {}
func (e *RecordUpdateExpr) GetSpan() Span { return e.Span }

type FnLitExpr struct {
	Params     []Param   `json:"params"`
	ReturnType *TypeExpr `json:"returnType,omitempty"`
	Body       *BlockExpr `json:"body"`
	Span       Span      `json:"span"`
}

func (*FnLitExpr) exprNode()       {}
func (e *FnLitExpr) GetSpan() Span { return e.Span }

type TupleExpr struct {
	Elements []Expr `json:"elements"`
	Span     Span   `json:"span"`
}

func (*TupleExpr) exprNode()       {}
func (e *TupleExpr) GetSpan() Span { return e.Span }

type ListExpr struct {
	Elements []Expr `json:"elements"`
	Tail     Expr   `json:"tail,omitempty"` // [a, b, ..rest]
	Span     Span   `json:"span"`
}

func (*ListExpr) exprNode()       {}
func (e *ListExpr) GetSpan() Span { return e.Span }

type BitArrayOption struct {
	Name string `json:"name"`          // e.g. "utf8", "bytes", "bits", "int", "unsigned", "big", "size", "unit", or size literal "8"
	Arg  Expr   `json:"arg,omitempty"` // non-nil for size(expr) or unit(n)
	Span Span   `json:"span"`
}

type BitArraySegment struct {
	Value   Expr             `json:"value"`
	Options []BitArrayOption `json:"options,omitempty"`
	Span    Span             `json:"span"`
}

type BitArrayExpr struct {
	Segments []BitArraySegment `json:"segments"`
	Span     Span              `json:"span"`
}

func (*BitArrayExpr) exprNode()       {}
func (e *BitArrayExpr) GetSpan() Span { return e.Span }

type CaseClause struct {
	Patterns [][]Pattern `json:"patterns"` // outer: alternatives `|`, inner: multi-subject `,`
	Guard    Expr        `json:"guard,omitempty"`
	Body     Expr        `json:"body"`
	Span     Span        `json:"span"`
}

type CaseExpr struct {
	Subjects []Expr       `json:"subjects"`
	Clauses  []CaseClause `json:"clauses"`
	Span     Span         `json:"span"`
}

func (*CaseExpr) exprNode()       {}
func (e *CaseExpr) GetSpan() Span { return e.Span }

type TodoExpr struct {
	Message Expr `json:"message,omitempty"`
	Span    Span `json:"span"`
}

func (*TodoExpr) exprNode()       {}
func (e *TodoExpr) GetSpan() Span { return e.Span }

type PanicExpr struct {
	Message Expr `json:"message,omitempty"`
	Span    Span `json:"span"`
}

func (*PanicExpr) exprNode()       {}
func (e *PanicExpr) GetSpan() Span { return e.Span }

type EchoExpr struct {
	Value   Expr `json:"value,omitempty"`
	Message Expr `json:"message,omitempty"`
	Span    Span `json:"span"`
}

func (*EchoExpr) exprNode()       {}
func (e *EchoExpr) GetSpan() Span { return e.Span }

type BitArrayPatternSegment struct {
	Pattern Pattern          `json:"pattern"`
	Options []BitArrayOption `json:"options,omitempty"`
	Span    Span             `json:"span"`
}

// Pattern represents a Gleam pattern in `let` or `case`.
type Pattern struct {
	Kind         string                   `json:"kind"` // "wildcard", "var", "int", "float", "string", "bool", "nil", "tuple", "list", "constructor", "concat", "bit_array", "const_ref"
	Name         string                   `json:"name,omitempty"`
	Module       string                   `json:"module,omitempty"`
	Literal      string                   `json:"literal,omitempty"`
	IntVal       int64                    `json:"intVal,omitempty"`
	FloatVal     float64                  `json:"floatVal,omitempty"`
	BoolVal      bool                     `json:"boolVal,omitempty"`
	Elements     []Pattern                `json:"elements,omitempty"`
	Tail         *Pattern                 `json:"tail,omitempty"`
	Fields       []PatternField           `json:"fields,omitempty"`
	HasSpread    bool                     `json:"hasSpread,omitempty"`
	Prefix       string                   `json:"prefix,omitempty"`       // "prefix" <> rest
	PrefixVar    string                   `json:"prefixVar,omitempty"`    // prefix_const <> rest
	PrefixModule string                   `json:"prefixModule,omitempty"` // mod.prefix_const <> rest
	PrefixAlias  string                   `json:"prefixAlias,omitempty"`  // "prefix" as p <> rest
	BitSegments  []BitArrayPatternSegment `json:"bitSegments,omitempty"`  // <<a:8, rest:bytes>>
	Alias        string                   `json:"alias,omitempty"`        // pat as alias
	Span         Span                     `json:"span"`
}

type PatternField struct {
	Label   string  `json:"label,omitempty"`
	Pattern Pattern `json:"pattern"`
	Span    Span    `json:"span"`
}

func hasBitOpt(opts []BitArrayOption, names ...string) bool {
	for _, opt := range opts {
		for _, want := range names {
			if opt.Name == want {
				return true
			}
		}
	}
	return false
}
