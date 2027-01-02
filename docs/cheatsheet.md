# ReasonR in brief

A cheat sheet of the language for writing a model: the syntax, the catalog and what the language does not have. The full description is the [RFC](https://reasonr.dev/docs/specification/rfc/) (§ numbers below); the work loop and the tools are in [AGENTS.md](../AGENTS.md). Every `rr` block here parses (`go test ./internal/parser`), and the example in §3 passes `reasonr check` and its tests.

## 1. Lexis

- Blocks are indented by **exactly 2 spaces**; no tabs. One statement per line; a long expression wraps inside parentheses, a trailing comma allowed.
- **No colons in declarations**: `name Type`, `command(admin) Cancel(reason string)`. A colon only passes an argument (`cancelled(why: reason)`) or writes a map (`["a": 1]`).
- `#` is a comment, `##` documents the next declaration for people (`explain`, LSP, OpenAPI, the title of an MCP tool); `@mcp("…")` describes a public command or query for an agent.
- Names: types, apps, screens, primitives, **public** commands and queries — `PascalCase`; fields, parameters, events, errors, notifications, indexes, rules, roles, variables, enum values, **private** commands and queries — `camelCase`. Visibility is the case of the first letter; there is no `public`.
- Literals: `1_000`, `10.50`, `"Ride {rideId}"` (interpolation; literal braces `{{ }}`, so a regex is `"[0-9]{{1,5}}"`), `true`, `none`, `30s` `5m` `2h` `1d`, `date"2026-10-02"`, `timestamp"2026-10-02T12:00:00Z"`, `time"09:30"`, `zone"America/Chicago"`, `[a, b]`, `["k": 1]`, `[:]`.
- Logic is `&&`, `||`, `!`, `in`, `!in`, `== none`; `and`, `or`, `not`, `is` are ordinary names.
- **Annotations** go above a declaration or in front of a parameter (§6.5):

| Annotation | On |
|---|---|
| `@sensitive`, `@sensitive(subject)` | fields, parameters (sensitive data: personal data, tokens, secrets, §20); a sensitive field's file is sealed with the subject's key and forgotten with it |
| `@file(kind: image\|pdf\|any, max: 10MB)` | a `file`, `list<file>` or `set<file>` field or parameter: its media kind and largest size (KB, MB, GB), checked on upload (`?for=Type.Method.param`) and by the command — `invalidArgument(path:, rule: "limits")` (E1243, plan 0049) |
| `@unique(error)`, `@text`, `@recent` | indexes |
| `@create` | a command whose id the engine issues (`id uuid`/`sequence`) |
| `@when(state, …)`, `@when(field: [a, b])` | a command allowed only in those states of a machine |
| `@title("…{param}…")` | apps, screens; commands, events, errors, notifications — their text for people (§14) |
| `@mcp("…")`, `@mcp(hidden)` | public commands, queries and their parameters: the description for an agent, or kept from agents (§31.3.2) |
| `@sorts(name: [keys], …)` | a query: the orders a caller picks |
| `@cache(1h)` | an external query |
| `@slo(p99: 10ms)` | a command or a query: its objective by percentile (p50, p80, p95, p99); its alert fires over it, `reasonr check --slo` lists the calls without one (plan 0048) |
| `@rarely("the year-end closing")` | a command or a query that runs rarer than the usage window by design: `reasonrd usage report` lists it apart (plan 0051) |
| `@nocorrect` | an aggregate or actor no operator corrects (`reasonrd entity correct`, plan 0051): a mistake is put right by the model's own commands |
| `@freetext`, `@freetext(sensitive)`, `@freetext(patterns: ["BK-[0-9]{{6}}"])` | a string field or parameter a person types: the engine's egress guard scans it for personal data before an external model sees it (plan 0054, E1244, W1022) |
| `@was(old)` | a renamed published name (§31.3.1) |
| `@default` | a scope applied to every caller |
| `@configurable` | an actor whose permissions are data |
| `@language(en)`, `@platforms(web)`, `@auto` | apps |
| `@feature(flag)` | tests |
| `@lesson("…")` | tests: a lesson for a trainee, its steps' `##` the hints (plan 0045) |
| `@required` | base tests no extension may exclude: tenant isolation, access (E1013, plan 0068) |
| `@pending("reason")` | tests: checked, run only with `reasonrd test --pending`; not with `@required` or `@lesson` (E0809, plan 0069) |
| `@recent`, `@append`, `@large` | aggregates: hints for the store |
| `@sharded(8)` | a counter only blind writes add to (`count = count + n` from the parameters): spread over n rows, summed on read (E1281, plan 0049); a command that reads the counter it adds to is no blind write (W1280) |

## 2. Types and expressions

| Type | Notes |
|---|---|
| `int` (32-bit), `bigint`, `decimal` (money), `float` | no implicit conversions: `decimal(x)`, `int(x)`, `string(x)` |
| `string`, `bool`, `uuid`, `bytes` | |
| `date`, `time`, `timestamp`, `duration`, `zone` | `timestamp + duration`; zones §15.2 |
| `T?` | the only nullable form; `none`; checked before use |
| `list<T>`, `set<T>`, `map<K, V>` | immutable; `set` and `map` keep insertion order |
| `Order.Id`, `Timer.Id`, `Fanout.Id` | nominal ids; no default, so an id field is `T?` |
| `page<T>`, `PageRequest` | `page.items`, `.next`, `.total`, `.totals`; `PageRequest` is `size 20` by default; `pageOf(items: rows, next: cursor)` — a page a query builds of rows it computed |
| `file` | `id`, `name`, `media`, `size`; tests make one with `file(name:, media:, size:)`; a file no row references is removed a day later |
| `Permission`, `Scope` | strings at run time: `Driver.Suspend`, a scope name |

- Operators by precedence: `.` `?.` `()` `[]` → `-x` `!x` → `*` `/` `%` → `+` `-` → `??` → comparisons, `in`, `!in` → `&&` → `||`.
- Built-in values: `id`, `now`, `today`, `me` (the calling actor), `caller.roles`, `after` (the entity with this command's events applied), `hasErrors`, `new T.Id`.
- Functions: `int`, `bigint`, `float`, `decimal`, `string`, `abs`, `min`, `max`, `round(x, n)`, `floor`, `ceil`, `pageRequest(size:, cursor:)`.
- Strings: `.length`, `.trim()`, `.lower()`, `.upper()`, `.startsWith(s)`, `.endsWith(s)`, `.contains(s)`, `.matches(regex)` (the whole string), `.replace(old, new)` (every occurrence), `.left(n)` and `.right(n)` (the first or the last n characters), `.fill(values map<string, string>)` (each `{{{{name}}}}` written in the text by its value in one pass; an unknown name stays). An entity's identifier from a uuid's text: `Order.Id.parse(text)` gives `Order.Id?` (none when the text is not a uuid). Two sets of one type: `a + b` is their union, `a - b` what `a` has and `b` has not.
- Values: `v.with(field: x, …)` is a copy of `v` with the named fields changed, the others as they are.
- Collections: `.count`, `.isEmpty`, `.contains(x)`, `.with(x)`, `.without(x)`, `.first`, `.last`, `.at(i)`, `.get(k)`, `.put(k, v)`, `.keys`, `.values`, `.sum`; `.first`/`.last`/`.at`/`.get` are optional.
- Time: `.date`, `.addDays(n)`, `.between(a, b)`, `duration.seconds`, `at.dateIn(z)`, `.timeIn(z)`, `.hourIn(z)`, `.weekdayIn(z)`, `day.at(t, z)`, `day.addMonths(n)`, `day.month`, `day.weekday`, `t.hour`, `t.minute` (a `time`).
- Optionals: `x?.field`, `x ?? fallback`; after `if x == none` + `return`, `x` is `T` (smart cast).

## 3. A model in one file

A flat module (`*.rr` at the root) is one unnamed bounded context. In a project the same declarations go into `src/contexts/<Context>/`.

```rr
# ride model: roles, an enum, values, an actor, an external system, an aggregate
role admin
role dispatcher
role matching

enum RideStatus
  booked
  assigned
  completed
  cancelled

value Money
  amount decimal
  currency string

  check(amount >= 0)

  times(k decimal) Money
    return Money(amount: round(amount * k, 2), currency: currency)

value RideRow
  rideId Ride.Id
  rider string
  status RideStatus
  bookedAt timestamp

value RideCard
  rider string
  status RideStatus
  fare Money
  driver Driver.Id?

value RideEvent
  name string
  text string
  at timestamp

value DriverOption
  driverId Driver.Id
  name string

actor Driver
  id uuid
  name string
  ride Ride.Id?

  index byName(name)

  command(admin) Hire(driverName string)
    if [id]
      alreadyHired()
      return
    hired(driverName: driverName)

  command take(rideId Ride.Id)
    took(rideId: rideId)

  event hired(driverName string)
    name = driverName

  event took(rideId Ride.Id)
    ride = rideId

  error alreadyHired

  query(dispatcher, admin) Find(text string?) list<DriverOption>
    return [Driver]
      .sort(name)
      .limit(50)
      .select(DriverOption(driverId: id, name: name))

external(matching) Matching
  request findDriver(rideId Ride.Id, timeout Timer.Id)

## A ride from booking to the end
aggregate Ride
  id uuid
  rider string
  fare Money?
  status RideStatus
  driver Driver.Id?
  bookedAt timestamp
  search Timer.Id?

  machine(status, [
    booked: [assigned, cancelled],
    assigned: [completed, cancelled],
  ])
  timeout(booked, after: 10m, go: cancelled)

  index byStatus(status, desc(bookedAt))
  index byBookedAt(desc(bookedAt))
  @unique(riderBusy)
  index byRider(rider)

  @create
  @title("Book a ride for {riderName}")
  command(dispatcher, admin) Book(riderName string, price decimal)
    if riderName.trim() == ""
      nameRequired()
    if price <= 0
      badPrice(price: price)
    if hasErrors
      return
    let t = schedule(at: now + 60s, run: searchAgain())
    booked(name: riderName.trim(), amount: Money(amount: price, currency: "USD"), at: now, timer: t)
    Matching.findDriver(rideId: id, timeout: t)
    rideBooked(rideId: id)

  command searchAgain()
    if status == booked
      let t = schedule(at: now + 60s, run: searchAgain())
      searching(timer: t)

  @when(booked)
  @title("Assign {driverId}")
  command(matching) DriverFound(driverId Driver.Id)
    if ![driverId]
      unknownDriver()
      return
    cancel(search)
    assigned(to: driverId)
    [driverId].take(rideId: id)

  @when(booked, assigned)
  command(dispatcher, admin) Cancel(reason string)
    cancelled(why: reason)

  @title("Booked for {name}")
  event booked(name string, amount Money, at timestamp, timer Timer.Id)
    rider = name
    fare = amount
    bookedAt = at
    search = timer

  event searching(timer Timer.Id)
    search = timer

  @title("Assigned")
  event assigned(to Driver.Id)
    driver = to
    status = assigned

  @title("Cancelled: {why}")
  event cancelled(why string)
    status = cancelled

  notification rideBooked(rideId Ride.Id)

  @title("Enter the rider's name")
  error nameRequired
  @title("{price} is not a price")
  error badPrice(price decimal)
  error unknownDriver
  error riderBusy
  error notFound

  ## The rides, newest first
  @sorts(newest: [desc(bookedAt)], oldest: [bookedAt])
  query(dispatcher, admin) Board(withStatus RideStatus?, order RideBoardSort?, pageReq PageRequest) page<RideRow>
    return [Ride]
      .where(status == withStatus?)
      .sort(order)
      .page(pageReq)
      .totals(status)
      .select(RideRow(rideId: id, rider: rider, status: status, bookedAt: bookedAt))

  query(dispatcher, admin) Card(rideId Ride.Id) RideCard
    let r = [rideId]
    if r == none
      notFound()
      return
    return RideCard(
      rider: r.rider,
      status: r.status,
      fare: r.fare ?? Money(amount: 0, currency: "USD"),
      driver: r.driver,
    )

  query(dispatcher, admin) History(rideId Ride.Id, pageReq PageRequest) page<RideEvent>
    return history(rideId, pageReq)
```

What the example shows:

- **Fields change only in events**; an event body is assignments only (no `if`, calls, `now`, `new`). Event parameters must not share names with fields, nor command parameters with fields or variables (E0103).
- **An error does not stop a command**: collect them, then `if hasErrors` / `return`. Any error at the end cancels every effect of the unit of work; errors cannot be caught.
- **A command may**: raise its events, call its own commands (`searchAgain()`), call another entity's command by id (`[driverId].take(…)`, `[x]?.cmd(…)` only if it exists), create an entity by calling a command on a new id, check existence (`if [x]`, `if ![x]`), notify (`rideBooked(…)`, `to: actorId`, `to: role(dispatcher)`), raise errors, `schedule`/`cancel` timers, send external requests, write or `delete` a projection row, `forget(id)`, `fanout(…)`. **It may not**: read another entity's fields, call a query, wait for an answer, return a value.
- **Access** in parentheses, any one passes: a role, an actor type (`me` is its id), `self`, a field holding the caller (`customer`); none — any authenticated caller.
- **A query** returns a value object, `list<V>` or `page<V>`, reads its own type (`[id]` is the record, `[Ride]` the search source) and calls other types' queries; no effects. Every path ends with `return value` or an error and a bare `return`.
- **A state machine** (§15.1): `machine(field, [state: [next…]])` (`, start: [states]` — the states a record is created in), `timeout(state, after:|at:|every:, go: state|run: cmd())`, `on enter(state)`, `on leave(state)`, `group(name, [states])`, `@when`; a wrong move is `wrongTransition`, a guarded command in another state `wrongState`, on a record that does not exist `notFound`; the change is checked at the end of a command called from outside the type. `match value` with arms of values and `else`.
- **History** (§15.2): a query returning rows with `name`, `text` (the event's `@title`), `at`, `by` (who made it; `… impersonated by …` when someone acted as another), `args` from `history(id, pageReq)` or `history(id, n)`.

## 4. Searching

```rr
# a Ride with a field base and an index @text byWords(rider) assumed
query(dispatcher) Waiting(fromBase Base.Id?, term string?, pageReq PageRequest) page<RideRow>
  return [Ride]
    .where(status == booked)
    .where(byWords.matches(term))
    .where(base == fromBase?)
    .sort(desc(bookedAt))
    .page(pageReq)
    .select(RideRow(rideId: id, rider: rider, status: status, bookedAt: bookedAt))
```

- `.where(field op expr)` — `&&` of comparisons of a record field with an expression of parameters; repeated `.where` join with `&&`. No `||` (E0501), no `!=` (E0503), no field-to-field comparison (E0501).
- `value?` — an optional condition: `.where(base == fromBase? && bookedAt >= since? && status in withStatuses?)` drops each condition whose value is `none` before the search (a list screen's empty filter). A value that may be `none` without `?` is E0504 (compare with `none` to find the records without one); `.filter(field: value)` is gone (E0513, the fix rewrites it).
- `.where(byWords.matches(term))` — word-prefix search over an `@text index byWords(name)` with one key.
- `.sort(keys)` or `.sort(order)` with an `@sorts` enum parameter (`<Type><Query>Sort`; a table header sorts by a column named like an order, `<name>Desc` reverses it; other orders are chosen among the filters).
- A field that may be `none` compares as SQL's null: `signing >= from?` leaves out the records without it, `signing == none` finds them.
- `.page(pageReq)` (a page, by cursor or by `number`) or `.limit(n ≤ 100)` (a list) is required (E0505, E0506); `.totals(enumField)` after `.page` counts by value; `.select(V(...))` comes last, bare names are record fields.
- Indexes: `index byX(a, desc(b))`, a path into a value allowed. The planner picks one by the conditions given; W1240 warns when none covers the conditions always there and the order (`where` equalities first, then the sort keys; an optional equality may stand in the prefix; one index serves both directions).

### Reports: aggregate searches over events

```rr
# a Ride whose events completed(at, inClass, amount) and cancelled(at, inClass) assumed
query(admin) Days(from date, to date, pageReq PageRequest, z zone = callerZone) page<DayRow>
  return [Ride.events]
    .where(at != none && at >= from.at(time"00:00", z) && at < to.addDays(1).at(time"00:00", z))
    .group(day: at.dateIn(z), classCode: inClass ?? "")
    .sort(desc(day), classCode)
    .page(pageReq)
    .select(DayRow(day: day, classCode: classCode, rides: count(if: event == "completed"), revenue: sum(amount, if: event == "completed")))
```

- **Sources:** `[T.event]` (one event's rows) or `[T.events]` (every event of the type). A row's columns are the event's fields (a value's fields each its own: `price.amount`) and `id`, `event`, `committedAt`, `committedBy` (who made the unit: optional, the audit); in `[T.events]` every field's column is optional (an event without it reads `none`): check it (`at != none && …`) and the rest of the filter, the groups and the aggregates read it as set, or give a value (`inClass ?? ""`).
- **None is not true:** a comparison with `none` is none, as in SQL — `source == "CALL"` does not count a row without a source; an optional parameter filters when given, `(role == none || roleName == role)`.
- **Group and aggregate:** `.group(key: expr, …)`, then `count()`, `sum`, `avg`, `min`, `max`, `countDistinct`, `quantile(x, q)`, each with `if: cond`; `.having`, `.sort` by keys and aggregates (`desc(sum(amount))`). Without `.group` the search is one value, the totals.
- **Answers:** `.page(pageReq)` or `.limit(n ≤ 100)`, or the query returns `stream<Row>` (every group, sent as the store reads them: NDJSON, CSV, XLSX). Buckets: `dateIn`, `hourIn`, `weekIn`, `monthIn` in a zone; `callerZone` is the user's.
- **Rollups:** `rollup Name from T.event` with a `group` line and measures, kept as the events come; `[Name]` reads them at once (a dashboard).
- **Events carry what reports need:** the class, the amount, the time of the fact on the event itself (a report reads events only); a correction carries its change. A new event field has a default or is optional (E1102); a report moved to another type keeps its permission with `@was(Type.Method)`.
- **Screens:** `LineChart`, `BarChart`, `Funnel`, `PivotTable` over a page, `PeriodInput` (a value of `from` and `to`), `ExportButton` over a stream.

## 5. More declarations

```rr
## A row per ride, written whole by the entity that has the data
projection RideMart
  id Ride.Id
  rider string
  status RideStatus
```

- **Projection** (§16): `[martId]`, `[RideMart]` in its queries; upsert from a command `RideMart(id: RideMart.Id(id), rider: rider, status: status)` passing every non-optional field (E0305); `delete(martId)`.
- **Inner entity** (§10.7): `entity Trip.Offer` in its aggregate's context; private commands, events, errors, rules only; addressed inside the aggregate as `[offer]`, `[Offer]`, `[new Offer.Id].open(…)`. No machine or timeout of its own: the aggregate schedules a timer that names the inner id (`schedule(at: now + 31s, run: offerExpired(offerId: o))`).
- **Identifier strategies**: `id uuid`, `id sequence`, `id string`, `id KeyValue` (composite, made as `Shift.Id(ShiftKey(…))`). A `uuid`/`sequence` id comes from `new` or `@create`, never from a key (E0216).
- **Rule**: `rule perKm(cls RideStatus) decimal` — a pure function of the entity an extension may override, once (E1012).
- **Prepare** (§15.5): the first statement of a command; typed `let`s read by id, own-context queries and ACL queries, external queries; the body sees them read-only.

```rr
command(clerk) Book(tariff Tariff.Id)
  prepare
    let p Price = Tariff.rateOf(tariffId: tariff)
  priced(amount: p.amount)
```

- **External system** (§18): `external(role) System` with `request name(params[, timeout Timer.Id])` (fire after commit, the answer is a public command of that role), `query name(params) Result` (synchronous, only from queries and `prepare`, `@cache`) and `stream name(key T.Id) reads T.Query` (text the system sends to a record's subscribers, never stored; shown by `StreamText(source: System.name)`, plan 0065). **Fake** in `*.fake.rr`: `fake System` with fields, events, setup commands, request bodies that call model commands and query bodies that read the fields.
- **Native module** (§15.7): `native H3` with `type Cell` and `cell(lat float, lon float, res int) Cell`; called as `H3.cell(…)`.
- **Fan-out** (§15.8): `fanout(over: Unit.offline(atBase: base), run: deliver(text: body))`.
- **Timers**: `let t = schedule(at: now + 20s, run: expire())`, keep `t` in a field through an event, `cancel(t)`.
- **Traits** (§15.4): `trait Archivable<Who>` with fields, commands, events, errors, queries, machines; `aggregate Color(Archivable<Staff>)`; `Self` is the including type; project traits live in `src/traits/`.
- **Feature flag** (§23.4): `feature tips(since: date"2026-11-07")`; read as a `bool` (`if tips`), not in events; one flag per condition; tests switch it on with `@feature(tips)`.
- **Scopes** (§15.3): a pure body returning `true`, `false` or `&&`-joined field conditions over the type.

```rr
## Employees see the drivers of their bases
@default
scope EmployeeDrivers(me Employee) Driver
  let a = Employee.access(employeeId: me)
  if a.all
    return true
  return base in a.bases
```

- **Configurable roles**: `@configurable actor Employee(std.HasRoles<Role, admin>)` with `aggregate Role(std.Role<admin>)` (commands `Define`, `Grant`, `Revoke`, `GrantScope`, `RevokeScope`; `AssignRoles` on the actor); `permissions(DriverDesk, [Driver.Suspend, Driver.Reinstate])` names a group.
- **Sensitive data** (§20): `@sensitive` on the field and on every parameter it comes through, optional types, `forget(id)`; never in an error's argument (E0908); a query's answer value holds its subject's id, `@sensitive(member) email` (E0909).

## 6. Bounded contexts and ACLs

- Layout: `src/contexts/<Context>/` (model, `*.acl.rr`, screens, its own primitives, tests, fakes, `texts.*.rr`), `src/apps/<App>/app.rr`, `src/primitives/` (shared), `src/sections/` (shared sections), `src/traits/`, `src/extensions/<name>/`. Folders inside a context only group files (the suffix is the kind); convention: `context.rr`, `model/`, `screens/`, `primitives/`, `acl/`, `tests/`, `demo/`, `perf/`, `i18n/`.
- A primitive that names a context's type is that context's own (`contexts/Booking/primitives/ride.rr`: `primitive RideMap binds(Trip)`, full name `Booking.RideMap`), seen only by its screens; a shared one in `src/primitives/` names no context type (E1425).
- A primitive parameter `move(to K) command` is a command the primitive calls for a row of its data (a board moving a card): `Kanban(Deal.Board, column: stage, move: Deal.Move)` — the target and the other arguments from the row, the passed values by name, the screen and constants (no form; E0708 otherwise); the implementation gets `move(row, to): Promise<boolean>`.
- A target the layout computes may read the screen's parameters and `me`: `Edit([WeekPlan.Id(WeekKey(seller: seller, monday: monday))].Set)` — the server builds it. An app one user enters as several contexts' actors (`app(Auth.User, Crm.Staff, Organization.Staff)`) has one `me`: a command on oneself takes it, a context's screen reads it as its own actor. A primitive beside the menu may take a command too (a presence beacon). A permission group's `##` comment is its title in the role editor.
- A context's names are `Context.Type`; another context's model is visible **only in this context's ACL** (E1407). Roles are shared by the project.

```rr
# contexts/Drivers/organization.acl.rr: Drivers keeps its own copy of the bases
acl Organization
  actor Staff = Organization.Employee

  ## A base opened in Organization is a base drivers may work at
  on Organization.Base.opened
    [Base.Id(id)].record(baseName: baseName)

  ## The bases an employee reaches, as Drivers knows bases
  query staffBases(staffId Staff.Id) StaffBases
    let r = Organization.Employee.reach(employeeId: Organization.Employee.Id(staffId))
    return StaffBases(all: r.all, bases: r.bases)
```

- `on Source.Type.event` runs in the same unit of work (its error cancels the source command); the body sees the event's arguments and the source `id`.
- `actor X = Source.Actor` — the source caller acts as this context's actor with the same id.
- `actor X = Source.Actor by field` — X has an id of its own; the source caller is the X whose `field` holds its id — the source id's kind (`uuid?`) or the id of an actor with the same id (`account Account.Id?` with `actor Account = Auth.User`, set to `me` in a command of `Account`) —, found by a `@unique` index by the field alone (E1426); none found — the caller is not X.
- An ACL query translates the source's query results into own types; own queries, scopes and `prepare` call it by name, a command body may not.
- Translate an id 1:1 as `Ride.Id(id)` (only in ACLs and tests), a value with an own constructor, an enum by value names `CarClass(cls)`.
- **Screens across contexts** (plan 0066): an ACL imports another context's `@exported` screen under a local name, its parameters translated — a local parameter as is, an id or an enum 1:1, a constant: `screen BasePage(baseId Base.Id) = Knowledge.BasePage(baseId: Knowledge.KnowledgeBase.Id(baseId))`. The local name works in `Link`, `onOpen:`, `onDone:`, `Tabs`, `EmbedScreen`. A context's section joins the same way: `section AgentPage(agentId Agent.Id) = Agents.AgentPage(agentId: Agents.Agent.Id(agentId))`. E0721: not exported, a parameter not given or not a translation, a screen embedding itself, an app that cannot show the screen (none of its nodes open to the app's members).

### Extensions (RFC §21, plan 0068)

`src/extensions/<name>/` changes the base for a customer: `extend Type` adds fields, commands, events, errors, queries, overrides a `rule` once (E1012), reacts with `on event`; `exclude(test: "…", reason: "…")` drops a base test (not a `@required` one, E1013). An extension in the base's module is the owner's and sees everything; `trust(customer)` in one of its files, or a build against a package, makes it a customer's: it names only the base's surface (`reasonr surface`) — public commands and queries, events, errors, notifications, rules, machine fields, the types they name, screens and their slots — E1014 for the rest.

```rr
# extensions/acme/contexts/Hiring/application.rr
trust(customer)

extend Application
  score int?
  justification string?

  ## Only the candidates scored at least this
  @sorts(score: [desc(score)])
  in Board(minScore int?)
    .where(score >= minScore?)
    .select(score)

  ## After an interview a refusal needs a justification
  in Reject(text string?)
    if stage == interviewed && text == none
      justificationRequired()
      return
    justified(text: text)

  event justified(text string?)
    justification = text

  error justificationRequired

extend Applications.columns
  score

extend ApplicationPage
  hide(Offer)
  move(reason, before: candidate)
  label(Reject, "Reject with a reason")
```

- `in Command(p T?)` runs its lines before the base's body (a `return` skips it); `in Query(p T?)` adds conditions that compare a field with a parameter or a constant, `@sorts` orders (the compiler builds each one's index) and `.select` columns. Added parameters are optional (E1017); E1016 when there is nothing to add to.
- `extend Screen.slot` adds lines to a part the base names `Actions(slot: approval)` (a customer: only to slots); `extend Screen` holds `hide`, `move`, `label`, `readonly` of elements named by the model (E1018; E1019 a `readonly` of a required input nothing fills).
- **Without the sources:** the owner `reasonr build --package -o base.pkg`; the customer's project says `base: base.pkg` in `reasonr.yaml` and checks, builds, tests as usual. Contracts: `*.contract.rr` tests name only the surface (E1020), `reasonr build --contract`, the owner's `reasonr contracts verify|usage`, `reasonrd test --contracts`. Upgrades: `reasonr upgrade check new.pkg`, `reasonrd test --compare --upgrade new.pkg`; a base field `@was(acme.score)` takes an extension's field.

## 7. Interface

```rr
@title("Rides")
screen Rides
  Table(Ride.Board, onOpen: RidePage)
    Columns
      bookedAt
      rider
      status(StateBadge)
    RowActions
      Confirm(Ride.Cancel, label: "Cancel")

@title("Ride")
screen RidePage(rideId Ride.Id)
  Card(Ride.Card, live: true)
    rider
    status
    fare
    Actions
      Edit(Ride.Cancel)
  Timeline(Ride.History)
    text
    at

@title("Dispatch") @language(en)
app(dispatcher, admin) Dispatch
  default(Driver.Id, EntityPicker(search: Driver.Find(text: text), label: name))
  Menu
    Rides
```

- A layout line is a **primitive** `Table(Query, props)`, a **field** `rider` or `status(StateBadge)` (its primitive, else the type's default), or a **part** `Columns`, `Actions`, `RowActions`, `Filters`. Properties: `label: "…"`, `visible: cond`, `onOpen:`/`onDone: Screen` or `back`, the primitive's parameters. No styles, no loops, no expressions beyond conditions.
- **Binding** (§22.4): an argument comes from an explicit value, else the same-named value of the nearest scope (row → data → screen parameters, `me`), else an input; a command's target is the only `X.Id` in scope, else `me`, else a picker. A value of the row, the data or an event is an input that starts with it; an identifier of a type the app has no picker of is passed as it is. In `app(Auth.User, Riders.Rider)` the caller is the user acting as the rider, so `me` targets the user's commands too (`Confirm(User.Leave)`). Name a query's value fields like the command's parameters, so an edit form fills itself.
- Access is the model's: a node whose method the caller may not call is hidden; `@when` hides a command in a state it does not allow.
- **Sections** (plan 0066): a page frame other contexts add tabs to. `@title("Settings") section MySettings` in `src/sections/` (shared: no parameters) or `@title("{name}") section AgentPage(agentId Agent.Id) reads Agent.Card` in a context (`{name}` is the field of the record it reads); `@exported` lets other contexts' ACLs join it. A screen joins: `@title("Evals") @icon(flask) screen AgentEvals(agentId Agent.Id) in AgentPage(order: 70)` — the section's parameters, an order of its own (E0722). The section is a primitive its members go into: `section MySettings = SideNav(collapsible: true)` with `primitive SideNav(...) binds(section)`; none named — std `SectionTabs`. A menu item, a link or `onOpen:` may name a section: its first member the caller sees. A member keeps its own address, places and tests; tabs the caller may run nothing of are not shown.
- **`EmbedScreen(Screen)`** shows a screen in place: its own data, live updates and places, no title (plan 0066).
- **`More`** holds the secondary actions of a `Toolbar`, `Actions` or `RowActions` behind "⋯" (plan 0067). A catalog that hides a part of its children behind a control passes them to `rr.holds(items)`; a primitive's control that calls its command parameter carries `rr.calls(param, row, values)` — such a parameter is a place, `App.Screen:Node.param`, unless the primitive calls it on its own: `@background beacon(at timestamp) command`. Catalog tests fail a place hidden by `display`/`visibility` with no shown holder and a submit disabled while not busy (`aria-busy`): `expectReachable`, run by `reasonr-ui test` itself.
- **Catalog** (`internal/std/ui.rr`, §22.8):

| Group | Primitives |
|---|---|
| Navigation | `Menu` (search and pins by the runtime), `MenuGroup(collapsed)`, `Tabs`, `Link`, `EmbedScreen`, `Toolbar`, `More`, `Row`, `Stack`, `Section`, `SectionTabs` (a section's frame) |
| Data | `Table<Row>(size, live, tone, pages)`, `List<Row>`, `Card<V>`, `Timeline<Row>`, `Chart<Row>(label, amount)`, `LineChart<Row>(x, y, y2, y3)`, `BarChart<Row>(x, y, y2, y3, stacked)`, `Funnel<Row>(stage, amount)`, `PivotTable<Row>(rows, columns, amount)`, `ExportButton<Row>(format)` (a `stream<Row>` as CSV or XLSX), `Map(…, fill)` (fill: the rest of the screen), `RouteMap`, `ZoneMap`, `CellMap`, `PolygonEditor`, `With<V>` (a query's data for the nodes inside, shown nowhere: a form inside starts from it), `OpenAs<V>(inApp, user, label)` (opens the app in a new tab acting as that user) |
| Field display | `Text`, `Tag`, `DateTime`, `StateBadge`, `Stepper`, `Countdown`, `StreamText(source)` (a stream while the field is empty, then the field; web), `KpiTile`, `Color`, `FileLink`, `Gallery`, `AudioPlayer`, `Fields`, `Items` |
| Commands | `Form` (`steps: true` — a wizard, a `Section` of its inputs a step), `Edit` (button + dialog), `Confirm`, `Button`; a form's `Section`, `Row`, `Stack` hold its inputs |
| Input | `TextInput`, `NumberInput`, `Checkbox`, `Select`, `MultiSelect`, `DateInput`, `PeriodInput` (from and to, with presets), `TimeInput`, `DateTimeInput`, `WhenInput` (now, or a later day and time; empty is now), `DurationInput`, `ZoneInput`, `CountryInput`, `PhoneInput`, `DevicePushToken` (the device's push token: the browser's Web Push subscription, the phone's Expo token), `ColorInput`, `MoneyInput`, `FileInput`, `FilesInput`, `PermissionTree`, `ScopeInput`, `WeekScheduleInput`, `Group`, `ListInput`, `EntityPicker<R, K>(search, key, label)` (opens on click; a key may be a code), `SuggestInput<R, K>(suggest, key, label)` (free text with suggestions) |

- An identifier input needs a picker: `default(Type.Id, EntityPicker(search: Type.Find(text: text), label: name))` in the app, the context or `src/primitives/`; `label`/`key` default to the first string field / the only field of the key type.
- **Patterns and page templates** (plan 0060): `pattern SearchList(find query, open screen)` with layout lines is used as a line, `SearchList(Rider.Find, open: RiderPage)`; `template ListPage(rows query, card screen?)` makes a screen, `screen Riders = ListPage(Rider.Find, card: RiderPage)`, whose lines are the slots it fills (`slot Columns` then its lines). Kinds: query, command, screen, field, text, value; `kind?` optional. Both expand at compile time (the runtimes see primitives); the standard `ListPage`, `CardPage(data query)` (slots Fields, Actions, Below), `MasterDetail(rows, data:, open:)` (a table beside the card of the row opened: `screen Riders(riderId Rider.Id?) = MasterDetail(Rider.Find, data: Rider.Card, open: Riders)`; slots Filters, Columns, Fields, Actions), `Wizard(run command)` (slot Steps: a `Section` a step), `Dashboard` (Tiles, Charts). E0717 a use, E0718 a pattern using itself, E0719 a slot, W1305 unused.
- **Tours and hints** (plan 0059): `@title("…") tour FirstDispatch(dispatcher) in Dispatch`, `when first visit` or `when feature tips`, then `step Rides [at Ride.Board | at fare] [label: "…"] [do] "text"`, a `do` step's `then "text"` on the line under it (it waits for the node's command). `@hint("…")` above a layout line or a field: the help mode shows it. `TourProgress(progress: Training.Trainee.MyTours, done: done, skipped: skipped, finish: Training.Trainee.FinishTour)` beside the menu keeps the tours' progress in the model (else the device keeps it). E0720. `reasonr tour draft --from "<lesson>"` writes a tour from a lesson's steps, to edit.
- **Texts** (§22.11): `@title` and layout strings are the base language; `texts de` blocks translate (`Ride.cancelled "Storniert: {why}"`, `RideRow.rider "Fahrgast"`); without a text a name reads in words.
- **Plurals and choices** (plan 0053): an ICU argument in a text or a `@title` of an error, a notification or an event — `{n, plural, =0 {none} one {# ride} other {# rides}}`, `{kind, select, car {…} other {…}}`, `selectordinal`; `other` is required, `#` is the number; a plural's parameter is a number; not in code (E0714).
- **The runtime's own words** (`std/runtime.rr`: en, de, ru) are keys `ui.<name>` (`ui.signIn`, `ui.error.forbidden`); a project gives another language in `src/i18n/` (texts only), W1304 lists what it misses. `reasonr texts export --lang es [--app Rider]` / `reasonr texts import file` / `reasonr check --texts es` (missing or stale by `texts.lock`).
- **OpenSpec** (plan 0038): a scenario of `openspec/specs/**/spec.md` or of an open change is a test of the same name; `reasonr specs` fails on a scenario without its test and on a test that names no scenario.
- `@platforms(web, mobile, desktop)`: desktop — the app in the desktop shell (`reasonr-web/desktop`).

```rr
texts en
  RideRow.rider "Rider"
  RideStatus.booked "Booked"
```

## 8. Tests

```rr
let r1 = new Ride.Id
let d1 = new Driver.Id

test "A dispatcher books a ride and the robot assigns a driver"
  given
    [d1].Hire(driverName: "Maria").as(admin)
    [r1].Book(riderName: "Emma", price: 12.50).as(dispatcher)
  when
    [r1].DriverFound(driverId: d1).as(matching)
  then
    Ride.Card(rideId: r1).as(dispatcher).matches(status: assigned, driver: d1)
    Ride.History(rideId: r1).as(admin).contains(text: "Booked for Emma")

test "A booking needs a rider and a price"
  when
    [r1].Book(riderName: " ", price: 0).as(dispatcher)
  then
    error(nameRequired())
    error(badPrice(price: 0))

test "A ride nobody takes is cancelled after 10 minutes"
  given
    [r1].Book(riderName: "Emma", price: 12.50).as(dispatcher)
  when
    clock(+10m)
  then
    Ride.Board().as(dispatcher).contains(rideId: r1, status: cancelled)
```

- `given`: public commands, `clock(±d)`, `let`, `for`, `while`, `if`; `when`: one command, one query or `clock`; `then`: `error(e(...))` (the set must match exactly), `notification(n(...), to: x)`, `request(System.req(...))` (contains), `event([x].e(field: v), count: n)` or `event(Type.e(…))` — the events the when step's units of work raised (its reactions, timers and fakes' cascade included), of instance x or any, only the written fields, exactly n times or at least once without count (plan 0069), `Query(...).as(who).matches(field: v)`, `.contains(…)` / `.excludes(…)` over rows (a page, a list, a stream's items); after a `when` query — bare `matches`/`contains`. A query in an expression is a step with its caller: `let all = Ride.All().as(admin)` (E0808 without `.as`).
- `.as(role | actorIdVariable)`, `.as(e1, role: dispatcher)` — an actor with a role besides its own (plan 0049); a fake is set up without `.as`: `Matching.Setup(…)`. A create command's id is the test's: `[r1].Book(…)`.
- Top-level `let`s are shared by the module's test files, which load in path order: a fixture can use only lets of earlier files (E0201) — put shared ones in an early file.
- Helpers: `file(name: "a.jpg", media: "image/jpeg", size: 1000)`, `faker.name()`, `.phone()`, `.pick(list)`, `.int(a, b)`, `.date(from, to)`; `range(n)`.
- **Through the UI** (plan 0067): `--driver web` (and `mobile`) runs a test once; a `when` step walks from the app's start to its place through the app's graph — the menu, a link, a row opened, a section's tab, "⋯" and other holders — the screen data telling which transitions the caller can take. A step takes a place and a walk by its place in the sources; what no step took, a step that could runs once more after the suite. `--coverage ui` lists the places and the transitions no step took. `--direct` opens screens by address (quicker, no transition taken). A place no walk reaches, though the data show it, fails the step: a model's or a catalog's bug.
- `@invariant` above an error: it guards an invariant no public calls break; `--coverage model` asks no test for it (and lists it if a test gets it).
- A race between a command's `prepare` and its unit of work: `meanwhile` right after the `when` command (one with `prepare`, E0806) — its steps run as given steps in between, then the command's unit of work runs on what `prepare` read; `then` checks the guard it hits.
- **Lessons** (plan 0045): `@lesson("Taking an order by phone")` above a test makes it a lesson a trainee takes in the real apps, with the `##` text above each step (or at the end of its line — of its last line when it spans several) as the hint (W1601 asks for one on every `when` step a person takes; `given` is the data the lesson starts from); `course "Dispatcher" (dispatcher)` with the lessons' titles, one a line, in a `*.course.rr` file, groups a role's lessons (E0807).

```rr
# a Ride with a create command Book(riderName) for the dispatcher assumed
let r1 = new Ride.Id

@lesson("Taking an order by phone")
test "A dispatcher books a ride"
  when
    ## Open Book a ride, enter the rider's name and press Book.
    [r1].Book(riderName: "Emma").as(dispatcher)
```

- Runs: `reasonrd test [--driver memory,api,web] [--coverage] [-v] [--run regex] [--pending] [--no-pending] <module>` (`--pending` runs the chosen `@pending` tests too, `--no-pending` fails a model that has one, before a release); `--driver manual [--mode given|steps] [--ui build] [--notes run.md]` serves a checklist where a person picks any test and clicks each step through the apps (plan 0036); `--ui` serves the apps' own UI build; `-v` prints each step by its command's `@title`. Demos are `demo "Name"` with the steps as the body in `*.demo.rr`, load tests `*.perf.rr`.

## 9. What the language does not have

| Not there | Instead |
|---|---|
| `null`, implicit conversions, `int + decimal` | `T?` with `none`; `decimal(x)` |
| A conditional expression (`c ? a : b`, `if` as a value) | `let x = a` then `if c` / `x = b` |
| Lambdas, `map`/`filter`/`reduce`, list sorting, `split`, `join`, `substring`, `indexOf` | `for` loops and `with`; a search with `.sort`; normalize text at input; a native module (§15.7) |
| Generics, inheritance, interfaces in business code | traits; generics only in primitive declarations |
| Exceptions, `try`/`catch`, cancelling an error | errors are collected and cancel the unit of work; another entity reacts through a command |
| Changing a field outside an event; `if`/calls/`now`/`new` in an event | raise an event with the computed values as parameters |
| Reading another entity's fields in a command; calling a query from a command or a rule (E0217, E0303) | `prepare` with a private query; pass the data as arguments; a field copy kept by events or an ACL |
| A query reading another type's records (E0510) | that type's query (often private) returning a value |
| A command returning a value; waiting for an external answer | a notification to the initiator; split into request + answer command |
| Deleting an aggregate | a flag (`removed`, `archived`); `forget(id)` for sensitive data; `delete` only for projection rows |
| Bulk updates, joins, `||` in a search, unbounded searches | one record per command (`fanout` for many); a projection for cross-entity search; `page` or `limit ≤ 100`; a report over many records is an aggregate search over their events |
| Counters kept for reports (a day's rides by class) | an aggregate search over the events, or a `rollup` for a dashboard |
| Top-level `entity`, `public`/`private`, tabs, `and`/`or` words | `aggregate`/`actor`, name case, 2 spaces, `&&`/`||` |
| A field, parameter and variable with one name (E0103) | distinct names: `driver = driverId` |
| Another context's types or calls outside the ACL (E1407) | the ACL: reactions, actors, ACL queries, id translation |
| Styles, sizes, loops, arbitrary expressions in a layout | primitives and their parameters; order a new primitive |
| Raw HTTP, SQL, files on disk, clocks, randomness in the model | external systems, the engine's stores, `file`, `now`, `new`, `faker` in tests only |

## 10. Diagnostics worth knowing

E0010 unnamed argument · E0103 name collision · E0201 unknown name · E0216 an id built from a non-key · E0217 a command reads another entity's field · E0219 an optional used unchecked · E0301/E0302 a field changed outside an event · E0303 a query, an external query or a rule called where it may not be · E0305 a projection row not written whole · E0501–E0510 search rules · E0705/E0706 an ambiguous or mistyped binding · E0714 a text placeholder that is not a parameter · E1231 `prepare` misuse · W1240 no index covers a search · E1270–E1273 machines · E1407 a foreign context outside the ACL · E1419 top-level `entity` · E1424 a create command on an id the caller sets · E1701–E1707 aggregate searches (their source, columns, keys, aggregates, answers). `reasonr diag explain <code>` explains each with a fix.
