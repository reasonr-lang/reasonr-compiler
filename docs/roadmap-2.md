# ReasonR roadmap, version 2

| | |
|---|---|
| **Purpose** | The roadmap of version 2: the platform for learning from the product. Version 1 ([roadmap](roadmap.md)) is about the speed of development, performance and what an enterprise application needs; version 2 is about what the application is for — product analytics, discovery, experiments and reaching the product's goals |
| **The intent** | A product engineer, with agents, changes a working application, measures the effect of the change and stops it when it does harm |
| **How it is kept** | As version 1: an item is taken into work with its own plan in the repository it concerns, here a link and the status. Every item adds features to the pilot, and its criterion holds on the pilot. The items follow the [design principles](principles.md) |
| **Updated** | 2026-12-19 |

---

## 1. What version 2 adds

Version 1 lets a product engineer and an agent build and change an application quickly and safely. Version 2 closes the loop around a change:

1. **Observe** — the application's events, its signals and its processes as data an agent and a person can query.
2. **Research** — an agent finds where the process loses time or money and explains it with reproducible SQL.
3. **Hypothesis** — the options, their risks, their cost and how to check each; a person chooses.
4. **Specify** — the behaviour and its acceptance scenarios in OpenSpec, approved before the change is written.
5. **Change** — the model changed behind a feature flag by an agent, checked by another.
6. **Experiment** — the flag rolled out by a design fixed in advance: the metric, the guardrails, the unit, the horizon and the rule of decision.
7. **Decide** — extend, rework, stop or observe more, with the evidence and the uncertainty written down; the decision kept with the release.

A person decides at every step that commits money, users or data: which goal, which hypothesis, which scenarios, the launch, the wider rollout and the stop. An agent may stop an experiment by itself only on conditions a person set.

Version 2 builds on version 1: the feature flags, the analytics on the wide event table and updates without downtime (done, §1 of its roadmap), and its next items observability (§2 item 1), bounded contexts as services (item 3) and the debugging tools (item 4).

---

## 2. Changes as specifications

1. **A change, end to end.** The template of a change in OpenSpec: the proposal with the observation and the hypothesis, the spec's scenarios each with a named test, the design and the tasks (the flag, the roles, the mixed versions, how to stop it), the research record (the unit and window, the source, the metric and the guardrails, the method, the stop and the decision). `reasonr` checks that every scenario has its test and every test a scenario, and that an approved scenario is not weakened unnoticed. *Done when* a pilot change goes from the proposal to the measured result by the template alone.
2. **Research in the specification.** A research record beside the proposal in OpenSpec — the method, the SQL, the conclusions and links to the protected results — tied to the model's version and the release; raw data and secrets never in git. *Done when* every experiment of the pilot has its research record.
3. **The decision trail.** Who decided what, on which evidence: the hypothesis chosen, the scenarios approved, the release, the rollout, the stop — visible per change and per release, with approvals added only where a deployment requires them (no second signature by default). *Done when* a reviewer follows a pilot change from its observation to its measured result.

---

## 3. Learning from the product

4. **Product analytics for agents and people.** A tenant's analytics store (version 1's analytics, plan 0047) read by SQL by an agent over MCP and by a person's BI tool, read-only, within the caller's permissions (reading analytics is a permission of its own), limited in time, memory and rows, sensitive fields never there; the data stays inside the deployment's perimeter when an external model is called. Saved queries are versioned with the research that made them. Another agent checks a conclusion: it sees the SQL, the window, the cohort, the exclusions, the grain, a test for duplicates and at least one alternative formulation. *Done when* an agent answers a question about the pilot's process with SQL another agent reproduces.
5. **Signals beyond the domain events.** What the domain events cannot tell — forms started and abandoned, screens shown, errors and latencies on the device, refusals before a commit, the exposures of an experiment — recorded as signals the model declares, with a bounded detail and a retention of their own, in the same analytics store. *Done when* the pilot's abandoned bookings and an experiment's exposures are counted.
6. **Process mining.** A process seen through its objects and events: a request, a contract, a payment and a delivery linked by the model's identifiers; the active time and the waiting time apart; the tail of the unfinished cases with their age, the returns, the missed deadlines and the exceptions — a median over the finished cases hides a growing tail. Process maps and these measures as reports and screens. *Done when* the pilot's dispatch is analysed and a delay of the real process is found and explained.
7. **Proactive research.** Agents watch the metrics on a schedule, find deviations, explain them with alternatives and propose a reproducible check; a person decides whether to run it. *Done when* an agent finds a loss in the pilot nobody asked about and its check confirms or refutes it.

---

## 4. Experiments and goals

8. **Experiments.** An experiment is declared, not improvised: the primary metric, the guardrails, the unit of assignment, the minimal effect worth detecting, the horizon and the rule of decision, fixed before the start and kept with the release. The engine assigns by the feature flag's rollout, records the actual exposure, watches the guardrails and stops by the conditions set. The methods by situation: a randomized test where users are independent and traffic suffices; alternation in time or a split of markets where the participants share a queue; a shadow run where a decision must not execute yet; a staged rollout by units where they are few; a recalculation on the past where behaviour does not change. "Not enough data" is a valid result. *Done when* the pilot runs a randomized experiment and a staged rollout, each decided by its rule.
9. **Goals and the tree of metrics.** A product goal broken into the metrics that move it, each defined over the events and the reports, with the hypotheses and the experiments attached; a report of the effect on the goal with its uncertainty. A formal language of metrics comes only if repeated definitions and diverging conclusions show that tested SQL is not enough. *Done when* a goal of the pilot is tracked through its tree.
10. **The past, replayed.** A changed rule recalculated over the history (what a new commission formula would have charged), and a new algorithm run in the shadow of the live one on the same inputs without executing its decisions, both from the event store. *Done when* the pilot's commission and dispatch changes are compared on the past before they ship.
11. **Simulation.** Alternative scenarios of users and demand run on the model: the load a change of a process would put on its people and its queues, before it ships. *Done when* the pilot's dispatch under a changed demand is simulated and its waiting times compared with the ones replayed from the past.

---

## 5. Modules

12. **The module distribution** (moved from version 1 on 2026-12-17): modules of business, UI, integrations and the engine, published, versioned, found and trusted — a registry, signed versions, compatibility checked by the contracts, a module extended rather than forked. *Done when* the pilot takes a module from the registry, extends it and moves to its next version without a conflict.
13. **Modules** (moved from version 1 on 2026-12-17):
    1. Business: authentication (done), and the modules applications repeat.
    2. Web UI: MUI, Ant, [theya-design-system](https://github.com/msstewie-afk/theya-design-system).
    3. Backend: PostgreSQL, MongoDB, ClickHouse and Kafka (done), Elasticsearch, OpenSearch, Cassandra, ScyllaDB, HTTP, gRPC, WebSocket.
    4. Tools: the observability and debugging tools of version 1 (§2 items 1 and 4) as modules.
    5. Mobile.

---

## 6. Open questions

| Question | What will decide it |
|---|---|
| A formal language of metrics | Repeated definitions and diverging conclusions of agents that tested SQL does not remove |
| How long snapshots and journals are kept for investigations | How often investigations happen, the storage, the retention policy, forgetting verified |
| Placing an aggregate apart from its context | Measurements of one overloaded context and an analysis of its invariants |
