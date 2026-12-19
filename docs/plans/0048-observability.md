# Plan: observability, monitoring and alerting

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 1. An environment says how it is doing and why, before its users do: a system goes into operation only when it is watched |
| **Status** | Draft 2026-12-17; the decisions of §8 are proposals for the author |
| **Repositories** | `reasonr-engine` (metrics, logs, traces, the SLO definitions, the dashboards' source), `reasonr-compiler` (metrics and SLOs from the model, `reasonr check` of them), the other engine kind's private repository (its own metrics through the same names), `reasonr-postgres`, `reasonr-clickhouse`, `reasonr-kafka`, `reasonr-vault` (their spans and store metrics), `reasonr-web`, `reasonr-mobile` (the interface's signals), `reasonr-deploy` (the monitoring stack in the three ways), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

**There is:**
- Prometheus metrics at `/metrics` (`telemetry.metrics: {type: prometheus}`): commands and their latency (`reasonr_commands_total`, `reasonr_command_seconds`), conflicts, timers, HTTP requests and their latency, external requests and their delivery, the bus (published, failed, dropped, latency), the effect stream's consumers (delivered, failed, dead, idle), the outbox's trim, the apps' receipts; the other engine kind adds its journal, replicas and lags.
- Structured logs (`telemetry.logs: {format: json, level}`), commands logged.
- `/healthz` and `/readyz` in every process, readiness by the kind (a node caught up).
- The configuration key `telemetry.traces`, reserved; no traces.

**Missing:**
- **Traces.** A slow command cannot be followed from the app through its `prepare`, its unit of work, the store, the effect stream and the integration it called.
- **Lag in seconds.** The effect stream's lag is in units (`reasonr_dispatch_idle`), not the age of the oldest undelivered unit; the same for timers, requests, projections and the analytics.
- **Business metrics.** The model's own numbers — rides booked, payments failed — are reports (plan 0047), not metrics an alert can watch.
- **The interface.** Errors, slow screens and crashes on the device are invisible to the platform.
- **Service levels and alerts.** No SLO is declared, no alert exists, no runbook says what to do.
- **The stack.** `reasonr-deploy` deploys no Prometheus, no log store, no trace store, no dashboards, no alert routing.
- **Logs.** Incoming requests other than commands, the integrations' calls and each process's status are not logged in one format; no guarantee that a sensitive value never enters a log is checked.

## 2. Metrics

Four layers, one naming scheme (`reasonr_<area>_<what>_<unit>`), every metric labelled by `tenant` only where the cardinality allows (a tenant's label is opt-in per environment: a hundred tenants are fine, ten thousand are not).

| Layer | What |
|---|---|
| **Infrastructure** | The stores' pools, their latencies and errors by operation; the bus's broker; the KMS; the file store; each process's CPU, memory, goroutines, GC (the Go collector) |
| **The engine** | Commands and queries by method and outcome (ok, rejected by an error, conflict, unavailable), their latency split into `prepare`, the unit of work and the commit; the lags in units **and in seconds** (the age of the oldest undelivered item) of the effect stream's consumers, timers, external requests, asynchronous projections, the analytics; dead letters; live queries and their subscribers; the tenants' fences and moves |
| **The business** | A metric declared in the model over its events: `metric RidesBooked from Ride.booked count()` or `sum(amount)`, with the labels the model names (a class, a base) — counted by the effect stream, no unit of work pays for it (as plan 0047's rollups) |
| **The interface** | Screens shown, their time to first data, errors and crashes on the web and the phone, sent by the runtimes to the app API as signals (sampled), never with a value a user entered |

## 3. Logs

- One JSON format for every process: time, level, process, role, tenant, the call's trace and span, the method, the outcome, the duration.
- Logged: every incoming call (HTTP, MCP, WebSocket), every command and query with its outcome, every integration's call and answer (status, duration, not its body), every error with its code, each process's start, roles, configuration hash and readiness.
- **Never a sensitive value:** the logger takes only values the compiler marks loggable; a sensitive field, a sensitive argument, a token or a secret is replaced by its kind. A conformance test fails when a test model's sensitive value appears in any log line.

## 4. Traces

OpenTelemetry, exported by OTLP (`telemetry.traces: {type: otlp, endpoint, sample}`):
- a span per call at the ingress, with the caller's app and screen (propagated from the web and phone runtimes by `traceparent`);
- inside: the scopes, `prepare` and each external query, the program's run, the commit with its store's statement count;
- after commit: each consumer's delivery of the unit (a span linked to the call's), the external request and the integration service's answer command (the integration contract propagates `traceparent`), the bus's message (CloudEvents' `traceparent`);
- sampled at the head by default (1%), every error and every call over its SLO kept.

## 5. Service levels and alerts

- **SLOs from the model.** A command or query may declare its objective, `@slo(p99: 10ms)`; a default per kind of call in `engine.yaml` (`slo: {command: 10ms, query: 100ms, availability: 99.9}` on a fitting store). `reasonr check` lists the calls without one.
- **Alerts** generated from the SLOs and the engine's known failures, each with a runbook in the documentation: the error budget burning (fast and slow windows), the effect stream's lag over its limit in seconds, dead letters, stuck timers, a store unavailable, a node behind, the analytics behind, certificates and secrets close to expiry, disk and inodes (found by plan 0047's load).
- **Dashboards** generated from the model and the configuration: the environment, each bounded context, each tenant (when labelled), the business metrics.
- Alert routing is the operator's (Alertmanager receivers); the framework ships the rules and the dashboards, not a notification service.

## 6. Delivery

`reasonr-deploy` places a monitoring stack beside an environment, or connects to an existing one:
- Kubernetes: the Prometheus operator's `ServiceMonitor`s and `PrometheusRule`s, Grafana dashboards as ConfigMaps, an OpenTelemetry collector; or only the rules and dashboards when the cluster has its own stack.
- Compose and Linux services: Prometheus, Alertmanager, Grafana, Loki and an OpenTelemetry collector (Tempo for traces) as a dependency `monitoring`, in one instance or several.
- A managed stack: the endpoints and credentials as connections.

## 7. Stages

| Stage | Content | Done when |
|---|---|---|
| **O1** | Metrics: the layers of §2 but the business and the interface; lags in seconds; the naming scheme; tenant labels opt-in | Every metric documented; the pilot's environment shows the lags in seconds |
| **O2** | Logs: the one format, the incoming calls, the integrations, the process status; the sensitive-value check in the conformance suites | No sensitive value of the test models in any log; the pilot's logs in the format |
| **O3** | Traces: OTLP, propagation from the web and the phone, through the unit of work, the effect stream, the integrations and the bus | A pilot booking followed in one trace from the Rider app to Stripe's answer |
| **O4** | Business metrics declared in the model; the interface's signals | The pilot's rides booked and payments failed as metrics; a crash on the phone seen |
| **O5** | SLOs, alerts with runbooks, generated dashboards | `reasonr check` lists the calls without an SLO; an injected failure in C1 fires its alert with its runbook |
| **O6** | The stack in the three ways; the documentation | C1–C4 watched; an update under load (plan 0046) visible on the dashboards without an alert |

## 8. Decisions (proposed)

| # | Question | Proposal | Alternatives |
|---|---|---|---|
| D1 | Metrics' format | **Prometheus pull for metrics, OTLP for traces and optionally metrics** | OTLP only (one protocol, but the Prometheus ecosystem is what operators run) |
| D2 | Business metrics | **Declared in the model over events (`metric`), counted by the effect stream** | Only reports (plan 0047) read by the dashboards: no alerts in seconds |
| D3 | SLOs | **Declared by `@slo` on a call and by defaults in `engine.yaml`** | Only in the deployment: the model's author would not see them |
| D4 | The stack | **Shipped by `reasonr-deploy` as a dependency `monitoring`, or an existing one** | Rules and dashboards only: an environment without a stack would have none |
| D5 | Tenant labels | **Opt-in per environment** | Always: unbounded cardinality with many tenants |
| D6 | The interface's signals | **Sampled, no entered values, through the app API** | A third-party RUM tool: data outside the perimeter |
| D7 | Logs | **Loki in the shipped stack; JSON to stdout everywhere** | Elasticsearch/OpenSearch: heavier to run |

## 9. The pilot

The pilot's environments watched in C1–C4: its dashboards, its alerts and runbooks; a booking traced from the Rider app to Stripe; its business metrics (rides booked and completed, payments failed, drivers on duty); an update and a failure seen on the dashboards.

## 10. Risks

| Risk | Answer |
|---|---|
| Tracing costs latency on the command path | Head sampling; spans only at the boundaries of the unit of work; measured against plan 0046's probe (p99 within 5%) |
| A sensitive value leaks into a log or a span | The logger's allow-list from the compiler, the conformance check of O2, span attributes from the same list |
| Cardinality explodes with tenants or methods | Tenant labels opt-in; methods bounded by the model |
| The stack becomes a product to maintain | Upstream charts and images pinned by the support matrix; an existing stack preferred where there is one |

## 11. Progress

Not started.
