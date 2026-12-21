# ReasonR design principles

| | |
|---|---|
| **Purpose** | The principles the framework's decisions have followed, drawn from its history: the RFC, plans 0001–0047 and the author's decisions on them. A new plan names the principles it relies on and says why when it departs from one |
| **Where the decisions are** | Each decision, with what it beat and why, is in the documentation's [Why](https://github.com/reasonr-lang/reasonr-docs/blob/main/07-why/README.md) and in its plan; this page is what they have in common |
| **Roadmaps** | [Version 1](roadmap.md): the speed of development, performance and what an enterprise application needs. [Version 2](roadmap-2.md): the product — analytics, discovery, experiments, business goals |
| **Updated** | 2026-12-17 |

---

## 1. The model is the product

An application is its model: the aggregates, the commands, the events, the queries, the screens and the tests in ReasonR. Everything that is technology — transactions, retries, serialization, queues, caches, the store's layout, encryption, the protocols — is the engine's, and a model never sees it.

*Why:* in a typical backend business logic is mixed with technology, every feature goes through every layer anew and a requirement loses meaning on its way from the analyst to the tester (RFC §2). *In the history:* the pure interpreter behind a narrow interface (plan 0002), documents with typed keys instead of DDL for most changes (0003), timers, the outbox and idempotency in the engine (0003, 0005), the three ways to deploy from one description (0042).

## 2. Guarantees by construction, not by discipline

What can be checked before the program runs is checked by the compiler and cannot be bypassed: types without `null` or implicit conversions, every search through an index and bounded, no reads of other entities in a command, aggregates as the consistency boundary, sensitive values flowing only to sensitive places, every answer at most 100 items. A rule a linter could only suggest is a rule of the language.

*Why:* a general-purpose language with linters lets the restrictions be bypassed, and an agent asked to add a feature can break transactionality, add an N+1 or store sensitive data in the clear unnoticed (RFC §2, §35). *In the history:* taint checking (0001, 0004), bounded searches (0002, 0026), aggregates and ACLs (0011), answers in pages or streams (0047).

## 3. A small language; what does not fit goes outside

The language is deliberately limited to the domain: commands, events, queries, projections, timers, state machines, rules, layouts of primitives, tests. An algorithm, an integration or a widget that does not fit is written by an engineer in a general-purpose language — an integration service, a native module, a primitive — behind a contract the model declares. Growing the language takes an RFC change and the author's decision.

*Why:* the layout language must not grow into a general one, and the model must stay readable by those who own the requirement (RFC §36). *In the history:* integrations as requests and answering commands (0005), native modules and traits (0030), primitives instead of pixels (0006), the syntax refactoring that made the language read like a programming language without making it one (0025).

## 4. Written and read by the people who own the requirement

A product engineer — an analyst or a product manager who learned to program — writes and reviews the model. Names by case, arguments by name, one way to say a thing; a compiler that explains every error and names its fix; documentation from the simple to the complex on one example, every limit with its reason, in English and in translation.

*Why:* whoever understands the requirement could not read the code; a requirement survives only if its owner writes it down in the form that runs. *In the history:* the compiler that explains (0001), the guide for product engineers (0037, 0039), the tools over MCP for those without a terminal (0040), adoption by lessons, an exam and an assistant (0045).

## 5. Agents are first-class developers

Every part of the framework is made for an agent as much as for a person: the model is machine-readable and small, the documentation is embedded in the compiler, the tools are reachable over MCP, descriptions for agents are annotations of the model, and the agents' work is measured on tasks with hidden tests. An agent's freedom is bounded by the same guarantees as a person's, so its mistakes are caught by the compiler and the tests, not by luck.

*Why:* the speed of development comes from people and agents working together, and an agent is only as safe as the guarantees around it. *In the history:* MCP from the model (0013), the agents' documentation and evaluations (0039), `@mcp` and the tools over MCP (0040), the software factory (0038).

## 6. The tests are the specification

Acceptance tests are written in the language, through public commands and queries only, and run unchanged on every driver — memory, the API, the browser, the phone, a person clicking through — and on every store and engine kind. Errors are checked exactly. Only the tests a change affects run on a branch; every test runs on main. A feature is done when its tests pass on the pilot.

*Why:* one set of tests that cannot be skipped is the contract between the requirement, the implementation and every engine; a test that reads internals breaks on every refactoring. *In the history:* tests in the language (RFC §27), drivers, not engines (0008), affected tests (0014), load tests as tests (0017), the manual driver (0036), the mobile driver (0044).

## 7. Events are the truth

State changes only by events, and the events are kept. Histories, the bus, asynchronous projections, reports, imports, restores and debugging read the events; an event carries what its readers need, decided when it is designed, and a correction carries its change, not a new total.

