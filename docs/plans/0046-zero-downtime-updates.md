# Plan: updates without downtime

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), item 19. The author's requirement of 2026-12-15, after release 0.7.7: an update has no downtime in any case — a model's release, the engine's and its components' release, a dependency's update, for every engine kind and every way to deploy of plan 0042 |
| **Status** | Accepted 2026-12-15 (roadmap item 19); the decisions of §10 taken by the author the same day |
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

`reasonr-deploy` cannot place the other engine kind at all, in any way: the engine's roles are processes without state, all with one configuration and no disk of their own (Deployments in Kubernetes, one Compose service per role with `replicas`, a unit per host), while that kind's nodes each need their own number, address and disk. And Compose publishes the `api` role on the host's port 8080, so it runs one `api` instance only.

What the engine itself lacks, whatever the way:
- **Migrations that block.** A model's new index is built by `create index` inside the migration's transaction: writes to that table wait until it is built. `reasonrd migrate --plan` times the statements but does not say which block.
- **Model changes the previous release cannot run on.** RFC §32 makes a rename (`@was`) or a field becoming `@sensitive` automatic: the migration rewrites the rows, and the release still running reads them in a form it does not know. Nothing tells such a change from a safe one.
- **The second compatibility check is off by default.** Both releases serving one database is tested only with `COMPAT_MIXED=true`: the test tenants live in one process, and the other release's dispatcher skips their units of work while moving the shared cursor past them, so effects are lost. The same happens in production if a release adds a tenant while the previous one still runs.
- **Draining.** The HTTP server shuts down gracefully, but readiness does not turn false first, so a balancer keeps sending requests to a stopping process; live queries over WebSocket are cut and nothing checks that the apps resubscribe.
- **The apps of the previous release.** A browser keeps the previous app until it reloads, a phone keeps it until the store updates it; nothing makes the web app take the new program, and nothing says how many releases back the API serves a phone.

## 2. What "without downtime" means

