package gleam

import (
	"fmt"
	"sort"
	"strings"
)

// FormatSource formats Gleam source code into canonical 2-space Gleam style.
// It uses the full Module AST so single-line blocks, case expressions, pipelines,
// imports, and operators are always formatted cleanly while preserving all
// module comments (////), doc comments (///), and standalone // comments.
func FormatSource(src string) (string, error) {
	normalizedSrc := strings.ReplaceAll(src, "\r\n", "\n")
	mod, diags := ParseModule("format", "format.gleam", normalizedSrc)
	for _, d := range diags {
		if d.Severity == SeverityError {
			return fallbackIndentFormat(normalizedSrc), fmt.Errorf("%s (line %d)", d.Message, d.Span.Start.Line)
		}
	}

	tokens, _ := Tokenize(normalizedSrc, true)
	var lineComments []Token
	for _, tok := range tokens {
		if tok.Kind == TokenComment {
			lineComments = append(lineComments, tok)
		}
	}

	cc := &commentCursor{comments: lineComments}
	return formatASTWithComments(mod, cc), nil
}

type commentCursor struct {
	comments []Token
	idx      int
}

func (cc *commentCursor) flushBefore(line int, sb *strings.Builder, indent string) {
	for cc.idx < len(cc.comments) && cc.comments[cc.idx].Span.Start.Line <= line {
		txt := strings.TrimSpace(cc.comments[cc.idx].Literal)
		sb.WriteString(indent + txt + "\n")
		cc.idx++
	}
}

func (cc *commentCursor) flushRemaining(sb *strings.Builder, indent string) {
	for cc.idx < len(cc.comments) {
		txt := strings.TrimSpace(cc.comments[cc.idx].Literal)
		sb.WriteString(indent + txt + "\n")
		cc.idx++
	}
}

func fallbackIndentFormat(src string) string {
	rawLines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out []string
	indent := 0
	blankRun := 0

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			blankRun++
			if blankRun <= 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blankRun = 0

		leadingCloses := countLeadingClosers(trimmed)
		effectiveIndent := indent - leadingCloses
		if effectiveIndent < 0 {
			effectiveIndent = 0
		}

		extra := 0
		if strings.HasPrefix(trimmed, "|>") && len(out) > 0 && !strings.HasPrefix(strings.TrimSpace(out[len(out)-1]), "|>") {
			extra = 1
		}

		prefix := strings.Repeat("  ", effectiveIndent+extra)
		out = append(out, prefix+trimmed)

		indent += netDelimiterDelta(trimmed)
		if indent < 0 {
			indent = 0
		}
	}

	return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
}

func countLeadingClosers(s string) int {
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '}' || s[i] == ')' || s[i] == ']' {
			count++
		} else {
			break
		}
	}
	return count
}

func netDelimiterDelta(line string) int {
	inStr := false
	delta := 0
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inStr {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '/' && i+1 < len(line) && line[i+1] == '/' {
			break
		}
		if c == '"' {
			inStr = true
			continue
		}
		switch c {
		case '{', '(', '[':
			delta++
		case '}', ')', ']':
			delta--
		}
	}
	return delta
}

type topDeclItem struct {
	line int
	kind string
	td   *TypeDecl
	cd   *ConstDecl
	fd   *FnDecl
}

