package gleam

import (
	"fmt"
	"strconv"
	"strings"
)

// Parser parses a stream of Gleam tokens into a Module AST with error recovery.
type Parser struct {
	file        string
	modName     string
	tokens      []Token
	pos         int
	Diagnostics []Diagnostic
}

// ParseModule tokenizes and parses a Gleam source buffer into a Module AST.
func ParseModule(modName, file, src string) (*Module, []Diagnostic) {
	tokens, lexDiags := Tokenize(src, true)
	p := &Parser{
		file:        file,
		modName:     modName,
		tokens:      tokens,
		Diagnostics: lexDiags,
	}
	for i := range p.Diagnostics {
		p.Diagnostics[i].File = file
	}
	mod := p.parseModule()
	return mod, p.Diagnostics
}

func (p *Parser) cur() Token {
	if p.pos >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.pos]
}

// peekNonComment looks ahead skipping regular // comments (and optionally doc comments).
func (p *Parser) skipRegularComments() {
	for p.pos < len(p.tokens) && p.tokens[p.pos].Kind == TokenComment {
		p.pos++
	}
}

func (p *Parser) skipAllComments() {
	for p.pos < len(p.tokens) {
		k := p.tokens[p.pos].Kind
		if k == TokenComment || k == TokenDocComment || k == TokenModComment {
			p.pos++
		} else {
			break
		}
	}
}

func (p *Parser) peekNextNonComment(offset int) Token {
	idx := p.pos
	seen := 0
	for idx < len(p.tokens) {
		k := p.tokens[idx].Kind
		if k != TokenComment && k != TokenDocComment && k != TokenModComment {
			if seen == offset {
				return p.tokens[idx]
			}
			seen++
		}
		idx++
	}
	return p.tokens[len(p.tokens)-1]
}

