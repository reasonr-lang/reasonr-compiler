# Plan 0068. Extending a model without its sources

| | |
|---|---|
| **Basis** | A model's owner ships it to companies that run it as their own. Each company's developers change it for their work: their own fields, an extra check in an existing action, one more filter in a list, a hidden button, an approval step. They do it without the owner's sources and without asking the owner each time; the other tenants keep the base behavior. Today an extension (RFC §21) compiles only together with the base's sources and sees everything in it: every field, private commands, any access. The author (2026-12-26): the aggregates' private fields must not become the contract; with many companies such a contract makes the base rigid, which is what information hiding and encapsulation are for |
| **Status** | Draft (2026-12-26): awaiting the author's decisions (§9). Done before it: E1012 (an extension overrides a rule once) and `reasonr build -o` of a project's root (670fa80) |
| **Repositories** | `reasonr-compiler` (the surface, its checks, `in` members, the package, linking), `reasonr-engine` (tests from a test model, statuses, several programs per deployment, import), `reasonr-postgres` and `reasonr-mongodb` (extension fields and their indexes), `reasonr-web` and `reasonr-mobile` (slots and screen operations), `reasonr-docs` |

---

## 1. Words

- **The base** is the owner's model. **An extension** is a company's change of it, `extensions/<name>/` (RFC §21). The effective model of a tenant is the base plus its extension.
- **The surface** is what the base publishes to extensions (§3). Everything else is **inside** the base.
- **The trust level** of an extension: `owner` (the owner's own team, released with the base) or `customer` (a company's developers). An owner's extension keeps today's full access.
- **The package** is the base compiled for extension developers: the surface, the bytecode, the test model, no source text.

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

| In the surface | What a customer extension may do with it |
|---|---|
| Public commands | Call them; add optional parameters and a check (§4.2) |
| Public queries, their parameters and rows | Call them; add filters, columns and orders to a list (§4.1) |
| Events and their fields | React with `on`, an error cancels the base command |
| The states of public machines | Read them: they are public already in `@when` of public commands and in `wrongState` |
| Declared rules | Override once (E1012) |
| Named slots of screens, `@exported` screens and sections | Add, hide, move, relabel, make read-only (§4.4) |

Not in the surface: the aggregates' fields, private commands and queries, indexes, projections. A customer extension that names one is an error (a new code in E10xx with the element and the surface item to use instead).

- **Own fields** an extension declares on a base entity are stored with the record. The base's code does not see them; the extension reads and writes only them.
- **Access no wider than the base** follows: the extension gets the base's data only through its public queries, and they check the caller.
- **The surface is printed and versioned.** `reasonr surface [--format text|json]` prints it with the `##` texts, the callers, the errors and the channels an operation starts from (the list `callers` builds, plan 0065). `reasonr check --against` compares it with a released version: removing or changing an item is an incompatible change, as the API's E1104–E1108 are today.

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
- **The index** is the compiler's: the index the planner picks for the base query, then the extension's keys. W1240 for an extension speaks of the query's parameters, not of the base's fields. The extension's developer never names a base field.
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

1. `reasonr build --package -o base.pkg`: the surface, the bytecode, the screen descriptions, the test model (§6), the hash. No source text, no inside declarations by name.
2. `reasonr check|build|test --base base.pkg [path]`: an extension is checked against the surface only.
3. Linking: the extension's bytecode with the base's. An overridden rule replaces a function, `on` adds a handler, `in` members wrap a command or a query. The program is the same as compiling together; a test compares the hashes of both ways.
4. The engine: several model files in one deployment, a program per extension chosen by the tenant, as it does today for sources.
5. Optionally the owner signs a package and an extension's build.

## 6. Tests without sources

- `reasonrd test base.test.pkg --extension acme`: the base's tests and the extension's, from the test model.
- A test's status: passed, failed, **excluded** (the reason and who excluded it), **not run** (the reason: no stand, no driver). The JSON report has them all.
- Two modes: **compare** runs the excluded tests too and shows what changed; **daily** skips them and lists them.
- `@required` base tests (tenant isolation, access) cannot be excluded (a new error).
- A failure shows the scenario text (`reasonr scenarios`), the input, the expected and the actual; the base's code is not needed.

## 7. Upgrades and data

- `reasonr upgrade check --extension acme new-base.pkg`: the surface items changed or gone, whether the extension builds, the tests whose result changes (compare mode), where data must move, and whether a downgrade is possible after people save new data.
- The owner runs it over every known extension before a release; it also shows which surface items no extension uses.
- A trial upgrade on a copy of a tenant's data: export, import into a stand, the full run over old records and open processes.
- A field the base adds with the name of an extension's field: a declared move of the values (`@was(acme.justification)`), not E1003 only.
- Import (`reasonrd import`): the event's author and the time it was moved, a record's boundary of trusted history, partial loads into a working tenant with an idempotency key (the source id and version), so a repeat after a failure continues.

## 8. Storage and indexes

- Extension fields are stored with the record (RFC §21.3 leaves the way to the engine). An index joining a base key and an extension key needs them in one table or collection: PostgreSQL columns of the extension or an expression index over jsonb; MongoDB a compound index.
- Installing an extension on a tenant with data builds its indexes online; the engine reports the progress.
- A base's change of the index the planner picks moves the compiler's extension index with it; `upgrade check` lists the rebuilt indexes.

## 9. Decisions for the author

1. **Self-reliance.** Develop, test and build with no link to the owner; a release may pass through the owner's signature. Full autonomy needs §5 whole.
2. **What is disclosed.** The surface, the test scenarios without code, the errors' texts. Not the aggregates' fields, private members, indexes.
3. **Trust levels.** Two (owner, customer), or more?
4. **What may be changed.** Declared rules are replaced; the surface is added to (§4); access, tenant isolation, required tests and the base's invariants hold for every extension.
5. **The administrator.** Reference data, thresholds, labels and reasons are data and change at once; fields, checks, processes and screens go through an extension and a release.
6. **The states of public machines in the surface.** Proposed yes (§3); the alternative is a field the base marks `@exported`.

## 10. Stages

| # | Work | Cases | Size |
|---|---|---|---|
| 1 | E1012; `build -o` of a project's root | rules | Done |
| 2 | Test statuses: excluded and not run with their reasons; `@required` | tests | S |
| 3 | Tests from a test model; compare mode | tests | M |
| 4 | The surface: what is in it, the checks for customer extensions, trust levels, `reasonr surface`, `--against` | contract | L |
| 5 | `in Query`: filters, columns, orders, the compiler's indexes | lists | M |
| 6 | `in Command`: optional parameters and a check | checks | M |
| 7 | Slots and screen operations; fillable required parameters | screens | M |
| 8 | The package: checking against it, then linking and several models per deployment | sources | XL |
| 9 | Import: author, time moved, history boundary, partial idempotent loads | data | M |
| 10 | `upgrade check`, a trial upgrade, over every known extension | upgrades | L |

Stage 2 does not depend on the decisions. Stage 4 comes before 5–8: the surface decides what may be added to, where slots go and what the package holds.

## 11. Not in this plan

- Extending a base enum (a new stage in the base's life cycle): it breaks the base's exhaustive `match`; a separate decision.
- Several independent extensions of one tenant: an order and a conflict error like E1012.
- Two versions of the base in one deployment: tenants move between deployments (`reasonrd tenant move`) instead.
