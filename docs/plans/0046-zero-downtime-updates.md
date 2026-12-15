# Plan: updates without downtime

| | |
|---|---|
| **Basis** | The author's requirement of 2026-12-15, after release 0.7.7: an update has no downtime in any case — a model's release, the engine's and its components' release, a dependency's update, for every engine kind and every way to deploy of plan 0042 |
| **Status** | Draft 2026-12-15: the questions of §10 await the author |
| **Repositories** | `reasonr-engine` (draining, the dispatcher, the migrations' locks), `reasonr-postgres` and `reasonr-mongodb` (migrations without blocking), `reasonr-compiler` (the rollout check of a model change), `reasonr-deploy` (the balancer, the rolling plays, the dependencies' updates, the downtime check), `reasonr-web` and `reasonr-mobile` (retries, the program's reload), the other engine kind's private repository (its own plan), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

Measured on the code of 0.7.7:

| Update | Kubernetes | Compose | Linux services |
|---|---|---|---|
| **A model's or the engine's release**, stateless kind | the migration Job, then a rolling update (`maxUnavailable: 0`): **no stop**, if the migration blocks nothing and the old release works on the new schema | one host: the engine's processes restart together, **a stop of seconds** | hosts one at a time (`serial: 1`, `/readyz` awaited), but **no balancer** in the collection: requests to the restarting host fail |
| **A model's release**, the other engine kind | **a stop**: its program cannot change under a running cluster yet (its own plan) | the same | the same |
| **The engine's release**, the other engine kind | nodes one at a time, but its message formats carry no version: **safe only when no format changed**, and nothing checks it | the same | the same |
| **PostgreSQL, minor** | the operator's switchover | **a stop** (one container) | Patroni's switchover |
| **PostgreSQL, major** | **a stop** (plan 0042 P6: `pg_upgrade`) | **a stop** (`pg_upgrade`, 34 s on the pilot) | **a stop** (autobase's `pg_upgrade`) |
| **Keycloak, Vault, S3** | rolling over replicas | **a stop** (one instance each) | rolling (Keycloak on two, Vault's raft and RustFS on three) |

What the engine itself lacks, whatever the way:
- **Migrations that block.** A model's new index is built by `create index` inside the migration's transaction: writes to that table wait until it is built. `reasonrd migrate --plan` times the statements but does not say which block.
- **Model changes the previous release cannot run on.** RFC §32 makes a rename (`@was`) or a field becoming `@sensitive` automatic: the migration rewrites the rows, and the release still running reads them in a form it does not know. Nothing tells such a change from a safe one.
- **The second compatibility check is off by default.** Both releases serving one database is tested only with `COMPAT_MIXED=true`: the test tenants live in one process, and the other release's dispatcher skips their units of work while moving the shared cursor past them, so effects are lost. The same happens in production if a release adds a tenant while the previous one still runs.
- **Draining.** The HTTP server shuts down gracefully, but readiness does not turn false first, so a balancer keeps sending requests to a stopping process; live queries over WebSocket are cut and nothing checks that the apps resubscribe.
- **The apps of the previous release.** A browser keeps the previous app until it reloads, a phone keeps it until the store updates it; nothing makes the web app take the new program, and nothing says how many releases back the API serves a phone.

## 2. What "without downtime" means

An update is without downtime when, under the pilot's load during the whole update:
1. **No user action fails.** A command lost to a closed connection is repeated by the app with its idempotency key (the engine keeps idempotent answers), so the user sees no error; nothing else fails.
2. **Latency stays within its budget.** p99 at most 2 s during the update (the budget is the author's, §10).
3. **Live queries resume** within 5 s of their connection closing, with nothing missed.
4. **Every effect happens once.** The timers, the outbox, the external requests: none lost, none repeated, as the acceptance tests of both releases check after the update.

The same is measured for every update of §1, in every reference combination of plan 0042 (C1–C4).

## 3. The stateless kind: the engine's side

- **Rollout safety of a model change.** `reasonr check` against the released schema (it already compares them for the API contract) classifies each change: *safe* (the previous release runs on the new schema: a new field with a default, a new entity, a new index) or *two-step* (a rename, a field becoming `@sensitive`, a type change, a removed command timers refer to). A two-step change is split over two releases, expand then contract: the first release writes both forms and reads either, the second stops writing the old one. `reasonr check` refuses a two-step change made in one release unless the change is behind a feature flag that stays off until the rollout ends.
- **Migrations that do not block.** Indexes built `concurrently`, outside the migration's transaction, a failed build dropped and retried; row rewrites (resealing, renames) in batches, each its own transaction, the rows of a batch readable by both releases; `reasonrd migrate --plan` names every statement that takes a lock writes wait on, and the pipeline refuses a release that has one on a table above a size the environment sets.
- **The dispatcher and unknown tenants.** A dispatcher that meets a unit of work of a tenant it does not know stops before it, without moving the shared cursor, until the process that knows the tenant runs it or the rollout ends. The second compatibility check then runs by default, its test tenants shared by both processes.
- **Draining.** On SIGTERM readiness turns false at once, the process waits for the balancer to see it (a setting, 5 s by default), finishes the units of work in flight, then closes; a closed live query tells the app to resubscribe with its last position.
- **The apps.** The web runtime reloads the app's program at the next screen change when the engine's program hash changes (a response header); the app API serves a phone app the number of releases back the author sets (§10), checked by the contract check against those releases' contracts.

## 4. The ways to deploy

- **Kubernetes.** The engine's Deployments get a `preStop` matching the drain and a PodDisruptionBudget; the migration stays a Job before the rollout. Dependencies through their operators' switchovers.
- **Compose.** Two instances of each serving role on the host behind a proxy in the same project (HAProxy or Caddy, §10); the play restarts them one at a time, each out of the proxy, its readiness awaited, back in.
- **Linux services.** A balancer role (HAProxy with keepalived for a floating address, or the customer's own balancer driven by a hook, §10); the play's `serial: 1` takes each host out of the balancer before the restart and puts it back after readiness, as plan 0042 §3 already describes.

## 5. Dependencies

- **PostgreSQL, minor.** Patroni's and the operator's switchover; the engine retries a unit of work whose connection the switchover closed (a conflict, as for a deadlock), and its pools reconnect to the new primary.
- **PostgreSQL, major.** Blue-green instead of `pg_upgrade`, as plan 0042's decision D5 already chose for a store's major version: the new major's cluster beside the old one, filled by logical replication, the engine switched to it by its connection when the lag is zero (a pause of writes of seconds at most, which §2's retries absorb), the old cluster kept for a rollback. In Kubernetes the operator's import by logical replication; on Linux services and in Compose our role sets up the publication and the subscription.
- **Keycloak, Vault, S3.** Rolling over two or more instances. The engine keeps working while Keycloak restarts (it checks tokens by its cached keys), but sign-ins wait; while Vault restarts, a running process keeps its tenants' keys, but a process that starts (a rolling update's new one) cannot unwrap them. So Compose needs two instances of each on the host too, or the scope of §10's question 1 leaves Compose's dependencies out.

## 6. The other engine kind

Its plan in its private repository: changing the model's program under a running cluster at one journal point, the gateways following it by themselves; versioned message formats (a release reads the previous one, the new format switched on once every node runs the new release); a release check of a cluster of nodes of two releases under load. This plan's §2 is its criterion too.

## 7. The proof

- **The downtime check** (`reasonr-deploy`): the pilot's load (`*.perf.rr` of plan 0017) runs during an update and reports §2's four measures; it fails on the first failed action.
- **In every release of the framework:** the pilot's staging on kind updated from the previous release to the new one under load, with the downtime check, after the two compatibility checks.
- **The monthly drill** of plan 0042 updates a dependency under load as well as restoring.

## 8. The pilot

- **Every update of the pilot's staging under load:** the pilot's own load scenario (riders ordering, drivers accepting, the dispatch board live) runs while each update of §1 is applied, in C1, C3 and C4.
- **A two-step model change in the pilot:** a field of the pilot renamed over two releases, expand then contract, with both releases serving at once in between.
- **A PostgreSQL major update without a stop:** the pilot's staging moved to the next major by logical replication while riders order.
- **The apps of the previous release:** the pilot's Rider app of the previous release keeps ordering against the new engine.

## 9. Risks

- **Two-step changes slow a model's development.** A rename takes two releases; a feature flag lets the second step wait while the work goes on.
- **Logical replication does not carry everything.** It carries neither sequences nor DDL: the engine's sequences are copied at the switch, and the schema is migrated before the replication starts.
- **A balancer is one more part to run.** It is optional where the customer has one; the collection's own is for those who do not.
- **The downtime check is only as good as its load.** The pilot's scenario covers commands, queries, live queries, timers and external requests; a product's own scenario is its responsibility, the template gives it one.

## 10. Questions for the author

| # | Question | Options |
|---|---|---|
| Q1 | Compose on one host | **A**: everything without downtime there too — two instances of the engine and of each dependency on the host; **B**: the engine without downtime, the dependencies' updates with a short stop (Compose is for staging and small customers) |
| Q2 | PostgreSQL's major update | **A**: blue-green by logical replication everywhere (§5); **B**: blue-green in Kubernetes and Linux services, `pg_upgrade` with a stop in Compose |
| Q3 | The balancer on hosts | **A**: our role (HAProxy and keepalived), the customer's own by a hook; **B**: only the customer's own, our role only for the pilot |
| Q4 | Latency during an update | the p99 budget: 2 s proposed |
| Q5 | Phone apps of older releases | how many releases back the API serves them: 2 proposed |
| Q6 | A two-step model change | **A**: refused in one release unless behind a flag (§3); **B**: allowed with a warning, the rollout then needing a stop |

## 11. Stages

| Stage | Result | Done when |
|---|---|---|
| **Z0. The measure** | The downtime check; the table of §1 measured | Every cell of §1 measured on the pilot in C1, C3 and C4, the stops in seconds |
| **Z1. The engine's rolling update** | Draining, retries in the apps, the dispatcher and unknown tenants, the second compatibility check by default with shared tenants | A release of the pilot's engine rolled out in C1 under load with no failed action |
| **Z2. Migrations** | Indexes `concurrently`, batched rewrites, `migrate --plan` naming blocking statements, the rollout safety in `reasonr check` | A pilot release adding an index on its biggest table and a two-step rename, both under load without a failed action |
| **Z3. The ways** | Compose's proxy and two instances, the balancer role, Kubernetes' `preStop` and budget | The same release rolled out in C3 and C4 under load without a failed action |
| **Z4. Dependencies** | Switchovers with the engine's retries, PostgreSQL's blue-green major, Keycloak, Vault and S3 rolling | The pilot's staging moved to the next PostgreSQL major and its other dependencies updated under load without a failed action, in C1, C3 and C4 |
| **Z5. The other engine kind** | Its own plan's stages | A model's and the engine's release on a cluster under load without a failed action |
| **Z6. The apps** | The web app's reload, the phone API's window | The previous release's Rider app on a phone orders against the new engine |
| **Z7. In every release** | The update under load in the framework's release and in the monthly drill | 0.7.x released with the downtime check green |
