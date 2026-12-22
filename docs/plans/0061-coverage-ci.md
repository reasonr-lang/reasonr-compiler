# Plan: coverage, badges and a faster release

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 15. The author (2026-12-21): coverage, test count and job status shown on GitHub; a coverage threshold for a release, not as a metric for its own sake but to find the missing tests and the functionality nobody needs; a release that takes much less than now; a self-hosted runner on a Mac mini |
| **Status** | Approved by the author on 2026-12-21: 80 % per repository with the exceptions of §2.3; the public repositories stay on GitHub's runners; the runner on the author's Mac mini, on macOS itself, its services in Docker. The same day: no Codecov (it refused the organization), the numbers in JSON files of our own for shields.io (§2.2); the Mac mini is the machine the framework is built on now (§2.5). Built together with plans 0057–0060 and 0062–0063, released with them as 0.8.0 |
| **Repositories** | every repository with code; `reasonr-release` (the gate, the candidates by what changed, its workflow on the Mac mini) |

---

## 1. What there is

**Coverage measured on 2026-12-21** (unit tests, each module's root, no external services):

| Go | | TypeScript | statements / branches |
|---|---|---|---|
| compiler | 61.7 % | `reasonr-web` (177 tests) | 77.8 % / 65.7 % |
| engine | 41.5 % | `reasonr-mobile` (41 tests) | 82.7 % / 68.0 % |
| other engine kind | 64.9 % | | |
| deploy | 57.9 % | | |
| stateless | 44.8 % | | |
| release | 31.2 % | | |
| PostgreSQL | 80.9 % with a database, 0.7 % without | | |
| MongoDB, Kafka, ClickHouse | 0–2 % without their services | | |
| web and mobile drivers | 8 %, 16 % | | |

- The engine's number is low because most of its code runs under the stores' conformance suites, the distribution's end-to-end tests and the pilot's runs, which a unit measurement does not see.
- MongoDB, Kafka and ClickHouse run the shared conformance suites when their services are there, as PostgreSQL does, but have few tests of their own (PostgreSQL: 23 beyond the suites).
- One flaky test showed under the measurement's load (the web runtime's "opens a screen with data, labels and visibility").

**The release of 0.7.11** took five runs of the release workflow (about 3 h 40 min): each candidate ran every public repository's CI again, about 15 minutes on its longest path, then the whole run. The slow parts of the candidates' CI:

| Repository | Total | Slow part |
|---|---|---|
| compiler | 9 min | short fuzzing, 6 min |
| mobile | 9 min | the Android emulator: the template and Appium built 6 min, the tests 2 min |
| distribution | 7 min | the tests 2.7 min, the official build 1.7 min |
| engine | 5 min | the tests 2.4 min, fuzzing 1 min |

The private repositories have no CI (paid minutes): their checks are the pre-commit hooks, and the release workflow runs on GitHub's paid runner.

## 2. Design

### 2.1 Honest coverage

- **Integration coverage:** `reasonrd` and `reasonr` built with `go build -cover`; the distribution's end-to-end tests, the conformance suites and the pilot's runs (memory, API, PostgreSQL, the web) write `GOCOVERDIR`; `go tool covdata` merges them with the unit profiles per module. The drivers' coverage comes from the pilot's runs through the UI.
- **The stores' own tests:** MongoDB, Kafka and ClickHouse get tests of their own as PostgreSQL has (their errors' classification, reconnection, their specific options), run with their services in CI.
- **The model's coverage** (`reasonrd test --coverage ui,transitions,model,branches`) written as JSON too (its totals and each kind's share), beside its report.
- **TypeScript:** Vitest and Jest with coverage over every source file, not only the imported ones.

### 2.2 The numbers and the badges

No service: each repository's CI writes its numbers as JSON, kept in one public place.

