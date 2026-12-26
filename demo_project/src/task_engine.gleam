//// Pure Gleam Domain Logic — 100% Universal across BEAM and JavaScript!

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
