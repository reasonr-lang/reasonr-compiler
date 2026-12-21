# Plan: debugging and developer tools

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 4 (the former debugging tools, item 27; their monitoring and logging went to [plan 0048](0048-observability.md)). "Why did this happen?" answered from what the engine keeps, without production keys; the operator's and the developer's tools around it |
| **Status** | Approved by the author on 2026-12-19, the decisions of §9 as proposed. Dead code (§6), the model's map for agents and tests as readable scenarios (§5) added on the author's request the same day, their decisions D6–D12 taken. Released in 0.7.11 (2026-12-21); its tails — the map measured with agents, the usage of values and screens, the scenarios in the manual driver and the editor — are plan 0057's |
| **Repositories** | `reasonr-compiler` (the VM's replay and stepping, the usage bits and their names, the debug adapter, the LSP, the VS Code extension), `reasonr-engine` (the call journal, `reasonrd replay`, the operator's commands, the usage table and its report), `reasonr-web`, `reasonr-mobile` (the screens and places reached), `reasonr-postgres`, `reasonr-deploy` (the journal's archive on S3), the other engine kind's private repository (its journal and snapshots, by its own plan), the pilot, `reasonr-docs` (the guide, and the evaluations measuring the map) |

---

## 1. What there is, and what is missing

**There is:** every event in the event store with its unit of work's position and time; an entity's history by API; commands logged; `prepare`'s values journaled in the unit of work; the program identified by its hash (plan 0042 builds the artifacts by hash); the LSP (diagnostics, hover, formatting, `explain`) and the VS Code extension; the other engine kind's journal of commands and its snapshots.

**Missing:**
1. **The flow of a past command:** which command made an event, with which arguments, on which state, by which version of the program — and replaying it to see why.
2. **The operator's tools:** correcting an entity, a custom query, a command or a query sent as someone — today only through a model's own commands.
3. **The developer's tools:** tests run and debugged from the editor, the LSP's knowledge reachable by agents, a debugger that steps through the model.
4. **Dead code:** nothing says which commands, rules, screens or branches production never runs.
5. **Tests a person can read:** a test is readable only in the language; nothing turns it into a scenario to review and approve.

## 2. The call journal (stateless)

Each unit of work keeps, beside its events, its **call**: the command or the timer, its arguments, the caller, the idempotency key, the time and the scenario offset, the values `prepare` and the external queries read, the program's hash. Sensitive values stay sealed as in the events. It is written by the effect stream to the event store (`ev_calls`), archived to S3 with the events' archive, kept by a retention the environment sets, and forgotten with the subject's key.

## 3. Replay

`reasonrd replay --tenant t --position p` (and the same in the editor):
1. **Find:** a command from an event (`--entity Ride:… --event completed`) or a position.
2. **Rebuild the state before it:** the entities the unit touched, folded from their events up to the position before (or from a snapshot where the kind keeps one).
3. **Load the program** of the unit's hash from the artifacts' store.
4. **Run** the call with the journaled inputs (the clock, `prepare`'s values, the external answers) and compare the events it produces with the ones kept: **exact** when equal, the first difference named otherwise.
5. **Without keys:** run on a package the trusted environment exports — the allowed fields in the clear, the sensitive ones as opaque values; the run stops at the first operation that needs an opaque value's content and names it, never filling in an empty value.

Fast and approximate: from the events and the call alone (no snapshot), the state rebuilt by folding. Slow and exact: from a snapshot and the journal, which the other engine kind keeps (its plan).

## 4. The operator's tools

- **Correcting an entity:** `reasonrd entity correct --tenant t <Type> <id> --set field=value --reason "…"` commits a system event `corrected` with the operator, the reason and the change, so the history stays the truth; a model may forbid it on a type (`@nocorrect`).
- **A custom query:** `reasonrd query --tenant t '[Ride].where(status == assigned).limit(20)'` — a search in the language, read-only, as an operator's role with its scopes; and SQL over the analytics store (plan 0047's BI user).
- **Sending a command or a query as someone:** `reasonrd call --tenant t --as Driver:… Ride.Accept(…)` through the impersonation the API has, audited.

## 5. The developer's tools

- **Tests in the editor:** the VS Code test explorer lists a model's tests from the LSP, runs one or the affected ones on a driver, shows its failed step at its line.
- **A debugger:** a Debug Adapter Protocol server in the compiler: breakpoints on a model's line, stepping through a test's command, the arena's values watched; the same over a replay of §3.
- **The LSP for agents:** the compiler's semantic knowledge over MCP — the callers of a command, the effects of a unit, the invariants and the tests of an entity, what a change affects — as tools of `reasonr mcp --dev`.

### The model's map for agents

A large model does not fit an agent's context: 20 MB of ReasonR is some 5–6 million tokens, while the pilot's 1.2 MB is some 350 thousand and its context map 1.5 thousand. A feature needs only a few bounded contexts in full. **The language guarantees that the rest is enough at its public surface:** a command cannot read another context's entities and reaches it only through its ACL and its public commands and queries, so the compiler, not discipline, makes the surface sufficient. The compiler gives the model to an agent in three levels, as tools of `reasonr mcp --dev` (and `reasonr map` in the terminal), built on demand from the current sources, never a file kept in git:

1. **`model_map`**, loaded first, always:
   - the bounded contexts and their ACL edges;
   - each context's aggregates by name, with its public commands, queries and events counted;
   - a line describing each context and aggregate (its `@title`, `@mcp` or documentation comment);
   - the apps and the contexts they act in.

   For 250 contexts, some 10–20 thousand tokens.
2. **`context_surface(C…)`**, for the contexts the feature touches or calls:
   - the public commands and queries with their signatures and descriptions;
   - the events with their fields, and the errors;
   - the ACLs the context holds;
   - who reacts to its events, which matters when the feature changes an event;
   - the tenants' extensions of it.
3. **The full sources** of only the contexts the feature changes, with their tests and the extensions that touch them: the files listed by `context_files(C)`.

**`find(text)`** searches the model by name and by meaning: names, titles, descriptions and comments ("where is a booking made", "who emits `Ride.completed`"). The agent chooses the contexts to open, rather than loading what it may not need.

**The agent's rule** in `reasonr docs` (the agents' documentation, plan 0039): the map first; then the surface of the contexts involved; then the code of the ones to change only; before finishing, `reasonr check` over the whole model, whose errors show what the agent did not see. A model's size does not change the loop, given the incremental check of plan 0052.