- **The tool:** `reasonr-site`'s `cmd/status` (public, so every public repository's CI can run it with `go run …@<tag>`). It reads Go's merged profile, Vitest's and Jest's `json-summary`, the model's JSON and the tests' results (`go test -json`, Vitest's and Jest's JSON reporters), and writes per repository:
  - `coverage.json`, `tests.json`, `model.json`: [shields.io's endpoint format](https://shields.io/badges/endpoint-badge) (`label`, `message`, `color` by the target of §2.3);
  - `summary.json`: the totals, each package's share, the test count, the failed and the retried tests, the commit.
- **Where:** the branch `status` of `reasonr-site`, a folder per repository, written by a repository's CI on `main` only, with the release's GitHub App token restricted to `reasonr-site`. The private repositories' CI (on the Mac mini, §2.5) writes there too, so their badges show although their repositories are private; the numbers say nothing a public page may not.
- **On a pull request** the tool compares with `main`'s `summary.json`: a drop of the total refused, **90 % on the changed lines** (the profile against `git diff` from the base), the uncovered changed lines listed in the job's summary.
- **Flaky tests:** `summary.json` keeps the last 30 runs on `main`; a test that failed in one of them and passed with no change to its package is listed as flaky on the status page.
- **The badges** in each README, through shields.io's endpoint over the raw file of `status`: the CI status (GitHub's own), the coverage, the number of tests, the release, the licence, pkg.go.dev or npm; the model repositories show the model's coverage; `reasonr new`'s template carries the same badges.
- **The status page** of the portal (plan 0063) reads the same files: every repository's badges in one table, the least covered packages and the flaky tests.

### 2.3 The threshold for a release

| Repository | Measured by | Target |
|---|---|---|
| compiler, engine, the kinds, the stores, deploy, vault | unit and integration merged | 80 % |
| `reasonr-web`, `reasonr-mobile` (TypeScript) | statements; branches reported | 80 % |
| the drivers | the pilot's runs through the UI | reported, no target |
| `reasonr-dist` | counted in the modules it tests | none of its own |
| ReasonR modules (`reasonr-auth`, `reasonr-training`) and the pilot's model | the model's coverage: transitions, UI, model | 80 % |
| `reasonr-release` | unit | 60 % (an internal tool) |

- `reasonr-release prepare` reads each repository's coverage at the release's commit and stops below the target, unless a commit since says `Coverage: <why>` (as `Breaks-API:` of plan 0056).
- **Not a metric for its own sake:** `reasonr-release plan` lists the least covered packages and Go's `deadcode` report; each uncovered block is sorted into a missing test (written), functionality nobody needs (removed) or a defensive branch (excluded by a comment saying why). The sorting is part of the release notes.

### 2.4 The public CI shorter

- Fuzzing leaves the candidates' path: `make fuzz` locally before a release starts (the rule since 0.7.9), and a nightly scheduled run of every fuzz target on GitHub (free for public repositories).
- The Android emulator runs only when `reasonr-mobile`, the web runtime's core or the compiler's UI generation changed; Gradle and the emulator's snapshot cached.
- **A candidate checks only what changed:** `rc` pushes a new candidate's branch only to the repositories whose commit changed since the last candidate or whose needs (the graph of `release.yaml`) changed; the others' green results are kept by commit.

### 2.5 The Mac mini

The machine is the author's Mac mini the framework is built on now: Apple M6, 12 cores, 16 GB of memory, a 228 GB disk with 48 GB free on 2026-12-21, Docker Desktop installed. The runner shares it with the author's work, so it is sized and cleaned to fit beside it.

- **A self-hosted runner on macOS itself** (the author's choice: Docker takes less disk and is easier to watch than a virtual machine), as a launch agent of the author's account: the jobs run the same code the pre-commit hooks already run there, so a separate account adds no safety and would double Docker. Labels `self-hosted, macOS, ARM64, reasonr`; **two** runner instances (16 GB), each its own work directory under `~/ci/`.
- **The services** (PostgreSQL, MongoDB, Kafka, ClickHouse, RustFS, Vault) through `docker compose` in the jobs' steps (`ci/services.yaml` per repository), a project name `ci-<instance>` so parallel jobs do not share ports, `down -v` always; GitHub's `services:` work only on Linux runners.
- **The author's containers untouched:** every resource a job makes carries the label `reasonr.ci`, and the cleaning removes only those (`docker system prune --filter label=reasonr.ci`), never the author's own images, volumes or the local clusters.
- **The disk:** the runner's work directories and caches (Go's, npm's, Gradle's) within 25 GB; a job stops before it starts when less than 15 GB is free, and the nightly cleaning trims the caches first. The machine's virtual machines are the author's and are never touched by it.
- **What it runs:** the private repositories' CI (the pilot's plan, the other engine kind's, the documentation's translation, the factory, the release) and the release workflow, so no paid minutes are left. The public repositories stay on GitHub's runners (a pull request from a fork must never run on this machine); the runner group allows only the private repositories. The ten-million-line build (it needs 32 GB) stays a measurement by hand, not a job.
- Linux images built with `docker buildx`; the keyless signatures work as on GitHub's runners (`id-token: write`).
- **Always on:** no sleep, a restart after a power failure, Docker Desktop started at login; a job waits for the runner when the machine is off, and a release does not start then.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **C1. Integration coverage** | `-cover` builds, `GOCOVERDIR` in the distribution's and the pilot's runs, the merge; TypeScript over every file; the model's JSON | The engine's merged number known; the table of §1 measured again |
| **C2. The stores' tests** | MongoDB's, Kafka's and ClickHouse's own tests | Each above 80 % with its services |
| **C3. The numbers and the badges** | `cmd/status`, the branch `status`, the pull requests' check, the flaky tests, the badges, the template's | Every repository's README shows its badges; a pull request that drops the coverage fails |
| **C4. The gate and the sorting** | The threshold in `prepare`, `Coverage:`, the sorting in `plan`; each repository brought to its target by tests or by removals | A release's plan shows every repository at its target or with its reason |
| **C5. The public CI shorter** | Fuzzing nightly, the emulator by what changed, candidates by what changed | A candidate after a one-repository fix waits on that repository's CI and its dependents' only |
| **C6. The Mac mini** | The two runners, the services, the labels and the cleaning, the private repositories' CI, the release workflow on it | A release run on it from start to finish; the private repositories' CI green; the author's containers and virtual machines as before |

