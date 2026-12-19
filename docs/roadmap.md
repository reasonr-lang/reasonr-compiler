# ReasonR roadmap

| | |
|---|---|
| **Purpose** | The top-level plan of the framework: what is done and what comes next. The language is described in [RFC-0001](https://github.com/tycheg/reasonr-docs/blob/main/06-specification/rfc/README.md) |
| **How it is kept** | An item is taken into work with its own plan `docs/plans/NNNN-*.md` in the repository it concerns (decisions, stages, progress); here — a link to the plan and the status. New directions are added to §2. The pilot's roadmap is in the pilot platform repository (`pilot-platform/docs/roadmap.md`) |
| **Version 1 and version 2** | This is the roadmap of version 1: the speed of development, performance and what an enterprise application needs. [Version 2](roadmap-2.md) is about the product: product analytics, discovery, experiments and reaching business goals. Both follow the [design principles](principles.md) |
| **Updated** | 2026-12-17 |

Completed plans are kept as a record of the decisions and the progress; their normative decisions are in the RFC sections named below.

---

## 1. Done

| Stage | Result | Done when | Where |
|---|---|---|---|
| **0. RFC** | The language specification, the grammar, examples | The RFC is accepted | [RFC-0001](https://github.com/tycheg/reasonr-docs/blob/main/06-specification/rfc/README.md) |
| **1. Compiler** | The lexer, the parser, semantic analysis, diagnostics, `fmt`, a basic LSP, the module and extensions (`extend`, `on`, `rule`) | The examples compile; negative tests for each error | RFC §28; [plan 0001](plans/0001-compiler.md) |
| **2. Interpreter + in-memory engine** | Bytecode, the VM, the test runner `--driver memory` | The taxi tests pass; 0 allocations per command | RFC §29; [plan 0002](plans/0002-interpreter.md) |
| **3. Stateless engine, PostgreSQL, HTTP API, composable infrastructure** | The engine ports and kernel, the memory and PostgreSQL adapters, storage, uniqueness, timers, the outbox, migrations, the HTTP API, notifications, `engine.yaml`, `--driver api` | The same tests through the API; port conformance tests; a load test | RFC §30–31; [plan 0003](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0003-engine.md) |
| **4. Personal data** | Encryption, blind indexes, `forget`, `reasonr pii`, KMS, the `forget` log, migrations and operations | Crypto-shredding tests on memory and through the API; personal data conformance tests; a load test with encryption | RFC §20; [plan 0004](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0004-personal-data.md) |
| **5. Integrations** | The external system role, `timeout` as a model timer, `*.fake.rr` fakes, the request delivery queue, the integration service contract and JWT, the CloudEvents bus and Kafka, projections by version | The taxi end-to-end scenario on fakes in memory and through the API; conformance tests of the request queue, the bus and projections; a load test with the bus and the integration service | RFC §18; [plan 0005](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0005-integrations.md) |
| **6. UI** | Apps, screens, primitives, the standard catalog on React, the automatic UI, the app API, `--driver web` with places | The same tests through a browser; every taxi place is covered | RFC §22; [plan 0006](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0006-ui.md) |
| **Repository structure** | Docs, examples of three parts (model, integrations, platform), the compiler and the engine apart | `make check` in each part; the compiler does not depend on the engine | [plan 0007](plans/0007-structure.md); S8 (tags and publishing) — on command, replaced by phase C of [plan 0020](plans/0020-split.md) |
| **Runs, tests and debugging by role** | `reasonr test`, `reasonr dev`, the `memory,api,web` drivers, `reasonr.yaml`, the platform image, `reasonr-ui` | The commands of the example READMEs work by role | RFC §33; [plan 0008](plans/0008-devtools.md) |
| **Modularity** | Bounded contexts (namespaces, visibility), apps and primitives, extensions by project structure, modules: `requires`, a cache, `reasonr.lock`, `reasonr mod`; the first module is authorization through Keycloak ([reasonr-auth](https://github.com/tycheg/reasonr-auth)) | The taxi is split into bounded contexts, the customer is linked to the `Auth` user; tests on `memory`, `api`, `web`; `reasonr dev` | RFC §23; [plan 0009](plans/0009-modules.md) |
| **Feature flags** | `feature tips "YYYY-MM-DD"`, a flag is a system `bool` in code and layout, nesting is an error, the `feature` line in tests; rollout actor → role in a tenant → tenant → system without a restart (`reasonrd feature`), a log; `reasonr feature list\|remove`; LSP | The taxi: the `tips` flag on `memory`, `api`, `web`; rollout in `reasonrd dev`; after `reasonr feature remove` `check` and `test` pass | RFC §23.4; [plan 0010](plans/0010-feature-flags.md) |
| **Tenant customization** | Tenant extensions: `extend`, `on`, `rule`, `extend screen`, a program per tenant, the base tests on each tenant. The isolation modes "a schema per tenant" and "a database per tenant" were not done — dropped 2026-11-12 | The acme tenant passes the base tests (except the excluded ones) and its own | RFC §28, §30–31, §23 |
| **Pilot** | Fareline, a taxi dispatch service, rewritten in ReasonR: the model, the integrations (maps, Stripe, the PBX, the dispatch robot), the UI and the platform; a showcase of the language and the engine; sign-in through Keycloak (people by phone and on Keycloak's pages, the integrations' service accounts, AI agents over MCP); manual test runs | Every acceptance test of the base model and of a tenant on `memory`, `api` and `web`; the platform on PostgreSQL; release 0.7.3 (2026-12-09) | The pilot roadmap (`pilot-platform/docs/roadmap.md`) |
| **Project template** | `reasonr new`: the model (a bounded context with an external system, its fake, tests, a demo, an app, the agent's tools), the integration service, the interface's catalog and the platform (the engine's manifest, the configurations, the image), each with its Makefile and CI; one repository, or four with `--split` | Both layouts pass every part's checks; released with 0.7.4 (2026-12-12) | [A project](https://github.com/tycheg/reasonr-docs/blob/main/01-getting-started/project.md#start-a-project) |
| **Bounded contexts, ACLs, aggregates** | One-level bounded contexts, ACLs as the only link between them, aggregates as the consistency boundary, an identifier per context, a process serving some contexts (`contexts:`) | B1–B5 on the taxi and the pilot; B6's last parts are §2 item 3 | RFC §23; [plan 0011](plans/0011-contexts-acl-aggregates.md) |
| **External API governance, MCP** | The public API's contract beside the model, `was` and deprecation; the MCP server from the model | The contract checked by `reasonr check`; the pilot's agents over MCP | RFC §31.3; [plan 0012](plans/0012-api-governance.md), [plan 0013](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0013-mcp.md) |
| **Tests: affected, demos, workers, manual runs** | Only the affected tests on a branch; demo data by public commands; test workers pulling work; a person clicking a test through the real UI | On the pilot | RFC §27; plans [0014](plans/0014-impact-analysis.md), [0016](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0016-demo-data.md), [0018](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0018-test-workers.md), [0036](https://github.com/tycheg/reasonr-engine/blob/main/docs/plans/0036-manual-tests.md) |
| **Repositories, contracts, plugins** | The framework split into repositories with small contracts, adapters as plugins of a contract module, distributions from a manifest, binary plugins (`.so`); native modules (H3, geometry) left the standard `reasonrd` for the pilot's `pilot-geo` | Every repository's `make check`; the official `reasonrd` loads plugins | plans [0020](plans/0020-split.md), [0021](plans/0021-contracts.md), [0022](plans/0022-plugins.md), [0024](plans/0024-binary-plugins.md); archiving the old repository and `reasonr-geo`/`reasonr-h3` on the author's command |
| **The language the pilot needed** | The syntax of calls and annotations; reading before a command (external queries, `prepare`, text search, totals, physical plans); live queries, role notifications and fan-out; histories, time zones and files; scopes and configurable roles; traits and native modules; state machines; counters by blind writes; the platform UI (themes, languages, maps, the new primitives) | The pilot built on them, release 0.7.3; their remaining parts are §2 items 2 and 6 | plans [0025](plans/0025-syntax.md)–[0032](plans/0032-counters.md), [0033](https://github.com/tycheg/reasonr-web/blob/main/docs/plans/0033-platform-ui.md) |
| **Identity** | Keycloak answers who, the model answers what: a realm per tenant, a client per app, phones by brokering, the portal | The pilot's sign-in for people, services and agents | [reasonr-auth](https://github.com/tycheg/reasonr-auth), plan 0035 |
| **Documentation** | The language, the engine, every module and every decision in English, with a translation; the guide for product engineers; the agents' documentation in the compiler; the tools over MCP; optional search conditions | Published 2026-12-11, released with 0.7.4 | plans [0037](plans/0037-documentation.md), [0039](plans/0039-guide-process-agents.md), [0040](plans/0040-tools-mcp-annotations.md), [0041](plans/0041-optional-conditions.md) |
| **Release automation** | One command and one approval release every repository: the pins moved, the forbidden words checked, the tags in order, signed artifacts, a clean machine's verification, from the release repository's workflow | 0.7.5–0.7.8 released by it | [plan 0043](plans/0043-release-automation.md) |
| **Delivery** | Environments from one description in three ways (Kubernetes with GitOps, Ansible with Compose, Ansible with Linux services), pipelines for GitHub and GitLab, the dependencies' life cycle, Renovate, backups restored by a monthly drill | The pilot's staging in every way; drills in C1, C3, C4 | [plan 0042](plans/0042-delivery.md) |
| **Mobile apps** | A React Native runtime and catalog over the web's core, `--driver mobile` | Every pilot test on the Android emulator and the iOS simulator | [plan 0044](plans/0044-mobile.md) |
| **Adoption** | Lessons from tests, the exam, the instructions with voiced videos, the apps' assistant | The pilot's driver lesson on a phone | [plan 0045](plans/0045-adoption.md) |
| **Updates without downtime** | No update stops an environment without a single point of failure: the model's, the engine's, every dependency's, PostgreSQL's major; migrations that block nothing; the downtime probe in every release | C1–C4 under the pilot's load without a failed action, release 0.7.8 | [plan 0046](plans/0046-zero-downtime-updates.md) |
| **Analytics: a Wide Event Table** | Reports over the events: aggregate searches, rollups, streams, the user's zone; PostgreSQL and ClickHouse (one server or a cluster); report primitives; a tenant's own main and analytics stores and their moves | The pilot's Reporting on memory, PostgreSQL and ClickHouse, a tenant moved under load; release 0.7.9. Left: C1–C4 with ClickHouse | [plan 0047](plans/0047-analytics.md) |

---

## 2. Next

Restructured on 2026-12-17: what is done went to §1; what is left is grouped by theme, each theme with its plan (drafts of 2026-12-17, for the author's decisions); version 1 is about the speed of development, performance and what an enterprise application needs, and the product (module ecosystem, modules) went to [version 2](roadmap-2.md). The former numbers are mapped in §3. The order is the priority. Every item adds features to the pilot: its plan names them, and a stage is done only in the pilot.

1. **Observability, monitoring and alerting** — [plan 0048](plans/0048-observability.md), *approved 2026-12-19*. An environment says how it is doing and why, before its users do: metrics for detecting and investigating incidents — the counts, outcomes and durations of commands (their `prepare` apart), queries, errors, screens, notifications, timers and external requests, at p50, p80, p95 and p99, and lags in seconds — the business values left to the analytics store; logs at `critical` and `fatal` and traces off by default, switched on at run time for a tenant or a method and kept in the store; traces from the app through the unit of work and the effect stream to the integrations (OpenTelemetry); logs and traces in OpenSearch; service levels with alerts that name what to do; dashboards made from the model; in the three ways to deploy and on the pilot. Former item 28 and the debugging tools' parts on monitoring and logging.
2. **Finishing the language and the runtime** — [plan 0049](plans/0049-language-tails.md), *approved 2026-12-19*. The parts the plans of the pilot's language (0025–0032) left: multi-key text indexes, the change feeds of PostgreSQL and Kafka, a gateway process, a history entry's caller, files' limits and expiring links, scoped searches' conformance, increments in PostgreSQL and MongoDB, sharded hot rows, the coverage of code (`--coverage branches`). Former items 38–44 and 46.
3. **Bounded contexts as services** — [plan 0050](plans/0050-contexts-as-services.md), *approved 2026-12-19*. A bounded context in a process of its own with its own store and unit of work, its ACL reactions through the bus, the tests on split processes, translation to external systems by `acl`, an actor by a unique field, and `reasonrd context move` for the stateless kind (the other kind has its own since 0.7.8); one database format for both engine kinds. Former items 3 (B6), 29–31 and 49.
4. **Debugging and developer tools** — [plan 0051](plans/0051-debugging.md), *approved 2026-12-19*. Why did this happen: a command found from its events and replayed with its version of the program, approximately from the events or exactly from a snapshot and the journal, without production keys; editing an entity, custom queries, sending commands and queries as an operator; tests run from the editor; the LSP for agents and the model's map in three levels, so an agent loads only the contexts a feature needs; a debugger; dead code — what production never ran in a month, recorded at no measurable cost. Former item 27.
5. **Performance at scale** — [plan 0052](plans/0052-performance-at-scale.md), *draft*. Incremental checking of a 10-million-line model, the engine started from a built program, memory with hundreds of tenants, and the load tests' remaining kinds and measures (stress, spike, soak, scalability, lags, microbenchmarks, distributed load). Former items 7, 9 and 32–34; it supersedes the open stages of plans 0015 and 0017.
6. **Apps: languages, brands and the desktop** — [plan 0053](plans/0053-apps.md), *draft*. The languages of a model's texts and formats on the web and the phone (the runtime speaks English, German and more already), a brand's theme per tenant and app, the platform UI's remaining parts, and a desktop app from the same runtime. Former items 21, 22, 24 and 45.
7. **Sensitive data and external models** — [plan 0054](plans/0054-local-model.md), *draft*. Free text sent to an external model or API — the assistant's, the agents', an integration's — checked and masked by a local model first, so a sensitive value the model did not mark never leaves. Former item 23.
8. **Software factory** — [plan 0038](plans/0038-software-factory.md), *draft of 2026-12-09*. Agents build and change ReasonR applications from requirements to production; spec-driven development on OpenSpec; the migration factory. Former item 25.
9. **Compiling to Go** — [plan 0055](plans/0055-compiling-to-go.md), *draft*. A model compiled to Go and linked into the engine, its units of work equal to the interpreter's on every test. Former item 26.
10. **Feature flags of the framework** — [plan 0056](plans/0056-framework-flags.md), *draft*. Flags in the compiler, the engine, the kinds and the adapters, set at build or at run time, and API diff checks of the public packages, so a breaking change in one repository does not stop the others. Former item 35.

---

## 3. The former numbers

The items before 2026-12-17, for the references in older plans and documents.

| Former | Now |
|---|---|
| 1–2, 4–6, 8, 10–20 | §1 |
| 3 (bounded contexts, B6) | §2 item 3 |
| 7, 9 (scale, load tests) | §2 item 5 |
| 21 (localization), 22 (UI themes), 24 (desktop app) | §2 item 6 |
| 23 (a local model) | §2 item 7 |
| 25 (software factory) | §2 item 8 |
| 26 (compiling to Go) | §2 item 9 |
| 27, 28 before 2026-12-17 (module ecosystem, modules) | [version 2](roadmap-2.md), items 12–13 |
| 27 (debugging tools), as numbered on 2026-12-17 | §2 item 4 |
| 28 (observability), as numbered on 2026-12-17 | §2 item 1 |
| 29–31 (a context's own store, extraction, moving a context) | §2 item 3 |
| 32–34 (incremental checking, the engine at scale, load tests) | §2 item 5 |
| 35 (framework flags) | §2 item 10 |
| 36 (binary plugins), 37 (syntax), 43 (state machines), 47 (manual tests), 48 (native modules) | §1 |
| 38–42, 44 (reading, streams, history, access, extensibility, counters) | §1, their remaining parts §2 item 2 |
| 45 (the platform UI) | §1, its remaining parts §2 item 6 |
| 46 (the coverage of code) | §2 item 2 |
| 49 (separate databases for the engine kinds) | Dropped 2026-12-19: one format for both kinds ([plan 0050](plans/0050-contexts-as-services.md) D6) |
