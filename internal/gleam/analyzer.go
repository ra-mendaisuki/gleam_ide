package gleam

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// SymbolKind classifies symbols for Outline, Completion, and Workspace Symbol Search.
type SymbolKind string

const (
	SymbolFunction    SymbolKind = "function"
	SymbolType        SymbolKind = "type"
	SymbolConstructor SymbolKind = "constructor"
	SymbolConst       SymbolKind = "constant"
	SymbolVariable    SymbolKind = "variable"
	SymbolModule      SymbolKind = "module"
	SymbolParam       SymbolKind = "parameter"
	SymbolKeyword     SymbolKind = "keyword"
	SymbolSnippet     SymbolKind = "snippet"
	SymbolField       SymbolKind = "field"
)

// SymbolInfo represents an indexed declaration or local binding.
type SymbolInfo struct {
	Name          string         `json:"name"`
	Kind          SymbolKind     `json:"kind"`
	Module        string         `json:"module"`
	File          string         `json:"file"`
	Signature     string         `json:"signature"`
	Type          string         `json:"type"`
	Docs          string         `json:"docs,omitempty"`
	Public        bool           `json:"public"`
	Deprecated    string         `json:"deprecated,omitempty"`
	TargetSupport string         `json:"targetSupport"` // "universal", "erlang", "javascript"
	Span          Span           `json:"span"`
	NameSpan      Span           `json:"nameSpan"`
	Children      []SymbolInfo   `json:"children,omitempty"`
}

// CompletionItem represents an IntelliSense suggestion.
type CompletionItem struct {
	Label         string     `json:"label"`
	Kind          SymbolKind `json:"kind"`
	Detail        string     `json:"detail"`
	Documentation string     `json:"documentation,omitempty"`
	InsertText    string     `json:"insertText"`
	TargetSupport string     `json:"targetSupport,omitempty"`
	SortPriority  int        `json:"sortPriority"`
}

// HoverInfo represents rich hover tooltip data at a source cursor location.
type HoverInfo struct {
	Symbol        string `json:"symbol"`
	Kind          string `json:"kind"`
	Signature     string `json:"signature"`
	InferredType  string `json:"inferredType,omitempty"`
	Documentation string `json:"documentation,omitempty"`
	TargetSupport string `json:"targetSupport"`
	DefinedIn     string `json:"definedIn,omitempty"`
	DefLine       int    `json:"defLine,omitempty"`
	Span          Span   `json:"span"`
}

// Location represents a file + span location for Go-to-Definition and Find-References.
type Location struct {
	File    string `json:"file"`
	Span    Span   `json:"span"`
	Preview string `json:"preview,omitempty"`
}

// TextEdit represents a range replacement in a specific file.
type TextEdit struct {
	File        string `json:"file"`
	Span        Span   `json:"span"`
	Replacement string `json:"replacement"`
}

// TargetCompatSummary summarizes cross-target compatibility across the project.
type TargetCompatSummary struct {
	ActiveTarget      TargetMode         `json:"activeTarget"`
	BeamReady         bool               `json:"beamReady"`
	JavaScriptReady   bool               `json:"javascriptReady"`
	UniversalCount    int                `json:"universalCount"`
	BeamOnlyCount     int                `json:"beamOnlyCount"`
	JSOnlyCount       int                `json:"jsOnlyCount"`
	FunctionBreakdown []FnTargetCompat   `json:"functionBreakdown"`
}

type FnTargetCompat struct {
	Module        string `json:"module"`
	File          string `json:"file"`
	Function      string `json:"function"`
	Line          int    `json:"line"`
	Support       string `json:"support"` // "universal", "erlang", "javascript"
	HasBeamExt    bool   `json:"hasBeamExt"`
	HasJSExt      bool   `json:"hasJsExt"`
	HasGleamBody  bool   `json:"hasGleamBody"`
}

// StdlibModule describes a built-in Gleam standard library / OTP / JS package module.
type StdlibModule struct {
	Path          string
	TargetSupport string // "universal", "erlang", "javascript"
	Docs          string
	Functions     map[string]SymbolInfo
	Types         map[string]SymbolInfo
}

var stdlibRegistry = buildStdlibRegistry()

