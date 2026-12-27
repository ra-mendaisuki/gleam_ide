package langsupport

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gleam-ide/internal/gleam"
	"gleam-ide/internal/procutil"
)

var (
	reErlModuleAttr    = regexp.MustCompile(`^\s*-module\s*\(\s*('?[A-Za-z0-9_@]+'?)\s*\)\s*\.`)
	reErlBehaviourAttr = regexp.MustCompile(`^\s*-behaviou?r\s*\(\s*('?[A-Za-z0-9_@]+'?)\s*\)\s*\.`)
	reErlExportBlock   = regexp.MustCompile(`-export\s*\(\s*\[([^\]]*)\]\s*\)\s*\.`)
	reErlExportItem    = regexp.MustCompile(`('?[A-Za-z_][A-Za-z0-9_@]*'?)\s*/\s*(\d+)`)
	reErlRecordAttr    = regexp.MustCompile(`^\s*-record\s*\(\s*('?[A-Za-z_][A-Za-z0-9_@]*'?)`)
	reErlDefineAttr    = regexp.MustCompile(`^\s*-define\s*\(\s*([A-Za-z_][A-Za-z0-9_@]*)`)
	reErlTypeSpecAttr  = regexp.MustCompile(`^\s*-(type|opaque|spec)\s+([A-Za-z_][A-Za-z0-9_@]*)`)
	reErlFnClauseStart = regexp.MustCompile(`^([a-z][A-Za-z0-9_@]*|'[^']+')\s*\((.*)$`)
	reErlVarToken      = regexp.MustCompile(`\b([A-Z_][A-Za-z0-9_@]*)\b`)
	reErlLocalCall     = regexp.MustCompile(`\b([a-z][A-Za-z0-9_@]*)\s*\(`)
	reErlFunRef        = regexp.MustCompile(`\bfun\s+([a-z][A-Za-z0-9_@]*)\s*/\s*(\d+)`)
	reErlcDiagLine     = regexp.MustCompile(`:(\d+):(?:\d+:)?\s*(Warning:\s*)?(.+)$`)
)

type erlOpenDelim struct {
	tok  string
	line int
	col  int
}

type erlClauseDef struct {
	name    string
	arity   int
	params  string
	line    int
	endLine int
	doc     string
}