### Tests as readable scenarios

The acceptance tests are the specification (RFC §27), but a person who does not read the language cannot review them. Pieces of this exist:
- the manual driver (plan 0036) words a step live for the tester: "**Rider** (Emma) in **Rider → Home**: `Book` — pickup *110 Congress Ave*";
- the instructions (plan 0045) are made from tests marked `@lesson` or `@instruction`, by the `##` texts someone wrote.

None turns every test into a scenario a person reads and approves. `reasonr scenarios [--context C] [--lang de] [--format md|gherkin|json] [path]` does, from the sources alone, with no engine running:

- **Each test becomes a scenario** with its name as the title. A `given` step is "Given", a `when` step "When", a `then` check "Then", and each step is said in words from the model's own texts:
  - the actor's role, and the app and screen where a place calls the command (the manual driver's knowledge);
  - the command's or query's `@title`, or its text in the language asked;
  - the arguments by their labels and the values as the test gives them;
  - enum values, errors and statuses by their texts;
  - a check said by its kind: shows (`matches`), contains, does not contain, fails with the error's text, emits, a notification sent.
- **The `##` texts of a step**, where written, take its place, so a lesson reads as its trainee reads it.
- **For example**, the pilot's first booking test reads:

  > **An operator books a ride: the route and the fare are prepared**
  > *Given* the administrator sets the rate card *economy*: base fare 3.00, per mile 1.50, per minute 0.30, minimum fare 8.00.
  > *When* the administrator, in **Office → Book a ride**, books a ride: rider name *Emma Wilson*, rider phone *+15125550123*, pickup *Texas Capitol*, drop-off *Airport*, class *economy*, note *Two suitcases*.
  > *Then* the ride's details show: pickup *Texas State Capitol, 1100 Congress Ave, Austin, TX*, drop-off *Austin-Bergstrom International Airport*, 10.4 miles, 32 minutes, fare 27.96, status *Booked*.
  > *And* the booked rides contain this ride with fare 27.96.
