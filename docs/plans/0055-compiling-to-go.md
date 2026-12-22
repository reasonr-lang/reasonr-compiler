# Plan: compiling to Go

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 9 (the former item 26; the RFC's former stage 10). A model compiled to Go and linked into the engine, for the models whose commands are bound by the interpreter rather than the store. The criterion: units of work equal to the interpreter's on every test |
| **Status** | Approved by the author on 2026-12-19, the decisions of §6 as proposed. G0 done 2026-12-20 (the interpreter's own time is 2 % of a command's CPU on a store, §7); the author's decision of 2026-12-20 (§6a): build it for the distribution. G1–G3 released in 0.7.11 (2026-12-21); the pilot's staging under load is plan 0057's (T6) |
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

## 6a. The author's decision of 2026-12-20

**Build it** — not for speed (G0 shows a few per cent at most), but for the distribution: a compiled program carries the model's logic as machine code, not as a documented bytecode a disassembler reads (`reasonr build --dump-bytecode`).

**The approach:** the backend specializes the interpreter itself. A generator reads the VM's instruction cases (`vm/exec.go`, by `go/ast`) and writes, for each function of the program, a Go function whose body is those cases for its instructions in order, their operands constants, a jump a `goto` to its label, a branch an `if`. The interpreter stays the one source of the semantics: an instruction's compiled code is its case's code, so the two cannot drift by construction, and the differential runner (G1) checks it on every test. The compiled package lives beside the VM (it needs its registers, its arena and its helpers): `reasonr build --go` writes it into the binary's build by `reasonr-build`, with the program's hash; a tenant whose model's hash differs runs the interpreter.

## 7. Progress

G0 done 2026-12-20, nothing released: the compiler and the engine on their branches `compiled` (after item 8). The machine: 12 cores, 16 GB. A CPU profile's samples are given to the nearest owner from the leaf: the interpreter (the VM, the arena, the values), the engine, the store's driver, HTTP and JSON, the load generator, the garbage collector's workers.

| Where | Measured | The interpreter's own share |
|---|---|---|
| The VM alone, a stub `Env` (`BenchmarkTypical`) | `Account.Transfer` 480 ns, `Account.Details` 141 ns, `Customer.OrderTaxi` 1.37 µs, `Driver.Accept` 763 ns, `Driver.FreeDrivers` (20 rows) 2.14 µs, no allocation | Of that time: dispatch and registers 49 %, the arena, the values and the decimals 22 %, Go's runtime 24 % |
| The pilot under load on PostgreSQL (`reasonrd perf load` of the evening peak, 50 paths/s for a minute: 19,440 calls, p50 2.0 ms, p99 5.1 ms; `Ride.Request` p50 4.3 ms) | The store's driver 40 % of the process's CPU, the engine 6 %, HTTP and JSON 3 %, the collector 9 % | **1.9 %** |
| The other engine kind's processor, state in memory (its `BenchmarkApply`: 0.46 µs a command, 2.2 million commands/s) | Decoding the entries and the engine 21 %, the collector 19 % | **5.6 %** |
| The pilot's 694 tests' `when` steps in memory (`reasonrd test --bench`) | Median 7.4 µs a step | 47 % (the test harness's text and lookups in it) |
| A synthetic model of a million lines (635 tests' steps in memory, 2 GB resident) | Median 2.4 µs a step; the collector 49 % (the program's heap) | 28 % |

**The decision (D3): stop after G0.** A Go backend removes the dispatch and the registers, about half the interpreter's time (compiled code still calls the arena and the decimals), so it saves at most 1 % of the CPU and nothing measurable of the latency on a store (a command's microseconds against its milliseconds), at most 3 % in the other kind's processor, where decoding and the collector cost more; only the tests in memory would gain, up to a fifth. The hand-compiled prototype of three commands was not built: the share of dispatch bounds what any backend can gain, whatever its code. The 10-million-line model was not measured (its build needs 32 GB); the million-line one shows the interpreter's share falling as the program grows, the collector's rising.

What the measurement found instead, outside the VM proper, in the tests (the pilot's median step 7.4 → 4.8 µs, −35 %):

| Cost | Share of the test bench | Fix |
|---|---|---|
| `Program.FuncIndex` scanned every function for a test, a UI expression or a migration on each run | 9 % | An index built on the first lookup |
| The engine's default logger formatted every call's record into `io.Discard` | 6 % | `slog.DiscardHandler` |
| A step's text compared an identifier with every register of the test | 4 % | The register's type compared first |

`reasonrd test` and `reasonrd perf` take `--cpuprofile file` for such measurements. Worth looking at next, if the tests' speed matters: the collector on a big program's heap (49 % at a million lines) and the steps' texts built for every step, not only for a failure.

## 8. G1–G3 (2026-12-20)

Done on the branches `fixes` of the compiler, the engine and reasonr-deploy, nothing released.

| Part | What there is |
|---|---|
| The backend | `reasonr build --go DIR [--test] [--extension e]` writes each program of the module (the base model's and every extension's) as Go files of the VM's package, 2,000 functions a file. A function's body is `exec`'s cases for its instructions in order, read from `vm/exec.go` by `go/ast` (embedded in the binary), the operands typed constants, a case's `break` the end of its own `switch`, a jump a `goto` to the target's label. Tests are not compiled: they resume at their `when` step and stay with the interpreter |
| Equality | A file registers its program by `StrippedHash` (the program without the code of its compiled functions) and `ExecHash` (of `exec.go`): on another VM it is not used. `Model.SetExecution(interpreted \| compiled \| differential)`; differential runs every call from outside on both and compares the results, the identifiers the environment issues and the external systems' answers taped from the interpreter's run |
| Distribution | `-o model.rrm --go DIR` writes the model file stripped: no code for the interpreter, the logic only machine code in the binary built with DIR; the interpreter refuses it, an engine without its code says which binary it needs |
| Linking | `reasonr-build --compiled DIR` (an overlay into the compiler module's VM package, the module cache's too); not into a binary plugin. `tenants.<t>.execution` in `engine.yaml`; a model without linked code falls back to the interpreter with a warning. `reasonrd test --execution compiled\|differential`. reasonr-deploy: `artifact.compiled: <manifest>` builds the engine image anew with the model's compiled program and the stripped file |

Measured on the pilot (12 cores, 16 GB):

| What | Result |
|---|---|
| The code | 4,675 functions of the test programs (base, lonestar): 36 MB of Go in 4 files, generated in 1 s; `reasonr-build` of the pilot's engine with them 27 s, peak RSS 3.9 GB |
| Equality (`reasonrd test --execution differential`) | 702 + 706 tests equal on both. The check of the check: a case changed in the generated code (`hasErrors` always true) fails 597 of lonestar's 706 |
| The VM's own tests | Every test of `internal/runtime/vm` on both (`TestCompiledCode`), with no allocation in compiled code |
| Speed, the evening peak in memory (`reasonrd perf load --rate 200/s`, 20 s, twice each, alternately) | p50 228 µs both, p99 2.83–2.86 ms compiled against 2.82–2.93 ms interpreted, no errors; the CPU profile shows the compiled functions in place of `exec` |
| The stripped file | 2.37 MB against 2.45 MB: the schema, the interface and the texts stay (the API needs them); the code goes |

Left of G3: the pilot's staging running the compiled image under load (it needs the released modules: the image's build takes them from the proxy).
