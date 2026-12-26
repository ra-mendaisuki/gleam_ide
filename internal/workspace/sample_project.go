package workspace

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EnsureDemoProject creates a rich dual-target (JavaScript & BEAM) Gleam project if rootDir has no gleam.toml,
// and gently seeds sample CSV, JSON, and PDF files only inside the built-in demo_project workspace.
func EnsureDemoProject(rootDir string) error {
	tomlPath := filepath.Join(rootDir, "gleam.toml")
	if _, err := os.Stat(tomlPath); err == nil {
		if strings.EqualFold(filepath.Base(filepath.Clean(rootDir)), "demo_project") {
			_ = ensureSampleRichFiles(rootDir)
		}
		return nil
	}
	return ScaffoldProject(rootDir, "gleam_showcase", "cross_platform")
}

// ScaffoldProject generates a complete Gleam project from one of 4 IDE templates:
// "cross_platform", "beam_actor", "js_fullstack", or "library".
func ScaffoldProject(rootDir, pkgName, template string) error {
	if pkgName == "" {
		pkgName = "gleam_app"
	}
	files := map[string]string{}

	defaultTarget := "erlang"
	if template == "js_fullstack" {
		defaultTarget = "javascript"
	}

	files["gleam.toml"] = fmt.Sprintf(`name = %q
version = "0.1.0"
description = "Cross-target Gleam application built with Gleam Studio IDE"
target = %q

[javascript]
typescript_declarations = true
runtime = "nodejs"

[dependencies]
gleam_stdlib = ">= 0.44.0 and < 2.0.0"

[dev-dependencies]
gleeunit = ">= 1.0.0 and < 2.0.0"
`, pkgName, defaultTarget)

	files[".gitignore"] = `/build
/erl_crash.dump
*.beam
`

	files["README.md"] = fmt.Sprintf(`# %s

Welcome to **Gleam Studio IDE** — High-Performance Dual-Target Gleam Development Environment!

## Switching Targets (JavaScript Mode ⇄ BEAM Mode)
Use the **Target Switcher** in the top toolbar (`+"`⚡ BEAM (Erlang/OTP)`"+` vs `+"`🟨 JavaScript (ESM)`"+`):
- **BEAM Mode (`+"`erlang`"+`)**: Compiles to Erlang/OTP `+"`.erl`"+`, inspects lightweight BEAM processes (`+"`<0.80.0>`"+`) & mailboxes, and executes BEAM actor concurrency.
- **JavaScript Mode (`+"`javascript`"+`)**: Compiles to modern ES Modules `+"`.mjs`"+` + TypeScript `+"`.d.ts`"+` declarations and runs natively on **Node.js**.
`, pkgName)

	switch template {
	case "beam_actor":
		files["src/"+pkgName+".gleam"] = `//// BEAM Concurrent Actor & Typed Subject Showcase
//// Note: Switch to JavaScript Mode to see target-aware compiler diagnostics!

import gleam/erlang/process
import gleam/int
import gleam/io
import gleam/list

pub type WorkerMsg {
  ComputeSquare(value: Int)
}

pub fn main() {
  io.println("=== Gleam BEAM Actor Pipeline ===")
  let self_pid = process.self()
  io.println("Coordinator PID: " <> process.pid_to_string(self_pid))

  let reply_box = process.new_subject()

  list.each([3, 7, 11], fn(n) {
    process.start(fn() {
      process.send(reply_box, n * n)
    }, True)
  })

  let r1 = receive_or_zero(reply_box)
  let r2 = receive_or_zero(reply_box)
  let r3 = receive_or_zero(reply_box)
  let total = r1 + r2 + r3
  io.println("Concurrent Worker Squares Sum = " <> int.to_string(total))
}

fn receive_or_zero(subj: process.Subject(Int)) -> Int {
  case process.receive(subj, 500) {
    Ok(val) -> val
    Error(_) -> 0
  }
}
`
		files["test/"+pkgName+"_test.gleam"] = `import gleeunit/should

pub fn arithmetic_test() {
  should.equal(3 * 3 + 7 * 7 + 11 * 11, 179)
}
`

	case "js_fullstack":
		files["src/"+pkgName+".gleam"] = fmt.Sprintf(`//// JavaScript Mode FFI & Pipeline Showcase

import gleam/int
import gleam/io
import gleam/list
import js_ffi

pub fn main() {
  io.println("=== Gleam JavaScript Mode Showcase ===")
  io.println("Runtime: " <> js_ffi.v8_engine_banner())

  let scores = [12, 25, 40, 8, 55]
  let boosted =
    scores
    |> list.filter(fn(s) { s >= 20 })
    |> list.map(fn(s) { s * 2 })
    |> int.sum

  io.println("Boosted High Scores Sum = " <> int.to_string(boosted))
}
`)
		files["src/js_ffi.gleam"] = `/// JavaScript-only FFI module (try switching to BEAM Mode to see Target Diagnostics!)
@external(javascript, "./js_ffi_impl.mjs", "v8_engine_banner")
pub fn v8_engine_banner() -> String
`
		files["src/js_ffi_impl.mjs"] = `export function v8_engine_banner() {
  return "Node.js " + process.version + " (V8 " + process.versions.v8 + ", " + process.platform + "/" + process.arch + ")";
}
`
		files["test/"+pkgName+"_test.gleam"] = `import gleam/list
import gleeunit/should

pub fn pipeline_test() {
  let res = [1, 2, 3, 4] |> list.map(fn(x) { x * 10 })
  should.equal(res, [10, 20, 30, 40])
}
`

	default:
		// Rich Dual-Target Cross-Platform Showcase (runs out-of-the-box in BOTH BEAM Mode AND JavaScript Mode!)
		files["src/"+pkgName+".gleam"] = `//// Cross-Platform Gleam Application (Runs in BOTH BEAM Mode & JavaScript Mode!)

import gleam/int
import gleam/io
import gleam/list
import gleam/result
import gleam/string
import platform
import task_engine.{type Priority, type Task, Critical, High, Low, Task}

/// Entry point executed by Run (F5) or Debug in either JavaScript or BEAM mode.
pub fn main() {
  io.println("====================================================")
  io.println("  Gleam Studio IDE — Dual-Target Runtime Showcase")
  io.println("====================================================")
  io.println("Active Target : " <> string.uppercase(platform.target_name()))
  io.println("Runtime Info  : " <> platform.runtime_info())
  io.println("----------------------------------------------------")

  let backlog = [
    Task(id: 101, title: "Compile Gleam AST to ES Modules", priority: High, points: 8),
    Task(id: 102, title: "Spawn BEAM OTP Actor Supervisors", priority: Critical, points: 13),
    Task(id: 103, title: "Format Gleam workspace modules", priority: Low, points: 3),
    Task(id: 104, title: "Type-check @external FFI bindings", priority: Critical, points: 8),
  ]

  let summary = task_engine.summarize_sprint(backlog)
  io.println(summary)

  let critical_titles =
    backlog
    |> task_engine.filter_by_priority(Critical)
    |> list.map(fn(t) { "  * [#" <> int.to_string(t.id) <> "] " <> t.title })
    |> string.join("\n")

  io.println("Critical Path Tasks:\n" <> critical_titles)

  case compute_velocity("24", 8) {
    Ok(v) -> io.println("Projected Velocity Score: " <> int.to_string(v))
    Error(_) -> io.println("Invalid velocity input")
  }
}

/// Demonstrates Gleam's callback-flattening ` + "`use`" + ` expression with Result.
pub fn compute_velocity(raw_base: String, bonus: Int) -> Result(Int, Nil) {
  use base <- result.try(int.parse(raw_base))
  Ok(base + bonus)
}
`
		files["src/task_engine.gleam"] = `//// Pure Gleam Domain Logic — 100% Universal across BEAM and JavaScript!

import gleam/int
import gleam/list

pub type Priority {
  Critical
  High
  Low
}

pub type Task {
  Task(id: Int, title: String, priority: Priority, points: Int)
}

/// Returns a weight multiplier for each Priority variant using exhaustive pattern matching.
pub fn priority_weight(priority: Priority) -> Int {
  case priority {
    Critical -> 3
    High -> 2
    Low -> 1
  }
}

/// Filters tasks matching the requested priority.
pub fn filter_by_priority(tasks: List(Task), target: Priority) -> List(Task) {
  list.filter(tasks, fn(t) { t.priority == target })
}

/// Calculates total weighted story points across a list of tasks.
pub fn weighted_score(tasks: List(Task)) -> Int {
  tasks
  |> list.map(fn(t) { t.points * priority_weight(t.priority) })
  |> int.sum
}

/// Produces a human-readable sprint summary banner.
pub fn summarize_sprint(tasks: List(Task)) -> String {
  let count = list.length(tasks)
  let raw_pts = tasks |> list.map(fn(t) { t.points }) |> int.sum
  let weighted = weighted_score(tasks)
  "Sprint Tasks: "
  <> int.to_string(count)
  <> " | Story Points: "
  <> int.to_string(raw_pts)
  <> " | Weighted Score: "
  <> int.to_string(weighted)
}
`
		files["src/platform.gleam"] = `//// Dual-Target FFI Bridge: Uses Erlang FFI in BEAM Mode and ES Module FFI in JavaScript Mode!

/// Returns "erlang" on BEAM or "javascript" on V8/Node/Deno/Bun.
@external(erlang, "platform_ffi", "target_name")
@external(javascript, "./platform_ffi.mjs", "target_name")
pub fn target_name() -> String

/// Returns live VM / Runtime telemetry from either BEAM or Node.js!
@external(erlang, "platform_ffi", "runtime_info")
@external(javascript, "./platform_ffi.mjs", "runtime_info")
pub fn runtime_info() -> String
`
		files["src/platform_ffi.mjs"] = `// JavaScript Mode ES Module FFI Implementation
export function target_name() {
  return "javascript";
}

export function runtime_info() {
  if (typeof process !== "undefined" && process.versions && process.versions.node) {
    return "Node.js " + process.version + " (V8 " + process.versions.v8 + " on " + process.platform + "/" + process.arch + ")";
  }
  return "JavaScript ES Module Runtime";
}
`
		files["src/platform_ffi.erl"] = `%% BEAM Mode Erlang/OTP FFI Implementation
-module(platform_ffi).
-export([target_name/0, runtime_info/0]).

target_name() ->
    <<"erlang"/utf8>>.

runtime_info() ->
    Rel = erlang:list_to_binary(erlang:system_info(otp_release)),
    <<"BEAM Virtual Machine (Erlang/OTP ", Rel/binary, ")"/utf8>>.
`
		files["src/beam_actors.gleam"] = `//// Conditional BEAM-only Actor Module (@target(erlang))
//// Demonstrates lightweight BEAM processes & typed Subject mailboxes when in BEAM Mode.

@target(erlang)
import gleam/erlang/process
import gleam/int
import gleam/io

@target(erlang)
pub fn run_actor_ping() -> Int {
  let inbox = process.new_subject()
  let _worker = process.start(fn() {
    process.send(inbox, 42)
  }, True)

  case process.receive(inbox, 300) {
    Ok(answer) -> {
      io.println("BEAM Actor replied: " <> int.to_string(answer))
      answer
    }
    Error(_) -> 0
  }
}
`
		files["test/"+pkgName+"_test.gleam"] = fmt.Sprintf(`import gleeunit
import gleeunit/should
import %s
import platform
import task_engine.{Critical, High, Low, Task}

pub fn main() {
  gleeunit.main()
}

pub fn weighted_score_test() {
  let sample = [
    Task(id: 1, title: "A", priority: Critical, points: 5),
    Task(id: 2, title: "B", priority: High, points: 4),
    Task(id: 3, title: "C", priority: Low, points: 2),
  ]
  // 5*3 + 4*2 + 2*1 = 25
  should.equal(task_engine.weighted_score(sample), 25)
}

pub fn compute_velocity_ok_test() {
  let res = %s.compute_velocity("34", 8)
  let val = should.be_ok(res)
  should.equal(val, 42)
}

pub fn compute_velocity_error_test() {
  let res = %s.compute_velocity("not_an_int", 8)
  should.be_error(res)
}

pub fn platform_target_non_empty_test() {
  let t = platform.target_name()
  should.be_true(t == "erlang" || t == "javascript")
}
`, pkgName, pkgName, pkgName)
	}

	for rel, content := range files {
		full := filepath.Join(rootDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			return err
		}
	}
	return ensureSampleRichFiles(rootDir)
}

