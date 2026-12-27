package langsupport

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gleam-ide/internal/gleam"
	"gleam-ide/internal/procutil"
)

var (
	reJSImportFrom    = regexp.MustCompile(`^\s*import\s+(?:.+?\s+from\s+)?["']([^"']+)["']`)
	reJSRequire       = regexp.MustCompile(`\brequire\s*\(\s*["']([^"']+)["']\s*\)`)
	reJSExportFn      = regexp.MustCompile(`^\s*(export\s+)?(default\s+)?(async\s+)?function\s*\*?\s*([A-Za-z_$][A-Za-z0-9_$]*)\s*\(([^)]*)\)`)
	reJSArrowOrConst  = regexp.MustCompile(`^\s*(export\s+)?(const|let|var)\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(async\s+)?(?:\(([^)]*)\)|([A-Za-z_$][A-Za-z0-9_$]*))\s*=>`)
	reJSExportVar     = regexp.MustCompile(`^\s*export\s+(const|let|var)\s+([A-Za-z_$][A-Za-z0-9_$]*)\b`)
	reJSClassDecl     = regexp.MustCompile(`^\s*(export\s+)?(default\s+)?class\s+([A-Za-z_$][A-Za-z0-9_$]*)(?:\s+extends\s+([A-Za-z0-9_$.]+))?`)
	reJSExportList    = regexp.MustCompile(`^\s*export\s*\{\s*([^}]+)\}`)
	reJSCJSExports    = regexp.MustCompile(`^\s*(?:module\.exports\.([A-Za-z_$][A-Za-z0-9_$]*)|exports\.([A-Za-z_$][A-Za-z0-9_$]*))\s*=`)
	reTSTypeOrIface   = regexp.MustCompile(`^\s*(export\s+)?(interface|type)\s+([A-Za-z_$][A-Za-z0-9_$]*)`)
	reNodeSyntaxLine  = regexp.MustCompile(`:(\d+)\r?\n`)
)

type jsBracket struct {
	ch   byte
	line int
	col  int
}