func (p *Parser) next() Token {
	p.skipAllComments()
	tok := p.cur()
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

func (p *Parser) curClean() Token {
	p.skipAllComments()
	return p.cur()
}

func (p *Parser) match(kinds ...TokenKind) bool {
	tok := p.curClean()
	for _, k := range kinds {
		if tok.Kind == k {
			p.pos++
			return true
		}
	}
	return false
}

func (p *Parser) expect(kind TokenKind, context string) (Token, bool) {
	tok := p.curClean()
	if tok.Kind == kind {
		p.pos++
		return tok, true
	}
	p.addError("E0100", fmt.Sprintf("Expected '%s' %s, found '%s'", kind, context, tok.Literal), tok.Span)
	return tok, false
}

func (p *Parser) addError(code, msg string, span Span) {
	p.Diagnostics = append(p.Diagnostics, Diagnostic{
		File:     p.file,
		Severity: SeverityError,
		Code:     code,
		Message:  msg,
		Span:     span,
	})
}

type pendingAttrs struct {
	docs       []string
	externals  []ExternalAttr
	deprecated string
	targetGate string
}

func (p *Parser) parseModule() *Module {
	mod := &Module{
		Name: p.modName,
		File: p.file,
	}

	var attrs pendingAttrs

	for {
		p.skipRegularComments()
		tok := p.cur()
		if tok.Kind == TokenEOF {
			break
		}
		if tok.Kind == TokenModComment {
			mod.ModDocs = append(mod.ModDocs, strings.TrimSpace(strings.TrimPrefix(tok.Literal, "////")))
			p.pos++
			continue
		}
		if tok.Kind == TokenDocComment {
			attrs.docs = append(attrs.docs, strings.TrimSpace(strings.TrimPrefix(tok.Literal, "///")))
			p.pos++
			continue
		}
		if tok.Kind == TokenAt {
			p.parseAttribute(&attrs)
			continue
		}

		isPub := false
		startSpan := tok.Span
		if tok.Kind == TokenPub {
			isPub = true
			p.pos++
			tok = p.curClean()
		}

		switch tok.Kind {
		case TokenImport:
			imp := p.parseImport(attrs)
			if imp != nil {
				mod.Imports = append(mod.Imports, imp)
			}
			attrs = pendingAttrs{}
		case TokenOpaque:
			p.pos++
			if p.curClean().Kind == TokenType {
				td := p.parseTypeDecl(isPub, true, startSpan, attrs)
				if td != nil {
					mod.Types = append(mod.Types, td)
				}
			} else {
				p.addError("E0101", "Expected 'type' after 'opaque'", p.cur().Span)
			}
			attrs = pendingAttrs{}
		case TokenType:
			td := p.parseTypeDecl(isPub, false, startSpan, attrs)
			if td != nil {
				mod.Types = append(mod.Types, td)
			}
			attrs = pendingAttrs{}
		case TokenConst:
			cd := p.parseConstDecl(isPub, startSpan, attrs)
			if cd != nil {
				mod.Consts = append(mod.Consts, cd)
			}
			attrs = pendingAttrs{}
		case TokenFn:
			fd := p.parseFnDecl(isPub, startSpan, attrs)
			if fd != nil {
				mod.Functions = append(mod.Functions, fd)
			}
			attrs = pendingAttrs{}
		default:
			p.addError("E0102", fmt.Sprintf("Unexpected top-level token '%s'", tok.Literal), tok.Span)
			p.pos++
			p.synchronizeTopLevel()
			attrs = pendingAttrs{}
		}
	}

	return mod
}

func (p *Parser) synchronizeTopLevel() {
	braceDepth := 0
	for p.pos < len(p.tokens) {
		k := p.tokens[p.pos].Kind
		if k == TokenEOF {
			return
		}
		if k == TokenLBrace {
			braceDepth++
			p.pos++
			continue
		}
		if k == TokenRBrace {
			if braceDepth > 0 {
				braceDepth--
			}
			p.pos++
			if braceDepth == 0 {
				return
			}
			continue
		}
		if braceDepth == 0 {
			switch k {
			case TokenModComment, TokenDocComment, TokenAt, TokenPub, TokenImport, TokenOpaque, TokenType, TokenConst, TokenFn:
				return
			}
		}
		p.pos++
	}
}

func (p *Parser) prevNonCommentKind(beforeIdx int) TokenKind {
	for i := beforeIdx - 1; i >= 0; i-- {
		k := p.tokens[i].Kind
		if k != TokenComment && k != TokenDocComment && k != TokenModComment {
			return k
		}
	}
	return TokenIllegal
}

func (p *Parser) parseAttribute(attrs *pendingAttrs) {
	atTok := p.next() // '@'
	nameTok := p.curClean()
	if nameTok.Kind != TokenIdent {
		p.addError("E0103", "Expected attribute name after '@'", atTok.Span)
		return
	}
	p.pos++
	switch nameTok.Literal {
	case "external":
		if _, ok := p.expect(TokenLParen, "after @external"); !ok {
			return
		}
		targetTok := p.next()
		target := NormalizeTarget(targetTok.Literal)
		if targetTok.Literal != "erlang" && targetTok.Literal != "javascript" {
			p.addError("E0104", fmt.Sprintf("Unknown @external target '%s' (expected 'erlang' or 'javascript')", targetTok.Literal), targetTok.Span)
		}
		p.match(TokenComma)
		modTok, _ := p.expect(TokenString, "for @external module")
		p.match(TokenComma)
		fnTok, _ := p.expect(TokenString, "for @external function")
		p.match(TokenComma) // allow trailing comma in multiline @external(...)
		endTok, _ := p.expect(TokenRParen, "closing @external")
		attrs.externals = append(attrs.externals, ExternalAttr{
			Target:   target,
			Module:   modTok.Literal,
			Function: fnTok.Literal,
			Span:     Span{Start: atTok.Span.Start, End: endTok.Span.End},
		})
	case "deprecated":
		if p.match(TokenLParen) {
			msgTok := p.curClean()
			if msgTok.Kind == TokenString {
				attrs.deprecated = msgTok.Literal
				p.pos++
			}
			p.match(TokenComma)
			p.match(TokenRParen)
		} else {
			attrs.deprecated = "Deprecated"
		}
	case "target":
		if p.match(TokenLParen) {
			tTok := p.curClean()
			if tTok.Kind == TokenIdent {
				attrs.targetGate = string(NormalizeTarget(tTok.Literal))
				p.pos++
			}
			p.match(TokenComma)
			p.match(TokenRParen)
		}
	default:
		// Skip optional attribute arguments (...) (e.g. @internal, future Gleam attributes)
		if p.match(TokenLParen) {
			depth := 1
			for depth > 0 && p.curClean().Kind != TokenEOF {
				t := p.next()
				if t.Kind == TokenLParen {
					depth++
				} else if t.Kind == TokenRParen {
					depth--
				}
			}
		}
	}
}

func (p *Parser) parseImport(attrs pendingAttrs) *Import {
	start := p.next().Span.Start // 'import'
	var parts []string
	var endPos Position

	for {
		seg := p.curClean()
		if seg.Kind != TokenIdent {
			p.addError("E0105", "Expected module name segment in import", seg.Span)
			break
		}
		p.pos++
		parts = append(parts, seg.Literal)
		endPos = seg.Span.End
		if p.curClean().Kind == TokenSlash {
			p.pos++
			continue
		}
		break
	}

	if len(parts) == 0 {
		return nil
	}
	imp := &Import{
		ModulePath: strings.Join(parts, "/"),
		Alias:      parts[len(parts)-1],
		TargetGate: attrs.targetGate,
	}

	// Optional unqualified imports: .{type Option, Some, None}
	if p.curClean().Kind == TokenDot {
		p.pos++
		if p.match(TokenLBrace) {
			for p.curClean().Kind != TokenRBrace && p.curClean().Kind != TokenEOF {
				isType := p.match(TokenType)
				tok := p.curClean()
				if tok.Kind == TokenIdent || tok.Kind == TokenTypeIdent {
					p.pos++
					item := ImportItem{
						IsType: isType,
						Name:   tok.Literal,
						Span:   tok.Span,
					}
					if p.match(TokenAs) {
						al := p.next()
						item.Alias = al.Literal
						item.Span.End = al.Span.End
					}
					imp.Unqual = append(imp.Unqual, item)
				} else {
					break
				}
				if !p.match(TokenComma) {
					break
				}
			}
			if rTok, ok := p.expect(TokenRBrace, "after unqualified imports"); ok {
				endPos = rTok.Span.End
			}
		}
	}

	if p.match(TokenAs) {
		al := p.curClean()
		if al.Kind == TokenIdent || al.Kind == TokenDiscard {
			p.pos++
			imp.Alias = al.Literal
			endPos = al.Span.End
		}
	}

	imp.Span = Span{Start: start, End: endPos}
	return imp
}

func (p *Parser) parseTypeDecl(isPub, isOpaque bool, startSpan Span, attrs pendingAttrs) *TypeDecl {
	p.next() // 'type'
	nameTok, ok := p.expect(TokenTypeIdent, "for type name")
	if !ok {
		return nil
	}
	td := &TypeDecl{
		Name:       nameTok.Literal,
		NameSpan:   nameTok.Span,
		Public:     isPub,
		Opaque:     isOpaque,
		Externals:  attrs.externals,
		TargetGate: attrs.targetGate,
		Deprecated: attrs.deprecated,
		Docs:       strings.Join(attrs.docs, "\n"),
	}
	endPos := nameTok.Span.End

	// Optional type parameters: (a, b)
	if p.match(TokenLParen) {
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			tp := p.curClean()
			if tp.Kind == TokenIdent || tp.Kind == TokenDiscard {
				td.TypeParams = append(td.TypeParams, tp.Literal)
				p.pos++
			} else {
				break
			}
			if !p.match(TokenComma) {
				break
			}
		}
		if r, ok := p.expect(TokenRParen, "closing type parameters"); ok {
			endPos = r.Span.End
		}
	}

	// Type alias: `pub type UserId = Int`
	if p.match(TokenEq) {
		td.Alias = p.parseTypeExpr()
		if td.Alias != nil {
			endPos = td.Alias.Span.End
		}
		td.Span = Span{Start: startSpan.Start, End: endPos}
		return td
	}

	// Custom ADT body `{ Variant1(...) Variant2 }` (optional for external types)
	if p.curClean().Kind == TokenLBrace {
		p.pos++
		for {
			p.skipRegularComments()
			var vDocs []string
			for {
				if p.cur().Kind == TokenDocComment {
					vDocs = append(vDocs, strings.TrimSpace(strings.TrimPrefix(p.cur().Literal, "///")))
					p.pos++
					p.skipRegularComments()
					continue
				}
				if p.curClean().Kind == TokenAt {
					var vAttrs pendingAttrs
					p.parseAttribute(&vAttrs)
					p.skipRegularComments()
					continue
				}
				break
			}
			tok := p.curClean()
			if tok.Kind == TokenRBrace || tok.Kind == TokenEOF {
				break
			}
			if tok.Kind != TokenTypeIdent {
				p.addError("E0106", fmt.Sprintf("Expected constructor name (UpperCamelCase), found '%s'", tok.Literal), tok.Span)
				p.pos++
				continue
			}
			p.pos++
			v := Variant{
				Name: tok.Literal,
				Docs: strings.Join(vDocs, "\n"),
				Span: tok.Span,
			}
			if p.match(TokenLParen) {
				for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
					fStart := p.curClean().Span.Start
					label := ""
					if p.curClean().Kind == TokenIdent && p.peekNextNonComment(1).Kind == TokenColon {
						label = p.curClean().Literal
						p.pos++
						p.expect(TokenColon, "after field label")
					}
					ft := p.parseTypeExpr()
					if ft != nil {
						v.Fields = append(v.Fields, VariantField{
							Label: label,
							Type:  ft,
							Span:  Span{Start: fStart, End: ft.Span.End},
						})
					}
					if !p.match(TokenComma) {
						break
					}
				}
				if rp, ok := p.expect(TokenRParen, "closing constructor fields"); ok {
					v.Span.End = rp.Span.End
				}
			}
			td.Variants = append(td.Variants, v)
		}
		if rb, ok := p.expect(TokenRBrace, "closing type definition"); ok {
			endPos = rb.Span.End
		}
	}

	td.Span = Span{Start: startSpan.Start, End: endPos}
	return td
}

