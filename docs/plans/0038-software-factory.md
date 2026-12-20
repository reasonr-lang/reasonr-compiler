# Plan: the software factory — from a requirement to production by agents

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 8 (the former item 25). The author's request of 2026-12-09: a plan for building a software factory. It builds on the release automation and delivery (plans [0043](0043-release-automation.md) and [0042](0042-delivery.md)), both done |
| **Status** | Approved by the author on 2026-12-19: F1, F2 and F6 the author's way (the factory's own application from the first day with an API, its own runner from the start, in Kubernetes, in Docker or locally, the models and the agents' harness set per project), the others as recommended. Built 2026-12-20 (unreleased, the repository `reasonr-factory` local): the application, its API, the runner in its three ways, the stations automated; the pilot's requirements not yet through it |
| **Repositories** | a new `reasonr-factory` (the factory's application in ReasonR, its API, the orchestrator, the runner), `reasonr-deploy` (the runner in its three ways and the preview environments), `reasonr-compiler` (`reasonr impact`, the scenarios' checks of §4, `reasonr scenarios` of plan 0051), `reasonr-skills`, the pilot, `reasonr-docs` |

---

## 1. The idea

The pilot showed that product engineers and an agent can write a real system in ReasonR (roadmap §1). A **software factory** makes that a line rather than craft:
- a requirement goes in, and a released change comes out;
- agents do the work at each station;
- people state what they want, approve the tests and accept the result.

It serves three kinds of order:
1. **A change to an existing application:** a feature, a fix, a customer's extension.
2. **A new application from a description:** its four parts (model, integrations, UI, platform), its environments and its first release.
3. **A legacy system moved to ReasonR** (the migration factory, §5): its code, the check that everything matches, its data.

ReasonR fits this better than a general-purpose language, because most of what a factory needs already exists:

| A factory needs | ReasonR has |
|---|---|
| A specification people read and machines check | Acceptance tests in the language (RFC §27), run on `memory`, `api`, `web` and `mcp` |
| Small, checkable changes | One model; `reasonr check`; impact analysis (`--affected`); coverage of the UI, the transitions and the model |
| Unfinished work that does not block releases | Feature flags, rolled out by tenant |
| A stable contract while the model changes | The API contract (`reasonr api`) |
| Safe data | Personal data checks (`reasonr sensitive`), migrations from the model |
| A person's acceptance | The manual driver: the tester clicks the test through the real UI |
| Agents that know the craft | The skills (`reasonr-skills`, `reasonr-ux-skills`), the documentation (plans 0037, 0039), MCP, the LSP and the model's map (plan 0051) |

What is missing is the line itself: the stations joined, the environments per change, the gates, the measurements and a place to see it all.

## 2. The line

| # | Station | Who | What comes out | Check |
|---|---|---|---|---|
| 1 | **Intake** | Customer or product engineer; an agent asks the questions | The requirement, with its open questions answered | The requirement names its actors, apps and the outcome |
| 2 | **Tests first** | Agent | Acceptance tests and demo data for the requirement, failing | They compile; they fail for the right reason |
| G1 | *Gate: the tests are the contract* | Product engineer | Approved tests | — |
| 3 | **The change** | Agent | The model, the screens and the integrations behind a feature flag | `reasonr check`; the tests on every driver; the affected tests; coverage; `reasonr sensitive`; the API contract |
| 4 | **Review** | A reviewing agent; a person for risky changes | Findings fixed | The review's findings closed |
| 5 | **A preview environment** | The factory | A URL per change: the engine with a demo tenant, sign-in and the manual driver | The environment is up, and its tests pass |
| G2 | *Gate: acceptance* | Product engineer or customer | Accepted, with the manual run's notes | The manual run of the affected tests |
| 6 | **Release** | The factory | Merged, released, the flag rolled out by tenant | The release's checks; the rollout's health |
| 7 | **Learning** | Agent | A defect found later becomes a test; the skills and the docs are corrected | — |

The gates are where people spend their time: reading tests and trying the result, not reading code.

## 3. What is built