- **The output.** Markdown is a page per bounded context with a contents list, and the source line of each step is linked. Gherkin is a `.feature` per test file, for OpenSpec's scenarios (version 2, item 1) and the factory's gate G1 (plan 0038). JSON serves the tools.
- **A guarantee.** The text is made only from the test and the model, deterministically, never paraphrased by a language model. It says exactly what the test checks: a check the test does not make cannot appear in its scenario.
- **One renderer.** The wording moves into the compiler, and the manual driver calls it too, so the checklist and the document say a step the same way.
- **Checks.** `reasonr check` warns when a step cannot be said in words: a command or an argument without a title in the language asked, beside the missing text of W1303.
- **Where it is read.** The same scenarios come as an MCP tool of `reasonr mcp --dev`, so an agent shows a person the scenarios of the tests it wrote. In the editor they are a hover on a test and a "Show as scenario" command. With `--affected <rev>`, only the tests a change touches are shown, which is what a reviewer reads.

## 6. Dead code: what production never used

A model grows; what nobody uses any more stays, costs reading, tests and migrations, and nobody dares remove it. The engine records **which parts of the program ran** in an environment, without costing its commands anything measurable; after a month the report lists what never ran.

- **What is recorded:** a bit per unit of the program, set the first time it runs. The units are:
  - commands, queries, reactions (`on`), rules, timers, projections' handlers;
  - the events a unit emitted and the errors a call raised;
  - the screens opened and the places of an app reached (from the runtimes' counts of plan 0048);
  - the values of an enum ever written;
  - each arm of `if` and `match`, by the branch table of plan 0049's coverage.

  No value, no caller and no count is recorded, only "it ran".
- **The cost.** The VM checks the unit's bit and sets it the first time; after that it is one load and one branch, with no lock and no allocation. Every process keeps its bits in a table of its own per program. The bits are flushed hourly in the background, never on the command path, only those set since the last flush, OR-ed into a system table of the main store: `(program, tenant, day) → bits`. In the other engine kind the bits are set in its business-logic thread and the leader flushes them. `telemetry.usage: off` turns it off; it is on by default.
- **Accumulated, then aggregated.** The daily rows are kept for the window (`telemetry.usage.window`, 30 days by default). Each night the days older than the window are merged into one row per month and deleted, so the table stays a few rows per program and tenant.
- **Across releases.** A unit is identified by its declaration's qualified name (`Booking.Ride.Accept`, `Dispatch.offerTimeout`) and, for an arm, its ordinal within the declaration and the declaration's body hash. The bits of every program version that ran in the window are read through the programs in the artifact store (plan 0042) and merged by these names. A declaration whose body changed starts its arms afresh.
- **The report:**
  - `reasonrd usage report [--window 30d] [--tenant t] [--format json]` lists the units that **never ran in the whole window** on any process, any tenant or any version, by bounded context and file and line;
  - a unit younger than the window is listed as "too young to tell", not as dead;
  - a base unit is used if any tenant used it, and a tenant's extension is reported per tenant;
  - a declaration marked `@rarely("the year-end closing")` is listed apart with its reason, not as dead.
- **Where it is read:**
  - the same report as an MCP tool of `reasonr mcp --dev`, so an agent proposes the removal with the tests and the migrations it affects;
  - in the editor, `reasonr usage import report.json` greys the dead declarations and arms through the LSP, with "not used in production for 30 days".

## 7. Stages

| Stage | Content | Done when |
|---|---|---|
| **G1** | The call journal: written, archived, forgotten | Every pilot unit of work's call in the journal on PostgreSQL; a forgotten rider's calls unreadable |
| **G2** | Replay, approximate and exact, with and without keys | A pilot ride's `completed` replayed to the same events; a package without keys stops at its first sensitive dependency |
| **G3** | The operator's tools: correct, query, call | A pilot ride corrected with its audit event; a dispatcher's query and command run as an operator |
| **G4** | Tests in VS Code; the LSP for agents over MCP; the model's map: `model_map`, `context_surface`, `context_files`, `find`, `reasonr map`, the agent's rule | A pilot test run and its failure shown in the editor; an agent asks the callers and the tests of `Ride.Complete`. The documentation's evaluations run with the map and without it: the tokens, the time and the tasks solved compared, the map's run using several times fewer tokens and solving no fewer. A feature of the 10-million-line model of plan 0015 done from the map with only its contexts in full |
| **G5** | The debugger (DAP) over tests and replays | A pilot test stepped through `Ride.Complete`, a replay stepped the same way |
| **G6** | Dead code: the usage bits in the VM and both kinds, the hourly flush, the window and the monthly merge, the names across releases, `@rarely`, the report, its MCP tool and the editor's view | The VM's benchmark (plan 0002) and the pilot's p99 under load within 1% with the bits on, no allocation; after its window, the pilot's staging lists its never-used units, a deliberately unused command among them and none of the used ones |
| **G7** | Tests as readable scenarios: the renderer in the compiler, `reasonr scenarios` in Markdown, Gherkin and JSON, the languages, `--affected`, the check of unwordable steps, the MCP tool and the editor; the manual driver on the same renderer | Every pilot test rendered in English and German with no step left as code; the booking test reads as §5's example; the manual driver's checklist and the document word a step alike |

## 8. The pilot

A wrong fare investigated end to end: the ride found by its `completed` event, the call replayed on the version of the day, the cause found in the rate card's change, the ride corrected by the operator with its reason; the same in the editor's debugger. After a month, the pilot's dead code listed and the parts it confirms removed.

## 9. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | The call journal | **Kept by the stateless kind in the event store, archived with it** | Only in logs: not replayable |
| D2 | Its retention | **Set per environment (default 90 days), forgetting always wins** | Kept forever: storage and the right to be forgotten |
| D3 | Replay without keys | **Opaque values, a stop at the first dependency** | Production keys in the debugging environment: refused |
| D4 | Correcting an entity | **A system event `corrected`, forbidden per type by `@nocorrect`** | Direct row edits: the history stops being the truth |
| D5 | The debugger | **DAP in the compiler**, used by VS Code and agents | A debugger of the engine process: the model's lines lost |
| D6 | What dead code is measured on | **Decided 2026-12-19:** declarations, events, errors, screens, enum values and the arms of `if` and `match`, a bit each | Declarations only: a dead arm inside a used command stays unseen |
| D7 | Where the bits are kept | **Decided 2026-12-19:** a system table of the main store, OR-ed hourly, days merged into months past the window | Prometheus counters: a series per unit, and months of retention; the analytics store: heavier, and not every environment has one |
| D8 | The window | **Decided 2026-12-19:** 30 days by default, set per environment; `@rarely` for what runs rarer by design | A fixed month: a yearly procedure would always be reported dead |
| D9 | On by default | **Decided 2026-12-19:** on, `telemetry.usage: off` to turn it off | Off by default: the month of evidence is missing when someone asks |
| D10 | A large model for an agent | **Decided 2026-12-19:** three levels built by the compiler on demand (the map, the surfaces, the sources of the contexts changed), a search, the agent's rule | All public signatures at once: 100–150 thousand tokens at 20 MB; a summary kept in git: stale after the next change |
| D11 | How a test is put into words | **Decided 2026-12-19:** deterministically from the test and the model's texts, `##` texts first; never a language model's paraphrase | A language model's summary: smoother, but it may say what the test does not check |
| D12 | The scenarios' formats | **Decided 2026-12-19:** Markdown by bounded context, Gherkin for OpenSpec and the factory, JSON; one renderer with the manual driver | Markdown only: OpenSpec and the factory would parse it |

## 10. Risks

| Risk | Answer |
|---|---|
| The journal doubles the event store's size | Arguments only (the state is folded), compressed, a retention |
| A replay differs because of a nondeterministic input not journaled | Every input of a unit is journaled by construction (the clock, `prepare`, the external answers, the identifiers' randomness seeded per unit); a difference is reported, never hidden |
| The operator's correction is abused | A permission of its own, audited, forbidden per type |
| The usage bits cost the command path | Set once per unit, then one load and branch; flushed in the background; G6's criterion measures it on the VM's benchmark and the pilot's p99 |
| Something rare is reported dead and removed | "Too young" for units newer than the window, `@rarely` with its reason, and the removal stays a person's decision with its tests |

## 11. Progress

Done 2026-12-20 on branches `debugging-tools` of the repositories, nothing released yet.

| Stage | Done | Where |
|---|---|---|
| G1 | The call journal: a unit's call — the command, the fired timer or the event an ACL reacted to, its arguments with prepare's values, the caller, the clock, the identifiers it issued, the program's hash — in the outbox sealed as the events are, then in the event store (`ev_calls`), kept for `telemetry.calls.retention` (90 days), unreadable once its subject is forgotten | engine, PostgreSQL; the pilot's demo on PostgreSQL: a call for each of its 2,881 units |
| G2 | `reasonrd replay --position p` or `--entity Type:id --event e`: the state of the unit's entities folded from their events before it, the call run again with the journaled inputs, the events compared; `--no-keys` stops at the first sealed value the call or the state needs | engine, PostgreSQL; a pilot ride's `rideCompleted` replayed to the same 13 events, a rider's sign-up without the keys stopping at the phone, and after the rider's account was deleted |
| G3 | `reasonrd entity correct` (the record's `_corrected` event with the operator and the reason; `@nocorrect` and sensitive fields refused), `reasonrd query` (a search as written, read-only, logged), `reasonrd call --as Type:id \| --role r` (the unit's history names the operator) | compiler, engine; a pilot ride's fare corrected, the cancellation sent as the dispatcher charging the corrected fare and replayed exactly; `Billing.Entry` is `@nocorrect` |
| G4 | The test explorer in VS Code from the language server (`reasonr.server.tests`), run by `reasonrd test --run`; `reasonr map` (`--surface`, `--files`, `--find`) and `reasonr mcp --dev` with `model_map`, `context_surface`, `context_files`, `find`, `callers`, `tests_of`; the agent's rule in `reasonr docs loop` | compiler, VS Code; the pilot's map is 19 KB beside its 1.25 MB of sources |
| G5 | The debugger: the VM stops at the model's lines for a `Debugger` (no cost without one); a Debug Adapter Protocol server (`reasonrd debug`) over a test on the memory driver or a replay — breakpoints, step in, over and out, the variables; VS Code's `reasonr` debugger and the test explorer's Debug profile | compiler, engine, VS Code; a pilot test stopped in `Dispatch.Job.Complete` with its variables, stepped to the next line |
| G6 | The usage bits: a bit per command, query, reaction, rule, apply, event, error and branch arm, by names across releases (an arm by its ordinal and its code's hash), the typical benchmark 1–2% slower with them, no allocation; flushed hourly and at a process's end into the main store, days merged into months past the window; `reasonrd usage report` (unused, too young, `@rarely` apart); `reasonr usage import` greys the unused in the editor and gives them to `reasonr mcp --dev` | compiler, engine, PostgreSQL; on the pilot's demo with a simulated month the commands the demo used were not listed and the vehicle owners' were; `Reporting.RideLine.Export` is `@rarely` |
| G7 | `reasonr scenarios`: every test in words from the sources — the step's `##` text, else the caller, the app and screen, the command's title, the arguments and the checked fields by their labels — in Markdown by bounded context, Gherkin and JSON, in the apps' languages, `--affected`, `--strict`; the `scenarios` tool of `reasonr mcp --dev` | compiler; the pilot's 694 tests in English and German |

Deviations: the evaluations with the map and without it (agents' runs) and the feature of plan 0015's ten-million-line model were not run; the usage bits count no enum values written and no screens or places reached, and are kept per program, not per tenant; MongoDB keeps no call journal and no usage bits; the journal's archive to S3 is the event store's backup's; a correction leaves the synchronous projections as they were; the manual driver does not use the scenarios' renderer yet, and a step without a text is a warning of `reasonr scenarios`, not of `reasonr check`; the debugger's values are shown in the VM's format; the test explorer and the debugger were not run in an editor here. Found on the way: marking a type `@nocorrect` removed its `_corrected` event, which the schema check refuses on a store that keeps the type (fixed: every type keeps the event).