// AnalyzeJavaScript performs lexical & delimiter syntax verification, best-practice & Gleam-FFI linting,
// symbol/export extraction, and optional V8 syntax validation via `node --check` when available.
func AnalyzeJavaScript(filePath, src string, pa *gleam.ProjectAnalysis, nodeBin string) FileAnalysis {
	normPath := filepath.ToSlash(filePath)
	lower := strings.ToLower(normPath)
	isTS := strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".tsx")
	isDTS := strings.HasSuffix(lower, ".d.ts")

	lang := "javascript"
	modKind := "JavaScript"
	if isDTS {
		lang = "typescript"
		modKind = "TypeScript 型定義 (.d.ts)"
	} else if isTS {
		lang = "typescript"
		modKind = "TypeScript Module"
	} else if strings.HasSuffix(lower, ".mjs") {
		modKind = "ES Module (.mjs)"
	} else if strings.HasSuffix(lower, ".cjs") {
		modKind = "CommonJS (.cjs)"
	}

	res := FileAnalysis{
		Language:    lang,
		ModuleKind:  modKind,
		ModuleName:  strings.TrimSuffix(filepath.Base(normPath), filepath.Ext(normPath)),
		ValidSyntax: true,
		Engine:      "Gleam Studio Built-in JS/ESM Analyzer",
		Imports:     []string{},
		Symbols:     []SymbolItem{},
		FFILinks:    []FFILink{},
		Diagnostics: []gleam.Diagnostic{},
	}

	cleanSrc := strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(cleanSrc, "\n")

	// 1. Collect Gleam @external(javascript, ...) references pointing to this JS file
	ffiByTarget := map[string][]FFILink{}
	if pa != nil {
		for modName, mod := range pa.Modules {
			gleamDir := filepath.ToSlash(filepath.Dir(mod.File))
			for _, fn := range mod.Functions {
				for _, ext := range fn.Externals {
					if ext.Target != "javascript" {
						continue
					}
					resolvedMod := resolveRelativeFFIPath(gleamDir, ext.Module)
					if resolvedMod == normPath || filepath.Base(ext.Module) == filepath.Base(normPath) {
						link := FFILink{
							GleamFile:     mod.File,
							GleamModule:   modName,
							GleamFunction: fn.Name,
							Arity:         len(fn.Params),
							TargetFunc:    ext.Function,
							Line:          fn.NameSpan.Start.Line,
						}
						ffiByTarget[ext.Function] = append(ffiByTarget[ext.Function], link)
					}
				}
			}
		}
	}

	// 2. Full Character-Level Lexical & Bracket / Template Scanner + Code-Mask Builder
	// maskedLines replaces comments & string contents with spaces so line-level lint regexes never false-positive on strings!
	maskedBuf := []byte(cleanSrc)
	var stack []jsBracket
	lineNum, colNum := 1, 1
	n := len(cleanSrc)
	i := 0
	prevSigByte := byte(0)

	addDiag := func(sev gleam.Severity, code, msg string, sp gleam.Span, fixes ...gleam.QuickFix) {
		if sev == gleam.SeverityError {
			res.ValidSyntax = false
			res.ErrorCount++
		} else if sev == gleam.SeverityWarning {
			res.WarningCount++
		}
		res.Diagnostics = append(res.Diagnostics, gleam.Diagnostic{
			File:       normPath,
			Span:       sp,
			Severity:   sev,
			Code:       code,
			Message:    msg,
			QuickFixes: fixes,
		})
	}

	maskRange := func(start, end int) {
		for k := start; k < end && k < len(maskedBuf); k++ {
			if maskedBuf[k] != '\n' {
				maskedBuf[k] = ' '
			}
		}
	}

	var scanTemplateExpr func()
	scanMain := func(stopAtBrace bool) {
		braceDepth := 0
		for i < n {
			ch := cleanSrc[i]
			if ch == '\n' {
				lineNum++
				colNum = 1
				i++
				continue
			}

			// Line comment //
			if ch == '/' && i+1 < n && cleanSrc[i+1] == '/' {
				startIdx := i
				for i < n && cleanSrc[i] != '\n' {
					i++
					colNum++
				}
				maskRange(startIdx, i)
				continue
			}

			// Block comment /* ... */
			if ch == '/' && i+1 < n && cleanSrc[i+1] == '*' {
				startIdx := i
				sLine, sCol := lineNum, colNum
				i += 2
				colNum += 2
				closed := false
				for i < n {
					if cleanSrc[i] == '\n' {
						lineNum++
						colNum = 1
						i++
						continue
					}
					if cleanSrc[i] == '*' && i+1 < n && cleanSrc[i+1] == '/' {
						i += 2
						colNum += 2
						closed = true
						break
					}
					i++
					colNum++
				}
				maskRange(startIdx, i)
				if !closed {
					addDiag(gleam.SeverityError, "JS_UNCLOSED_COMMENT", "ブロックコメント '/*' が '*/' で閉じられていません。", makeSpan(sLine, sCol, sLine, sCol+2))
				}
				continue
			}

			// Single or double quoted string
			if ch == '"' || ch == '\'' {
				quote := ch
				sLine, sCol := lineNum, colNum
				startIdx := i + 1
				i++
				colNum++
				closed := false
				for i < n {
					c := cleanSrc[i]
					if c == '\n' {
						break
					}
					if c == '\\' {
						i += 2
						colNum += 2
						continue
					}
					if c == quote {
						maskRange(startIdx, i)
						i++
						colNum++
						closed = true
						break
					}
					i++
					colNum++
				}
				if !closed {
					maskRange(startIdx, i)
					addDiag(gleam.SeverityError, "JS_UNCLOSED_STRING", fmt.Sprintf("文字列リテラル (%c) が同じ行内で閉じられていません（複数行文字列にはバッククォート `...` を使用してください）。", quote), makeSpan(sLine, sCol, sLine, colNum))
				}
				prevSigByte = quote
				continue
			}

			// Template literal `...${...}...`
			if ch == '`' {
				sLine, sCol := lineNum, colNum
				i++
				colNum++
				closed := false
				segStart := i
				for i < n {
					c := cleanSrc[i]
					if c == '\n' {
						lineNum++
						colNum = 1
						i++
						continue
					}
					if c == '\\' {
						i += 2
						colNum += 2
						continue
					}
					if c == '$' && i+1 < n && cleanSrc[i+1] == '{' {
						maskRange(segStart, i+2)
						i += 2
						colNum += 2
						scanTemplateExpr()
						segStart = i
						continue
					}
					if c == '`' {
						maskRange(segStart, i)
						i++
						colNum++
						closed = true
						break
					}
					i++
					colNum++
				}
				if !closed {
					maskRange(segStart, i)
					addDiag(gleam.SeverityError, "JS_UNCLOSED_TEMPLATE", "テンプレートリテラル (`) が閉じられていません。", makeSpan(sLine, sCol, sLine, sCol+1))
				}
				prevSigByte = '`'
				continue
			}

			// Regex literal /.../flags (when '/' cannot be division)
			if ch == '/' && canStartJSRegex(prevSigByte) {
				startIdx := i + 1
				saveI, saveLine, saveCol := i, lineNum, colNum
				i++
				colNum++
				inCharClass := false
				closedRegex := false
				for i < n && cleanSrc[i] != '\n' {
					rc := cleanSrc[i]
					if rc == '\\' {
						i += 2
						colNum += 2
						continue
					}
					if rc == '[' {
						inCharClass = true
					} else if rc == ']' {
						inCharClass = false
					} else if rc == '/' && !inCharClass {
						closedRegex = true
						maskRange(startIdx, i)
						i++
						colNum++
						for i < n && ((cleanSrc[i] >= 'a' && cleanSrc[i] <= 'z') || (cleanSrc[i] >= 'A' && cleanSrc[i] <= 'Z')) {
							i++
							colNum++
						}
						break
					}
					i++
					colNum++
				}
				if closedRegex {
					prevSigByte = '/'
					continue
				}
				i, lineNum, colNum = saveI, saveLine, saveCol
			}

			if stopAtBrace {
				if ch == '{' {
					braceDepth++
				} else if ch == '}' {
					if braceDepth == 0 {
						maskedBuf[i] = ' '
						i++
						colNum++
						return
					}
					braceDepth--
				}
			}

			// Bracket tracking
			if ch == '(' || ch == '[' || ch == '{' {
				stack = append(stack, jsBracket{ch: ch, line: lineNum, col: colNum})
			} else if ch == ')' || ch == ']' || ch == '}' {
				want := byte('(')
				if ch == ']' {
					want = '['
				} else if ch == '}' {
					want = '{'
				}
				if len(stack) == 0 {
					addDiag(gleam.SeverityError, "JS_BRACKET_EXTRA", fmt.Sprintf("対応する開き括弧のない閉じ括弧 '%c' があります。", ch), makeSpan(lineNum, colNum, lineNum, colNum+1))
				} else {
					top := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					if top.ch != want {
						addDiag(gleam.SeverityError, "JS_BRACKET_MISMATCH", fmt.Sprintf("括弧の対応が一致しません: %d行%d列の '%c' に対して '%c' で閉じられています。", top.line, top.col, top.ch, ch), makeSpan(lineNum, colNum, lineNum, colNum+1))
					}
				}
			}

			if ch != ' ' && ch != '\t' && ch != '\r' {
				prevSigByte = ch
			}
			i++
			colNum++
		}
	}
	scanTemplateExpr = func() {
		scanMain(true)
	}
	scanMain(false)

	for _, unclosed := range stack {
		closeCh := ')'
		if unclosed.ch == '[' {
			closeCh = ']'
		} else if unclosed.ch == '{' {
			closeCh = '}'
		}
		addDiag(gleam.SeverityError, "JS_BRACKET_UNCLOSED", fmt.Sprintf("開き括弧 '%c' が閉じられていません ('%c' が不足しています)。", unclosed.ch, closeCh), makeSpan(unclosed.line, unclosed.col, unclosed.line, unclosed.col+1))
	}

	// 3. Optional Real Node.js V8 Parser Check (`node --check`) when built-in bracket scan is clean and file is .js/.mjs/.cjs
	if !isTS && res.ErrorCount == 0 && nodeBin != "" {
		res.Engine = "Gleam Studio JS Linter + Node.js V8 Syntax Parser"
		if v8Diag := runNodeSyntaxCheck(nodeBin, normPath, cleanSrc); v8Diag != nil {
			addDiag(gleam.SeverityError, "JS_V8_SYNTAX", v8Diag.Message, v8Diag.Span)
		}
	}

	// 4. Symbol Extraction, Module Classification & Line-Level Best-Practice Lint Rules
	maskedLines := strings.Split(string(maskedBuf), "\n")
	exportedNames := map[string]int{}
	hasESM := strings.HasSuffix(lower, ".mjs")
	hasCJS := strings.HasSuffix(lower, ".cjs")
	pendingDoc := ""

	recordExport := func(name string, ln int) {
		if prevLn, dup := exportedNames[name]; dup && !isDTS {
			addDiag(gleam.SeverityError, "JS_DUP_EXPORT", fmt.Sprintf("エクスポート名 '%s' が重複しています（最初の定義: %d行目）。", name, prevLn), makeSpan(ln, 1, ln, len(lines[ln-1])+1))
		} else {
			exportedNames[name] = ln
		}
	}

	for idx, rawLine := range lines {
		ln := idx + 1
		mLine := maskedLines[idx]
		trimmedRaw := strings.TrimSpace(rawLine)
		trimmedMask := strings.TrimSpace(mLine)

		// Capture JSDoc / leading doc comment lines
		if strings.HasPrefix(trimmedRaw, "//") || strings.HasPrefix(trimmedRaw, "*") || strings.HasPrefix(trimmedRaw, "/**") {
			cleaned := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(trimmedRaw, "*/"), "/**"), "//"), "*"))
			if cleaned != "" {
				if pendingDoc != "" {
					pendingDoc += " "
				}
				pendingDoc += cleaned
			}
		} else if trimmedRaw == "" {
			pendingDoc = ""
		}

		// Imports / Requires
		if m := reJSImportFrom.FindStringSubmatch(mLine); len(m) == 2 {
			hasESM = true
			// Extract real string from rawLine
			if rm := reJSImportFrom.FindStringSubmatch(rawLine); len(rm) == 2 {
				res.Imports = append(res.Imports, rm[1])
			}
		}
		if rm := reJSRequire.FindStringSubmatch(rawLine); len(rm) == 2 && strings.Contains(mLine, "require") {
			hasCJS = true
			res.Imports = append(res.Imports, rm[1])
		}

		// Function Declarations
		if m := reJSExportFn.FindStringSubmatch(rawLine); len(m) == 6 && strings.Contains(mLine, "function") {
			isExp := strings.TrimSpace(m[1]) != ""
			isAsync := strings.TrimSpace(m[3]) != ""
			fnName := m[4]
			paramsStr := strings.TrimSpace(m[5])
			arity := countCommaParams(paramsStr)
			if isExp {
				hasESM = true
				recordExport(fnName, ln)
			}
			sig := fmt.Sprintf("%s%sfunction %s(%s)", m[1], m[3], fnName, paramsStr)
			res.FuncsCount++
			res.Symbols = append(res.Symbols, SymbolItem{
				Name:      fnName,
				Kind:      "function",
				Signature: strings.TrimSpace(sig),
				Arity:     arity,
				Exported:  isExp,
				Async:     isAsync,
				Doc:       pendingDoc,
				FFILinks:  formatFFILinkBadges(ffiByTarget[fnName]),
				Line:      ln,
				EndLine:   ln,
				Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
			})
			pendingDoc = ""
		} else if m := reJSArrowOrConst.FindStringSubmatch(rawLine); len(m) == 7 && strings.Contains(mLine, "=>") {
			isExp := strings.TrimSpace(m[1]) != ""
			fnName := m[3]
			isAsync := strings.TrimSpace(m[4]) != ""
			paramsStr := strings.TrimSpace(m[5])
			if paramsStr == "" && m[6] != "" {
				paramsStr = strings.TrimSpace(m[6])
			}
			arity := countCommaParams(paramsStr)
			if isExp {
				hasESM = true
				recordExport(fnName, ln)
			}
			sig := fmt.Sprintf("%s%s %s = %s(%s) =>", m[1], m[2], fnName, m[4], paramsStr)
			res.FuncsCount++
			res.Symbols = append(res.Symbols, SymbolItem{
				Name:      fnName,
				Kind:      "function",
				Signature: strings.TrimSpace(sig),
				Arity:     arity,
				Exported:  isExp,
				Async:     isAsync,
				Doc:       pendingDoc,
				FFILinks:  formatFFILinkBadges(ffiByTarget[fnName]),
				Line:      ln,
				EndLine:   ln,
				Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
			})
			pendingDoc = ""
		} else if m := reJSClassDecl.FindStringSubmatch(rawLine); len(m) >= 4 && strings.Contains(mLine, "class") {
			isExp := strings.TrimSpace(m[1]) != ""
			clsName := m[3]
			if isExp {
				hasESM = true
				recordExport(clsName, ln)
			}
			sig := fmt.Sprintf("%sclass %s", m[1], clsName)
			if m[4] != "" {
				sig += " extends " + m[4]
			}
			res.Symbols = append(res.Symbols, SymbolItem{
				Name:      clsName,
				Kind:      "class",
				Signature: strings.TrimSpace(sig),
				Exported:  isExp,
				Doc:       pendingDoc,
				FFILinks:  formatFFILinkBadges(ffiByTarget[clsName]),
				Line:      ln,
				EndLine:   ln,
				Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
			})
			pendingDoc = ""
		} else if m := reJSExportVar.FindStringSubmatch(rawLine); len(m) == 3 && strings.Contains(mLine, "export") {
			hasESM = true
			varName := m[2]
			recordExport(varName, ln)
			res.Symbols = append(res.Symbols, SymbolItem{
				Name:      varName,
				Kind:      "const",
				Signature: fmt.Sprintf("export %s %s", m[1], varName),
				Exported:  true,
				Doc:       pendingDoc,
				FFILinks:  formatFFILinkBadges(ffiByTarget[varName]),
				Line:      ln,
				EndLine:   ln,
				Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
			})
			pendingDoc = ""
		} else if isTS {
			if m := reTSTypeOrIface.FindStringSubmatch(rawLine); len(m) == 4 {
				isExp := strings.TrimSpace(m[1]) != ""
				tName := m[3]
				if isExp {
					recordExport(tName, ln)
				}
				res.Symbols = append(res.Symbols, SymbolItem{
					Name:      tName,
					Kind:      "type",
					Signature: strings.TrimSpace(fmt.Sprintf("%s%s %s", m[1], m[2], tName)),
					Exported:  isExp,
					Doc:       pendingDoc,
					Line:      ln,
					EndLine:   ln,
					Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
				})
				pendingDoc = ""
			}
		}

		// Named export list: `export { foo, bar as baz }`
		if m := reJSExportList.FindStringSubmatch(mLine); len(m) == 2 {
			hasESM = true
			for _, part := range strings.Split(m[1], ",") {
				toks := strings.Fields(strings.TrimSpace(part))
				if len(toks) == 3 && toks[1] == "as" {
					recordExport(toks[2], ln)
				} else if len(toks) == 1 && toks[0] != "" {
					recordExport(toks[0], ln)
				}
			}
		}

		// CommonJS exports: `module.exports.foo = ...` / `exports.foo = ...`
		if m := reJSCJSExports.FindStringSubmatch(mLine); len(m) == 3 {
			hasCJS = true
			expName := m[1]
			if expName == "" {
				expName = m[2]
			}
			if expName != "" {
				recordExport(expName, ln)
			}
		}

		if isDTS || trimmedMask == "" {
			continue
		}

		// ---- Practical JavaScript Lint Rules (with 1-Click Quick Fixes!) ----
		// Rule 1: `var` usage -> recommend `const` or `let`
		if varCol := findWholeWordCol(mLine, "var"); varCol > 0 {
			sp := makeSpan(ln, varCol, ln, varCol+3)
			addDiag(
				gleam.SeverityWarning,
				"JS_NO_VAR",
				"関数スコープの 'var' が使われています。意図しない巻き上げ (hoisting) を防ぐため、ブロックスコープの 'const' または 'let' の使用を推奨します。",
				sp,
				gleam.QuickFix{Title: "'const' に変更", Span: sp, Replacement: "const"},
				gleam.QuickFix{Title: "'let' に変更", Span: sp, Replacement: "let"},
			)
		}

		// Rule 2: `debugger` statement left in code
		if dbgCol := findWholeWordCol(mLine, "debugger"); dbgCol > 0 {
			endCol := dbgCol + len("debugger")
			if endCol-1 < len(mLine) && mLine[endCol-1] == ';' {
				endCol++
			}
			sp := makeSpan(ln, dbgCol, ln, endCol)
			addDiag(
				gleam.SeverityWarning,
				"JS_NO_DEBUGGER",
				"'debugger' 文が残っています。本番実行時の意図しない停止を防ぐため削除を推奨します。",
				sp,
				gleam.QuickFix{Title: "debugger 文を削除", Span: makeSpan(ln, 1, ln, len(rawLine)+1), Replacement: ""},
			)
		}

		// Rule 3: Loose equality `==` / `!=` (excluding `===`, `!==`, and `== null` / `!= null` idiomatic nullish check)
		for pos := 0; pos+1 < len(mLine); pos++ {
			if mLine[pos] == '=' && mLine[pos+1] == '=' {
				prevEq := pos > 0 && (mLine[pos-1] == '=' || mLine[pos-1] == '!' || mLine[pos-1] == '<' || mLine[pos-1] == '>')
				nextEq := pos+2 < len(mLine) && mLine[pos+2] == '='
				if !prevEq && !nextEq {
					after := strings.TrimSpace(mLine[pos+2:])
					if !strings.HasPrefix(after, "null") {
						sp := makeSpan(ln, pos+1, ln, pos+3)
						addDiag(
							gleam.SeverityWarning,
							"JS_EQEQEQ",
							"暗黙の型変換を伴う '==' が使われています。厳密等価演算子 '===' の使用を推奨します。",
							sp,
							gleam.QuickFix{Title: "'===' に変更", Span: sp, Replacement: "==="},
						)
					}
				}
			} else if mLine[pos] == '!' && mLine[pos+1] == '=' {
				nextEq := pos+2 < len(mLine) && mLine[pos+2] == '='
				if !nextEq {
					after := strings.TrimSpace(mLine[pos+2:])
					if !strings.HasPrefix(after, "null") {
						sp := makeSpan(ln, pos+1, ln, pos+3)
						addDiag(
							gleam.SeverityWarning,
							"JS_EQEQEQ",
							"暗黙の型変換を伴う '!=' が使われています。厳密不等価演算子 '!==' の使用を推奨します。",
							sp,
							gleam.QuickFix{Title: "'!==' に変更", Span: sp, Replacement: "!=="},
						)
					}
				}
			}
		}

		// Rule 4: Empty catch block `catch (...) {}`
		if strings.Contains(mLine, "catch") && strings.Contains(mLine, "{}") {
			cCol := findWholeWordCol(mLine, "catch")
			if cCol > 0 {
				addDiag(
					gleam.SeverityWarning,
					"JS_EMPTY_CATCH",
					"空の catch ブロック '{}' は例外を握りつぶします。エラーログ出力または適切なハンドリングを追加してください。",
					makeSpan(ln, cCol, ln, len(rawLine)+1),
				)
			}
		}
	}

	if !isTS {
		if hasESM && hasCJS {
			addDiag(
				gleam.SeverityWarning,
				"JS_MIXED_MODULE",
				"1つのファイル内に ES Modules (import/export) と CommonJS (require/module.exports) が混在しています。Gleam FFI では ES Modules (export function) に統一してください。",
				makeSpan(1, 1, 1, 2),
			)
		}
		if hasESM && modKind == "JavaScript" {
			res.ModuleKind = "ES Module (.js)"
		} else if hasCJS && modKind == "JavaScript" {
			res.ModuleKind = "CommonJS (.js)"
		}
	}

	res.ExportsCount = len(exportedNames)
	hadSyntaxErr := res.ErrorCount > 0

	// 5. Verify Gleam @external(javascript, ...) bindings against exported symbols!
	for targetFn, links := range ffiByTarget {
		_, ok := exportedNames[targetFn]
		for _, lk := range links {
			lk.FoundInTarget = ok
			res.FFILinks = append(res.FFILinks, lk)
			if !ok && !hadSyntaxErr {
				var qf gleam.QuickFix
				foundLocalLine := 0
				for _, sym := range res.Symbols {
					if sym.Name == targetFn && !sym.Exported {
						foundLocalLine = sym.Line
						break
					}
				}
				if foundLocalLine > 0 {
					qf = gleam.QuickFix{
						Title:       fmt.Sprintf("'%s' に export を追加", targetFn),
						Span:        makeSpan(foundLocalLine, 1, foundLocalLine, 1),
						Replacement: "export ",
					}
				} else {
					params := make([]string, lk.Arity)
					for pIdx := 0; pIdx < lk.Arity; pIdx++ {
						params[pIdx] = fmt.Sprintf("arg%d", pIdx+1)
					}
					lastLn := len(lines)
					lastCol := len(lines[lastLn-1]) + 1
					prefixNL := "\n"
					if strings.TrimSpace(lines[lastLn-1]) == "" {
						prefixNL = ""
					}
					qf = gleam.QuickFix{
						Title:       fmt.Sprintf("公開 FFI 関数 'export function %s' の雛形を追加", targetFn),
						Span:        gleam.Span{Start: gleam.Position{Line: lastLn, Column: lastCol}, End: gleam.Position{Line: lastLn, Column: lastCol}},
						Replacement: fmt.Sprintf("%sexport function %s(%s) {\n  return undefined;\n}\n", prefixNL, targetFn, strings.Join(params, ", ")),
					}
				}
				addDiag(
					gleam.SeverityError,
					"JS_FFI_MISSING_EXPORT",
					fmt.Sprintf("Gleam モジュール '%s.%s' (%s:%d) が @external(javascript, ..., %q) を参照していますが、このファイルから '%s' が export されていません。", lk.GleamModule, lk.GleamFunction, lk.GleamFile, lk.Line, targetFn, targetFn),
					makeSpan(1, 1, 1, 2),
					qf,
				)
			}
		}
	}

	return res
}