func (p *Parser) parseConstDecl(isPub bool, startSpan Span, attrs pendingAttrs) *ConstDecl {
	p.next() // 'const'
	nameTok, ok := p.expect(TokenIdent, "for constant name")
	if !ok {
		return nil
	}
	var typ *TypeExpr
	if p.match(TokenColon) {
		typ = p.parseTypeExpr()
	}
	p.expect(TokenEq, "in const declaration")
	val := p.parseExpr(0)
	endPos := nameTok.Span.End
	if val != nil {
		endPos = val.GetSpan().End
	}
	return &ConstDecl{
		Name:       nameTok.Literal,
		NameSpan:   nameTok.Span,
		Public:     isPub,
		Type:       typ,
		Value:      val,
		TargetGate: attrs.targetGate,
		Deprecated: attrs.deprecated,
		Docs:       strings.Join(attrs.docs, "\n"),
		Span:       Span{Start: startSpan.Start, End: endPos},
	}
}

func (p *Parser) parseFnDecl(isPub bool, startSpan Span, attrs pendingAttrs) *FnDecl {
	p.next() // 'fn'
	nameTok, ok := p.expect(TokenIdent, "for function name")
	if !ok {
		return nil
	}
	params, endParen := p.parseParams(false)
	var retType *TypeExpr
	endPos := endParen
	if p.match(TokenArrow) {
		retType = p.parseTypeExpr()
		if retType != nil {
			endPos = retType.Span.End
		}
	}
	var body *BlockExpr
	if p.curClean().Kind == TokenLBrace {
		body = p.parseBlock()
		endPos = body.Span.End
	}
	return &FnDecl{
		Name:       nameTok.Literal,
		NameSpan:   nameTok.Span,
		Public:     isPub,
		Params:     params,
		ReturnType: retType,
		Body:       body,
		Externals:  attrs.externals,
		TargetGate: attrs.targetGate,
		Deprecated: attrs.deprecated,
		Docs:       strings.Join(attrs.docs, "\n"),
		Span:       Span{Start: startSpan.Start, End: endPos},
	}
}

func (p *Parser) parseParams(isAnon bool) ([]Param, Position) {
	lp, ok := p.expect(TokenLParen, "opening parameter list")
	if !ok {
		return nil, lp.Span.End
	}
	var params []Param
	for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
		first := p.curClean()
		if first.Kind != TokenIdent && first.Kind != TokenDiscard {
			p.addError("E0107", fmt.Sprintf("Expected parameter name, found '%s'", first.Literal), first.Span)
			p.pos++
			break
		}
		p.pos++
		label := ""
		nameTok := first
		// Labeled parameter: `fn greet(to name: String)` or `fn greet(to _name: String)`
		next := p.curClean()
		if !isAnon && first.Kind == TokenIdent && (next.Kind == TokenIdent || next.Kind == TokenDiscard) {
			label = first.Literal
			nameTok = next
			p.pos++
		}
		var typ *TypeExpr
		endPos := nameTok.Span.End
		if p.match(TokenColon) {
			typ = p.parseTypeExpr()
			if typ != nil {
				endPos = typ.Span.End
			}
		}
		params = append(params, Param{
			Label:    label,
			Name:     nameTok.Literal,
			NameSpan: nameTok.Span,
			Discard:  nameTok.Kind == TokenDiscard,
			Type:     typ,
			Span:     Span{Start: first.Span.Start, End: endPos},
		})
		if !p.match(TokenComma) {
			break
		}
	}
	rp, _ := p.expect(TokenRParen, "closing parameter list")
	return params, rp.Span.End
}