// AnalyzeErlang performs Erlang/OTP lexical & block-delimiter syntax verification,
// module/export/arity/unused-variable/unused-function linting, Gleam BEAM FFI cross-checking,
// symbol extraction, and optional `erlc` compiler validation when Erlang/OTP is installed.
func AnalyzeErlang(filePath, src string, pa *gleam.ProjectAnalysis, erlcBin string) FileAnalysis {
	normPath := filepath.ToSlash(filePath)
	lower := strings.ToLower(normPath)
	isHeader := strings.HasSuffix(lower, ".hrl")
	isAppTerm := strings.HasSuffix(lower, ".app") || strings.HasSuffix(lower, ".app.src")
	expectedMod := strings.TrimSuffix(filepath.Base(normPath), filepath.Ext(normPath))

	modKind := "Erlang/OTP Module (.erl)"
	if isHeader {
		modKind = "Erlang Header (.hrl)"
	} else if isAppTerm {
		modKind = "OTP Application Resource (.app)"
	}

	res := FileAnalysis{
		Language:    "erlang",
		ModuleKind:  modKind,
		ModuleName:  expectedMod,
		ValidSyntax: true,
		Engine:      "Gleam Studio Built-in Erlang/OTP Analyzer",
		Imports:     []string{},
		Behaviours:  []string{},
		Symbols:     []SymbolItem{},
		FFILinks:    []FFILink{},
		Diagnostics: []gleam.Diagnostic{},
	}

	cleanSrc := strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(cleanSrc, "\n")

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

	// 1. Character-level Erlang Lexer & Block/Bracket Balance Scanner
	// Masks comments, strings, and quoted atoms so regex checks never trigger inside strings/comments!
	maskedBuf := []byte(cleanSrc)
	maskRange := func(start, end int) {
		for k := start; k < end && k < len(maskedBuf); k++ {
			if maskedBuf[k] != '\n' {
				maskedBuf[k] = ' '
			}
		}
	}

	var stack []erlOpenDelim
	lineNum, colNum := 1, 1
	n := len(cleanSrc)
	i := 0
	exportAll := false

	for i < n {
		ch := cleanSrc[i]
		if ch == '\n' {
			lineNum++
			colNum = 1
			i++
			continue
		}

		// % Line comment
		if ch == '%' {
			start := i
			for i < n && cleanSrc[i] != '\n' {
				i++
				colNum++
			}
			maskRange(start, i)
			continue
		}

		// Character literal: $a, $\n, $\x{...}
		if ch == '$' && i+1 < n {
			start := i
			if cleanSrc[i+1] == '\\' && i+2 < n {
				i += 3
				colNum += 3
			} else {
				i += 2
				colNum += 2
			}
			maskRange(start, i)
			continue
		}

		// String "..." or Quoted Atom '...'
		if ch == '"' || ch == '\'' {
			quote := ch
			sLine, sCol := lineNum, colNum
			startContent := i + 1
			i++
			colNum++
			closed := false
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
				if c == quote {
					if quote == '"' {
						maskRange(startContent, i)
					}
					i++
					colNum++
					closed = true
					break
				}
				i++
				colNum++
			}
			if !closed {
				maskRange(startContent, i)
				kindLabel := "文字列リテラル (\")"
				if quote == '\'' {
					kindLabel = "クォート付きアトム (')"
				}
				addDiag(gleam.SeverityError, "ERL_UNCLOSED_QUOTE", fmt.Sprintf("Erlang の%sが閉じられていません。", kindLabel), makeSpan(sLine, sCol, sLine, sCol+1))
			}
			continue
		}

		// Bitstring / Binary << ... >>
		if ch == '<' && i+1 < n && cleanSrc[i+1] == '<' {
			stack = append(stack, erlOpenDelim{tok: "<<", line: lineNum, col: colNum})
			i += 2
			colNum += 2
			continue
		}
		if ch == '>' && i+1 < n && cleanSrc[i+1] == '>' {
			// Distinguish bitstring close `>>` from bit-shift `bsr` (Erlang uses `bsr`, never `>>` for shift!)
			if len(stack) > 0 && stack[len(stack)-1].tok == "<<" {
				stack = stack[:len(stack)-1]
			} else {
				addDiag(gleam.SeverityError, "ERL_BITSTRING_EXTRA", "対応する '<<' のないバイナリ閉じ記号 '>>' があります。", makeSpan(lineNum, colNum, lineNum, colNum+2))
			}
			i += 2
			colNum += 2
			continue
		}

		if ch == '(' || ch == '[' || ch == '{' {
			stack = append(stack, erlOpenDelim{tok: string(ch), line: lineNum, col: colNum})
			i++
			colNum++
			continue
		}
		if ch == ')' || ch == ']' || ch == '}' {
			want := "("
			if ch == ']' {
				want = "["
			} else if ch == '}' {
				want = "{"
			}
			if len(stack) == 0 {
				addDiag(gleam.SeverityError, "ERL_BRACKET_EXTRA", fmt.Sprintf("対応する開き括弧のない '%c' があります。", ch), makeSpan(lineNum, colNum, lineNum, colNum+1))
			} else {
				top := stack[len(stack)-1]
				if top.tok == want {
					stack = stack[:len(stack)-1]
				} else {
					addDiag(gleam.SeverityError, "ERL_BRACKET_MISMATCH", fmt.Sprintf("%d行%d列の '%s' が閉じられる前に '%c' が現れました。", top.line, top.col, top.tok, ch), makeSpan(lineNum, colNum, lineNum, colNum+1))
				}
			}
			i++
			colNum++
			continue
		}

		// Keyword block delimiters: case / if / receive / begin / try / fun(...) -> ... end
		if ch >= 'a' && ch <= 'z' && (i == 0 || !isErlAtomChar(cleanSrc[i-1])) {
			j := i + 1
			for j < n && isErlAtomChar(cleanSrc[j]) {
				j++
			}
			word := cleanSrc[i:j]
			wCol := colNum
			// Check preceding ':' (e.g. `erlang:end` isn't a block keyword)
			prevNonWS := prevNonSpaceChar(cleanSrc, i)
			if prevNonWS != ':' {
				switch word {
				case "case", "if", "receive", "begin", "try":
					stack = append(stack, erlOpenDelim{tok: word, line: lineNum, col: wCol})
				case "fun":
					// `fun Mod:Fun/Arity` or `fun Fun/Arity` does NOT have an `end`, whereas `fun(...) -> ... end` DOES!
					if isAnonymousFunWithEnd(cleanSrc, j) {
						stack = append(stack, erlOpenDelim{tok: "fun", line: lineNum, col: wCol})
					}
				case "end":
					if len(stack) == 0 {
						addDiag(gleam.SeverityError, "ERL_UNEXPECTED_END", "対応するブロック開始 (case / if / receive / begin / try / fun) のない 'end' があります。", makeSpan(lineNum, wCol, lineNum, wCol+3))
					} else {
						top := stack[len(stack)-1]
						if isErlBlockWord(top.tok) {
							stack = stack[:len(stack)-1]
						} else {
							addDiag(gleam.SeverityError, "ERL_END_MISMATCH", fmt.Sprintf("%d行%d列の '%s' が閉じられる前に 'end' が現れました。", top.line, top.col, top.tok), makeSpan(lineNum, wCol, lineNum, wCol+3))
						}
					}
				}
			}
			colNum += j - i
			i = j
			continue
		}

		i++
		colNum++
	}

	for _, unclosed := range stack {
		expect := "end"
		switch unclosed.tok {
		case "(":
			expect = ")"
		case "[":
			expect = "]"
		case "{":
			expect = "}"
		case "<<":
			expect = ">>"
		}
		addDiag(gleam.SeverityError, "ERL_UNCLOSED_DELIM", fmt.Sprintf("'%s' が閉じられていません ('%s' が必要です)。", unclosed.tok, expect), makeSpan(unclosed.line, unclosed.col, unclosed.line, unclosed.col+len(unclosed.tok)))
	}

	if isAppTerm {
		return res
	}

	maskedSrc := string(maskedBuf)
	maskedLines := strings.Split(maskedSrc, "\n")

	// 2. Collect Gleam @external(erlang, "mod", "fn") FFI references pointing to this Erlang module!
	ffiByTarget := map[string][]FFILink{}
	if pa != nil {
		for modName, mod := range pa.Modules {
			for _, fn := range mod.Functions {
				for _, ext := range fn.Externals {
					if ext.Target != "erlang" {
						continue
					}
					extModClean := strings.Trim(ext.Module, "'\"")
					if extModClean == expectedMod {
						key := fmt.Sprintf("%s/%d", ext.Function, len(fn.Params))
						ffiByTarget[key] = append(ffiByTarget[key], FFILink{
							GleamFile:     mod.File,
							GleamModule:   modName,
							GleamFunction: fn.Name,
							Arity:         len(fn.Params),
							TargetFunc:    key,
							Line:          fn.NameSpan.Start.Line,
						})
					}
				}
			}
		}
	}

	// 3. Parse Attributes (-module, -behaviour, -export, -record, -define, -spec/-type) & Function Clauses
	declaredMod := ""
	declaredModLine := 0
	if strings.Contains(maskedSrc, "export_all") {
		exportAll = true
	}

	type exportLoc struct {
		line int
		col  int
	}
	exports := map[string]exportLoc{}
	specsByFn := map[string]string{}

	// Multi-line -export([...]). extraction
	for _, loc := range reErlExportBlock.FindAllStringSubmatchIndex(maskedSrc, -1) {
		if len(loc) >= 4 {
			expLine := 1 + strings.Count(maskedSrc[:loc[0]], "\n")
			listBody := cleanSrc[loc[2]:loc[3]]
			for _, item := range reErlExportItem.FindAllStringSubmatch(listBody, -1) {
				fnName := strings.Trim(item[1], "'")
				arity, _ := strconv.Atoi(item[2])
				key := fmt.Sprintf("%s/%d", fnName, arity)
				exports[key] = exportLoc{line: expLine, col: 1}
			}
		}
	}

	var clauses []erlClauseDef
	pendingDoc := ""
	for idx, rawLine := range lines {
		ln := idx + 1
		mLine := maskedLines[idx]
		trimmedRaw := strings.TrimSpace(rawLine)
		trimmedMask := strings.TrimSpace(mLine)

		if strings.HasPrefix(trimmedRaw, "%") {
			docTxt := strings.TrimSpace(strings.TrimLeft(trimmedRaw, "%"))
			if docTxt != "" {
				if pendingDoc != "" {
					pendingDoc += " "
				}
				pendingDoc += docTxt
			}
			continue
		}
		if trimmedMask == "" {
			pendingDoc = ""
			continue
		}

		// Attributes starting at top-level `-...`
		if strings.HasPrefix(trimmedMask, "-") {
			if m := reErlModuleAttr.FindStringSubmatch(trimmedRaw); len(m) == 2 {
				declaredMod = strings.Trim(m[1], "'")
				declaredModLine = ln
				res.ModuleName = declaredMod
				res.Symbols = append(res.Symbols, SymbolItem{
					Name:      declaredMod,
					Kind:      "module",
					Signature: fmt.Sprintf("-module(%s).", declaredMod),
					Exported:  true,
					Line:      ln,
					EndLine:   ln,
					Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
				})
				if !isHeader && declaredMod != expectedMod {
					colStart := strings.Index(rawLine, m[1]) + 1
					if colStart < 1 {
						colStart = 1
					}
					sp := makeSpan(ln, colStart, ln, colStart+len(m[1]))
					addDiag(
						gleam.SeverityError,
						"ERL_MODULE_MISMATCH",
						fmt.Sprintf("-module(%s) のモジュール名がファイル名 '%s.erl' と一致していません（BEAM ローダーはファイル名と同じモジュール名を要求します）。", declaredMod, expectedMod),
						sp,
						gleam.QuickFix{Title: fmt.Sprintf("-module(%s) に修正", expectedMod), Span: sp, Replacement: expectedMod},
					)
				}
			} else if m := reErlBehaviourAttr.FindStringSubmatch(trimmedRaw); len(m) == 2 {
				beh := strings.Trim(m[1], "'")
				res.Behaviours = append(res.Behaviours, beh)
				res.ModuleKind = fmt.Sprintf("OTP %s Module (.erl)", beh)
			} else if m := reErlRecordAttr.FindStringSubmatch(trimmedRaw); len(m) == 2 {
				recName := strings.Trim(m[1], "'")
				res.Symbols = append(res.Symbols, SymbolItem{
					Name:      "#" + recName,
					Kind:      "record",
					Signature: fmt.Sprintf("-record(%s, {...})", recName),
					Exported:  isHeader,
					Doc:       pendingDoc,
					Line:      ln,
					EndLine:   ln,
					Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
				})
			} else if m := reErlDefineAttr.FindStringSubmatch(trimmedRaw); len(m) == 2 {
				macName := m[1]
				res.Symbols = append(res.Symbols, SymbolItem{
					Name:      "?" + macName,
					Kind:      "macro",
					Signature: fmt.Sprintf("-define(%s, ...)", macName),
					Exported:  isHeader,
					Doc:       pendingDoc,
					Line:      ln,
					EndLine:   ln,
					Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
				})
			} else if m := reErlTypeSpecAttr.FindStringSubmatch(trimmedRaw); len(m) == 3 {
				if m[1] == "spec" {
					specsByFn[m[2]] = strings.TrimSpace(trimmedRaw)
				} else {
					res.Symbols = append(res.Symbols, SymbolItem{
						Name:      m[2],
						Kind:      "type",
						Signature: trimmedRaw,
						Exported:  true,
						Line:      ln,
						EndLine:   ln,
						Span:      makeSpan(ln, 1, ln, len(rawLine)+1),
					})
				}
			}
			pendingDoc = ""
			continue
		}

		// Top-level Function Clause Start (column 0 / unindented atom followed by `(...)` and `->`)
		if len(rawLine) > 0 && rawLine[0] != ' ' && rawLine[0] != '\t' {
			if m := reErlFnClauseStart.FindStringSubmatch(mLine); len(m) == 3 {
				// Gather parameter list up to matching ')' across 1..6 lines
				joinedMask := mLine
				joinedRaw := rawLine
				endHdrLn := ln
				for k := idx + 1; k < len(lines) && k <= idx+6 && !strings.Contains(joinedMask, "->"); k++ {
					joinedMask += " " + maskedLines[k]
					joinedRaw += " " + strings.TrimSpace(lines[k])
					endHdrLn = k + 1
				}
				if strings.Contains(joinedMask, "->") {
					fnName := strings.Trim(strings.TrimSpace(strings.SplitN(joinedRaw, "(", 2)[0]), "'")
					paramsRaw := extractParenArgs(joinedRaw)
					paramsMask := extractParenArgs(joinedMask)
					arity := countErlangParams(paramsMask)
					clauses = append(clauses, erlClauseDef{
						name:    fnName,
						arity:   arity,
						params:  paramsRaw,
						line:    ln,
						endLine: endHdrLn,
						doc:     pendingDoc,
					})
					pendingDoc = ""
				}
			}
		}
	}

	if !isHeader && len(lines) > 0 && strings.TrimSpace(maskedSrc) != "" && declaredMod == "" {
		addDiag(
			gleam.SeverityWarning,
			"ERL_MISSING_MODULE",
			fmt.Sprintf("ファイルの先頭に '-module(%s).' 属性がありません。Erlang モジュールには -module 宣言が必要です。", expectedMod),
			makeSpan(1, 1, 1, 2),
			gleam.QuickFix{
				Title:       fmt.Sprintf("先頭に -module(%s). を追加", expectedMod),
				Span:        makeSpan(1, 1, 1, 1),
				Replacement: fmt.Sprintf("-module(%s). ", expectedMod),
			},
		)
	}
	_ = declaredModLine

	// Check that last non-empty masked token in a non-empty .erl file ends with '.'
	trimmedWhole := strings.TrimSpace(maskedSrc)
	if !isHeader && trimmedWhole != "" && !strings.HasSuffix(trimmedWhole, ".") {
		lastLn := len(lines)
		for lastLn > 1 && strings.TrimSpace(maskedLines[lastLn-1]) == "" {
			lastLn--
		}
		addDiag(
			gleam.SeverityError,
			"ERL_MISSING_DOT",
			"Erlang の関数または属性の末尾がピリオド '.' で終わっていません（節の区切りは ';'、関数の終端は '.' です）。",
			makeSpan(lastLn, 1, lastLn, len(lines[lastLn-1])+1),
		)
	}

	// 4. Aggregate Function Definitions, Check Singleton Unused Variables, Undefined Exports & Unused Local Functions
	type fnSummary struct {
		key      string
		name     string
		arity    int
		params   string
		line     int
		endLine  int
		clauses  int
		doc      string
		exported bool
	}
	definedFns := map[string]*fnSummary{}
	var fnOrder []string

	for cIdx, cl := range clauses {
		clauseEndLn := len(lines)
		if cIdx+1 < len(clauses) {
			clauseEndLn = clauses[cIdx+1].line - 1
		}
		key := fmt.Sprintf("%s/%d", cl.name, cl.arity)
		if existing, ok := definedFns[key]; ok {
			existing.clauses++
			existing.endLine = clauseEndLn
		} else {
			isExp := exportAll
			if _, ok := exports[key]; ok {
				isExp = true
			}
			definedFns[key] = &fnSummary{
				key:      key,
				name:     cl.name,
				arity:    cl.arity,
				params:   cl.params,
				line:     cl.line,
				endLine:  clauseEndLn,
				clauses:  1,
				doc:      cl.doc,
				exported: isExp,
			}
			fnOrder = append(fnOrder, key)
		}

		// Singleton / unused variable lint within this clause [cl.line .. clauseEndLn]
		// Stop before any subsequent attribute `-spec` / `-compile` between functions
		actualEnd := clauseEndLn
		for k := cl.line; k <= clauseEndLn; k++ {
			tm := strings.TrimSpace(maskedLines[k-1])
			if k > cl.line && strings.HasPrefix(tm, "-") && len(lines[k-1]) > 0 && lines[k-1][0] == '-' {
				actualEnd = k - 1
				break
			}
		}

		type varOcc struct {
			count int
			line  int
			col   int
		}
		varCounts := map[string]*varOcc{}
		var varNames []string
		for k := cl.line; k <= actualEnd; k++ {
			mRow := maskedLines[k-1]
			// Remove ?MACRO tokens so uppercase macro names are NOT counted as variables!
			cleanedRow := stripMacroTokens(mRow)
			for _, vLoc := range reErlVarToken.FindAllStringIndex(cleanedRow, -1) {
				vName := cleanedRow[vLoc[0]:vLoc[1]]
				if strings.HasPrefix(vName, "_") {
					continue
				}
				if occ, exists := varCounts[vName]; exists {
					occ.count++
				} else {
					varCounts[vName] = &varOcc{count: 1, line: k, col: vLoc[0] + 1}
					varNames = append(varNames, vName)
				}
			}
		}
		for _, vName := range varNames {
			occ := varCounts[vName]
			if occ.count == 1 {
				sp := makeSpan(occ.line, occ.col, occ.line, occ.col+len(vName))
				addDiag(
					gleam.SeverityWarning,
					"ERL_UNUSED_VAR",
					fmt.Sprintf("変数 '%s' が一度しか参照されていません（未使用変数の場合は '_%s' のように先頭に '_' を付けてください）。", vName, vName),
					sp,
					gleam.QuickFix{Title: fmt.Sprintf("'_%s' に変更", vName), Span: sp, Replacement: "_" + vName},
				)
			}
		}
	}

	res.ExportsCount = len(exports)
	res.FuncsCount = len(definedFns)

	// Check undefined exports in `-export([...]).`
	for expKey, loc := range exports {
		if _, ok := definedFns[expKey]; !ok {
			addDiag(
				gleam.SeverityError,
				"ERL_UNDEFINED_EXPORT",
				fmt.Sprintf("-export([%s]) で公開宣言されていますが、関数 '%s' の実装が見つかりません。", expKey, expKey),
				makeSpan(loc.line, 1, loc.line, len(lines[loc.line-1])+1),
			)
		}
	}

	// Collect local function calls & `fun name/arity` references to detect unused private functions
	calledNames := map[string]int{}
	for _, m := range reErlLocalCall.FindAllStringSubmatch(maskedSrc, -1) {
		calledNames[m[1]]++
	}
	for _, m := range reErlFunRef.FindAllStringSubmatch(maskedSrc, -1) {
		calledNames[m[1]] += 2
	}

	//OTP standard callbacks that may be exported via behaviour or optional callbacks
	for _, key := range fnOrder {
		fn := definedFns[key]
		spec := specsByFn[fn.name]
		sig := fmt.Sprintf("%s(%s) -> ... [%s]", fn.name, fn.params, fn.key)
		if spec != "" {
			sig = spec
		}
		res.Symbols = append(res.Symbols, SymbolItem{
			Name:      fn.key,
			Kind:      "function",
			Signature: sig,
			Arity:     fn.arity,
			Exported:  fn.exported,
			Clauses:   fn.clauses,
			Doc:       fn.doc,
			FFILinks:  formatFFILinkBadges(ffiByTarget[fn.key]),
			Line:      fn.line,
			EndLine:   fn.endLine,
			Span:      makeSpan(fn.line, 1, fn.line, len(lines[fn.line-1])+1),
		})

		// Note: each clause header `foo(...)` matches `reErlLocalCall` once per clause (`fn.clauses`),
		// so a private function is never called if `calledNames[fn.name] <= fn.clauses`!
		if !isHeader && !fn.exported && calledNames[fn.name] <= fn.clauses {
			addDiag(
				gleam.SeverityWarning,
				"ERL_UNUSED_FUNCTION",
				fmt.Sprintf("ローカル関数 '%s' は -export に含まれておらず、モジュール内からも呼び出されていません。", fn.key),
				makeSpan(fn.line, 1, fn.line, len(fn.name)+1),
			)
		}
	}

	// 5. Verify Gleam @external(erlang, ...) bindings against Erlang `-export([...])`!
	var ffiKeys []string
	for k := range ffiByTarget {
		ffiKeys = append(ffiKeys, k)
	}
	sort.Strings(ffiKeys)
	for _, targetKey := range ffiKeys {
		links := ffiByTarget[targetKey]
		fnDef, defExists := definedFns[targetKey]
		isExported := exportAll || (defExists && fnDef.exported)
		for _, lk := range links {
			lk.FoundInTarget = isExported
			res.FFILinks = append(res.FFILinks, lk)
			if !isExported {
				msg := fmt.Sprintf("Gleam モジュール '%s.%s' (%s:%d) が @external(erlang, %q, ...) で '%s' を参照していますが、このモジュールから -export([%s]) されていません。", lk.GleamModule, lk.GleamFunction, lk.GleamFile, lk.Line, expectedMod, targetKey, targetKey)
				if defExists && !fnDef.exported {
					msg = fmt.Sprintf("関数 '%s' は定義されていますが -export([%s]) に追加されていないため、Gleam の '%s.%s' から呼び出せません。", targetKey, targetKey, lk.GleamModule, lk.GleamFunction)
				}
				targetLine := 1
				if defExists {
					targetLine = fnDef.line
				}
				addDiag(gleam.SeverityError, "ERL_FFI_MISSING_EXPORT", msg, makeSpan(targetLine, 1, targetLine, 2))
			}
		}
	}

	// 6. Optional Real `erlc` Compiler Verification (when Erlang/OTP `erlc` is installed and built-in scan has 0 syntax errors)
	if !isHeader && res.ErrorCount == 0 && erlcBin != "" && declaredMod == expectedMod {
		res.Engine = "Gleam Studio Erlang Linter + Erlang/OTP erlc"
		for _, ed := range runErlcSyntaxCheck(erlcBin, expectedMod, cleanSrc, normPath) {
			// Avoid duplicating unused-var/unused-fn warnings already caught with Quick Fixes above
			if ed.Severity == gleam.SeverityWarning && (strings.Contains(ed.Message, "is unused") || strings.Contains(ed.Message, "unused")) {
				continue
			}
			addDiag(ed.Severity, ed.Code, ed.Message, ed.Span)
		}
	}

	return res
}