**The rule (the author's, 2026-12-15).** An environment whose every part runs in two or more instances (or three, where a part needs a quorum) has no single point of failure, and then no update stops it. A part that runs in one instance is a single point of failure: updating it stops what depends on it, and that is accepted. So Compose may run everything in one instance with a stop on each update, or run the engine's parts and the dependencies in several instances and update without one; Kubernetes and Linux services, built highly available by plan 0042, update without a stop.

An update is without downtime when, under the pilot's load during the whole update:
1. **No user action fails.** A command lost to a closed connection is repeated by the app with its idempotency key (the engine keeps idempotent answers), so the user sees no error; nothing else fails.
2. **Latency stays within its budget.** p99 at most 2 s during the update (D4).
3. **Live queries resume** within 5 s of their connection closing, with nothing missed.
4. **Every effect happens once.** The timers, the outbox, the external requests: none lost, none repeated, as the acceptance tests of both releases check after the update.

The same is measured for every update of §1, in every reference combination of plan 0042 (C1–C4), and for Compose in both its layouts: everything in one instance (the stop measured and bounded) and everything in several.

## 3. The stateless kind: the engine's side

- **Rollout safety of a model change.** `reasonr check` against the released schema (it already compares them for the API contract) classifies each change: *safe* (the previous release runs on the new schema: a new field with a default, a new entity, an index over key columns that exist already) or *two-step* (a rename, a field becoming `@sensitive`, a type change, a removed command timers refer to, and an index that needs a new key column on a type with rows: the key columns are computed by the engine, so rows the previous release writes during the rollout leave the new column unset; the index's queries stay behind a flag, and `reasonrd migrate --finish`, run by the pipeline once the rollout is over, fills the column again for every row before the flag is switched on). A two-step change is split over two releases, expand then contract: the first release writes both forms and reads either, the second stops writing the old one. `reasonr check` refuses a two-step change made in one release unless the change is behind a feature flag that stays off until the rollout ends.
- **Migrations that do not block.** Indexes built `concurrently`, outside the migration's transaction, a failed build dropped and retried; row rewrites (resealing, renames) in batches, each its own transaction, the rows of a batch readable by both releases; `reasonrd migrate --plan` names every statement that takes a lock writes wait on, and the pipeline refuses a release that has one on a table above a size the environment sets.
- **The dispatcher and unknown tenants.** A dispatcher that meets a unit of work of a tenant it does not know stops before it, without moving the shared cursor, until the process that knows the tenant runs it or the rollout ends. The second compatibility check then runs by default, its test tenants shared by both processes.
- **Draining.** On SIGTERM readiness turns false at once, the process waits for the balancer to see it (a setting, 5 s by default), finishes the units of work in flight, then closes; a closed live query tells the app to resubscribe with its last position.
- **The apps.** The web runtime reloads the app's program at the next screen change when the engine's program hash changes (a response header); the app API serves a phone app two releases back (D5), checked by the contract check against those releases' contracts.

## 4. The ways to deploy

- **Kubernetes.** The engine's Deployments get a `preStop` matching the drain and a PodDisruptionBudget; the migration stays a Job before the rollout. Dependencies through their operators' switchovers.
- **Roles with state.** The description gets roles whose instances keep state: each instance has its number, its stable address and its own disk, and is updated one at a time after the previous one is healthy again. Rendered as a StatefulSet in Kubernetes, as one Compose service per instance (`node-1`, `node-2`, `node-3`) with its volume, and as a unit per host on Linux services. The other engine kind's nodes are such roles, its gateways ordinary ones behind the balancer; so that kind runs in all three ways, Compose included (three nodes and two gateways on one host: no single point of failure for a process, though the host itself remains one).
- **Compose.** Its layout is the environment's choice (§2): one instance of each part, updated with a stop, or several — the serving roles behind a proxy in the same project (HAProxy, as on hosts), the dependencies in several instances (PostgreSQL with a replica under Patroni, Keycloak on two, Vault's raft and RustFS on three containers); the play restarts them one at a time, each out of the proxy, its readiness awaited, back in.
- **Linux services.** A balancer role: HAProxy with keepalived for a floating address (decision D3), and a hook for the customer's own balancer; the play's `serial: 1` takes each host out of the balancer before the restart and puts it back after readiness, as plan 0042 §3 already describes.

## 5. Dependencies

- **PostgreSQL, minor.** Patroni's and the operator's switchover; the engine retries a unit of work whose connection the switchover closed (a conflict, as for a deadlock), and its pools reconnect to the new primary.
- **PostgreSQL, major.** A cluster's replicas are physical copies of the primary's files, and the files of two major versions differ: a replica cannot run another major than its primary. So `pg_upgrade` stops the whole cluster however many replicas it has (the primary is upgraded, the replicas are copied again), and replicas alone do not make a major update without a stop. By §2's rule:
  - **one instance** (Compose's simple layout): `pg_upgrade` with its stop, as today (34 s on the pilot);
  - **a cluster** (Patroni, the operator, Compose's layout with a replica): a second cluster of the new major is built beside the running one; PostgreSQL's logical replication, which sends the changed rows rather than the files and so works between majors, copies the data into it and keeps it current while the old cluster still serves; when it has caught up, the engine is switched to the new cluster by its connection (writes wait seconds at most, absorbed by §2's retries) and the old cluster is kept for a rollback until the next backup. This is plan 0042's decision D5 (blue-green for a store's major version). In Kubernetes the operator imports by logical replication; on Linux services and in Compose our role sets up the publication and the subscription.
- **Keycloak, Vault, S3.** Rolling over two or more instances. The engine keeps working while Keycloak restarts (it checks tokens by its cached keys), but sign-ins wait; while Vault restarts, a running process keeps its tenants' keys, but a process that starts (a rolling update's new one) cannot unwrap them. So Compose without a stop needs two instances of Keycloak and three of Vault and RustFS on the host (§2).

## 6. The other engine kind

Placed by the roles with state of §4. Its plan in its private repository: changing the model's program under a running cluster at one journal point, the gateways following it by themselves; versioned message formats (a release reads the previous one, the new format switched on once every node runs the new release); a release check of a cluster of nodes of two releases under load. This plan's §2 is its criterion too.

## 7. The proof

- **The downtime check** (`reasonr-deploy`): the pilot's load (`*.perf.rr` of plan 0017) runs during an update and reports §2's four measures; it fails on the first failed action.
- **In every release of the framework:** the pilot's staging on kind updated from the previous release to the new one under load, with the downtime check, after the two compatibility checks.
- **The monthly drill** of plan 0042 updates a dependency under load as well as restoring.

## 8. The pilot

- **Every update of the pilot's staging under load:** the pilot's own load scenario (riders ordering, drivers accepting, the dispatch board live) runs while each update of §1 is applied, in C1, C3 and C4.
- **A two-step model change in the pilot:** a field of the pilot renamed over two releases, expand then contract, with both releases serving at once in between.
- **A PostgreSQL major update without a stop:** the pilot's staging on a Patroni cluster (C4) and on the operator's (C1) moved to the next major by logical replication while riders order; in Compose's simple layout the stop measured.
- **Compose without a single point of failure:** the pilot's staging in Compose with every part in several instances (C3), updated under load without a failed action.
- **The apps of the previous release:** the pilot's Rider app of the previous release keeps ordering against the new engine.

## 9. Risks

- **Two-step changes slow a model's development.** A rename takes two releases; a feature flag lets the second step wait while the work goes on.
- **Logical replication needs twice the disk** while both clusters run, and the switch is done by the engine's connection, so every client of the database (Keycloak's too) must follow it.
- **Logical replication does not carry everything.** It carries neither sequences nor DDL: the engine's sequences are copied at the switch, and the schema is migrated before the replication starts.
- **A balancer is one more part to run.** It is optional where the customer has one; the collection's own is for those who do not.
- **The downtime check is only as good as its load.** The pilot's scenario covers commands, queries, live queries, timers and external requests; a product's own scenario is its responsibility, the template gives it one.

## 10. Decisions

Taken by the author on 2026-12-15.

| # | Question | Decision |
|---|---|---|
| D1 | What must update without a stop | **An environment without a single point of failure**: every part in several instances updates without a stop; a part in one instance may stop its dependents while it updates (§2) |
| D2 | Compose | **Both layouts**: everything in one instance with a stop, or every part in several instances (the engine's roles with state included) without one |
| D3 | The balancer on hosts | **Our role, HAProxy with keepalived**; the customer's own balancer by a hook |
| D4 | Latency during an update | **p99 at most 2 s** |
| D5 | Phone apps of older releases | **The API serves them 2 releases back** |
| D6 | A two-step model change | **Refused in one release unless behind a flag** (§3) |
| D7 | PostgreSQL's major update | **By the layout (D1)**: `pg_upgrade` with a stop for one instance; a cluster beside, filled by logical replication, for a cluster (§5) |

## 11. Progress

- **2026-12-15, Z1:** the engine drains a stopping process (`drain`, 5 s; `/readyz` 503, answers close their connections); the effect stream waits at a unit of a tenant only another release knows (`port.ErrDeletedTenant` for a tenant the process deleted; up to 15 min otherwise); test mode shares test tenants, and the second compatibility check runs by default from 0.7.8; the core repeats requests and commands on 502–504 or a lost connection, a command with its idempotency key, and opens the live connection again with live screens rereading.
- **2026-12-15, Z2:** PostgreSQL builds an index on a table with rows concurrently after the migration's transaction (an invalid leftover rebuilt, a changed index swapped in by a rename, a unique index's duplicates checked again before its build) and fills new key columns a page at a time after it; the key columns it adds on tables with rows are marked, and `reasonrd migrate --finish` fills them again once the rollout is over. `reasonr check --against` reports a two-step change (E1109: a stored field renamed, or its `@sensitive` changed) and an index over a key new on a stored type (W1104). Found on the way: a new key column on a type with rows is a two-step change (§3), not a safe one as the draft said. Left: `migrate --plan` naming the statements writes wait on; MongoDB's side.
- **2026-12-15, Z6:** every app API answer names its model (`Reasonr-Model`); the core notes a change, the web runtime loads the page again at the next screen, the phone fetches the manifest again. Left: the phone API's window of two releases (the catalogs of the previous releases against the model's apps).
- **2026-12-15, Z3 (code):** Kubernetes gets a PodDisruptionBudget for each role on two replicas or more; hosts get `balancer:` (HAProxy checking `/readyz` each second, retrying a failed connection elsewhere; keepalived's floating address over two hosts), the api role's instances on ports 18081 and on, and the engine's processes restarted one at a time, each ready before the next. Left: roles with state; Compose's dependencies in several instances; the runs in C3 and C4.
- **2026-12-15, Z0 (tool):** `reasonr-deploy probe`: the load of `deploy/probe.yaml` on the environment's real API (a test user's token), repeated as the apps repeat; the failed actions, p50/p99, the longest gap. Left: the pilot's probe and the measurements of §1.
- **2026-12-15, the first runs on the pilot** (C2: the engine in Kubernetes on kind, as C1 renders it; PostgreSQL by Patroni, Vault and RustFS on C4's virtual machines). The probe: the Rider app's account, activity and profile saved as `drill-rider`, 20 actions a second, run from inside the cluster (`--url`, `--sso`: the port forwarded from outside reaches one process). Measured:

  | Update | 0.7.7 | This plan's build |
  |---|---|---|
  | The engine's rolling update (`api` on two replicas, the dispatcher on one) | 4 rollouts: 1 failed action (500 from a stopping process), 4 repeated, p99 0.3 s | 0.7.7 → the build, then 6 rollouts and 3 restarts of the dispatcher, 40 a second: no failed action, at most 1 repeated, p99 0.03–0.4 s |
  | A rollback to 0.7.7 on the migrated schema | — | no failed action |
  | PostgreSQL's switchover (Patroni, two each way) | 80 failed actions a switchover (500) | no failed action, 158 repeated, p99 6.3 s: no primary took writes for 5.5–6 s; with the WAL archive working (below) 41 repeated, **p99 1.4 s** |

  Found and fixed: **a subject key a unit of work created was shared before its commit** (reasonr-engine): when a failed commit dropped a subject's key from a process's cache, a unit created a new key for it, which the commit writes with the data and refuses when a key exists; but the key went to the cache at once, a unit beside took it for the stored one, the commit checks only the key's version, and that unit's values were committed under a key no store keeps — unreadable for good, the effect stream stopped at them. It happened twice under the probe's load during rollouts (the release 0.7.7 has it); the staging rows were sealed again by hand. Found too: one unreadable record stops the effect stream for every consumer. A store unavailable for now (`port.ErrUnavailable`, PostgreSQL's switchover errors) is 503 with `Retry-After`, which the apps repeat. Found in reasonr-deploy: beside Kubernetes (C2) nothing made the backups' bucket the hosts' PostgreSQL archives its WAL to — every archive failed, WAL piled up, no backup was taken, and the stopping primary spent 4 s of a switchover retrying its last archive; the hosts beside Kubernetes now run the backup role (the tenants' exports are not made in C2 yet). Patroni's `loop_wait` (10 s → 2 s) changed nothing.
- **2026-12-15, C4 on the pilot** (three virtual machines from scratch: Patroni, Vault's raft, RustFS on three, Keycloak on two, the engine on two behind HAProxy with keepalived's floating address; the probe on the third host through the address):

  | Update | Result |
  |---|---|
  | 0.7.7 → this plan's build, by the playbook | 2 failed actions: 0.7.7's process failing to read a rider (the shared subject key above) |
  | The build's configuration changed, by the playbook (each process drained, one at a time) | no failed action, none repeated, p99 14 ms |
  | The floating address to the other balancer and back, then Patroni's switchover both ways | no failed action, 72 repeated, p99 1.5 s, the longest gap 1.9 s |

  Found and fixed in reasonr-deploy: Rocky Linux's SELinux kept HAProxy from the engine's ports, so the standby balancer had no server (377 failed actions when the address moved to it) — SELinux is opened and every balancer must reach the engine through itself after a rollout; keepalived by unicast; HAProxy 3.3 refuses one name for a frontend and a backend; RustFS awaited ready (its quorum), not only answering; the engine's Vault token made again when Vault was; the tenants' daily export could not write its directory on Linux services.
- **2026-12-15, C3 on the pilot, the simple layout** (one host; every dependency in one instance; the probe from outside, signing in every 5 s):

  | Update | Result |
  |---|---|
  | 0.7.7 → this plan's build, one api instance | no failed action, 16 repeated, the longest gap 0.9 s |
  | PostgreSQL's container restarted | no failed action, 6 repeated, p99 0.75 s |
  | Keycloak's container restarted (back in 4 s) | no failed action, 46 repeated, p99 3.2 s: the stop of a part in one instance |
  | Vault's container restarted (unsealed after) | nothing seen: the engine keeps its tenant keys |
  | One api instance → two behind HAProxy in the host (a layout change, once) | no failed action, the longest gap 2.8 s |
  | The configuration, then the image, changed with two api instances | no failed action, none repeated, p99 0.1 s |

  Found and fixed in reasonr-deploy: Compose's `up` recreated every changed process at once and the restart that followed took no new image — now `up` recreates nothing and each process whose configuration hash changed is recreated and awaited ready before the next; the processes the project lost are removed; the balancer's play runs after the engine's and its container is awaited running (HAProxy that could not bind had exited unnoticed). A Vault in one container is sealed after the host restarts: nothing unseals it but the playbook.
- **2026-12-15, C3 without a single point of failure** (reasonr-deploy: a Compose dependency takes `instances` — PostgreSQL in two under Patroni with an etcd of three, Vault's raft and RustFS in three, Keycloak in two; each project's HAProxy at the part's usual port sends the clients to the instances that pass their check; an update recreates one changed instance at a time, healthy before the next, PostgreSQL's replicas first, then a switchover, then the former leader). On the pilot's host, under the probe:

  | Update | Result |
  |---|---|
  | PostgreSQL's image (Patroni's pin changed) | no failed action, 5–14 repeated, **p99 2.2–2.4 s**: writes wait for the switchover |
  | Vault 2.2.1 → 2.2.2 | no failed action, none repeated, p99 0.2 s |
  | Keycloak's configuration | no failed action, none repeated, **p99 2.0 s** (sign-ins every 5 s) |
  | RustFS 1.0.7 → 1.0.6 → 1.0.7 | no failed action, none repeated, p99 0.04–0.12 s |
  | A bad update (Keycloak 26.5.2 → 26.5.1, which refuses the newer schema) | stopped at the first instance, the second serving: no failed action |
  | A run with nothing changed | nothing recreated |

  Found and fixed: an image built again under its tag (a PostgreSQL minor) never reached the containers — its id is in their labels now; Compose hashes a service with `depends_on` apart from its container's label, so such services were recreated on every run; `compose up --wait` takes a container restarting in a loop for one coming up — the role checks each instance's health itself and stops there. Left: PostgreSQL's switchover and Keycloak's change at the edge of D4's 2 s; WAL archived before the backups' bucket exists fails until it does (both layouts); a layout changed between one instance and several is a new installation (its data moved by the backups' restore); the restore and the drill of several instances.
- **2026-12-15, C1 on the pilot** (kind, Argo CD from a GitOps repository). The table of §1 was wrong for Kubernetes: reasonr-deploy placed every dependency in one instance (CloudNativePG, Keycloak, RustFS, Vault standalone). Now `instances` holds there too: CloudNativePG's cluster of n with its primary switched over to an updated replica (not restarted in place), Keycloak's n, RustFS one distributed store of n pods, Vault a raft cluster of n updated a pod at a time (the chart's `OnDelete` left a new version waiting) with its keeper unsealing every pod. And the engine waits out a switchover: a request the store answers unavailable for now is repeated every 100 ms for up to 3 s before the 503 (a query always, a command with its idempotency key only). Under the probe:

  | Update | Result |
  |---|---|
  | The engine's image through GitOps (the migration Job, then the rolling update) | no failed action, none repeated, p99 1.1 s |
  | RustFS 1.0.7 → 1.0.6 through GitOps | no failed action, none repeated, p99 0.04 s |
  | Vault's and Keycloak's pods updated one at a time | no failed action, none repeated, p99 0.05–0.1 s |
  | CloudNativePG's rolling update with a switchover | no failed action; 18 repeated and p99 2.6 s before the engine waited, 1–2 repeated and **p99 1.5–2.4 s** after: the switchover's own window on a one-node kind |

  Left: the primary's switchover at the edge of D4 (its window, 1.5 s on C4's hosts, up to 2.4 s on kind); CloudNativePG's native Barman Cloud backups are deprecated (removed in 1.32: its plugin next).
- **2026-12-15, Z2: what a migration blocks.** `reasonrd migrate --plan` now gives each statement the tables whose writes wait from it until the migration commits (reads too under the strongest lock) and their size, by PostgreSQL's own record of the transaction's locks, and lists apart what runs after the transaction without such a lock (indexes built concurrently, new key columns filled); `--refuse-rows N` exits 1 on a lock over a bigger table, and `engine.migration.refuseRows` in an environment runs that plan before every migration (Kubernetes: the migration Job's init container; Compose and Linux services: a task before it). Found by it: every migration ran the system tables' DDL in its transaction, and every process at its start — "if not exists" statements that take the strongest lock of rt_outbox, which every commit writes, even when nothing is missing — and every migration altered every personal table the same way; so any migration, a change of nothing included, stopped every write for its time. The system DDL now runs once per change of it, a personal table is altered only when its columns are missing, a migration's lock waits at most 2 s before the migration runs again. The engine's update through GitOps on C1, its migration Job included: p99 1.1 s before, 38 ms after. MongoDB: `FinishKeys`, its key fields recomputed a page of documents at a time (its index builds lock only at their start and end).
- **2026-12-15, Z6: the phone apps of two releases back (D5).** An app draws the engine's screens with the implementations of the primitives it was built with, and a phone keeps it until its store updates it. `reasonr check --against-ui` compares the model's primitives with a release's UI (`reasonr build --dump-ui`): a primitive keeps its binding and each parameter it reads with its kind, type and presence (E1110); a new primitive, a new parameter with a default, a primitive gone are no break. The compatibility checks of a release (reasonr-deploy `ci/compat.sh`) run it against the model's two release tags before; on the pilot's model, 0.7.6's and 0.7.7's 71 primitives, nothing broken. Left: the done criterion's run — the previous release's Rider app on a phone ordering against the new engine — needs the Android SDK and the simulators removed from this machine on 2026-12-15.

## 12. Stages

| Stage | Result | Done when |
|---|---|---|
| **Z0. The measure** | The downtime check; the table of §1 measured | Every cell of §1 measured on the pilot in C1, C3 and C4, the stops in seconds |
| **Z1. The engine's rolling update** | Draining, retries in the apps, the dispatcher and unknown tenants, the second compatibility check by default with shared tenants | A release of the pilot's engine rolled out in C1 under load with no failed action |
| **Z2. Migrations** | Indexes `concurrently`, batched rewrites, `migrate --plan` naming blocking statements, the rollout safety in `reasonr check` | A pilot release adding an index on its biggest table and a two-step rename, both under load without a failed action |
| **Z3. The ways** | Roles with state in the description and the three renderers; Compose's layout without a single point of failure (the proxy, several instances of each part); the balancer role; Kubernetes' `preStop` and budget | The same release rolled out in C3 (both layouts) and C4 under load without a failed action, the stop of C3's simple layout measured |
| **Z4. Dependencies** | Switchovers with the engine's retries, PostgreSQL's major by a cluster beside filled by logical replication, Keycloak, Vault and S3 rolling | The pilot's staging moved to the next PostgreSQL major and its other dependencies updated under load without a failed action, in C1, C4 and C3's layout without a single point of failure |
| **Z5. The other engine kind** | Its own plan's stages; its nodes and gateways placed by Z3's roles with state | A cluster of three nodes and two gateways in each way, Compose included; a model's and the engine's release on it under load without a failed action |
| **Z6. The apps** | The web app's reload, the phone API's window | The previous release's Rider app on a phone orders against the new engine |
| **Z7. In every release** | The update under load in the framework's release and in the monthly drill | 0.7.x released with the downtime check green |