type v8SyntaxErr struct {
	Span    gleam.Span
	Message string
}

func runNodeSyntaxCheck(nodeBin, normPath, src string) *v8SyntaxErr {
	tmpDir := os.TempDir()
	ext := filepath.Ext(normPath)
	if ext == "" {
		ext = ".mjs"
	}
	// If `.js` file uses `import` / `export`, check as `.mjs` so V8 parses ES module syntax cleanly
	if ext == ".js" && (strings.Contains(src, "export ") || strings.Contains(src, "import ")) {
		ext = ".mjs"
	}
	tmpFile := filepath.Join(tmpDir, fmt.Sprintf("gleam_ide_jscheck_%d%s", time.Now().UnixNano(), ext))
	if err := os.WriteFile(tmpFile, []byte(src), 0600); err != nil {
		return nil
	}
	defer os.Remove(tmpFile)

	ctx, cancel := context.WithTimeout(context.Background(), 2200*time.Millisecond)
	defer cancel()
	cmd := procutil.CommandContext(ctx, nodeBin, "--check", tmpFile)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		return nil
	}

	raw := strings.ReplaceAll(stderr.String(), "\r\n", "\n")
	errLine := 1
	errCol := 1
	if m := reNodeSyntaxLine.FindStringSubmatch(raw); len(m) == 2 {
		if parsed, pErr := strconv.Atoi(m[1]); pErr == nil && parsed >= 1 {
			errLine = parsed
		}
	}
	for _, ln := range strings.Split(raw, "\n") {
		trimmed := strings.TrimRight(ln, " \t")
		if len(trimmed) > 0 && strings.TrimLeft(trimmed, " ") == "^" {
			errCol = strings.IndexByte(trimmed, '^') + 1
			break
		}
	}
	msg := "JavaScript 構文エラー (SyntaxError)"
	for _, ln := range strings.Split(raw, "\n") {
		if strings.Contains(ln, "SyntaxError:") {
			msg = strings.TrimSpace(ln)
			break
		}
	}
	return &v8SyntaxErr{
		Span:    makeSpan(errLine, errCol, errLine, errCol+1),
		Message: msg,
	}
}