func (p *Parser) parseTypeExpr() *TypeExpr {
	tok := p.curClean()
	switch tok.Kind {
	case TokenHash:
		// Tuple type: #(Int, String)
		p.pos++
		p.expect(TokenLParen, "for tuple type")
		var elems []*TypeExpr
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			te := p.parseTypeExpr()
			if te != nil {
				elems = append(elems, te)
			}
			if !p.match(TokenComma) {
				break
			}
		}
		rp, _ := p.expect(TokenRParen, "closing tuple type")
		return &TypeExpr{Kind: "tuple", Args: elems, Span: Span{Start: tok.Span.Start, End: rp.Span.End}}

	case TokenFn:
		// Function type: fn(Int, Int) -> Int
		p.pos++
		p.expect(TokenLParen, "for fn type")
		var params []*TypeExpr
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			te := p.parseTypeExpr()
			if te != nil {
				params = append(params, te)
			}
			if !p.match(TokenComma) {
				break
			}
		}
		p.expect(TokenRParen, "closing fn type parameters")
		p.expect(TokenArrow, "in fn type")
		ret := p.parseTypeExpr()
		endPos := tok.Span.End
		if ret != nil {
			endPos = ret.Span.End
		}
		return &TypeExpr{Kind: "fn", Params: params, ReturnType: ret, Span: Span{Start: tok.Span.Start, End: endPos}}

	case TokenTypeIdent:
		p.pos++
		return p.finishNamedType("", tok.Literal, tok.Span)

	case TokenIdent:
		p.pos++
		// Could be `option.Option(a)` or generic type variable `a`
		if p.match(TokenDot) {
			tName, ok := p.expect(TokenTypeIdent, "after module qualifier in type")
			if !ok {
				return &TypeExpr{Kind: "var", Name: tok.Literal, Span: tok.Span}
			}
			return p.finishNamedType(tok.Literal, tName.Literal, Span{Start: tok.Span.Start, End: tName.Span.End})
		}
		return &TypeExpr{Kind: "var", Name: tok.Literal, Span: tok.Span}

	case TokenDiscard:
		p.pos++
		return &TypeExpr{Kind: "hole", Name: tok.Literal, Span: tok.Span}
	}

	p.addError("E0108", fmt.Sprintf("Expected type annotation, found '%s'", tok.Literal), tok.Span)
	return &TypeExpr{Kind: "hole", Name: "_", Span: tok.Span}
}

func (p *Parser) finishNamedType(modName, typeName string, startSpan Span) *TypeExpr {
	endPos := startSpan.End
	var args []*TypeExpr
	if p.match(TokenLParen) {
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			te := p.parseTypeExpr()
			if te != nil {
				args = append(args, te)
			}
			if !p.match(TokenComma) {
				break
			}
		}
		if rp, ok := p.expect(TokenRParen, "closing generic type arguments"); ok {
			endPos = rp.Span.End
		}
	}
	return &TypeExpr{
		Kind:   "named",
		Module: modName,
		Name:   typeName,
		Args:   args,
		Span:   Span{Start: startSpan.Start, End: endPos},
	}
}

func (p *Parser) parseBlock() *BlockExpr {
	lb, _ := p.expect(TokenLBrace, "opening block")
	var stmts []Expr
	for p.curClean().Kind != TokenRBrace && p.curClean().Kind != TokenEOF {
		stmt := p.parseStmt()
		if stmt != nil {
			stmts = append(stmts, stmt)
		} else {
			p.pos++
		}
	}
	rb, _ := p.expect(TokenRBrace, "closing block")
	return &BlockExpr{
		Stmts: stmts,
		Span:  Span{Start: lb.Span.Start, End: rb.Span.End},
	}
}

func (p *Parser) parseStmt() Expr {
	tok := p.curClean()
	switch tok.Kind {
	case TokenLet:
		p.pos++
		isAssert := p.match(TokenAssert)
		pat := p.parsePattern()
		var typ *TypeExpr
		if p.match(TokenColon) {
			typ = p.parseTypeExpr()
		}
		p.expect(TokenEq, "in let binding")
		val := p.parseExpr(0)
		endPos := pat.Span.End
		if val != nil {
			endPos = val.GetSpan().End
		}
		var msg Expr
		if isAssert && p.match(TokenAs) {
			msg = p.parseExpr(0)
			if msg != nil {
				endPos = msg.GetSpan().End
			}
		}
		return &LetExpr{
			Assert:  isAssert,
			Pattern: pat,
			Type:    typ,
			Value:   val,
			Message: msg,
			Span:    Span{Start: tok.Span.Start, End: endPos},
		}

	case TokenUse:
		p.pos++
		var pats []Pattern
		if p.curClean().Kind != TokenLArrow {
			for p.curClean().Kind != TokenLArrow && p.curClean().Kind != TokenEOF {
				pats = append(pats, p.parsePattern())
				if !p.match(TokenComma) {
					break
				}
			}
		}
		p.expect(TokenLArrow, "in use expression")
		call := p.parseExpr(0)
		endPos := tok.Span.End
		if call != nil {
			endPos = call.GetSpan().End
		}
		return &UseExpr{
			Patterns: pats,
			Call:     call,
			Span:     Span{Start: tok.Span.Start, End: endPos},
		}

	case TokenAssert:
		// Gleam 1.11+ `assert expr` and `assert expr as "message"`
		p.pos++
		val := p.parseExpr(0)
		endPos := tok.Span.End
		if val != nil {
			endPos = val.GetSpan().End
		}
		var msg Expr
		if p.match(TokenAs) {
			msg = p.parseExpr(0)
			if msg != nil {
				endPos = msg.GetSpan().End
			}
		}
		return &LetExpr{
			Assert:          true,
			ShorthandAssert: true,
			Pattern:         Pattern{Kind: "bool", BoolVal: true, Literal: "True", Span: tok.Span},
			Value:           val,
			Message:         msg,
			Span:            Span{Start: tok.Span.Start, End: endPos},
		}
	}

	return p.parseExpr(0)
}

func opPrecedence(k TokenKind) int {
	switch k {
	case TokenPipe:
		return 1
	case TokenOrOr:
		return 2
	case TokenAndAnd:
		return 3
	case TokenEqEq, TokenNotEq:
		return 4
	case TokenLt, TokenLtEq, TokenGt, TokenGtEq, TokenLtDot, TokenLtEqDot, TokenGtDot, TokenGtEqDot:
		return 5
	case TokenLtGt:
		return 6
	case TokenPlus, TokenMinus, TokenPlusDot, TokenMinusDot:
		return 7
	case TokenStar, TokenSlash, TokenPercent, TokenStarDot, TokenSlashDot, TokenPercentDot:
		return 8
	default:
		return 0
	}
}

