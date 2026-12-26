//// Cross-Platform Gleam Application (Runs in BOTH BEAM Mode & JavaScript Mode!)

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

/// Demonstrates Gleam's callback-flattening `use` expression with Result.
pub fn compute_velocity(raw_base: String, bonus: Int) -> Result(Int, Nil) {
  use base <- result.try(int.parse(raw_base))
  Ok(base + bonus)
}
