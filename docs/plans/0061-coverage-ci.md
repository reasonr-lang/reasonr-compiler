# Plan: coverage, badges and a faster release

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 15. The author (2026-12-21): coverage, test count and job status shown on GitHub; a coverage threshold for a release, not as a metric for its own sake but to find the missing tests and the functionality nobody needs; a release that takes much less than now; a self-hosted runner on a Mac mini |
| **Status** | Approved by the author on 2026-12-21: Codecov; 80 % per repository with the exceptions of §2.3; the public repositories stay on GitHub's runners; the Mac mini runs on macOS itself, its services in Docker. Built together with plans 0057–0060 and 0062–0063, released with them as 0.8.0 |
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
- **The model's coverage** (`reasonrd test --coverage ui,transitions,model,branches`) written as lcov over the `.rr` sources, so Codecov shows a model's lines as it shows Go's.
- **TypeScript:** Vitest and Jest with coverage over every source file, not only the imported ones.

### 2.2 Codecov and the badges

- Every repository uploads its coverage with flags `go`, `ts`, `model` and `integration`, and its test results as JUnit (Codecov's test analytics lists the flaky tests).
- `codecov.yml`: the project's target per §2.3, a drop against the base refused, **90 % on the changed lines** of a pull request.
- The README of each repository: the CI status, the coverage, the number of tests (a JSON for shields.io written by CI to the site of plan 0063), the release, the licence, pkg.go.dev or npm; the model repositories show the model's coverage; `reasonr new`'s template carries the same badges.
- A status page on the portal (plan 0063): every repository's badges in one table.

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

- A self-hosted runner on macOS itself (the author's choice: Docker takes less disk and is easier to watch than a virtual machine), labels `self-hosted, macOS, ARM64, reasonr`; three runner instances for parallel jobs, each its own work directory.
- The services (PostgreSQL, MongoDB, Kafka, ClickHouse, RustFS, Vault) through `docker compose` in the jobs' steps (`ci/services.yaml` per repository), a project name per runner instance so parallel jobs do not share ports, `down -v` always; GitHub's `services:` work only on Linux runners.
- The private repositories get CI on it (the pilot's, the other engine kind's, the documentation's translation, the factory, the release); the release workflow runs on it, so no paid minutes are left. The public repositories stay on GitHub's runners (a pull request from a fork must never run on this machine); the runner group allows only the private repositories.
- Linux images built with `docker buildx`; the keyless signatures work as on GitHub's runners (`id-token: write`).
- Housekeeping: Go's and npm's caches kept between jobs (the speed), cleaned when the disk passes a limit; `docker system prune` nightly.
- The machine: 32 GB of memory at least (a ten-million-line model's build needs it), 1 TB of disk.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **C1. Integration coverage** | `-cover` builds, `GOCOVERDIR` in the distribution's and the pilot's runs, the merge; TypeScript over every file; the model's lcov | The engine's merged number known; the table of §1 measured again |
| **C2. The stores' tests** | MongoDB's, Kafka's and ClickHouse's own tests | Each above 80 % with its services |
| **C3. Codecov and the badges** | Uploads, flags, test analytics, `codecov.yml`, the badges, the template's | Every repository's README shows its badges |
| **C4. The gate and the sorting** | The threshold in `prepare`, `Coverage:`, the sorting in `plan`; each repository brought to its target by tests or by removals | A release's plan shows every repository at its target or with its reason |
| **C5. The public CI shorter** | Fuzzing nightly, the emulator by what changed, candidates by what changed | A candidate after a one-repository fix waits on that repository's CI and its dependents' only |
| **C6. The Mac mini** | The runner, the services, the private repositories' CI, the release workflow on it | A release run on it from start to finish; the private repositories' CI green |

## 4. Decisions (taken 2026-12-21)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | Where coverage is shown | **Codecov** (the author) | A JSON of our own for shields.io |
| D2 | The threshold | **80 % per repository, 90 % on changed lines, no drop** | 90 % per repository: the last tenth is I/O failures and `main`s |
| D3 | The public repositories on the Mac mini | **No** | On release branches only |
| D4 | The runner | **On macOS, services in Docker** (the author) | Inside a Linux virtual machine |
| D5 | Fuzzing | **Locally before a release and nightly, not on the candidates' path** | On every candidate |

## 5. Progress

Not started.
