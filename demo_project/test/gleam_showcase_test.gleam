import gleeunit
import gleeunit/should
import gleam_showcase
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
  let res = gleam_showcase.compute_velocity("34", 8)
  let val = should.be_ok(res)
  should.equal(val, 42)
}

pub fn compute_velocity_error_test() {
  let res = gleam_showcase.compute_velocity("not_an_int", 8)
  should.be_error(res)
}

pub fn platform_target_non_empty_test() {
  let t = platform.target_name()
  should.be_true(t == "erlang" || t == "javascript")
}