func runErlcSyntaxCheck(erlcBin, modName, src, normPath string) []gleam.Diagnostic {
	tmpDir, err := os.MkdirTemp("", "gleam_ide_erlc_*")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(tmpDir)

	tmpErl := filepath.Join(tmpDir, modName+".erl")
	if err := os.WriteFile(tmpErl, []byte(src), 0600); err != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	cmd := procutil.CommandContext(ctx, erlcBin, "-W1", "-o", tmpDir, tmpErl)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	_ = cmd.Run()

	var diags []gleam.Diagnostic
	for _, ln := range strings.Split(strings.ReplaceAll(out.String(), "\r\n", "\n"), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if m := reErlcDiagLine.FindStringSubmatch(ln); len(m) == 4 {
			lineNo, _ := strconv.Atoi(m[1])
			if lineNo < 1 {
				lineNo = 1
			}
			sev := gleam.SeverityError
			code := "ERLC_ERROR"
			if strings.TrimSpace(m[2]) != "" {
				sev = gleam.SeverityWarning
				code = "ERLC_WARN"
			}
			diags = append(diags, gleam.Diagnostic{
				File:     normPath,
				Span:     makeSpan(lineNo, 1, lineNo, 2),
				Severity: sev,
				Code:     code,
				Message:  strings.TrimSpace(m[3]),
			})
		}
	}
	return diags
}

func isErlAtomChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '@'
}

func isErlBlockWord(tok string) bool {
	switch tok {
	case "case", "if", "receive", "begin", "try", "fun":
		return true
	}
	return false
}

func prevNonSpaceChar(src string, idx int) byte {
	for k := idx - 1; k >= 0; k-- {
		c := src[k]
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			return c
		}
	}
	return 0
}

// isAnonymousFunWithEnd distinguishes `fun(X) -> X + 1 end` or `fun Loop(X) -> ... end` (which require `end`)
// from function references `fun lists:map/2` or `fun local_fn/1` (which do NOT have `end`).
func isAnonymousFunWithEnd(src string, afterFunIdx int) bool {
	k := afterFunIdx
	n := len(src)
	for k < n && (src[k] == ' ' || src[k] == '\t' || src[k] == '\r' || src[k] == '\n') {
		k++
	}
	if k >= n {
		return false
	}
	if src[k] == '(' {
		return true
	}
	// Named anonymous fun in OTP 17+: `fun Fact(N) -> ... end` (starts with Uppercase variable!)
	if src[k] >= 'A' && src[k] <= 'Z' {
		for k < n && isErlAtomChar(src[k]) {
			k++
		}
		for k < n && (src[k] == ' ' || src[k] == '\t') {
			k++
		}
		return k < n && src[k] == '('
	}
	return false
}