func formatASTWithComments(mod *Module, cc *commentCursor) string {
	var sb strings.Builder
	for _, md := range mod.ModDocs {
		sb.WriteString("//// " + md + "\n")
	}
	if len(mod.ModDocs) > 0 {
		sb.WriteByte('\n')
	}

	if len(mod.Imports) > 0 {
		maxImpLine := 0
		for _, imp := range mod.Imports {
			if imp.Span.End.Line > maxImpLine {
				maxImpLine = imp.Span.End.Line
			}
		}
		cc.flushBefore(maxImpLine, &sb, "")

		imps := make([]*Import, len(mod.Imports))
		copy(imps, mod.Imports)
		sort.Slice(imps, func(i, j int) bool { return imps[i].ModulePath < imps[j].ModulePath })
		for _, imp := range imps {
			if imp.TargetGate != "" {
				sb.WriteString(fmt.Sprintf("@target(%s)\n", imp.TargetGate))
			}
			sb.WriteString("import " + imp.ModulePath)
			if len(imp.Unqual) > 0 {
				var items []string
				for _, u := range imp.Unqual {
					p := ""
					if u.IsType {
						p = "type "
					}
					if u.Alias != "" {
						items = append(items, fmt.Sprintf("%s%s as %s", p, u.Name, u.Alias))
					} else {
						items = append(items, p+u.Name)
					}
				}
				sb.WriteString(".{" + strings.Join(items, ", ") + "}")
			}
			parts := strings.Split(imp.ModulePath, "/")
			if imp.Alias != "" && imp.Alias != parts[len(parts)-1] {
				sb.WriteString(" as " + imp.Alias)
			}
			sb.WriteByte('\n')
		}
		sb.WriteByte('\n')
	}

	// Keep original source ordering of types, constants, and functions
	var items []topDeclItem
	for _, td := range mod.Types {
		items = append(items, topDeclItem{line: td.Span.Start.Line, kind: "type", td: td})
	}
	for _, cd := range mod.Consts {
		items = append(items, topDeclItem{line: cd.Span.Start.Line, kind: "const", cd: cd})
	}
	for _, fd := range mod.Functions {
		items = append(items, topDeclItem{line: fd.Span.Start.Line, kind: "fn", fd: fd})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].line < items[j].line })

	for _, it := range items {
		cc.flushBefore(it.line, &sb, "")
		switch it.kind {
		case "type":
			td := it.td
			writeDocs(&sb, td.Docs, "")
			if td.TargetGate != "" {
				sb.WriteString(fmt.Sprintf("@target(%s)\n", td.TargetGate))
			}
			if td.Deprecated != "" {
				sb.WriteString(fmt.Sprintf("@deprecated(%s)\n", quoteGleamString(td.Deprecated)))
			}
			for _, ext := range td.Externals {
				sb.WriteString(fmt.Sprintf("@external(%s, %s, %s)\n", ext.Target, quoteGleamString(ext.Module), quoteGleamString(ext.Function)))
			}
			sb.WriteString(formatTypeDeclSig(td))
			if td.Alias == nil && len(td.Variants) > 0 {
				sb.WriteString(" {\n")
				for _, v := range td.Variants {
					cc.flushBefore(v.Span.Start.Line, &sb, "  ")
					writeDocs(&sb, v.Docs, "  ")
					sb.WriteString("  " + v.Name)
					if len(v.Fields) > 0 {
						var fs []string
						for _, f := range v.Fields {
							if f.Label != "" {
								fs = append(fs, f.Label+": "+FormatTypeExpr(f.Type))
							} else {
								fs = append(fs, FormatTypeExpr(f.Type))
							}
						}
						sb.WriteString("(" + strings.Join(fs, ", ") + ")")
					}
					sb.WriteByte('\n')
				}
				cc.flushBefore(td.Span.End.Line, &sb, "  ")
				sb.WriteString("}")
			}
			sb.WriteString("\n\n")

		case "const":
			cd := it.cd
			writeDocs(&sb, cd.Docs, "")
			if cd.TargetGate != "" {
				sb.WriteString(fmt.Sprintf("@target(%s)\n", cd.TargetGate))
			}
			if cd.Deprecated != "" {
				sb.WriteString(fmt.Sprintf("@deprecated(%s)\n", quoteGleamString(cd.Deprecated)))
			}
			if cd.Public {
				sb.WriteString("pub ")
			}
			sb.WriteString("const " + cd.Name)
			if cd.Type != nil {
				sb.WriteString(": " + FormatTypeExpr(cd.Type))
			}
			sb.WriteString(" = " + formatExpr(cd.Value, 0, cc) + "\n\n")

		case "fn":
			fd := it.fd
			writeDocs(&sb, fd.Docs, "")
			if fd.TargetGate != "" {
				sb.WriteString(fmt.Sprintf("@target(%s)\n", fd.TargetGate))
			}
			if fd.Deprecated != "" {
				sb.WriteString(fmt.Sprintf("@deprecated(%s)\n", quoteGleamString(fd.Deprecated)))
			}
			for _, ext := range fd.Externals {
				sb.WriteString(fmt.Sprintf("@external(%s, %s, %s)\n", ext.Target, quoteGleamString(ext.Module), quoteGleamString(ext.Function)))
			}
			sb.WriteString(formatFnSig(fd))
			if fd.Body != nil {
				sb.WriteString(" " + formatBlock(fd.Body, 0, cc))
			}
			sb.WriteString("\n\n")
		}
	}

	cc.flushRemaining(&sb, "")
	return strings.TrimSpace(sb.String()) + "\n"
}