func canStartJSRegex(prev byte) bool {
	if prev == 0 {
		return true
	}
	switch prev {
	case '(', '[', '{', ',', ';', ':', '=', '!', '?', '&', '|', '^', '~', '+', '-', '*', '%', '<', '>':
		return true
	}
	return false
}

func findWholeWordCol(maskedLine, word string) int {
	wLen := len(word)
	for idx := 0; idx+wLen <= len(maskedLine); idx++ {
		if maskedLine[idx:idx+wLen] != word {
			continue
		}
		beforeOK := idx == 0 || !isJSIdentChar(maskedLine[idx-1])
		afterOK := idx+wLen == len(maskedLine) || !isJSIdentChar(maskedLine[idx+wLen])
		if beforeOK && afterOK {
			return idx + 1
		}
	}
	return 0
}

func isJSIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$'
}

func countCommaParams(params string) int {
	p := strings.TrimSpace(params)
	if p == "" {
		return 0
	}
	depth := 0
	commas := 0
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				commas++
			}
		}
	}
	return commas + 1
}

func resolveRelativeFFIPath(gleamDir, extMod string) string {
	clean := strings.TrimSpace(extMod)
	if strings.HasPrefix(clean, ".") {
		return filepath.ToSlash(filepath.Clean(filepath.Join(gleamDir, clean)))
	}
	return filepath.ToSlash(clean)
}

