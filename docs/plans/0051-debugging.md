# Plan: debugging and developer tools

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 4 (the former debugging tools, item 27; their monitoring and logging went to [plan 0048](0048-observability.md)). "Why did this happen?" answered from what the engine keeps, without production keys; the operator's and the developer's tools around it |
| **Status** | Approved by the author on 2026-12-19, the decisions of §8 as proposed; not started |
| **Repositories** | `reasonr-compiler` (the VM's replay and stepping, the debug adapter, the LSP, the VS Code extension), `reasonr-engine` (the call journal, `reasonrd replay`, the operator's commands), `reasonr-postgres`, `reasonr-deploy` (the journal's archive on S3), the other engine kind's private repository (its journal and snapshots, by its own plan), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

**There is:** every event in the event store with its unit of work's position and time; an entity's history by API; commands logged; `prepare`'s values journaled in the unit of work; the program identified by its hash (plan 0042 builds the artifacts by hash); the LSP (diagnostics, hover, formatting, `explain`) and the VS Code extension; the other engine kind's journal of commands and its snapshots.

**Missing:**
1. **The flow of a past command:** which command made an event, with which arguments, on which state, by which version of the program — and replaying it to see why.
2. **The operator's tools:** correcting an entity, a custom query, a command or a query sent as someone — today only through a model's own commands.
3. **The developer's tools:** tests run and debugged from the editor, the LSP's knowledge reachable by agents, a debugger that steps through the model.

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

## 6. Stages

| Stage | Content | Done when |
|---|---|---|
| **G1** | The call journal: written, archived, forgotten | Every pilot unit of work's call in the journal on PostgreSQL; a forgotten rider's calls unreadable |
| **G2** | Replay, approximate and exact, with and without keys | A pilot ride's `completed` replayed to the same events; a package without keys stops at its first sensitive dependency |
| **G3** | The operator's tools: correct, query, call | A pilot ride corrected with its audit event; a dispatcher's query and command run as an operator |
| **G4** | Tests in VS Code; the LSP for agents over MCP | A pilot test run and its failure shown in the editor; an agent asks the callers and the tests of `Ride.Complete` |
| **G5** | The debugger (DAP) over tests and replays | A pilot test stepped through `Ride.Complete`, a replay stepped the same way |

## 7. The pilot

A wrong fare investigated end to end: the ride found by its `completed` event, the call replayed on the version of the day, the cause found in the rate card's change, the ride corrected by the operator with its reason; the same in the editor's debugger.

## 8. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | The call journal | **Kept by the stateless kind in the event store, archived with it** | Only in logs: not replayable |
| D2 | Its retention | **Set per environment (default 90 days), forgetting always wins** | Kept forever: storage and the right to be forgotten |
| D3 | Replay without keys | **Opaque values, a stop at the first dependency** | Production keys in the debugging environment: refused |
| D4 | Correcting an entity | **A system event `corrected`, forbidden per type by `@nocorrect`** | Direct row edits: the history stops being the truth |
| D5 | The debugger | **DAP in the compiler**, used by VS Code and agents | A debugger of the engine process: the model's lines lost |

## 9. Risks

| Risk | Answer |
|---|---|
| The journal doubles the event store's size | Arguments only (the state is folded), compressed, a retention |
| A replay differs because of a nondeterministic input not journaled | Every input of a unit is journaled by construction (the clock, `prepare`, the external answers, the identifiers' randomness seeded per unit); a difference is reported, never hidden |
| The operator's correction is abused | A permission of its own, audited, forbidden per type |

## 10. Progress

Not started.
