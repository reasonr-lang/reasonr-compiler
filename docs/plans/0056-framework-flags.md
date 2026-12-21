# Plan: feature flags of the framework

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 10 (the former item 35). The framework's repositories release together under one version (plan 0043); a breaking change in one — a port's method, a bytecode instruction, a store's table — must not stop the others' work until all are ready. The contracts it guards are [plan 0021](0021-contracts.md)'s |
| **Status** | Approved by the author on 2026-12-19, the decisions of §6 as proposed. F1–F3 released in 0.7.11 (2026-12-21); `port.loadRows` on by default from 0.8.0 (plan 0057, T5) |
| **Repositories** | every Go repository of the framework (`reasonr-compiler`, `reasonr-engine` and its `port`, the kinds, the adapters, `reasonr-dist`), `reasonr-web` and `reasonr-mobile` (their packages' public API), `reasonr-release` (the checks before a release) |

---

## 1. What there is, and what is missing

**There is:** one version for every repository, moved by `reasonr-release`; the contracts between repositories kept small (plan 0021); the engine's contract `port` versioned with the engine; the conformance suites; branches merged by the release in one go (the analytics of plan 0047 changed the port, four adapters, the kinds and the runtimes on branches released together).

**Missing:**
1. **Flags inside the framework.** A change that breaks a contract waits on a branch in every repository it touches until all are ready; main cannot carry it switched off.
2. **API diff checks.** Nothing tells a pull request that it changed a public Go package's or an npm package's API, nor whether the change is breaking.
3. **A rule for removal:** when a flag's old path may go.

## 2. Design

- **Run-time flags** of the framework: `framework.flags` in `engine.yaml` and `REASONR_FLAGS` for the tools, read through one package (`reasonr-engine/port/flags`), each flag declared once with its owner, its release and its removal release; the conformance suites run with each flag on and off.
- **Build-time flags** for code that must not even compile in (a new bytecode instruction before every engine reads it): Go build tags `reasonr_<flag>`, set by `reasonr-build` from the manifest.
- **API diff:** each repository's CI runs `apidiff` (Go) and API Extractor (TypeScript) against the last release; a breaking change needs a flag, a port version bump or the author's acceptance in the pull request; `reasonr-release plan` lists every API change of the release.
- **Removal:** a flag lives at most two releases after it turns on by default; `reasonr-release plan` lists the flags due for removal.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **F1** | The flags package, run-time flags, the conformance suites on and off | A change of a port's method shipped to main switched off in the engine and two adapters, turned on in the next release |
| **F2** | Build-time flags through `reasonr-build` | A new bytecode instruction behind a build flag, the old engines unaffected |
| **F3** | API diff checks in CI and in `reasonr-release plan`; the removal rule | Every repository's CI reports its API changes; the release plan lists them and the flags due |

## 4. The pilot

The pilot runs on a release whose new store method was shipped switched off one release before, turned on without a branch held open across repositories.

## 5. Risks

| Risk | Answer |
|---|---|
| Flags accumulate | The removal rule and the release plan's list; each flag has an owner |
| Two paths double the tests | The conformance suites run both only for the flags of the current and the next release |

## 6. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | Run time or build time | **Run time by default, build tags only where code must not compile in** | Build tags only: every combination a build |
| D2 | API diff | **`apidiff` and API Extractor in CI, breaking changes listed by the release plan** | Review by eye |
| D3 | A flag's life | **At most two releases after it is on by default** | No limit |

## 7. Progress

Built 2026-12-20, nothing released: branches `framework-flags` of the compiler, the engine, the PostgreSQL, MongoDB, ClickHouse, Kafka, Vault and stateless repositories, `reasonr-web`, `reasonr-mobile`, `reasonr-auth`, `pilot-geo`, `reasonr-dist` and `reasonr-release`.

| Stage | Done | Shown |
|---|---|---|
| F1 | `reasonr-engine/port/flags`: a flag declared once (`Name`, `Owner`, `Doc`, `Since`, `On`, `Remove`), on by default from `On`; `framework.flags` in `engine.yaml`, `REASONR_FLAGS` after it; a name the binary lacks reported, not refused; `reasonrd flags [--config] [--format json] [--flipped]`. `porttest.RunStore` runs every suite at the defaults and once more with each flag set the other way (`porttest.EachFlag`); `make test-flags` in `reasonr-dist` runs the end-to-end tests so. The first flag, `port.loadRows` (off): `port.RowBatchReader.LoadRows` in PostgreSQL (a statement per thousand ids) and MongoDB (`$in`), `kind.BatchReader` and `kind.LoadMany` in the engine, used by a tenant's and a bounded context's move | Both adapters' suites pass on both paths; the distribution's end-to-end tests pass with it on, PostgreSQL and MongoDB. A tenant of the pilot moved between PostgreSQL databases: 19,926 entities copied in 4.40 s off, 2.49 s on; 27,432 in 5.48 s and 3.19 s (−43 % on a local database, more over a network). Turning it on is the next release's (`On: "0.7.12"`) |
| F2 | Build tags `reasonr_<name>`; `reasonr-build`'s manifest takes `flags: [brnone]` (a binary plugin must take its binary's); `reasonrd flags` names a binary's. The instructions `br.none` and `br.some` (opt.isnone and the branch after it in one) appended after the typed operations: every VM reads them, the compiler writes them only with `-tags reasonr_brnone`; `make test-flags` in the compiler runs its tests with each build flag, in CI too | The compiler's tests pass with the tag (the goldens are the default build's); the pilot's 1,404 tests and its branch coverage report are the same with a `reasonrd` built with it. It fuses 2.8 % of the pilot's instructions and is not measurably faster (G0 of plan 0055 said why) |
| F3 | `ci/api-diff.sh` and `make api-diff` in every public Go repository and its CI: `apidiff` of each module against its last tag, an incompatible change failing unless a commit since says `Breaks-API: <why>`; API Extractor's reports of the npm packages (`etc/<package>.api.md`, `npm run api`, in `make check`) in `reasonr-web` and `reasonr-mobile`; `reasonr-release plan` lists each Go module's changes (the new one built at the release's revision of every repository, in a go.work of their worktrees; `--no-api` skips it), the npm reports changed, and the framework flags with the removal rule (due two releases after `On`, a problem after it); `prepare` stops on an incompatible change nobody accepted | The plan of 0.7.11 (18 s): 16 changes of the compiler, 30 of `port`, 72 of the engine with 2 incompatible (`kind.MemoryStore` gained `EvictBatch` and `Usage`, plans 0051–0052), 1 incompatible of Kafka (`Publisher` no longer comparable); `port.loadRows` "ships switched off" |

Deviations: the conformance suites run every declared flag both ways (there is one); the npm API reports are reviewed, not classified as breaking (API Extractor does not classify); the pilot's own release with the flag turned on by default is 0.7.12's.