func formatFFILinkBadges(links []FFILink) []string {
	if len(links) == 0 {
		return nil
	}
	out := make([]string, 0, len(links))
	for _, lk := range links {
		out = append(out, fmt.Sprintf("%s.%s/%d", lk.GleamModule, lk.GleamFunction, lk.Arity))
	}
	return out
}

// FormatJavaScript cleanly indents JavaScript / ES Module / TypeScript code with 2-space blocks
// while preserving strings, template literals, comments, and blank line grouping.
func FormatJavaScript(src string) string {
	clean := strings.ReplaceAll(src, "\r\n", "\n")
	rawLines := strings.Split(clean, "\n")
	var out []string
	indent := 0
	inBlockComment := false
	blankStreak := 0

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)
		if inBlockComment {
			if strings.HasPrefix(trimmed, "*") {
				out = append(out, strings.Repeat("  ", indent)+" "+trimmed)
			} else {
				out = append(out, strings.Repeat("  ", indent)+trimmed)
			}
			if strings.Contains(trimmed, "*/") {
				inBlockComment = false
			}
			continue
		}

		if trimmed == "" {
			blankStreak++
			if blankStreak <= 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blankStreak = 0

		// Decrease indent before leading closing braces/brackets
		leadDec := 0
		for k := 0; k < len(trimmed); k++ {
			c := trimmed[k]
			if c == '}' || c == ']' || c == ')' {
				leadDec++
			} else {
				break
			}
		}
		lineIndent := indent - leadDec
		if lineIndent < 0 {
			lineIndent = 0
		}
		if strings.HasPrefix(trimmed, "case ") || strings.HasPrefix(trimmed, "default:") {
			if lineIndent > 0 {
				lineIndent--
			}
		}

		out = append(out, strings.Repeat("  ", lineIndent)+trimmed)

		// Compute net delta on this line ignoring strings & comments
		delta, enteredBlockComment := computeJSLineIndentDelta(trimmed)
		if enteredBlockComment {
			inBlockComment = true
		}
		indent += delta
		if indent < 0 {
			indent = 0
		}
	}

	res := strings.TrimRight(strings.Join(out, "\n"), "\n")
	return res + "\n"
}

func computeJSLineIndentDelta(line string) (delta int, unclosedComment bool) {
	n := len(line)
	for i := 0; i < n; i++ {
		ch := line[i]
		if ch == '/' && i+1 < n && line[i+1] == '/' {
			break
		}
		if ch == '/' && i+1 < n && line[i+1] == '*' {
			end := strings.Index(line[i+2:], "*/")
			if end < 0 {
				return delta, true
			}
			i += 2 + end + 1
			continue
		}
		if ch == '"' || ch == '\'' || ch == '`' {
			q := ch
			i++
			for i < n {
				if line[i] == '\\' {
					i += 2
					continue
				}
				if line[i] == q {
					break
				}
				i++
			}
			continue
		}
		switch ch {
		case '{', '[', '(':
			delta++
		case '}', ']', ')':
			delta--
		}
	}
	return delta, false
}