func (p *Parser) parseExpr(minPrec int) Expr {
	left := p.parseUnary()
	if left == nil {
		return nil
	}

	for {
		tok := p.curClean()
		prec := opPrecedence(tok.Kind)
		if prec == 0 || prec <= minPrec {
			break
		}
		p.pos++
		right := p.parseExpr(prec)
		if right == nil {
			break
		}
		span := Span{Start: left.GetSpan().Start, End: right.GetSpan().End}
		if tok.Kind == TokenPipe {
			left = &PipeExpr{Left: left, Right: right, Span: span}
		} else {
			left = &BinaryExpr{Op: tok.Literal, Left: left, Right: right, Span: span}
		}
	}

	return left
}

func (p *Parser) parseUnary() Expr {
	tok := p.curClean()
	switch tok.Kind {
	case TokenBang, TokenMinus, TokenMinusDot:
		p.pos++
		operand := p.parseUnary()
		if operand == nil {
			return nil
		}
		return &UnaryExpr{
			Op:   tok.Literal,
			Expr: operand,
			Span: Span{Start: tok.Span.Start, End: operand.GetSpan().End},
		}
	case TokenEcho:
		prevKind := p.prevNonCommentKind(p.pos)
		p.pos++
		endPos := tok.Span.End
		// Pipeline target: `x |> echo` or `x |> echo as "tag"`
		if prevKind == TokenPipe {
			var msg Expr
			if p.match(TokenAs) {
				msg = p.parseExpr(1)
				if msg != nil {
					endPos = msg.GetSpan().End
				}
			}
			return &EchoExpr{
				Value:   nil,
				Message: msg,
				Span:    Span{Start: tok.Span.Start, End: endPos},
			}
		}
		// Prefix expression: `echo expr` or `echo expr as "tag"`
		var operand Expr
		switch p.curClean().Kind {
		case TokenEOF, TokenRBrace, TokenRParen, TokenRBracket, TokenComma, TokenPipe, TokenAs:
			// No explicit operand (incomplete or standalone)
		default:
			operand = p.parseExpr(1)
			if operand != nil {
				endPos = operand.GetSpan().End
			}
		}
		var msg Expr
		if p.match(TokenAs) {
			msg = p.parseExpr(1)
			if msg != nil {
				endPos = msg.GetSpan().End
			}
		}
		return &EchoExpr{
			Value:   operand,
			Message: msg,
			Span:    Span{Start: tok.Span.Start, End: endPos},
		}
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() Expr {
	expr := p.parsePrimary()
	if expr == nil {
		return nil
	}

	for {
		tok := p.curClean()
		if tok.Kind == TokenDot {
			p.pos++
			fieldTok := p.curClean()
			switch fieldTok.Kind {
			case TokenIdent:
				p.pos++
				expr = &FieldAccessExpr{
					Target:    expr,
					Field:     fieldTok.Literal,
					FieldSpan: fieldTok.Span,
					Span:      Span{Start: expr.GetSpan().Start, End: fieldTok.Span.End},
				}
			case TokenTypeIdent:
				p.pos++
				// Check record update `mod.User(..u, name: "a")`
				if p.curClean().Kind == TokenLParen && p.peekNextNonComment(1).Kind == TokenDotDot {
					if v, ok := expr.(*VarExpr); ok {
						expr = p.parseRecordUpdate(v.Name, fieldTok.Literal, expr.GetSpan().Start)
						continue
					}
				}
				expr = &FieldAccessExpr{
					Target:        expr,
					Field:         fieldTok.Literal,
					IsConstructor: true,
					FieldSpan:     fieldTok.Span,
					Span:          Span{Start: expr.GetSpan().Start, End: fieldTok.Span.End},
				}
			case TokenInt:
				p.pos++
				idx, _ := strconv.Atoi(strings.ReplaceAll(fieldTok.Literal, "_", ""))
				expr = &FieldAccessExpr{
					Target:       expr,
					Field:        fieldTok.Literal,
					IsTupleIndex: true,
					TupleIndex:   idx,
					FieldSpan:    fieldTok.Span,
					Span:         Span{Start: expr.GetSpan().Start, End: fieldTok.Span.End},
				}
			default:
				p.addError("E0109", "Expected field name, constructor, or tuple index after '.'", fieldTok.Span)
			}
			continue
		}

		// Function or constructor call (only if '(' is on same line as callee end)
		if tok.Kind == TokenLParen && tok.Span.Start.Line == expr.GetSpan().End.Line {
			p.pos++
			var args []CallArg
			hasCapture := false
			for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
				aStart := p.curClean().Span.Start
				label := ""
				if p.curClean().Kind == TokenIdent && p.peekNextNonComment(1).Kind == TokenColon {
					label = p.curClean().Literal
					p.pos++
					p.expect(TokenColon, "after argument label")
					// Gleam 1.4+ label shorthand: `User(name:, age:)`
					if p.curClean().Kind == TokenComma || p.curClean().Kind == TokenRParen {
						val := &VarExpr{Name: label, Span: Span{Start: aStart, End: p.tokens[p.pos-1].Span.End}}
						args = append(args, CallArg{Label: label, Value: val, Span: val.Span})
						if !p.match(TokenComma) {
							break
						}
						continue
					}
				}
				val := p.parseExpr(0)
				if val != nil {
					isCap := false
					if _, ok := val.(*DiscardExpr); ok {
						isCap = true
						hasCapture = true
					}
					args = append(args, CallArg{
						Label:   label,
						Value:   val,
						Capture: isCap,
						Span:    Span{Start: aStart, End: val.GetSpan().End},
					})
				}
				if !p.match(TokenComma) {
					break
				}
			}
			rp, _ := p.expect(TokenRParen, "closing call arguments")
			expr = &CallExpr{
				Callee:     expr,
				Args:       args,
				HasCapture: hasCapture,
				Span:       Span{Start: expr.GetSpan().Start, End: rp.Span.End},
			}
			continue
		}

		break
	}

	return expr
}

func (p *Parser) parseRecordUpdate(modName, ctorName string, startPos Position) Expr {
	p.expect(TokenLParen, "for record update")
	p.expect(TokenDotDot, "for record update spread")
	spread := p.parseExpr(0)
	var fields []RecordUpdateField
	if p.match(TokenComma) {
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			lblTok, ok := p.expect(TokenIdent, "for record update field label")
			if !ok {
				break
			}
			p.expect(TokenColon, "after record update field label")
			var val Expr
			if p.curClean().Kind == TokenComma || p.curClean().Kind == TokenRParen {
				val = &VarExpr{Name: lblTok.Literal, Span: lblTok.Span}
			} else {
				val = p.parseExpr(0)
			}
			endPos := lblTok.Span.End
			if val != nil {
				endPos = val.GetSpan().End
			}
			fields = append(fields, RecordUpdateField{
				Label: lblTok.Literal,
				Value: val,
				Span:  Span{Start: lblTok.Span.Start, End: endPos},
			})
			if !p.match(TokenComma) {
				break
			}
		}
	}
	rp, _ := p.expect(TokenRParen, "closing record update")
	return &RecordUpdateExpr{
		Module:      modName,
		Constructor: ctorName,
		Spread:      spread,
		Fields:      fields,
		Span:        Span{Start: startPos, End: rp.Span.End},
	}
}

