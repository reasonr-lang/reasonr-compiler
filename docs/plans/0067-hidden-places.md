# Plan 0067. How a UI test reaches an action

| | |
|---|---|
| **Basis** | A model test says what a person does: "the dispatcher opens a driver's details". In memory and through the API that is one call. In the interface a person has to get there: open the menu, go to a list, find the row, open it, perhaps press "⋯". Today the web driver opens the screen by its address and looks for the button on the page, so a button behind "⋯", in a collapsed group or on a wizard's next step is never found, and no menu item or link is ever pressed. A project's console could not fold its actions into "⋯" because of this. The author (2026-12-23): build a graph of how every action is reached, and let the driver walk it from the app to the action of each `when` |
| **Status** | Done (2026-12-23): every proposal accepted (§8), implemented as §9 says |
| **Repositories** | `reasonr-compiler` (the graph in the app's description, the places of a primitive's commands, `More`), `reasonr-web` (the runtime's labels, std-ui, the driver `places`, the catalog test helpers), `reasonr-mobile` (std-mobile, the Appium page), `reasonr-docs` |

---

## 1. Words

- **A place** is where an action happens on a screen: a command's button or form, a card or a list that shows a query. The compiler knows every place and names it `App.Screen:Node`. This is as today.
- **A transition** is one press that changes what a person sees: a menu item, a link from a row, a tab, a "⋯" button, opening a collapsed group, a wizard's Next.
- **A path** is the transitions from the app's start to a place.
- **The graph** is every screen and place of an app, joined by transitions.

## 2. The cases

What can stand between a person and an action:

| Group | Cases | Today |
|---|---|---|
| A. A press on the same screen | "⋯" of a page, a row or a card; a menu inside a menu; a collapsed menu group; the menu in a phone's drawer; tabs that do not fit; a collapsed section; a filters panel; a wizard's later steps | Not found, so catalogs do not fold anything |
| B. Another screen | A menu item; a link from a row, a card or a field; a screen's tabs; a section's tabs and an embedded screen (plan 0066) | The screen is opened by its address; the link is never pressed |
| C. Not a button | A board's drag; a primitive's own controls (an answer's thumbs); a node beside the menu | Run through the API, or never covered |
| D. Hidden by how it looks | A control shown on hover; a long press, a swipe, a right click; a submit button disabled until the form is valid; rows a long list does not render | Works on the web by chance, fails on a phone |
| E. Outside the screens | An action in a toast ("Undo"); a command palette (Cmd+K) | Not places |

## 3. The graph

An example: a driver's details are a card on the driver's page, which three screens link to; blocking a driver is in the page's "⋯".

```
start ─menu─▶ Drivers ─row─▶ DriverPage ● Driver.Details
start ─menu─▶ Cars ─row─▶ CarPage ─"Driver"─▶ DriverPage
start ─menu─▶ Archive ─row─▶ OrderPage ─"Driver"─▶ DriverPage
DriverPage ─"⋯"─▶ ● Driver.Block
```

Where the graph comes from:

- **The compiler** knows most of it from the model: `Menu` and `MenuGroup`, `Link`, `Tabs`, `onOpen:` and `onDone:`, sections and embeds (plan 0066), `More` (§6.1), a wizard's steps. It writes the graph into the app's description, beside the places.
- **The catalog** knows what only it decides, such as folding a toolbar's items into "⋯" when the window is narrow. It marks the control that reveals them with one helper, `rr.holds(items)`; the runtime knows which places are inside those items. The driver reads these marks from the page.
- **The data** decide, during the run, whether a transition can be taken. The link from the archive to a driver exists only if the archive has an order of that driver and the caller sees it. The driver reads the screen's data, as it already does to tell a hidden place.

## 4. How the driver walks

For each `when`:

1. It finds the places of the action, as today, and picks one (§5).
2. It goes from the place back to the start and finds the paths whose every transition can be taken with this test's data.
3. It takes the shortest path; of equal ones, the one with a transition no test has taken yet. The choice depends on the test's name, not on the order the tests run in, so a test always walks the same way and tests can still run in parallel.
4. It presses every transition as a person would, then does the action at the place.

When something is wrong, the failure says what:

- A transition that does not lead where the graph says (a link opens another screen, "⋯" does not show the item): the test fails with the path and the broken transition.
- A place the data show but no path reaches: "unreachable: the place is on DriverPage, no transition leads there for the dispatcher". It is a model's or a catalog's bug, not a hidden place.
- A place the data hide (access, `@when`) is hidden, as today: the step tries its next place.

## 5. How many runs

- A test runs **once** in memory, **once** through the API and **once** in the interface.
- **Places and transitions are spread over the tests**: each test takes the place and the path that are not yet covered, so that over the whole suite every place and every transition is taken at least once.
- **Rows are data, not paths**: of three orders of the same driver in the archive, the driver takes the first.
- **After the suite**, what is still not covered gets extra runs: the driver finds a test that reaches the screen with fitting data and runs it again through the uncovered place or transition. If no test fits, the report lists it, as it lists uncovered places today, and the author adds a test or its data.
- With the example of §3 and three tests that open a driver's details, one goes through Drivers, one through Cars, one through Archive. With one such test, it goes through Drivers and two extra runs take Cars and Archive.

The UI part of a suite then takes about as many runs as there are tests, plus a few extra ones, instead of a test's runs multiplied by its places.

## 6. Special cases

### 6.1 Secondary actions: `More` (group A)

Which actions are secondary is the model's choice, as in the original product, where a page's main action stays a button and the rest go into its "⋯". `Toolbar`, `Actions` and `RowActions` get a `More` part:

```rr
screen DriverPage(driverId Driver.Id)
  Card(Driver.Details)
  Toolbar
    Edit(Driver.Edit)
    More
      Confirm(Driver.Block)
      Confirm(Driver.Archive)
```

The catalog draws `More` as its "⋯" menu, which is a transition in the graph. A catalog may also fold items by width; then it marks the control with `rr.holds`.

### 6.2 A wizard (group A)

Each step's Next is a transition to the next step's inputs. The driver fills what it sees, presses Next, and fills again. If a step refuses Next, the test fails with the form's errors, as on submit.

### 6.3 A primitive's own controls (group C)

A command a primitive calls (`rate(...) command` of a chat, `move(to) command` of a board) becomes a place: `App.Screen:Node.param`. The primitive marks the control that calls it and the values it passes, with `rr.calls("rate", row, { score: 1 })`; the driver presses the control whose values match the step's.

A drag needs a control too, because a person with a keyboard or a screen reader needs one: the original product's board has a card's "Move to" menu. A primitive with no such control keeps its steps on the API, and the report lists its place as uncovered.

### 6.4 Beside the menu (group C)

A node of the app's root layout is on every screen: it is reached from the start, with no transition.

### 6.5 Rules for catalogs (group D)

Each primitive's own test checks them with a helper, `expectReachable`:

- A control shown on hover is hidden by transparency only, and always shown on a touch screen.
- A long press, a swipe or a right click is a second way: the same actions are also reachable by a press.
- A submit button is never disabled because of a value the server checks; it may be disabled while busy.
- A long list that renders only what is on screen still shows "more" for the next rows.

### 6.6 Toasts and the palette (group E)

They are a second way. The same action must be on a screen, where the graph reaches it.

## 7. Changes

| Where | What |
|---|---|
| Compiler | The graph in the app's description (screens, places, transitions and what each needs from the data); `More` in std `ui.rr`; the places of a primitive's commands, with W1301; the root's places |
| Web and mobile runtimes | Labels on every transition (`link:`, menu items, tabs); `rr.holds(items)` and `rr.calls(param, row, values)` for catalogs |
| std-ui, std-mobile | `More` as a "⋯" menu; a collapsed `MenuGroup`, the phone's drawer and a wizard's steps marked as transitions |
| Driver (`places`) | Finding and walking a path; the choice by the test's name; extra runs for what is uncovered; the "unreachable" and "broken transition" failures; one UI run per test instead of one per place |
| Coverage | Transitions in `--coverage ui` beside places |
| Catalog tests (`@reasonr/vite/testing`) | `expectReachable` (§6.5) |
| Docs | The cheat sheet §7, the RFC §27.3, the page on writing a catalog |
| Tests | Driver tests for each group of §2; std-ui tests of `More`; the pilots' catalogs updated and their transitions covered |

## 8. For the author

1. Is `More` the model's choice (proposed), or may only a catalog fold actions (by width)?
2. Should a fast local mode remain, opening screens by address (`--direct`), with the full walk always in `make check` and the release? It is quicker, but covers no transition.
3. Should a primitive's own controls become places (§6.3)? Then a rating and a board's move are tested through the interface, and every such command needs a control a person can press.
4. Should the rules of §6.5 fail a primitive's test (proposed), or only be reported?

## 9. As built

- §8 accepted as proposed: `More` is the model's choice, `--direct` is the fast mode, a primitive's controls are places, the rules fail a primitive's test.
- `More` is a standard primitive, not a part: it goes in a `Toolbar`, an `Actions` or a `RowActions` alike.
- The graph is `UI.Graph(app)` of the UI program, derived from the description the runtimes get: the menu, links, rows opened, a section's tabs, embedded screens. The catalog's own folding is not in it: the driver finds it on the page, `data-rr-holds`.
- The driver finds the walks with the engine's screen data as the step's caller (a breadth-first search from the app's start, pruned to the screens that lead to the place, the rows of a list's first page), then presses them; it reveals a held label by pressing its holders, up to a depth of four. A command a primitive calls is pressed by its `call:` control whose `data-rr-values` match the step's; the values it does not pass are typed into `input:<the node's place>.<name>`.
- A test runs once; the place and the walk are picked by the step's place in the sources (`StepOf`), and the engine's runner asks the driver for **reruns** after the suite (`kind.TestRuns.Reruns`): for each place and transition no step took, the first step that could have.
- `expectReachable` runs in `reasonr-ui test` itself, before a test's cleanup and after it; it checks the labels of `testRR` too.
- On a phone: the host labels a holder `holds:<hash>` and the bridge says what it holds; a control that calls a command carries its values in its testID (`call:…|{…}`).
- `@background` on a primitive's command parameter keeps it from being a place (the tours' progress).
- A section's tabs are one strip: a member's tab is covered once a walk came to the member (by a tab, the menu or a row that opens the section), not once for each member it may be pressed from.
- A step that expects an error the UI keeps a person from making (a record that is not there, a key its screen would not build) passes when no walk reaches its place; a place no walk reaches fails any other step.
- Not done: a context menu, a long press and a swipe have no holder of their own (§6.5 asks the same actions to be pressable anyway); virtualized lists are not checked by `expectReachable`.
