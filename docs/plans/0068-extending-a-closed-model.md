# Plan 0068. Extending a model without its sources

| | |
|---|---|
| **Basis** | A model's owner ships it to companies that run it as their own. Each company's developers change it for their work: their own fields, an extra check in an existing action, one more filter in a list, a hidden button, an approval step. They do it without the owner's sources and without asking the owner each time; the other tenants keep the base behavior. Today an extension (RFC §21) compiles only together with the base's sources and sees everything in it: every field, private commands, any access. The author (2026-12-26): the aggregates' private fields must not become the contract; with many companies such a contract makes the base rigid, which is what information hiding and encapsulation are for |
| **Status** | Approved (2026-12-26): the author's decisions in §9, in work stage by stage (§10). Done before it: E1012 (an extension overrides a rule once) and `reasonr build -o` of a project's root (670fa80) |
| **Repositories** | `reasonr-compiler` (the surface, its checks, `in` members, the package, linking), `reasonr-engine` (tests from a test model, statuses, several programs per deployment, import), `reasonr-postgres` and `reasonr-mongodb` (extension fields and their indexes), `reasonr-web` and `reasonr-mobile` (slots and screen operations), `reasonr-dist` (the offline bundle), `reasonr-docs` |

---

## 1. Words

- **The base** is the owner's model. **An extension** is a company's change of it, `extensions/<name>/` (RFC §21). The effective model of a tenant is the base plus its extension.
- **The surface** is what the base publishes to extensions (§3). Everything else is **inside** the base.
- **Two trust levels** (§9.1, 9): an **owner's** extension lives in the base's module and sees everything, as today; the owner mends it when the base changes. A **customer's** extension sees only the surface: every extension built against a package is one, and an extension in the base's module is one when it says so, `trust(customer)` in any of its files.
- **The package** is the base compiled for extension developers: the surface, the declarations without their bodies, the base's IR, the test model's scenarios, no source text.

## 2. The cases

| Case | Today |
|---|---|
| Two changes in one extension override the same rule | Fixed: E1012 |
| What an extension may change and rely on | Everything: private commands, any field, a query with no roles over a `@sensitive` field |
| Build and test an extension on a version received earlier | Needs the base's sources; a model file holds one model, a deployment from a model file serves one model to all tenants |
| Know that a change broke nothing | A test model cannot be run without sources; excluded tests vanish from the report; a test with no stand has no status |
| Upgrade the base and keep the changes | A clashing field fails to build (E1003) only with sources; a moved notification is caught by tests only |
| An extra check in an existing action | Redeclaring a command is E1003; a pattern works through a private command and the aggregate's state in `on` |
| One more filter in an existing list | Impossible: a base query's parameters cannot be extended; an extension's own query reads the fields directly |
| Hide, move, relabel a screen element; a part with two lines | Only adding lines; E1011 when a part has two lines |
| A step the base does not have | An extension's own machine on the base entity works; `extend` of an enum is E1002 |
| Moving old data with its meaning | `reasonrd import` into an empty tenant only; `by` is lost; no partial or repeated loads |

## 3. The surface

The base publishes what its consumers already see. Most of it is public today for the screens, the API and MCP.

| In the surface | What an extension may do with it |
|---|---|
| Public commands | Call them; add optional parameters and a check (§4.2) |
| Public queries, their parameters and rows | Call them; add filters, columns and orders to a list (§4.1) |
| Events and their fields | React with `on`, an error cancels the base command |
| The states of public machines | Read them: they are public already in `@when` of public commands and in `wrongState` |
| Declared rules | Override once (E1012) |
| Named slots of screens, `@exported` screens and sections | Add, hide, move, relabel, make read-only (§4.4) |

Not in the surface: the aggregates' fields, private commands and queries, indexes, projections. An extension that names one is an error (a new code in E10xx with the element and the surface item to use instead).

