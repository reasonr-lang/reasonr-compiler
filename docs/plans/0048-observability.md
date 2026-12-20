# Plan: observability, monitoring and alerting

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 1. An environment says how it is doing and why, before its users do: a system goes into operation only when it is watched |
| **Status** | Approved by the author on 2026-12-19: D2, D7, D8 and D9 as the author set them, the others as proposed. The memory of the in-memory engine kind (§2) added on the author's request the same day, its decisions D10–D13 taken as proposed. Built 2026-12-19–20 on the branches `observability` (§12); C1 and C4 not watched yet |
| **Repositories** | `reasonr-engine` (metrics, logs, traces, the run-time switches, the SLO definitions, the dashboards' source), `reasonr-compiler` (SLOs from the model, `reasonr check` of them, the values a log may carry), the other engine kind's private repository (its own metrics through the same names), `reasonr-postgres`, `reasonr-mongodb`, `reasonr-clickhouse`, `reasonr-kafka`, `reasonr-vault` (their spans and store metrics; the switches' table), `reasonr-web`, `reasonr-mobile` (the screens' counts, `traceparent` from the apps), `reasonr-deploy` (the monitoring stack in the three ways), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

**There is:**
- Prometheus metrics at `/metrics` (`telemetry.metrics: {type: prometheus}`): commands and their latency (`reasonr_commands_total`, `reasonr_command_seconds`), conflicts, timers, HTTP requests and their latency, external requests and their delivery, the bus (published, failed, dropped, latency), the effect stream's consumers (delivered, failed, dead, idle), the outbox's trim, the apps' receipts; the other engine kind adds its journal, replicas and lags.
- Structured logs (`telemetry.logs: {format: json, level}`), commands logged.
- `/healthz` and `/readyz` in every process, readiness by the kind (a node caught up).
- The configuration key `telemetry.traces`, reserved; no traces.

**Missing:**
- **A purpose for each metric.** Metrics grew by feature; none is tied to an alert or a runbook, and some count what is the analytics' question.
- **Latency by percentile** for each command, its `prepare` and each query.
- **Lag in seconds.** The effect stream's lag is in units (`reasonr_dispatch_idle`), not the age of the oldest undelivered unit; the same for timers, requests, projections and the analytics.
- **Traces.** A slow command cannot be followed from the app through its `prepare`, its unit of work, the store, the effect stream and the integration it called.
- **Logs and traces switched on when needed.** The level is fixed by `engine.yaml`: more detail for one tenant or one method needs a restart and gives it to all.
- **Service levels and alerts.** No SLO is declared, no alert exists, no runbook says what to do.
- **The stack.** `reasonr-deploy` deploys no Prometheus, no log and trace store, no dashboards, no alert routing.
- **Logs' safety.** No check guarantees that a sensitive value never enters a log.
- **The memory of the in-memory engine kind.** How full a node's memory is, which contexts and aggregates fill it, when it runs out, how often eviction must run and what it costs.

## 2. Metrics: for incidents, not for analytics

Metrics exist to **detect a critical incident and investigate it**; the questions of the business and of the product are answered by the analytics store (plan 0047), not by metrics. A metric counts **what the application and the engine do — how many times, how it ended and how long it took** — labelled only by the model's names (a method, an error, a screen, a timer, an external system) and the outcome. It never carries a business value (an amount, a fare) or a business dimension (a class, a city): that is a report. Every metric is read by an alert, a dashboard of an incident or a runbook; a metric nothing reads is removed. One naming scheme (`reasonr_<area>_<what>_<unit>`); a `tenant` label only where the environment opts in (a hundred tenants are fine, ten thousand are not).

| Area | Metrics |
|---|---|
| **Commands** | The count by method and outcome (ok, rejected by an error, conflict, forbidden, unavailable); the duration of the whole call and, for a command with `prepare`, of its `prepare` apart |
| **Queries** | The count by method and outcome; the duration; live queries' subscribers |
| **Errors** | The count by code: the model's errors by name (`Booking.Ride.noDriver`) with the method that raised them, the engine's own (conflict, forbidden, a validation, unavailable, a timeout) and the internal ones by kind |
| **Screens** | Screens opened by app and screen; their time to first data; their errors (a failed load, a failed command, a crash of the app), on the web and the phone. The runtimes count them and send the counts to the app API in batches, never with a value a user entered |
| **Notifications** | Sent, delivered and failed by notification and channel (in the app, push, an integration's e-mail or SMS); the time from the unit of work to the delivery |
| **Timers** | Fired, failed and retried by timer; how late each fired against its due time |
| **External requests** | Sent, answered, failed and retried by external system and method; the duration; dead letters; the integration services' answer commands counted with the commands |
| **Reactions and projections** | Handled and failed by handler (reactions, fan-out, asynchronous projections, rollups) |
| **The bus** | Published, consumed, failed and dropped by topic |
| **Sign-in and sessions** | Sign-ins ok and failed by method (password, phone, token, machine); sessions refreshed and revoked; calls refused for a missing permission |
| **Files** | Uploads and downloads, failed ones, their size |
| **Lags** | The age in seconds of the oldest item not yet handled: the effect stream's consumers, timers, external requests, notifications, asynchronous projections, the analytics |
| **Dependencies** | The stores', the bus's, the KMS's and the file store's errors and latency by operation |
| **Processes** | Up and ready; CPU, memory, goroutines and the collector's pauses (the Go collector) |

**Percentiles.** The durations are histograms. Prometheus recording rules shipped with the stack give **p50, p80, p95 and p99** for each command, its `prepare`, each query, each external request, each screen's time to first data and each notification's delivery. The dashboards and the alerts read those rules: a histogram adds up across processes and tenants, while a percentile a process computes does not.

The existing metrics are audited against this table in O1. A metric stays if an alert or a runbook reads it. Otherwise it is removed, or its question moves to a report.

### The memory of the engine kind that keeps the state in memory

The other engine kind holds a shard's state in each node's memory: with `entities: memory` all of it, so memory is the system's hard limit; with `entities: memory+db` the entities accessed recently, while a periodic eviction (`evict.every`, a journal entry every replica applies in its one business-logic thread) drops the clean ones not accessed since the previous eviction, and a miss stops the command until the leader hydrates the entity from the database. Today nothing says how full the memory is, what fills it, when it ends, nor what an eviction costs. A shard's node reports:

| Area | Metrics |
|---|---|
| **What fills the memory** | The bytes and the count of rows by bounded context and aggregate (entities, their unique and search indexes apart); projections by projection; timers; the outbox and the effect stream's units not yet consumed; the working set's own accounting; the journal's tail in memory. The bytes are the rows' encoded sizes, kept up to date on every write and eviction without a scan and recounted exactly at each snapshot, which walks the state anyway |
| **The process** | The Go heap in use and its limit (`GOMEMLIMIT`, else the container's limit); the share of the limit used; the ratio of the heap to the accounted bytes, so that the accounting can be trusted for a forecast |
| **Eviction** | Runs and failed runs; the duration of each run, which is the business-logic thread's pause for commands; the rows and bytes evicted by context and aggregate; the memory before and after |
| **Misses** | Misses by context and aggregate (each a command repeated); the hydration's duration from the miss to the entity in memory; timers waiting for a hydration; unique keys checked against the database; **rehydrations**: rows hydrated again within one eviction interval of being evicted, the sign of an eviction too frequent |
| **Snapshots** | Their size, their duration and the journal entries since the last one: how long a node would take to restore |

From these, the recording rules shipped with the stack derive:
- **The forecast.** With `entities: memory`, the date the memory runs out: `predict_linear` of the accounted bytes against the limit over 1 day and 7 days, and the context and aggregate that grow fastest. With `memory+db` the memory is a sawtooth, so two forecasts: the **floor** after each eviction (the hot set) reaching the limit — eviction no longer helps, the shard must grow or split — and the **peak** before the next eviction reaching it.
- **The interval eviction needs.** The longest `evict.every` that keeps the peak under a target share of the limit (80% by default): (target − floor) ÷ the growth between evictions. Shown beside the configured interval: shorter than it means memory runs out before the next eviction; a high share of rehydrations means evicting too often.
- **Capacity:** the bytes per row by aggregate, and per tenant where tenants are labelled, for planning how many more fit on a shard.

Alerts, each with its runbook: the memory over 80% of the limit; the memory forecast to run out within 7 days (warning) or 24 hours (critical); the floor forecast to reach the limit (split or grow the shard: plan 0047's tenant move, plan 0046's context move); the configured eviction interval longer than the needed one; an eviction's pause over the commands' SLO; rehydrations over 10% of the evicted rows; a failed eviction; the heap drifting from the accounted bytes by more than half.

## 3. Logs

- One JSON format for every process: time, level, process, role, tenant, the call's trace and span, the method, the outcome, the duration.
- **Levels:** `debug`, `info`, `warn`, `error`, `critical`, `fatal`. **By default only `critical` and `fatal` are written:** a process that cannot serve (a store lost, a fence refused, a migration failed), a broken invariant of the engine, a stop. The level is set in `engine.yaml` (`telemetry.logs.level`) and switched at run time (§5).
- What each level adds when it is on: `error` every rejected or failed call with its code; `warn` retries and slow calls over their SLO; `info` every incoming call (HTTP, MCP, WebSocket), every command and query with its outcome, every integration's call and answer (status and duration, never its body), each process's start, roles, configuration hash and readiness; `debug` the scopes, `prepare`'s queries and the unit of work's operations.
- **Never a sensitive value:** the logger takes only values the compiler marks loggable; a sensitive field, a sensitive argument, a token or a secret is replaced by its kind. A conformance test fails when a test model's sensitive value appears in any log line at any level.

## 4. Traces

OpenTelemetry, exported by OTLP (`telemetry.traces: {type: otlp, endpoint, sample}`). **Off by default** (`sample: 0`); switched on by `engine.yaml` or at run time (§5). When on:
- a span per call at the ingress, with the caller's app and screen (propagated from the web and phone runtimes by `traceparent`);
- inside: the scopes, `prepare` and each external query, the program's run, the commit with its store's statement count;
- after commit: each consumer's delivery of the unit (a span linked to the call's), the external request and the integration service's answer command (the integration contract propagates `traceparent`), the bus's message (CloudEvents' `traceparent`);
- sampled at the head by the switch's rate; when tracing is on, every error and every call over its SLO is kept.

## 5. Switching logs and traces at run time

An operator turns detail on where an incident is, without a restart:

```sh
reasonrd telemetry set logs.level=info --tenant lonestar --method Booking.Ride.Book --for 2h
reasonrd telemetry set traces.sample=100% --tenant lonestar --for 30m
reasonrd telemetry show
reasonrd telemetry reset --tenant lonestar
```

- **A switch has a scope:** the environment, a tenant, a bounded context or a method, and the combinations of these. It may also have an expiry (`--for`).
- **It is stored in the environment's main store**, in a system table of its own. Every process reads a change within seconds through the store's change notification, or by a poll where the store has none. A restart keeps the switches.
- **The store takes precedence over the configuration.** `engine.yaml` gives the defaults, and a stored switch overrides them for its scope. The narrowest scope wins: a method over a context over a tenant over the environment. `reasonrd telemetry show` prints the effective values and where each comes from.
- The same switches are available through the operator API and its MCP tools, under the role `operator`. Each change is recorded in the audit with who made it, when, the scope, the old and new values and the expiry.

## 6. Service levels and alerts

- **SLOs from the model.** A command or query may declare its objective, `@slo(p99: 10ms)`; a default per kind of call in `engine.yaml` (`slo: {command: 10ms, query: 100ms, availability: 99.9}` on a fitting store). `reasonr check` lists the calls without one.
- **Alerts** generated from the SLOs and the engine's known failures, each with a runbook in the documentation: the error budget burning (fast and slow windows), a command's or a query's p99 over its objective, the lags over their limit in seconds, dead letters, stuck timers, a store unavailable, a node behind, the analytics behind, certificates and secrets close to expiry, disk and inodes (found by plan 0047's load). A runbook names the switch to turn on (§5) for its investigation.
- **Dashboards** generated from the model and the configuration: the environment, each bounded context with its commands' and queries' p50, p80, p95 and p99, each tenant (when labelled), the lags.
- Alert routing is the operator's (Alertmanager receivers); the framework ships the rules and the dashboards, not a notification service.

## 7. Delivery

`reasonr-deploy` places a monitoring stack beside an environment, or connects to an existing one:
- **Kubernetes:** the Prometheus operator's `ServiceMonitor`s and `PrometheusRule`s (the alerts and the percentiles' recording rules), Grafana dashboards as ConfigMaps, OpenSearch with OpenSearch Dashboards (by its operator) and an OpenTelemetry collector. Or only the rules and the dashboards, when the cluster has its own stack.
- **Compose and Linux services:** Prometheus, Alertmanager, Grafana, OpenSearch with OpenSearch Dashboards, and an OpenTelemetry collector, as a dependency `monitoring`, in one instance or several.
- **A managed stack:** the endpoints and the credentials as connections.

Logs go as JSON to stdout everywhere. The collector ships them, and the traces it receives by OTLP, to OpenSearch: one store for logs and traces, with a retention of its own for each.

## 8. Stages

| Stage | Content | Done when |
|---|---|---|
| **O1** | Metrics: the table of §2 but the screens, the durations as histograms, the percentiles' recording rules, the lags in seconds, tenant labels opt-in; the audit of the existing metrics | Every metric documented with the alert or runbook that reads it; the pilot's dashboard shows p50, p80, p95 and p99 per command, `prepare` and query |
| **O2** | Logs: the one format, the levels, `critical` and `fatal` by default, the sensitive-value check in the conformance suites | No sensitive value of the test models in any log at any level; the pilot's logs in the format |
| **O3** | The run-time switches: the system table in every store, the change notification, the precedence, the expiry, the CLI, the operator API and MCP, the audit | In the pilot, `info` logs and traces turned on for one tenant's method are seen in every process within seconds, survive a restart and turn off by their expiry |
| **O4** | The apps: the screens' counts from the web and the phone; traces: OTLP, off by default, propagation from the apps, through the unit of work, the effect stream, the integrations and the bus | The Rider's screens opened and their errors counted; a pilot booking followed in one trace from the Rider app to Stripe's answer |
| **O5** | SLOs, alerts with runbooks, generated dashboards | `reasonr check` lists the calls without an SLO; an injected failure in C1 fires its alert, and its runbook's switch shows the cause |
| **O6** | The stack in the three ways with OpenSearch; the documentation | C1–C4 watched; an update under load (plan 0046) visible on the dashboards without an alert |
| **O7** | The memory of the in-memory kind: the accounting by context and aggregate, its recount at snapshots, the eviction's and the misses' metrics, the forecasts, the needed interval, the alerts; D12's threshold and D13's batches, by the kind's own plan | On the pilot's environment of that kind with `memory+db`, the memory shown by context and aggregate, its exhaustion forecast, each eviction's pause and freed bytes; a load that outgrows the configured interval fires its alert before the memory runs out |

## 9. Decisions

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | Metrics' format | **Decided 2026-12-19:** Prometheus pull for the metrics, OTLP for the traces | OTLP only: one protocol, but the Prometheus ecosystem is what operators run |
| D2 | What metrics are for | **Decided 2026-12-19:** detecting and investigating critical incidents: counts, outcomes and durations of what the application and the engine do (commands, queries, errors, screens, notifications, timers, external requests and the rest of §2), by the model's names; business values and dimensions are read in the analytics store | Business metrics as well: more series, and a second answer to the analytics' questions |
| D3 | SLOs | **Decided 2026-12-19:** declared by `@slo` on a call and by defaults in `engine.yaml` | Only in the deployment: the model's author would not see them |
| D4 | The stack | **Decided 2026-12-19:** shipped by `reasonr-deploy` as a dependency `monitoring`, or an existing one | Rules and dashboards only: an environment without a stack would have none |
| D5 | Tenant labels | **Decided 2026-12-19:** opt-in per environment | Always: unbounded cardinality with many tenants |
| D6 | Percentiles | **Decided 2026-12-19:** histograms, and p50, p80, p95 and p99 from the shipped recording rules | Summaries with these quantiles in each process: they cannot be added across processes and tenants |
| D7 | The store of logs and traces | **Decided 2026-12-19:** OpenSearch for both, one store | Loki for logs and Tempo for traces: two stores to run |
| D8 | Defaults and switching | **Decided 2026-12-19:** logs at `critical` and `fatal` only and traces off, by default (configurable); switched at run time, stored in the main store, the store over the configuration | Fixed by the configuration: a restart for every investigation |
| D9 | A switch's expiry | **Decided 2026-12-19:** optional `--for`; a switch below `critical` or with traces on, set without it, expires in 24 hours unless set with `--for 0` (never) | No expiry by default: a forgotten `debug` fills the log store |

| D10 | How memory is measured | **Decided 2026-12-19:** the rows' encoded sizes kept by context and aggregate on every write and eviction, recounted at each snapshot, beside the Go heap | Heap profiles by type: costly, and they do not know the model's contexts and aggregates |
| D11 | Where the forecasts are made | **Decided 2026-12-19:** in the shipped recording rules (`predict_linear` over the floor and the peak) | In the engine: a model of growth to maintain, not adjustable per environment |
| D12 | What starts an eviction | **Decided 2026-12-19:** the interval, and also a memory threshold (`evict: {every: 24h, memory: 80%}`, an amount or a share of the limit; the kind's plan had the key, not built): the leader proposes an eviction when the accounted memory crosses it | The interval only: a surge between evictions runs the memory out |
| D13 | The eviction's pause | **Decided 2026-12-19:** an eviction whose run would exceed the commands' SLO goes in batches over several journal entries, each within the budget | One entry always: a large eviction stops the shard's commands for its whole run |

## 10. The pilot

The pilot's environments watched in C1–C4: its dashboards with the counts and percentiles of its commands, queries, errors, screens, notifications, timers and external requests; its alerts and runbooks; logs at `critical` by default; an incident investigated by switching one tenant's method to `info` with traces; on its environment of the in-memory kind, the memory by context and aggregate, its forecast and the evictions; a booking traced from the Rider app to Stripe; an update and a failure seen on the dashboards.

## 11. Risks

| Risk | Answer |
|---|---|
| With logs at `critical`, the first occurrence of a problem leaves no log line | Every error is counted by its code in the metrics, and an alert names the method. The runbook's switch turns logs on for that method within seconds |
| Tracing costs latency on the command path | Off by default; head sampling when on; spans only at the boundaries of the unit of work; measured against plan 0046's probe (p99 within 5%) |
| A switch left on floods the log store | D9's expiry; a log-volume alert per scope; OpenSearch's retention per index |
| A sensitive value leaks into a log or a span | The logger's allow-list from the compiler, the conformance check of O2 at every level, span attributes from the same list |
| The accounting slows the business-logic thread | A row's size is known when it is encoded for the journal; one addition per write; the exact recount only at snapshots |
| Cardinality explodes with tenants, methods or screens | Tenant labels opt-in; labels only from the model's names, which the model bounds; no business dimension; only the metrics of §2 |
| The stack becomes a product to maintain | Upstream charts and images pinned by the support matrix; an existing stack preferred where there is one |

## 12. Progress

Built on 2026-12-19–20 on the branches `observability` of the engine, the compiler, the stateless kind, the stores (PostgreSQL, MongoDB), the web and phone runtimes, `reasonr-deploy`, the other engine kind's private repository, the pilot's platform and integrations, and the documentation (English and its translation).

| Stage | State |
|---|---|
| O1 | Done. The catalog (internal to the engine; a kind counts through `Host.Counter`, `Gauge` and `Histogram` by name and declares its own with `kind.RegisterMetrics`) of every metric with what reads it; commands, `prepare` and queries by method and outcome, errors by code, timers' lateness, external requests by system and method, lags in seconds by queue, sign-ins and sessions, files, notifications, dependencies, the process; tenant labels opt-in (`telemetry.metrics.tenants`); the percentiles' recording rules (`reasonrd telemetry rules`) |
| O2 | Done. Six levels, `critical` and `fatal` by default (`info` in test mode), calls at `info` with their method, outcome and duration, rejected ones at `error`, units of work at `debug` by name; every store's conformance suite fails on a sensitive value in any log line |
| O3 | Done. The switches in the main store (`port.TelemetryStore`: memory, PostgreSQL, MongoDB), the narrowest scope winning, D9's expiry, `reasonrd telemetry set|show|reset|log`, `/_operator/telemetry` and its MCP tools under the role `operator`. On the pilot: two processes saw a method's `info` within two seconds, kept it after a restart, dropped it at its expiry |
| O4 | Done. OTLP/HTTP without the SDK; the call's, `prepare`'s, run's and commit's spans, the deliveries' and the requests' attempts as children of the commit, the unit's `traceparent` in the outbox and the request queue, the HTTP transport's header, the CloudEvents attribute; the runtimes' `traceparent` and their receipts of a screen's time to its first data, failed loads and commands, crashes. On C3: one trace from the Rider app's card through `Payments.Stripe.attachCard` to Stripe's answer command. The bus's events carry no trace yet (the event store keeps none) |
| O5 | Done. `@slo` (compiler), `slo` in `engine.yaml`, `reasonr check --slo`, slow calls at `warn` with their traces kept, the alerts with their runbooks (reasonr-docs `03-engine/runbooks.md`), the dashboards (`reasonrd telemetry dashboards`); `promtool` passes the pilot's 92 rules. On C3 a stopped PostgreSQL fired ReasonrDependencyFailing and ReasonrErrorBudgetBurn, and the error logs named the cause |
| O6 | Compose done: the dependency `monitoring` on C3 with the pilot, every engine process scraped, logs and traces in OpenSearch, Grafana's 18 dashboards; an update of the engine under the probe (1,423 actions, 0 failed, p99 41 ms) fired no alert. Kubernetes done 2026-12-20 on kind (C1 with the least beside the monitoring: the engine's two roles, one PostgreSQL; Argo CD from a local GitOps repository): the seven applications synced and healthy; both engine pods scraped through the PodMonitor, the groups `reasonr-alerts` and `reasonr-percentiles` loaded, Grafana's 18 dashboards; the pods' logs (their paths) and the calls' traces (`Booking.Ride.WorkRides`, server spans with the pod's attributes) in OpenSearch; the CloudNativePG cluster put to sleep fired `ReasonrDependencyFailing` (main, load) and `ReasonrNotReady` in Prometheus and Alertmanager, the timers' error log naming the refused connection, ready again after it woke. Found: a change of `engine.yaml` alone did not roll the engine's pods (fixed in reasonr-deploy: their template carries its hash); the kind node's disk, Docker Desktop's 20 GB, filled while the charts' images came. Linux services done 2026-12-21 on C4 (four Lima VMs, the monitoring and Presidio on vm4): the four engine processes scraped at their own ports, 30 alerts and 40 recordings, Grafana's 18 dashboards, the engine units' logs from both engine hosts and the calls' traces (`Payments.TopUp.Charged` with its `run`, by a sampled `traceparent`) in OpenSearch; PostgreSQL stopped fired `ReasonrNotReady` on all four in Prometheus and Alertmanager. Found and fixed in reasonr-deploy: the collector read only its own host's journald (an agent on each engine host now), two processes of a host on one metrics port (`reasonrd serve --metrics-listen`), Presidio's and Grafana's 3000 (Presidio at 5002), Cockpit's 9090, strict overcommit on PostgreSQL's hosts starving OpenSearch's JVM, the Presidio role's YAML, Grafana's plugin and password; and in the compiler E1101 for a query's sorts. The release that makes names sensitive migrates with the engine stopped (`engine.migration.stopped`) |
| O7 | Done in code (the other kind's plan §21): the store's accounting by tenant and type, recounted at snapshots; the memory's metrics by context and aggregate, evictions, misses, hydrations, rehydrations, snapshots; `evict.memory`, evictions in batches (format 4); the forecasts, the needed interval and the alerts; the Memory dashboard. On C3 (three nodes, two shards, `memory+db`): the memory by context and aggregate, an eviction's pause (p99 0.5 ms) and rows, the misses and rehydrations after it, the probe's 0 failures. The pilot's state is too small to show `evict.memory` and batches there; a unit test runs the batches, and the staging containers have no memory limit, so the forecasts have none to reach |

**Findings.** A shard switched from `entities: memory` to `memory+db` never persists the rows it had (they are never clean, never evicted). A store's lost connection on the way through the interpreter answered 500, not 503 (now counted as unavailable; the answer's status to check). The stateless kind's `/readyz` stays ready with its main store down. Staging's integration service reached the engine by a name the balancer removed (fixed), and staging has no maps for a booking to route.
