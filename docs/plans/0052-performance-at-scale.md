# Plan: performance at scale

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 5: the former items 7, 9 and 32–34. It takes over the open stages of [plan 0015](0015-scale-10m.md) (S3 incremental checking, S4 the engine at scale) and of [plan 0017](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0017-load-tests.md) (L3–L4 the load tests' kinds and measures); their done stages stay theirs |
| **Status** | Approved by the author on 2026-12-19: D1–D3 as proposed, D4 the other way (the current machine, 100 million events, with compression); not started |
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

Not started.