- **The factory's own application, from the first day** (F1), written in ReasonR: orders, projects, stations, gates, agents' runs and their costs, measurements, the people who approve. Orders are made in it, and the gates are answered in it.
- **Its API** extends it: orders created and read, gates answered, the runs and the measurements read, and events sent out (webhooks). GitHub Issues, Jira, a chat bot or another system plug in through it, without the factory knowing them.
- **The orchestrator:** it moves an order from station to station, starts the agents with the right skills and context, and retries or escalates a station that fails.
- **The factory's own runner, from the start** (F2), in one of three ways, as the framework deploys:
  - **Kubernetes:** each agent in a pod of its own with minimal rights (as the test workers of plan 0018), scaled by the queue;
  - **Docker:** each agent in a container of its own on one host, for a team's server;
  - **locally:** each agent in a process of its own on a developer's machine, in a working copy of its own (a git worktree), for one person's factory.

  In every way an agent gets a checkout of the project, the tools and a budget of time and money. A project's CI still runs its own checks on the pull request.
- **The models and the agents, set per project** (F6). For each station, the project sets which agent runs it, on which model, with what limits: for example, Claude Opus 5.5 for the change and GPT-6.3 Astra (`gpt-6.3-astra`) for the review, or a faster model for intake's questions. An agent runs in one of two ways:
  - **through a coding agent's harness:** the local **Claude Code** or **Codex**, signed in with their own accounts, which the runner starts with the station's prompt, skills and tools (`reasonr mcp --dev`);
  - **through a model's API**, with the factory's own agent loop: Anthropic, OpenAI, or any OpenAI-compatible endpoint, a local model among them.

  The keys are in the secrets' store. A new project gets the latest Claude models by default. The measurements show each agent's and model's cost and results per station, so a project can compare them.
- **Preview environments:** per change, in Kubernetes with minimal rights (as the test workers of plan 0018). Each has a namespace, `reasonrd` with a demo tenant, an ephemeral Keycloak realm and a link to the manual driver. They come from delivery (plan 0042), which is done first.
- **A project template** for the second kind of order: *done*, `reasonr new` makes the four parts in one repository or four, each with its CI. Left for the factory: the environments and the release process (plan 0042), sign-in through the authentication module.
- **The measurements**, the pilot's metrics continued: the time from a requirement to production; the share of the work done by agents; the people's time at the gates; defects after release; the cost per order, by station and by model.

## 4. Spec-driven development on OpenSpec