func buildStdlibRegistry() map[string]*StdlibModule {
	reg := map[string]*StdlibModule{}
	addMod := func(path, target, docs string) *StdlibModule {
		m := &StdlibModule{
			Path:          path,
			TargetSupport: target,
			Docs:          docs,
			Functions:     map[string]SymbolInfo{},
			Types:         map[string]SymbolInfo{},
		}
		reg[path] = m
		return m
	}
	addFn := func(m *StdlibModule, name, sig, retType, docs string) {
		m.Functions[name] = SymbolInfo{
			Name:          name,
			Kind:          SymbolFunction,
			Module:        m.Path,
			Signature:     sig,
			Type:          retType,
			Docs:          docs,
			Public:        true,
			TargetSupport: m.TargetSupport,
		}
	}

	ioMod := addMod("gleam/io", "universal", "Standard input/output printing utilities for both BEAM and JavaScript.")
	addFn(ioMod, "println", "pub fn println(string: String) -> Nil", "Nil", "Writes a string to standard output with a trailing newline.")
	addFn(ioMod, "print", "pub fn print(string: String) -> Nil", "Nil", "Writes a string to standard output without appending a newline.")
	addFn(ioMod, "println_error", "pub fn println_error(string: String) -> Nil", "Nil", "Writes a string to standard error with a newline.")
	addFn(ioMod, "debug", "pub fn debug(term: a) -> a", "a", "Prints a debug representation of any value and returns it unchanged.")

	intMod := addMod("gleam/int", "universal", "Functions for working with Gleam Int values.")
	addFn(intMod, "to_string", "pub fn to_string(x: Int) -> String", "String", "Formats an integer as a base-10 string.")
	addFn(intMod, "parse", "pub fn parse(string: String) -> Result(Int, Nil)", "Result(Int, Nil)", "Parses a base-10 integer string.")
	addFn(intMod, "to_float", "pub fn to_float(x: Int) -> Float", "Float", "Converts an Int to a Float.")
	addFn(intMod, "max", "pub fn max(a: Int, b: Int) -> Int", "Int", "Returns the larger of two integers.")
	addFn(intMod, "min", "pub fn min(a: Int, b: Int) -> Int", "Int", "Returns the smaller of two integers.")
	addFn(intMod, "clamp", "pub fn clamp(x: Int, min min_bound: Int, max max_bound: Int) -> Int", "Int", "Restricts an integer within [min, max].")
	addFn(intMod, "absolute_value", "pub fn absolute_value(x: Int) -> Int", "Int", "Returns the absolute value of an integer.")
	addFn(intMod, "sum", "pub fn sum(numbers: List(Int)) -> Int", "Int", "Sums a list of integers.")
	addFn(intMod, "product", "pub fn product(numbers: List(Int)) -> Int", "Int", "Multiplies a list of integers.")
	addFn(intMod, "is_even", "pub fn is_even(x: Int) -> Bool", "Bool", "Returns True if x is divisible by 2.")
	addFn(intMod, "is_odd", "pub fn is_odd(x: Int) -> Bool", "Bool", "Returns True if x is odd.")
	addFn(intMod, "power", "pub fn power(base: Int, of exponent: Float) -> Result(Float, Nil)", "Result(Float, Nil)", "Raises base to exponent.")
	addFn(intMod, "random", "pub fn random(max: Int) -> Int", "Int", "Generates a random integer in [0, max).")

	floatMod := addMod("gleam/float", "universal", "Functions for working with 64-bit IEEE floating point numbers.")
	addFn(floatMod, "to_string", "pub fn to_string(x: Float) -> String", "String", "Formats a Float as a String.")
	addFn(floatMod, "parse", "pub fn parse(string: String) -> Result(Float, Nil)", "Result(Float, Nil)", "Parses a Float from a String.")
	addFn(floatMod, "round", "pub fn round(x: Float) -> Int", "Int", "Rounds a Float to the nearest Int.")
	addFn(floatMod, "truncate", "pub fn truncate(x: Float) -> Int", "Int", "Truncates a Float toward zero.")
	addFn(floatMod, "ceiling", "pub fn ceiling(x: Float) -> Float", "Float", "Smallest integral Float >= x.")
	addFn(floatMod, "floor", "pub fn floor(x: Float) -> Float", "Float", "Largest integral Float <= x.")
	addFn(floatMod, "clamp", "pub fn clamp(x: Float, min: Float, max: Float) -> Float", "Float", "Clamps a Float between min and max.")

	strMod := addMod("gleam/string", "universal", "UTF-8 string manipulation functions.")
	addFn(strMod, "length", "pub fn length(string: String) -> Int", "Int", "Counts grapheme clusters in a String.")
	addFn(strMod, "uppercase", "pub fn uppercase(string: String) -> String", "String", "Converts all characters to uppercase.")
	addFn(strMod, "lowercase", "pub fn lowercase(string: String) -> String", "String", "Converts all characters to lowercase.")
	addFn(strMod, "trim", "pub fn trim(string: String) -> String", "String", "Removes leading and trailing whitespace.")
	addFn(strMod, "split", "pub fn split(x: String, on substring: String) -> List(String)", "List(String)", "Splits a string on a delimiter.")
	addFn(strMod, "join", "pub fn join(strings: List(String), with separator: String) -> String", "String", "Joins a list of strings using a separator.")
	addFn(strMod, "replace", "pub fn replace(in string: String, each pattern: String, with substitute: String) -> String", "String", "Replaces all occurrences of pattern.")
	addFn(strMod, "contains", "pub fn contains(does haystack: String, contain needle: String) -> Bool", "Bool", "Checks if haystack contains needle.")
	addFn(strMod, "starts_with", "pub fn starts_with(string: String, prefix: String) -> Bool", "Bool", "Checks if string begins with prefix.")
	addFn(strMod, "ends_with", "pub fn ends_with(string: String, suffix: String) -> Bool", "Bool", "Checks if string ends with suffix.")
	addFn(strMod, "repeat", "pub fn repeat(string: String, times count: Int) -> String", "String", "Repeats string count times.")
	addFn(strMod, "reverse", "pub fn reverse(string: String) -> String", "String", "Reverses a string.")
	addFn(strMod, "inspect", "pub fn inspect(term: a) -> String", "String", "Returns a Gleam-syntax debug string of any value.")
	addFn(strMod, "append", "pub fn append(to first: String, suffix second: String) -> String", "String", "Appends second string onto first.")
	addFn(strMod, "pad_start", "pub fn pad_start(string: String, to size: Int, with pad: String) -> String", "String", "Pads start of string to target length.")
	addFn(strMod, "pad_end", "pub fn pad_end(string: String, to size: Int, with pad: String) -> String", "String", "Pads end of string to target length.")

	listMod := addMod("gleam/list", "universal", "Immutable singly-linked list operations.")
	addFn(listMod, "map", "pub fn map(list: List(a), with fun: fn(a) -> b) -> List(b)", "List(b)", "Transforms each element of a list with fun.")
	addFn(listMod, "filter", "pub fn filter(list: List(a), keeping predicate: fn(a) -> Bool) -> List(a)", "List(a)", "Keeps elements where predicate returns True.")
	addFn(listMod, "fold", "pub fn fold(over list: List(a), from initial: acc, with fun: fn(acc, a) -> acc) -> acc", "acc", "Reduces a list from left to right.")
	addFn(listMod, "each", "pub fn each(list: List(a), f: fn(a) -> b) -> Nil", "Nil", "Runs a side-effecting function on every list element.")
	addFn(listMod, "length", "pub fn length(of list: List(a)) -> Int", "Int", "Counts elements in a list.")
	addFn(listMod, "reverse", "pub fn reverse(list: List(a)) -> List(a)", "List(a)", "Returns a new list in reverse order.")
	addFn(listMod, "append", "pub fn append(first: List(a), second: List(a)) -> List(a)", "List(a)", "Concatenates two lists.")
	addFn(listMod, "flatten", "pub fn flatten(lists: List(List(a))) -> List(a)", "List(a)", "Flattens a list of lists into a single list.")
	addFn(listMod, "first", "pub fn first(list: List(a)) -> Result(a, Nil)", "Result(a, Nil)", "Gets the first element of a list.")
	addFn(listMod, "last", "pub fn last(list: List(a)) -> Result(a, Nil)", "Result(a, Nil)", "Gets the last element of a list.")
	addFn(listMod, "find", "pub fn find(in list: List(a), one_that is_desired: fn(a) -> Bool) -> Result(a, Nil)", "Result(a, Nil)", "Finds the first matching element.")
	addFn(listMod, "contains", "pub fn contains(list: List(a), any elem: a) -> Bool", "Bool", "Returns True if list contains elem.")
	addFn(listMod, "range", "pub fn range(from start: Int, to stop: Int) -> List(Int)", "List(Int)", "Creates an inclusive range of integers from start to stop.")
	addFn(listMod, "take", "pub fn take(from list: List(a), up_to n: Int) -> List(a)", "List(a)", "Takes up to the first n elements.")
	addFn(listMod, "drop", "pub fn drop(from list: List(a), up_to n: Int) -> List(a)", "List(a)", "Drops up to the first n elements.")
	addFn(listMod, "zip", "pub fn zip(list: List(a), with other: List(b)) -> List(#(a, b))", "List(#(a, b))", "Pairs elements of two lists into tuples.")
	addFn(listMod, "index_map", "pub fn index_map(list: List(a), with fun: fn(a, Int) -> b) -> List(b)", "List(b)", "Maps over list providing element and 0-based index.")
	addFn(listMod, "any", "pub fn any(in list: List(a), satisfying predicate: fn(a) -> Bool) -> Bool", "Bool", "Returns True if any element satisfies predicate.")
	addFn(listMod, "all", "pub fn all(in list: List(a), satisfying predicate: fn(a) -> Bool) -> Bool", "Bool", "Returns True if all elements satisfy predicate.")

	resMod := addMod("gleam/result", "universal", "Error handling with Result(value, error).")
	addFn(resMod, "map", "pub fn map(over result: Result(a, e), with fun: fn(a) -> b) -> Result(b, e)", "Result(b, e)", "Transforms an Ok value.")
	addFn(resMod, "map_error", "pub fn map_error(over result: Result(a, e), with fun: fn(e) -> f) -> Result(a, f)", "Result(a, f)", "Transforms an Error value.")
	addFn(resMod, "try", "pub fn try(result: Result(a, e), apply fun: fn(a) -> Result(b, e)) -> Result(b, e)", "Result(b, e)", "Chains fallible computations (great with `use`!).")
	addFn(resMod, "unwrap", "pub fn unwrap(result: Result(a, e), or default: a) -> a", "a", "Extracts Ok value or returns default.")
	addFn(resMod, "is_ok", "pub fn is_ok(result: Result(a, e)) -> Bool", "Bool", "Returns True if result is Ok.")
	addFn(resMod, "is_error", "pub fn is_error(result: Result(a, e)) -> Bool", "Bool", "Returns True if result is Error.")

	optMod := addMod("gleam/option", "universal", "Optional values: Some(a) or None.")
	optMod.Types["Option"] = SymbolInfo{Name: "Option", Kind: SymbolType, Module: "gleam/option", Signature: "pub type Option(a) { Some(a) None }", TargetSupport: "universal"}
	addFn(optMod, "unwrap", "pub fn unwrap(option: Option(a), or default: a) -> a", "a", "Unwraps Some(x) or returns default.")
	addFn(optMod, "map", "pub fn map(over option: Option(a), with fun: fn(a) -> b) -> Option(b)", "Option(b)", "Transforms inner value of Option.")
	addFn(optMod, "is_some", "pub fn is_some(option: Option(a)) -> Bool", "Bool", "Returns True if Some.")
	addFn(optMod, "is_none", "pub fn is_none(option: Option(a)) -> Bool", "Bool", "Returns True if None.")
	addFn(optMod, "from_result", "pub fn from_result(result: Result(a, e)) -> Option(a)", "Option(a)", "Converts Ok(x) to Some(x) and Error(_) to None.")

	boolMod := addMod("gleam/bool", "universal", "Boolean helper utilities and guards.")
	addFn(boolMod, "to_string", "pub fn to_string(bool: Bool) -> String", "String", "Returns \"True\" or \"False\".")
	addFn(boolMod, "negate", "pub fn negate(bool: Bool) -> Bool", "Bool", "Returns the logical negation.")
	addFn(boolMod, "guard", "pub fn guard(when requirement: Bool, return consequence: b, otherwise alternative: fn() -> b) -> b", "b", "Early return helper used with `use <- bool.guard(...)`.")

	dictMod := addMod("gleam/dict", "universal", "Key-value hash map dictionary.")
	addFn(dictMod, "new", "pub fn new() -> Dict(k, v)", "Dict(k, v)", "Creates an empty dictionary.")
	addFn(dictMod, "insert", "pub fn insert(into dict: Dict(k, v), for key: k, insert value: v) -> Dict(k, v)", "Dict(k, v)", "Inserts or updates a key-value pair.")
	addFn(dictMod, "get", "pub fn get(from dict: Dict(k, v), get key: k) -> Result(v, Nil)", "Result(v, Nil)", "Looks up a value by key.")
	addFn(dictMod, "delete", "pub fn delete(from dict: Dict(k, v), delete key: k) -> Dict(k, v)", "Dict(k, v)", "Removes a key from the dictionary.")
	addFn(dictMod, "size", "pub fn size(dict: Dict(k, v)) -> Int", "Int", "Returns number of entries.")
	addFn(dictMod, "keys", "pub fn keys(dict: Dict(k, v)) -> List(k)", "List(k)", "Returns all keys.")
	addFn(dictMod, "values", "pub fn values(dict: Dict(k, v)) -> List(v)", "List(v)", "Returns all values.")
	addFn(dictMod, "from_list", "pub fn from_list(list: List(#(k, v))) -> Dict(k, v)", "Dict(k, v)", "Creates a Dict from a list of key-value tuples.")
	addFn(dictMod, "to_list", "pub fn to_list(dict: Dict(k, v)) -> List(#(k, v))", "List(#(k, v))", "Converts a Dict to a list of tuples.")

	gleeunit := addMod("gleeunit", "universal", "Gleam test runner entry module.")
	addFn(gleeunit, "main", "pub fn main() -> Nil", "Nil", "Discovers and executes all *_test functions.")

	should := addMod("gleeunit/should", "universal", "Test assertion helpers for gleeunit.")
	addFn(should, "equal", "pub fn equal(a: t, b: t) -> Nil", "Nil", "Asserts that two values are deeply equal.")
	addFn(should, "not_equal", "pub fn not_equal(a: t, b: t) -> Nil", "Nil", "Asserts that two values are not equal.")
	addFn(should, "be_ok", "pub fn be_ok(a: Result(t, e)) -> t", "t", "Asserts a Result is Ok and returns its inner value.")
	addFn(should, "be_error", "pub fn be_error(a: Result(t, e)) -> e", "e", "Asserts a Result is Error and returns the error.")
	addFn(should, "be_some", "pub fn be_some(a: Option(t)) -> t", "t", "Asserts an Option is Some and returns its value.")
	addFn(should, "be_none", "pub fn be_none(a: Option(t)) -> Nil", "Nil", "Asserts an Option is None.")
	addFn(should, "be_true", "pub fn be_true(actual: Bool) -> Nil", "Nil", "Asserts actual is True.")
	addFn(should, "be_false", "pub fn be_false(actual: Bool) -> Nil", "Nil", "Asserts actual is False.")
	addFn(should, "fail", "pub fn fail() -> Nil", "Nil", "Unconditionally fails the current test.")

	// BEAM-only OTP / Process modules!
	procMod := addMod("gleam/erlang/process", "erlang", "BEAM-only lightweight Erlang process, PID, and typed Subject message passing.")
	procMod.Types["Pid"] = SymbolInfo{Name: "Pid", Kind: SymbolType, Module: "gleam/erlang/process", Signature: "pub type Pid", TargetSupport: "erlang"}
	procMod.Types["Subject"] = SymbolInfo{Name: "Subject", Kind: SymbolType, Module: "gleam/erlang/process", Signature: "pub type Subject(msg)", TargetSupport: "erlang"}
	addFn(procMod, "self", "pub fn self() -> Pid", "Pid", "Returns the Pid of the currently executing BEAM process.")
	addFn(procMod, "start", "pub fn start(running implementation: fn() -> anything, linked link: Bool) -> Pid", "Pid", "Spawns a new lightweight concurrent BEAM process.")
	addFn(procMod, "new_subject", "pub fn new_subject() -> Subject(msg)", "Subject(msg)", "Creates a typed mailbox Subject owned by the current BEAM process.")
	addFn(procMod, "send", "pub fn send(subject: Subject(msg), message: msg) -> Nil", "Nil", "Asynchronously sends a message to a Subject mailbox.")
	addFn(procMod, "receive", "pub fn receive(from subject: Subject(msg), within timeout_ms: Int) -> Result(msg, Nil)", "Result(msg, Nil)", "Blocks waiting for a message on Subject within timeout_ms.")
	addFn(procMod, "sleep", "pub fn sleep(milliseconds: Int) -> Nil", "Nil", "Suspends the current BEAM process for milliseconds.")
	addFn(procMod, "pid_to_string", "pub fn pid_to_string(pid: Pid) -> String", "String", "Formats a BEAM PID such as <0.84.0>.")

	actorMod := addMod("gleam/otp/actor", "erlang", "BEAM-only OTP gen_server-compatible typed Actor abstraction.")
	addFn(actorMod, "start", "pub fn start(state: s, loop: fn(msg, s) -> Next(msg, s)) -> Result(Subject(msg), StartError)", "Result(Subject(msg), StartError)", "Starts a supervised OTP actor process.")
	addFn(actorMod, "continue", "pub fn continue(state: s) -> Next(msg, s)", "Next(msg, s)", "Continues the OTP actor loop with updated state.")
	addFn(actorMod, "send", "pub fn send(subject: Subject(msg), msg: msg) -> Nil", "Nil", "Sends a message to an OTP actor.")

	// JavaScript-only modules!
	promMod := addMod("gleam/javascript/promise", "javascript", "JavaScript-only Promise async/await interoperability.")
	promMod.Types["Promise"] = SymbolInfo{Name: "Promise", Kind: SymbolType, Module: "gleam/javascript/promise", Signature: "pub type Promise(a)", TargetSupport: "javascript"}
	addFn(promMod, "resolve", "pub fn resolve(value: a) -> Promise(a)", "Promise(a)", "Creates an immediately resolved JavaScript Promise.")
	addFn(promMod, "map", "pub fn map(promise: Promise(a), callback: fn(a) -> b) -> Promise(b)", "Promise(b)", "Maps over a JavaScript Promise (.then).")
	addFn(promMod, "await", "pub fn await(promise: Promise(a), callback: fn(a) -> Promise(b)) -> Promise(b)", "Promise(b)", "Chains async Promises (works seamlessly with `use`).")

	jsArrMod := addMod("gleam/javascript/array", "javascript", "JavaScript-only native contiguous Array interoperability.")
	addFn(jsArrMod, "from_list", "pub fn from_list(list: List(a)) -> Array(a)", "Array(a)", "Converts a Gleam List into a native JS Array.")
	addFn(jsArrMod, "to_list", "pub fn to_list(array: Array(a)) -> List(a)", "List(a)", "Converts a native JS Array into a Gleam List.")
	addFn(jsArrMod, "size", "pub fn size(array: Array(a)) -> Int", "Int", "Returns JS Array.prototype.length.")

	return reg
}

