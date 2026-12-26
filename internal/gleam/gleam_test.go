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

