//// Dual-Target FFI Bridge: Uses Erlang FFI in BEAM Mode and ES Module FFI in JavaScript Mode!

/// Returns "erlang" on BEAM or "javascript" on V8/Node/Deno/Bun.
@external(erlang, "platform_ffi", "target_name")
@external(javascript, "./platform_ffi.mjs", "target_name")
pub fn target_name() -> String

/// Returns live VM / Runtime telemetry from either BEAM or Node.js!
@external(erlang, "platform_ffi", "runtime_info")
@external(javascript, "./platform_ffi.mjs", "runtime_info")
pub fn runtime_info() -> String