// ProjectAnalysis holds all parsed modules, symbol tables, diagnostics, and cross-target metrics.
type ProjectAnalysis struct {
	Target        TargetMode                  `json:"target"`
	Modules       map[string]*Module          `json:"-"`
	FileSources   map[string]string           `json:"-"`
	FileToMod     map[string]string           `json:"-"`
	Diagnostics   map[string][]Diagnostic     `json:"diagnostics"`
	AllDiags      []Diagnostic                `json:"allDiagnostics"`
	SymbolsByMod  map[string][]SymbolInfo     `json:"symbolsByModule"`
	Constructors  map[string]ctorMeta         `json:"-"`
	LocalTypes    map[string]map[int]map[string]string `json:"-"` // file -> line -> varName -> inferredType
	TargetSummary TargetCompatSummary         `json:"targetSummary"`
}

type ctorMeta struct {
	TypeName string
	Module   string
	File     string
	Variant  Variant
	Variants []string
}

// ModuleNameFromPath converts a workspace-relative path like "src/app/router.gleam" -> "app/router".
func ModuleNameFromPath(relPath string) string {
	p := filepath.ToSlash(relPath)
	p = strings.TrimPrefix(p, "./")
	if strings.HasPrefix(p, "src/") {
		p = strings.TrimPrefix(p, "src/")
	} else if strings.HasPrefix(p, "test/") {
		p = strings.TrimPrefix(p, "test/")
	}
	return strings.TrimSuffix(p, ".gleam")
}

// AnalyzeWorkspace parses and type-checks all .gleam files in a workspace for the selected TargetMode.
func AnalyzeWorkspace(gleamFiles map[string]string, allFiles map[string]bool, target TargetMode) *ProjectAnalysis {
	target = NormalizeTarget(string(target))
	pa := &ProjectAnalysis{
		Target:       target,
		Modules:      map[string]*Module{},
		FileSources:  map[string]string{},
		FileToMod:    map[string]string{},
		Diagnostics:  map[string][]Diagnostic{},
		SymbolsByMod: map[string][]SymbolInfo{},
		Constructors: map[string]ctorMeta{},
		LocalTypes:   map[string]map[int]map[string]string{},
		TargetSummary: TargetCompatSummary{
			ActiveTarget:    target,
			BeamReady:       true,
			JavaScriptReady: true,
		},
	}

	// Deterministic file ordering
	var paths []string
	for rel := range gleamFiles {
		paths = append(paths, filepath.ToSlash(rel))
	}
	sort.Strings(paths)

	// Pass 1: Parse all modules & index top-level declarations
	for _, rel := range paths {
		src := gleamFiles[rel]
		modName := ModuleNameFromPath(rel)
		mod, diags := ParseModule(modName, rel, src)
		pa.Modules[modName] = mod
		pa.FileSources[rel] = src
		pa.FileToMod[rel] = modName
		pa.Diagnostics[rel] = append(pa.Diagnostics[rel], diags...)
		pa.indexModuleSymbols(mod)
	}

	// Pass 2: Semantic analysis, type inference, exhaustiveness & target compatibility checks
	for _, rel := range paths {
		mod := pa.Modules[pa.FileToMod[rel]]
		pa.analyzeModule(mod, allFiles)
	}

	// Flatten diagnostics sorted by file & line
	for _, rel := range paths {
		ds := pa.Diagnostics[rel]
		sort.Slice(ds, func(i, j int) bool {
			if ds[i].Span.Start.Line != ds[j].Span.Start.Line {
				return ds[i].Span.Start.Line < ds[j].Span.Start.Line
			}
			return ds[i].Span.Start.Column < ds[j].Span.Start.Column
		})
		pa.Diagnostics[rel] = ds
		pa.AllDiags = append(pa.AllDiags, ds...)
	}

	return pa
}

func (pa *ProjectAnalysis) indexModuleSymbols(mod *Module) {
	var syms []SymbolInfo

	for _, td := range mod.Types {
		support := computeDeclTargetSupport(td.TargetGate, td.Externals, len(td.Variants) > 0 || td.Alias != nil)
		var children []SymbolInfo
		var variantNames []string
		for _, v := range td.Variants {
			variantNames = append(variantNames, v.Name)
		}
		for _, v := range td.Variants {
			sig := formatVariantSig(td.Name, v)
			cSym := SymbolInfo{
				Name:          v.Name,
				Kind:          SymbolConstructor,
				Module:        mod.Name,
				File:          mod.File,
				Signature:     sig,
				Type:          td.Name,
				Docs:          v.Docs,
				Public:        td.Public && !td.Opaque,
				TargetSupport: support,
				Span:          v.Span,
				NameSpan:      v.Span,
			}
			children = append(children, cSym)
			pa.Constructors[mod.Name+"."+v.Name] = ctorMeta{
				TypeName: td.Name,
				Module:   mod.Name,
				File:     mod.File,
				Variant:  v,
				Variants: variantNames,
			}
		}
		syms = append(syms, SymbolInfo{
			Name:          td.Name,
			Kind:          SymbolType,
			Module:        mod.Name,
			File:          mod.File,
			Signature:     formatTypeDeclSig(td),
			Type:          td.Name,
			Docs:          td.Docs,
			Public:        td.Public,
			Deprecated:    td.Deprecated,
			TargetSupport: support,
			Span:          td.Span,
			NameSpan:      td.NameSpan,
			Children:      children,
		})
	}

	for _, cd := range mod.Consts {
		tStr := "Unknown"
		if cd.Type != nil {
			tStr = FormatTypeExpr(cd.Type)
		} else if cd.Value != nil {
			tStr = quickLiteralType(cd.Value)
		}
		syms = append(syms, SymbolInfo{
			Name:          cd.Name,
			Kind:          SymbolConst,
			Module:        mod.Name,
			File:          mod.File,
			Signature:     fmt.Sprintf("const %s: %s", cd.Name, tStr),
			Type:          tStr,
			Docs:          cd.Docs,
			Public:        cd.Public,
			Deprecated:    cd.Deprecated,
			TargetSupport: "universal",
			Span:          cd.Span,
			NameSpan:      cd.NameSpan,
		})
	}

	for _, fd := range mod.Functions {
		hasBeamExt, hasJSExt := false, false
		for _, ext := range fd.Externals {
			if ext.Target == TargetBeam {
				hasBeamExt = true
			}
			if ext.Target == TargetJavaScript {
				hasJSExt = true
			}
		}
		support := computeDeclTargetSupport(fd.TargetGate, fd.Externals, fd.Body != nil)
		switch support {
		case "erlang":
			pa.TargetSummary.BeamOnlyCount++
			pa.TargetSummary.JavaScriptReady = false
		case "javascript":
			pa.TargetSummary.JSOnlyCount++
			pa.TargetSummary.BeamReady = false
		default:
			pa.TargetSummary.UniversalCount++
		}
		pa.TargetSummary.FunctionBreakdown = append(pa.TargetSummary.FunctionBreakdown, FnTargetCompat{
			Module:       mod.Name,
			File:         mod.File,
			Function:     fd.Name,
			Line:         fd.NameSpan.Start.Line,
			Support:      support,
			HasBeamExt:   hasBeamExt,
			HasJSExt:     hasJSExt,
			HasGleamBody: fd.Body != nil,
		})

		retStr := "Nil"
		if fd.ReturnType != nil {
			retStr = FormatTypeExpr(fd.ReturnType)
		} else if fd.Body != nil {
			retStr = "a"
		}
		syms = append(syms, SymbolInfo{
			Name:          fd.Name,
			Kind:          SymbolFunction,
			Module:        mod.Name,
			File:          mod.File,
			Signature:     formatFnSig(fd),
			Type:          retStr,
			Docs:          fd.Docs,
			Public:        fd.Public,
			Deprecated:    fd.Deprecated,
			TargetSupport: support,
			Span:          fd.Span,
			NameSpan:      fd.NameSpan,
		})
	}

	// Built-in prelude constructors Result & Bool
	pa.Constructors["Ok"] = ctorMeta{TypeName: "Result", Variant: Variant{Name: "Ok", Fields: []VariantField{{Type: &TypeExpr{Kind: "var", Name: "a"}}}}, Variants: []string{"Ok", "Error"}}
	pa.Constructors["Error"] = ctorMeta{TypeName: "Result", Variant: Variant{Name: "Error", Fields: []VariantField{{Type: &TypeExpr{Kind: "var", Name: "e"}}}}, Variants: []string{"Ok", "Error"}}
	pa.Constructors["Some"] = ctorMeta{TypeName: "Option", Module: "gleam/option", Variant: Variant{Name: "Some", Fields: []VariantField{{Type: &TypeExpr{Kind: "var", Name: "a"}}}}, Variants: []string{"Some", "None"}}
	pa.Constructors["None"] = ctorMeta{TypeName: "Option", Module: "gleam/option", Variant: Variant{Name: "None"}, Variants: []string{"Some", "None"}}

	pa.SymbolsByMod[mod.Name] = syms
}

