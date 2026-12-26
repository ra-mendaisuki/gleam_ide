// JavaScript Mode ES Module FFI Implementation
export function target_name() {
  return "javascript";
}

export function runtime_info() {
  if (typeof process !== "undefined" && process.versions && process.versions.node) {
    return "Node.js " + process.version + " (V8 " + process.versions.v8 + " on " + process.platform + "/" + process.arch + ")";
  }
  return "JavaScript ES Module Runtime";
}