func ensureSampleRichFiles(rootDir string) error {
	writeIfMissing := func(rel string, data []byte) error {
		full := filepath.Join(rootDir, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			return err
		}
		return os.WriteFile(full, data, 0644)
	}

	sampleCSV := strings.Join([]string{
		"task_id,module,target_mode,latency_ms,throughput_rps,memory_kb,owner,status",
		"101,task_engine,erlang,0.42,148000,640,beam_team,Verified",
		"102,task_engine,javascript,0.38,162500,1120,v8_team,Verified",
		"103,beam_actors,erlang,0.19,295000,480,otp_core,Active",
		"104,platform_ffi,javascript,0.25,210000,890,esm_bridge,Active",
		"105,json_codec,universal,0.61,98400,720,stdlib_wg,Review",
		"106,csv_pipeline,universal,0.54,115200,760,data_tools,Verified",
	}, "\n") + "\n"

	sampleJSON := `{
  "ide": "Gleam Studio IDE",
  "version": "2.1.0",
  "targets": {
    "default": "erlang",
    "supported": [
      "erlang",
      "javascript"
    ],
    "javascript": {
      "runtime": "nodejs",
      "typescriptDeclarations": true
    }
  },
  "fileEditors": {
    "pdf": "embedded-viewer-and-inspector",
    "csv": "rainbow-column-table-and-text",
    "json": "strict-rfc8259-live-validator",
    "exe": "pe-inspector-and-paginated-hex-editor"
  }
}
`

	if err := writeIfMissing("data/sprint_metrics.csv", []byte(sampleCSV)); err != nil {
		return err
	}
	if err := writeIfMissing("config/ide_manifest.json", []byte(sampleJSON)); err != nil {
		return err
	}
	if err := writeIfMissing("docs/gleam_quickref.pdf", BuildQuickRefPDF()); err != nil {
		return err
	}
	return nil
}

