package gleam

import (
	"fmt"
	"hash/fnv"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type parsedModCacheEntry struct {
	src   string
	mod   *Module
	diags []Diagnostic
}

var (
	astParseCacheMu sync.RWMutex
	astParseCache   = map[string]parsedModCacheEntry{}
)

func cachedParseModule(modName, relPath, src string) (*Module, []Diagnostic) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(src))
	key := fmt.Sprintf("%s\x00%d:%x", relPath, len(src), h.Sum64())

	astParseCacheMu.RLock()
	if hit, ok := astParseCache[key]; ok && hit.src == src {
		astParseCacheMu.RUnlock()
		diagsCopy := make([]Diagnostic, len(hit.diags))
		copy(diagsCopy, hit.diags)
		return hit.mod, diagsCopy
	}
	astParseCacheMu.RUnlock()

	mod, diags := ParseModule(modName, relPath, src)
	diagsStored := make([]Diagnostic, len(diags))
	copy(diagsStored, diags)

	astParseCacheMu.Lock()
	if len(astParseCache) > 512 {
		astParseCache = map[string]parsedModCacheEntry{}
	}
	astParseCache[key] = parsedModCacheEntry{src: src, mod: mod, diags: diagsStored}
	astParseCacheMu.Unlock()
	return mod, diags
}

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
	addFn(intMod, "compare", "pub fn compare(a: Int, with b: Int) -> Order", "Order", "Compares two integers returning Order.")
	addFn(intMod, "divide", "pub fn divide(dividend: Int, by divisor: Int) -> Result(Int, Nil)", "Result(Int, Nil)", "Divides two integers returning Error(Nil) on zero.")
	addFn(intMod, "floor_divide", "pub fn floor_divide(dividend: Int, by divisor: Int) -> Result(Int, Nil)", "Result(Int, Nil)", "Performs floored integer division.")
	addFn(intMod, "remainder", "pub fn remainder(dividend: Int, by divisor: Int) -> Result(Int, Nil)", "Result(Int, Nil)", "Computes integer division remainder.")
	addFn(intMod, "modulo", "pub fn modulo(dividend: Int, by divisor: Int) -> Result(Int, Nil)", "Result(Int, Nil)", "Computes mathematical modulo.")
	addFn(intMod, "add", "pub fn add(a: Int, b: Int) -> Int", "Int", "Adds two integers.")
	addFn(intMod, "subtract", "pub fn subtract(a: Int, b: Int) -> Int", "Int", "Subtracts b from a.")
	addFn(intMod, "multiply", "pub fn multiply(a: Int, b: Int) -> Int", "Int", "Multiplies two integers.")
	addFn(intMod, "negate", "pub fn negate(x: Int) -> Int", "Int", "Negates an integer.")
	addFn(intMod, "to_base_string", "pub fn to_base_string(x: Int, base: Int) -> Result(String, Nil)", "Result(String, Nil)", "Formats an integer in the given base (2..36).")
	addFn(intMod, "base_parse", "pub fn base_parse(string: String, base: Int) -> Result(Int, Nil)", "Result(Int, Nil)", "Parses an integer string in base 2..36.")
	addFn(intMod, "to_base2", "pub fn to_base2(x: Int) -> String", "String", "Formats an integer in binary.")
	addFn(intMod, "to_base8", "pub fn to_base8(x: Int) -> String", "String", "Formats an integer in octal.")
	addFn(intMod, "to_base16", "pub fn to_base16(x: Int) -> String", "String", "Formats an integer in hexadecimal.")
	addFn(intMod, "to_base36", "pub fn to_base36(x: Int) -> String", "String", "Formats an integer in base 36.")
	addFn(intMod, "bitwise_and", "pub fn bitwise_and(x: Int, y: Int) -> Int", "Int", "Bitwise AND.")
	addFn(intMod, "bitwise_not", "pub fn bitwise_not(x: Int) -> Int", "Int", "Bitwise NOT.")
	addFn(intMod, "bitwise_or", "pub fn bitwise_or(x: Int, y: Int) -> Int", "Int", "Bitwise inclusive OR.")
	addFn(intMod, "bitwise_exclusive_or", "pub fn bitwise_exclusive_or(x: Int, y: Int) -> Int", "Int", "Bitwise XOR.")
	addFn(intMod, "bitwise_shift_left", "pub fn bitwise_shift_left(x: Int, y: Int) -> Int", "Int", "Bitwise left shift.")
	addFn(intMod, "bitwise_shift_right", "pub fn bitwise_shift_right(x: Int, y: Int) -> Int", "Int", "Bitwise right shift.")
	addFn(intMod, "digits", "pub fn digits(x: Int, base: Int) -> Result(List(Int), Nil)", "Result(List(Int), Nil)", "Splits integer into digits in base.")
	addFn(intMod, "undigits", "pub fn undigits(numbers: List(Int), base: Int) -> Result(Int, Nil)", "Result(Int, Nil)", "Joins digits in base into an integer.")

	floatMod := addMod("gleam/float", "universal", "Functions for working with 64-bit IEEE floating point numbers.")
	addFn(floatMod, "to_string", "pub fn to_string(x: Float) -> String", "String", "Formats a Float as a String.")
	addFn(floatMod, "parse", "pub fn parse(string: String) -> Result(Float, Nil)", "Result(Float, Nil)", "Parses a Float from a String.")
	addFn(floatMod, "round", "pub fn round(x: Float) -> Int", "Int", "Rounds a Float to the nearest Int.")
	addFn(floatMod, "truncate", "pub fn truncate(x: Float) -> Int", "Int", "Truncates a Float toward zero.")
	addFn(floatMod, "ceiling", "pub fn ceiling(x: Float) -> Float", "Float", "Smallest integral Float >= x.")
	addFn(floatMod, "floor", "pub fn floor(x: Float) -> Float", "Float", "Largest integral Float <= x.")
	addFn(floatMod, "clamp", "pub fn clamp(x: Float, min: Float, max: Float) -> Float", "Float", "Clamps a Float between min and max.")
	addFn(floatMod, "min", "pub fn min(a: Float, b: Float) -> Float", "Float", "Returns the smaller of two floats.")
	addFn(floatMod, "max", "pub fn max(a: Float, b: Float) -> Float", "Float", "Returns the larger of two floats.")
	addFn(floatMod, "compare", "pub fn compare(a: Float, with b: Float) -> Order", "Order", "Compares two floats.")
	addFn(floatMod, "loosely_compare", "pub fn loosely_compare(a: Float, with b: Float, tolerating tolerance: Float) -> Order", "Order", "Compares two floats within a tolerance.")
	addFn(floatMod, "loosely_equals", "pub fn loosely_equals(a: Float, with b: Float, tolerating tolerance: Float) -> Bool", "Bool", "Checks equality within tolerance.")
	addFn(floatMod, "negate", "pub fn negate(x: Float) -> Float", "Float", "Negates a float.")
	addFn(floatMod, "absolute_value", "pub fn absolute_value(x: Float) -> Float", "Float", "Absolute value of a float.")
	addFn(floatMod, "power", "pub fn power(base: Float, of exponent: Float) -> Result(Float, Nil)", "Result(Float, Nil)", "Raises float base to exponent.")
	addFn(floatMod, "square_root", "pub fn square_root(x: Float) -> Result(Float, Nil)", "Result(Float, Nil)", "Computes square root of non-negative float.")
	addFn(floatMod, "divide", "pub fn divide(a: Float, by b: Float) -> Result(Float, Nil)", "Result(Float, Nil)", "Divides two floats safely.")
	addFn(floatMod, "add", "pub fn add(a: Float, b: Float) -> Float", "Float", "Adds two floats.")
	addFn(floatMod, "subtract", "pub fn subtract(a: Float, b: Float) -> Float", "Float", "Subtracts two floats.")
	addFn(floatMod, "multiply", "pub fn multiply(a: Float, b: Float) -> Float", "Float", "Multiplies two floats.")
	addFn(floatMod, "modulo", "pub fn modulo(dividend: Float, by divisor: Float) -> Result(Float, Nil)", "Result(Float, Nil)", "Computes floating-point modulo.")
	addFn(floatMod, "sum", "pub fn sum(numbers: List(Float)) -> Float", "Float", "Sums a list of floats.")
	addFn(floatMod, "product", "pub fn product(numbers: List(Float)) -> Float", "Float", "Multiplies a list of floats.")
	addFn(floatMod, "random", "pub fn random() -> Float", "Float", "Generates a random float in [0.0, 1.0).")
	addFn(floatMod, "to_precision", "pub fn to_precision(x: Float, precision: Int) -> Float", "Float", "Rounds a float to decimal precision.")

	strMod := addMod("gleam/string", "universal", "UTF-8 string manipulation functions.")
	addFn(strMod, "is_empty", "pub fn is_empty(str: String) -> Bool", "Bool", "Returns True if the string is empty.")
	addFn(strMod, "length", "pub fn length(string: String) -> Int", "Int", "Counts grapheme clusters in a String.")
	addFn(strMod, "byte_size", "pub fn byte_size(string: String) -> Int", "Int", "Returns the number of UTF-8 bytes in a String.")
	addFn(strMod, "uppercase", "pub fn uppercase(string: String) -> String", "String", "Converts all characters to uppercase.")
	addFn(strMod, "lowercase", "pub fn lowercase(string: String) -> String", "String", "Converts all characters to lowercase.")
	addFn(strMod, "capitalise", "pub fn capitalise(string: String) -> String", "String", "Capitalises the first grapheme and lowercases the rest.")
	addFn(strMod, "compare", "pub fn compare(a: String, b: String) -> Order", "Order", "Compares two strings lexicographically.")
	addFn(strMod, "trim", "pub fn trim(string: String) -> String", "String", "Removes leading and trailing whitespace.")
	addFn(strMod, "trim_start", "pub fn trim_start(string: String) -> String", "String", "Removes leading whitespace.")
	addFn(strMod, "trim_end", "pub fn trim_end(string: String) -> String", "String", "Removes trailing whitespace.")
	addFn(strMod, "trim_left", "pub fn trim_left(string: String) -> String", "String", "Removes leading whitespace.")
	addFn(strMod, "trim_right", "pub fn trim_right(string: String) -> String", "String", "Removes trailing whitespace.")
	addFn(strMod, "drop_start", "pub fn drop_start(from string: String, up_to num_graphemes: Int) -> String", "String", "Drops up to N graphemes from the start of a string.")
	addFn(strMod, "drop_end", "pub fn drop_end(from string: String, up_to num_graphemes: Int) -> String", "String", "Drops up to N graphemes from the end of a string.")
	addFn(strMod, "drop_left", "pub fn drop_left(from string: String, up_to num_graphemes: Int) -> String", "String", "Drops graphemes from the start of a string.")
	addFn(strMod, "drop_right", "pub fn drop_right(from string: String, up_to num_graphemes: Int) -> String", "String", "Drops graphemes from the end of a string.")
	addFn(strMod, "slice", "pub fn slice(from string: String, at_index idx: Int, length len: Int) -> String", "String", "Extracts a grapheme slice from a string.")
	addFn(strMod, "crop", "pub fn crop(from string: String, before substring: String) -> String", "String", "Drops prefix before the first occurrence of substring.")
	addFn(strMod, "split", "pub fn split(x: String, on substring: String) -> List(String)", "List(String)", "Splits a string on a delimiter.")
	addFn(strMod, "split_once", "pub fn split_once(x: String, on substring: String) -> Result(#(String, String), Nil)", "Result(#(String, String), Nil)", "Splits a string on the first occurrence of substring.")
	addFn(strMod, "join", "pub fn join(strings: List(String), with separator: String) -> String", "String", "Joins a list of strings using a separator.")
	addFn(strMod, "concat", "pub fn concat(strings: List(String)) -> String", "String", "Concatenates a list of strings.")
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
	addFn(strMod, "pad_left", "pub fn pad_left(string: String, to size: Int, with pad: String) -> String", "String", "Pads start of string to target length.")
	addFn(strMod, "pad_right", "pub fn pad_right(string: String, to size: Int, with pad: String) -> String", "String", "Pads end of string to target length.")
	addFn(strMod, "first", "pub fn first(string: String) -> Result(String, Nil)", "Result(String, Nil)", "Returns the first grapheme of a string.")
	addFn(strMod, "last", "pub fn last(string: String) -> Result(String, Nil)", "Result(String, Nil)", "Returns the last grapheme of a string.")
	addFn(strMod, "pop_grapheme", "pub fn pop_grapheme(string: String) -> Result(#(String, String), Nil)", "Result(#(String, String), Nil)", "Splits off the first grapheme and remaining string.")
	addFn(strMod, "to_graphemes", "pub fn to_graphemes(string: String) -> List(String)", "List(String)", "Splits a string into a list of graphemes.")
	addFn(strMod, "to_option", "pub fn to_option(string: String) -> Option(String)", "Option(String)", "Returns None for empty string, Some(string) otherwise.")
	addFn(strMod, "to_utf_codepoints", "pub fn to_utf_codepoints(string: String) -> List(UtfCodepoint)", "List(UtfCodepoint)", "Converts string to UTF codepoints.")
	addFn(strMod, "from_utf_codepoints", "pub fn from_utf_codepoints(utf_codepoints: List(UtfCodepoint)) -> String", "String", "Creates string from UTF codepoints.")
	addFn(strMod, "utf_codepoint", "pub fn utf_codepoint(value: Int) -> Result(UtfCodepoint, Nil)", "Result(UtfCodepoint, Nil)", "Converts integer to UtfCodepoint.")
	addFn(strMod, "utf_codepoint_to_int", "pub fn utf_codepoint_to_int(cp: UtfCodepoint) -> Int", "Int", "Converts UtfCodepoint to integer.")

	listMod := addMod("gleam/list", "universal", "Immutable singly-linked list operations.")
	addFn(listMod, "is_empty", "pub fn is_empty(list: List(a)) -> Bool", "Bool", "Returns True if list has no elements.")
	addFn(listMod, "map", "pub fn map(list: List(a), with fun: fn(a) -> b) -> List(b)", "List(b)", "Transforms each element of a list with fun.")
	addFn(listMod, "filter", "pub fn filter(list: List(a), keeping predicate: fn(a) -> Bool) -> List(a)", "List(a)", "Keeps elements where predicate returns True.")
	addFn(listMod, "filter_map", "pub fn filter_map(list: List(a), with fun: fn(a) -> Result(b, e)) -> List(b)", "List(b)", "Maps over list keeping only Ok values.")
	addFn(listMod, "flat_map", "pub fn flat_map(over list: List(a), with fun: fn(a) -> List(b)) -> List(b)", "List(b)", "Maps over a list and flattens the resulting lists.")
	addFn(listMod, "find_map", "pub fn find_map(in list: List(a), with fun: fn(a) -> Result(b, c)) -> Result(b, Nil)", "Result(b, Nil)", "Returns the first Ok value produced by fun.")
	addFn(listMod, "try_map", "pub fn try_map(over list: List(a), with fun: fn(a) -> Result(b, e)) -> Result(List(b), e)", "Result(List(b), e)", "Maps a fallible function over a list, stopping on first Error.")
	addFn(listMod, "try_fold", "pub fn try_fold(over list: List(a), from initial: acc, with fun: fn(acc, a) -> Result(acc, e)) -> Result(acc, e)", "Result(acc, e)", "Folds over a list with early return on Error.")
	addFn(listMod, "try_each", "pub fn try_each(over list: List(a), with fun: fn(a) -> Result(b, e)) -> Result(Nil, e)", "Result(Nil, e)", "Calls fallible fun for each item, stopping on Error.")
	addFn(listMod, "fold", "pub fn fold(over list: List(a), from initial: acc, with fun: fn(acc, a) -> acc) -> acc", "acc", "Reduces a list from left to right.")
	addFn(listMod, "fold_right", "pub fn fold_right(over list: List(a), from initial: acc, with fun: fn(acc, a) -> acc) -> acc", "acc", "Reduces a list from right to left.")
	addFn(listMod, "fold_until", "pub fn fold_until(over list: List(a), from initial: acc, with fun: fn(acc, a) -> ContinueOrStop(acc)) -> acc", "acc", "Folds until Stop is returned.")
	addFn(listMod, "reduce", "pub fn reduce(over list: List(a), with fun: fn(a, a) -> a) -> Result(a, Nil)", "Result(a, Nil)", "Reduces non-empty list without initial value.")
	addFn(listMod, "scan", "pub fn scan(over list: List(a), from initial: acc, with fun: fn(acc, a) -> acc) -> List(acc)", "List(acc)", "Returns list of intermediate fold accumulators.")
	addFn(listMod, "each", "pub fn each(list: List(a), f: fn(a) -> b) -> Nil", "Nil", "Runs a side-effecting function on every list element.")
	addFn(listMod, "length", "pub fn length(of list: List(a)) -> Int", "Int", "Counts elements in a list.")
	addFn(listMod, "count", "pub fn count(list: List(a), where predicate: fn(a) -> Bool) -> Int", "Int", "Counts elements matching predicate.")
	addFn(listMod, "reverse", "pub fn reverse(list: List(a)) -> List(a)", "List(a)", "Returns a new list in reverse order.")
	addFn(listMod, "prepend", "pub fn prepend(to list: List(a), this item: a) -> List(a)", "List(a)", "Prepends an item to a list.")
	addFn(listMod, "append", "pub fn append(first: List(a), second: List(a)) -> List(a)", "List(a)", "Concatenates two lists.")
	addFn(listMod, "flatten", "pub fn flatten(lists: List(List(a))) -> List(a)", "List(a)", "Flattens a list of lists into a single list.")
	addFn(listMod, "concat", "pub fn concat(lists: List(List(a))) -> List(a)", "List(a)", "Concatenates a list of lists.")
	addFn(listMod, "first", "pub fn first(list: List(a)) -> Result(a, Nil)", "Result(a, Nil)", "Gets the first element of a list.")
	addFn(listMod, "last", "pub fn last(list: List(a)) -> Result(a, Nil)", "Result(a, Nil)", "Gets the last element of a list.")
	addFn(listMod, "rest", "pub fn rest(list: List(a)) -> Result(List(a), Nil)", "Result(List(a), Nil)", "Returns all elements after the first.")
	addFn(listMod, "find", "pub fn find(in list: List(a), one_that is_desired: fn(a) -> Bool) -> Result(a, Nil)", "Result(a, Nil)", "Finds the first matching element.")
	addFn(listMod, "contains", "pub fn contains(list: List(a), any elem: a) -> Bool", "Bool", "Returns True if list contains elem.")
	addFn(listMod, "range", "pub fn range(from start: Int, to stop: Int) -> List(Int)", "List(Int)", "Creates an inclusive range of integers from start to stop.")
	addFn(listMod, "repeat", "pub fn repeat(item a: a, times times: Int) -> List(a)", "List(a)", "Creates a list repeating item N times.")
	addFn(listMod, "wrap", "pub fn wrap(item: a) -> List(a)", "List(a)", "Wraps a single value in a one-element list.")
	addFn(listMod, "take", "pub fn take(from list: List(a), up_to n: Int) -> List(a)", "List(a)", "Takes up to the first n elements.")
	addFn(listMod, "drop", "pub fn drop(from list: List(a), up_to n: Int) -> List(a)", "List(a)", "Drops up to the first n elements.")
	addFn(listMod, "take_while", "pub fn take_while(in list: List(a), satisfying predicate: fn(a) -> Bool) -> List(a)", "List(a)", "Takes leading elements satisfying predicate.")
	addFn(listMod, "drop_while", "pub fn drop_while(in list: List(a), satisfying predicate: fn(a) -> Bool) -> List(a)", "List(a)", "Drops leading elements satisfying predicate.")
	addFn(listMod, "split", "pub fn split(list list: List(a), at index: Int) -> #(List(a), List(a))", "#(List(a), List(a))", "Splits list at index.")
	addFn(listMod, "split_while", "pub fn split_while(list list: List(a), satisfying predicate: fn(a) -> Bool) -> #(List(a), List(a))", "#(List(a), List(a))", "Splits list where predicate turns False.")
	addFn(listMod, "partition", "pub fn partition(list: List(a), with categorise: fn(a) -> Bool) -> #(List(a), List(a))", "#(List(a), List(a))", "Partitions list into matching and non-matching elements.")
	addFn(listMod, "zip", "pub fn zip(list: List(a), with other: List(b)) -> List(#(a, b))", "List(#(a, b))", "Pairs elements of two lists into tuples.")
	addFn(listMod, "strict_zip", "pub fn strict_zip(list: List(a), with other: List(b)) -> Result(List(#(a, b)), Nil)", "Result(List(#(a, b)), Nil)", "Zips two equal-length lists.")
	addFn(listMod, "unzip", "pub fn unzip(input: List(#(a, b))) -> #(List(a), List(b))", "#(List(a), List(b))", "Splits a list of 2-tuples into two lists.")
	addFn(listMod, "index_map", "pub fn index_map(list: List(a), with fun: fn(a, Int) -> b) -> List(b)", "List(b)", "Maps over list providing element and 0-based index.")
	addFn(listMod, "index_fold", "pub fn index_fold(over list: List(a), from initial: acc, with fun: fn(acc, a, Int) -> acc) -> acc", "acc", "Folds over list with element index.")
	addFn(listMod, "any", "pub fn any(in list: List(a), satisfying predicate: fn(a) -> Bool) -> Bool", "Bool", "Returns True if any element satisfies predicate.")
	addFn(listMod, "all", "pub fn all(in list: List(a), satisfying predicate: fn(a) -> Bool) -> Bool", "Bool", "Returns True if all elements satisfy predicate.")
	addFn(listMod, "unique", "pub fn unique(list: List(a)) -> List(a)", "List(a)", "Removes duplicate elements preserving order.")
	addFn(listMod, "intersperse", "pub fn intersperse(list: List(a), with elem: a) -> List(a)", "List(a)", "Inserts elem between each list element.")
	addFn(listMod, "interleave", "pub fn interleave(list: List(List(a))) -> List(a)", "List(a)", "Interleaves elements from sublists.")
	addFn(listMod, "transpose", "pub fn transpose(list_of_lists: List(List(a))) -> List(List(a))", "List(List(a))", "Transposes rows and columns.")
	addFn(listMod, "sort", "pub fn sort(list: List(a), by compare: fn(a, a) -> Order) -> List(a)", "List(a)", "Sorts a list using a comparison function.")
	addFn(listMod, "max", "pub fn max(over list: List(a), with compare: fn(a, a) -> Order) -> Result(a, Nil)", "Result(a, Nil)", "Finds maximum element in a list.")
	addFn(listMod, "group", "pub fn group(list: List(v), by key: fn(v) -> k) -> Dict(k, List(v))", "Dict(k, List(v))", "Groups list items into a Dict by key function.")
	addFn(listMod, "chunk", "pub fn chunk(in list: List(a), by f: fn(a) -> k) -> List(List(a))", "List(List(a))", "Chunks consecutive items sharing the same key.")
	addFn(listMod, "sized_chunk", "pub fn sized_chunk(in list: List(a), into count: Int) -> List(List(a))", "List(List(a))", "Splits list into chunks of size count.")
	addFn(listMod, "window", "pub fn window(list: List(a), by n: Int) -> List(List(a))", "List(List(a))", "Sliding windows of size n.")
	addFn(listMod, "window_by_2", "pub fn window_by_2(list: List(a)) -> List(#(a, a))", "List(#(a, a))", "Sliding pairs of adjacent elements.")
	addFn(listMod, "combinations", "pub fn combinations(items: List(a), by n: Int) -> List(List(a))", "List(List(a))", "Generates n-combinations of list.")
	addFn(listMod, "combination_pairs", "pub fn combination_pairs(items: List(a)) -> List(#(a, a))", "List(#(a, a))", "Generates 2-combinations of list.")
	addFn(listMod, "shuffle", "pub fn shuffle(list: List(a)) -> List(a)", "List(a)", "Randomly shuffles a list.")
	addFn(listMod, "sample", "pub fn sample(list: List(a), k: Int) -> List(a)", "List(a)", "Randomly samples k elements from list.")
	addFn(listMod, "key_find", "pub fn key_find(in keyword_list: List(#(k, v)), desired_key: k) -> Result(v, Nil)", "Result(v, Nil)", "Finds value by key in a tuple association list.")
	addFn(listMod, "key_filter", "pub fn key_filter(in keyword_list: List(#(k, v)), desired_key: k) -> List(v)", "List(v)", "Finds all values matching key in a tuple list.")
	addFn(listMod, "key_pop", "pub fn key_pop(haystack: List(#(k, v)), key: k) -> Result(#(v, List(#(k, v))), Nil)", "Result(#(v, List(#(k, v))), Nil)", "Removes and returns first matching key-value pair.")
	addFn(listMod, "key_set", "pub fn key_set(in list: List(#(k, v)), key: k, value: v) -> List(#(k, v))", "List(#(k, v))", "Sets or appends a key-value tuple.")

	resMod := addMod("gleam/result", "universal", "Error handling with Result(value, error).")
	addFn(resMod, "map", "pub fn map(over result: Result(a, e), with fun: fn(a) -> b) -> Result(b, e)", "Result(b, e)", "Transforms an Ok value.")
	addFn(resMod, "map_error", "pub fn map_error(over result: Result(a, e), with fun: fn(e) -> f) -> Result(a, f)", "Result(a, f)", "Transforms an Error value.")
	addFn(resMod, "try", "pub fn try(result: Result(a, e), apply fun: fn(a) -> Result(b, e)) -> Result(b, e)", "Result(b, e)", "Chains fallible computations (great with `use`!).")
	addFn(resMod, "then", "pub fn then(result: Result(a, e), apply fun: fn(a) -> Result(b, e)) -> Result(b, e)", "Result(b, e)", "Alias for result.try.")
	addFn(resMod, "flatten", "pub fn flatten(result: Result(Result(a, e), e)) -> Result(a, e)", "Result(a, e)", "Flattens nested Result.")
	addFn(resMod, "unwrap", "pub fn unwrap(result: Result(a, e), or default: a) -> a", "a", "Extracts Ok value or returns default.")
	addFn(resMod, "lazy_unwrap", "pub fn lazy_unwrap(result: Result(a, e), or default: fn() -> a) -> a", "a", "Extracts Ok value or evaluates fallback closure.")
	addFn(resMod, "unwrap_error", "pub fn unwrap_error(result: Result(a, e), or default: e) -> e", "e", "Extracts Error value or returns default.")
	addFn(resMod, "unwrap_both", "pub fn unwrap_both(result: Result(a, a)) -> a", "a", "Extracts inner value when Ok and Error share type.")
	addFn(resMod, "or", "pub fn or(first: Result(a, e), second: Result(a, e)) -> Result(a, e)", "Result(a, e)", "Returns first if Ok, otherwise second.")
	addFn(resMod, "lazy_or", "pub fn lazy_or(first: Result(a, e), second: fn() -> Result(a, e)) -> Result(a, e)", "Result(a, e)", "Returns first if Ok, otherwise calls second.")
	addFn(resMod, "all", "pub fn all(results: List(Result(a, e))) -> Result(List(a), e)", "Result(List(a), e)", "Combines a list of Results into a single Result.")
	addFn(resMod, "partition", "pub fn partition(results: List(Result(a, e))) -> #(List(a), List(e))", "#(List(a), List(e))", "Separates Ok and Error values.")
	addFn(resMod, "values", "pub fn values(results: List(Result(a, e))) -> List(a)", "List(a)", "Extracts all Ok values from a list of Results.")
	addFn(resMod, "replace", "pub fn replace(result: Result(a, e), value: b) -> Result(b, e)", "Result(b, e)", "Replaces Ok value with a constant.")
	addFn(resMod, "replace_error", "pub fn replace_error(result: Result(a, e), error: f) -> Result(a, f)", "Result(a, f)", "Replaces Error value with a constant.")
	addFn(resMod, "nil_error", "pub fn nil_error(result: Result(a, e)) -> Result(a, Nil)", "Result(a, Nil)", "Replaces any Error value with Nil.")
	addFn(resMod, "is_ok", "pub fn is_ok(result: Result(a, e)) -> Bool", "Bool", "Returns True if result is Ok.")
	addFn(resMod, "is_error", "pub fn is_error(result: Result(a, e)) -> Bool", "Bool", "Returns True if result is Error.")

	optMod := addMod("gleam/option", "universal", "Optional values: Some(a) or None.")
	optMod.Types["Option"] = SymbolInfo{Name: "Option", Kind: SymbolType, Module: "gleam/option", Signature: "pub type Option(a) { Some(a) None }", TargetSupport: "universal"}
	addFn(optMod, "unwrap", "pub fn unwrap(option: Option(a), or default: a) -> a", "a", "Unwraps Some(x) or returns default.")
	addFn(optMod, "lazy_unwrap", "pub fn lazy_unwrap(option: Option(a), or default: fn() -> a) -> a", "a", "Unwraps Some(x) or calls fallback.")
	addFn(optMod, "map", "pub fn map(over option: Option(a), with fun: fn(a) -> b) -> Option(b)", "Option(b)", "Transforms inner value of Option.")
	addFn(optMod, "then", "pub fn then(option: Option(a), apply fun: fn(a) -> Option(b)) -> Option(b)", "Option(b)", "Chains Option-producing functions.")
	addFn(optMod, "flatten", "pub fn flatten(option: Option(Option(a))) -> Option(a)", "Option(a)", "Flattens nested Option.")
	addFn(optMod, "or", "pub fn or(first: Option(a), second: Option(a)) -> Option(a)", "Option(a)", "Returns first if Some, otherwise second.")
	addFn(optMod, "lazy_or", "pub fn lazy_or(first: Option(a), second: fn() -> Option(a)) -> Option(a)", "Option(a)", "Returns first if Some, otherwise calls second.")
	addFn(optMod, "values", "pub fn values(options: List(Option(a))) -> List(a)", "List(a)", "Extracts all Some values from a list.")
	addFn(optMod, "all", "pub fn all(list: List(Option(a))) -> Option(List(a))", "Option(List(a))", "Combines list of Options if all are Some.")
	addFn(optMod, "is_some", "pub fn is_some(option: Option(a)) -> Bool", "Bool", "Returns True if Some.")
	addFn(optMod, "is_none", "pub fn is_none(option: Option(a)) -> Bool", "Bool", "Returns True if None.")
	addFn(optMod, "to_result", "pub fn to_result(option: Option(a), e) -> Result(a, e)", "Result(a, e)", "Converts Some(x) to Ok(x) and None to Error(e).")
	addFn(optMod, "from_result", "pub fn from_result(result: Result(a, e)) -> Option(a)", "Option(a)", "Converts Ok(x) to Some(x) and Error(_) to None.")

	boolMod := addMod("gleam/bool", "universal", "Boolean helper utilities and guards.")
	addFn(boolMod, "to_string", "pub fn to_string(bool: Bool) -> String", "String", "Returns \"True\" or \"False\".")
	addFn(boolMod, "to_int", "pub fn to_int(bool: Bool) -> Int", "Int", "Returns 1 for True and 0 for False.")
	addFn(boolMod, "negate", "pub fn negate(bool: Bool) -> Bool", "Bool", "Returns the logical negation.")
	addFn(boolMod, "and", "pub fn and(a: Bool, b: Bool) -> Bool", "Bool", "Logical AND.")
	addFn(boolMod, "or", "pub fn or(a: Bool, b: Bool) -> Bool", "Bool", "Logical OR.")
	addFn(boolMod, "nor", "pub fn nor(a: Bool, b: Bool) -> Bool", "Bool", "Logical NOR.")
	addFn(boolMod, "nand", "pub fn nand(a: Bool, b: Bool) -> Bool", "Bool", "Logical NAND.")
	addFn(boolMod, "exclusive_or", "pub fn exclusive_or(a: Bool, b: Bool) -> Bool", "Bool", "Logical XOR.")
	addFn(boolMod, "exclusive_nor", "pub fn exclusive_nor(a: Bool, b: Bool) -> Bool", "Bool", "Logical XNOR.")
	addFn(boolMod, "compare", "pub fn compare(a: Bool, with b: Bool) -> Order", "Order", "Compares two Booleans.")
	addFn(boolMod, "guard", "pub fn guard(when requirement: Bool, return consequence: b, otherwise alternative: fn() -> b) -> b", "b", "Early return helper used with `use <- bool.guard(...)`.")
	addFn(boolMod, "lazy_guard", "pub fn lazy_guard(when requirement: Bool, return consequence: fn() -> b, otherwise alternative: fn() -> b) -> b", "b", "Lazy early return guard.")

	dictMod := addMod("gleam/dict", "universal", "Key-value hash map dictionary.")
	dictMod.Types["Dict"] = SymbolInfo{Name: "Dict", Kind: SymbolType, Module: "gleam/dict", Signature: "pub type Dict(key, value)", TargetSupport: "universal"}
	addFn(dictMod, "new", "pub fn new() -> Dict(k, v)", "Dict(k, v)", "Creates an empty dictionary.")
	addFn(dictMod, "is_empty", "pub fn is_empty(dict: Dict(k, v)) -> Bool", "Bool", "Returns True if dictionary has 0 entries.")
	addFn(dictMod, "has_key", "pub fn has_key(dict: Dict(k, v), key: k) -> Bool", "Bool", "Returns True if key exists in dictionary.")
	addFn(dictMod, "insert", "pub fn insert(into dict: Dict(k, v), for key: k, insert value: v) -> Dict(k, v)", "Dict(k, v)", "Inserts or updates a key-value pair.")
	addFn(dictMod, "get", "pub fn get(from dict: Dict(k, v), get key: k) -> Result(v, Nil)", "Result(v, Nil)", "Looks up a value by key.")
	addFn(dictMod, "delete", "pub fn delete(from dict: Dict(k, v), delete key: k) -> Dict(k, v)", "Dict(k, v)", "Removes a key from the dictionary.")
	addFn(dictMod, "drop", "pub fn drop(from dict: Dict(k, v), drop disallowed_keys: List(k)) -> Dict(k, v)", "Dict(k, v)", "Drops all specified keys from dictionary.")
	addFn(dictMod, "take", "pub fn take(from dict: Dict(k, v), keeping desired_keys: List(k)) -> Dict(k, v)", "Dict(k, v)", "Keeps only the specified keys in dictionary.")
	addFn(dictMod, "filter", "pub fn filter(in dict: Dict(k, v), keeping predicate: fn(k, v) -> Bool) -> Dict(k, v)", "Dict(k, v)", "Keeps entries where predicate(key, value) returns True.")
	addFn(dictMod, "map_values", "pub fn map_values(in dict: Dict(k, a), with fun: fn(k, a) -> b) -> Dict(k, b)", "Dict(k, b)", "Transforms every value in dictionary using fun(key, value).")
	addFn(dictMod, "merge", "pub fn merge(into dict: Dict(k, v), from new_entries: Dict(k, v)) -> Dict(k, v)", "Dict(k, v)", "Merges two dictionaries, preferring values from second.")
	addFn(dictMod, "combine", "pub fn combine(dict: Dict(k, v), other: Dict(k, v), with fun: fn(v, v) -> v) -> Dict(k, v)", "Dict(k, v)", "Merges two dictionaries resolving collisions via fun.")
	addFn(dictMod, "upsert", "pub fn upsert(in dict: Dict(k, v), update key: k, with fun: fn(Option(v)) -> v) -> Dict(k, v)", "Dict(k, v)", "Inserts or updates a key via Option callback.")
	addFn(dictMod, "fold", "pub fn fold(over dict: Dict(k, v), from initial: acc, with fun: fn(acc, k, v) -> acc) -> acc", "acc", "Folds over all key-value entries.")
	addFn(dictMod, "each", "pub fn each(dict: Dict(k, v), fun: fn(k, v) -> a) -> Nil", "Nil", "Runs fun(key, value) on every entry.")
	addFn(dictMod, "size", "pub fn size(dict: Dict(k, v)) -> Int", "Int", "Returns number of entries.")
	addFn(dictMod, "keys", "pub fn keys(dict: Dict(k, v)) -> List(k)", "List(k)", "Returns all keys.")
	addFn(dictMod, "values", "pub fn values(dict: Dict(k, v)) -> List(v)", "List(v)", "Returns all values.")
	addFn(dictMod, "from_list", "pub fn from_list(list: List(#(k, v))) -> Dict(k, v)", "Dict(k, v)", "Creates a Dict from a list of key-value tuples.")
	addFn(dictMod, "to_list", "pub fn to_list(dict: Dict(k, v)) -> List(#(k, v))", "List(#(k, v))", "Converts a Dict to a list of tuples.")

	pairMod := addMod("gleam/pair", "universal", "2-tuple pair helper functions.")
	addFn(pairMod, "new", "pub fn new(first: a, second: b) -> #(a, b)", "#(a, b)", "Creates a 2-tuple.")
	addFn(pairMod, "first", "pub fn first(pair: #(a, b)) -> a", "a", "Returns the first element of a pair.")
	addFn(pairMod, "second", "pub fn second(pair: #(a, b)) -> b", "b", "Returns the second element of a pair.")
	addFn(pairMod, "swap", "pub fn swap(pair: #(a, b)) -> #(b, a)", "#(b, a)", "Swaps elements of a pair.")
	addFn(pairMod, "map_first", "pub fn map_first(of pair: #(a, b), with fun: fn(a) -> c) -> #(c, b)", "#(c, b)", "Maps the first element of a pair.")
	addFn(pairMod, "map_second", "pub fn map_second(of pair: #(a, b), with fun: fn(b) -> c) -> #(a, c)", "#(a, c)", "Maps the second element of a pair.")

	orderMod := addMod("gleam/order", "universal", "Comparison ordering type: Lt, Eq, Gt.")
	orderMod.Types["Order"] = SymbolInfo{Name: "Order", Kind: SymbolType, Module: "gleam/order", Signature: "pub type Order { Lt Eq Gt }", TargetSupport: "universal"}
	addFn(orderMod, "negate", "pub fn negate(order: Order) -> Order", "Order", "Inverts Lt <-> Gt.")
	addFn(orderMod, "to_int", "pub fn to_int(order: Order) -> Int", "Int", "Converts Lt -> -1, Eq -> 0, Gt -> 1.")
	addFn(orderMod, "compare", "pub fn compare(a: Order, with b: Order) -> Order", "Order", "Compares two Orders.")
	addFn(orderMod, "reverse", "pub fn reverse(orderer: fn(a, b) -> Order) -> fn(a, b) -> Order", "fn(a, b) -> Order", "Reverses a comparator function.")
	addFn(orderMod, "break_tie", "pub fn break_tie(in order: Order, with other: Order) -> Order", "Order", "Returns other if order is Eq.")
	addFn(orderMod, "lazy_break_tie", "pub fn lazy_break_tie(in order: Order, with comparison: fn() -> Order) -> Order", "Order", "Lazily breaks Eq tie.")

	setMod := addMod("gleam/set", "universal", "Immutable hash set collection.")
	setMod.Types["Set"] = SymbolInfo{Name: "Set", Kind: SymbolType, Module: "gleam/set", Signature: "pub type Set(member)", TargetSupport: "universal"}
	addFn(setMod, "new", "pub fn new() -> Set(a)", "Set(a)", "Creates an empty Set.")
	addFn(setMod, "size", "pub fn size(set: Set(a)) -> Int", "Int", "Returns number of members.")
	addFn(setMod, "is_empty", "pub fn is_empty(set: Set(a)) -> Bool", "Bool", "Returns True if Set is empty.")
	addFn(setMod, "insert", "pub fn insert(into set: Set(a), this member: a) -> Set(a)", "Set(a)", "Inserts a member into Set.")
	addFn(setMod, "contains", "pub fn contains(in set: Set(a), this member: a) -> Bool", "Bool", "Checks membership in Set.")
	addFn(setMod, "delete", "pub fn delete(from set: Set(a), this member: a) -> Set(a)", "Set(a)", "Removes a member from Set.")
	addFn(setMod, "to_list", "pub fn to_list(set: Set(a)) -> List(a)", "List(a)", "Converts Set to List.")
	addFn(setMod, "from_list", "pub fn from_list(members: List(a)) -> Set(a)", "Set(a)", "Creates Set from List.")
	addFn(setMod, "filter", "pub fn filter(in set: Set(a), keeping predicate: fn(a) -> Bool) -> Set(a)", "Set(a)", "Filters Set members.")
	addFn(setMod, "fold", "pub fn fold(over set: Set(a), from initial: acc, with reducer: fn(acc, a) -> acc) -> acc", "acc", "Folds over Set members.")
	addFn(setMod, "map", "pub fn map(set: Set(a), with fun: fn(a) -> b) -> Set(b)", "Set(b)", "Maps Set members.")
	addFn(setMod, "each", "pub fn each(set: Set(a), fun: fn(a) -> b) -> Nil", "Nil", "Iterates over Set members.")
	addFn(setMod, "union", "pub fn union(of first: Set(a), and second: Set(a)) -> Set(a)", "Set(a)", "Union of two Sets.")
	addFn(setMod, "intersection", "pub fn intersection(of first: Set(a), and second: Set(a)) -> Set(a)", "Set(a)", "Intersection of two Sets.")
	addFn(setMod, "difference", "pub fn difference(from first: Set(a), minus second: Set(a)) -> Set(a)", "Set(a)", "Difference of two Sets.")
	addFn(setMod, "symmetric_difference", "pub fn symmetric_difference(of first: Set(a), and second: Set(a)) -> Set(a)", "Set(a)", "Symmetric difference of two Sets.")
	addFn(setMod, "is_subset", "pub fn is_subset(first: Set(a), of second: Set(a)) -> Bool", "Bool", "Returns True if first is subset of second.")
	addFn(setMod, "is_disjoint", "pub fn is_disjoint(first: Set(a), from second: Set(a)) -> Bool", "Bool", "Returns True if Sets share no members.")
	addFn(setMod, "drop", "pub fn drop(from set: Set(a), drop disallowed: List(a)) -> Set(a)", "Set(a)", "Drops members from Set.")
	addFn(setMod, "take", "pub fn take(from set: Set(a), keeping desired: List(a)) -> Set(a)", "Set(a)", "Keeps desired members in Set.")

	uriMod := addMod("gleam/uri", "universal", "RFC 3986 URI parser and serializer.")
	uriMod.Types["Uri"] = SymbolInfo{Name: "Uri", Kind: SymbolType, Module: "gleam/uri", Signature: "pub type Uri", TargetSupport: "universal"}
	addFn(uriMod, "parse", "pub fn parse(uri_string: String) -> Result(Uri, Nil)", "Result(Uri, Nil)", "Parses a URI string.")
	addFn(uriMod, "to_string", "pub fn to_string(uri: Uri) -> String", "String", "Formats a Uri as String.")
	addFn(uriMod, "parse_query", "pub fn parse_query(query: String) -> Result(List(#(String, String)), Nil)", "Result(List(#(String, String)), Nil)", "Parses URL query parameters.")
	addFn(uriMod, "query_to_string", "pub fn query_to_string(query: List(#(String, String))) -> String", "String", "Encodes query parameters.")
	addFn(uriMod, "percent_encode", "pub fn percent_encode(value: String) -> String", "String", "URL percent-encodes a string.")
	addFn(uriMod, "percent_decode", "pub fn percent_decode(value: String) -> Result(String, Nil)", "Result(String, Nil)", "Decodes percent-encoded string.")
	addFn(uriMod, "path_segments", "pub fn path_segments(path: String) -> List(String)", "List(String)", "Splits URL path into segments.")
	addFn(uriMod, "origin", "pub fn origin(uri: Uri) -> Result(String, Nil)", "Result(String, Nil)", "Returns scheme://host:port origin.")
	addFn(uriMod, "merge", "pub fn merge(base: Uri, relative: Uri) -> Result(Uri, Nil)", "Result(Uri, Nil)", "Resolves relative URI against base.")

	bitMod := addMod("gleam/bit_array", "universal", "Binary BitArray manipulation and Base64/Base16 codecs.")
	addFn(bitMod, "from_string", "pub fn from_string(x: String) -> BitArray", "BitArray", "Encodes UTF-8 String as BitArray.")
	addFn(bitMod, "to_string", "pub fn to_string(bits: BitArray) -> Result(String, Nil)", "Result(String, Nil)", "Decodes UTF-8 String from BitArray.")
	addFn(bitMod, "byte_size", "pub fn byte_size(bits: BitArray) -> Int", "Int", "Returns number of whole bytes.")
	addFn(bitMod, "bit_size", "pub fn bit_size(bits: BitArray) -> Int", "Int", "Returns number of bits.")
	addFn(bitMod, "is_utf8", "pub fn is_utf8(bits: BitArray) -> Bool", "Bool", "Checks if BitArray is valid UTF-8.")
	addFn(bitMod, "slice", "pub fn slice(from string: BitArray, at position: Int, take length: Int) -> Result(BitArray, Nil)", "Result(BitArray, Nil)", "Slices bytes from BitArray.")
	addFn(bitMod, "append", "pub fn append(to first: BitArray, suffix second: BitArray) -> BitArray", "BitArray", "Appends two BitArrays.")
	addFn(bitMod, "concat", "pub fn concat(bit_arrays: List(BitArray)) -> BitArray", "BitArray", "Concatenates a list of BitArrays.")
	addFn(bitMod, "base64_encode", "pub fn base64_encode(input: BitArray, padding: Bool) -> String", "String", "Base64 encodes a BitArray.")
	addFn(bitMod, "base64_decode", "pub fn base64_decode(encoded: String) -> Result(BitArray, Nil)", "Result(BitArray, Nil)", "Decodes Base64 string.")
	addFn(bitMod, "base64_url_encode", "pub fn base64_url_encode(input: BitArray, padding: Bool) -> String", "String", "URL-safe Base64 encode.")
	addFn(bitMod, "base64_url_decode", "pub fn base64_url_decode(encoded: String) -> Result(BitArray, Nil)", "Result(BitArray, Nil)", "URL-safe Base64 decode.")
	addFn(bitMod, "base16_encode", "pub fn base16_encode(input: BitArray) -> String", "String", "Hex-encodes a BitArray.")
	addFn(bitMod, "base16_decode", "pub fn base16_decode(input: String) -> Result(BitArray, Nil)", "Result(BitArray, Nil)", "Decodes a hex string.")
	addFn(bitMod, "inspect", "pub fn inspect(input: BitArray) -> String", "String", "Formats BitArray in Gleam syntax.")

	fnMod := addMod("gleam/function", "universal", "Function combinators.")
	addFn(fnMod, "identity", "pub fn identity(x: a) -> a", "a", "Returns its argument unchanged.")
	addFn(fnMod, "tap", "pub fn tap(arg: a, effect: fn(a) -> b) -> a", "a", "Calls effect(arg) and returns arg.")

	stTree := addMod("gleam/string_tree", "universal", "Efficient O(1) append string builder tree.")
	stTree.Types["StringTree"] = SymbolInfo{Name: "StringTree", Kind: SymbolType, Module: "gleam/string_tree", Signature: "pub type StringTree", TargetSupport: "universal"}
	addFn(stTree, "new", "pub fn new() -> StringTree", "StringTree", "Creates empty StringTree.")
	addFn(stTree, "from_string", "pub fn from_string(string: String) -> StringTree", "StringTree", "Creates StringTree from String.")
	addFn(stTree, "from_strings", "pub fn from_strings(strings: List(String)) -> StringTree", "StringTree", "Creates StringTree from list of Strings.")
	addFn(stTree, "append", "pub fn append(to tree: StringTree, suffix second: String) -> StringTree", "StringTree", "Appends String to StringTree.")
	addFn(stTree, "append_tree", "pub fn append_tree(to tree: StringTree, suffix suffix: StringTree) -> StringTree", "StringTree", "Appends StringTree to StringTree.")
	addFn(stTree, "to_string", "pub fn to_string(tree: StringTree) -> String", "String", "Materializes StringTree into a String.")
	addFn(stTree, "byte_size", "pub fn byte_size(tree: StringTree) -> Int", "Int", "UTF-8 byte length of StringTree.")
	addFn(stTree, "is_empty", "pub fn is_empty(tree: StringTree) -> Bool", "Bool", "Returns True if empty.")

	btTree := addMod("gleam/bytes_tree", "universal", "Efficient O(1) append byte builder tree.")
	btTree.Types["BytesTree"] = SymbolInfo{Name: "BytesTree", Kind: SymbolType, Module: "gleam/bytes_tree", Signature: "pub type BytesTree", TargetSupport: "universal"}
	addFn(btTree, "new", "pub fn new() -> BytesTree", "BytesTree", "Creates empty BytesTree.")
	addFn(btTree, "from_string", "pub fn from_string(string: String) -> BytesTree", "BytesTree", "Creates BytesTree from String.")
	addFn(btTree, "from_bit_array", "pub fn from_bit_array(bits: BitArray) -> BytesTree", "BytesTree", "Creates BytesTree from BitArray.")
	addFn(btTree, "append", "pub fn append(to tree: BytesTree, suffix second: BitArray) -> BytesTree", "BytesTree", "Appends BitArray.")
	addFn(btTree, "append_string", "pub fn append_string(to tree: BytesTree, suffix second: String) -> BytesTree", "BytesTree", "Appends UTF-8 String.")
	addFn(btTree, "append_tree", "pub fn append_tree(to tree: BytesTree, suffix suffix: BytesTree) -> BytesTree", "BytesTree", "Appends BytesTree.")
	addFn(btTree, "to_bit_array", "pub fn to_bit_array(tree: BytesTree) -> BitArray", "BitArray", "Materializes BitArray.")
	addFn(btTree, "byte_size", "pub fn byte_size(tree: BytesTree) -> Int", "Int", "Byte size.")

	dynMod := addMod("gleam/dynamic", "universal", "Untyped dynamic external data inspection.")
	dynMod.Types["Dynamic"] = SymbolInfo{Name: "Dynamic", Kind: SymbolType, Module: "gleam/dynamic", Signature: "pub type Dynamic", TargetSupport: "universal"}
	addFn(dynMod, "from", "pub fn from(a) -> Dynamic", "Dynamic", "Coerces any value into Dynamic.")
	addFn(dynMod, "classify", "pub fn classify(data: Dynamic) -> String", "String", "Returns runtime type classification string.")

	decMod := addMod("gleam/dynamic/decode", "universal", "Type-safe decoders for Dynamic values.")
	decMod.Types["Decoder"] = SymbolInfo{Name: "Decoder", Kind: SymbolType, Module: "gleam/dynamic/decode", Signature: "pub type Decoder(t)", TargetSupport: "universal"}
	decMod.Types["DecodeError"] = SymbolInfo{Name: "DecodeError", Kind: SymbolType, Module: "gleam/dynamic/decode", Signature: "pub type DecodeError", TargetSupport: "universal"}
	addFn(decMod, "run", "pub fn run(data: Dynamic, decoder: Decoder(t)) -> Result(t, List(DecodeError))", "Result(t, List(DecodeError))", "Runs decoder on Dynamic data.")
	addFn(decMod, "string", "pub const string: Decoder(String)", "Decoder(String)", "Decodes a String.")
	addFn(decMod, "int", "pub const int: Decoder(Int)", "Decoder(Int)", "Decodes an Int.")
	addFn(decMod, "float", "pub const float: Decoder(Float)", "Decoder(Float)", "Decodes a Float.")
	addFn(decMod, "bool", "pub const bool: Decoder(Bool)", "Decoder(Bool)", "Decodes a Bool.")
	addFn(decMod, "dynamic", "pub const dynamic: Decoder(Dynamic)", "Decoder(Dynamic)", "Identity Dynamic decoder.")
	addFn(decMod, "list", "pub fn list(of inner: Decoder(a)) -> Decoder(List(a))", "Decoder(List(a))", "Decodes a List.")
	addFn(decMod, "dict", "pub fn dict(key: Decoder(k), value: Decoder(v)) -> Decoder(Dict(k, v))", "Decoder(Dict(k, v))", "Decodes a Dict.")
	addFn(decMod, "optional", "pub fn optional(inner: Decoder(a)) -> Decoder(Option(a))", "Decoder(Option(a))", "Decodes nullable value into Option.")
	addFn(decMod, "field", "pub fn field(name: k, inner: Decoder(t), next: fn(t) -> Decoder(final)) -> Decoder(final)", "Decoder(final)", "Decodes an object field (use with `use`).")
	addFn(decMod, "subfield", "pub fn subfield(field_path: List(k), inner: Decoder(t), next: fn(t) -> Decoder(final)) -> Decoder(final)", "Decoder(final)", "Decodes a nested field path.")
	addFn(decMod, "at", "pub fn at(path: List(k), inner: Decoder(a)) -> Decoder(a)", "Decoder(a)", "Decodes value at nested path.")
	addFn(decMod, "success", "pub fn success(value: t) -> Decoder(t)", "Decoder(t)", "Succeeds with value.")
	addFn(decMod, "failure", "pub fn failure(zero: a, expected: String) -> Decoder(a)", "Decoder(a)", "Fails with expected type description.")
	addFn(decMod, "map", "pub fn map(decoder: Decoder(a), transformer: fn(a) -> b) -> Decoder(b)", "Decoder(b)", "Transforms decoded value.")
	addFn(decMod, "then", "pub fn then(decoder: Decoder(a), next: fn(a) -> Decoder(b)) -> Decoder(b)", "Decoder(b)", "Chains dependent decoders.")
	addFn(decMod, "one_of", "pub fn one_of(first: Decoder(a), or alternatives: List(Decoder(a))) -> Decoder(a)", "Decoder(a)", "Tries decoders in order.")
	addFn(decMod, "bit_array", "pub const bit_array: Decoder(BitArray)", "Decoder(BitArray)", "Decodes a BitArray.")
	addFn(decMod, "optional_field", "pub fn optional_field(name: k, default: t, inner: Decoder(t), next: fn(t) -> Decoder(final)) -> Decoder(final)", "Decoder(final)", "Decodes an optional field, using default when missing.")
	addFn(decMod, "optionally_at", "pub fn optionally_at(path: List(k), default: a, inner: Decoder(a)) -> Decoder(a)", "Decoder(a)", "Decodes nested path or returns default when missing.")
	addFn(decMod, "recursive", "pub fn recursive(inner: fn() -> Decoder(a)) -> Decoder(a)", "Decoder(a)", "Creates a recursive decoder for tree/recursive types.")
	addFn(decMod, "collapse_errors", "pub fn collapse_errors(decoder: Decoder(a), named: String) -> Decoder(a)", "Decoder(a)", "Replaces decode errors with a single named expectation.")
	addFn(decMod, "new_primitive_decoder", "pub fn new_primitive_decoder(name: String, decoding: fn(Dynamic) -> Result(t, t)) -> Decoder(t)", "Decoder(t)", "Creates a custom primitive Dynamic decoder.")
	addFn(decMod, "into", "pub fn into(constructor: t) -> Decoder(t)", "Decoder(t)", "Starts an applicative parameter decoder pipeline.")
	addFn(decMod, "parameter", "pub fn parameter(body: fn(a) -> b) -> fn(a) -> b", "fn(a) -> b", "Defines a parameter slot for decode.into.")

	yielderMod := addMod("gleam/yielder", "universal", "Lazy streaming sequence (Yielder) operations in modern gleam_stdlib.")
	yielderMod.Types["Yielder"] = SymbolInfo{Name: "Yielder", Kind: SymbolType, Module: "gleam/yielder", Signature: "pub opaque type Yielder(element)", TargetSupport: "universal"}
	yielderMod.Types["Step"] = SymbolInfo{Name: "Step", Kind: SymbolType, Module: "gleam/yielder", Signature: "pub type Step(element, accumulator) { Next(element: element, accumulator: accumulator) Done }", TargetSupport: "universal"}
	addFn(yielderMod, "unfold", "pub fn unfold(from initial: acc, with f: fn(acc) -> Step(el, acc)) -> Yielder(el)", "Yielder(el)", "Creates a Yielder from an accumulator step function.")
	addFn(yielderMod, "repeatedly", "pub fn repeatedly(f: fn() -> el) -> Yielder(el)", "Yielder(el)", "Creates an infinite Yielder calling f().")
	addFn(yielderMod, "repeat", "pub fn repeat(x: el) -> Yielder(el)", "Yielder(el)", "Creates an infinite Yielder repeating x.")
	addFn(yielderMod, "from_list", "pub fn from_list(list: List(el)) -> Yielder(el)", "Yielder(el)", "Creates a Yielder from a List.")
	addFn(yielderMod, "to_list", "pub fn to_list(yielder: Yielder(el)) -> List(el)", "List(el)", "Evaluates a Yielder into a List.")
	addFn(yielderMod, "empty", "pub fn empty() -> Yielder(el)", "Yielder(el)", "Creates an empty Yielder.")
	addFn(yielderMod, "once", "pub fn once(f: fn() -> el) -> Yielder(el)", "Yielder(el)", "Creates a single-element lazy Yielder.")
	addFn(yielderMod, "single", "pub fn single(elem: el) -> Yielder(el)", "Yielder(el)", "Creates a single-element Yielder.")
	addFn(yielderMod, "range", "pub fn range(from start: Int, to stop: Int) -> Yielder(Int)", "Yielder(Int)", "Creates a Yielder over an integer range.")
	addFn(yielderMod, "map", "pub fn map(over yielder: Yielder(a), with f: fn(a) -> b) -> Yielder(b)", "Yielder(b)", "Lazily maps elements.")
	addFn(yielderMod, "map2", "pub fn map2(first: Yielder(a), second: Yielder(b), with fun: fn(a, b) -> c) -> Yielder(c)", "Yielder(c)", "Maps over two Yielders in lockstep.")
	addFn(yielderMod, "flat_map", "pub fn flat_map(over yielder: Yielder(a), with f: fn(a) -> Yielder(b)) -> Yielder(b)", "Yielder(b)", "Lazily maps and flattens Yielders.")
	addFn(yielderMod, "filter", "pub fn filter(yielder: Yielder(a), keeping predicate: fn(a) -> Bool) -> Yielder(a)", "Yielder(a)", "Lazily filters elements.")
	addFn(yielderMod, "filter_map", "pub fn filter_map(over yielder: Yielder(a), with f: fn(a) -> Result(b, e)) -> Yielder(b)", "Yielder(b)", "Lazily maps keeping Ok values.")
	addFn(yielderMod, "take", "pub fn take(from yielder: Yielder(e), up_to desired: Int) -> Yielder(e)", "Yielder(e)", "Takes up to desired elements.")
	addFn(yielderMod, "take_while", "pub fn take_while(in yielder: Yielder(e), satisfying predicate: fn(e) -> Bool) -> Yielder(e)", "Yielder(e)", "Takes elements while predicate holds.")
	addFn(yielderMod, "drop", "pub fn drop(from yielder: Yielder(e), up_to desired: Int) -> Yielder(e)", "Yielder(e)", "Drops up to desired elements.")
	addFn(yielderMod, "drop_while", "pub fn drop_while(in yielder: Yielder(e), satisfying predicate: fn(e) -> Bool) -> Yielder(e)", "Yielder(e)", "Drops elements while predicate holds.")
	addFn(yielderMod, "fold", "pub fn fold(over yielder: Yielder(e), from initial: acc, with f: fn(acc, e) -> acc) -> acc", "acc", "Eagerly folds over a Yielder.")
	addFn(yielderMod, "fold_until", "pub fn fold_until(over yielder: Yielder(e), from initial: acc, with f: fn(acc, e) -> ContinueOrStop(acc)) -> acc", "acc", "Folds until Stop is returned.")
	addFn(yielderMod, "each", "pub fn each(yielder: Yielder(a), f: fn(a) -> b) -> Nil", "Nil", "Evaluates f on each yielded element.")
	addFn(yielderMod, "run", "pub fn run(yielder: Yielder(e)) -> Nil", "Nil", "Evaluates all elements for side effects.")
	addFn(yielderMod, "append", "pub fn append(to first: Yielder(a), suffix second: Yielder(a)) -> Yielder(a)", "Yielder(a)", "Appends two Yielders.")
	addFn(yielderMod, "flatten", "pub fn flatten(yielders: Yielder(Yielder(a))) -> Yielder(a)", "Yielder(a)", "Flattens nested Yielders.")
	addFn(yielderMod, "concat", "pub fn concat(yielders: List(Yielder(a))) -> Yielder(a)", "Yielder(a)", "Concatenates a List of Yielders.")
	addFn(yielderMod, "find", "pub fn find(in haystack: Yielder(a), one_that is_desired: fn(a) -> Bool) -> Result(a, Nil)", "Result(a, Nil)", "Finds first matching element.")
	addFn(yielderMod, "find_map", "pub fn find_map(in haystack: Yielder(a), with is_desired: fn(a) -> Result(b, c)) -> Result(b, Nil)", "Result(b, Nil)", "Finds first Ok mapped element.")
	addFn(yielderMod, "first", "pub fn first(from yielder: Yielder(e)) -> Result(e, Nil)", "Result(e, Nil)", "Gets first element.")
	addFn(yielderMod, "last", "pub fn last(yielder: Yielder(e)) -> Result(e, Nil)", "Result(e, Nil)", "Gets last element.")
	addFn(yielderMod, "at", "pub fn at(in yielder: Yielder(e), get index: Int) -> Result(e, Nil)", "Result(e, Nil)", "Gets element at 0-based index.")
	addFn(yielderMod, "length", "pub fn length(over yielder: Yielder(e)) -> Int", "Int", "Counts elements in Yielder.")
	addFn(yielderMod, "index", "pub fn index(over yielder: Yielder(e)) -> Yielder(#(e, Int))", "Yielder(#(e, Int))", "Pairs each element with its 0-based index.")
	addFn(yielderMod, "zip", "pub fn zip(left: Yielder(a), right: Yielder(b)) -> Yielder(#(a, b))", "Yielder(#(a, b))", "Zips two Yielders.")
	addFn(yielderMod, "cycle", "pub fn cycle(yielder: Yielder(a)) -> Yielder(a)", "Yielder(a)", "Infinitely cycles through Yielder.")
	addFn(yielderMod, "iterate", "pub fn iterate(from initial: e, with f: fn(e) -> e) -> Yielder(e)", "Yielder(e)", "Generates x, f(x), f(f(x)), ...")
	addFn(yielderMod, "yield", "pub fn yield(element: a, next: fn() -> Yielder(a)) -> Yielder(a)", "Yielder(a)", "Yields an element followed by a lazy tail.")
	addFn(yielderMod, "all", "pub fn all(in yielder: Yielder(a), satisfying predicate: fn(a) -> Bool) -> Bool", "Bool", "Returns True if all elements satisfy predicate.")
	addFn(yielderMod, "any", "pub fn any(in yielder: Yielder(a), satisfying predicate: fn(a) -> Bool) -> Bool", "Bool", "Returns True if any element satisfies predicate.")

	jsonMod := addMod("gleam/json", "universal", "Official gleam_json encoder and decoder module.")
	jsonMod.Types["Json"] = SymbolInfo{Name: "Json", Kind: SymbolType, Module: "gleam/json", Signature: "pub type Json", TargetSupport: "universal"}
	jsonMod.Types["DecodeError"] = SymbolInfo{Name: "DecodeError", Kind: SymbolType, Module: "gleam/json", Signature: "pub type DecodeError", TargetSupport: "universal"}
	addFn(jsonMod, "parse", "pub fn parse(from json: String, using decoder: Decoder(t)) -> Result(t, DecodeError)", "Result(t, DecodeError)", "Parses a JSON string using a gleam/dynamic/decode Decoder.")
	addFn(jsonMod, "parse_bits", "pub fn parse_bits(from json: BitArray, using decoder: Decoder(t)) -> Result(t, DecodeError)", "Result(t, DecodeError)", "Parses UTF-8 JSON BitArray using a Decoder.")
	addFn(jsonMod, "to_string", "pub fn to_string(json: Json) -> String", "String", "Serializes a Json value into a String.")
	addFn(jsonMod, "to_string_tree", "pub fn to_string_tree(json: Json) -> StringTree", "StringTree", "Serializes a Json value into a StringTree.")
	addFn(jsonMod, "string", "pub fn string(input: String) -> Json", "Json", "Encodes a String as Json.")
	addFn(jsonMod, "bool", "pub fn bool(input: Bool) -> Json", "Json", "Encodes a Bool as Json.")
	addFn(jsonMod, "int", "pub fn int(input: Int) -> Json", "Json", "Encodes an Int as Json.")
	addFn(jsonMod, "float", "pub fn float(input: Float) -> Json", "Json", "Encodes a Float as Json.")
	addFn(jsonMod, "null", "pub fn null() -> Json", "Json", "Returns JSON null.")
	addFn(jsonMod, "nullable", "pub fn nullable(from input: Option(a), of inner_type: fn(a) -> Json) -> Json", "Json", "Encodes Some(v) with inner_type or None as null.")
	addFn(jsonMod, "object", "pub fn object(entries: List(#(String, Json))) -> Json", "Json", "Encodes a JSON object.")
	addFn(jsonMod, "array", "pub fn array(from entries: List(a), of inner_type: fn(a) -> Json) -> Json", "Json", "Encodes a List as a JSON array.")
	addFn(jsonMod, "preprocessed_array", "pub fn preprocessed_array(from: List(Json)) -> Json", "Json", "Encodes a list of already-encoded Json values.")
	addFn(jsonMod, "dict", "pub fn dict(dict: Dict(k, v), keys: fn(k) -> String, values: fn(v) -> Json) -> Json", "Json", "Encodes a Dict as a JSON object.")

	reMod := addMod("gleam/regexp", "universal", "Official gleam_regexp cross-target regular expressions.")
	reMod.Types["Regexp"] = SymbolInfo{Name: "Regexp", Kind: SymbolType, Module: "gleam/regexp", Signature: "pub opaque type Regexp", TargetSupport: "universal"}
	reMod.Types["Match"] = SymbolInfo{Name: "Match", Kind: SymbolType, Module: "gleam/regexp", Signature: "pub type Match { Match(content: String, submatches: List(Option(String))) }", TargetSupport: "universal"}
	reMod.Types["Options"] = SymbolInfo{Name: "Options", Kind: SymbolType, Module: "gleam/regexp", Signature: "pub type Options { Options(case_insensitive: Bool, multi_line: Bool) }", TargetSupport: "universal"}
	reMod.Types["CompileError"] = SymbolInfo{Name: "CompileError", Kind: SymbolType, Module: "gleam/regexp", Signature: "pub type CompileError { CompileError(error: String, byte_index: Int) }", TargetSupport: "universal"}
	addFn(reMod, "from_string", "pub fn from_string(pattern: String) -> Result(Regexp, CompileError)", "Result(Regexp, CompileError)", "Compiles a regular expression with default options.")
	addFn(reMod, "compile", "pub fn compile(pattern: String, with options: Options) -> Result(Regexp, CompileError)", "Result(Regexp, CompileError)", "Compiles a regular expression with Options.")
	addFn(reMod, "check", "pub fn check(with regexp: Regexp, content: String) -> Bool", "Bool", "Returns True if regexp matches anywhere in content.")
	addFn(reMod, "split", "pub fn split(with regexp: Regexp, content: String) -> List(String)", "List(String)", "Splits content on regexp matches.")
	addFn(reMod, "scan", "pub fn scan(with regexp: Regexp, content: String) -> List(Match)", "List(Match)", "Finds all matches in content.")
	addFn(reMod, "replace", "pub fn replace(each pattern: Regexp, in string: String, with substitute: String) -> String", "String", "Replaces all matches of pattern in string.")

	tsMod := addMod("gleam/time/timestamp", "universal", "Official gleam_time UTC wall-clock timestamps.")
	tsMod.Types["Timestamp"] = SymbolInfo{Name: "Timestamp", Kind: SymbolType, Module: "gleam/time/timestamp", Signature: "pub opaque type Timestamp", TargetSupport: "universal"}
	addFn(tsMod, "system_time", "pub fn system_time() -> Timestamp", "Timestamp", "Returns current system UTC Timestamp.")
	addFn(tsMod, "from_unix_seconds", "pub fn from_unix_seconds(seconds: Int) -> Timestamp", "Timestamp", "Creates Timestamp from Unix epoch seconds.")
	addFn(tsMod, "from_unix_seconds_and_nanoseconds", "pub fn from_unix_seconds_and_nanoseconds(seconds seconds: Int, nanoseconds nanoseconds: Int) -> Timestamp", "Timestamp", "Creates Timestamp from seconds and nanoseconds.")
	addFn(tsMod, "to_unix_seconds", "pub fn to_unix_seconds(timestamp: Timestamp) -> Float", "Float", "Converts Timestamp to Unix epoch seconds.")
	addFn(tsMod, "to_unix_seconds_and_nanoseconds", "pub fn to_unix_seconds_and_nanoseconds(timestamp: Timestamp) -> #(Int, Int)", "#(Int, Int)", "Returns #(seconds, nanoseconds).")
	addFn(tsMod, "to_rfc3339", "pub fn to_rfc3339(timestamp: Timestamp, offset: Duration) -> String", "String", "Formats Timestamp as RFC 3339 string.")
	addFn(tsMod, "parse_rfc3339", "pub fn parse_rfc3339(bytes: String) -> Result(Timestamp, Nil)", "Result(Timestamp, Nil)", "Parses RFC 3339 timestamp string.")
	addFn(tsMod, "add", "pub fn add(timestamp: Timestamp, duration: Duration) -> Timestamp", "Timestamp", "Adds Duration to Timestamp.")
	addFn(tsMod, "difference", "pub fn difference(left: Timestamp, right: Timestamp) -> Duration", "Duration", "Duration between two Timestamps.")
	addFn(tsMod, "compare", "pub fn compare(left: Timestamp, right: Timestamp) -> Order", "Order", "Compares two Timestamps.")

	durMod := addMod("gleam/time/duration", "universal", "Official gleam_time time span durations.")
	durMod.Types["Duration"] = SymbolInfo{Name: "Duration", Kind: SymbolType, Module: "gleam/time/duration", Signature: "pub opaque type Duration", TargetSupport: "universal"}
	addFn(durMod, "seconds", "pub fn seconds(amount: Int) -> Duration", "Duration", "Duration of N seconds.")
	addFn(durMod, "milliseconds", "pub fn milliseconds(amount: Int) -> Duration", "Duration", "Duration of N milliseconds.")
	addFn(durMod, "nanoseconds", "pub fn nanoseconds(amount: Int) -> Duration", "Duration", "Duration of N nanoseconds.")
	addFn(durMod, "minutes", "pub fn minutes(amount: Int) -> Duration", "Duration", "Duration of N minutes.")
	addFn(durMod, "hours", "pub fn hours(amount: Int) -> Duration", "Duration", "Duration of N hours.")
	addFn(durMod, "add", "pub fn add(a: Duration, b: Duration) -> Duration", "Duration", "Adds two Durations.")
	addFn(durMod, "difference", "pub fn difference(a: Duration, b: Duration) -> Duration", "Duration", "Difference between two Durations.")
	addFn(durMod, "compare", "pub fn compare(a: Duration, b: Duration) -> Order", "Order", "Compares two Durations.")
	addFn(durMod, "to_seconds", "pub fn to_seconds(duration: Duration) -> Float", "Float", "Converts Duration to float seconds.")
	addFn(durMod, "to_seconds_and_nanoseconds", "pub fn to_seconds_and_nanoseconds(duration: Duration) -> #(Int, Int)", "#(Int, Int)", "Returns #(seconds, nanoseconds).")

	calMod := addMod("gleam/time/calendar", "universal", "Official gleam_time calendar dates, times, and offsets.")
	calMod.Types["Date"] = SymbolInfo{Name: "Date", Kind: SymbolType, Module: "gleam/time/calendar", Signature: "pub type Date { Date(year: Int, month: Month, day: Int) }", TargetSupport: "universal"}
	calMod.Types["TimeOfDay"] = SymbolInfo{Name: "TimeOfDay", Kind: SymbolType, Module: "gleam/time/calendar", Signature: "pub type TimeOfDay { TimeOfDay(hours: Int, minutes: Int, seconds: Int, nanoseconds: Int) }", TargetSupport: "universal"}
	calMod.Types["Month"] = SymbolInfo{Name: "Month", Kind: SymbolType, Module: "gleam/time/calendar", Signature: "pub type Month", TargetSupport: "universal"}
	addFn(calMod, "utc_offset", "pub const utc_offset: Duration", "Duration", "Zero UTC offset duration.")
	addFn(calMod, "local_offset", "pub fn local_offset() -> Duration", "Duration", "Local system timezone UTC offset.")

	httpMod := addMod("gleam/http", "universal", "Official gleam_http shared HTTP methods, schemes, and headers.")
	httpMod.Types["Method"] = SymbolInfo{Name: "Method", Kind: SymbolType, Module: "gleam/http", Signature: "pub type Method { Get Post Head Put Delete Trace Connect Options Patch Other(String) }", TargetSupport: "universal"}
	httpMod.Types["Scheme"] = SymbolInfo{Name: "Scheme", Kind: SymbolType, Module: "gleam/http", Signature: "pub type Scheme { Http Https }", TargetSupport: "universal"}
	addFn(httpMod, "parse_method", "pub fn parse_method(s: String) -> Result(Method, Nil)", "Result(Method, Nil)", "Parses HTTP method string.")
	addFn(httpMod, "method_to_string", "pub fn method_to_string(method: Method) -> String", "String", "Converts Method to lowercase/uppercase HTTP verb.")
	addFn(httpMod, "scheme_to_string", "pub fn scheme_to_string(scheme: Scheme) -> String", "String", "Converts Scheme to http or https.")

	reqMod := addMod("gleam/http/request", "universal", "Official gleam_http Request builder and parser.")
	reqMod.Types["Request"] = SymbolInfo{Name: "Request", Kind: SymbolType, Module: "gleam/http/request", Signature: "pub type Request(body)", TargetSupport: "universal"}
	addFn(reqMod, "new", "pub fn new() -> Request(String)", "Request(String)", "Creates a default HTTP Request.")
	addFn(reqMod, "to", "pub fn to(url: String) -> Result(Request(String), Nil)", "Result(Request(String), Nil)", "Creates a Request from a URL string.")
	addFn(reqMod, "from_uri", "pub fn from_uri(uri: Uri) -> Result(Request(String), Nil)", "Result(Request(String), Nil)", "Creates a Request from a Uri.")
	addFn(reqMod, "to_uri", "pub fn to_uri(request: Request(a)) -> Uri", "Uri", "Converts Request to Uri.")
	addFn(reqMod, "get_header", "pub fn get_header(request: Request(a), key: String) -> Result(String, Nil)", "Result(String, Nil)", "Looks up an HTTP header.")
	addFn(reqMod, "set_header", "pub fn set_header(request: Request(a), key: String, value: String) -> Request(a)", "Request(a)", "Sets an HTTP header.")
	addFn(reqMod, "prepend_header", "pub fn prepend_header(request: Request(a), key: String, value: String) -> Request(a)", "Request(a)", "Prepends an HTTP header.")
	addFn(reqMod, "set_body", "pub fn set_body(request: Request(old), body: new) -> Request(new)", "Request(new)", "Replaces Request body.")
	addFn(reqMod, "set_method", "pub fn set_method(request: Request(a), method: Method) -> Request(a)", "Request(a)", "Sets Request HTTP method.")
	addFn(reqMod, "set_path", "pub fn set_path(request: Request(a), path: String) -> Request(a)", "Request(a)", "Sets Request path.")
	addFn(reqMod, "path_segments", "pub fn path_segments(request: Request(a)) -> List(String)", "List(String)", "Returns decoded path segments.")
	addFn(reqMod, "get_query", "pub fn get_query(request: Request(a)) -> Result(List(#(String, String)), Nil)", "Result(List(#(String, String)), Nil)", "Parses query parameters.")
	addFn(reqMod, "set_query", "pub fn set_query(request: Request(a), query: List(#(String, String))) -> Request(a)", "Request(a)", "Sets query parameters.")
	addFn(reqMod, "map", "pub fn map(request: Request(old), transformer: fn(old) -> new) -> Request(new)", "Request(new)", "Transforms Request body.")

	respMod := addMod("gleam/http/response", "universal", "Official gleam_http Response builder.")
	respMod.Types["Response"] = SymbolInfo{Name: "Response", Kind: SymbolType, Module: "gleam/http/response", Signature: "pub type Response(body)", TargetSupport: "universal"}
	addFn(respMod, "new", "pub fn new(status: Int) -> Response(String)", "Response(String)", "Creates an HTTP Response with status code.")
	addFn(respMod, "get_header", "pub fn get_header(response: Response(a), key: String) -> Result(String, Nil)", "Result(String, Nil)", "Gets a Response header.")
	addFn(respMod, "set_header", "pub fn set_header(response: Response(a), key: String, value: String) -> Response(a)", "Response(a)", "Sets a Response header.")
	addFn(respMod, "prepend_header", "pub fn prepend_header(response: Response(a), key: String, value: String) -> Response(a)", "Response(a)", "Prepends a Response header.")
	addFn(respMod, "set_body", "pub fn set_body(response: Response(old), body: new) -> Response(new)", "Response(new)", "Sets Response body.")
	addFn(respMod, "map", "pub fn map(response: Response(old), transformer: fn(old) -> new) -> Response(new)", "Response(new)", "Maps Response body.")
	addFn(respMod, "try_map", "pub fn try_map(response: Response(old), transformer: fn(old) -> Result(new, err)) -> Result(Response(new), err)", "Result(Response(new), err)", "Fallibly maps Response body.")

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
	Target          TargetMode                           `json:"target"`
	Modules         map[string]*Module                   `json:"-"`
	ExternalModules map[string]*Module                   `json:"-"`
	ExternalSymbols map[string][]SymbolInfo              `json:"-"`
	FileSources     map[string]string                    `json:"-"`
	FileToMod       map[string]string                    `json:"-"`
	Diagnostics     map[string][]Diagnostic              `json:"diagnostics"`
	AllDiags        []Diagnostic                         `json:"allDiagnostics"`
	SymbolsByMod    map[string][]SymbolInfo              `json:"symbolsByModule"`
	Constructors    map[string]ctorMeta                  `json:"-"`
	LocalTypes      map[string]map[int]map[string]string `json:"-"` // file -> line -> varName -> inferredType
	TargetSummary   TargetCompatSummary                  `json:"targetSummary"`
}

