# Plan: UX patterns and page templates

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 14. The author's question of 2026-12-21: are "primitives" the right name, or should they be split into a component library, UX patterns and page templates? Decided: `primitive` stays the name of the components, and patterns and templates come as two new levels |
| **Status** | Approved by the author on 2026-12-21: `primitive` kept, `pattern` and `template` added. Built together with plans 0057–0059 and 0061–0063, released with them as 0.8.0 |
| **Repositories** | `reasonr-compiler` (the declarations, their expansion, the standard ones), `reasonr-web` and `reasonr-mobile` (nothing new to render; the drivers' place names), `reasonr-ux-skills`, `reasonr-docs`, the pilot |

---

## 1. What there is

- **68 primitives** in the standard catalog (`internal/std/ui.rr`), implemented per platform by a catalog (antd, a brand's own): navigation and layout, data, field display, commands, input, and a device's capability. They are the **component library**: the smallest units the model does not decompose.
- **A layout line** is a primitive, a field or a part (`Columns`, `Actions`, `RowActions`, `Filters`). A model has no blocks of its own: the same fragment — a searchable table opening a card, a picker with a confirmation — is written again on every screen that needs it, and a new screen starts from an empty page.

## 2. Design

### 2.1 A pattern

A pattern is a named layout fragment with parameters, written in the model from primitives, fields, parts and other patterns, and used as a layout line:

```rr
## A list to search that opens a card
pattern SearchList<Row>(find query<Row>, open screen)
  Section
    Table(find, onOpen: open)
      Filters
        text

screen Riders
  SearchList(Rider.Find, open: RiderPage)
```

- Its parameters are queries, commands, screens, fields of its row type and values; binding inside works as on a screen (§22.4 of the RFC).
- It expands at compile time: the runtimes and the catalogs see primitives only, so nothing changes on the web or the phone.
- Its nodes' places are named after it (`SearchList.Table`), so the drivers, the UI coverage and the tours (plan 0059) address them.
- No recursion; a pattern used nowhere is a warning.

### 2.2 A page template

A template makes a whole screen from a type or a query, with slots a screen may fill or replace:

```rr
screen Rides = ListPage(Ride.Board, card: RidePage)
  slot Actions
    Edit(Ride.Book)
```

- Standard templates: `ListPage` (filters, a table, a card on open), `CardPage` (a card, its actions, its history), `MasterDetail` (a list beside its card), `Dashboard` (tiles and charts by a period), `Wizard` (a command's parameters in steps).
- A model may declare its own (`template`), from patterns and primitives, with `slot`s.
- A tenant's `extend screen` addresses a template's slots.

### 2.3 The three levels

| Level | Is | Written by |
|---|---|---|
| Component library | Primitives and the catalogs that render them | The framework and a catalog's authors |
| UX patterns | Fragments of primitives with a behaviour | The standard library and a model |
| Page templates | Whole screens with slots | The standard library and a model |

The documentation gets a page per level; the cheat sheet's catalog table groups the primitives as it does now.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **P0. Measure** | The layout fragments repeated in the pilot and the examples (a tool counting equal subtrees of screens) | A list of the fragments repeated three times or more; the standard patterns and templates chosen from it |
| **P1. Patterns** | `pattern`: the grammar, sema, the expansion, the places' names, `fmt`, LSP (the hover shows the expansion), the errors | A pattern of the pilot's in five screens; the UI coverage the same as before |
| **P2. Templates** | `template`, `slot`, `screen … = Template(…)`, `extend screen` on slots | A pilot screen made by `ListPage`, its tests unchanged |
| **P3. The standard ones** | The chosen patterns and the five templates in the standard library, each with its tests on memory and through the web driver | Each standard template renders on the web and on a phone |
| **P4. The pilot, the agents, the documentation** | The pilot's repeated fragments replaced; `reasonr-ux-skills` teaches agents to start a screen from a template; the RFC section, the guide's chapter, the cheat sheet, a lesson | The pilot's screens shorter by the measured share; every test green; the docs' checks pass |

## 4. Decisions (taken 2026-12-21)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | The name of the components | **`primitive` stays** (the author) | `component`; the three levels by relabelling the existing primitives |
| D2 | Patterns and templates | **New declarations in the language, expanded at compile time** | Runtime components: every catalog would implement them |
| D3 | The standard set | **Chosen from what the pilot repeats (P0)** | A set chosen in advance |

## 5. Progress

Built 2026-12-22 (unreleased, branches `v0.8`):

- **P0.** The pilot's 123 screens counted by shape: 41 a card with its fields and actions, 31 a table with its filters and columns (with an action bar or row actions), a few lists, tabs and dashboards; the fragments repeated with the same bindings: the tabs of records in use and archived, in twelve screens.
- **P1.** Done: `pattern`, its kinds (query, command, screen, field, text, value; `kind?` optional), the expansion before the checks (a screen's expanded copy in the program, the files as written), E0717, E0718, W1305, the formatter, the hover on a use, the grammar. Places keep their names (`App.Screen:Type.Method`), so the drivers and the UI coverage see nothing new.
- **P2.** Done: `template`, `slot`, `screen X = Template(…)`, E0719, `extend Screen.Slot`; a line that holds only slots goes when they stay empty.
- **P3.** Done: `ListPage`, `CardPage`, `MasterDetail`, `Wizard` and `Dashboard` in the standard library; their web and phone renders are the primitives' own. `MasterDetail` is one screen whose optional parameter is the opened row: the engine leaves a node pending while a required argument is none (it was an execution fault), the web does not reread it until then. `Wizard` is `Form(steps: true)`: a form's `Section`, `Row` and `Stack` now hold its inputs (sema, the web's and the phone's `Form`, an error's label found in a section), Back and Next in the runtime's texts.
- **P4.** Done: the pilot's twelve archive tabs are the pattern `ArchiveTabs`, the apps' description byte for byte as before. Templates do not shorten the pilot's cards (a card's fields are the screen's own: the template adds its slots' lines), so its cards stay written out; the language's page, the cheat sheet, the UI skill (the templates, `MasterDetail` and `Wizard` too), the guide's chapter 5.6 with its answers.
