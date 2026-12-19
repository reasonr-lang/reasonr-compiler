# Plan: bounded contexts as services

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 3: the former items 3 (B6 of [plan 0011](0011-contexts-acl-aggregates.md)), 29 (a bounded context's own unit of work and store), 30 (finishing the extraction), 31 (moving a bounded context between processes) and 49 (separate databases for the engine kinds). Plan 0011's goal: move a bounded context into a separate service without rewriting the model |
| **Status** | Approved by the author on 2026-12-19: D1–D5 as proposed, D6 the other way (one database format for both engine kinds); not started |
| **Repositories** | `reasonr-compiler` (the reaction analysis, `acl` to external systems, actors by a field, `reasonr extract`), `reasonr-engine` (a context's store, ACL reactions across stores, `reasonrd context move`, the test runner on split processes), `reasonr-stateless`, `reasonr-postgres`, `reasonr-kafka`, `reasonr-deploy` (processes per context), the other engine kind's private repository (its shards already serve contexts and move them), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

**There is:** bounded contexts in the language, ACLs as their only link, identifiers per context (B1–B5). An engine process serves some contexts (`contexts:` in `engine.yaml`), and the reactions of other contexts reach it through the effect stream of the shared main store. A tenant may have its own main store and move to it while it works (plan 0047, A8: the router, the fences, the copy and the catch-up). The other engine kind moves a bounded context between shards without a stop (`reasonrd cluster shard move`, plan 0046, Z5). The deadlock of two processes creating the system tables at once is fixed (0.7.7).

**Missing:**
1. **A context's own store and unit of work.** Every context of a stateless deployment writes one main store; a unit of work may span contexts when they share a process (an ACL reaction runs in the same unit of work). A context cannot get its own database, so it is not a service.
2. **ACL reactions across stores.** Between processes they go through the shared outbox; with separate stores they must go through the bus (Kafka) or a consumer that delivers into the other store, once, by the source's position.
3. **The tests on split processes.** The acceptance tests run on one process; on split processes a test must wait for the reactions to cross the boundary after each step.
4. **Translation to external systems by `acl`** (from the API governance design): external systems are declared `external` inside a context today.
5. **An actor by a unique field** (`actor Auth.User as Customer by account`) when a user of another context maps to an actor not 1:1.
6. **Moving a context between processes and stores** for the stateless kind: by hand today (`contexts:` changed, processes restarted); `reasonr extract` only shows what changes.
7. ~~Separate databases for the engine kinds~~ — decided against on 2026-12-19 (D6, §5).

## 2. A context's own store

- `engine.yaml`: `contexts: {Dispatch: {main: dispatch-db}}` names a context's main store; the others stay in `state:`. A unit of work touches one context's aggregates only — the compiler already forbids reading other contexts' entities in a command, and an ACL reaction of another context becomes a separate unit of work in that context's store once the stores differ (the reaction analysis of plan 0011 §3.3 lists the reactions whose model must withstand the race and partial results).
- The router of plan 0047 (A8) routes by tenant; this one routes by the type's context, with the tenant's own store within it (a tenant's own cluster may hold its contexts' stores).
- Each store has its effect stream, its timers, its outbox, its keys (the subject keys of a context's sensitive fields in its store; a subject forgotten in every context by the forget journal).

## 3. Reactions across stores

- A unit of work's events of interest to another context's ACL are delivered by the source store's effect stream to the target context's reaction, which commits in the target store with the idempotency key `<source store>:<position>:<entity>:<seq>`: at least once delivered, once applied.
- Between processes on different hosts the delivery goes through the bus (Kafka, a topic per context pair or per source context), the target process consuming it; on one host it may be a direct consumer.
- Ordering: per source entity, as the effect stream gives it.

## 4. Moving a context

`reasonrd context move <Context> --to <process|store>`, after `reasonrd tenant move` (plan 0047):
1. The context's types copied for every tenant into the target store (entities, synchronous projections, timers, sequences, keys, responses by key, the history archived), while it works.
2. Caught up round after round from the source's outbox.
3. The context held: its commands and the reactions into it wait (the API repeats for 3 s, the apps after), the last units copied, the source's effect stream delivers its last units of the context.
4. The routing switched in every process (`contexts:` placement kept in the stores, as the tenants' fences), the target's positions raised, the source refusing the context; a rollback if the target does not come up.

`reasonr extract <Context>` prints the plan: the reactions that become asynchronous, the units of work that split, what the model must withstand.

## 5. One database format for both engine kinds

The database format stays one for the stateless kind and the other kind (the author's decision D6 of 2026-12-19): the other kind's `memory+db` writes the stateless tables, and a tenant or a context moves between the kinds without a migration. A context's own store (§2) has the same format whichever kind runs it. A change of the format is a change of both kinds, released together, and the conformance suites run both on the same tables.

## 6. Stages

| Stage | Content | Done when |
|---|---|---|
| **C1** | A context's own main store: the router by context, the effect stream per store, the reaction analysis's warnings | The pilot's `Billing` in its own PostgreSQL database, every pilot test green on memory and the API |
| **C2** | Reactions across stores and processes: the consumer, the bus delivery, idempotency by source position | The pilot's `Billing` in its own process and store, its reactions through Kafka, no reaction lost or doubled under load |
| **C3** | The test runner on split processes: after each step, waiting for the reactions to cross | The pilot's acceptance tests green on split processes |
| **C4** | `acl` to external systems; an actor by a unique field | The pilot's Stripe declared through `acl`; a pilot user mapped to an actor by its account |
| **C5** | `reasonrd context move` and `reasonr extract`'s plan | The pilot's `Billing` moved to its own store and process under load, no failed action (plan 0046's probe) |

## 7. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | Where a context's store is named | **`contexts.<C>.main` in `engine.yaml`** | In the model: the model would decide its deployment |
| D2 | Reactions across stores | **The effect stream delivers them, idempotent by the source position; through Kafka between hosts** | Always Kafka: a broker required even for two processes on one host |
| D3 | A unit of work spanning contexts | **Allowed only when they share a store**; the reaction analysis warns where moving apart splits a unit | Forbidden always: today's models in one process would change their behaviour |
| D4 | The move | **The tenant move's procedure (copy, catch-up, hold, switch) by context** | Restart-based moves: seconds to minutes of downtime per context |
| D5 | An actor by a field | **`actor Auth.User as Customer by account`**, resolved by a unique index | A mapping projection in the model: boilerplate in every model |
| D6 | The database format of the kinds | **One format for both kinds** (the author, against the proposal to keep separate databases parked): a move between the kinds needs no migration | Separate databases per kind, a move by `export` and `import` |

## 8. The pilot

`Billing` (or `Messaging`) runs as its own service with its own PostgreSQL database, its reactions crossing through Kafka; the pilot's tests pass on split processes; the context is moved into it under the pilot's load without a failed action.

## 9. Risks

| Risk | Answer |
|---|---|
| A model relied on a reaction in the same unit of work | The reaction analysis lists them before the move; the tests on split processes show the race |
| Reactions arrive out of order across source entities | Ordering is per source entity, as within one store today; a model needing more declares a saga in its own events |
| Keys of one subject in several stores | Forget by the journal reaches every context's store; the conformance suite checks it |

## 10. Progress

Not started.