- **Own fields** an extension declares on a base entity are stored with the record. The base's code does not see them; the extension reads and writes only them.
- **Access no wider than the base** follows: the extension gets the base's data only through its public queries, and they check the caller.
- **The surface is printed and versioned.** `reasonr surface [--format text|json]` prints it with the `##` texts, the errors a command raises and the screens an operation is on. `reasonr surface --against old.json` compares it with a released version: removing or changing an item is an incompatible change, as the API's E1104–E1108 are today.
- **The check** is E1014: a customer's extension that names an item inside the base; the message says what to use instead (the public commands that reach a private one, `in Command`, a public query).

## 4. The language

All the additions are members inside `extend`, the way `in Actions` adds to a screen's part today.

### 4.1. A list: `in Query`

```rr
# extensions/acme/contexts/Hiring/application.rr
extend Application
  score int?

  ## A recruiter scores the candidate from 1 to 10
  command(recruiter) Rate(points int)
    scored(points: points)

  event scored(points int)
    score = points

  ## Only the candidates scored at least this
  @sorts(best: [desc(score)])
  in Board(minScore int?)
    .where(score >= minScore?)
    .select(score)

extend screen Applications
  in Columns
    score
```

- The parameters join the base query's; a list's filters come from its optional parameters, so `minScore` shows beside the base's filters. `@sorts` adds orders to the base's sort enum.
- `.where` reads own fields and the row's columns that are a record field as is. `.select` names own fields: the row gets them in this tenant's model.
- **The index** is the compiler's. A search is static: the base query's conditions, the extension's and every order are in the text, so the compiler knows every shape a caller can ask for, as the planner does today (W1240). For every order of the list it needs one index: the conditions always there (equalities without `?`), then the extension's equalities, then the order's keys. An own range condition (`score >= minScore?`) is in an index only when the order sorts by it; with another order the store reads the base's index in that order and drops the rows that fail, page by page.
- An example. The base searches `status == booked` with the orders `newest` and `oldest`; the extension adds `minScore` and `best`. The compiler adds one index, `(status, desc(score))`, for `best`; `newest` with `minScore` reads the base's `(status, desc(bookedAt))`. The index names a base field, but it lives in the engine, not in the extension's code, and the compiler rebuilds it when the base changes (§8).
- W1240 for an extension names the query's parameters and orders, never a base field: "Board(minScore) by newest reads every booked row: few rows pass minScore, offer the order best".
- A base query that builds its page itself (`pageOf`) or whose source is not its own type cannot be extended (a new error).

### 4.2. A command: `in Command`

```rr
extend Application
  justification string?

  ## After an interview a refusal needs a justification
  in Reject(text string?)
    if stage == interviewed && text == none
      justificationRequired()
      return
    justified(text: text)

  ## The external system and the timer do not pass the form: the same check
  on rejected
    if stage == interviewed && after.justification == none
      justificationRequired()

  event justified(text string?)
    justification = text

  error justificationRequired
```

- Only optional parameters (a new error for a required one): an old client stays compatible by format and gets the error only when the check needs the value.
- The body runs before the base's, in the same unit of work. The form, the API and MCP of the tenant get the parameter; other tenants do not.
- The body reads the parameters, own fields and the states of public machines.

### 4.3. `on` for a customer extension

A reaction sees the event's fields, the source `id`, the states of public machines, own fields and `after` of own fields. The base's other fields are not visible (today they are, read-only).

### 4.4. Screens: slots and operations

