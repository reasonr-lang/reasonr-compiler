# Plan: finishing the language and the runtime

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 2. Plans 0026–0032, approved together on 2026-11-29 for the pilot, were done as far as the pilot needed; their progress files list what was left. This plan finishes it, and the coverage of code (former item 46) with it |
| **Status** | Approved by the author on 2026-12-19, the decisions of §5 as proposed. Built 2026-12-19–20, released in 0.7.11 (2026-12-21) |
| **Repositories** | `reasonr-compiler`, `reasonr-engine`, `reasonr-postgres`, `reasonr-mongodb`, `reasonr-kafka`, `reasonr-stateless`, `reasonr-docs` |

---

## 1. What is left

The progress files were written on 2026-11-30 and 2026-12-01; some of their gaps were closed since (signed links that expire, the file inputs, the files on S3, W1240 and E1241). Stage T0 checks each line below against the code before any is built.

| From | What is left | Why it matters |
|---|---|---|
| [0026](0026-reading-progress.md) reading | **Multi-key text indexes** (deviation 9): one index over several text fields | A search over a name and a phone at once, today two queries |
| [0030](0030-extensibility-progress.md) extensibility | **The memory store's hash plan** the configuration of plan 0026 names | `plans: {using: hash}` means nothing on memory; a test does not see the plan |
| [0027](0027-streams-progress.md) streams | **The Kafka change feed** for live queries across instances without a shared hub; **row diffs** of a live page instead of rereading it; **a rate per tenant** for fan-out; **a gateway process** (`reasonrd gateway`) serving live queries and WebSockets apart from the processes that run commands | Live screens at scale: thousands of watchers reread whole pages today |
| [0028](0028-history-time-files-progress.md) history and files | **A history entry's caller** (`by`) and its **text**; **`@file(kind, max:)` limits** on a file field; **a file removed with its last reference**; **personal files encrypted with the subject's key** and forgotten with it | An audit trail without the actor passed by hand; uploads without a size limit; a forgotten subject's documents still readable |
| [0029](0029-access-progress.md) access | **The conformance of scoped searches** on PostgreSQL and MongoDB; **`.as(e1, role: r)`** in tests (an actor with an extra role) | Scopes are checked only on memory; a test of a configurable role is awkward |
| [0032](0032-counters-progress.md) counters | **Increments in PostgreSQL and MongoDB** (a blind write as `update … set n = n + $1` without a version check); **sharded hot rows**; **W1280** (a counter that reads its value is no longer blind) | The counters are conflict-free only on memory and the other engine kind |
| former item 46 | **The coverage of code**: `reasonrd test --coverage branches` — every arm of `if` and `match`, every loop entered and skipped, every short circuit of `&&` and `||`, counted by the VM on the memory driver, listed by file and line | `ui`, `transitions` and `model` cover what is reachable, not what ran |

The platform UI's remaining parts (plan 0033) are [plan 0053](0053-apps.md)'s.

## 2. Design notes

