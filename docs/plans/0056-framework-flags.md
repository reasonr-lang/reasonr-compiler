# Plan: feature flags of the framework

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 10 (the former item 35). The framework's repositories release together under one version (plan 0043); a breaking change in one — a port's method, a bytecode instruction, a store's table — must not stop the others' work until all are ready. The contracts it guards are [plan 0021](0021-contracts.md)'s |
| **Status** | Approved by the author on 2026-12-19, the decisions of §6 as proposed; not started |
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

Not started.