- A base names a slot: `Actions(slot: approval)`. An extension adds to it as to a part today: `extend screen ApplicationPage` with `in approval`. A part with several lines is reached by its slot, so E1011 has a fix.
- Lines inside `extend screen`: `hide Offer`, `move reason before stage`, `label(Reject, "Reject with a reason")`, `readonly reason`. They name model elements, not texts or positions.
- A slot or an element gone from the base fails the extension's build.
- A new check: a required parameter of a command must be fillable on a screen by a role that may run the command (the reachability graph of plan 0067, extended to a form's fields).

### 4.5. Own processes: a context of the extension

A process the base does not have (an approval with a deputy and a history) is the extension's own bounded context. It reaches the base through an ACL: `on Base.Type.event` in the same unit of work, the base's public queries, `@exported` screens and sections (plan 0066). A list over its own copy of base rows works today. Two things are missing: an ACL against a package (§5), and calling a base public command from an extension's command.

## 5. The package and linking

1. `reasonr build --package -o base.pkg`: the surface (the text a developer reads), the declarations without their bodies (types, fields, signatures, screens: what the schema of the stored data names already; the compiler reads them, a developer is not shown them), the base's IR with the tests compiled, the scenarios (§6), the hash. No source text: no body of a command, a query, a rule, a reaction or a test.
2. `reasonr check|build|test --base base.pkg [path]`: an extension is checked against the surface only.
3. Linking, in IR: the extension's functions with the base's. An overridden rule replaces a function, `on` adds a reaction (and the base's commands that raise its event call it), `in Command` takes the command's name and calls the base's body after its own, `in Query` adds conditions, orders and columns to the base's search. What the schema learns from bodies (the reads of a query, the callers of a type) comes from the base's. The program is the same as compiling together; a test compares both ways.
4. The engine: several model files in one deployment, a program per extension chosen by the tenant, as it does today for sources.
5. Optionally the owner signs a package and an extension's build.
6. **Offline.** The package and the tools work with no network: the compiler, the engine, the test drivers and their stands, the UI catalogs with their npm packages, the images, the documentation and an offline license, in one bundle per version (`reasonr-dist`).
7. **Hidden from the owner.** An extension may stay closed to the owner too: the owner gets its compiled package, as the company gets the base's. Signing signs the compiled package.

## 6. Tests without sources

- `reasonrd test base.test.pkg --extension acme`: the base's tests and the extension's, from the test model.
- **No test code** is disclosed: the package holds the base's tests compiled and their scenarios (`reasonr scenarios`), not their text.
- **Stands.** On-premises everything runs on the company's hardware: the bundle has the stands of the web driver (browsers), the mobile driver (an Android emulator; iOS needs a Mac) and load. In the owner's cloud the owner gives the stands.
- A test's status: passed, failed, **excluded** (the reason and who excluded it), **not run** (the reason: no stand, no driver). The JSON report has them all.
- Two modes: **compare** runs the excluded tests too and shows what changed; **daily** skips them and lists them.
- `@required` base tests (tenant isolation, access) cannot be excluded (a new error).
- A failure shows the scenario text (`reasonr scenarios`), the input, the expected and the actual; the base's code is not needed.

## 7. Upgrades and data

- `reasonr upgrade check --extension acme new-base.pkg`: the surface items changed or gone, whether the extension builds, the tests whose result changes (compare mode), where data must move, and whether a downgrade is possible after people save new data.
- Before a release the owner verifies every consumer contract it holds (§7.1).
- A trial upgrade on a copy of a tenant's data: export, import into a stand, the full run over old records and open processes.
- A field the base adds with the name of an extension's field: a declared move of the values (`@was(acme.justification)`), not E1003 only.
- Import (`reasonrd import`) stays a one-time move into an empty tenant; a repeat after a failure starts again in a new empty tenant, so no partial loads. To add: the event's author and the time it was moved, and a record's boundary of trusted history (§7.2).

### 7.1. Consumer contracts

A company's extension is a consumer of the base. Its contract with the base has two parts:

- **What it uses**, from the compiler: a build against the package lists every surface item the extension names (`reasonr build --contract -o acme.contract`). No extension code is in it.
- **What it expects**, from the company: tests in `*.contract.rr` that name only the base's surface, given base commands, then base queries, events and errors. They state the base's behavior the extension relies on ("a refusal after an interview raises `rejected`"), not the extension's own.

The company gives the owner the compiled contract; its code stays closed. The owner keeps every consumer's contract beside the base (`contracts/<consumer>/`):

- `reasonr contracts verify` runs them all before a release. A removed surface item or a broken expectation fails the base's build with the consumer's name.
- `reasonr contracts usage` lists the surface items no consumer uses, so they can be deprecated and removed.
- The exclusions of base tests an extension made (§6) are in its contract, so the owner sees where a company changed the base's behavior.
- A company that gives no contract gets the surface's versioning only (§3).

### 7.2. Sources with only the last state

- **A start entry:** the history begins with "moved on <date>" and the state of then; reports over events miss the record's past.
- **One reconstructed event:** "the state as of <the source's last change>", dated so.
- **Reconstructed facts:** an event for each fact the source has a date of (applied, interviewed, closed), marked reconstructed, with no author; reports over events count the past.

Proposed: reconstructed facts where the source has the dates, a start entry otherwise. The record's screens show the boundary ("history before 2026-03-01 is reconstructed").

## 8. Storage and indexes

- Extension fields are stored with the record (RFC §21.3 leaves the way to the engine). An index joining a base key and an extension key needs them in one table or collection: PostgreSQL columns of the extension or an expression index over jsonb; MongoDB a compound index.
- Installing an extension on a tenant with data builds its indexes online; the engine reports the progress.
- A base's change of the index the planner picks moves the compiler's extension index with it; `upgrade check` lists the rebuilt indexes.

## 9. Decisions

### 9.1. The author's decisions (2026-12-26)

1. **Self-reliance is full:** develop, test, build and run with no link to the owner and no network (§5, items 6 and 7). An extension's code may be hidden from the owner.
2. **What is disclosed:** the surface and the test scenarios. Not the source text, the tests' code, the aggregates' fields, private members or indexes.
3. **What may be changed:** declared rules are replaced; the surface is added to (§4); access, tenant isolation, required tests and the base's invariants hold for every extension.
4. **The full run:** the base's tests and the extension's from the test model; every difference is an exclusion with a reason and an author, or a failure; a test with no stand is "not run". On-premises every stand is on-premises; otherwise the owner's cloud gives them.
5. **The administrator:** reference data, thresholds, labels and reasons are data and change at once; the order and visibility of screen elements, fields, checks and processes go through a release.
6. **A rule several companies want moves into the base.**
7. **Consumer-driven contracts** between the base and the extensions (§7.1).
8. **Moving old data is one-time.**

### 9.2. The open questions, decided (2026-12-26)

9. **Trust levels: two** (§1): the owner's extensions see everything, the customers' the surface.
10. **The indexes are the compiler's** (§4.1).
11. **The states of public machines are in the surface** (§3).
12. **A company's developer accepts an exclusion of a base test**; `@required` tests cannot be excluded, and the exclusions are in the contract the owner sees (§7.1).
13. **The history boundary**: reconstructed facts where the source has the dates, a start entry otherwise (§7.2).

## 10. Stages

| # | Work | Cases | Size |
|---|---|---|---|
| 1 | E1012; `build -o` of a project's root | rules | Done |
| 2 | Test statuses: excluded and not run with their reasons; `@required` | tests | S |
| 3 | Tests from a test model without their code; compare mode | tests | M |
| 4 | The surface: what is in it, the checks for extensions, `reasonr surface`, `--against` | contract | L |
| 5 | `in Query`: filters, columns, orders, the compiler's indexes | lists | M |
| 6 | `in Command`: optional parameters and a check | checks | M |
| 7 | Slots and screen operations; fillable required parameters | screens | M |
| 8 | The package: checking against it, linking, several models per deployment; an extension hidden from the owner | sources | XL |
| 9 | Consumer contracts: `--contract`, `*.contract.rr`, `contracts verify`, `contracts usage` | contract | M |
| 10 | `upgrade check` and a trial upgrade on a copy of a tenant | upgrades | L |
| 11 | The offline bundle: tools, images, npm packages, documentation, stands, an offline license | delivery | L |
| 12 | Import: author, time moved, history boundary | data | S |

Sizes: S days, M up to two weeks, L up to a month, XL more. Stage 4 comes before 5–10: the surface decides what may be added to, where slots go, what the package and a contract hold.

## 11. Not in this plan

- Extending a base enum (a new stage in the base's life cycle): it breaks the base's exhaustive `match`; a separate decision.
- Several independent extensions of one tenant: an order and a conflict error like E1012.
- Two versions of the base in one deployment: tenants move between deployments (`reasonrd tenant move`) instead.