## 4. Decisions (taken 2026-12-21)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | Where coverage is shown | **JSON of our own for shields.io, on `reasonr-site`'s branch `status`** (the author, after Codecov refused the organization) | Codecov; a `badges` branch in each repository (no badges for the private ones) |
| D2 | The threshold | **80 % per repository, 90 % on changed lines, no drop** | 90 % per repository: the last tenth is I/O failures and `main`s |
| D3 | The public repositories on the Mac mini | **No** | On release branches only |
| D4 | The runner | **On macOS, services in Docker, the author's current Mac mini, two instances** (the author) | Inside a Linux virtual machine; a separate macOS account |
| D5 | Fuzzing | **Locally before a release and nightly, not on the candidates' path** | On every candidate |

## 5. Progress

Built 2026-12-22 (unreleased, branches `v0.8`):

- **C2.** Done: MongoDB's, Kafka's and ClickHouse's own tests (the registration from engine.yaml and its errors, TLS and SASL, pings, dead timers, a tenant dropped, the BI users, the values of every kind): with their services MongoDB 78.9 → 81.3 %, Kafka 73.8 → 87.8 %, ClickHouse 70.7 → 81.6 %.
- **C1.** Done 2026-12-22 (the merged number and §1 again below). Measured by hand at first: the pilot's `reasonrd` built with `go build -cover -coverpkg=<its main>,github.com/reasonr-lang/...` (the main package must be among them, or no data is written), its tests on memory and the API with `GOCOVERDIR`, `go tool covdata textfmt`, merged with the engine's unit profile (`go test -coverpkg=…/reasonr-engine/...`). The engine: **60.7 %** by its unit tests counted across its packages (41.5 % counted per package, §1), **61.4 %** with the pilot's runs, which reach the kernel (55.5 %), the VM (53.6 %) and the stateless kind (37.1 %) but add little the engine's own tests did not; the distribution's end-to-end and the web runs not yet in it. 2026-12-22: every repository's CI counts the code any of its tests reach (`go test -coverpkg=./...`), the target's "unit and integration merged": the compiler 61.2 % → 76.0 % so, and 80.3 % with the tests added the same day (the legacy parser through the compiler's sources as written in v0.2, the codec's round trip, the scale command); the engine 61.0 % — the rows layer (2,065 statements, 15 %) and the stores' conformance kit `port/porttest` (1,109, 4 %) run in the stores' repositories, the commands of `internal/server` (1,938, 39 %) in the distribution's: an in-memory row store in the engine's tests would bring the first two in (about 3,000 statements, 9 points). Plan 0064 did so, the engine at 80.3 % by its own tests. 2026-12-22 evening, the merged number: the engine's unit profile, the pilot's runs (its `reasonrd` built with `-cover`, 703 tests and lonestar's 707 on memory and the API), the distribution's tests and PostgreSQL's conformance with a database, `-coverpkg` over the engine's packages: **80.6 %** (27,633 of 34,275; the pilot adds 58 statements, the distribution and PostgreSQL 48 more — the engine's own tests now reach what they reach). The table of §1 again, each repository as its CI counts it:

