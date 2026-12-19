# Plan: delivery — environments, the pipeline, dependencies, backups

| | |
|---|---|
| **Basis** | The author's request of 2026-12-12: automate deploying an environment and the whole delivery of a product on ReasonR (the build, the tests in different configurations, updating the software itself), how the dependencies are deployed and updated (PostgreSQL, MongoDB, S3, ClickHouse and the rest), and the backup strategy. On 2026-12-13 the author asked for three ways to deploy (Kubernetes with GitOps, an Ansible collection with Docker Compose, an Ansible collection with Linux services) for the product and every dependency, their combinations, and products hosted on GitLab as well as GitHub; the decisions of §11 taken the same day |
| **Status** | Accepted 2026-12-13, done 2026-12-15 |
| **Repositories** | `reasonr-deploy` (new: the description's schema, the chart, the Ansible collection, the CI pipelines), `reasonr-engine` (the engine's operations, the S3 files adapter), `reasonr-dist` (the artifact's second format), `reasonr-compiler` (the template), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

A product on ReasonR is four parts: the model, the integrations, the interface and the platform (`reasonr new` makes them, each with its CI). The pieces of delivery exist one by one:

| There is | Where |
|---|---|
| The platform's image: the engine from its manifest, the interface's build, the configurations | `reasonr-build`, the platform's `src/Dockerfile` |
| The configuration checked against the model before a start | `reasonrd check --config` |
| The schema migrated from the model's difference, at start or by `reasonrd migrate`; manual migrations in the language | RFC §32 |
| Incompatible changes stopped in CI: the schema against the released one, the API contract | `reasonr check --against`, `reasonr api` |
| The tests on `memory`, `api`, `web`, `mcp`, on any configuration (`--config`) | `reasonrd test` |
| The sign-in's realm made from the model; Keycloak's manifests | `reasonr-auth realm`, the pilot's `deploy/keycloak` |
| Metrics and structured logs | `telemetry` in `engine.yaml` |
| The forget journal and its replay | `crypto.forget_log`, `reasonrd sensitive replay` |

RFC §32 also specifies an export and an import of a canonical format (NDJSON of the snapshots, the timers, the schema's version, the wrapped keys, the events if kept), but the engine has no command for them yet. `files` is a directory: there is no S3 adapter.

What is missing is the line from a commit to production and back: environments declared rather than built by hand, the tests over the configurations production uses, a promotion of one artifact, the dependencies' life cycle, updating the framework itself, and backups that are restored on a schedule. The pilot was deployed once by hand (Keycloak on kind, 2026-12-09); nothing of it repeats.

## 2. Principles

1. **Declared, in git.** An environment is files in the platform's repository. A change is a commit with a review; it is applied by a controller (Argo CD) or by a run on the merge (Ansible), and a scheduled check reports any drift between the files and what runs. Nobody changes production by hand.
2. **One description, three ways to deploy.** The same description of an environment is rendered as Kubernetes objects, as Compose projects placed by Ansible, or as Linux services placed by Ansible. A way to deploy is a renderer, not a second product.
3. **One build, promoted.** A release is built once; the same image digest and the same archive hash go through staging to production. An environment differs only by its configuration and its secrets.
4. **The model's checks are the gates.** What the compiler and the tests can stop never reaches an environment: the schema's compatibility, the API contract, the sensitive data, the configuration against the model.
5. **The parts release apart, compatibly.** The model changes daily, the platform monthly, the framework with its releases. Each pins the others' versions, and a bot moves the pins.
6. **A backup is what was restored.** Every backup has a scheduled restore that runs the tests on the restored data.
7. **No forge is required.** Everything a product needs works from GitHub and from GitLab (gitlab.com or a customer's own): the pipelines, GitOps, the pin bot, the registry.

## 3. The description and the three ways to deploy

### 3.1. The environment

```text
deploy/
  defaults.yaml               what every environment shares
  environments/
    preview/                  per pull request (the software factory's F3): a demo tenant, an ephemeral realm
    staging/
    production/
      environment.yaml        the way to deploy, the artifact, the roles' replicas, each dependency's placement, the domains, the tenants
      engine.yaml             the engine's configuration (checked by reasonrd check in CI)
      secrets.yaml            references to the secrets' store, never values
      inventory.yaml          the hosts, for the Ansible ways
```

```yaml
# environment.yaml
deploy: compose               # kubernetes | compose | systemd
artifact: { image: ghcr.io/acme/acme-app@sha256:…, archive: acme-app-1.4.2-linux-amd64.tar.gz, sha256: … }
engine:
  roles: { api: 3, "timers,dispatch": 2 }
dependencies:                 # only what the platform's manifest uses
  postgres: { placement: systemd, version: "18", hosts: [db1, db2, db3] }
  keycloak: { placement: compose, version: "26.5" }
  vault:    { placement: managed, connection: vault-prod }
  s3:       { placement: compose, server: rustfs }
```

**The set of dependencies is the manifest's.** The platform's `components.yaml` and `engine.yaml` already name the adapters a product uses: PostgreSQL without Kafka means no Kafka is deployed in any way. `reasonr-deploy check` refuses a description that misses a dependency the manifest needs or deploys one it does not.

### 3.2. Connections

A dependency, placed in any way, produces a **connection**: the addresses, the CA, a reference to the secret with its credentials. The engine, the integrations and Keycloak consume connections, never a placement. So the placements are independent of each other: an engine in Kubernetes takes PostgreSQL on virtual machines the same way it takes a managed one, and any combination works by construction. A managed dependency is only a connection, declared by hand.

### 3.3. The ways

| | Kubernetes + GitOps | Ansible + Docker Compose | Ansible + Linux services |
|---|---|---|---|
| **For** | a cloud, a customer with a cluster | a small customer: one or two hosts, a quick staging | a customer whose hosts take no containers (banks, the public sector, certified Linux distributions) |
| **The engine** | a chart: the roles as Deployments, the migration as a Job before the rollout, the probes, the metrics' scrape | a Compose project per host, the migration as a one-off task | `reasonrd` from the archive as systemd units per role, the migration run once |
| **Dependencies** | operators (§6) | the official images in Compose projects | the distribution's or the vendor's packages, roles per dependency (§6) |
| **Applied by** | Argo CD from `deploy/` | Ansible run by the pipeline on the merge; `--check --diff` on a schedule for the drift | the same |
| **Rolling update** | the controllers | `serial: 1`, out of the balancer, the readiness awaited, back in | the same |
| **High availability** | the cluster and the operators | none for the dependencies on one host; the engine on two hosts behind a balancer | Patroni for PostgreSQL, a MongoDB replica set, ClickHouse Keeper, Kafka with KRaft, Vault's raft |
| **Tested on** | kind | a Lima virtual machine with Docker | three Lima virtual machines: Debian 13 and Rocky Linux 10 |

**One collection.** `reasonr.platform` is one Ansible collection with a role per part (`engine`, `postgres`, `mongodb`, `s3`, `clickhouse`, `kafka`, `keycloak`, `vault`, `backup`, `monitoring`), each with `mode: compose | systemd`. Where a mature role exists it is wrapped, not rewritten: autobase for PostgreSQL with Patroni. The engine, Keycloak's realm and the backups are our own roles.

**The artifact in two formats.** The release build (`reasonr-build`) makes, from one build:
- the image `<name>-app:<version>`: the platform's image plus the model's program (`reasonr build -o`) as one layer;
- the archive `<name>-app-<version>-linux-<arch>.tar.gz`: `reasonrd`, the program, the interface's build, the configurations, the systemd units; deb and rpm packages from it later (nfpm).

The release's manifest names both by hash, and an environment names the one its way uses. Until the engine starts from a built program (roadmap §2 item 5, [plan 0052](0052-performance-at-scale.md)), both carry the model's sources and the engine compiles them at start.

## 4. Combinations

Every part (the engine, each dependency) has a placement: `kubernetes`, `compose`, `systemd` or `managed`. Connections make any combination work; what is promised is what is tested:

| The engine \ a dependency | in Kubernetes | Compose | systemd | managed |
|---|---|---|---|---|
| **Kubernetes** | supported, tested (C1) | — | supported, tested (C2) | supported |
| **Compose** | not supported | supported, tested (C3) | supported | supported |
| **systemd** | not supported | supported | supported, tested (C4) | supported |

The tests go by layers, not by the whole matrix:
1. **Each role in each mode alone** — Molecule for the Ansible roles, kind for the chart.
2. **The engine against each version of each dependency** — the adapters' conformance tests, already in the framework's CI.
3. **Four reference combinations end to end**, each with the pilot:
   - **C1** — everything in Kubernetes on operators;
   - **C2** — the engine in Kubernetes, the dependencies on virtual machines as Linux services;
   - **C3** — Compose on one host;
   - **C4** — everything as Linux services on three virtual machines, highly available.

A combination outside them works but is not promised. The local machine runs one reference combination at a time.

## 5. The pipeline

The pipelines are published by `reasonr-deploy` for both forges: reusable workflows for GitHub Actions, CI/CD components for GitLab (and `include: remote` for an instance without the catalog). The template's CI calls them: `reasonr new --ci github|gitlab`.

| When | What runs | Gate |
|---|---|---|
| **A pull request**, in the part it changes | the model: `fmt --check`, `check` (schema against the released one, the API contract, the sensitive data), the affected tests (`--affected`) on `memory` and `api`; the integrations: their tests, one on `reasonrd dev` with the model; the interface: the interfaces against the model, the typecheck, the tests; the platform: the image, `reasonrd check --config` of every environment against the model, `reasonr-deploy check` of every description | all green; a preview environment with its URL |
| **main** of any part | the full matrix below; the image and the archive signed, with their SBOM | green; the artifact pushed by digest |
| **A release** | the artifact promoted to staging by a merge request to `deploy/`; the smoke tests and the load baseline (`*.perf.rr` against the last release) on staging; a manual run of the acceptance tests (the manual driver) when the release says so | a person approves the promotion to production |
| **Production** | Argo CD or the Ansible run applies; the migration first; the rollout by role; the health checks; an automatic rollback when the health fails | — |

**The test matrix** is declared once, in the platform, and runs on main and on every release:

| Axis | Values |
|---|---|
| Driver | `memory`, `api`, `web`, `mcp`, `mobile` (plan 0044) |
| Configuration | the engine kinds the product uses × the stores it uses (PostgreSQL, MongoDB), each at every version production may run (§6) |
| Model | the base and each tenant's extension |
| Coverage | `--coverage ui,transitions,model`, the uncovered listed |

A configuration's dependencies start as service containers for the run, so a developer runs the same matrix locally (`make matrix`). Large models shard the tests over the test workers (plan 0018).

**Preview environments** are a Compose project per pull request on a preview host until the Kubernetes way exists, then a namespace per pull request.

**The compatibility of two versions at once.** During a rollout the old and the new engines run together on the migrated schema. Two checks guard it on every release:
1. the previous release's tests pass on a database migrated to the new release's schema (expand before contract: a removed field is removed one release after nothing reads it);
2. a mixed rollout test: old and new instances serve one tenant while the tests run.

## 6. Dependencies

| Dependency | Holds | Managed | Kubernetes (operator) | Compose and Linux services | Updating |
|---|---|---|---|---|---|
| **PostgreSQL** | the state, projections, the event store, the outbox, the flags; Keycloak's database | RDS, Cloud SQL, Azure | CloudNativePG | the official image; the PGDG packages with Patroni (autobase), Barman Cloud | minor: rolling; major: `pg_upgrade` into a new cluster as the environment's version moves, the old cluster kept for the rollback (autobase's own on Linux services) |
| **MongoDB** | the same, for products on MongoDB | Atlas | Percona Operator for MongoDB | the official image; the vendor's packages as a replica set | rolling over the replica set; `featureCompatibilityVersion` raised one release later |
| **S3** | uploaded files, the backups | S3, GCS, Azure Blob | the RustFS chart | RustFS: the image; the binary as a systemd unit | rolling; versioning, replication to another site, object lock on the backups' bucket |
| **ClickHouse** | analytics, the wide event table (roadmap item 20): not authoritative, rebuilt from the event store | ClickHouse Cloud | the Altinity operator | the official image; the packages with ClickHouse Keeper | rolling over replicas; a rebuild from events if a migration breaks |
| **Kafka** | the bus, a context's reactions across processes | MSK, Confluent | Strimzi | the official image; the Apache archive with KRaft | rolling; the topics' schema from the model's events |
| **Keycloak** | people, the systems' service accounts, agents | — | the Keycloak operator | the official image; the Quarkus distribution as a systemd unit | the realm from the model (`reasonr-auth realm`) applied by a job; Keycloak's own updates rolling |
| **Vault** | the KMS master key | cloud KMS | its chart on raft, kept initialised, unsealed and set up by a keeper | the image; the binary with raft storage | rolling; the key never leaves it. The adapter is also tested on OpenBao, Vault's open fork (Vault is under the BSL) |

**On S3 on premises:** RustFS (Apache 2.0, generally available since September 2026) has the versioning, object lock and replication the backups need; Garage has neither versioning nor object lock (versioning is planned for 2027); MinIO's community edition is in maintenance mode. The adapter speaks plain S3, so a customer's own S3 serves as well.

**A support matrix per release.** Each ReasonR release names the versions of each dependency it is tested with; the adapters' conformance tests run on each of them in the framework's CI, and the product's matrix (§5) runs on the versions its environments use. A dependency's update is a merge request to `environment.yaml`: the matrix runs with the new version first, then staging takes it, then production.

**What this plan adds to the engine:**
- a files adapter on S3 (today `files` is a directory), with signed links as now;
- readiness that says what is missing (the store, the KMS, the bus), for the probes and the Ansible roles' waits;
- `reasonrd migrate --plan`: what a migration will do and how long it may take, for the release's review;
- `reasonrd export` and `reasonrd import` of RFC §32's canonical format, the whole store or one tenant: the logical backups of §8 and the change of an engine kind of §7 need them;
- `reasonrd verify`: a consistency check of a store, each synchronous projection and uniqueness index against the entities, for the drill of §8.

## 7. Updating the software

| What | How |
|---|---|
| **The model** | daily, through the pipeline; a risky change behind a feature flag, rolled out by tenant (`reasonrd feature`) |
| **The integrations, the interface** | their own images and builds, pinned by the platform; the interface's build is in the platform's artifact |
| **The platform** | its artifact rebuilt on a change of the manifest or the configuration; the same promotion |
| **The framework** (the compiler, the engine, the adapters, the web and mobile packages) | Renovate with a ReasonR preset (on GitHub and on GitLab) opens one merge request per part moving every pin of a ReasonR release together (`reasonr`, `reasonrd`, `reasonr-build`, the manifest, the npm packages, `reasonr.yaml`'s modules); the matrix decides; the release notes name what each pin changes, and `reasonr fmt --migrate` rewrites the syntax a release replaces |
| **The engine's own tables** (`rt_*`) | migrated by the engine at start, compatible with the previous release during a rollout (§5) |
| **An engine kind's change** (stateless to another) | not a rolling update: an export and an import into a new environment, a switch of the traffic, the old one kept for the rollback |
| **The way to deploy** (Compose to Kubernetes, say) | the same: a new environment from the same description with another `deploy:`, the data moved by the store's replication or by an export and an import, a switch |

## 8. Backups

**What is backed up, and what is not:**

| Data | Backed up | Why |
|---|---|---|
| The main store: entities, timers, the outbox, uniqueness, the wrapped keys of sensitive data | continuously | the system of record |
| The event store, the audit store | continuously | history; the debugging tools (roadmap §2 item 4, [plan 0051](0051-debugging.md)) read it |
| The forget journal | continuously, kept longest | replayed after every restore |
| Uploaded files | S3 versioning and replication | — |
| The KMS master key | Vault's snapshots, and the unseal keys apart, offline | without it every sensitive value is lost |
| Keycloak's database | continuously | people's accounts |
| The platform's repository | git | the environments are rebuilt from it |
| Asynchronous projections, ClickHouse | no | recomputed: a fill migration, a rebuild from events |

**How, by the way to deploy:**

| | Kubernetes | Compose and Linux services |
|---|---|---|
| PostgreSQL | Barman Cloud through CloudNativePG: WAL archiving and base backups to S3, point-in-time recovery | Barman Cloud to S3, the base backup on a systemd timer, point-in-time recovery: one format in every way (pgBackRest takes no plain-HTTP S3) |
| MongoDB | Percona Backup for MongoDB with the oplog | the same, as a systemd service |
| Vault | snapshots by a CronJob | snapshots by a timer |
| S3 | versioning, replication to another site, object lock on the backups' bucket, so a stolen credential cannot delete them | the same |

**Logical backups** in every way: a daily `reasonrd export` per tenant (the canonical NDJSON). They restore one tenant without touching the others, survive a change of store, engine kind or way to deploy, and are what a customer leaving takes with them.

**Restoring keeps three rules**, by one restore tool (`reasonr-deploy restore`) the same in every way:
1. **Every store to one point in time.** The effect stream between the stores is delivered at least once and idempotently by position, so the event store and the projections converge on the main store's point; a store restored to a later point than the main one is an error the restore tool refuses.
2. **The forget journal is replayed.** A restore brings back the keys of subjects forgotten since the backup; `reasonrd sensitive replay` from the journal, restored to its latest point and not to the backup's, forgets them again before any traffic comes in. A restore that skips it is not finished.
3. **Old backups age out.** The retention is bounded (30 days of point-in-time, 12 monthly logical backups, by default), so a forgotten subject does not live on in a backup beyond what the product promises.

**Targets** (defaults, per environment in `environment.yaml`): RPO 5 minutes, RTO 1 hour for production; a tenant's restore from its logical backup in 4 hours.

**The drill.** Every month, and after a change of the backup's configuration, a job restores production's backups into a scratch environment, replays the forget journal, runs the smoke and acceptance tests and `reasonrd verify` on the restored data, measures the RTO, and deletes the environment. A failed drill is an incident.

## 9. The pilot

Every roadmap item adds to the pilot. This one gives it:
- **environments**: `deploy/` in `pilot-platform` with staging in each reference combination (C1–C4), brought up locally one at a time, and a preview environment per pull request;
- **the drivers' documents on S3**: the pilot's driver files move from the directory to RustFS through the new adapter;
- **the release notes published by the deployment**: after each rollout the deployment calls the `Releases` context's `Publish` (plan 0043, §7.1), so the Office app's "what's new" shows what each environment runs;
- **feature rollouts by tenant** in staging: a pilot feature behind a flag switched on for one city's tenant first;
- **the drill on its data**: a restore of staging with a rider forgotten after the backup staying forgotten, the acceptance tests and `reasonrd verify` green on the restored data;
- **GitLab**: the pilot's platform mirrored to a local GitLab, its pipeline run from the GitLab components, to prove a product needs no GitHub.

## 10. Risks

- **The renderers become three products.** The description and the connections are one schema with one checker; a feature is added to the description first, and a renderer that lacks it fails the check rather than ignoring it.
- **The chart or the roles become a second engine configuration.** They only place the engine; `engine.yaml` stays the one source of the engine's settings, checked against the model.
- **The matrix grows too slow.** Its axes are the product's own: the stores and the kinds its environments use, not every one; the affected tests on pull requests; workers for the rest.
- **Operators and Patroni are skills a customer lacks.** The managed path stays first; the operated paths come with the runbooks the drills exercise.
- **Ansible applies only when it runs.** The scheduled drift check makes a manual change visible; a drift is an incident.
- **A restore that brings back forgotten people.** Rule 2 of §8, and the drill checks it with a subject forgotten after the backup.
- **A Patroni cluster spans one distribution.** Its replicas are physical copies, which another distribution's collation (glibc) corrupts, and autobase's major update copies the data directory to the replicas at the same path: `reasonr-deploy check` refuses a cluster over distributions (C4 keeps Rocky for the other parts).
- **Argo CD leaves EndpointSlices out** (its default resource exclusions): in C2 the parts on hosts keep their Services in the GitOps repository and their addresses beside it, applied after the playbook.
- **C2's parts on hosts are not backed up yet.** The backups' role runs where the engine is a Linux service or in Compose, and the cluster's backups where the dependencies are in it; a combination's hosts need the role too.
- **CloudNativePG drops its in-tree Barman Cloud in 1.32.** The backups move to the Barman Cloud Plugin, which needs cert-manager, before the operator is updated past 1.31.
- **RustFS is young.** It is generally available only since September 2026; the backups' bucket is copied to a second site, and the adapter's conformance tests run on RustFS and on S3 itself.

## 11. Decisions

Taken by the author on 2026-12-13.

| # | Question | Decision |
|---|---|---|
| D1 | Where products run | **Three ways from one description**: Kubernetes with GitOps, an Ansible collection with Docker Compose, an Ansible collection with Linux services; the parts joined only by connections; built in the order Compose, Kubernetes, Linux services |
| D2 | How environments are applied | **Argo CD for Kubernetes; for Ansible a run by the pipeline on the merge**, with a scheduled drift check |
| D3 | Dependencies | **Managed in a cloud, operators in Kubernetes, Ansible roles on virtual machines**; mature roles wrapped (autobase for PostgreSQL), our own for the engine, Keycloak's realm and the backups |
| D4 | The release artifact | **One build, two formats**: the app image and the archive for Linux services (deb and rpm later), both by hash in the release's manifest |
| D5 | The rollout | **Rolling, migrations first, expand before contract**; blue-green only for a kind's change, a store's major version or a change of the way to deploy |
| D6 | Files and S3 on premises | **An S3 files adapter; RustFS on premises** |
| D7 | The pipeline's code | **Published by `reasonr-deploy` for GitHub Actions and GitLab CI**, called by the template's CI (`reasonr new --ci`) |
| D8 | The backup targets | **RPO 5 min, RTO 1 h, a monthly drill** |
| D9 | The pin bot | **Renovate with a ReasonR preset**, on GitHub and on GitLab |
| D10 | Secrets | **Vault: External Secrets in Kubernetes, lookups in Ansible**, ansible-vault only to bootstrap; the adapter also tested on OpenBao |
| D11 | The distributions for Linux services | **Debian 13 and Rocky Linux 10**; Astra Linux and RED OS when a customer needs them |
| D12 | What the pilot gains | **§9** |
| G1 | GitLab | **Products on GitLab**: the template's CI, the pipeline components, GitOps, the pin bot, npm trusted publishing; the framework itself stays on GitHub |
| G2 | Where GitLab is tested | **A local GitLab CE with a runner in Docker**, one reference combination at a time (built: GitLab CE in a Lima virtual machine, a shell runner on the host, so its jobs reach kind) |

## 12. Stages

| Stage | Result | Done when |
|---|---|---|
| **P0. The description** (done 2026-12-13) | `reasonr-deploy`: the schema of `environment.yaml`, connections, `reasonr-deploy check` against the platform's manifest; the archive as the artifact's second format; readiness in the engine; the template's platform gets `deploy/` | `reasonr new` makes a `deploy/` that `reasonr-deploy check` passes; the pilot's `deploy/` is described |
| **P1. Compose** (done 2026-12-13) | The collection's roles in the compose mode: the engine, PostgreSQL, Keycloak with the realm, Vault, RustFS; the drift check | The pilot's staging comes up on a Lima virtual machine from its description alone (C3) |
| **P2. S3 files** (done 2026-12-13) | The engine's S3 files adapter, its conformance tests on RustFS | The pilot's drivers' documents are on RustFS |
| **P3. The pipeline** (done 2026-12-14) | The GitHub workflows and the GitLab components: the pull request's checks with a preview environment, main's matrix, the signed artifact, the promotion by a merge request, the release published to the `Releases` context; `reasonr new --ci gitlab` | A pilot model change reaches staging with no step by hand, from GitHub and from a local GitLab (from the local GitLab 2026-12-14: a model's tag, its merge request to the platform with a preview, merged once green, staging-k8s serving the new query; GitHub's workflows the same scripts, run once the repositories are pushed) |
| **P4. Kubernetes** (done 2026-12-14) | The chart, Argo CD, the operators of §6 | The pilot's staging on kind through Argo CD (C1) (2026-12-14: CloudNativePG, the Keycloak operator, Vault, RustFS, the engine by role; the secrets never in the GitOps repository) |
| **P5. Linux services** (done 2026-12-15) | The collection's roles in the systemd mode, Patroni through autobase, the HA dependencies | The pilot's staging on three Lima virtual machines, Debian and Rocky (C4); the engine on kind with them (C2) (C4 2026-12-14: Patroni with a replica on the two Debian hosts and etcd on all three, Vault's raft on three, RustFS distributed, Keycloak on two, the engine's units from the archive on two; C2 2026-12-15: the engine and Keycloak on kind through Argo CD, PostgreSQL, Vault and RustFS on the same machines, a rider signed up through Keycloak with the phone encrypted by Vault) |
| **P6. Dependencies' life cycle** (done 2026-12-14) | The support matrix in the framework's CI; `reasonrd migrate --plan`; the update runbooks as jobs and playbooks; the adapter on OpenBao | PostgreSQL's major update done on the pilot's staging by the runbook, in C3 and C4 (C3 2026-12-14: 18 to 19 in 34 s by the environment's version, the data and the KMS's keys intact; C4: the same by autobase's `pg_upgrade`, the whole apply 3 min 28 s; the matrix: PostgreSQL 17–19, Vault and OpenBao 2.7) |
| **P7. Updating the framework** (done 2026-12-14) | The Renovate preset; the two compatibility checks of §5 | A ReasonR release reaches the pilot's staging through Renovate's merge requests (on the local GitLab 2026-12-14: one merge request moving every pin, merged once green, deployed; the old release's 681 tests pass on the schema the new one migrated) |
| **P8. Backups** (done 2026-12-14) | `reasonrd export`, `import` and `verify`; the backups of §8 in every way; `reasonr-deploy restore` keeping its three rules; the monthly drill | The first drill restores the pilot's staging within the RTO, with a forgotten rider staying forgotten, in C1, C3 and C4 (C1: 1 min 27 s; C3: 12 s; C4: 11 s, the cluster beside recovered by Barman Cloud from the Patroni cluster's archive; Vault's snapshot restored and its KMS key read in each) |

ClickHouse joins with roadmap item 20. P0–P3 come before the software factory's preview environments (plan 0038, F3), which reuse them.
