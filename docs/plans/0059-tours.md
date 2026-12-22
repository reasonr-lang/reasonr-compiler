# Plan: tours and hints in the apps

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 13. The author (2026-12-21): the system should guide a person interactively inside the product — on a first visit it explains what is here, "click here and this happens", step by step. Plan 0045 made lessons from tests, run by the test runner beside the app in a training tenant; this plan puts the guidance into the apps themselves |
| **Status** | Approved by the author on 2026-12-21: the design of §2; hints by an annotation; the steps that act run in a training tenant. Built together with plans 0057–0063, released with them as 0.8.0; the demo after it is built |
| **Repositories** | `reasonr-compiler` (`tour`, `@hint`, their checks), `reasonr-engine` (the training tenant for a tour, the progress, the triggers), `reasonr-web` and `reasonr-mobile` (the tour's player, the hints' mode), `reasonr-training` (the tours' progress), `reasonr-docs`, the pilot |

---

## 1. What there is

- **Lessons** (plan 0045): an acceptance test marked `@lesson`, run by `reasonrd test --driver manual --lessons` in a training tenant; a checklist page beside the app shows the step's text and ticks it when the engine sees the command. A trainee is sent there; nobody meets it in the product.
- **Places**: every layout node of a screen has a label the runtime puts on it (`data-rr` on the web, the test identifier on a phone); the web and mobile drivers find nodes by them, and the manual driver knows each step's app, screen and node.
- **Training tenants**: an ephemeral tenant filled by a demo scenario, with fakes for the external systems.
- **Feature flags** per person, role and tenant, and the "what's new" screen `finish` fills at a release.

## 2. Design

### 2.1 A tour

A tour is declared beside an app or a screen, for roles, with steps anchored to places:

```rr
@title("Your first dispatch")
tour FirstDispatch(dispatcher) in Dispatch
  when first visit
  step Rides "Rides waiting for a car, the oldest first"
  step Rides at Ride.Board "Open a ride to see its rider and route"
  step RidePage at Ride.Assign do "Assign a car: the nearest free one is offered first"
    then "The driver got the offer; the ride waits for the answer"
```

- `in` names the app; `step <Screen>` shows the screen, `at <method or field>` anchors the step to the screen's node that calls the method or shows the field (a `label:` names a node when there are several).
- A step **shows** by default: its text beside the node, and *Next*. A step marked `do` **acts**: it waits until the person does it (the runtime sees the command's receipt or the navigation), then shows its `then` text.
- `when` starts a tour: `first visit` (a person's first visit of the app or of the tour's first screen), `feature <flag>` (the flag turned on for the person: what is new), or nothing (only by hand: the help menu lists the role's tours; the assistant may start one).
- Texts are the base language, translated by `texts` blocks like every layout string.

### 2.2 Hints

A hint is an annotation on a layout line or on a field:

```rr
screen Rides
  @hint("Rides the robot could not place are marked red")
  Table(Ride.Board, onOpen: RidePage)

aggregate Ride
  @hint("What the rider pays; set at the booking, corrected only by an operator")
  fare Money
```

A hint on a field is shown wherever the field is shown or entered. The app's help mode (*?* in the menu) marks every node with a hint; a click shows it. The first time a person sees a node with a hint, a small marker draws the eye once.

### 2.3 Where a step that acts runs

A tour with a `do` step starts in a **training tenant** (the author's decision): the app switches to a tenant filled by the tour's demo scenario (`demo` names one; the context's default otherwise), under a banner "Training: nothing here is real", with the person's own role, and comes back when the tour ends. A tour of `show` steps only runs where the person is, changing nothing.

### 2.4 Progress

The engine records a person's tours — started, the step reached, finished, skipped — in the `Training` module (a tour is a trainee's like a lesson), so:
- a tour started by `first visit` is not started twice, and a skipped one stays in the help menu;
- a manager sees who went through which tours;
- each step's reach goes to the analytics store: where people leave a tour.

### 2.5 Checks and tests

- The compiler: a step's screen in the app; its anchor resolving to exactly one node the tour's roles may see (access is the model's); a `do` step's command callable by the roles; the texts translated for the app's languages (as W1303); `@hint` only on layout lines and fields.
- The tests: `reasonrd test --tours` plays each tour through the web driver (and the mobile one): every anchor is on its screen, every `do` step is doable in the training tenant with the demo's data, and its `then` follows.
- `reasonr tour draft --from <lesson>` writes a tour from a lesson's steps and their `##` texts, to edit.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **R1. The language** | `tour`, `step`, `at`, `do`, `then`, `when`; `@hint`; the checks; `fmt`, LSP, the cheat sheet | The pilot's first tour compiles; each check has a negative test |
| **R2. The web player** | The overlay (the node lit, the text beside it, *Next* and *Skip*), `do` steps by receipts, the help mode for hints | The pilot's dispatcher tour played in a browser by the web driver |
| **R3. The training tenant** | A tour with `do` steps in a training tenant, the banner, the way back | The dispatcher assigns a car in the tour; the real tenant unchanged |
| **R4. Progress and triggers** | The progress in `Training`; `first visit`, `feature`, the help menu, the assistant's tool to start a tour; the steps' reach in the analytics | A new dispatcher meets the tour once; a feature's tour appears when its flag turns on |
| **R5. Mobile** | The player and the help mode in the phone's runtime | The driver's first-shift tour on the Android emulator |
| **R6. Drafts and tests** | `reasonr tour draft --from`; `reasonrd test --tours` | Every pilot tour passes; a draft from the "order by phone" lesson |
| **R7. The pilot and documentation** | Tours for the dispatcher (Office), the driver (first shift), the rider (what is new behind a flag); hints on the fields people ask about; the guide's chapter, the RFC section, a lesson; the demo | The docs' checks pass; the author's demo |

## 4. Decisions (taken 2026-12-21)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | Where tours come from | **Declared in the model, with drafts from lessons** | Generated from lessons only: a lesson is a test, not a guide |
| D2 | Hints | **An annotation `@hint`** (the author) | `##` comments of layout lines |
| D3 | A step that acts | **In a training tenant** (the author) | In the person's tenant: real data changed by a tour |
| D4 | Progress | **In `Training`** | A table of the engine's own |

## 5. Progress

Built 2026-12-22 (unreleased, branches `v0.8`):

- **R1.** Done: `tour`, `step`, `at`, `label:`, `do`, `then`, `when first visit | feature`; `@title` and `@demo` above a tour; `@hint` on layout lines and fields (a field's hint is the row type's field's, else the bound type's; a pattern use's goes to its first line); E0720 with its negative tests; the UI program and the manifests carry the tours; the formatter, the grammar's highlighting.
- **R2.** Done: the web runtime's player — first visits and flags start a tour once, a step opens its screen when it needs no parameters, lights its place or its field's input, Next and Skip; a `do` step waits for the place's command (the API's `reasonr:command` event); the help menu lists the tours and switches the help mode, which marks the nodes with hints. The progress is kept in the browser.
- **R3.** Done: a tour with a `do` step moves the person — their own sign-in, roles and model (base or the extension of the tenant they are in) — to a new tenant the engine makes and fills with the tour's `@demo` (else the model's first demo scenario), under the banner *Training: nothing here is real*, and back at the tour's end (`POST /_test/training`; the web's player and App; the engine's api driver over its own listener). `reasonrd test --driver web --tours` checks the banner: the pilot's first look plays in its training tenant for the base model and for `lonestar`. Found on the way: a manifest read again while the move was in flight mounted the player anew and moved the tour twice — one move at a time now. Not yet: a training tenant on a production server (a question for the author: a shared demo tenant, reset how often, or a new tenant per trainee, which production cannot make yet); the driver acting in a `do` step. Outside test mode (the author's choice, 2026-12-22: a new tenant for each person, made new once a day): `training: {reset, zone}` in `engine.yaml`; the person's tenant `training-<home>-<key>-<day>` runs the home's program, is filled through the engine's own API by the tour's demo with a key that never leaves the process, once across processes (the main store coordinator's cursor and lease), the day before's dropped; `POST /app/{app}/_training`; the person enters it with their own credentials naming it (`X-Reasonr-Tenant`, a WebSocket's `tenant.<name>`), no one else; its external requests go nowhere and its API is the model's whole. A person's tenant of an earlier day is dropped when they train again: the stores list no tenants, so one who never comes back keeps it.
- **R4.** Done: a tour's steps reached, done and skipped go to the engine as UI receipts (`reasonr_ui_receipts_total{kind="tour", name="Tour#3"}`): where people leave a tour; the assistant offers the tour a question names (the runtime sends the app's tours, the engine matches them as it does the instructions, the chat's button starts it). The progress in `Training` (the author's choice, 2026-12-22: an ordinary command the runtime calls): `TourProgress(progress:, done:, skipped:, finish:)` in the standard catalog, beside the menu, and reasonr-training's `Trainee.MyTours` and `FinishTour` — the player waits for the query before a tour starts by itself, records each tour, and records what the device took meanwhile (a training tenant's tour, at home); the team's training counts the tours. A person signed in is a trainee through the module's ACL to Auth, so the compiler takes a module's own requires now (the higher version of a module required twice, the project's replace for each, all in `reasonr.lock`).
- **R5.** Done: the phone's player (`@reasonr/mobile`'s `Tours`): a first visit's or a flag's tour once, its step's screen opened, its text in a panel with Next and Skip, a step that acts waiting for its command (the core's `onCommandDone`: React Native has no window events), the help button's tours; the help mode (the menu's *Show hints*: a *?* beside every node with a hint, a tap shows it; the core's `Host.Hint`); a page a UI test drives starts none by itself. `reasonrd test --driver mobile --tours` plays the tours of the apps for phones on the Android emulator — the pilot's four on both models (2026-12-22); found on the way: Appium kept an installed build of the same version instead of the one given (now `enforceAppInstall`), and Google's *Location Accuracy* dialog, which a map's location request brings up, hid the app from Appium (the driver declines it). The phone does not move to a training tenant yet: a tour that acts plays where the person is.
- **R6.** Done: `reasonrd test --driver web|mobile --tours` plays every tour to its end (one player in `places`, shared by the drivers): the text of each step, its node lit (web), Next; a step that acts presses its place's submit, and when its inputs are a person's the app hears that its command ran; the tour must end and the app come home from the training tenant; a failed tour's screenshot with `--artifacts`. `reasonr tour draft --from "<lesson>"` writes a tour from a lesson — each step with its `##` text a `do` step at the place of the caller's app — and the pilot's five lessons draft into tours that compile.
- **R7.** Done: the pilot's Office has the first-look tour and a hint, the Driver app the first shift (drafted from its lesson) and what is new behind the flag `autoArrival`, the Rider app the first ride (its request acts) and the car's arrival behind the same flag — the five play under `--tours` for the base model and `lonestar`, four on the phone; `make demo-tours`. Found on the way: a tour in `apps/` never found a context's flag (fixed). The language's pages (`02-language/tours-and-hints.md`), the cheat sheet, the guide's chapter 5.7.
- **After R7** (2026-12-22, the author's decisions): a tour that acts moves to its training tenant on the phone too, under the same banner, its progress recorded at home (`reasonr-mobile`; `withTenant` in the core); the mobile driver's `--tours` checks the banner. The training tenants of the days before are swept after the reset, a person's who did not come back too: the coordinators of memory, PostgreSQL and MongoDB list their cursors (`port.CursorLister`), every process looks every quarter of an hour, one sweeps under a lease.