func stripMacroTokens(maskedLine string) string {
	b := []byte(maskedLine)
	for i := 0; i < len(b); i++ {
		if b[i] == '?' {
			b[i] = ' '
			j := i + 1
			for j < len(b) && (b[j] == ' ' || b[j] == '\t') {
				j++
			}
			for j < len(b) && isErlAtomChar(b[j]) {
				b[j] = ' '
				j++
			}
			i = j - 1
		}
	}
	return string(b)
}

func extractParenArgs(hdr string) string {
	open := strings.IndexByte(hdr, '(')
	if open < 0 {
		return ""
	}
	depth := 0
	for i := open; i < len(hdr); i++ {
		if hdr[i] == '(' {
			depth++
		} else if hdr[i] == ')' {
			depth--
			if depth == 0 {
				return strings.TrimSpace(hdr[open+1 : i])
			}
		}
	}
	return ""
}

func countErlangParams(maskedArgs string) int {
	s := strings.TrimSpace(maskedArgs)
	if s == "" {
		return 0
	}
	depth := 0
	commas := 0
	for i := 0; i < len(s); i++ {
		if i+1 < len(s) && s[i] == '<' && s[i+1] == '<' {
			depth++
			i++
			continue
		}
		if i+1 < len(s) && s[i] == '>' && s[i+1] == '>' {
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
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

// FormatErlang formats Erlang/OTP source code cleanly with OTP-standard 4-space clause indentation
// and column-0 module attributes / function heads.
func FormatErlang(src string) string {
	clean := strings.ReplaceAll(src, "\r\n", "\n")
	rawLines := strings.Split(clean, "\n")
	var out []string
	blockDepth := 0
	inClauseBody := false
	blankStreak := 0

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			blankStreak++
			if blankStreak <= 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blankStreak = 0

		// Top-level comments (`%%`) stay at column 0 when outside a clause body
		if strings.HasPrefix(trimmed, "%") {
			if !inClauseBody && blockDepth == 0 {
				out = append(out, trimmed)
			} else {
				lvl := 1 + blockDepth
				out = append(out, strings.Repeat("    ", lvl)+trimmed)
			}
			continue
		}

		// Attributes `-module(...)`, `-export(...)`, `-spec ...` at column 0
		if !inClauseBody && blockDepth == 0 && strings.HasPrefix(trimmed, "-") {
			out = append(out, trimmed)
			continue
		}

		// Leading `end` / closing brackets reduce indent for this line
		lineBlock := blockDepth
		if strings.HasPrefix(trimmed, "end") && (len(trimmed) == 3 || !isErlAtomChar(trimmed[3])) {
			if lineBlock > 0 {
				lineBlock--
			}
		}

		isTopFnHead := !inClauseBody && blockDepth == 0 && reErlFnClauseStart.MatchString(trimmed)
		if isTopFnHead {
			out = append(out, trimmed)
			codeOnly := stripErlCommentAndStrings(trimmed)
			if strings.Contains(codeOnly, "->") && !strings.HasSuffix(strings.TrimSpace(codeOnly), ".") {
				inClauseBody = true
			}
		} else {
			lvl := lineBlock
			if inClauseBody {
				lvl++
			}
			if lvl < 0 {
				lvl = 0
			}
			out = append(out, strings.Repeat("    ", lvl)+trimmed)
		}

		// Update blockDepth and inClauseBody based on code tokens on this line
		codeOnly := strings.TrimSpace(stripErlCommentAndStrings(trimmed))
		blockDepth += computeErlBlockDelta(codeOnly)
		if blockDepth < 0 {
			blockDepth = 0
		}
		if blockDepth == 0 {
			if strings.HasSuffix(codeOnly, ".") {
				inClauseBody = false
			} else if inClauseBody && strings.HasSuffix(codeOnly, ";") {
				// Next line may be the next top-level function clause head if it matches `name(...) ->`!
				inClauseBody = false
			} else if !inClauseBody && strings.Contains(codeOnly, "->") && !strings.HasPrefix(trimmed, "-") {
				inClauseBody = true
			}
		}
	}

	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

func stripErlCommentAndStrings(line string) string {
	var b strings.Builder
	n := len(line)
	for i := 0; i < n; i++ {
		c := line[i]
		if c == '%' {
			break
		}
		if c == '"' || c == '\'' {
			q := c
			b.WriteByte(q)
			i++
			for i < n {
				if line[i] == '\\' {
					i += 2
					continue
				}
				if line[i] == q {
					b.WriteByte(q)
					break
				}
				i++
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func computeErlBlockDelta(codeLine string) int {
	delta := 0
	n := len(codeLine)
	for i := 0; i < n; i++ {
		c := codeLine[i]
		if c >= 'a' && c <= 'z' && (i == 0 || !isErlAtomChar(codeLine[i-1])) {
			j := i + 1
			for j < n && isErlAtomChar(codeLine[j]) {
				j++
			}
			word := codeLine[i:j]
			if prevNonSpaceChar(codeLine, i) != ':' {
				switch word {
				case "case", "if", "receive", "begin", "try":
					delta++
				case "fun":
					if isAnonymousFunWithEnd(codeLine, j) {
						delta++
					}
				case "end":
					delta--
				}
			}
			i = j - 1
		}
	}
	return delta
}
