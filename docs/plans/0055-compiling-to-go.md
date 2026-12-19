# Plan: compiling to Go

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 9 (the former item 26; the RFC's former stage 10). A model compiled to Go and linked into the engine, for the models whose commands are bound by the interpreter rather than the store. The criterion: units of work equal to the interpreter's on every test |
| **Status** | Approved by the author on 2026-12-19, the decisions of §6 as proposed; not started. Stage G0 may show that it is not worth building yet |
| **Repositories** | `reasonr-compiler` (the Go backend, the differential runner), `reasonr-engine` (loading a compiled program as a plugin), `reasonr-build` (linking it), the other engine kind (its processor runs the same interface), the pilot |

---

## 1. What there is, and what is missing

**There is:** the compiler lowers a model to IR and bytecode; the VM runs it behind the narrow `reasonr.Interpreter` interface, over an arena shared with the engine, with zero allocations per command (plan 0002); the engines treat the interpreter as a black box producing units of work; plugins are linked by a manifest or loaded as `.so` (plans 0022, 0024).

**Missing:**
1. **A measurement** of how much of a command's time the VM takes, on the pilot and on the 10-million-line model, with the stores' and the network's share beside it. Without it the gain is unknown.
2. **A Go backend:** the IR translated to Go code that implements the same interface over the same arena and values.
3. **Proof of equality:** every test run on both, their units of work compared byte for byte.

## 2. Design

- `reasonr build --go -o ./compiled` writes a Go package per model (the base and each extension) implementing `reasonr.Interpreter`: a function per command, query, reaction and event handler, the expression trees inlined, the arena's operations called directly; the schema and the UI program as constants. It is linked into `reasonrd` by `reasonr-build` (manifest) or built as a binary plugin for one `reasonrd` (plan 0024).
- **The interpreter stays the reference** and the default: development, tests, tenants' extensions changed at run time and updates without a restart (plan 0046's program change in place) keep it; a compiled program is chosen per tenant by configuration (`tenants.<t>.program: compiled`) and falls back to the interpreter when its hash is not the model's.
- **Differential testing:** `reasonrd test --driver memory --differential` runs each command on both and compares the units of work, the errors and the notifications; the fuzzer of plan 0002 feeds both.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **G0** | The measurement: the VM's share of a command on the pilot under load and on the 10-million-line model; a prototype of three commands compiled by hand | A decision with numbers: go on if the VM is a significant share of a command's time somewhere that matters |
| **G1** | The backend for expressions, commands, events and queries; the differential runner | The pilot's base model compiled, every test equal on both |
| **G2** | Extensions, reactions, `prepare`, timers, fan-out, machines, rollups | The pilot's tenants' extensions compiled, every test equal |
| **G3** | Linking: manifest and binary plugin; the program chosen per tenant; the fallback | The pilot running a compiled program in staging under load, its p99 compared with the interpreter's |

## 4. The pilot

Its model compiled and run in staging, every test equal on both, its latency and CPU compared under the same load.

## 5. Risks

| Risk | Answer |
|---|---|
| Two implementations drift | The interpreter is the reference; differential tests and the fuzzer on every change of the compiler |
| The gain is small (commands bound by the store) | G0 measures first; the plan stops there if so |
| A compiled program cannot change in place | It is chosen per tenant; a tenant that needs in-place changes keeps the interpreter |

## 6. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | Go source or a JIT | **Generated Go source, linked** | A JIT in the VM: complex, platform-specific |
| D2 | The interpreter | **Stays the reference and the default** | Replaced: loses in-place changes and extensions at run time |
| D3 | Starting | **Only after G0's measurement shows the gain** | Build at once |

## 7. Progress

Not started.