func computeDeclTargetSupport(gate string, exts []ExternalAttr, hasGleamBody bool) string {
	if gate == "erlang" {
		return "erlang"
	}
	if gate == "javascript" {
		return "javascript"
	}
	if len(exts) == 0 {
		return "universal"
	}
	hasBeam, hasJS := false, false
	for _, e := range exts {
		if e.Target == TargetBeam {
			hasBeam = true
		}
		if e.Target == TargetJavaScript {
			hasJS = true
		}
	}
	if (hasBeam && hasJS) || hasGleamBody {
		return "universal"
	}
	if hasBeam {
		return "erlang"
	}
	if hasJS {
		return "javascript"
	}
	return "universal"
}

type localVar struct {
	name    string
	typ     string
	span    Span
	used    bool
	discard bool
}

type scope struct {
	parent *scope
	vars   map[string]*localVar
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, vars: map[string]*localVar{}}
}

func (s *scope) define(name, typ string, span Span, discard bool) {
	s.vars[name] = &localVar{name: name, typ: typ, span: span, discard: discard}
}

func (s *scope) lookup(name string) *localVar {
	for cur := s; cur != nil; cur = cur.parent {
		if v, ok := cur.vars[name]; ok {
			return v
		}
	}
	return nil
}

func (pa *ProjectAnalysis) addDiag(d Diagnostic) {
	pa.Diagnostics[d.File] = append(pa.Diagnostics[d.File], d)
}

func (pa *ProjectAnalysis) recordLocalType(file string, line int, name, typ string) {
	if pa.LocalTypes[file] == nil {
		pa.LocalTypes[file] = map[int]map[string]string{}
	}
	if pa.LocalTypes[file][line] == nil {
		pa.LocalTypes[file][line] = map[string]string{}
	}
	pa.LocalTypes[file][line][name] = typ
}

func (pa *ProjectAnalysis) analyzeModule(mod *Module, allFiles map[string]bool) {
	importedAliases := map[string]*Import{}
	unqualFns := map[string]SymbolInfo{}
	unqualCtors := map[string]ctorMeta{}

	// Check imports & target compatibility
	for _, imp := range mod.Imports {
		if imp.TargetGate != "" && imp.TargetGate != string(pa.Target) {
			continue
		}
		importedAliases[imp.Alias] = imp

		if stdMod, ok := stdlibRegistry[imp.ModulePath]; ok {
			if stdMod.TargetSupport == "erlang" && pa.Target == TargetJavaScript {
				pa.TargetSummary.JavaScriptReady = false
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityError,
					Code:     "E0303",
					Target:   string(pa.Target),
					Message:  fmt.Sprintf("Module '%s' is only available in BEAM (Erlang) mode, not JavaScript mode", imp.ModulePath),
					Hint:     "Switch the IDE target to BEAM Mode or guard this module with @target(erlang).",
					Span:     imp.Span,
					QuickFixes: []QuickFix{
						{Title: "Switch IDE to BEAM (Erlang) Mode", Span: imp.Span, Replacement: "", SwitchMode: "erlang"},
						{Title: "Add @target(erlang) conditional attribute", Span: Span{Start: imp.Span.Start, End: imp.Span.Start}, Replacement: "@target(erlang)\n"},
					},
				})
			}
			if stdMod.TargetSupport == "javascript" && pa.Target == TargetBeam {
				pa.TargetSummary.BeamReady = false
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityError,
					Code:     "E0304",
					Target:   string(pa.Target),
					Message:  fmt.Sprintf("Module '%s' is only available in JavaScript mode, not BEAM (Erlang) mode", imp.ModulePath),
					Hint:     "Switch the IDE target to JavaScript Mode or guard this module with @target(javascript).",
					Span:     imp.Span,
					QuickFixes: []QuickFix{
						{Title: "Switch IDE to JavaScript Mode", Span: imp.Span, Replacement: "", SwitchMode: "javascript"},
						{Title: "Add @target(javascript) conditional attribute", Span: Span{Start: imp.Span.Start, End: imp.Span.Start}, Replacement: "@target(javascript)\n"},
					},
				})
			}
			for _, uq := range imp.Unqual {
				imp.Used = true
				name := uq.Name
				if uq.Alias != "" {
					name = uq.Alias
				}
				if fn, ok := stdMod.Functions[uq.Name]; ok {
					unqualFns[name] = fn
				}
				if uq.Name == "Some" || uq.Name == "None" {
					unqualCtors[name] = pa.Constructors[uq.Name]
				}
			}
		} else if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
			for _, uq := range imp.Unqual {
				imp.Used = true
				name := uq.Name
				if uq.Alias != "" {
					name = uq.Alias
				}
				for _, sym := range pa.SymbolsByMod[targetMod.Name] {
					if sym.Name == uq.Name && sym.Public {
						unqualFns[name] = sym
					}
					for _, ch := range sym.Children {
						if ch.Name == uq.Name && ch.Public {
							unqualFns[name] = ch
							if cm, ok := pa.Constructors[targetMod.Name+"."+uq.Name]; ok {
								unqualCtors[name] = cm
							}
						}
					}
				}
			}
		} else {
			pa.addDiag(Diagnostic{
				File:     mod.File,
				Severity: SeverityError,
				Code:     "E0200",
				Message:  fmt.Sprintf("Unknown module '%s'", imp.ModulePath),
				Hint:     "Check the module path under src/ or add the package to gleam.toml.",
				Span:     imp.Span,
			})
		}
	}

	// Local module symbols map
	modFns := map[string]SymbolInfo{}
	for _, s := range pa.SymbolsByMod[mod.Name] {
		if s.Kind == SymbolFunction || s.Kind == SymbolConst {
			modFns[s.Name] = s
		}
		for _, ch := range s.Children {
			modFns[ch.Name] = ch
		}
	}

	// Analyze each function declaration
	for _, fd := range mod.Functions {
		if fd.TargetGate != "" && fd.TargetGate != string(pa.Target) {
			continue
		}
		pa.checkFunctionExternals(mod, fd, allFiles)

		if fd.Body == nil {
			if len(fd.Externals) == 0 {
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityError,
					Code:     "E0201",
					Message:  fmt.Sprintf("Function '%s' has neither a body nor an @external implementation", fd.Name),
					Span:     fd.NameSpan,
				})
			}
			continue
		}

		fnScope := newScope(nil)
		for _, param := range fd.Params {
			pType := "a"
			if param.Type != nil {
				pType = FormatTypeExpr(param.Type)
			}
			fnScope.define(param.Name, pType, param.NameSpan, param.Discard || strings.HasPrefix(param.Name, "_"))
			pa.recordLocalType(mod.File, param.NameSpan.Start.Line, param.Name, pType)
		}

		bodyType := pa.inferBlock(mod, fd.Body, fnScope, importedAliases, modFns, unqualFns, unqualCtors)
		if fd.ReturnType != nil {
			expected := FormatTypeExpr(fd.ReturnType)
			if !typesCompatible(expected, bodyType) {
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityError,
					Code:     "E0202",
					Message:  fmt.Sprintf("Type mismatch in function '%s': expected return type '%s', got '%s'", fd.Name, expected, bodyType),
					Span:     fd.ReturnType.Span,
				})
			}
		}

		pa.checkUnusedScopeVars(mod.File, fnScope)
	}

	// Check unused imports
	for _, imp := range mod.Imports {
		if imp.TargetGate != "" && imp.TargetGate != string(pa.Target) {
			continue
		}
		if !imp.Used && !strings.HasPrefix(imp.Alias, "_") {
			pa.addDiag(Diagnostic{
				File:     mod.File,
				Severity: SeverityWarning,
				Code:     "W0202",
				Message:  fmt.Sprintf("Unused import '%s'", imp.ModulePath),
				Span:     imp.Span,
				QuickFixes: []QuickFix{
					{
						Title:       fmt.Sprintf("Remove unused import '%s'", imp.ModulePath),
						Span:        imp.Span,
						Replacement: "",
					},
				},
			})
		}
	}
}

func (pa *ProjectAnalysis) checkFunctionExternals(mod *Module, fd *FnDecl, allFiles map[string]bool) {
	if len(fd.Externals) == 0 {
		return
	}
	var beamExt, jsExt *ExternalAttr
	for i := range fd.Externals {
		ext := &fd.Externals[i]
		if ext.Target == TargetBeam {
			beamExt = ext
		} else if ext.Target == TargetJavaScript {
			jsExt = ext
		}
	}

	// Target mismatch checks!
	if pa.Target == TargetJavaScript && jsExt == nil && fd.Body == nil && beamExt != nil {
		pa.addDiag(Diagnostic{
			File:     mod.File,
			Severity: SeverityError,
			Code:     "E0301",
			Target:   "javascript",
			Message:  fmt.Sprintf("Function '%s' only has a BEAM (@external(erlang, ...)) implementation and cannot compile in JavaScript mode", fd.Name),
			Hint:     "Add @external(javascript, \"./ffi.mjs\", \"" + fd.Name + "\"), add a pure Gleam fallback body, or switch to BEAM Mode.",
			Span:     fd.NameSpan,
			QuickFixes: []QuickFix{
				{
					Title:      "Switch IDE to BEAM (Erlang) Mode",
					Span:       fd.NameSpan,
					SwitchMode: "erlang",
				},
				{
					Title:       "Add @external(javascript, ...) attribute",
					Span:        Span{Start: fd.Span.Start, End: fd.Span.Start},
					Replacement: fmt.Sprintf("@external(javascript, \"./%s_ffi.mjs\", \"%s\")\n", filepath.Base(mod.Name), fd.Name),
				},
			},
		})
	}

	if pa.Target == TargetBeam && beamExt == nil && fd.Body == nil && jsExt != nil {
		pa.addDiag(Diagnostic{
			File:     mod.File,
			Severity: SeverityError,
			Code:     "E0302",
			Target:   "erlang",
			Message:  fmt.Sprintf("Function '%s' only has a JavaScript (@external(javascript, ...)) implementation and cannot compile in BEAM mode", fd.Name),
			Hint:     "Add @external(erlang, \"ffi_mod\", \"" + fd.Name + "\"), add a pure Gleam fallback body, or switch to JavaScript Mode.",
			Span:     fd.NameSpan,
			QuickFixes: []QuickFix{
				{
					Title:      "Switch IDE to JavaScript Mode",
					Span:       fd.NameSpan,
					SwitchMode: "javascript",
				},
				{
					Title:       "Add @external(erlang, ...) attribute",
					Span:        Span{Start: fd.Span.Start, End: fd.Span.Start},
					Replacement: fmt.Sprintf("@external(erlang, \"%s_ffi\", \"%s\")\n", filepath.Base(mod.Name), fd.Name),
				},
			},
		})
	}

	// Verify local JS FFI file existence when in JavaScript mode
	if pa.Target == TargetJavaScript && jsExt != nil && strings.HasPrefix(jsExt.Module, ".") && len(allFiles) > 0 {
		dir := filepath.ToSlash(filepath.Dir(mod.File))
		resolved := filepath.ToSlash(filepath.Clean(filepath.Join(dir, jsExt.Module)))
		if !allFiles[resolved] {
			pa.addDiag(Diagnostic{
				File:     mod.File,
				Severity: SeverityWarning,
				Code:     "W0305",
				Target:   "javascript",
				Message:  fmt.Sprintf("Referenced JavaScript FFI module '%s' (resolved: %s) was not found in workspace", jsExt.Module, resolved),
				Span:     jsExt.Span,
			})
		}
	}
}