func (p *Parser) parsePrimary() Expr {
	tok := p.curClean()
	switch tok.Kind {
	case TokenInt:
		p.pos++
		val, _ := parseGleamInt(tok.Literal)
		return &IntLit{Raw: tok.Literal, Value: val, Span: tok.Span}

	case TokenFloat:
		p.pos++
		clean := strings.ReplaceAll(tok.Literal, "_", "")
		val, _ := strconv.ParseFloat(clean, 64)
		return &FloatLit{Raw: tok.Literal, Value: val, Span: tok.Span}

	case TokenString:
		p.pos++
		return &StringLit{Value: tok.Literal, Span: tok.Span}

	case TokenIdent:
		p.pos++
		return &VarExpr{Name: tok.Literal, Span: tok.Span}

	case TokenDiscard:
		p.pos++
		return &DiscardExpr{Name: tok.Literal, Span: tok.Span}

	case TokenTypeIdent:
		p.pos++
		if tok.Literal == "True" {
			return &BoolLit{Value: true, Span: tok.Span}
		}
		if tok.Literal == "False" {
			return &BoolLit{Value: false, Span: tok.Span}
		}
		if tok.Literal == "Nil" {
			return &NilLit{Span: tok.Span}
		}
		// Record update: `User(..user, name: "Lucy")`
		if p.curClean().Kind == TokenLParen && p.peekNextNonComment(1).Kind == TokenDotDot {
			return p.parseRecordUpdate("", tok.Literal, tok.Span.Start)
		}
		return &VarExpr{Name: tok.Literal, IsConstructor: true, Span: tok.Span}

	case TokenLParen:
		p.pos++
		inner := p.parseExpr(0)
		p.expect(TokenRParen, "closing parenthesized expression")
		return inner

	case TokenLBrace:
		return p.parseBlock()

	case TokenHash:
		p.pos++
		p.expect(TokenLParen, "after '#' for tuple")
		var elems []Expr
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			e := p.parseExpr(0)
			if e != nil {
				elems = append(elems, e)
			}
			if !p.match(TokenComma) {
				break
			}
		}
		rp, _ := p.expect(TokenRParen, "closing tuple")
		return &TupleExpr{Elements: elems, Span: Span{Start: tok.Span.Start, End: rp.Span.End}}

	case TokenLBracket:
		p.pos++
		var elems []Expr
		var tail Expr
		for p.curClean().Kind != TokenRBracket && p.curClean().Kind != TokenEOF {
			if p.match(TokenDotDot) {
				tail = p.parseExpr(0)
				p.match(TokenComma)
				break
			}
			e := p.parseExpr(0)
			if e != nil {
				elems = append(elems, e)
			}
			if !p.match(TokenComma) {
				break
			}
		}
		rb, _ := p.expect(TokenRBracket, "closing list")
		return &ListExpr{Elements: elems, Tail: tail, Span: Span{Start: tok.Span.Start, End: rb.Span.End}}

	case TokenLtLt:
		p.pos++
		var segs []BitArraySegment
		for p.curClean().Kind != TokenGtGt && p.curClean().Kind != TokenEOF {
			segStart := p.curClean().Span.Start
			e := p.parseExpr(0)
			opts := p.parseBitArrayOptions()
			if e != nil {
				segEnd := e.GetSpan().End
				if len(opts) > 0 {
					segEnd = opts[len(opts)-1].Span.End
				}
				segs = append(segs, BitArraySegment{
					Value:   e,
					Options: opts,
					Span:    Span{Start: segStart, End: segEnd},
				})
			}
			if !p.match(TokenComma) {
				break
			}
		}
		gg, _ := p.expect(TokenGtGt, "closing bit array")
		return &BitArrayExpr{Segments: segs, Span: Span{Start: tok.Span.Start, End: gg.Span.End}}

	case TokenFn:
		p.pos++
		params, _ := p.parseParams(true)
		var ret *TypeExpr
		if p.match(TokenArrow) {
			ret = p.parseTypeExpr()
		}
		body := p.parseBlock()
		return &FnLitExpr{
			Params:     params,
			ReturnType: ret,
			Body:       body,
			Span:       Span{Start: tok.Span.Start, End: body.Span.End},
		}

	case TokenCase:
		return p.parseCase()

	case TokenTodo:
		p.pos++
		var msg Expr
		endPos := tok.Span.End
		if p.match(TokenAs) {
			msg = p.parseExpr(0)
			if msg != nil {
				endPos = msg.GetSpan().End
			}
		}
		return &TodoExpr{Message: msg, Span: Span{Start: tok.Span.Start, End: endPos}}

	case TokenPanic:
		p.pos++
		var msg Expr
		endPos := tok.Span.End
		if p.match(TokenAs) {
			msg = p.parseExpr(0)
			if msg != nil {
				endPos = msg.GetSpan().End
			}
		}
		return &PanicExpr{Message: msg, Span: Span{Start: tok.Span.Start, End: endPos}}
	}

	p.addError("E0110", fmt.Sprintf("Unexpected token '%s' in expression", tok.Literal), tok.Span)
	return nil
}

