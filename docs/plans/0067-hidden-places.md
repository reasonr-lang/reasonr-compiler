# Plan 0067. Places the interface hides

| | |
|---|---|
| **Basis** | A project's console folds a page's secondary actions into a "⋯" menu, as most products do; its catalog could not, because a model's tests go through the interface and the web driver clicks only what is on the page. Closed menus, collapsed groups, panels, wizard steps, gestures and the commands a primitive calls hide places from the drivers. The author (2026-12-23): plan it, with every case |
| **Status** | Draft, for the author's decisions (§6) |
| **Repositories** | `reasonr-compiler` (a `More` part, places of a primitive's commands, the app root's places), `reasonr-web` (the core's labels, std-ui, the driver `places`, the catalog test helpers), `reasonr-mobile` (std-mobile, the Appium page), `reasonr-docs` |

---

## 1. What there is

- Every bound layout node has a **place** (`App.Screen:Node`), and the runtime puts labels on what it renders: `place:`, `open:` (the button that opens a form's dialog), `input:`, `submit:`, `item:` (a row), `more:` (the next rows), `link:`, `result:`.
- The **driver** (`reasonr-web/driver/places`, shared by the web and mobile drivers) runs each `when` step through a place: it opens the screen, finds the row (pressing `more:` until it is there), waits for `place:`, presses `open:` if there is one, fills `input:`s, presses `submit:`. On the web, Playwright clicks only an element that is attached, visible and enabled. On a phone, Appium taps only an element on screen.
- A place the screen data hides (access, `@when`) is **hidden**: the step tries its next place. A place that is in the data but not on the page waits until the timeout and is reported as hidden, which says nothing about why.
- A **command a primitive calls** (`move(to) command`: a board's drag, an answer's rating) is not a place: its steps run through the API (`calledByPrimitive`), and no UI coverage counts them.
- **Nodes beside the menu** (the app's root layout) have places, but the driver skips places with no screen, so a bound node there is an uncovered place forever.

## 2. The cases

| # | Case | Where it comes from | Today |
|---|---|---|---|
| 1 | Page actions in a "⋯" menu | `Toolbar`, `Actions` with more than two or three items | All shown as buttons |
| 2 | Row actions in a row's "⋯" | `RowActions` of a table, a list, resource cards | All shown in the row |
| 3 | A card's actions in its "⋯" | `Card`'s `Actions` | All shown |
| 4 | A menu inside a menu | "Move to ▸ column" | Not used |
| 5 | A collapsed menu group | `MenuGroup(collapsed: true)` | With `--navigate`, a link in it is not on screen: the driver falls back to the address only when it does not find the link in 3 s |
| 6 | The menu in a phone's drawer | A catalog's phone layout | The same, behind "Open menu" |
| 7 | Tabs over the width | A catalog's tabs, "More ▸" | Not used |
| 8 | A collapsed section, an accordion, in-page tabs | `Section`, a card's sections | Not folded |
| 9 | Filters in a panel | A catalog's "Filters" button over a table | Shown inline |
| 10 | A wizard's later steps | `Form(steps: true)` | The driver fills inputs in the command's argument order; an input on a later step is not on screen until Next |
| 11 | Controls shown on hover | An answer's thumbs, a row's quick actions | Playwright counts `opacity: 0` as visible, so they work on the web; on a phone, no hover, and `display: none` until hover fails both |
| 12 | A context menu, a long press, a swipe | A row's right click, a phone row's swipe actions | Not used by the standard catalogs |
| 13 | Drag and drop | A board's cards (`move`) | Not a place; the API runs the step |
| 14 | Controls of a primitive's command parameter | An answer's thumbs (`rate`, `unrate`) | Not a place; the API runs the step |
| 15 | A bound node beside the menu | A presence beacon, a query read beside the menu | Uncovered forever |
| 16 | Rows the list does not render | A virtualized list scrolled away | `more:` covers paging, not virtualization |
| 17 | A button disabled until the form is valid | A composer's send button with an empty draft | Playwright waits for it to be enabled, then times out |
| 18 | An action in a toast | "Undo", "Add to dataset" in a notification | A place of nothing: not a layout node |
| 19 | A command palette, a keyboard shortcut | Cmd+K | Not a layout node |

Cases 1–10 are one problem: an element with a place's label exists only after something else is pressed. Cases 11, 12 and 17 are about how an element is hidden or blocked. Cases 13–15 are places the compiler does not give or the driver skips. Cases 16, 18 and 19 are outside the layout.

## 3. Design

### 3.1 Holders: what reveals a place (cases 1–10)

A catalog that hides some of its children behind a control marks that control as their **holder**: the labels it reveals. The runtime gives the primitive the labels, so the catalog need not know them:

```tsx
// a toolbar that folds its items after the second
const [shown, folded] = [items.slice(0, 2), items.slice(2)];
<DropdownMenuTrigger {...rr.holds(folded)}>⋯</DropdownMenuTrigger>
```

- `rr.holds(items)` returns the host's attributes for the control: on the web, `data-rr-holds="place:A place:B"`, the places of those items and of everything inside them. On a phone, it is the test identifier's companion that the bridge reports. An item knows its places because the runtime renders it.
- **The driver** looks for a place's label. If no element with that label is visible, it finds a visible element whose `data-rr-holds` contains the label, presses it, and looks again. Holders may nest (a submenu, case 4; a collapsed group in a drawer, cases 5 and 6), up to a depth of 4. The same applies to every label it presses: `link:` for `--navigate` (cases 5, 6, 7), `open:` and `submit:`, and `input:` (a filters panel, case 9; a wizard, case 10).
- **Wizards** (case 10): the driver fills the inputs it sees, then presses the step's holder (`Next`, held by the form: `rr.holds` of the next step's inputs), and fills again, until every input is filled. A step that refuses `Next` fails the step with the form's errors, as a submit does.
- **A missing holder is a catalog's bug**, and the driver says so. If the screen data shows the place but no element or holder reveals it, the step fails with "the place is in the data but the page neither shows nor holds it", not with "hidden".
- **A dialog that the holder opens outside its scope** (a menu's item opening a form's dialog) is found as today (`submit:` outside the row).

### 3.2 A `More` part (cases 1–3)

Which actions are secondary is the model's choice, as in the original product, where a page's main action stays a button and the rest go into its menu. The standard `Toolbar`, `Actions` and `RowActions` get a part:

```rr
screen AgentPage(agentId Agent.Id)
  Toolbar
    Edit(Agent.Edit)
    Confirm(Agent.Publish)
    More
      Edit(Agent.Rename)
      Confirm(Agent.Archive)
      Confirm(Agent.Delete)
```

The catalog renders `More` as its "⋯" menu and its items with `rr.holds`. A catalog with no menu renders them as buttons. Without `More`, a catalog may still fold items by width, holding them the same way.

### 3.3 Places of a primitive's commands (cases 13, 14)

A command parameter on a bound node becomes a place, `App.Screen:Node.param` (`Console.Chat:ChatThread.rate`), with a test label the primitive puts on the control that calls it, and the values the control passes:

```tsx
<button {...rr.calls("rate", row, { score: 1 })}>👍</button>
```

- `rr.calls(param, row, values)` is `data-rr="call:<place>.rate:<row id>"` with `data-rr-values` (the provided values). The driver presses the control whose values match the step's arguments, in the row whose id is the target.
- **A gesture** (a board's drag, case 13) needs a control too, because a person using a keyboard or a screen reader needs one: the original product's board has a card's "Move to" menu. The catalog gives it `rr.calls("move", row, { to })` per column, inside a holder. A primitive with no such control keeps its steps on the API, and the coverage report names the place as uncovered, rather than not counting it.
- The compiler lists these places, and W1301 (a method nobody in the app may call) applies to them as it does to bound nodes.

### 3.4 Places beside the menu (case 15)

A bound node of the app's root layout is reached on any screen of the app. The driver opens the app's start screen (or the step's screen, when the step names one), waits for the root's labels and runs the step there. Its hidden check reads the root's data (`_app`).

### 3.5 Rules for catalogs (cases 11, 12, 16, 17)

Checked by the catalog test helper, `expectReachable` (§4), in each primitive's own test:

- A control shown on hover is hidden with opacity, never with `display: none` or `visibility: hidden`, and is always shown on a touch screen (case 11).
- A context menu, a long press or a swipe is a shortcut: the same actions have a holder that is pressed (case 12). `rr.holds` takes a gesture only as a second way.
- A virtualized list renders `more:` (the next rows), or the driver cannot reach a row it has not rendered (case 16).
- A submit control is never disabled for a value the server checks: it submits, and the errors come back (case 17). It may be disabled while busy.

### 3.6 Outside the layout (cases 18, 19)

An action that a toast or a shortcut offers must also be on a screen: the model's layout has it, and the toast's or the palette's control is a second way. Both are outside the places, as before.

## 4. Changes

| Where | What |
|---|---|
| Language | A `More` part in `Toolbar`, `Actions`, `RowActions` (std `ui.rr`); the places of command parameters (`Node.param`) in `UIApp.Places`, with W1301 |
| Core (web, mobile) | `rr.holds(items)` (the places under items, the host's attributes), `rr.calls(param, row, values)`; the labels in `UIPlace` for a parameter |
| std-ui, std-mobile | `Toolbar`, `Actions` and `RowActions` render `More` as a menu with `rr.holds`; `MenuGroup` collapsed and the phone drawer hold their links; `Form(steps: true)` holds its later steps |
| Driver (`places`) | Revealing through holders (nested, depth 4) for `link:`, `place:`, `open:`, `input:`, `submit:`; a wizard's steps; `call:` places with values; root places on the start screen; the "neither shows nor holds" failure; the web `Page` and the Appium page report holders (`Labels` of `data-rr-holds`) |
| Coverage | A command parameter's place and a root place are counted; a primitive's command with no control is reported uncovered |
| Catalog tests (`@reasonr/vite/testing`) | `expectReachable(container, rr)`: every label the runtime gave is visible or held by a visible holder, no hover-only `display: none`, no disabled submit while idle |
| Docs | The cheat sheet §7 (`More`, holders, the rules for catalogs), the RFC §27.3 (how a step finds its place), the page on writing a catalog |
| Tests | Driver tests per case on a page with a menu, a submenu, a collapsed group, a drawer, a panel, a wizard, a `call:` control, a root place; std-ui tests of `More`; the shadcn-based catalogs of the pilots updated and their places covered |

## 5. Not in this plan

- The manual driver and the lessons (plan 0045) show a step's place; with holders they could point at the holder first. That is a small follow-up once holders exist.
- Tours (plan 0059) anchor to places; a step at a held place opens its holder the same way. It is part of the tours' player, after this plan.
- Visual checks: whether a menu looks right is the catalog's own tests' concern.

## 6. For the author

1. Should the model say which actions are secondary (`More`, proposed), or only the catalog (by width or count)? Both are possible: `More` is the model's choice, and folding by width is the catalog's own.
2. Should command parameters become places (§3.3)? Then a rating and a board's move are tested through the interface, and a primitive must give each such command a control a person can press.
3. Should a missing holder fail the step (proposed), or fall back to the API with a warning?
4. Should the rules of §3.5 be enforced in every primitive's test (proposed), or only reported?