func (pa *ProjectAnalysis) checkUnusedScopeVars(file string, sc *scope) {
	for _, v := range sc.vars {
		if !v.used && !v.discard && !strings.HasPrefix(v.name, "_") {
			pa.addDiag(Diagnostic{
				File:     file,
				Severity: SeverityWarning,
				Code:     "W0201",
				Message:  fmt.Sprintf("Unused variable '%s'", v.name),
				Hint:     "Prefix unused variables with an underscore: _" + v.name,
				Span:     v.span,
				QuickFixes: []QuickFix{
					{
						Title:       fmt.Sprintf("Rename to '_%s'", v.name),
						Span:        v.span,
						Replacement: "_" + v.name,
					},
				},
			})
		}
	}
}

func (pa *ProjectAnalysis) inferBlock(
	mod *Module,
	blk *BlockExpr,
	parent *scope,
	imports map[string]*Import,
	modFns map[string]SymbolInfo,
	unqualFns map[string]SymbolInfo,
	unqualCtors map[string]ctorMeta,
) string {
	sc := newScope(parent)
	lastType := "Nil"
	for _, stmt := range blk.Stmts {
		lastType = pa.inferExpr(mod, stmt, sc, imports, modFns, unqualFns, unqualCtors)
	}
	pa.checkUnusedScopeVars(mod.File, sc)
	return lastType
}

func (pa *ProjectAnalysis) inferExpr(
	mod *Module,
	expr Expr,
	sc *scope,
	imports map[string]*Import,
	modFns map[string]SymbolInfo,
	unqualFns map[string]SymbolInfo,
	unqualCtors map[string]ctorMeta,
) string {
	if expr == nil {
		return "Unknown"
	}

	switch e := expr.(type) {
	case *IntLit:
		return "Int"
	case *FloatLit:
		return "Float"
	case *StringLit:
		return "String"
	case *BoolLit:
		return "Bool"
	case *NilLit:
		return "Nil"
	case *DiscardExpr:
		return "a"

	case *TodoExpr:
		if e.Message != nil {
			pa.inferExpr(mod, e.Message, sc, imports, modFns, unqualFns, unqualCtors)
		}
		pa.addDiag(Diagnostic{
			File:     mod.File,
			Severity: SeverityWarning,
			Code:     "W0203",
			Message:  "Unimplemented 'todo' expression — will panic if reached at runtime",
			Span:     e.Span,
		})
		return "a"

	case *PanicExpr:
		if e.Message != nil {
			pa.inferExpr(mod, e.Message, sc, imports, modFns, unqualFns, unqualCtors)
		}
		return "a"

	case *EchoExpr:
		return pa.inferExpr(mod, e.Value, sc, imports, modFns, unqualFns, unqualCtors)

	case *BlockExpr:
		return pa.inferBlock(mod, e, sc, imports, modFns, unqualFns, unqualCtors)

	case *LetExpr:
		valType := pa.inferExpr(mod, e.Value, sc, imports, modFns, unqualFns, unqualCtors)
		if e.Type != nil {
			ann := FormatTypeExpr(e.Type)
			if !typesCompatible(ann, valType) {
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityError,
					Code:     "E0203",
					Message:  fmt.Sprintf("Type mismatch in let binding: expected '%s', got '%s'", ann, valType),
					Span:     e.Span,
				})
			}
			valType = ann
		}
		pa.bindPatternVars(mod, e.Pattern, valType, sc)
		return valType

	case *UseExpr:
		pa.inferExpr(mod, e.Call, sc, imports, modFns, unqualFns, unqualCtors)
		for _, pat := range e.Patterns {
			pa.bindPatternVars(mod, pat, "a", sc)
		}
		return "a"

	case *VarExpr:
		if e.IsConstructor {
			if cm, ok := pa.Constructors[mod.Name+"."+e.Name]; ok {
				return cm.TypeName
			}
			if cm, ok := pa.Constructors[e.Name]; ok {
				return cm.TypeName
			}
			if cm, ok := unqualCtors[e.Name]; ok {
				return cm.TypeName
			}
			pa.addDiag(Diagnostic{
				File:     mod.File,
				Severity: SeverityError,
				Code:     "E0204",
				Message:  fmt.Sprintf("Unknown constructor '%s'", e.Name),
				Span:     e.Span,
			})
			return "Unknown"
		}
		if lv := sc.lookup(e.Name); lv != nil {
			lv.used = true
			return lv.typ
		}
		if sym, ok := modFns[e.Name]; ok {
			if sym.Deprecated != "" {
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityWarning,
					Code:     "W0204",
					Message:  fmt.Sprintf("'%s' is deprecated: %s", e.Name, sym.Deprecated),
					Span:     e.Span,
				})
			}
			return sym.Type
		}
		if sym, ok := unqualFns[e.Name]; ok {
			return sym.Type
		}
		if e.Name == "echo" {
			return "a"
		}
		pa.addDiag(Diagnostic{
			File:     mod.File,
			Severity: SeverityError,
			Code:     "E0204",
			Message:  fmt.Sprintf("Unknown variable or function '%s'", e.Name),
			Span:     e.Span,
		})
		return "Unknown"

	case *TupleExpr:
		var parts []string
		for _, el := range e.Elements {
			parts = append(parts, pa.inferExpr(mod, el, sc, imports, modFns, unqualFns, unqualCtors))
		}
		return "#(" + strings.Join(parts, ", ") + ")"

	case *ListExpr:
		elemType := "a"
		for i, el := range e.Elements {
			t := pa.inferExpr(mod, el, sc, imports, modFns, unqualFns, unqualCtors)
			if i == 0 {
				elemType = t
			} else if !typesCompatible(elemType, t) {
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityError,
					Code:     "E0206",
					Message:  fmt.Sprintf("All list elements must share the same type: expected '%s', got '%s'", elemType, t),
					Span:     el.GetSpan(),
				})
			}
		}
		if e.Tail != nil {
			pa.inferExpr(mod, e.Tail, sc, imports, modFns, unqualFns, unqualCtors)
		}
		return "List(" + elemType + ")"

	case *BitArrayExpr:
		for _, seg := range e.Segments {
			pa.inferExpr(mod, seg, sc, imports, modFns, unqualFns, unqualCtors)
		}
		return "BitArray"

	case *UnaryExpr:
		inner := pa.inferExpr(mod, e.Expr, sc, imports, modFns, unqualFns, unqualCtors)
		switch e.Op {
		case "!":
			if !typesCompatible("Bool", inner) {
				pa.addDiag(Diagnostic{
					File:     mod.File,
					Severity: SeverityError,
					Code:     "E0207",
					Message:  fmt.Sprintf("Logical negation '!' requires Bool, got '%s'", inner),
					Span:     e.Span,
				})
			}
			return "Bool"
		case "-":
			return "Int"
		case "-.":
			return "Float"
		}
		return inner

	case *BinaryExpr:
		lt := pa.inferExpr(mod, e.Left, sc, imports, modFns, unqualFns, unqualCtors)
		rt := pa.inferExpr(mod, e.Right, sc, imports, modFns, unqualFns, unqualCtors)
		return pa.checkBinaryOp(mod.File, e, lt, rt)

	case *PipeExpr:
		pa.inferExpr(mod, e.Left, sc, imports, modFns, unqualFns, unqualCtors)
		return pa.inferExpr(mod, e.Right, sc, imports, modFns, unqualFns, unqualCtors)

	case *FieldAccessExpr:
		if v, ok := e.Target.(*VarExpr); ok && !v.IsConstructor {
			if imp, isImp := imports[v.Name]; isImp {
				imp.Used = true
				return pa.resolveQualifiedMember(mod.File, imp.ModulePath, e)
			}
		}
		targetType := pa.inferExpr(mod, e.Target, sc, imports, modFns, unqualFns, unqualCtors)
		if e.IsTupleIndex && strings.HasPrefix(targetType, "#(") {
			return "a"
		}
		// Resolve ADT record field type if known
		baseType := strings.Split(targetType, "(")[0]
		for _, sym := range pa.SymbolsByMod[mod.Name] {
			if sym.Kind == SymbolType && sym.Name == baseType {
				for _, td := range mod.Types {
					if td.Name == baseType {
						for _, v := range td.Variants {
							for _, f := range v.Fields {
								if f.Label == e.Field && f.Type != nil {
									return FormatTypeExpr(f.Type)
								}
							}
						}
					}
				}
			}
		}
		return "a"

	case *RecordUpdateExpr:
		pa.inferExpr(mod, e.Spread, sc, imports, modFns, unqualFns, unqualCtors)
		for _, f := range e.Fields {
			pa.inferExpr(mod, f.Value, sc, imports, modFns, unqualFns, unqualCtors)
		}
		if cm, ok := pa.Constructors[mod.Name+"."+e.Constructor]; ok {
			return cm.TypeName
		}
		return e.Constructor

	case *CallExpr:
		calleeType := pa.inferExpr(mod, e.Callee, sc, imports, modFns, unqualFns, unqualCtors)
		for _, arg := range e.Args {
			pa.inferExpr(mod, arg.Value, sc, imports, modFns, unqualFns, unqualCtors)
		}
		if e.HasCapture {
			return "fn(a) -> " + calleeType
		}
		return calleeType

	case *FnLitExpr:
		fnSc := newScope(sc)
		var pTypes []string
		for _, param := range e.Params {
			pt := "a"
			if param.Type != nil {
				pt = FormatTypeExpr(param.Type)
			}
			pTypes = append(pTypes, pt)
			fnSc.define(param.Name, pt, param.NameSpan, param.Discard || strings.HasPrefix(param.Name, "_"))
			pa.recordLocalType(mod.File, param.NameSpan.Start.Line, param.Name, pt)
		}
		ret := pa.inferBlock(mod, e.Body, fnSc, imports, modFns, unqualFns, unqualCtors)
		if e.ReturnType != nil {
			ret = FormatTypeExpr(e.ReturnType)
		}
		return fmt.Sprintf("fn(%s) -> %s", strings.Join(pTypes, ", "), ret)

	case *CaseExpr:
		var subjTypes []string
		for _, s := range e.Subjects {
			subjTypes = append(subjTypes, pa.inferExpr(mod, s, sc, imports, modFns, unqualFns, unqualCtors))
		}
		branchType := "a"
		for i, cl := range e.Clauses {
			clSc := newScope(sc)
			for _, alt := range cl.Patterns {
				for j, pat := range alt {
					st := "a"
					if j < len(subjTypes) {
						st = subjTypes[j]
					}
					pa.bindPatternVars(mod, pat, st, clSc)
				}
			}
			if cl.Guard != nil {
				pa.inferExpr(mod, cl.Guard, clSc, imports, modFns, unqualFns, unqualCtors)
			}
			bt := pa.inferExpr(mod, cl.Body, clSc, imports, modFns, unqualFns, unqualCtors)
			if i == 0 {
				branchType = bt
			}
			pa.checkUnusedScopeVars(mod.File, clSc)
		}
		if len(subjTypes) == 1 {
			pa.checkCaseExhaustiveness(mod, e, subjTypes[0])
		}
		return branchType
	}

	return "Unknown"
}

