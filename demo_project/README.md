# gleam_showcase (Sample Workspace)

Welcome to **Gleam Studio IDE** — High-Performance Dual-Target Gleam Development Environment!

## 1. Switching Targets (JavaScript Mode ⇄ BEAM Mode)
Use the **Target Switcher** in the top toolbar (`⚡ BEAM Mode` vs `🟨 JavaScript Mode`, or press `Alt+T`):
- **BEAM Mode (`erlang`)**: Compiles to Erlang/OTP `.erl`, inspects lightweight BEAM processes (`<0.80.0>`) & mailboxes, and executes BEAM actor concurrency.
- **JavaScript Mode (`javascript`)**: Compiles to modern ES Modules `.mjs` + TypeScript `.d.ts` declarations and runs natively on **Node.js**.

## 2. Included Multi-Format Sample Files
Click any of the sample files in the Explorer sidebar to try the built-in viewers & editors:
- `src/gleam_showcase.gleam` / `src/task_engine.gleam` / `src/platform.gleam` — Dual-target Gleam modules & FFI
- `docs/gleam_quickref.pdf` — Embedded PDF Quick Reference sheet
- `data/sprint_metrics.csv` — Color-coded Rainbow CSV spreadsheet & text editor sample
- `config/ide_manifest.json` — Real-time RFC 8259 JSON syntax validator & tree view sample