*Why:* the events hold the whole history, so a new report, a new projection or an investigation needs no counter planned in advance and the past counts too. *In the history:* only events change state (0002), the bus from the event store (0005), history and imports (0028, 0042), reports over the events instead of counters (0047).

## 8. Boundaries that let a system grow

A system is bounded contexts linked by anti-corruption layers; an identifier lives in its own context; an aggregate is the unit of consistency; a tenant is isolated by the engine whatever the model does. A context can move to another process and a tenant to its own cluster without rewriting the model.

*Why:* a model written today must not decide where it will run tomorrow; the boundaries are where a system is split when it grows. *In the history:* bounded contexts, ACLs and aggregates (0011), tenants and extensions (RFC §21), moving a bounded context (0046), a tenant's own main and analytics stores (0047).

## 9. Change without fear

Every change can ship on the day it is written and be taken back: unfinished work behind a feature flag in the language, the public API kept by a contract beside the model, migrations derived from the model's difference, a change that needs two releases split into two, updates of the engine, the model and every dependency without downtime, a tenant's changes as extensions, not forks.

*Why:* the cost of a change is the cost of its risk; when a release cannot break anything, small releases become cheap. *In the history:* feature flags (0010), API governance (0012), migrations that block nothing (0046), updates without downtime in every way to deploy (0046), extensions instead of forks (RFC §21).

## 10. Sensitive data is protected by default

A sensitive field is marked in the model; the compiler refuses every flow of it into an ordinary place; the engine encrypts each value with its subject's key, keeps the keys apart, and forgetting a subject destroys its key, strictly and cheaply, in every store and backup. Sensitive values never reach a log, an error, the analytics or an external model.

*Why:* privacy that depends on each developer's care fails; the law asks for forgetting that also holds after a restore. *In the history:* sensitive data and crypto-shredding (0004), `@sensitive` (0040), the forget journal replayed after every restore (0042), the reports' rows without sensitive fields (0047).

## 11. Narrow interfaces, one conformance suite

Every boundary inside the framework is a narrow interface with a conformance suite every implementation passes: the interpreter and the engine, the engine and its stores, buses, KMSs and transports, the engine kinds, the UI runtimes. A new store, kind or platform is another implementation of the same contract, not a fork of the framework.

*Why:* an engine's bug affects every model, and many implementations are safe only if they are held to one behaviour. *In the history:* domain-level then byte-level ports (0003, 0021), plugins and binary plugins (0022, 0024), the engine kinds (0019), the analytics conformance suite on memory, PostgreSQL and ClickHouse (0047).

## 12. Every claim is measured

A property is a number with its conditions: zero allocations per command, a model of 10 million lines checked within budget, p99 of commands and queries, the downtime of an update under load, the time to recover in a drill, a report over 10 million events. The measurement is repeatable, kept with the plan, and a missed target or a failure is reported as such.

*Why:* performance and reliability claims without numbers are not claims; a regression caught by a measurement is cheap. *In the history:* the scale budgets (0015), load tests (0017), the downtime probe in every release (0046), the restore drills (0042), the analytics load (0047).

## 13. The pilot proves every item

Every roadmap item adds features to the pilot — a real application rewritten in ReasonR — and a stage is done only when the pilot passes with it: its tests on every driver and store, its environments deployed and updated, its users' apps working.

*Why:* a framework is proven by a real application, not by its own examples; the pilot finds what the design missed. *In the history:* the pilot (roadmap item 13) and every plan since 0042 naming what it adds to it.

## 14. Decisions are recorded with their alternatives

A direction is taken with a plan in the repository it concerns: the problem, the alternatives, the decisions the author takes, the stages with a criterion each, the progress. The decisions join the Why pages; the documentation and the plans live where the code is.

*Why:* a decision without its reason is undone by the next person who does not know it; agents need the reasons as much as people. *In the history:* the RFC process, the plans from 0001, the Why pages (0037), the decision tables of every plan.

## 15. One release, owned by whoever runs it

Every repository is released together under one version by one command and one approval, checked from a clean machine and signed. The team that runs a system has the sources of its model and runs it where it wants; the language and the standard engine are open, and no cloud of ours is required.

*Why:* a framework of many repositories is only usable if its versions always fit, and a platform is safe to build on only if nobody is locked into it. *In the history:* the split into repositories (0020), the release automation (0043), delivery into one's own infrastructure (0042).

## 16. Operability is part of the feature

A feature is not done until it can be deployed, updated, backed up, restored and watched in every supported way: its dependencies declared, its migrations planned, its data restorable by a drill, its behaviour visible on the dashboards.

*Why:* what cannot be operated does not go into production. *In the history:* delivery and backups with drills (0042), updates without downtime (0046), the analytics restored by a rebuild (0047), observability (roadmap §2 item 1, [plan 0048](plans/0048-observability.md)).