func (pa *ProjectAnalysis) resolveQualifiedMember(file, modPath string, fa *FieldAccessExpr) string {
	if std, ok := stdlibRegistry[modPath]; ok {
		if fn, ok := std.Functions[fa.Field]; ok {
			return fn.Type
		}
		if tp, ok := std.Types[fa.Field]; ok {
			return tp.Name
		}
		if modPath == "gleam/option" && (fa.Field == "Some" || fa.Field == "None") {
			return "Option(a)"
		}
		pa.addDiag(Diagnostic{
			File:     file,
			Severity: SeverityError,
			Code:     "E0208",
			Message:  fmt.Sprintf("Module '%s' has no public member '%s'", modPath, fa.Field),
			Span:     fa.FieldSpan,
		})
		return "Unknown"
	}
	if targetMod, ok := pa.Modules[modPath]; ok {
		for _, sym := range pa.SymbolsByMod[targetMod.Name] {
			if sym.Name == fa.Field {
				if !sym.Public {
					pa.addDiag(Diagnostic{
						File:     file,
						Severity: SeverityError,
						Code:     "E0209",
						Message:  fmt.Sprintf("'%s.%s' is private and cannot be accessed outside '%s'", modPath, fa.Field, modPath),
						Span:     fa.FieldSpan,
					})
				}
				return sym.Type
			}
			for _, ch := range sym.Children {
				if ch.Name == fa.Field {
					return ch.Type
				}
			}
		}
		pa.addDiag(Diagnostic{
			File:     file,
			Severity: SeverityError,
			Code:     "E0208",
			Message:  fmt.Sprintf("Module '%s' has no member '%s'", modPath, fa.Field),
			Span:     fa.FieldSpan,
		})
	}
	return "Unknown"
}

func (pa *ProjectAnalysis) checkBinaryOp(file string, e *BinaryExpr, lt, rt string) string {
	switch e.Op {
	case "+", "-", "*", "/", "%":
		if lt == "String" || rt == "String" {
			pa.addDiag(Diagnostic{
				File:     file,
				Severity: SeverityError,
				Code:     "E0210",
				Message:  fmt.Sprintf("Operator '%s' is for Int arithmetic; use '<>' to concatenate Strings in Gleam", e.Op),
				Span:     e.Span,
				QuickFixes: filterStringConcatFix(e),
			})
			return "String"
		}
		if lt == "Float" || rt == "Float" {
			floatOp := e.Op + "."
			pa.addDiag(Diagnostic{
				File:     file,
				Severity: SeverityError,
				Code:     "E0211",
				Message:  fmt.Sprintf("Operator '%s' is for Int; use '%s' for Float arithmetic in Gleam", e.Op, floatOp),
				Span:     e.Span,
			})
			return "Float"
		}
		return "Int"

	case "+.", "-.", "*.", "/.", "%.":
		if lt == "Int" || rt == "Int" {
			intOp := strings.TrimSuffix(e.Op, ".")
			pa.addDiag(Diagnostic{
				File:     file,
				Severity: SeverityError,
				Code:     "E0212",
				Message:  fmt.Sprintf("Operator '%s' is for Float; use '%s' for Int arithmetic in Gleam", e.Op, intOp),
				Span:     e.Span,
			})
		}
		return "Float"

	case "<>":
		if (!typesCompatible("String", lt)) || (!typesCompatible("String", rt)) {
			pa.addDiag(Diagnostic{
				File:     file,
				Severity: SeverityError,
				Code:     "E0213",
				Message:  fmt.Sprintf("String concatenation '<>' requires String operands, got '%s' and '%s'", lt, rt),
				Hint:     "Use int.to_string(...) or string.inspect(...) to convert values to String.",
				Span:     e.Span,
			})
		}
		return "String"

	case "&&", "||":
		return "Bool"
	case "==", "!=", "<", "<=", ">", ">=", "<.", "<=.", ">.", ">=.":
		return "Bool"
	}
	return "Unknown"
}

func filterStringConcatFix(e *BinaryExpr) []QuickFix {
	if e.Op != "+" {
		return nil
	}
	// Replace between left.End and right.Start
	opSpan := Span{Start: e.Left.GetSpan().End, End: e.Right.GetSpan().Start}
	return []QuickFix{
		{
			Title:       "Replace '+' with Gleam string concatenation '<>'",
			Span:        opSpan,
			Replacement: " <> ",
		},
	}
}

func (pa *ProjectAnalysis) bindPatternVars(mod *Module, pat Pattern, expectedType string, sc *scope) {
	if pat.Alias != "" {
		sc.define(pat.Alias, expectedType, pat.Span, strings.HasPrefix(pat.Alias, "_"))
		pa.recordLocalType(mod.File, pat.Span.Start.Line, pat.Alias, expectedType)
	}
	switch pat.Kind {
	case "var":
		sc.define(pat.Name, expectedType, pat.Span, false)
		pa.recordLocalType(mod.File, pat.Span.Start.Line, pat.Name, expectedType)
	case "wildcard":
		if pat.Name != "_" && pat.Name != "" {
			sc.define(pat.Name, expectedType, pat.Span, true)
		}
	case "concat":
		if pat.Tail != nil {
			pa.bindPatternVars(mod, *pat.Tail, "String", sc)
		}
	case "tuple":
		for _, el := range pat.Elements {
			pa.bindPatternVars(mod, el, "a", sc)
		}
	case "list":
		elemT := "a"
		if strings.HasPrefix(expectedType, "List(") && strings.HasSuffix(expectedType, ")") {
			elemT = strings.TrimSuffix(strings.TrimPrefix(expectedType, "List("), ")")
		}
		for _, el := range pat.Elements {
			pa.bindPatternVars(mod, el, elemT, sc)
		}
		if pat.Tail != nil {
			pa.bindPatternVars(mod, *pat.Tail, "List("+elemT+")", sc)
		}
	case "constructor":
		for _, f := range pat.Fields {
			pa.bindPatternVars(mod, f.Pattern, "a", sc)
		}
	}
}

func (pa *ProjectAnalysis) checkCaseExhaustiveness(mod *Module, ce *CaseExpr, subjType string) {
	hasCatchAll := false
	covered := map[string]bool{}
	hasEmptyList, hasNonEmptyList := false, false

	for _, cl := range ce.Clauses {
		if cl.Guard != nil {
			continue
		}
		for _, alt := range cl.Patterns {
			if len(alt) == 0 {
				continue
			}
			p := alt[0]
			switch p.Kind {
			case "wildcard", "var":
				hasCatchAll = true
			case "bool":
				covered[p.Literal] = true
			case "constructor":
				covered[p.Name] = true
			case "list":
				if len(p.Elements) == 0 && p.Tail == nil {
					hasEmptyList = true
				} else if len(p.Elements) == 1 && p.Tail != nil {
					hasNonEmptyList = true
				}
			}
		}
	}

	if hasCatchAll {
		return
	}

	base := strings.Split(subjType, "(")[0]
	var expected []string
	switch base {
	case "Bool":
		expected = []string{"True", "False"}
	case "Result":
		expected = []string{"Ok(_)", "Error(_)"}
		if covered["Ok"] {
			covered["Ok(_)"] = true
		}
		if covered["Error"] {
			covered["Error(_)"] = true
		}
	case "Option":
		expected = []string{"Some(_)", "None"}
		if covered["Some"] {
			covered["Some(_)"] = true
		}
	case "List":
		if !(hasEmptyList && hasNonEmptyList) {
			var missing []string
			if !hasEmptyList {
				missing = append(missing, "[]")
			}
			if !hasNonEmptyList {
				missing = append(missing, "[first, ..rest]")
			}
			pa.emitInexhaustiveDiag(mod.File, ce, missing)
		}
		return
	default:
		// Check custom ADT in current module
		for _, td := range mod.Types {
			if td.Name == base && len(td.Variants) > 0 {
				for _, v := range td.Variants {
					if !covered[v.Name] {
						patStr := v.Name
						if len(v.Fields) > 0 {
							holes := make([]string, len(v.Fields))
							for i := range holes {
								holes[i] = "_"
							}
							patStr = fmt.Sprintf("%s(%s)", v.Name, strings.Join(holes, ", "))
						}
						expected = append(expected, patStr)
					}
				}
				if len(expected) > 0 {
					pa.emitInexhaustiveDiag(mod.File, ce, expected)
				}
				return
			}
		}
		return
	}

	var missing []string
	for _, exp := range expected {
		if !covered[exp] {
			missing = append(missing, exp)
		}
	}
	if len(missing) > 0 {
		pa.emitInexhaustiveDiag(mod.File, ce, missing)
	}
}

func (pa *ProjectAnalysis) emitInexhaustiveDiag(file string, ce *CaseExpr, missing []string) {
	var branches strings.Builder
	for _, m := range missing {
		branches.WriteString(fmt.Sprintf("    %s -> todo\n", m))
	}
	insertPos := Position{Line: ce.Span.End.Line, Column: ce.Span.End.Column - 1, Offset: ce.Span.End.Offset - 1}
	pa.addDiag(Diagnostic{
		File:     file,
		Severity: SeverityError,
		Code:     "E0205",
		Message:  fmt.Sprintf("Non-exhaustive case expression: missing pattern(s): %s", strings.Join(missing, ", ")),
		Hint:     "Every possible variant must be handled in Gleam's exhaustive pattern matching.",
		Span:     ce.Span,
		QuickFixes: []QuickFix{
			{
				Title:       "Insert missing case branches (" + strings.Join(missing, ", ") + ")",
				Span:        Span{Start: insertPos, End: insertPos},
				Replacement: "\n" + branches.String() + "  ",
			},
		},
	})
}

func typesCompatible(a, b string) bool {
	if a == "" || b == "" || a == "Unknown" || b == "Unknown" || a == "a" || b == "a" || a == "b" || b == "b" || a == "t" || b == "t" {
		return true
	}
	if a == b {
		return true
	}
	// Parametric container compatibility e.g. Result(Int, String) vs Result or Result(a, e)
	baseA := strings.Split(a, "(")[0]
	baseB := strings.Split(b, "(")[0]
	if baseA == baseB && (!strings.Contains(a, "(") || !strings.Contains(b, "(") || strings.Contains(a, "(a") || strings.Contains(b, "(a") || strings.Contains(a, ", e)") || strings.Contains(b, ", e)")) {
		return true
	}
	return false
}

