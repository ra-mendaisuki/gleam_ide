//// Conditional BEAM-only Actor Module (@target(erlang))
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