- **Multi-key text index:** `index search(text(name), text(phone))` builds one words column of both on PostgreSQL (`tsvector` over the concatenation), one text index on MongoDB, one inverted index on memory; the planner's E1230/E1241 rules extend to the list.
- **Gateway:** a role of the stateless kind (`--roles gateway`) that holds WebSockets and live queries, reading the change feed and running queries against a replica of the main store or the main store itself; commands are forwarded to the `api` role. The other engine kind has gateways already; the role follows their contract.
- **Row diffs:** a live page's result is diffed by row id against the last one sent; the runtimes patch their table; a page whose sort moved a row resends its order.
- **History's caller:** the unit of work's caller (actor, role, the system, a timer, a fake) is stored with its events in the event store and the history; `HistoryEntry.By`. `text` is the event's `@title` rendered with its fields, as notifications are.
- **Files:** `@file(kind: image|pdf|any, max: 10MB)` checked by the upload endpoint and the command; a file's references counted by the stores' rows (a projection's too), removed by the sweeper when the count reaches zero and the grace period passes; a file of a sensitive field sealed with its subject's key in the file store, so `forget` removes it.
- **Increments on PostgreSQL:** the store reports `Capabilities.Increments`; a blind write's rows are applied with `set field = field + $n` per counted field and no version predicate; MongoDB with `$inc`. Sharded hot rows: a counter declared `@sharded(8)` spreads its increments over N rows summed on read.
- **Branch coverage:** the compiler emits a branch table (file, line, arm) with the bytecode; the VM marks an arm when it takes it; the memory driver merges the marks across tests; the report lists the arms never taken. The affected-tests analysis (plan 0014) reuses the table.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **T0** | The audit: each line of §1 checked against the code, the progress files corrected | The list of what is really left, in this plan's progress |
| **T1** | Reading: multi-key text indexes; the memory hash plan | A pilot search over a rider's name and phone in one index on memory, PostgreSQL and MongoDB |
| **T2** | History and files: the caller and the text of a history entry; file limits, reference counting, sealed personal files | The pilot's ride history names who did each step; a driver's licence photo forgotten with the driver |
| **T3** | Access and counters: scoped searches' conformance on PostgreSQL and MongoDB; `.as(e1, role:)`; increments on PostgreSQL and MongoDB; W1280; sharded rows | The pilot's dispatchers' scoped searches pass on PostgreSQL; the pilot's day counters without conflicts on PostgreSQL under load |
| **T4** | Streams at scale: the Kafka change feed, row diffs, the fan-out rate per tenant, the gateway role | The pilot's dispatch board live for 1,000 watchers with row diffs, its gateway apart |
| **T5** | The coverage of code | `--coverage branches` on the pilot, its untaken arms listed and the important ones tested |

## 4. Risks

| Risk | Answer |
|---|---|
| A blind write on PostgreSQL loses the version check a later command relies on | The compiler marks a command blind only when it reads nothing (W1280 warns otherwise); the conformance suite runs concurrent increments and a read |
| The gateway reads a stale replica | It waits for `after` as queries do; a live query's first result is read from the main store |
| Branch coverage slows the VM | Counted only with `--coverage branches`; a per-arm bit, no allocation |

## 5. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | The gateway | **A role of the stateless kind** (`--roles gateway`), deployed apart by `reasonr-deploy` | A separate binary: another artifact to release |
| D2 | Increments on PostgreSQL | **Yes, `set n = n + $1` for blind writes** | Keep conflicts and retries: the pilot's hot counters conflict under load |
| D3 | Sharded hot rows | **Declared on the counter (`@sharded(n)`)** | Configuration only (`engine.yaml`): the model's author would not see the read's cost |
| D4 | A history entry's caller | **Stored with every unit of work**, shown in the history | Passed by the model as an event field: every model repeats it |
| D5 | Files of sensitive fields | **Sealed with the subject's key** | Left in the clear in the file store: `forget` incomplete |
| D6 | Branch coverage | **On the memory driver only** | Every driver: the counts of the API driver come from another process |

## 6. Progress

All stages done (2026-12-20), on branches `language-tails` of the repositories; nothing released yet.

| Stage | Done | Where |
|---|---|---|
| T0 | Every line of §1 was still missing | — |
| T1 | Multi-key `@text` (one words column per index, E1242); the memory store's hash plan (`plans: {using: hash}`) | compiler, engine; the pilot's `Drivers.Vehicle` lookup by plate and name |
| T2 | A history entry's `by` (actor, roles, timer, migration); `@file(kind:, max:)` (size literal `10MB`, E1243) checked by the upload endpoint (`?for=`), a command's arguments, an event's parameters and the state its apply makes (`invalidArgument(path, "limits")`); a census every 6 hours releases the files no row references, swept a day later; a sensitive field's file sealed with its subject's key before the commit, none after `forget` | compiler, engine, web, mobile, PostgreSQL, MongoDB; the pilot's documents' photos, `forgetDriver` |
| T3 | Scoped searches' conformance on PostgreSQL and MongoDB (the engine's scope, grant and ACL-role models); `.as(e1, role: r)`; increments on PostgreSQL (`insert … on conflict do update`) and MongoDB (in the transaction, retried on a write conflict); W1280 (a counter that reads only itself); `@sharded(n)` (E1281: only blind writes add to it) as rows of `<Type>.shards` summed on read | compiler, engine, PostgreSQL, MongoDB, dist; the pilot's `Reporting.DayCount` |
| T4 | The notification hub over Kafka (`notifications.hub: {type: kafka}`); row diffs of live queries (`?diffs=rows`, `api.live` in the web client); `fanout.rate` per tenant; the `gateway` role (`gateway.api` or `REASONR_GATEWAY_API`), deployed apart by reasonr-deploy | engine, kafka, web, deploy, dist |
| T5 | `reasonrd test --coverage branches` (memory driver): every conditional jump's two arms, an untaken one named by the line it goes on to | compiler, engine; the pilot: 2,497 of 3,304 arms taken, the withdrawal's missing arms tested |

Deviations: the web runtime's live screens still reread their data on a change signal — the row-diff stream is in the client (`api.live`) for a screen to take up; the pilot's dispatch board has not run behind a deployed gateway (no cluster); W1280 warns only when a command reads nothing but the counter it adds to (a balance check is the author's intent). Found on the way: two processes starting at once on a new PostgreSQL schema raced on its system tables (fixed); on PostgreSQL the api test driver gets `notReady` from analytics under twelve tests at once.