// Hover returns semantic hover info for a 1-based line and column in a file.
func (pa *ProjectAnalysis) Hover(file string, line, col int) *HoverInfo {
	file = filepath.ToSlash(file)
	src, ok := pa.FileSources[file]
	if !ok {
		return nil
	}
	modName := pa.FileToMod[file]
	mod := pa.Modules[modName]
	if mod == nil {
		return nil
	}

	qualMod, word, wordSpan := extractSymbolAt(src, line, col)
	if word == "" {
		return nil
	}

	// Qualified module access: `io.println` or `process.send`
	if qualMod != "" {
		for _, imp := range mod.Imports {
			if imp.Alias == qualMod {
				if std, ok := stdlibRegistry[imp.ModulePath]; ok {
					if fn, ok := std.Functions[word]; ok {
						return &HoverInfo{
							Symbol:        qualMod + "." + word,
							Kind:          string(fn.Kind),
							Signature:     fn.Signature,
							InferredType:  fn.Type,
							Documentation: fn.Docs,
							TargetSupport: fn.TargetSupport,
							DefinedIn:     imp.ModulePath + " (stdlib)",
							Span:          wordSpan,
						}
					}
				}
				if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
					for _, sym := range pa.SymbolsByMod[targetMod.Name] {
						if sym.Name == word {
							return symbolToHover(sym, wordSpan)
						}
						for _, ch := range sym.Children {
							if ch.Name == word {
								return symbolToHover(ch, wordSpan)
							}
						}
					}
				}
			}
		}
	}

	// Current module top-level declarations & constructors
	for _, sym := range pa.SymbolsByMod[modName] {
		if sym.Name == word {
			return symbolToHover(sym, wordSpan)
		}
		for _, ch := range sym.Children {
			if ch.Name == word {
				return symbolToHover(ch, wordSpan)
			}
		}
	}

	// Imported module alias itself
	for _, imp := range mod.Imports {
		if imp.Alias == word {
			if std, ok := stdlibRegistry[imp.ModulePath]; ok {
				return &HoverInfo{
					Symbol:        imp.ModulePath,
					Kind:          "module",
					Signature:     "import " + imp.ModulePath,
					Documentation: std.Docs,
					TargetSupport: std.TargetSupport,
					DefinedIn:     "Gleam Standard Library",
					Span:          wordSpan,
				}
			}
			if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
				return &HoverInfo{
					Symbol:        imp.ModulePath,
					Kind:          "module",
					Signature:     "import " + imp.ModulePath,
					Documentation: strings.Join(targetMod.ModDocs, "\n"),
					TargetSupport: "universal",
					DefinedIn:     targetMod.File,
					DefLine:       1,
					Span:          wordSpan,
				}
			}
		}
	}

	// Built-in prelude types / constructors
	switch word {
	case "Ok", "Error":
		return &HoverInfo{
			Symbol:        word,
			Kind:          "constructor",
			Signature:     "pub type Result(value, error) { Ok(value) Error(error) }",
			InferredType:  "Result(a, e)",
			Documentation: "Built-in Gleam Result constructor representing success (Ok) or failure (Error).",
			TargetSupport: "universal",
			DefinedIn:     "gleam (prelude)",
			Span:          wordSpan,
		}
	case "True", "False":
		return &HoverInfo{
			Symbol:        word,
			Kind:          "constructor",
			Signature:     "Bool",
			InferredType:  "Bool",
			Documentation: "Built-in Gleam Boolean literal.",
			TargetSupport: "universal",
			DefinedIn:     "gleam (prelude)",
			Span:          wordSpan,
		}
	case "Int", "Float", "String", "Bool", "Nil", "List", "Result", "BitArray":
		return &HoverInfo{
			Symbol:        word,
			Kind:          "type",
			Signature:     "type " + word,
			InferredType:  word,
			Documentation: "Built-in Gleam primitive prelude type.",
			TargetSupport: "universal",
			DefinedIn:     "gleam (prelude)",
			Span:          wordSpan,
		}
	}

	// Local inferred variable types (search current or nearest preceding line in same function)
	if linesMap, ok := pa.LocalTypes[file]; ok {
		for l := line; l >= 1 && l >= line-40; l-- {
			if vars, ok := linesMap[l]; ok {
				if t, ok := vars[word]; ok {
					return &HoverInfo{
						Symbol:        word,
						Kind:          "variable",
						Signature:     fmt.Sprintf("let %s: %s", word, t),
						InferredType:  t,
						TargetSupport: string(pa.Target),
						DefinedIn:     file,
						DefLine:       l,
						Span:          wordSpan,
					}
				}
			}
		}
	}

	return nil
}

func symbolToHover(sym SymbolInfo, span Span) *HoverInfo {
	return &HoverInfo{
		Symbol:        sym.Name,
		Kind:          string(sym.Kind),
		Signature:     sym.Signature,
		InferredType:  sym.Type,
		Documentation: sym.Docs,
		TargetSupport: sym.TargetSupport,
		DefinedIn:     sym.File,
		DefLine:       sym.NameSpan.Start.Line,
		Span:          span,
	}
}

// Complete computes context-sensitive completions at (line, col).
func (pa *ProjectAnalysis) Complete(file string, line, col int) []CompletionItem {
	file = filepath.ToSlash(file)
	src := pa.FileSources[file]
	modName := pa.FileToMod[file]
	mod := pa.Modules[modName]

	qualMod, prefix := extractCompletionContext(src, line, col)
	var items []CompletionItem

	// Member access completion: `io.` or `list.` or `platform.`
	if qualMod != "" && mod != nil {
		for _, imp := range mod.Imports {
			if imp.Alias == qualMod {
				if std, ok := stdlibRegistry[imp.ModulePath]; ok {
					for _, fn := range std.Functions {
						items = append(items, CompletionItem{
							Label:         fn.Name,
							Kind:          SymbolFunction,
							Detail:        fn.Signature,
							Documentation: fn.Docs,
							InsertText:    fn.Name,
							TargetSupport: fn.TargetSupport,
							SortPriority:  1,
						})
					}
				}
				if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
					for _, sym := range pa.SymbolsByMod[targetMod.Name] {
						if !sym.Public {
							continue
						}
						items = append(items, CompletionItem{
							Label:         sym.Name,
							Kind:          sym.Kind,
							Detail:        sym.Signature,
							Documentation: sym.Docs,
							InsertText:    sym.Name,
							TargetSupport: sym.TargetSupport,
							SortPriority:  1,
						})
						for _, ch := range sym.Children {
							if ch.Public {
								items = append(items, CompletionItem{
									Label:         ch.Name,
									Kind:          ch.Kind,
									Detail:        ch.Signature,
									Documentation: ch.Docs,
									InsertText:    ch.Name,
									TargetSupport: ch.TargetSupport,
									SortPriority:  2,
								})
							}
						}
					}
				}
			}
		}
		return filterAndSortCompletions(items, prefix)
	}

	// Local variables in scope near cursor
	seen := map[string]bool{}
	if linesMap, ok := pa.LocalTypes[file]; ok {
		for l := line; l >= 1 && l >= line-45; l-- {
			for vName, vType := range linesMap[l] {
				if !seen[vName] && !strings.HasPrefix(vName, "_") {
					seen[vName] = true
					items = append(items, CompletionItem{
						Label:        vName,
						Kind:         SymbolVariable,
						Detail:       vType,
						InsertText:   vName,
						SortPriority: 1,
					})
				}
			}
		}
	}

	// Current module symbols & constructors
	for _, sym := range pa.SymbolsByMod[modName] {
		if !seen[sym.Name] {
			seen[sym.Name] = true
			items = append(items, CompletionItem{
				Label:         sym.Name,
				Kind:          sym.Kind,
				Detail:        sym.Signature,
				Documentation: sym.Docs,
				InsertText:    sym.Name,
				TargetSupport: sym.TargetSupport,
				SortPriority:  2,
			})
		}
		for _, ch := range sym.Children {
			if !seen[ch.Name] {
				seen[ch.Name] = true
				items = append(items, CompletionItem{
					Label:         ch.Name,
					Kind:          ch.Kind,
					Detail:        ch.Signature,
					Documentation: ch.Docs,
					InsertText:    ch.Name,
					TargetSupport: ch.TargetSupport,
					SortPriority:  2,
				})
			}
		}
	}

	// Imported module aliases
	if mod != nil {
		for _, imp := range mod.Imports {
			support := "universal"
			docs := "Imported module " + imp.ModulePath
			if std, ok := stdlibRegistry[imp.ModulePath]; ok {
				support = std.TargetSupport
				docs = std.Docs
			}
			items = append(items, CompletionItem{
				Label:         imp.Alias,
				Kind:          SymbolModule,
				Detail:        "import " + imp.ModulePath,
				Documentation: docs,
				InsertText:    imp.Alias,
				TargetSupport: support,
				SortPriority:  3,
			})
		}
	}

	// Prelude constructors & types
	for _, p := range []struct{ name, detail string; kind SymbolKind }{
		{"Ok", "Ok(value) -> Result(a, e)", SymbolConstructor},
		{"Error", "Error(err) -> Result(a, e)", SymbolConstructor},
		{"True", "Bool", SymbolConstructor},
		{"False", "Bool", SymbolConstructor},
		{"Nil", "Nil", SymbolConstructor},
		{"Int", "64-bit / arbitrary integer type", SymbolType},
		{"Float", "64-bit floating-point type", SymbolType},
		{"String", "UTF-8 string type", SymbolType},
		{"Bool", "Boolean type", SymbolType},
		{"List", "List(a)", SymbolType},
		{"Result", "Result(value, error)", SymbolType},
	} {
		items = append(items, CompletionItem{
			Label:         p.name,
			Kind:          p.kind,
			Detail:        p.detail,
			InsertText:    p.name,
			TargetSupport: "universal",
			SortPriority:  4,
		})
	}

	// Gleam Snippets & Keywords
	snippets := []CompletionItem{
		{Label: "pub fn", Kind: SymbolSnippet, Detail: "Public function declaration", InsertText: "pub fn name(arg: String) -> String {\n  todo\n}", SortPriority: 5},
		{Label: "fn", Kind: SymbolSnippet, Detail: "Private or anonymous function", InsertText: "fn(x) { x }", SortPriority: 5},
		{Label: "case", Kind: SymbolSnippet, Detail: "Exhaustive pattern matching expression", InsertText: "case value {\n  Ok(inner) -> inner\n  Error(_) -> todo\n}", SortPriority: 5},
		{Label: "pub type", Kind: SymbolSnippet, Detail: "Public custom Algebraic Data Type", InsertText: "pub type MyType {\n  VariantA(name: String)\n  VariantB\n}", SortPriority: 5},
		{Label: "let assert", Kind: SymbolSnippet, Detail: "Infallible pattern assertion binding", InsertText: "let assert Ok(value) = result", SortPriority: 5},
		{Label: "use", Kind: SymbolSnippet, Detail: "Callback flattening use expression", InsertText: "use value <- result.try(computation)", SortPriority: 5},
		{Label: "@external(javascript)", Kind: SymbolSnippet, Detail: "JavaScript ESM FFI binding", InsertText: "@external(javascript, \"./ffi.mjs\", \"func_name\")", TargetSupport: "javascript", SortPriority: 5},
		{Label: "@external(erlang)", Kind: SymbolSnippet, Detail: "BEAM / Erlang module FFI binding", InsertText: "@external(erlang, \"ffi_mod\", \"func_name\")", TargetSupport: "erlang", SortPriority: 5},
		{Label: "import", Kind: SymbolKeyword, Detail: "Import a Gleam module", InsertText: "import gleam/io", SortPriority: 6},
	}
	items = append(items, snippets...)

	return filterAndSortCompletions(items, prefix)
}