| Repository | 2026-12-21 | 2026-12-22 | Target (§2.3) |
|---|---|---|---|
| compiler | 61.7 % | 80.3 % | 80 % |
| engine | 41.5 % | 80.3 % (80.6 % merged) | 80 % |
| stateless | 44.8 % | 83.0 % | 80 % |
| the other engine kind | 64.9 % | **76.1 %** | 80 % |
| deploy | 57.9 % | 80.9 % | 80 % |
| vault | 73.5 % without Vault | 85.3 % with it (CI) | 80 % |
| PostgreSQL | 80.9 % | 80.9 % | 80 % |
| MongoDB, Kafka, ClickHouse | 0–2 % without their services | 81.3 %, 87.8 %, 81.6 % with them (C2) | 80 % |
| reasonr-auth (Go) | 9.7 % | 89.2 % | 80 % |
| reasonr-web, reasonr-mobile | 77.8 %, 82.7 % | 82.4 %, 83.6 % | 80 % |
| release | 31.2 % | **37.7 %** | 60 % |

Below the target, so the release's gate (C4) stops at them: the other engine kind (245 statements short: its command line, 315 statements, is untested) and `reasonr-release` (609 short of 60 %: `prepare` 10.6 %, the command 0 %, `run` 42.8 %). The modules' models (`reasonr-training`, `reasonr-auth`): every transition, command, query, event and error tested; some branches not.
- **C4.** Partly: `reasonr-release plan` and `prepare` read each public repository's numbers from `reasonr-site`'s branch `status` against its target; under it is a problem until a commit since the last tag says `Coverage: <why>`; the three least covered packages are noted. `reasonr-release plan` runs Go's `deadcode -test` over every public module at once in the workspace of the release's revisions (a function another repository or its tests call is live) and lists each repository's unreached functions; `//deadcode:keep <why>` above one keeps it, and the notes ask for the sorting. Sorted so far: the engine kinds' API, a codec's registration, `DecodeModel`, `NewTranslator` and the generated files' `registerCompiled` kept with their reasons, `LinkedNativeTypes` tested; nine internal functions nobody calls are left for the author to remove (the compiler's `codec.Describe`, `typeName`, `golden.Updating`, the legacy parser's `ParseFile`, `schemagen.Hash`; the engine's `dispatch.ReadyRequest`, `golden.Updating`, `registry.CodecByType`, `testrun.ExecServer`). The same work made the plan read the move: its workspace replaces the moved modules' old versions, apidiff compares a moved module with its old path and counts the changes that are only the path once — 0.8.0's plan has 0 problems without the CI; the targets are reached by C2 for the stores, not yet for the compiler (61.7 %), the engine (61.4 % merged), the stateless kind and the drivers.
- **C3.** Partly: `reasonr-site`'s `cmd/status` (coverage, tests, changed lines against main's summary) and its action `.github/actions/status`, called by the CI on main of the compiler, the engine, the stateless kind, the five stores' and Vault's adapters, authentication, delivery, the distribution, the web (its tests: Vitest has no coverage tool installed) and the phone (Jest's coverage); the badges in their READMEs. The template's not yet: a project's own numbers have no reasonr-site. It needs the release's App's id and key as the organization's variable and secret (`RELEASE_APP_ID`, `RELEASE_APP_KEY`), and `reasonr-site` on GitHub.
- **C5.** Partly: fuzzing nightly (the compiler's sixteen targets, the engine's), the Android emulator by what changed since the last release, nightly and by hand, Gradle cached; the candidates by what changed not yet — a question for the author: each candidate moves every repository's pins to its own version, so an earlier candidate's green CI says nothing about the next one's tree; reusing it means a candidate of mixed versions (the unchanged repositories keep rc.N's tag, the changed one and its dependents get rc.N+1), a change to how `run` tags and pins.
- **C6.** Partly: two runners on the author's Mac mini registered on the organization (`mac-mini-1`, `mac-mini-2`, labels `self-hosted, macOS, ARM64, reasonr`, launch agents, the default group closed to public repositories); the release workflow, `reasonr-release`'s and the other kind's CI on them, a nightly housekeeping of the jobs' own Docker resources (label `reasonr.ci`) and of the caches under 15 GB free. On the branches `v0.8`: they run once merged.