type ctorMeta struct {
	TypeName string
	Module   string
	File     string
	Variant  Variant
	Variants []string
}

// ModuleNameFromPath converts a workspace-relative path like "src/app/router.gleam"
// or "build/packages/gleam_stdlib/src/gleam/string.gleam" -> "app/router" or "gleam/string".
func ModuleNameFromPath(relPath string) string {
	p := filepath.ToSlash(relPath)
	p = strings.TrimPrefix(p, "./")
	if strings.HasPrefix(p, "build/packages/") {
		if idx := strings.Index(p, "/src/"); idx >= 0 {
			return strings.TrimSuffix(p[idx+len("/src/"):], ".gleam")
		}
	}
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
		Target:          target,
		Modules:         map[string]*Module{},
		ExternalModules: map[string]*Module{},
		ExternalSymbols: map[string][]SymbolInfo{},
		FileSources:     map[string]string{},
		FileToMod:       map[string]string{},
		Diagnostics:     map[string][]Diagnostic{},
		AllDiags:        []Diagnostic{},
		SymbolsByMod:    map[string][]SymbolInfo{},
		Constructors:    map[string]ctorMeta{},
		LocalTypes:      map[string]map[int]map[string]string{},
		TargetSummary: TargetCompatSummary{
			ActiveTarget:    target,
			BeamReady:       true,
			JavaScriptReady: true,
		},
	}

	// Separate user project files (src/, test/) from installed dependency packages (build/packages/*/src/)
	var projectPaths []string
	var depPaths []string
	for rel := range gleamFiles {
		norm := filepath.ToSlash(rel)
		if strings.HasPrefix(norm, "build/packages/") {
			depPaths = append(depPaths, norm)
		} else {
			projectPaths = append(projectPaths, norm)
		}
	}
	sort.Strings(depPaths)
	sort.Strings(projectPaths)

	// Pass 0: Index public symbols from installed packages under build/packages/*/src/ (cached ASTs, zero re-parse!)
	for _, rel := range depPaths {
		src := gleamFiles[rel]
		modName := ModuleNameFromPath(rel)
		mod, _ := cachedParseModule(modName, rel, src)
		pa.ExternalModules[modName] = mod
		pa.FileSources[rel] = src
		pa.FileToMod[rel] = modName
		pa.indexExternalModuleSymbols(mod)
	}

	// Pass 1: Parse user project modules (cached ASTs for unedited files!) & index top-level declarations
	for _, rel := range projectPaths {
		src := gleamFiles[rel]
		modName := ModuleNameFromPath(rel)
		mod, diags := cachedParseModule(modName, rel, src)
		for _, imp := range mod.Imports {
			imp.Used = false
		}
		pa.Modules[modName] = mod
		pa.FileSources[rel] = src
		pa.FileToMod[rel] = modName
		pa.Diagnostics[rel] = append(pa.Diagnostics[rel], diags...)
		pa.indexModuleSymbols(mod)
	}

	// Pass 2: Semantic analysis, type inference, exhaustiveness & target compatibility checks
	for _, rel := range projectPaths {
		mod := pa.Modules[pa.FileToMod[rel]]
		pa.analyzeModule(mod, allFiles)
	}

	// Flatten diagnostics sorted by file & line
	for _, rel := range projectPaths {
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

func (pa *ProjectAnalysis) indexExternalModuleSymbols(mod *Module) {
	var syms []SymbolInfo
	for _, td := range mod.Types {
		if !td.Public {
			continue
		}
		support := computeDeclTargetSupport(td.TargetGate, td.Externals, len(td.Variants) > 0 || td.Alias != nil)
		var children []SymbolInfo
		var variantNames []string
		for _, v := range td.Variants {
			variantNames = append(variantNames, v.Name)
		}
		if !td.Opaque {
			for _, v := range td.Variants {
				cSym := SymbolInfo{
					Name:          v.Name,
					Kind:          SymbolConstructor,
					Module:        mod.Name,
					File:          mod.File,
					Signature:     formatVariantSig(td.Name, v),
					Type:          td.Name,
					Docs:          v.Docs,
					Public:        true,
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
		}
		syms = append(syms, SymbolInfo{
			Name:          td.Name,
			Kind:          SymbolType,
			Module:        mod.Name,
			File:          mod.File,
			Signature:     formatTypeDeclSig(td),
			Type:          td.Name,
			Docs:          td.Docs,
			Public:        true,
			Deprecated:    td.Deprecated,
			TargetSupport: support,
			Span:          td.Span,
			NameSpan:      td.NameSpan,
			Children:      children,
		})
	}
	for _, cd := range mod.Consts {
		if !cd.Public {
			continue
		}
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
			Signature:     fmt.Sprintf("pub const %s: %s", cd.Name, tStr),
			Type:          tStr,
			Docs:          cd.Docs,
			Public:        true,
			Deprecated:    cd.Deprecated,
			TargetSupport: "universal",
			Span:          cd.Span,
			NameSpan:      cd.NameSpan,
		})
	}
	for _, fd := range mod.Functions {
		if !fd.Public {
			continue
		}
		support := computeDeclTargetSupport(fd.TargetGate, fd.Externals, fd.Body != nil)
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
			Public:        true,
			Deprecated:    fd.Deprecated,
			TargetSupport: support,
			Span:          fd.Span,
			NameSpan:      fd.NameSpan,
		})
	}
	pa.ExternalSymbols[mod.Name] = syms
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

		_, hasUserMod := pa.Modules[imp.ModulePath]
		extSyms, hasExt := pa.ExternalSymbols[imp.ModulePath]
		stdMod, hasStd := stdlibRegistry[imp.ModulePath]

		// Enforce target-specific module checks (e.g. gleam/erlang/process in JS mode, gleam/javascript/promise in BEAM mode)
		if hasStd {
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
		}

		if hasUserMod {
			targetMod := pa.Modules[imp.ModulePath]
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
		} else if hasExt || hasStd {
			// External-First Resolution: prefer real parsed .gleam package definitions over static stdlibRegistry fallback!
			for _, uq := range imp.Unqual {
				imp.Used = true
				name := uq.Name
				if uq.Alias != "" {
					name = uq.Alias
				}
				resolved := false
				if hasExt {
					for _, sym := range extSyms {
						if sym.Name == uq.Name {
							unqualFns[name] = sym
							resolved = true
						}
						for _, ch := range sym.Children {
							if ch.Name == uq.Name {
								unqualFns[name] = ch
								if cm, ok := pa.Constructors[imp.ModulePath+"."+uq.Name]; ok {
									unqualCtors[name] = cm
								}
								resolved = true
							}
						}
					}
				}
				if !resolved && hasStd {
					if fn, ok := stdMod.Functions[uq.Name]; ok {
						unqualFns[name] = fn
					}
				}
				if uq.Name == "Some" || uq.Name == "None" {
					unqualCtors[name] = pa.Constructors[uq.Name]
				}
			}
		} else {
			pa.addDiag(Diagnostic{
				File:     mod.File,
				Severity: SeverityError,
				Code:     "E0200",
				Message:  fmt.Sprintf("Unknown module '%s'", imp.ModulePath),
				Hint:     "Sync external Hex packages (🔄 最新同期) or check the module path in gleam.toml.",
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

	// Mark imports referenced in type definitions & constants
	for _, td := range mod.Types {
		if td.Alias != nil {
			markTypeExprImports(td.Alias, importedAliases)
		}
		for _, v := range td.Variants {
			for _, f := range v.Fields {
				markTypeExprImports(f.Type, importedAliases)
			}
		}
	}
	for _, cd := range mod.Consts {
		markTypeExprImports(cd.Type, importedAliases)
	}

	// Analyze each function declaration
	for _, fd := range mod.Functions {
		if fd.TargetGate != "" && fd.TargetGate != string(pa.Target) {
			continue
		}
		for _, p := range fd.Params {
			markTypeExprImports(p.Type, importedAliases)
		}
		markTypeExprImports(fd.ReturnType, importedAliases)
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
		if e.Message != nil {
			pa.inferExpr(mod, e.Message, sc, imports, modFns, unqualFns, unqualCtors)
		}
		if e.Value == nil {
			return "a"
		}
		return pa.inferExpr(mod, e.Value, sc, imports, modFns, unqualFns, unqualCtors)

	case *BlockExpr:
		return pa.inferBlock(mod, e, sc, imports, modFns, unqualFns, unqualCtors)

	case *LetExpr:
		markTypeExprImports(e.Type, imports)
		valType := pa.inferExpr(mod, e.Value, sc, imports, modFns, unqualFns, unqualCtors)
		if e.Message != nil {
			pa.inferExpr(mod, e.Message, sc, imports, modFns, unqualFns, unqualCtors)
		}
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
		pa.bindPatternVarsWithImports(mod, e.Pattern, valType, sc, imports)
		return valType

	case *UseExpr:
		pa.inferExpr(mod, e.Call, sc, imports, modFns, unqualFns, unqualCtors)
		for _, pat := range e.Patterns {
			pa.bindPatternVarsWithImports(mod, pat, "a", sc, imports)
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
			pa.inferExpr(mod, seg.Value, sc, imports, modFns, unqualFns, unqualCtors)
			for _, opt := range seg.Options {
				if opt.Arg != nil {
					pa.inferExpr(mod, opt.Arg, sc, imports, modFns, unqualFns, unqualCtors)
				}
			}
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
			if inner == "Float" {
				return "Float"
			}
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
		lt := pa.inferExpr(mod, e.Left, sc, imports, modFns, unqualFns, unqualCtors)
		if ec, ok := e.Right.(*EchoExpr); ok && ec.Value == nil {
			if ec.Message != nil {
				pa.inferExpr(mod, ec.Message, sc, imports, modFns, unqualFns, unqualCtors)
			}
			return lt
		}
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
			parts := splitTopLevelTypeArgs(targetType[2 : len(targetType)-1])
			if e.TupleIndex >= 0 && e.TupleIndex < len(parts) {
				return parts[e.TupleIndex]
			}
			return "a"
		}
		// Resolve ADT record field type across current module, workspace modules, and external packages!
		baseType := strings.Split(targetType, "(")[0]
		if dotIdx := strings.LastIndex(baseType, "."); dotIdx >= 0 {
			baseType = baseType[dotIdx+1:]
		}
		if ft := lookupRecordFieldType(mod, baseType, e.Field); ft != "" {
			return ft
		}
		for _, otherMod := range pa.Modules {
			if ft := lookupRecordFieldType(otherMod, baseType, e.Field); ft != "" {
				return ft
			}
		}
		for _, extMod := range pa.ExternalModules {
			if ft := lookupRecordFieldType(extMod, baseType, e.Field); ft != "" {
				return ft
			}
		}
		return "a"

	case *RecordUpdateExpr:
		pa.inferExpr(mod, e.Spread, sc, imports, modFns, unqualFns, unqualCtors)
		for _, f := range e.Fields {
			pa.inferExpr(mod, f.Value, sc, imports, modFns, unqualFns, unqualCtors)
		}
		if e.Module != "" {
			if imp, ok := imports[e.Module]; ok {
				imp.Used = true
				if cm, ok := pa.Constructors[imp.ModulePath+"."+e.Constructor]; ok {
					return cm.TypeName
				}
			}
		}
		if cm, ok := pa.Constructors[mod.Name+"."+e.Constructor]; ok {
			return cm.TypeName
		}
		if cm, ok := unqualCtors[e.Constructor]; ok {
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
					pa.bindPatternVarsWithImports(mod, pat, st, clSc, imports)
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

func lookupRecordFieldType(m *Module, baseType, fieldName string) string {
	if m == nil || baseType == "" || fieldName == "" {
		return ""
	}
	for _, td := range m.Types {
		if td.Name == baseType {
			for _, v := range td.Variants {
				for _, f := range v.Fields {
					if f.Label == fieldName && f.Type != nil {
						return FormatTypeExpr(f.Type)
					}
				}
			}
		}
	}
	return ""
}

func (pa *ProjectAnalysis) resolveQualifiedMember(file, modPath string, fa *FieldAccessExpr) string {
	// 1. Workspace project modules take top priority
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
		return "Unknown"
	}

	// 2. External-First Resolution: real .gleam package sources under build/packages/*/src/ (always reflects latest installed stdlib/Hex API!)
	extSyms, hasExt := pa.ExternalSymbols[modPath]
	if hasExt {
		for _, sym := range extSyms {
			if sym.Name == fa.Field {
				if sym.Deprecated != "" {
					pa.addDiag(Diagnostic{
						File:     file,
						Severity: SeverityWarning,
						Code:     "W0204",
						Message:  fmt.Sprintf("'%s.%s' is deprecated: %s", modPath, fa.Field, sym.Deprecated),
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
	}

	// 3. Offline stdlib & ecosystem fallback registry
	if std, hasStd := stdlibRegistry[modPath]; hasStd {
		if fn, ok := std.Functions[fa.Field]; ok {
			return fn.Type
		}
		if tp, ok := std.Types[fa.Field]; ok {
			return tp.Name
		}
		if modPath == "gleam/option" && (fa.Field == "Some" || fa.Field == "None") {
			return "Option(a)"
		}
		if modPath == "gleam/order" && (fa.Field == "Lt" || fa.Field == "Eq" || fa.Field == "Gt") {
			return "Order"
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

	if hasExt {
		pa.addDiag(Diagnostic{
			File:     file,
			Severity: SeverityError,
			Code:     "E0208",
			Message:  fmt.Sprintf("Module '%s' has no public member '%s'", modPath, fa.Field),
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

func markTypeExprImports(te *TypeExpr, imports map[string]*Import) {
	if te == nil || imports == nil {
		return
	}
	if te.Module != "" {
		if imp, ok := imports[te.Module]; ok {
			imp.Used = true
		}
	}
	for _, a := range te.Args {
		markTypeExprImports(a, imports)
	}
	for _, p := range te.Params {
		markTypeExprImports(p, imports)
	}
	markTypeExprImports(te.ReturnType, imports)
}

func (pa *ProjectAnalysis) bindPatternVars(mod *Module, pat Pattern, expectedType string, sc *scope) {
	pa.bindPatternVarsWithImports(mod, pat, expectedType, sc, nil)
}

func (pa *ProjectAnalysis) bindPatternVarsWithImports(mod *Module, pat Pattern, expectedType string, sc *scope, imports map[string]*Import) {
	if pat.Alias != "" {
		sc.define(pat.Alias, expectedType, pat.Span, strings.HasPrefix(pat.Alias, "_"))
		pa.recordLocalType(mod.File, pat.Span.Start.Line, pat.Alias, expectedType)
	}
	if pat.Module != "" && imports != nil {
		if imp, ok := imports[pat.Module]; ok {
			imp.Used = true
		}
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
		if pat.PrefixModule != "" && imports != nil {
			if imp, ok := imports[pat.PrefixModule]; ok {
				imp.Used = true
			}
		} else if pat.PrefixVar != "" {
			if lv := sc.lookup(pat.PrefixVar); lv != nil {
				lv.used = true
			}
		}
		if pat.PrefixAlias != "" {
			sc.define(pat.PrefixAlias, "String", pat.Span, strings.HasPrefix(pat.PrefixAlias, "_"))
			pa.recordLocalType(mod.File, pat.Span.Start.Line, pat.PrefixAlias, "String")
		}
		if pat.Tail != nil {
			pa.bindPatternVarsWithImports(mod, *pat.Tail, "String", sc, imports)
		}
	case "bit_array":
		for _, seg := range pat.BitSegments {
			for _, opt := range seg.Options {
				if opt.Arg != nil {
					markExprVarsUsed(opt.Arg, sc, imports)
				}
			}
			segType := inferBitSegmentPatternType(seg.Options)
			pa.bindPatternVarsWithImports(mod, seg.Pattern, segType, sc, imports)
		}
	case "tuple":
		var elemTypes []string
		if strings.HasPrefix(expectedType, "#(") && strings.HasSuffix(expectedType, ")") {
			elemTypes = splitTopLevelTypeArgs(expectedType[2 : len(expectedType)-1])
		}
		for i, el := range pat.Elements {
			et := "a"
			if i < len(elemTypes) {
				et = elemTypes[i]
			}
			pa.bindPatternVarsWithImports(mod, el, et, sc, imports)
		}
	case "list":
		elemT := "a"
		if strings.HasPrefix(expectedType, "List(") && strings.HasSuffix(expectedType, ")") {
			elemT = expectedType[len("List(") : len(expectedType)-1]
		}
		for _, el := range pat.Elements {
			pa.bindPatternVarsWithImports(mod, el, elemT, sc, imports)
		}
		if pat.Tail != nil {
			pa.bindPatternVarsWithImports(mod, *pat.Tail, "List("+elemT+")", sc, imports)
		}
	case "constructor":
		for _, f := range pat.Fields {
			pa.bindPatternVarsWithImports(mod, f.Pattern, "a", sc, imports)
		}
	}
}

func inferBitSegmentPatternType(opts []BitArrayOption) string {
	for _, opt := range opts {
		switch opt.Name {
		case "utf8", "utf16", "utf32":
			return "String"
		case "utf8_codepoint", "utf16_codepoint", "utf32_codepoint":
			return "UtfCodepoint"
		case "float":
			return "Float"
		case "bytes", "binary", "bits", "bit_string":
			return "BitArray"
		}
	}
	return "Int"
}

func markExprVarsUsed(e Expr, sc *scope, imports map[string]*Import) {
	if e == nil {
		return
	}
	switch x := e.(type) {
	case *VarExpr:
		if !x.IsConstructor && sc != nil {
			if lv := sc.lookup(x.Name); lv != nil {
				lv.used = true
			}
		}
	case *UnaryExpr:
		markExprVarsUsed(x.Expr, sc, imports)
	case *BinaryExpr:
		markExprVarsUsed(x.Left, sc, imports)
		markExprVarsUsed(x.Right, sc, imports)
	case *FieldAccessExpr:
		if v, ok := x.Target.(*VarExpr); ok && !v.IsConstructor && imports != nil {
			if imp, isImp := imports[v.Name]; isImp {
				imp.Used = true
				return
			}
		}
		markExprVarsUsed(x.Target, sc, imports)
	case *CallExpr:
		markExprVarsUsed(x.Callee, sc, imports)
		for _, a := range x.Args {
			markExprVarsUsed(a.Value, sc, imports)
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

func splitTopLevelTypeArgs(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	tail := strings.TrimSpace(s[start:])
	if tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func isPolymorphicTypeVar(t string) bool {
	if t == "" || t == "_" || t == "Unknown" {
		return true
	}
	if strings.ContainsAny(t, "()#, ->.") {
		return false
	}
	c := t[0]
	return (c >= 'a' && c <= 'z') || c == '_'
}

func parseFnTypeParts(t string) (params []string, ret string, ok bool) {
	if !strings.HasPrefix(t, "fn(") {
		return nil, "", false
	}
	depth := 0
	closeIdx := -1
	for i := 2; i < len(t); i++ {
		if t[i] == '(' {
			depth++
		} else if t[i] == ')' {
			depth--
			if depth == 0 {
				closeIdx = i
				break
			}
		}
	}
	if closeIdx < 0 {
		return nil, "", false
	}
	params = splitTopLevelTypeArgs(t[3:closeIdx])
	rest := strings.TrimSpace(t[closeIdx+1:])
	if !strings.HasPrefix(rest, "->") {
		return params, "Nil", true
	}
	return params, strings.TrimSpace(strings.TrimPrefix(rest, "->")), true
}

func parseNamedTypeParts(t string) (base string, args []string, hasArgs bool) {
	openIdx := strings.IndexByte(t, '(')
	if openIdx < 0 || !strings.HasSuffix(t, ")") {
		base = strings.TrimSpace(t)
		if dot := strings.LastIndexByte(base, '.'); dot >= 0 {
			base = base[dot+1:]
		}
		return base, nil, false
	}
	base = strings.TrimSpace(t[:openIdx])
	if dot := strings.LastIndexByte(base, '.'); dot >= 0 {
		base = base[dot+1:]
	}
	args = splitTopLevelTypeArgs(t[openIdx+1 : len(t)-1])
	return base, args, true
}

func typesCompatible(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == b || isPolymorphicTypeVar(a) || isPolymorphicTypeVar(b) {
		return true
	}

	// 1. Structural Tuple Unification: `#(T1, T2, ...)`
	aIsTuple := strings.HasPrefix(a, "#(") && strings.HasSuffix(a, ")")
	bIsTuple := strings.HasPrefix(b, "#(") && strings.HasSuffix(b, ")")
	if aIsTuple || bIsTuple {
		if !aIsTuple || !bIsTuple {
			return false
		}
		elemsA := splitTopLevelTypeArgs(a[2 : len(a)-1])
		elemsB := splitTopLevelTypeArgs(b[2 : len(b)-1])
		if len(elemsA) != len(elemsB) {
			return false
		}
		for i := range elemsA {
			if !typesCompatible(elemsA[i], elemsB[i]) {
				return false
			}
		}
		return true
	}

	// 2. Structural Function Type Unification: `fn(P1, ...) -> R`
	aParams, aRet, aIsFn := parseFnTypeParts(a)
	bParams, bRet, bIsFn := parseFnTypeParts(b)
	if aIsFn || bIsFn {
		if !aIsFn || !bIsFn || len(aParams) != len(bParams) {
			return false
		}
		for i := range aParams {
			if !typesCompatible(aParams[i], bParams[i]) {
				return false
			}
		}
		return typesCompatible(aRet, bRet)
	}

	// 3. Named & Parameterized Container Unification (stripping module qualifiers e.g. `view.ViewContext` == `ViewContext`)
	baseA, argsA, hasArgsA := parseNamedTypeParts(a)
	baseB, argsB, hasArgsB := parseNamedTypeParts(b)
	if baseA != baseB {
		return false
	}
	if !hasArgsA || !hasArgsB {
		return true
	}
	if len(argsA) != len(argsB) {
		return false
	}
	for i := range argsA {
		if !typesCompatible(argsA[i], argsB[i]) {
			return false
		}
	}
	return true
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
		mod = pa.ExternalModules[modName]
	}
	if mod == nil {
		return nil
	}

	qualMod, word, wordSpan := extractSymbolAt(src, line, col)
	if word == "" {
		return nil
	}

	// Qualified module access: `io.println` or `list.map` — External-First Resolution!
	if qualMod != "" {
		for _, imp := range mod.Imports {
			if imp.Alias == qualMod {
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
				if extSyms, hasExt := pa.ExternalSymbols[imp.ModulePath]; hasExt {
					for _, sym := range extSyms {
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
			}
		}
	}

	// Current module top-level declarations & constructors
	curSyms := pa.SymbolsByMod[modName]
	if len(curSyms) == 0 {
		curSyms = pa.ExternalSymbols[modName]
	}
	for _, sym := range curSyms {
		if sym.Name == word {
			return symbolToHover(sym, wordSpan)
		}
		for _, ch := range sym.Children {
			if ch.Name == word {
				return symbolToHover(ch, wordSpan)
			}
		}
	}

	// Imported module alias itself (External-First!)
	for _, imp := range mod.Imports {
		if imp.Alias == word {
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
			if extMod, ok := pa.ExternalModules[imp.ModulePath]; ok {
				docs := strings.Join(extMod.ModDocs, "\n")
				support := "universal"
				if std, hasStd := stdlibRegistry[imp.ModulePath]; hasStd {
					support = std.TargetSupport
					if docs == "" {
						docs = std.Docs
					}
				}
				return &HoverInfo{
					Symbol:        imp.ModulePath,
					Kind:          "module",
					Signature:     "import " + imp.ModulePath,
					Documentation: docs,
					TargetSupport: support,
					DefinedIn:     extMod.File,
					DefLine:       1,
					Span:          wordSpan,
				}
			}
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
	if mod == nil {
		mod = pa.ExternalModules[modName]
	}

	// Module import path completion: `import gleam/...` or `import lustre/...`
	if isImportPath, impPrefix := extractImportPathPrefix(src, line, col); isImportPath {
		var modItems []CompletionItem
		seenMods := map[string]bool{}
		for mPath, mObj := range pa.Modules {
			if mPath == modName || seenMods[mPath] {
				continue
			}
			seenMods[mPath] = true
			modItems = append(modItems, CompletionItem{
				Label:         mPath,
				Kind:          SymbolModule,
				Detail:        "workspace module (" + mObj.File + ")",
				Documentation: strings.Join(mObj.ModDocs, "\n"),
				InsertText:    mPath,
				TargetSupport: "universal",
				SortPriority:  1,
			})
		}
		for mPath, extMod := range pa.ExternalModules {
			if seenMods[mPath] {
				continue
			}
			seenMods[mPath] = true
			docs := strings.Join(extMod.ModDocs, "\n")
			support := "universal"
			if std, ok := stdlibRegistry[mPath]; ok {
				support = std.TargetSupport
				if docs == "" {
					docs = std.Docs
				}
			}
			modItems = append(modItems, CompletionItem{
				Label:         mPath,
				Kind:          SymbolModule,
				Detail:        "package module (" + extMod.File + ")",
				Documentation: docs,
				InsertText:    mPath,
				TargetSupport: support,
				SortPriority:  2,
			})
		}
		for mPath, std := range stdlibRegistry {
			if seenMods[mPath] {
				continue
			}
			seenMods[mPath] = true
			modItems = append(modItems, CompletionItem{
				Label:         mPath,
				Kind:          SymbolModule,
				Detail:        "stdlib / core module",
				Documentation: std.Docs,
				InsertText:    mPath,
				TargetSupport: std.TargetSupport,
				SortPriority:  3,
			})
		}
		return filterAndSortCompletions(modItems, impPrefix)
	}

	qualMod, prefix := extractCompletionContext(src, line, col)
	var items []CompletionItem

	// Member access completion: `io.` or `list.` or `platform.` (External-First!)
	if qualMod != "" && mod != nil {
		for _, imp := range mod.Imports {
			if imp.Alias == qualMod {
				seenMember := map[string]bool{}
				if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
					for _, sym := range pa.SymbolsByMod[targetMod.Name] {
						if !sym.Public {
							continue
						}
						seenMember[sym.Name] = true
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
							if ch.Public && !seenMember[ch.Name] {
								seenMember[ch.Name] = true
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
				if extSyms, hasExt := pa.ExternalSymbols[imp.ModulePath]; hasExt {
					for _, sym := range extSyms {
						if !seenMember[sym.Name] {
							seenMember[sym.Name] = true
							items = append(items, CompletionItem{
								Label:         sym.Name,
								Kind:          sym.Kind,
								Detail:        sym.Signature,
								Documentation: sym.Docs,
								InsertText:    sym.Name,
								TargetSupport: sym.TargetSupport,
								SortPriority:  1,
							})
						}
						for _, ch := range sym.Children {
							if !seenMember[ch.Name] {
								seenMember[ch.Name] = true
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
				if std, ok := stdlibRegistry[imp.ModulePath]; ok {
					for _, fn := range std.Functions {
						if !seenMember[fn.Name] {
							seenMember[fn.Name] = true
							items = append(items, CompletionItem{
								Label:         fn.Name,
								Kind:          SymbolFunction,
								Detail:        fn.Signature,
								Documentation: fn.Docs,
								InsertText:    fn.Name,
								TargetSupport: fn.TargetSupport,
								SortPriority:  2,
							})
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
		mod = pa.ExternalModules[modName]
	}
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
				} else if extSyms, hasExt := pa.ExternalSymbols[imp.ModulePath]; hasExt {
					for _, sym := range extSyms {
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

	curSyms := pa.SymbolsByMod[modName]
	if len(curSyms) == 0 {
		curSyms = pa.ExternalSymbols[modName]
	}
	for _, sym := range curSyms {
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
		if imp.Alias == word || strings.HasSuffix(imp.ModulePath, "/"+word) || imp.ModulePath == word {
			if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
				return &Location{
					File: targetMod.File,
					Span: Span{Start: Position{Line: 1, Column: 1}, End: Position{Line: 1, Column: 1}},
				}
			}
			if extMod, ok := pa.ExternalModules[imp.ModulePath]; ok {
				return &Location{
					File: extMod.File,
					Span: Span{Start: Position{Line: 1, Column: 1}, End: Position{Line: 1, Column: 1}},
				}
			}
		}
		for _, uq := range imp.Unqual {
			localName := uq.Name
			if uq.Alias != "" {
				localName = uq.Alias
			}
			if localName == word {
				if targetMod, ok := pa.Modules[imp.ModulePath]; ok {
					for _, sym := range pa.SymbolsByMod[targetMod.Name] {
						if sym.Name == uq.Name {
							return &Location{File: sym.File, Span: sym.NameSpan}
						}
						for _, ch := range sym.Children {
							if ch.Name == uq.Name {
								return &Location{File: ch.File, Span: ch.NameSpan}
							}
						}
					}
				} else if extSyms, hasExt := pa.ExternalSymbols[imp.ModulePath]; hasExt {
					for _, sym := range extSyms {
						if sym.Name == uq.Name {
							return &Location{File: sym.File, Span: sym.NameSpan}
						}
						for _, ch := range sym.Children {
							if ch.Name == uq.Name {
								return &Location{File: ch.File, Span: ch.NameSpan}
							}
						}
					}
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
		if strings.HasPrefix(f, "build/packages/") {
			continue
		}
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
	if e == nil {
		return "Unknown"
	}
	switch x := e.(type) {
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
	case *BitArrayExpr:
		return "BitArray"
	case *UnaryExpr:
		switch x.Op {
		case "-":
			if quickLiteralType(x.Expr) == "Float" {
				return "Float"
			}
			return "Int"
		case "-.":
			return "Float"
		case "!":
			return "Bool"
		}
	case *BinaryExpr:
		switch x.Op {
		case "<>":
			return "String"
		case "+", "-", "*", "/", "%":
			return "Int"
		case "+.", "-.", "*.", "/.", "%.":
			return "Float"
		case "&&", "||", "==", "!=", "<", "<=", ">", ">=", "<.", "<=.", ">.", ">=.":
			return "Bool"
		}
	case *ListExpr:
		if len(x.Elements) > 0 {
			return "List(" + quickLiteralType(x.Elements[0]) + ")"
		}
		return "List(a)"
	case *TupleExpr:
		var ts []string
		for _, el := range x.Elements {
			ts = append(ts, quickLiteralType(el))
		}
		return "#(" + strings.Join(ts, ", ") + ")"
	case *VarExpr:
		if x.IsConstructor {
			if x.Name == "Ok" || x.Name == "Error" {
				return "Result(a, e)"
			}
			if x.Name == "Some" || x.Name == "None" {
				return "Option(a)"
			}
			return x.Name
		}
	case *CallExpr:
		if v, ok := x.Callee.(*VarExpr); ok && v.IsConstructor {
			if v.Name == "Ok" || v.Name == "Error" {
				return "Result(a, e)"
			}
			if v.Name == "Some" || v.Name == "None" {
				return "Option(a)"
			}
			return v.Name
		}
	}
	return "a"
}

func extractImportPathPrefix(src string, line, col int) (bool, string) {
	lines := strings.Split(src, "\n")
	if line < 1 || line > len(lines) {
		return false, ""
	}
	row := lines[line-1]
	idx := col - 1
	if idx > len(row) {
		idx = len(row)
	}
	if idx < 0 {
		idx = 0
	}
	before := strings.TrimLeft(row[:idx], " \t")
	if !strings.HasPrefix(before, "import ") {
		return false, ""
	}
	rest := strings.TrimPrefix(before, "import ")
	if strings.ContainsAny(rest, ".{ ") {
		return false, ""
	}
	return true, rest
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