func writeDocs(sb *strings.Builder, docs, indent string) {
	if docs == "" {
		return
	}
	for _, line := range strings.Split(docs, "\n") {
		sb.WriteString(indent + "/// " + line + "\n")
	}
}

func formatBlock(b *BlockExpr, indent int, cc *commentCursor) string {
	if b == nil {
		return "{}"
	}
	pad := strings.Repeat("  ", indent+1)
	closePad := strings.Repeat("  ", indent)
	var sb strings.Builder
	sb.WriteString("{\n")
	for _, st := range b.Stmts {
		if cc != nil {
			cc.flushBefore(st.GetSpan().Start.Line, &sb, pad)
		}
		sb.WriteString(pad + formatExpr(st, indent+1, cc) + "\n")
	}
	if cc != nil {
		cc.flushBefore(b.Span.End.Line, &sb, pad)
	}
	if len(b.Stmts) == 0 && sb.String() == "{\n" {
		return "{}"
	}
	sb.WriteString(closePad + "}")
	return sb.String()
}

func formatExpr(e Expr, indent int, cc *commentCursor) string {
	if e == nil {
		return ""
	}
	switch x := e.(type) {
	case *IntLit:
		return x.Raw
	case *FloatLit:
		return x.Raw
	case *StringLit:
		return quoteGleamString(x.Value)
	case *BoolLit:
		if x.Value {
			return "True"
		}
		return "False"
	case *NilLit:
		return "Nil"
	case *VarExpr:
		return x.Name
	case *DiscardExpr:
		return x.Name
	case *BlockExpr:
		return formatBlock(x, indent, cc)
	case *LetExpr:
		msgStr := ""
		if x.Message != nil {
			msgStr = " as " + formatExpr(x.Message, indent, cc)
		}
		if x.ShorthandAssert {
			return fmt.Sprintf("assert %s%s", formatExpr(x.Value, indent, cc), msgStr)
		}
		kw := "let "
		if x.Assert {
			kw = "let assert "
		}
		ann := ""
		if x.Type != nil {
			ann = ": " + FormatTypeExpr(x.Type)
		}
		valStr := formatExpr(x.Value, indent, cc)
		if _, isPipe := x.Value.(*PipeExpr); isPipe {
			pad := strings.Repeat("  ", indent+1)
			pipeIndented := formatPipeChain(x.Value, indent+1, cc)
			return fmt.Sprintf("%s%s%s =\n%s%s%s", kw, formatPattern(x.Pattern), ann, pad, pipeIndented, msgStr)
		}
		return fmt.Sprintf("%s%s%s = %s%s", kw, formatPattern(x.Pattern), ann, valStr, msgStr)
	case *UseExpr:
		var ps []string
		for _, p := range x.Patterns {
			ps = append(ps, formatPattern(p))
		}
		if len(ps) == 0 {
			return "use <- " + formatExpr(x.Call, indent, cc)
		}
		return fmt.Sprintf("use %s <- %s", strings.Join(ps, ", "), formatExpr(x.Call, indent, cc))
	case *UnaryExpr:
		return x.Op + formatExpr(x.Expr, indent, cc)
	case *BinaryExpr:
		return fmt.Sprintf("%s %s %s", formatExpr(x.Left, indent, cc), x.Op, formatExpr(x.Right, indent, cc))
	case *PipeExpr:
		return formatPipeChain(x, indent, cc)
	case *FieldAccessExpr:
		return fmt.Sprintf("%s.%s", formatExpr(x.Target, indent, cc), x.Field)
	case *CallExpr:
		var args []string
		for _, a := range x.Args {
			if a.Label != "" {
				args = append(args, fmt.Sprintf("%s: %s", a.Label, formatExpr(a.Value, indent, cc)))
			} else {
				args = append(args, formatExpr(a.Value, indent, cc))
			}
		}
		return fmt.Sprintf("%s(%s)", formatExpr(x.Callee, indent, cc), strings.Join(args, ", "))
	case *RecordUpdateExpr:
		prefix := x.Constructor
		if x.Module != "" {
			prefix = x.Module + "." + prefix
		}
		var fs []string
		for _, f := range x.Fields {
			fs = append(fs, fmt.Sprintf("%s: %s", f.Label, formatExpr(f.Value, indent, cc)))
		}
		if len(fs) == 0 {
			return fmt.Sprintf("%s(..%s)", prefix, formatExpr(x.Spread, indent, cc))
		}
		return fmt.Sprintf("%s(..%s, %s)", prefix, formatExpr(x.Spread, indent, cc), strings.Join(fs, ", "))
	case *TupleExpr:
		var els []string
		for _, el := range x.Elements {
			els = append(els, formatExpr(el, indent, cc))
		}
		return "#(" + strings.Join(els, ", ") + ")"
	case *ListExpr:
		var els []string
		totalLen := 0
		for _, el := range x.Elements {
			s := formatExpr(el, indent+1, cc)
			totalLen += len(s) + 2
			els = append(els, s)
		}
		if x.Tail != nil {
			s := ".." + formatExpr(x.Tail, indent+1, cc)
			totalLen += len(s)
			els = append(els, s)
		}
		if len(els) > 2 && totalLen > 72 {
			itemPad := strings.Repeat("  ", indent+1)
			closePad := strings.Repeat("  ", indent)
			var sb strings.Builder
			sb.WriteString("[\n")
			for _, s := range els {
				sb.WriteString(itemPad + s + ",\n")
			}
			sb.WriteString(closePad + "]")
			return sb.String()
		}
		return "[" + strings.Join(els, ", ") + "]"
	case *BitArrayExpr:
		var segs []string
		for _, s := range x.Segments {
			segStr := formatExpr(s.Value, indent, cc)
			if optStr := formatBitArrayOptions(s.Options, indent, cc); optStr != "" {
				segStr += ":" + optStr
			}
			segs = append(segs, segStr)
		}
		return "<<" + strings.Join(segs, ", ") + ">>"
	case *FnLitExpr:
		var ps []string
		for _, p := range x.Params {
			if p.Type != nil {
				ps = append(ps, p.Name+": "+FormatTypeExpr(p.Type))
			} else {
				ps = append(ps, p.Name)
			}
		}
		ret := ""
		if x.ReturnType != nil {
			ret = " -> " + FormatTypeExpr(x.ReturnType)
		}
		// Short single-expression anonymous functions stay compact on one line
		if x.Body != nil && len(x.Body.Stmts) == 1 {
			if _, isLet := x.Body.Stmts[0].(*LetExpr); !isLet {
				single := formatExpr(x.Body.Stmts[0], indent, nil)
				if !strings.Contains(single, "\n") && len(single) < 52 {
					return fmt.Sprintf("fn(%s)%s { %s }", strings.Join(ps, ", "), ret, single)
				}
			}
		}
		return fmt.Sprintf("fn(%s)%s %s", strings.Join(ps, ", "), ret, formatBlock(x.Body, indent, cc))
	case *CaseExpr:
		var subjs []string
		for _, s := range x.Subjects {
			subjs = append(subjs, formatExpr(s, indent, cc))
		}
		pad := strings.Repeat("  ", indent+1)
		closePad := strings.Repeat("  ", indent)
		var sb strings.Builder
		sb.WriteString("case " + strings.Join(subjs, ", ") + " {\n")
		for _, cl := range x.Clauses {
			if cc != nil {
				cc.flushBefore(cl.Span.Start.Line, &sb, pad)
			}
			var alts []string
			for _, alt := range cl.Patterns {
				var ps []string
				for _, p := range alt {
					ps = append(ps, formatPattern(p))
				}
				alts = append(alts, strings.Join(ps, ", "))
			}
			guardStr := ""
			if cl.Guard != nil {
				guardStr = " if " + formatExpr(cl.Guard, indent+1, cc)
			}
			sb.WriteString(fmt.Sprintf("%s%s%s -> %s\n", pad, strings.Join(alts, " | "), guardStr, formatExpr(cl.Body, indent+1, cc)))
		}
		sb.WriteString(closePad + "}")
		return sb.String()
	case *TodoExpr:
		if x.Message != nil {
			return "todo as " + formatExpr(x.Message, indent, cc)
		}
		return "todo"
	case *PanicExpr:
		if x.Message != nil {
			return "panic as " + formatExpr(x.Message, indent, cc)
		}
		return "panic"
	case *EchoExpr:
		msgStr := ""
		if x.Message != nil {
			msgStr = " as " + formatExpr(x.Message, indent, cc)
		}
		if x.Value == nil {
			return "echo" + msgStr
		}
		return "echo " + formatExpr(x.Value, indent, cc) + msgStr
	}
	return ""
}