func filterAndSortCompletions(items []CompletionItem, prefix string) []CompletionItem {
	low := strings.ToLower(prefix)
	var out []CompletionItem
	for _, it := range items {
		if low == "" || strings.Contains(strings.ToLower(it.Label), low) {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		pi := strings.HasPrefix(strings.ToLower(out[i].Label), low)
		pj := strings.HasPrefix(strings.ToLower(out[j].Label), low)
		if pi != pj {
			return pi
		}
		if out[i].SortPriority != out[j].SortPriority {
			return out[i].SortPriority < out[j].SortPriority
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// Definition finds the declaration Location for the symbol under cursor.
func (pa *ProjectAnalysis) Definition(file string, line, col int) *Location {
	file = filepath.ToSlash(file)
	src, ok := pa.FileSources[file]
	if !ok {
		return nil
	}
	modName := pa.FileToMod[file]
	mod := pa.Modules[modName]
	if mod == nil {
		return nil
	}

	qualMod, word, _ := extractSymbolAt(src, line, col)
	if word == "" {
		return nil
	}

	if qualMod != "" {
		for _, imp := range mod.Imports {
			if imp.Alias == qualMod {
				if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
					for _, sym := range pa.SymbolsByMod[targetMod.Name] {
						if sym.Name == word {
							return &Location{File: sym.File, Span: sym.NameSpan}
						}
						for _, ch := range sym.Children {
							if ch.Name == word {
								return &Location{File: ch.File, Span: ch.NameSpan}
							}
						}
					}
				}
			}
		}
	}

	for _, sym := range pa.SymbolsByMod[modName] {
		if sym.Name == word {
			return &Location{File: sym.File, Span: sym.NameSpan}
		}
		for _, ch := range sym.Children {
			if ch.Name == word {
				return &Location{File: ch.File, Span: ch.NameSpan}
			}
		}
	}

	for _, imp := range mod.Imports {
		if imp.Alias == word {
			if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
				return &Location{
					File: targetMod.File,
					Span: Span{Start: Position{Line: 1, Column: 1}, End: Position{Line: 1, Column: 1}},
				}
			}
		}
	}

	// Local variable / parameter definition jump within the current file
	if linesMap, ok := pa.LocalTypes[file]; ok {
		for l := 1; l <= line; l++ {
			if vars, ok := linesMap[l]; ok {
				if _, exists := vars[word]; exists {
					return &Location{
						File: file,
						Span: Span{Start: Position{Line: l, Column: 1}, End: Position{Line: l, Column: 1 + len(word)}},
					}
				}
			}
		}
	}

	return nil
}

// References finds all occurrences of the symbol under cursor across all workspace .gleam files.
func (pa *ProjectAnalysis) References(file string, line, col int) []Location {
	file = filepath.ToSlash(file)
	src, ok := pa.FileSources[file]
	if !ok {
		return nil
	}
	_, word, _ := extractSymbolAt(src, line, col)
	if word == "" {
		return nil
	}

	var locs []Location
	var files []string
	for f := range pa.FileSources {
		files = append(files, f)
	}
	sort.Strings(files)

	for _, f := range files {
		fSrc := pa.FileSources[f]
		lines := strings.Split(fSrc, "\n")
		toks, _ := Tokenize(fSrc, false)
		for _, tok := range toks {
			if (tok.Kind == TokenIdent || tok.Kind == TokenTypeIdent) && tok.Literal == word {
				preview := ""
				if tok.Span.Start.Line-1 >= 0 && tok.Span.Start.Line-1 < len(lines) {
					preview = strings.TrimSpace(lines[tok.Span.Start.Line-1])
				}
				locs = append(locs, Location{
					File:    f,
					Span:    tok.Span,
					Preview: preview,
				})
			}
		}
	}
	return locs
}

// Rename produces safe cross-file TextEdits renaming the symbol under cursor to newName.
func (pa *ProjectAnalysis) Rename(file string, line, col int, newName string) ([]TextEdit, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return nil, fmt.Errorf("new symbol name cannot be empty")
	}
	refs := pa.References(file, line, col)
	if len(refs) == 0 {
		return nil, fmt.Errorf("no renameable symbol found at cursor")
	}
	var edits []TextEdit
	for _, r := range refs {
		edits = append(edits, TextEdit{
			File:        r.File,
			Span:        r.Span,
			Replacement: newName,
		})
	}
	return edits, nil
}

// WorkspaceSymbols searches all indexed symbols matching query.
func (pa *ProjectAnalysis) WorkspaceSymbols(query string) []SymbolInfo {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []SymbolInfo
	for _, syms := range pa.SymbolsByMod {
		for _, s := range syms {
			if q == "" || strings.Contains(strings.ToLower(s.Name), q) || strings.Contains(strings.ToLower(s.Module), q) {
				out = append(out, s)
			}
			for _, ch := range s.Children {
				if q == "" || strings.Contains(strings.ToLower(ch.Name), q) {
					out = append(out, ch)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Span.Start.Line < out[j].Span.Start.Line
	})
	return out
}

// Formatting helpers for Signatures & Types
func FormatTypeExpr(te *TypeExpr) string {
	if te == nil {
		return "Unknown"
	}
	switch te.Kind {
	case "tuple":
		var parts []string
		for _, a := range te.Args {
			parts = append(parts, FormatTypeExpr(a))
		}
		return "#(" + strings.Join(parts, ", ") + ")"
	case "fn":
		var parts []string
		for _, p := range te.Params {
			parts = append(parts, FormatTypeExpr(p))
		}
		return fmt.Sprintf("fn(%s) -> %s", strings.Join(parts, ", "), FormatTypeExpr(te.ReturnType))
	case "named":
		prefix := ""
		if te.Module != "" {
			prefix = te.Module + "."
		}
		if len(te.Args) == 0 {
			return prefix + te.Name
		}
		var args []string
		for _, a := range te.Args {
			args = append(args, FormatTypeExpr(a))
		}
		return fmt.Sprintf("%s%s(%s)", prefix, te.Name, strings.Join(args, ", "))
	default:
		return te.Name
	}
}

func formatFnSig(fd *FnDecl) string {
	var sb strings.Builder
	if fd.Public {
		sb.WriteString("pub ")
	}
	sb.WriteString("fn ")
	sb.WriteString(fd.Name)
	sb.WriteByte('(')
	for i, p := range fd.Params {
		if i > 0 {
			sb.WriteString(", ")
		}
		if p.Label != "" {
			sb.WriteString(p.Label + " ")
		}
		sb.WriteString(p.Name)
		if p.Type != nil {
			sb.WriteString(": " + FormatTypeExpr(p.Type))
		}
	}
	sb.WriteByte(')')
	if fd.ReturnType != nil {
		sb.WriteString(" -> " + FormatTypeExpr(fd.ReturnType))
	}
	return sb.String()
}

func formatTypeDeclSig(td *TypeDecl) string {
	var sb strings.Builder
	if td.Public {
		sb.WriteString("pub ")
	}
	if td.Opaque {
		sb.WriteString("opaque ")
	}
	sb.WriteString("type " + td.Name)
	if len(td.TypeParams) > 0 {
		sb.WriteString("(" + strings.Join(td.TypeParams, ", ") + ")")
	}
	if td.Alias != nil {
		sb.WriteString(" = " + FormatTypeExpr(td.Alias))
	}
	return sb.String()
}

func formatVariantSig(typeName string, v Variant) string {
	if len(v.Fields) == 0 {
		return fmt.Sprintf("%s -> %s", v.Name, typeName)
	}
	var fields []string
	for _, f := range v.Fields {
		if f.Label != "" {
			fields = append(fields, fmt.Sprintf("%s: %s", f.Label, FormatTypeExpr(f.Type)))
		} else {
			fields = append(fields, FormatTypeExpr(f.Type))
		}
	}
	return fmt.Sprintf("%s(%s) -> %s", v.Name, strings.Join(fields, ", "), typeName)
}

func quickLiteralType(e Expr) string {
	switch e.(type) {
	case *IntLit:
		return "Int"
	case *FloatLit:
		return "Float"
	case *StringLit:
		return "String"
	case *BoolLit:
		return "Bool"
	default:
		return "Unknown"
	}
}

func extractSymbolAt(src string, line, col int) (qualMod, word string, span Span) {
	lines := strings.Split(src, "\n")
	if line < 1 || line > len(lines) {
		return "", "", Span{}
	}
	row := lines[line-1]
	idx := col - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(row) {
		idx = len(row) - 1
	}
	if idx < 0 {
		return "", "", Span{}
	}
	isIdentChar := func(b byte) bool {
		return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	if !isIdentChar(row[idx]) && idx > 0 && isIdentChar(row[idx-1]) {
		idx--
	}
	if !isIdentChar(row[idx]) {
		return "", "", Span{}
	}
	start := idx
	for start > 0 && isIdentChar(row[start-1]) {
		start--
	}
	end := idx
	for end < len(row) && isIdentChar(row[end]) {
		end++
	}
	word = row[start:end]
	if start > 1 && row[start-1] == '.' {
		qEnd := start - 1
		qStart := qEnd
		for qStart > 0 && isIdentChar(row[qStart-1]) {
			qStart--
		}
		qualMod = row[qStart:qEnd]
	}
	return qualMod, word, Span{
		Start: Position{Line: line, Column: start + 1},
		End:   Position{Line: line, Column: end + 1},
	}
}

func extractCompletionContext(src string, line, col int) (qualMod, prefix string) {
	lines := strings.Split(src, "\n")
	if line < 1 || line > len(lines) {
		return "", ""
	}
	row := lines[line-1]
	idx := col - 1
	if idx > len(row) {
		idx = len(row)
	}
	if idx < 0 {
		idx = 0
	}
	isIdentChar := func(b byte) bool {
		return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	pStart := idx
	for pStart > 0 && isIdentChar(row[pStart-1]) {
		pStart--
	}
	prefix = row[pStart:idx]
	if pStart > 0 && row[pStart-1] == '.' {
		qEnd := pStart - 1
		qStart := qEnd
		for qStart > 0 && isIdentChar(row[qStart-1]) {
			qStart--
		}
		qualMod = row[qStart:qEnd]
	}
	return qualMod, prefix
}