Station 1's requirement and station 2's tests are joined by a specification people keep, in [OpenSpec](https://github.com/Fission-AI/OpenSpec)'s form, in the model's repository:

```text
openspec/
  specs/<capability>/spec.md      the living specification: requirements, each with its scenarios
  changes/<change>/
    proposal.md                   why and what
    specs/<capability>/spec.md    the deltas: ADDED, MODIFIED, REMOVED requirements with their scenarios
    design.md                     how, when it is not obvious
    tasks.md                      the checklist the agent works through
  changes/archive/                the changes released
```

- **Intake writes a change.** The agent turns the request into a proposal and spec deltas (OpenSpec's propose step) and asks its questions there; the person approves the change, not a chat.
- **A scenario is a test.** Each scenario's WHEN/THEN becomes an acceptance test in ReasonR with the scenario's name; G1 approves both together, the tests read as scenarios by `reasonr scenarios` (plan 0051).
- **Traced both ways.** A check fails when a scenario of an open change or of the specs has no test, or a test names no scenario; `reasonr impact` names the scenarios a change of the model touches.
- **Archived on release.** When the change is released, its deltas are merged into `openspec/specs/` (OpenSpec's archive step), so the specs describe what is in production and the tests prove it.

The specification says what the system does in people's words; the tests in ReasonR are its executable form, and the model is checked against them. OpenSpec brings the change's life cycle and the agents' commands; ReasonR brings checking that the result matches.

## 5. The migration factory

A legacy system moved to ReasonR end to end, as the pilot moved a taxi company's dispatch system by hand (the `reasonr-rewrite` skill). Three lines run side by side:

| Line | Stations | What proves it |
|---|---|---|
| **The code** | an inventory of the legacy system's features (its screens, its API, its jobs, its reports); a bounded context per area; the model, the integrations and the interface written by agents through the factory's line, a feature at a time behind a flag | every inventoried feature has its ReasonR feature, or a decision not to move it |
| **The match** | the legacy system's behavior recorded: its API traffic and its screens replayed as acceptance scenarios; the same scenarios run against the legacy system and against ReasonR; the differences listed and each one decided (a defect of the legacy system kept or fixed, a defect of the port) | every recorded scenario gives the same result, or its difference is decided |
| **The data** | the legacy schema mapped into the engine's canonical import format (RFC §32, `reasonrd import` of plan 0042); a rehearsal on a copy of production; reconciliation by counts, sums and samples per entity; a cut-over with a delta sync from the legacy store until the switch, and a way back | the rehearsal's reconciliation is clean twice in a row; the cut-over's runbook timed |

The inventory and the reconciliation are the migration factory's own application in ReasonR, as the factory's is (§3).

## 6. Order of building

The line is built on the pilot first, by hand, and automated station by station. Each automation must be at least as good as the hand-run station on the same orders.

## 7. Risks

- **Tests written to pass.** The tests are approved before the change exists (G1), and coverage shows what they miss.
- **Agents' changes too large to review.** A change is one requirement behind one flag, and the impact analysis bounds what it touches.
- **Cost.** Every agent run is measured per order, with a budget per station.
- **The factory works only for ReasonR projects.** That is intended: the language is what makes each station checkable.

## 8. Decisions (taken 2026-12-19)

| # | Question | Decision | Alternative |
|---|---|---|---|
| F1 | Where requirements come in | **The factory's own application from the first day, extended through its API** (the author's decision) | GitHub Issues of the project, a label starts the line: now one of the systems plugged in through the API |
| F2 | Where agents run | **The factory's own runner from the start, in Kubernetes, in Docker or locally** (the author's decision) | CI (GitHub Actions with Claude Code) first, the runner later |
| F3 | Mandatory gates | **G1 (tests) and G2 (acceptance) always;** a person's review only by risk: personal data, money, access, the API contract | A person's review of every change |
| F4 | Whom the factory serves | **Our own projects first** (the pilot, then a new one); a product for others later | A product from the start |
| F5 | The factory's application | **Written in ReasonR**; from the first day (F1), maintained by the factory once the line works | A general-purpose dashboard |
| F6 | Models and agents | **Set per project and per station** (the author's decision): the local Claude Code or Codex as the agent's harness, or a model's API (Anthropic, OpenAI, an OpenAI-compatible endpoint) under the factory's loop; any model, e.g. Claude Opus 5.5 or GPT-6.3 Astra; the latest Claude models by default, their costs and results measured | One model everywhere; the latest Claude models fixed |
| F7 | The specification's form | **OpenSpec in the model's repository** (§4), a scenario per acceptance test | Issues and tests only |
| F8 | The migration factory's match | **Recorded behavior replayed against both systems** (§5) | The inventory's checklist alone |

## 9. Stages

| Stage | Result | Done when |
|---|---|---|
| **F0. The application, the API and the runner; the line by hand** | The factory's application with its orders, projects, gates and the models' settings; its API; the runner in its three ways, running an agent through Claude Code, Codex or a model's API as the project set. Then ten requirements of the pilot go through the stations, recorded in the application, with an agent at each and the gates kept | An order made in the application and one through the API both reach station 2 and an agent runs locally, in Docker and in Kubernetes with the harness and the model the project set; the baseline of §3's measurements |
| **F1. Tests first, automated** | An order in the application, or through its API, starts station 2; the agent opens a pull request with the tests | G1 approves the tests of five requirements without rewriting them by hand |
| **F2. The change and the review, automated** | After G1 the agent makes the change and the reviewer reviews it on the runner; the checks of station 3 run there and in the project's CI | Five requirements reach G2 with no person writing code |
| **F3. Preview environments** | A URL per pull request with the demo tenant, sign-in and the manual driver | G2 is done in the preview environment |
| **F4. The factory's measurements** | The measurements by station and by model, their dashboards in the application, the comparison of models on a project | The measurements of F1–F3 come from it; two agents or models compared on the same orders |
| **F5. A new application** | The project template; the line for a new project | A new small application in another domain goes from its description to production through the factory |
| **F6. Many projects** | A queue, budgets, priorities and the factory's own release | Two projects run through the factory at once |
| **F7. Specifications** | OpenSpec changes at intake, the scenarios traced to the tests, the archive on release | Ten requirements go through as OpenSpec changes, every scenario with its test |
| **F8. The migration factory** | The inventory, the recorded behavior replayed against both systems, the data's import with its reconciliation and cut-over | A legacy system's bounded context moves with its data, its scenarios matching |

The documentation (plans 0037, 0039), which the agents at every station read, and delivery (plan 0042), which gives the preview environments and the releases, are done: F0 can start.

## 10. Progress

Built 2026-12-20 in a new repository, `reasonr-factory` (made by `reasonr new`, not pushed: its remote is the author's call), branch `factory`; the compiler's part on its branch `apps`.

| Stage | Done | Shown |
|---|---|---|
| F0 | The application in ReasonR (`model/`, the context `Factory`): projects with each station's agent — the harness (Claude Code, Codex, a model's API), the model, the minutes and dollars — and where agents run; orders, their line and gates; runs and costs; its API is the model's (MCP's tools too), `Hooks` posts each step to webhooks. The runner (`integrations/`, the system `Runner`): a station's agent in a git worktree (local), a container (docker) or a Job's pod (kubernetes), through `claude -p`, `codex exec` or its own tool loop over Anthropic's or an OpenAI-compatible API | 26 acceptance tests, every member and transition covered; an order through the API went down the whole line in local mode (a stand-in harness committing per station, the preview the change's model on the engine, the release a merge into main); the agent run locally, in Docker (`alpine/git`, the worktree mounted) and in Kubernetes (a kind cluster, a Job cloning a public repository); the real Claude Code ($0.11, Haiku) and Codex (`gpt-6.3-astra`) ran a station |
| F1, F2 | The model moves an order itself: each finished run starts the next station or opens its gate; a failed run is tried once more, then the order is stuck until an engineer retries it; the stations' prompts (intake writes an OpenSpec change, tests first, the change behind a flag, the review) | The line's tests and the end-to-end test above |
| F3 | The preview station runs the change's model on the engine in test mode and gives its address; in Kubernetes the previews of `reasonr-deploy render --preview` are not wired to it yet | The end-to-end test reads the preview's API |
| F4 | `Order.Measured` (released orders, lead minutes, people's minutes at the gates, agents' minutes, cost) and `Run.Costs` (by station and model) | Their tests |
| F5, F6 | `Runner.start` carries the order's kind (a new application starts from `reasonr new`); the runner's `--slots` queue | The kind's test and the prompts' test |
| F7 | `reasonr specs`: the OpenSpec scenarios of the specs and the open changes traced to the tests both ways; the release archives the released changes | Its test |
| F8 | The migration's inventory (`Feature`: decision, moved, matched or differing) and `replay` of the legacy system's recorded exchanges against the ReasonR system | Their tests |

Found and fixed on the way: a command with `prepare` lost its parameters' defaults, so a call through the API without one was refused (`invalidArgument(required)`) — the factory's `Order.Place` without its kind.

Deviations: the pilot's ten requirements have not gone through the stations with real agents (the line by hand of F0 and the five of F1/F2 — they cost the agents' hours, the author's call when); the agents' image for docker and kubernetes is not built (an image with git, the harnesses and the tools); a run's branch is pushed only with `--push`, and no pull request is opened (that is the forge's, an outward step); the previews in Kubernetes, the comparison of two models on the same orders, two projects at once and a whole legacy context's move were not run; the factory's own release is not set up.
