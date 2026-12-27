package gleam

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sampleGleamCode = `import gleam/io
import gleam/int
import gleam/list
import gleam/result

pub type User {
  User(name: String, score: Int)
  Guest
}

pub fn describe_user(user: User) -> String {
  case user {
    User(name: n, score: s) if s >= 100 -> "VIP " <> n <> " (" <> int.to_string(s) <> ")"
    User(name: n, score: s) -> n <> ": " <> int.to_string(s)
    Guest -> "Guest"
  }
}

pub fn double_scores(nums: List(Int)) -> Int {
  nums
  |> list.map(fn(x) { x * 2 })
  |> list.filter(fn(x) { x > 4 })
  |> int.sum
}

pub fn use_demo(input: String) -> Result(Int, Nil) {
  use parsed <- result.try(int.parse(input))
  Ok(parsed + 8)
}

pub fn main() {
  let u = User(name: "Lucy", score: 120)
  let updated = User(..u, score: 150)
  io.println(describe_user(updated))
  let total = double_scores([1, 2, 3, 4])
  io.println("Total=" <> int.to_string(total))
  case use_demo("34") {
    Ok(v) -> io.println("Use=" <> int.to_string(v))
    Error(_) -> io.println("Err")
  }
}
`

func TestParseAnalyzeAndRunBeamVM(t *testing.T) {
	files := map[string]string{
		"src/app.gleam": sampleGleamCode,
	}
	pa := AnalyzeWorkspace(files, nil, TargetBeam)
	for _, d := range pa.AllDiags {
		if d.Severity == SeverityError {
			t.Fatalf("unexpected diagnostic error: %+v", d)
		}
	}

	vm := NewBeamVM(pa, TargetBeam)
	res := vm.RunFunction("app", "main")
	if !res.Success {
		t.Fatalf("BEAM VM execution failed: %s", res.Stderr)
	}
	if !strings.Contains(res.Stdout, "VIP Lucy (150)") {
		t.Fatalf("expected VIP Lucy (150) in stdout, got:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "Total=14") {
		t.Fatalf("expected Total=14 in stdout, got:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "Use=42") {
		t.Fatalf("expected Use=42 in stdout, got:\n%s", res.Stdout)
	}
}

func TestJavaScriptCodegenAndNodeExecution(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	files := map[string]string{
		"src/app.gleam": sampleGleamCode,
	}
	pa := AnalyzeWorkspace(files, nil, TargetJavaScript)
	jsRes, err := CompileProjectToJS(pa, "app")
	if err != nil {
		t.Fatalf("CompileProjectToJS failed: %v", err)
	}

	tmpDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmpDir, "$gleam_prelude.mjs"), []byte(jsRes.PreludeMJS), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "app.mjs"), []byte(jsRes.ModulesMJS["app"]), 0644); err != nil {
		t.Fatal(err)
	}
	runner := `import { main } from "./app.mjs"; main();`
	if err := os.WriteFile(filepath.Join(tmpDir, "run.mjs"), []byte(runner), 0644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(nodeBin, filepath.Join(tmpDir, "run.mjs"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node execution failed (%v):\n%s\nGenerated JS:\n%s", err, string(out), jsRes.ModulesMJS["app"])
	}
	stdout := string(out)
	if !strings.Contains(stdout, "VIP Lucy (150)") || !strings.Contains(stdout, "Total=14") || !strings.Contains(stdout, "Use=42") {
		t.Fatalf("unexpected Node.js output:\n%s", stdout)
	}
}

func TestTargetModeDiagnosticsAndBeamConcurrency(t *testing.T) {
	beamOnlySrc := `import gleam/io
import gleam/erlang/process

@external(erlang, "erlang", "system_info")
pub fn otp_info() -> String

pub fn main() {
  let subj = process.new_subject()
  let _pid = process.start(fn() {
    process.send(subj, "hello from BEAM actor!")
  }, True)
  case process.receive(subj, 500) {
    Ok(msg) -> io.println(msg)
    Error(_) -> io.println("timeout")
  }
}
`
	files := map[string]string{"src/actor_demo.gleam": beamOnlySrc}

	// 1. In JavaScript mode, should report target incompatibility diagnostics (E0303 + E0301)!
	paJS := AnalyzeWorkspace(files, nil, TargetJavaScript)
	if len(paJS.AllDiags) < 2 {
		t.Fatalf("expected target mismatch errors in JavaScript mode, got: %+v", paJS.AllDiags)
	}

	// 2. In BEAM mode, should have 0 errors and actually run concurrent BEAM processes!
	paBeam := AnalyzeWorkspace(files, nil, TargetBeam)
	for _, d := range paBeam.AllDiags {
		if d.Severity == SeverityError {
			t.Fatalf("unexpected error in BEAM mode: %+v", d)
		}
	}
	vm := NewBeamVM(paBeam, TargetBeam)
	res := vm.RunFunction("actor_demo", "main")
	if !res.Success || !strings.Contains(res.Stdout, "hello from BEAM actor!") {
		t.Fatalf("BEAM actor execution failed: stdout=%q stderr=%q", res.Stdout, res.Stderr)
	}
	if len(res.BeamProcesses) < 2 {
		t.Fatalf("expected >= 2 BEAM processes recorded, got %d", len(res.BeamProcesses))
	}

	// 3. Erlang codegen verification
	erlRes, err := CompileProjectToErlang(paBeam, "actor_demo")
	if err != nil {
		t.Fatal(err)
	}
	erlCode := erlRes.ModulesErl["actor_demo"]
	if !strings.Contains(erlCode, "-module(actor_demo).") || !strings.Contains(erlCode, "gleam@erlang@process:new_subject()") {
		t.Fatalf("unexpected Erlang codegen:\n%s", erlCode)
	}
}

func TestStepDebuggerAndWatchEval(t *testing.T) {
	files := map[string]string{"src/app.gleam": sampleGleamCode}
	pa := AnalyzeWorkspace(files, nil, TargetBeam)

	dc, state := StartDebugSession(pa, TargetBeam, "app", "main", nil, true)
	if state.Status != "paused" {
		t.Fatalf("expected paused state on entry, got %+v", state)
	}
	// Step over `let u = User(...)`
	state = dc.Step(DebugStepOver)
	if state.Status != "paused" {
		t.Fatalf("expected paused after step over, got %+v", state)
	}
	val, typ, err := dc.EvalInPausedFrame("u.name")
	if err != nil || val != `"Lucy"` || typ != "String" {
		t.Fatalf("watch eval failed: val=%s typ=%s err=%v", val, typ, err)
	}
	final := dc.Step(DebugContinue)
	if final.Status != "completed" {
		t.Fatalf("expected completed after continue, got %+v", final)
	}
}

func TestREPLFormatterAndTestRunner(t *testing.T) {
	repl := NewREPLSession()
	r1 := repl.Eval("let nums = [10, 20, 30]", nil, TargetBeam)
	if r1.Error != "" || r1.Value != "[10, 20, 30]" {
		t.Fatalf("REPL let failed: %+v", r1)
	}
	r2 := repl.Eval("nums |> list.map(fn(x) { x + 5 }) |> int.sum", nil, TargetJavaScript)
	if r2.Error != "" || r2.Value != "75" {
		t.Fatalf("REPL pipe failed: %+v", r2)
	}

	formatted, err := FormatSource("//// Mod header\nimport gleam/io\n// helper comment\npub fn main(){let msg=\"hi\" io.println(msg)}")
	if err != nil || !strings.Contains(formatted, "  let msg = \"hi\"\n  io.println(msg)") || !strings.Contains(formatted, "// helper comment") || !strings.Contains(formatted, "//// Mod header") {
		t.Fatalf("formatter failed: err=%v out=%q", err, formatted)
	}

	testFiles := map[string]string{
		"src/math_util.gleam":       "pub fn add(a: Int, b: Int) -> Int { a + b }\n",
		"test/math_util_test.gleam": "import gleeunit/should\nimport math_util\npub fn add_test() {\n  should.equal(math_util.add(20, 22), 42)\n}\n",
	}
	pa := AnalyzeWorkspace(testFiles, nil, TargetBeam)
	suite := RunTestsInVM(pa, TargetBeam, "")
	if suite.Total != 1 || suite.Passed != 1 || suite.Failed != 0 {
		t.Fatalf("test runner failed: %+v", suite)
	}
}

func TestStdlibExtensionsStructuralTypesAndImportedADTFields(t *testing.T) {
	files := map[string]string{
		"build/packages/custom_pkg/src/custom/helper.gleam": `
pub type CustomBox(a) {
  CustomBox(inner: a)
}
pub fn wrap_box(v: a) -> CustomBox(a) {
  CustomBox(inner: v)
}
`,
		"src/app/types.gleam": `
pub type Coord {
  Coord(x: Int, y: Int)
}
pub type ViewCtx {
  ViewCtx(origin: Coord, label: String)
}
`,
		"src/app/main.gleam": `
import app/types.{type Coord, Coord, ViewCtx}
import custom/helper
import gleam/dict.{type Dict}
import gleam/list
import gleam/option.{type Option, None, Some}
import gleam/string

pub fn build_ctx() -> types.ViewCtx {
  ViewCtx(origin: Coord(3, 7), label: "ok")
}

pub fn partition_coords(xs: List(Coord)) -> #(Dict(Coord, List(Int)), List(Coord)) {
  use #(m, rest), c <- list.fold(xs, #(dict.new(), []))
  case c.x > 0 {
    True -> #(dict.insert(m, c, [c.y]), rest)
    False -> #(m, [c, ..rest])
  }
}

pub fn inspect_opt(c: Coord) -> #(List(Coord), Option(Coord), Int, Option(String)) {
  #([c], Some(c), c.x + c.y, None)
}

pub fn transform_query(raw: String) -> String {
  let trimmed = string.drop_start(raw, 1)
  let base = case string.split_once(trimmed, "?") {
    Ok(#(path, _q)) -> path
    Error(_) -> trimmed
  }
  let d =
    dict.from_list([#(1, 10), #(2, 25)])
    |> dict.filter(fn(k, _v) { k == 2 })
    |> dict.map_values(fn(_k, v) { v * 2 })
  let kept =
    dict.values(d)
    |> list.filter_map(fn(n) {
      case n > 20 {
        True -> Ok(base)
        False -> Error(Nil)
      }
    })
  let _boxed = helper.wrap_box(kept)
  string.join(kept, ",")
}
`,
		"test/app_test.gleam": `
import app/main
import app/types.{Coord}

pub fn imported_adt_and_stdlib_test() {
  let ctx = main.build_ctx()
  assert ctx.origin.x == 3
  assert ctx.origin.y == 7
  let #(_m, negs) = main.partition_coords([Coord(1, 5), Coord(-2, 9)])
  assert negs == [Coord(-2, 9)]
  assert main.transform_query("/index.html?lang=ja") == "index.html"
}
`,
	}

	pa := AnalyzeWorkspace(files, nil, TargetJavaScript)
	if len(pa.AllDiags) != 0 {
		t.Fatalf("expected 0 diagnostics (no false E0208/E0202), got %d: %+v", len(pa.AllDiags), pa.AllDiags)
	}

	// Ensure real type mismatches are STILL caught by structural type unifier
	badFiles := map[string]string{
		"src/bad.gleam": "pub fn broken() -> #(Int, String) { #(1, 2) }\n",
	}
	paBad := AnalyzeWorkspace(badFiles, nil, TargetJavaScript)
	if len(paBad.AllDiags) == 0 || paBad.AllDiags[0].Code != "E0202" {
		t.Fatalf("expected E0202 on real tuple element type mismatch #(Int, String) vs #(Int, Int), got: %+v", paBad.AllDiags)
	}

	// Execute test suite in Go BEAM VM
	suite := RunTestsInVM(pa, TargetBeam, "")
	if suite.Total != 1 || suite.Passed != 1 || suite.Failed != 0 {
		t.Fatalf("expected test to pass in VM, got: %+v", suite)
	}
}

func TestModernGleamSyntaxV1_17AndExternalFirstStdlib(t *testing.T) {
	// Simulate an updated gleam_stdlib module containing modern Gleam v1.17+ attributes, trailing commas,
	// bit array patterns, and a brand-new function not present in static stdlibRegistry!
	updatedStdlibList := `//// Modern gleam/list from gleam_stdlib
@internal
pub type InternalMarker {
  @deprecated("Legacy marker")
  LegacyMarker
  ActiveMarker
}

@external(
  erlang,
  "lists",
  "reverse",
)
@external(
  javascript,
  "./gleam_stdlib.mjs",
  "reverse_list",
)
pub fn ultra_chunk_2026(items: List(a), size: Int) -> List(List(a)) {
  let _ = size
  [items]
}
`

	modernApp := `import gleam/dynamic/decode
import gleam/int
import gleam/list
import gleam/result
import gleam/yielder

pub const api_prefix = "api/"

pub type Profile {
  Profile(name: String, score: Int)
}

pub fn parse_packet(packet: BitArray) -> String {
  case packet {
    <<"GET ":utf8, ver:8, len:8, payload:bytes-size(len), _rest:bits>> ->
      "v" <> int.to_string(ver) <> ":" <> int.to_string(len) <> ":" <> case payload {
        <<"OK":utf8>> -> "OK"
        _ -> "OTHER"
      }
    <<>> -> "EMPTY"
    _ -> "UNKNOWN"
  }
}

pub fn match_routes(path: String, delta: Float) -> String {
  case
    path,
    delta,
  {
    "v1/" as ver <> rest, -.1.5 -> ver <> rest
    api_prefix <> tail, _ -> "api:" <> tail
    _, _ -> "fallback"
  }
}

pub fn modern_workflow(name: String, score: Int) -> Result(Int, Nil) {
  let prof = Profile(name:, score:)
  let score = score + 10
  let updated = Profile(..prof, score:)
  let Profile(name: extracted_name, ..) = updated
  let _unicode = "\u{2728}\e[0m" <> extracted_name

  // Pipeline echo & echo ... as "tag"
  let piped =
    [1, 2, 3]
    |> echo
    |> echo as "after-first-echo"
    |> list.map(fn(n) { n * 2 })

  let echoed_sum = echo int.sum(piped) as "sum-tag"

  // Gleam 1.11+ assert ... as & let assert ... as
  assert echoed_sum == 12 as "doubled sum must equal 12"
  let assert Ok(parsed) = int.parse("30") as "must parse 30"

  // Modern gleam/yielder & decode APIs + External-First brand-new stdlib function
  let _seq = yielder.from_list([1, 2]) |> yielder.to_list
  let _dec = decode.optional_field("count", 0, decode.int, fn(v) { decode.success(v) })
  let chunks = list.ultra_chunk_2026(piped, 2)
  assert list.length(chunks) == 1

  // Multiline use with trailing comma before <-
  use bonus, <- result.try(Ok(parsed))

  // Newline parenthesized expression after a statement must NOT be parsed as calling previous value
  let _ = int.to_string(bonus)
  (echoed_sum + bonus)
  |> Ok
}
`

	files := map[string]string{
		"build/packages/gleam_stdlib/src/gleam/list.gleam": updatedStdlibList,
		"src/modern_app.gleam":                             modernApp,
	}

	pa := AnalyzeWorkspace(files, nil, TargetBeam)
	for _, d := range pa.AllDiags {
		if d.Severity == SeverityError {
			t.Fatalf("unexpected error diagnostic on modern Gleam v1.17+ syntax: %+v", d)
		}
	}
	if len(pa.AllDiags) != 0 {
		t.Fatalf("expected 0 warnings/errors on modern_app.gleam, got: %+v", pa.AllDiags)
	}

	// Verify Formatter round-trip preserves bit array options (:utf8, :bytes-size(len), :bits), echo as, and assert as!
	formatted, err := FormatSource(modernApp)
	if err != nil {
		t.Fatalf("FormatSource failed on modern Gleam v1.17+ code: %v", err)
	}
	for _, mustKeep := range []string{
		`<<"GET ":utf8, ver:8, len:8, payload:bytes-size(len), _rest:bits>>`,
		`|> echo`,
		`|> echo as "after-first-echo"`,
		`assert echoed_sum == 12 as "doubled sum must equal 12"`,
		`let assert Ok(parsed) = int.parse("30") as "must parse 30"`,
	} {
		if !strings.Contains(formatted, mustKeep) {
			t.Fatalf("formatted code lost construct %q:\n%s", mustKeep, formatted)
		}
	}

	// Verify External-First Hover, Completion, and Go-To-Definition on list.ultra_chunk_2026
	lines := strings.Split(modernApp, "\n")
	callLine := 0
	callCol := 0
	for idx, ln := range lines {
		if c := strings.Index(ln, "ultra_chunk_2026"); c >= 0 {
			callLine = idx + 1
			callCol = c + 3
			break
		}
	}
	if callLine == 0 {
		t.Fatalf("failed to locate ultra_chunk_2026 line")
	}
	hov := pa.Hover("src/modern_app.gleam", callLine, callCol)
	if hov == nil || !strings.Contains(hov.Signature, "ultra_chunk_2026") || hov.DefinedIn != "build/packages/gleam_stdlib/src/gleam/list.gleam" {
		t.Fatalf("expected External-First hover from gleam_stdlib source, got: %+v", hov)
	}
	defLoc := pa.Definition("src/modern_app.gleam", callLine, callCol)
	if defLoc == nil || defLoc.File != "build/packages/gleam_stdlib/src/gleam/list.gleam" {
		t.Fatalf("expected External-First definition in build/packages/gleam_stdlib/src/gleam/list.gleam, got: %+v", defLoc)
	}

	// Verify runtime execution of bit array construction/matching, echo, assert as, and constant prefix patterns!
	files["src/runner.gleam"] = `import modern_app
pub fn run_all() -> String {
  let pkt = <<"GET ":utf8, 1:8, 2:8, "OK":utf8, 255:8>>
  let p1 = modern_app.parse_packet(pkt)
  let r1 = modern_app.match_routes("v1/users", -1.5)
  let r2 = modern_app.match_routes("api/items", 0.0)
  let assert Ok(total) = modern_app.modern_workflow("Lucy", 90)
  case total == 42 {
    True -> p1 <> "|" <> r1 <> "|" <> r2
    False -> "bad"
  }
}
`
	paRun := AnalyzeWorkspace(files, nil, TargetBeam)
	vm := NewBeamVM(paRun, TargetBeam)
	execRes := vm.RunFunction("runner", "run_all")
	if !execRes.Success {
		t.Fatalf("BEAM VM execution of modern syntax failed: %s", execRes.Stderr)
	}
	if execRes.ReturnValue != `"v1:2:OK|v1/users|api:items"` {
		t.Fatalf("unexpected execution result: %s (stdout=%s)", execRes.ReturnValue, execRes.Stdout)
	}
	if !strings.Contains(execRes.Stdout, "after-first-echo") || !strings.Contains(execRes.Stdout, "sum-tag") {
		t.Fatalf("expected echo ... as tags in stdout, got:\n%s", execRes.Stdout)
	}
}


