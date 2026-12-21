# Plan: performance at scale

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 5: the former items 7, 9 and 32–34. It takes over the open stages of [plan 0015](0015-scale-10m.md) (S3 incremental checking, S4 the engine at scale) and of [plan 0017](https://github.com/reasonr-lang/reasonr-engine/blob/main/docs/plans/0017-load-tests.md) (L3–L4 the load tests' kinds and measures); their done stages stay theirs |
| **Status** | Approved by the author on 2026-12-19: D1–D3 as proposed, D4 the other way (the current machine, 100 million events, with compression). Released in 0.7.11 (2026-12-21) but incremental checking by context (P3), the distributed measurements and the CI's own speed, which moved to the roadmap's §3 |
| **Repositories** | `reasonr-compiler` (incremental checking, the built program's format, the LSP's budgets), `reasonr-engine` (starting from a program, the scale measurement, tenants' memory, the load tests), `reasonr-stateless`, the adapters (their benchmarks; `reasonr-clickhouse` its columns' compression), `reasonr-deploy` (the CI example), the pilot |

---

## 1. What is left

| From | What is left | Measured now | Budget |
|---|---|---|---|
| 0015 S3 | **Incremental checking**: a repeated `reasonr check` after editing one file of a 10-million-line model | 19.9 s | 3 s; the LSP's diagnostics after an edit ≤ 500 ms |
| 0015 S4 | **The engine started from a built program**: `reasonr build -o` writes the bytecode, the schema and the UI program; `reasonrd --program file` reads them | `reasonrd --model` compiles a 10-million-line model in about 45 s | a start ≤ 10 s |
| 0015 S4 | **A direct engine measurement at 10 million lines** apart from the compiler's: loading, memory, a test run | estimated from 1 million | measured |
| 0015 S4 | **Memory with hundreds of tenants**: whether the stores hold a copy of the schema per tenant | not measured | memory independent of the tenants' count but for their data |
| 0017 L3 | **The load kinds**: `stress` (steps until a failure, the report names what broke first), `spike`, `soak` (the `then` checks in every 10-minute window), `scalability` (capacity over several configurations or replicas) | `load` only | each kind on the pilot |
| 0017 L3 | **The measures**: `lag.projections`, `lag.timers`, `lag.requests`, `cpu`, `memory`, `dbWait` from the engine's metrics (plan 0048); `recovery` after the load drops; the delivery latency to the integration service and to Kafka | latency and throughput | in `stats` |
| 0017 L4 | **Fakes with delays** (`integrations: {Matching: {type: fake, delay: 50ms..200ms}}`), **distributed load** on the test workers (plan 0018), **microbenchmarks** `reasonrd test --bench` (the `when` step of each test in memory, ns/op and allocs/op against `--baseline`), **a CI example** (smoke on each change, load nightly against a base report) | — | on the pilot |
| 0047 | **100 million events in ClickHouse, compressed**: a page of a year by day, class and zone, on the current development machine (12 cores, 16 GB) | 0.87–1.18 s with the default compression (LZ4), 3.8 GB read | under 1 s, with the disk and the bytes read smaller |

## 2. Incremental checking

A cache of the check's results per bounded context, keyed by the hash of its files and the hash of its interface (public commands and queries, events, types, identifiers). An edit that keeps the interface rechecks only its context's bodies; an interface change also rechecks the contexts, tests and apps that see it. The cross-context analyzers (sensitive data, the call graph, the reaction analysis) work from stored per-context summaries. It needs sema to check some files' bodies against the declarations of the whole model and to produce results by file that can be cached; the cache lives in `.reasonr/cache` and in the LSP's memory.

## 3. Starting from a program

`reasonr build -o model.rrp` writes one file: the bytecode, the schema, the UI program, the API contract, the hashes. `reasonrd --program model.rrp` (and `program:` in `engine.yaml`) starts without the compiler's front end; the artifact of plan 0042 carries it instead of the sources. A program refuses to start on an engine whose bytecode version differs.

## 4. Compression in ClickHouse

Today the wide table's columns take ClickHouse's default codec (LZ4); only the enums are `LowCardinality`. The adapter gives each column a codec by its kind:
- the time `at`, `position` and sequences: `Delta` then `ZSTD`, since they grow within a part's order;
- integers and money: `T64` then `ZSTD`;
- floats: `Gorilla`;
- identifiers and strings: `ZSTD`;
- enums stay `LowCardinality`.

The level is set by the store's `compression` key in `engine.yaml` (`lz4` or `zstd(1..9)`), and a release's columns take the current setting. An existing table changes only by `ALTER ... MODIFY COLUMN ... CODEC`, applied as its parts merge.

On the current machine with 100 million `RideLine` events, plan 0047's load measures LZ4, `ZSTD(1)`, `ZSTD(3)` and the codecs by kind. For each it records:
- the size on disk and the ratio;
- the bytes read by the year's page;
- the page's time for a month and for a year;
- the bulk insert's rate and a rebuild's time.

The default becomes the variant that keeps the year's page under 1 s and the insert no slower than a tenth with the smallest disk; LZ4 stays if none does.

## 5. Stages

| Stage | Content | Done when |
|---|---|---|
| **P1** | Starting from a built program; the artifacts carry it | `reasonrd --program` starts the 10-million-line model ≤ 10 s; the pilot's images carry the program |
| **P2** | The engine measured at 10 million lines; tenants' memory; the copies removed | The measurement in the plan; memory flat over 500 pilot tenants but for their data |
| **P3** | Incremental checking and the LSP's budgets | A repeated check after a body's edit ≤ 3 s at 10 million lines; diagnostics ≤ 500 ms |
| **P4** | The load kinds, the measures, fakes with delays | `stress`, `spike`, `soak` and `scalability` on the pilot, the report naming what broke first |
| **P5** | Distributed load, microbenchmarks, the CI example | The pilot's nightly load against its base report; `--bench` on its tests |
| **P6** | Compression in ClickHouse: the codecs by kind, the `compression` key, the measurement of §4 on the current machine with 100 million events | The table of §4 in the plan; the year's page under 1 s with the chosen default; the disk smaller than with LZ4, or LZ4 kept with the numbers that show why |

## 6. The pilot

Its images carry a built program; its nightly CI runs a load against a base report and its microbenchmarks; it runs a stress test that names its first bottleneck; its reports are measured over 100 million events, compressed.

## 7. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | The unit of incremental checking | **The bounded context**, by its interface's hash | The file: cross-file dependencies inside a context are dense |
| D2 | The built program | **One file `.rrp`, versioned by the bytecode's version** | Keep compiling at start: 45 s at 10 million lines |
| D3 | Ratios in load checks | **Allow multiplying a duration by a fraction** (`stats.p95 <= baseline.p95 * 1.1`) | Integers only (`stats.p95 * 10 <= baseline.p95 * 11`) |
| D4 | The analytics' measurement | **On the current development machine, 100 million events, with compression** (the author, instead of a billion on a rented server); repeated by each release that touches the analytics | A billion events on a rented server: a machine's cost for a target the laptop's pace already shows |

## 8. Risks

| Risk | Answer |
|---|---|
| The cache gives a stale result | Keyed by the hashes of the files and the interfaces and the compiler's version; `reasonr check --no-cache` in CI |
| A program built by one compiler on another engine | The bytecode version in the file; a refusal names both |
| Stronger compression slows the queries (ZSTD decompresses slower than LZ4) | Measured per variant (§4); the default only if the year's page stays under 1 s |

## 9. Progress

Done 2026-12-20 on branches `performance` of the repositories, nothing released yet, but incremental checking (P3). The machine: 12 cores, 16 GB.

| Stage | Done | Measured |
|---|---|---|
| P1 | The built program was already there (`reasonr build -o`, `reasonrd --model file`); its build made once and in parts (it built the model twice, both held at once: now each declaration's bodies go once lowered, the sources before the bytecode, the program after the file's header without a copy; a soft memory limit at 60 % of the machine's) | 10 million lines: `build -o` 53 s with a peak of 7.0 GB resident on the 16 GB machine, a program of 980 MB; `reasonrd --model` ready in 8 s with 4.0 GB resident. 3 million: the build 24 s → 7 s |
| P2 | The engine measured; tenants' memory | 500 pilot tenants: 55 MB idle as one tenant's; 500 writes spread over the 500 tenants 126.7 MB, in one tenant 125.7 MB — about 2 KB a tenant: no copies to remove. `reasonr check` at 10 million lines 17.3 s and 6.7 GB (was 20.5 s and 8.5 GB) |
| P3 | Partly: the bodies and the analyzers are checked in parallel — a fork of the checker per chunk of bodies, joined in their order (`sema/parallel.go`); the analyzers each after those it requires, the personal data pass by chunks. The output is the sequential check's (a test compares them, under `-race`, on the examples, a generated model and any `REASONR_TEST_MODEL`). Not done: the cache by bounded context. Before: resolving a type name scanned every declaration for natives | 3 million lines: names and types 24.3 s → 1.9 s; a repeated check 3.3 s → 2.0 s (bodies 0.86 s → 0.70 s, of which the join 0.42 s; the analyzers 1.1 s → 0.42 s); 1 million: 0.89 s → 0.51 s. 10 million: about 7 s by the 3 million's growth — over the 3 s budget: the declaration phases (0.5 s at 3 million), the join of the bodies' maps and the lint's walks over them are what the cache by bounded context removes |
| P4 | `reasonrd perf stress` (steps ×1.5 until something breaks, naming it), `spike` (the recovery after it), `soak` (the checks in every window), `scalability` (the capacity of each configuration); `stats.cpu`, `stats.memory`, `stats.recovery` of a server in process; fakes with delays (`integrations: {S: {type: fake, delay: 50ms..200ms}}`); a duration times a fraction (D3) | The pilot's "nearest units": held 228 paths a second, broke first at 342 on `stats.of(Unit.Candidates).p95 < 100ms`; a tenfold spike recovered in 5 s; four soak windows held |
| P5 | `reasonrd test --bench` (the `when` step of each test in memory, ns/op and allocs/op, `--baseline`); the CI example (`ci/perf.sh`, the `reasonr-perf` job: smoke and benchmarks on each change, load and stress nightly against the last nightly reports) | The pilot's owners' tests: 3.8–10.5 µs and 46–151 allocations a step |
| P6 | `compression: lz4 \| zstd(1..9)` on the ClickHouse store; at zstd a codec by kind (T64, Gorilla, Delta, ZSTD) | 100 million events of 20 bases: LZ4 3.61 GB and a year's page 1.03 s; ZSTD(1) 3.71 GB, 1.12 s; the codecs by kind 3.86 GB, 1.08 s; with random bases LZ4 5.15 GB and 0.84 s, ZSTD(3) 5.15 GB and 1.04 s. A row's unique id is most of it, so ZSTD saves nothing and reads 6–10 % slower: **LZ4 stays the default**; the inserts are faster with ZSTD (3.5 against 2.7 million rows a second) |

Deviations: incremental checking (P3) and the LSP's budgets are not done — a rework of sema for a cache by bounded context; the direct measurement at 10 million lines is the check's, the engine's start is extrapolated from 1 and 3 million (the 10-million-line program cannot be built on 16 GB); the pilot's images do not carry a program yet; the measures `lag.projections`, `lag.timers`, `lag.requests` and `dbWait` and the distributed load on the test workers are not done; the CI job has not run (no CI here); an existing ClickHouse table keeps its columns' codecs.