func (p *Parser) parseCase() Expr {
	start := p.next().Span.Start // 'case'
	var subjects []Expr
	for p.curClean().Kind != TokenLBrace && p.curClean().Kind != TokenEOF {
		s := p.parseExpr(0)
		if s != nil {
			subjects = append(subjects, s)
		}
		if !p.match(TokenComma) {
			break
		}
	}
	p.expect(TokenLBrace, "opening case clauses")
	var clauses []CaseClause
	for p.curClean().Kind != TokenRBrace && p.curClean().Kind != TokenEOF {
		cStart := p.curClean().Span.Start
		var altPats [][]Pattern
		for {
			var tuplePats []Pattern
			for {
				tuplePats = append(tuplePats, p.parsePattern())
				if !p.match(TokenComma) {
					break
				}
			}
			altPats = append(altPats, tuplePats)
			if !p.match(TokenBar) {
				break
			}
		}
		var guard Expr
		if p.match(TokenIf) {
			guard = p.parseExpr(0)
		}
		p.expect(TokenArrow, "after case pattern")
		body := p.parseExpr(0)
		endPos := cStart
		if body != nil {
			endPos = body.GetSpan().End
		}
		clauses = append(clauses, CaseClause{
			Patterns: altPats,
			Guard:    guard,
			Body:     body,
			Span:     Span{Start: cStart, End: endPos},
		})
	}
	rb, _ := p.expect(TokenRBrace, "closing case expression")
	return &CaseExpr{
		Subjects: subjects,
		Clauses:  clauses,
		Span:     Span{Start: start, End: rb.Span.End},
	}
}

func (p *Parser) parseBitArrayOptions() []BitArrayOption {
	if !p.match(TokenColon) {
		return nil
	}
	var opts []BitArrayOption
	for {
		tok := p.curClean()
		if tok.Kind == TokenInt {
			p.pos++
			opts = append(opts, BitArrayOption{Name: tok.Literal, Span: tok.Span})
		} else if tok.Kind == TokenIdent {
			p.pos++
			opt := BitArrayOption{Name: tok.Literal, Span: tok.Span}
			if p.match(TokenLParen) {
				arg := p.parseExpr(0)
				rp, _ := p.expect(TokenRParen, "closing bit array option argument")
				opt.Arg = arg
				opt.Span.End = rp.Span.End
			}
			opts = append(opts, opt)
		} else {
			break
		}
		if !p.match(TokenMinus) {
			break
		}
	}
	return opts
}

func (p *Parser) parsePattern() Pattern {
	pat := p.parsePatternAtom()
	// Optional alias before `<>` (e.g. `"prefix" as p <> rest`)
	if p.match(TokenAs) {
		al, ok := p.expect(TokenIdent, "after 'as' in pattern")
		if ok {
			pat.Alias = al.Literal
			pat.Span.End = al.Span.End
		}
	}
	// String prefix concatenation pattern: `"prefix:" <> rest`, `"p" as a <> rest`, `const_p <> rest`, `mod.const_p <> rest`
	if (pat.Kind == "string" || pat.Kind == "var" || pat.Kind == "const_ref") && p.match(TokenLtGt) {
		rest := p.parsePattern()
		concatPat := Pattern{
			Kind:        "concat",
			PrefixAlias: pat.Alias,
			Tail:        &rest,
			Span:        Span{Start: pat.Span.Start, End: rest.Span.End},
		}
		if pat.Kind == "string" {
			concatPat.Prefix = pat.Literal
		} else {
			concatPat.PrefixModule = pat.Module
			concatPat.PrefixVar = pat.Name
		}
		pat = concatPat
	}
	// Pattern alias: `pat as alias`
	if p.match(TokenAs) {
		al, ok := p.expect(TokenIdent, "after 'as' in pattern")
		if ok {
			pat.Alias = al.Literal
			pat.Span.End = al.Span.End
		}
	}
	return pat
}