// BuildQuickRefPDF generates a valid, self-contained PDF 1.4 quick-reference sheet with exact xref byte offsets.
func BuildQuickRefPDF() []byte {
	streamLines := []string{
		"0.12 0.13 0.15 rg 0 770 595 72 re f",
		"0.00 0.47 0.83 rg 0 767 595 3 re f",
		"BT /F1 18 Tf 1 1 1 rg 42 806 Td (Gleam Studio IDE - Dual-Target Quick Reference) Tj ET",
		"BT /F2 10 Tf 0.78 0.82 0.88 rg 42 784 Td (Native Go Engine  |  BEAM Mode (Erlang/OTP) <-> JavaScript Mode (ESM)) Tj ET",
		"0.12 0.12 0.14 rg",
		"BT /F1 13 Tf 42 734 Td (1. Core Gleam Language Constructs) Tj ET",
		"BT /F2 10 Tf 48 712 Td (pub fn compute(xs: List(Int)) -> Int {) Tj ET",
		"BT /F2 10 Tf 48 696 Td (  xs |> list.filter(fn(x) { x > 0 }) |> list.map(fn(x) { x * 2 }) |> int.sum) Tj ET",
		"BT /F2 10 Tf 48 680 Td (}) Tj ET",
		"BT /F1 13 Tf 42 644 Td (2. Dual-Target FFI (@external)) Tj ET",
		"BT /F2 10 Tf 48 622 Td (@external(erlang, \"platform_ffi\", \"runtime_info\")) Tj ET",
		"BT /F2 10 Tf 48 606 Td (@external(javascript, \"./platform_ffi.mjs\", \"runtime_info\")) Tj ET",
		"BT /F2 10 Tf 48 590 Td (pub fn runtime_info() -> String) Tj ET",
		"BT /F1 13 Tf 42 554 Td (3. Multi-Format File Support in Gleam Studio IDE) Tj ET",
		"BT /F2 10 Tf 48 532 Td (- .gleam / .erl / .mjs : Full AST formatter, type hover, debugger & REPL) Tj ET",
		"BT /F2 10 Tf 48 516 Td (- .pdf                 : Embedded PDF document viewer & structure/Hex view) Tj ET",
		"BT /F2 10 Tf 48 500 Td (- .csv / .tsv          : Color-coded Rainbow CSV spreadsheet & text editor) Tj ET",
		"BT /F2 10 Tf 48 484 Td (- .json                : Real-time RFC 8259 JSON syntax validator & tree) Tj ET",
		"BT /F2 10 Tf 48 468 Td (- .exe / .dll / binary : Zero-freeze PE header inspector & 4KB Hex editor) Tj ET",
	}
	contentStream := strings.Join(streamLines, "\n") + "\n"

	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 6 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(contentStream), contentStream),
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, body := range objs {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objs)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xrefPos)
	return buf.Bytes()
}