func formatPipeChain(e Expr, indent int, cc *commentCursor) string {
	var stages []Expr
	cur := e
	for {
		if p, ok := cur.(*PipeExpr); ok {
			stages = append([]Expr{p.Right}, stages...)
			cur = p.Left
		} else {
			stages = append([]Expr{cur}, stages...)
			break
		}
	}
	pad := strings.Repeat("  ", indent)
	var out []string
	for i, st := range stages {
		if i == 0 {
			out = append(out, formatExpr(st, indent, cc))
		} else {
			out = append(out, pad+"|> "+formatExpr(st, indent, cc))
		}
	}
	return strings.Join(out, "\n")
}

func formatPattern(p Pattern) string {
	base := ""
	switch p.Kind {
	case "wildcard", "var":
		base = p.Name
	case "int", "float", "bool", "nil":
		base = p.Literal
	case "string":
		base = quoteGleamString(p.Literal)
	case "concat":
		tailStr := "_"
		if p.Tail != nil {
			tailStr = formatPattern(*p.Tail)
		}
		prefStr := ""
		if p.PrefixVar != "" {
			if p.PrefixModule != "" {
				prefStr = p.PrefixModule + "." + p.PrefixVar
			} else {
				prefStr = p.PrefixVar
			}
		} else {
			prefStr = quoteGleamString(p.Prefix)
		}
		if p.PrefixAlias != "" {
			prefStr += " as " + p.PrefixAlias
		}
		base = prefStr + " <> " + tailStr
	case "const_ref":
		if p.Module != "" {
			base = p.Module + "." + p.Name
		} else {
			base = p.Name
		}
	case "bit_array":
		var segs []string
		for _, s := range p.BitSegments {
			segStr := formatPattern(s.Pattern)
			if optStr := formatBitArrayOptions(s.Options, 0, nil); optStr != "" {
				segStr += ":" + optStr
			}
			segs = append(segs, segStr)
		}
		base = "<<" + strings.Join(segs, ", ") + ">>"
	case "tuple":
		var els []string
		for _, el := range p.Elements {
			els = append(els, formatPattern(el))
		}
		base = "#(" + strings.Join(els, ", ") + ")"
	case "list":
		var els []string
		for _, el := range p.Elements {
			els = append(els, formatPattern(el))
		}
		if p.Tail != nil {
			els = append(els, ".."+formatPattern(*p.Tail))
		}
		base = "[" + strings.Join(els, ", ") + "]"
	case "constructor":
		name := p.Name
		if p.Module != "" {
			name = p.Module + "." + name
		}
		if len(p.Fields) == 0 && !p.HasSpread {
			base = name
		} else {
			var fs []string
			for _, f := range p.Fields {
				if f.Label != "" {
					fs = append(fs, f.Label+": "+formatPattern(f.Pattern))
				} else {
					fs = append(fs, formatPattern(f.Pattern))
				}
			}
			if p.HasSpread {
				fs = append(fs, "..")
			}
			base = fmt.Sprintf("%s(%s)", name, strings.Join(fs, ", "))
		}
	}
	if p.Alias != "" {
		return base + " as " + p.Alias
	}
	return base
}

func formatBitArrayOptions(opts []BitArrayOption, indent int, cc *commentCursor) string {
	if len(opts) == 0 {
		return ""
	}
	var parts []string
	for _, opt := range opts {
		if opt.Arg != nil {
			parts = append(parts, fmt.Sprintf("%s(%s)", opt.Name, formatExpr(opt.Arg, indent, cc)))
		} else {
			parts = append(parts, opt.Name)
		}
	}
	return strings.Join(parts, "-")
}

func quoteGleamString(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			sb.WriteRune(r)
		}
	}
	sb.WriteByte('"')
	return sb.String()
}