func (p *Parser) parsePatternAtom() Pattern {
	tok := p.curClean()
	switch tok.Kind {
	case TokenDiscard:
		p.pos++
		return Pattern{Kind: "wildcard", Name: tok.Literal, Span: tok.Span}

	case TokenIdent:
		p.pos++
		// Qualified constructor pattern `option.Some(x)` or qualified constant prefix `mod.prefix <> rest`
		if p.match(TokenDot) {
			nextTok := p.curClean()
			if nextTok.Kind == TokenIdent {
				p.pos++
				return Pattern{
					Kind:   "const_ref",
					Module: tok.Literal,
					Name:   nextTok.Literal,
					Span:   Span{Start: tok.Span.Start, End: nextTok.Span.End},
				}
			}
			ctor, ok := p.expect(TokenTypeIdent, "after module in constructor pattern")
			if !ok {
				return Pattern{Kind: "var", Name: tok.Literal, Span: tok.Span}
			}
			return p.finishConstructorPattern(tok.Literal, ctor.Literal, Span{Start: tok.Span.Start, End: ctor.Span.End})
		}
		return Pattern{Kind: "var", Name: tok.Literal, Span: tok.Span}

	case TokenTypeIdent:
		p.pos++
		if tok.Literal == "True" {
			return Pattern{Kind: "bool", BoolVal: true, Literal: "True", Span: tok.Span}
		}
		if tok.Literal == "False" {
			return Pattern{Kind: "bool", BoolVal: false, Literal: "False", Span: tok.Span}
		}
		if tok.Literal == "Nil" {
			return Pattern{Kind: "nil", Literal: "Nil", Span: tok.Span}
		}
		return p.finishConstructorPattern("", tok.Literal, tok.Span)

	case TokenInt:
		p.pos++
		val, _ := parseGleamInt(tok.Literal)
		return Pattern{Kind: "int", Literal: tok.Literal, IntVal: val, Span: tok.Span}

	case TokenMinus, TokenMinusDot:
		p.pos++
		numTok := p.curClean()
		if numTok.Kind == TokenInt {
			p.pos++
			val, _ := parseGleamInt(numTok.Literal)
			return Pattern{Kind: "int", Literal: "-" + numTok.Literal, IntVal: -val, Span: Span{Start: tok.Span.Start, End: numTok.Span.End}}
		}
		if numTok.Kind == TokenFloat {
			p.pos++
			val, _ := strconv.ParseFloat(strings.ReplaceAll(numTok.Literal, "_", ""), 64)
			return Pattern{Kind: "float", Literal: "-" + numTok.Literal, FloatVal: -val, Span: Span{Start: tok.Span.Start, End: numTok.Span.End}}
		}

	case TokenFloat:
		p.pos++
		val, _ := strconv.ParseFloat(strings.ReplaceAll(tok.Literal, "_", ""), 64)
		return Pattern{Kind: "float", Literal: tok.Literal, FloatVal: val, Span: tok.Span}

	case TokenString:
		p.pos++
		return Pattern{Kind: "string", Literal: tok.Literal, Span: tok.Span}

	case TokenLtLt:
		p.pos++
		var segs []BitArrayPatternSegment
		for p.curClean().Kind != TokenGtGt && p.curClean().Kind != TokenEOF {
			segStart := p.curClean().Span.Start
			sp := p.parsePattern()
			opts := p.parseBitArrayOptions()
			segEnd := sp.Span.End
			if len(opts) > 0 {
				segEnd = opts[len(opts)-1].Span.End
			}
			segs = append(segs, BitArrayPatternSegment{
				Pattern: sp,
				Options: opts,
				Span:    Span{Start: segStart, End: segEnd},
			})
			if !p.match(TokenComma) {
				break
			}
		}
		gg, _ := p.expect(TokenGtGt, "closing bit array pattern")
		return Pattern{
			Kind:        "bit_array",
			BitSegments: segs,
			Span:        Span{Start: tok.Span.Start, End: gg.Span.End},
		}

	case TokenHash:
		p.pos++
		p.expect(TokenLParen, "for tuple pattern")
		var elems []Pattern
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			elems = append(elems, p.parsePattern())
			if !p.match(TokenComma) {
				break
			}
		}
		rp, _ := p.expect(TokenRParen, "closing tuple pattern")
		return Pattern{Kind: "tuple", Elements: elems, Span: Span{Start: tok.Span.Start, End: rp.Span.End}}

	case TokenLBracket:
		p.pos++
		var elems []Pattern
		var tail *Pattern
		for p.curClean().Kind != TokenRBracket && p.curClean().Kind != TokenEOF {
			if p.match(TokenDotDot) {
				if p.curClean().Kind == TokenRBracket || p.curClean().Kind == TokenComma {
					w := Pattern{Kind: "wildcard", Name: "_", Span: tok.Span}
					tail = &w
				} else {
					tp := p.parsePattern()
					tail = &tp
				}
				p.match(TokenComma)
				break
			}
			elems = append(elems, p.parsePattern())
			if !p.match(TokenComma) {
				break
			}
		}
		rb, _ := p.expect(TokenRBracket, "closing list pattern")
		return Pattern{Kind: "list", Elements: elems, Tail: tail, Span: Span{Start: tok.Span.Start, End: rb.Span.End}}
	}

	p.addError("E0111", fmt.Sprintf("Expected pattern, found '%s'", tok.Literal), tok.Span)
	p.pos++
	return Pattern{Kind: "wildcard", Name: "_", Span: tok.Span}
}

func (p *Parser) finishConstructorPattern(modName, ctorName string, startSpan Span) Pattern {
	pat := Pattern{
		Kind:   "constructor",
		Module: modName,
		Name:   ctorName,
		Span:   startSpan,
	}
	if p.match(TokenLParen) {
		for p.curClean().Kind != TokenRParen && p.curClean().Kind != TokenEOF {
			if p.match(TokenDotDot) {
				pat.HasSpread = true
				p.match(TokenComma)
				break
			}
			fStart := p.curClean().Span.Start
			label := ""
			if p.curClean().Kind == TokenIdent && p.peekNextNonComment(1).Kind == TokenColon {
				label = p.curClean().Literal
				p.pos++
				p.expect(TokenColon, "after field label in pattern")
				// Shorthand `User(name:, ..)` -> binds variable `name`
				if p.curClean().Kind == TokenComma || p.curClean().Kind == TokenRParen {
					vp := Pattern{Kind: "var", Name: label, Span: Span{Start: fStart, End: p.tokens[p.pos-1].Span.End}}
					pat.Fields = append(pat.Fields, PatternField{Label: label, Pattern: vp, Span: vp.Span})
					if !p.match(TokenComma) {
						break
					}
					continue
				}
			}
			fp := p.parsePattern()
			pat.Fields = append(pat.Fields, PatternField{
				Label:   label,
				Pattern: fp,
				Span:    Span{Start: fStart, End: fp.Span.End},
			})
			if !p.match(TokenComma) {
				break
			}
		}
		if rp, ok := p.expect(TokenRParen, "closing constructor pattern"); ok {
			pat.Span.End = rp.Span.End
		}
	}
	return pat
}

func parseGleamInt(raw string) (int64, error) {
	clean := strings.ReplaceAll(raw, "_", "")
	if strings.HasPrefix(clean, "0x") || strings.HasPrefix(clean, "0X") {
		return strconv.ParseInt(clean[2:], 16, 64)
	}
	if strings.HasPrefix(clean, "0b") || strings.HasPrefix(clean, "0B") {
		return strconv.ParseInt(clean[2:], 2, 64)
	}
	if strings.HasPrefix(clean, "0o") || strings.HasPrefix(clean, "0O") {
		return strconv.ParseInt(clean[2:], 8, 64)
	}
	return strconv.ParseInt(clean, 10, 64)
}
