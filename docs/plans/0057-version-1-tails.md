# Plan: the tails of version 1

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 11. What the plans of version 1 (0048–0056) left after release 0.7.11 and the author chose to finish now (2026-12-21); the rest went to §3 of the roadmap |
| **Status** | Approved by the author on 2026-12-21. Built together with plans 0058–0063 and released with them as 0.8.0 |
| **Repositories** | `reasonr-compiler`, `reasonr-engine`, `reasonr-web`, `reasonr-mobile`, `reasonr-skills`, `reasonr-ux-skills`, `reasonr-docs`, the pilot |

---

## 1. What is left

| From | Left | Here |
|---|---|---|
| 0051 G4 | The model's map was never measured with agents: does an agent with `reasonr map` and `reasonr mcp --dev` do a task faster and with fewer tokens than one reading the sources? | T2 |
| 0051 G6 | The usage bits count no enum values written and no screens or places reached | T3 |
| 0051 G7 | The manual driver shows a test's steps in its own words, not the scenarios' renderer; a step without a text is a warning only of `reasonr scenarios`; the editor shows no scenario | T4 |
| 0055 G3 | The pilot's staging under load with the compiled model against the interpreted one | T6 |
| 0056 F1 | The flag `port.loadRows` on by default | T5 |
| 0054 | The egress record looked at on a real run (the plan said a week; staging has no users, so a day of the pilot's load with the assistant instead) | T6 |
| 0037 W7 | The skills do not point to the documentation | T7 |
| fuzzing | The formatter is not idempotent on a `##` after the closing bracket of a declaration's parameters | T1 |
| 0.7.11 | The project template's staging lacks the monitoring the deployment check asks for (`reasonr new` then `make check` fails) | T1 |
| the pilot | Its staging has no routing (OSRM) and no address search (Photon); the Linux services' archive carries a locally patched engine; the names made sensitive in 0.7.11 need `reasonrd migrate --stopped` on the environments that keep 0.7.10's data | T6 |
| the plans | The status lines of plans 0043 and 0046–0049 lag behind their work | T8 |

## 2. Stages

| Stage | Content | Done when |
|---|---|---|
| **T1. Fixes** | The formatter keeps a `##` after `)` where it was (the fuzz input `event A(\n)##` in the corpus); the template's monitoring (branch `template-monitoring`); the mobile driver's unused `portOf` | `make fuzz` clean for 10 minutes; `reasonr new demo && make tools check` passes on the release's tools |
| **T2. The map with agents** | A set of ten tasks on the pilot (a field, a command, a screen, a fix of a failing test, a question about a process), each run by an agent with the map and the development MCP server and by one with the sources only, three times each; tokens, time, the tests' result | A table in plan 0051 §5: tokens and time with and without the map, the share of tasks done |
| **T3. Usage of values and screens** | The compiler marks a usage bit for each enum value a unit writes; the app API marks a screen opened and a place used (the runtime's receipts already name them); `reasonrd usage report` lists unused values, screens and places | On the pilot, a screen no test and no demo opens is listed; an enum value never written is listed |
| **T4. Scenarios everywhere** | The manual driver's checklist shows each step through the scenarios' renderer (the same words as `reasonr scenarios`); `reasonr check` warns of a step without a text in a test marked `@lesson` or `@instruction`; the editor's hover on a test shows its scenario, and a command opens it | The pilot's checklist and `reasonr scenarios` show the same text for a step; the hover works in VS Code |
| **T5. The flag on** | `port.loadRows` on by default (`On: "0.8.0"`); its removal due two releases after (plan 0056's rule) | `reasonr-release plan` lists the flag on; the conformance suites pass both ways |
| **T6. The pilot's staging** | Staging (Compose) recreated on the release with OSRM and Photon; the Linux services' archive rebuilt from the released engine and `reasonrd migrate --stopped` run where 0.7.10's data is; a run of the pilot's load on staging with the interpreted model, then with the compiled one, the environments one at a time on this machine; the assistant asked through the egress guard during the load, its record read | A ride booked by an address, routed and priced on staging; the two runs' latencies and CPU in plan 0055 §8; the egress record shows what was masked, and nothing personal unmasked |
| **T7. Skills to the documentation** | Each skill of `reasonr-skills` and `reasonr-ux-skills` names the documentation's pages it summarizes (on the portal of plan 0063); the docs' checker fails on a link that leads nowhere | Every skill has its links; the checker passes |
| **T8. The plans' statuses** | The status lines of plans 0043, 0046–0056 and the roadmap match what was released | Read once against the release records |

## 3. Risks

| Risk | Answer |
|---|---|
| The machine's 16 GB hold one staging at a time | T6 runs the environments one after another; the load's numbers say so |
| Agents' runs vary | Three runs per task and per mode; the table gives the spread, not one number |

## Progress

Built 2026-12-22 (unreleased, branches `v0.8`):

- **T1.** The formatter: the fuzz input of `##` after `)` fixed, and the ones the fuzzer found since, each kept as a seed — a list element's trailing comment after code that begins once a bracket closes, `##` before an expression going on on the next line, an element's inner comments in their order, a machine's map with its comments, brackets inside strings. Older corner cases keep turning up under long runs (inputs like `0((0\n)##\n())`): fuzzing moved to a nightly run (plan 0061), each finding fixed as it comes. The template's monitoring merged; the mobile driver's `portOf` removed. The template's `make tools check` on the release's tools is the release's own check. 2026-12-22: the open class closed — a step's `##` text at the end of its last line is its text too (the parser) and stays at its end; a machine's `##` before its map stays on its line; `?` continues an expression after a line's `##`. Ten minutes of fuzzing after it found one more: a line wider than the page with a `##` and nested calls breaks differently the second time (seed `915b1fb19fc3868f`). The same evening: a list with `##` right after it stays on one line and so do the lists inside it (the seed in the corpus); the runs after it found and fixed, each kept as a seed — a machine's inline map broke a list inside it; `x? ?` printed as `x??`, another token; a tour's second `when` replaced the first (now E0012); a primitive's type parameters broke over lines, where `<` joins none; of the lists closing before a `##` only the outermost keeps it on its line; a left operand ending in a search printed its methods on lines of their own, ending the expression; a tour's comment on its header line moved into its lines; two trailing comments that fell on one line were joined into one (now the second goes on a line of its own); a `##` inside brackets opened after a list is not that list's; a step with a `##` on a line inside it, neither its first nor its last, prints as written (joined or broken anew it would become the step's text); a `##` at the end of the annotations above an app, a screen or a tour stays there. Long runs keep finding such corner cases: the nightly fuzzing (plan 0061) goes on finding them, each fixed as it comes. The last one, a `##` after the closing bracket of an annotation written on two lines (`@language(A\n)##` above an app), by the author's rule of 2026-12-22: a `##` at the end of the annotations' last line documents the declaration too, so joining the annotation onto one line changes nothing (the seed in the corpus).
- **T2.** Not done: the agents' runs with and without the map need the author's agents and budget.
- **T3.** Done: enumeration values written (in an entity's state or an event), screens opened and places used are usage units; `reasonrd usage report` lists the unused.
- **T4.** Done: the manual checklist in the words of `reasonr scenarios`; W1602 (a lesson's step without its text in a language the lesson is translated into; W1601 asks for the `##` text, there is no `@instruction`); the hover on a test's name and the command *ReasonR: Show scenario*.
- **T5.** Done: `port.loadRows` on from 0.8.0, gone in 0.8.2; the engine's and PostgreSQL's tests pass both ways.
- **T6.** Done: the compiled program against the interpreted one under load on PostgreSQL, here before the release (2026-12-22): the pilot's engine built with its compiled code (`reasonr build --go`, `reasonr-build --compiled`; `--execution differential` 703 + 707 tests equal), two instances on one database, the evening peak at 20 paths a second on each for 40 s, `tenants.default.execution` interpreted then compiled, twice each, alternately: p50 2.1–2.7 ms interpreted against 2.2–3.1 ms compiled, p99 6.6–9.7 against 6.1–27.8 ms, the servers' CPU 12.8–13.3 s against 13.1–14.7 s, no faults — no gain on a store, as G0 measured (the interpreter is 2 % of a command's CPU); the spread is the database's (the second pair ran on twice the rows). The same evening, staging itself, on images built here from the `v0.8` checkouts before 0.8.0 is published (the engine cross-built by `reasonr-build --replace … --compiled`, the UI on the local packages packed by `npm pack`, `fareline-photon` from the index of Texas made on 2026-12-20): the playbook of `deploy/environments/staging` on c3 (6 vCPUs and 8 GB: the whole stack does not fit 4), the engine's two API instances behind HAProxy and the timers' process, PostgreSQL on Patroni, Vault, Keycloak, RustFS, the monitoring, Presidio, OSRM, Photon and the integration service.
  - **A ride by its addresses:** an administrator made in Keycloak signs in to Office on Keycloak's page (the engine's session) and books a caller's ride through the model's tools (`/mcp`): "Texas State Capitol" to "Austin-Bergstrom International Airport" found by Photon (112 East 11th Street; 3600 Presidential Boulevard), routed by OSRM (11.3 miles, 22 minutes), priced by the rate card ($26.54), booked.
  - **Under load:** the evening peak in test mode on the same processes (the test API on each instance; the integrations still the service), 10 paths a second on each API instance for 60 s, the two executions alternately, twice each; no faults in any run:

| Run | p50 | p95 | p99 | The engine's CPU |
|---|---|---|---|---|
| interpreted 1 | 3.4–3.5 ms | 18–19 ms | 38–40 ms | 30.4 s |
| compiled 1 | 3.6–3.9 ms | 32–33 ms | 78–84 ms | 37.5 s |
| interpreted 2 | 4.2–4.3 ms | 44–47 ms | 117–124 ms | 39.8 s |
| compiled 2 | 4.4–4.8 ms | 38–44 ms | 85–103 ms | 38.8 s |

    The times grow from run to run with the rows each one adds, whichever the execution: no gain for the compiled program, as on one machine. At 20 paths a second on each instance staging queues (p95 4–5 s): a command costs about 6 ms here against 2 ms on the Mac, its queries going through docker-proxy and HAProxy to PostgreSQL.
  - **The egress guard:** what a person typed (a name, a phone, an email) reached the model's API (a stand-in on the Mac keeping what it received) as `⟨person#1⟩`, `⟨phone#2⟩`, `⟨email#3⟩`, and a tool's result as `⟨RiderRow.name#1⟩`, `⟨RiderRow.phone#2⟩`; the answers came back with the values; the record (`reasonr_egress_masked_total` by way and kind) counted them, no value in it. An agent's tool result over `/mcp` is masked the same way (`⟨RideDetails.riderName#1⟩`).
  - **Found and fixed:** the engine's sign-in through the identity provider answered 501 since 0.7.11 — its sessions looked for the OIDC authenticator and did not see it through the sign-ins' counter (nor, since `v0.8`, the training tenants' wrapper); Presidio's image has no tag `2.2` (the pilot's environments pin `2.2.362`; `reasonr-deploy check` refuses a minor for images); `reasonr-deploy` joined a module's absolute `replace` to the project's directory.
  - Not here: the Linux services' archive and `migrate --stopped` belong to the environment on hosts (`staging-vms`) with 0.7.10's data, which this staging, made new, has not; the real model behind the assistant (the stand-in answers instead: the guard is the engine's side).
- **T7.** Done: every skill of `reasonr-skills` ends with the documentation's pages it summarizes on the portal; `make skills` of `reasonr-docs` (doccheck `-portal`) checks the links, the skills' CI runs it. `reasonr-ux-skills` has no commits yet and was left as it is.
- **T8.** Done: the status lines of plans 0043 and 0046–0056.
