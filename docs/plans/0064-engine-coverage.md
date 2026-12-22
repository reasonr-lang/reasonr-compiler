# Plan 0064. The engine at 80 %

| | |
|---|---|
| **Basis** | Plan 0061 (§2.3: 80 % per repository, unit and integration merged; C4: `prepare` stops below it). The author (2026-12-22): the engine must reach 80 %, not a `Coverage:` reason; no release until it does |
| **Status** | Draft for the author's approval |
| **Measured** | 2026-12-22, `go test -coverpkg=./... ./...` of the engine (what its CI counts since that day): 32,602 statements, 19,893 covered — **61.0 %**. 80 % is 26,082: **6,189 more** |

## 1. Where the statements are

| Package | Uncovered | Of | Covered | Why |
|---|---|---|---|---|
| `internal/rows` | 2,065 | 2,415 | 14.5 % | The layer over a byte-level row store: its tests are the SQL stores' (reasonr-postgres runs it), the engine's own run on the memory store, which is not a row store |
| `internal/server` | 1,938 | 3,155 | 38.6 % | `reasonrd`'s commands: `telemetry`, `analytics`, `operator`, `sensitive`, `debug` none (0 %), `backup`, `perf`, `server.go`'s flags a third |
| `internal/host` | 1,130 | 2,985 | 62.1 % | The layouts tests do not build: a bounded context's own store (`contextmain.go` 37 %), tenants' own stores (`mainstores.go` 35 %), the bus between contexts (`aclbus.go` 5 %) |
| `port/porttest` | 1,109 | 1,152 | 3.7 % | The stores' conformance kit: run by the stores' repositories, never here |
| `internal/adapters/memory` | 958 | 2,926 | 67.3 % | The memory store's paths no suite takes |
| `internal/conformance` | 560 | 1,948 | 71.3 % | Its suites for the ports the memory store has not |
| `internal/testrun` (+ `manual`) | 747 | 2,399 | 69 % | The drivers' paths of the UI and the lessons |
| `internal/storekit` | 510 | 1,177 | 56.7 % | The stores' shared codec and crypto helpers, mostly used by the SQL stores |
| HTTP adapters (`httpapi`, `appapi`, `session`, `streamout`) | 926 | 4,084 | 77 % | Errors and rare routes |
| `files`, `builtin`, `codecs`, `testapi` | 1,007 | 2,256 | 55 % | Files on S3 (only the memory store tested), the built-ins' configuration errors |
| the rest | ~1,800 | | | spread thin |

The rows layer and the conformance kit are the engine's code exercised only elsewhere; the commands of `reasonrd` are the engine's code exercised only by hand.

## 2. Decisions

| # | Question | Proposed |
|---|---|---|
| D1 | How the rows layer is tested here | **A row store in memory in the engine** (`internal/adapters/memrows`): a reference implementation of the byte-level ports (`RowStore`, `Schemas`, `TimerStore`, `Outbox`, `Requests`, `EventLog`, `KeyStore`, `AsyncProjections`) on maps, run by `porttest.RunStore` and by the engine's conformance suites through the rows layer. It is also the example an adapter's author reads first. Alternative: count the stores' runs in the engine's number (a cross-repository profile) — the number would not be the repository's own |
| D2 | The commands | **In-process tests of each command** on a memory engine (they take `args`, `stdout`, `stderr` already); a command a test cannot reach without a service (a backup to S3) uses the memory blob store |
| D3 | What is removed instead of tested | Code no test can reach and nobody needs goes (`deadcode` lists it, plan 0061 C4); never a test that only calls a function to count it — each checks what the code is for |
| D4 | The gate on the way | The CI's number per pull request on the changed lines (90 %, plan 0061 D2) from the first stage on |

## 3. Stages

| Stage | What | Gain (statements) | Done when |
|---|---|---|---|
| **E1. A row store in memory** | `memrows` with every byte-level port; `porttest.RunStore` on it; the conformance suites through `rows` on it as a second layout beside the memory store | ≈ 2,700 (rows to ~85 %, porttest to ~90 %) | 69 % |
| **E2. The commands** | Tests of `telemetry`, `analytics`, `operator`, `sensitive`, `debug`, `backup`, `perf`, `features`, `tools` and `serve`'s flags | ≈ 1,300 | 73 % |
| **E3. The layouts** | Host tests of a context's own store, tenants' own stores and the bus between contexts' processes (on memory and `memrows`) | ≈ 700 | 75 % |
| **E4. The adapters' rare paths** | The HTTP API's errors and routes, the session's, files on a fake S3, the built-ins' configuration errors, the memory store's unused paths | ≈ 1,100 | 78.5 % |
| **E5. The rest, and what goes** | `storekit`, `testrun`, `codecs`, `testapi`; `deadcode` over what is still unreached, each removed or kept with its reason | ≈ 500 | **80 %+** |

Each stage measured as the CI measures; a stage that falls short says where, and the next takes it.

## 4. The other repositories

Measured here the same day, without the services their CI starts (so a floor): the stateless kind 47.2 % (159 statements: +52), delivery 65.4 % (2,072: +301), authentication's Go 9.7 % (596: +418, its CLI's realm and its checks against Keycloak), Vault's adapter 73.5 % without Vault (its CI runs one). The compiler is at 80.3 %, the stores at 81–88 % with their services (plan 0061, C2). The web reports its tests' number only (Vitest's coverage tool is not installed: `@vitest/coverage-v8` goes in with E1), the phone's Jest coverage comes with its CI. Each gets a stage of its own after E1 when its CI's first number on `main` says where it stands:

| Stage | What | Gain |
|---|---|---|
| **R1. The stateless kind, delivery, authentication** | The kind's configuration paths; delivery's render and secrets commands against each environment of its testdata; authentication's realm command and its checks on a fake Keycloak | +52, +301, +418 |
| **R2. The web and the phone** | Vitest's coverage on, the runtime's and the catalog's untested props; Jest's numbers read | to 80 % each |

## 5. Risks

| Risk | What then |
|---|---|
| `memrows` differs from the SQL stores where the rows layer relies on SQL | `porttest` is the contract: what the SQL stores pass, `memrows` passes; a difference is a gap in `porttest`, fixed there |
| Tests of commands are slow (each starts an engine) | One engine per test file, the commands run against it |
| The number moves as code is added | The changed-lines gate (D4) keeps new code at 90 % |
