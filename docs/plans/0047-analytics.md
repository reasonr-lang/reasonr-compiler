# Plan: analytics on a wide event table

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), item 20. Reports over any period computed by the database, on the model of ClickHouse: the counters a model keeps by hand in its units of work give way to queries that group and aggregate events |
| **Status** | Draft 2026-12-16; the decisions of §12 taken by the author the same day. Released in 0.7.9 (2026-12-17); C1–C4 on ClickHouse, the load of a billion rows and the generated references moved to the roadmap's §3 on 2026-12-21 |
| **Repositories** | `reasonr-compiler` (the sources, `.group`, the aggregates, rollups, streams, checks, IR and bytecode), `reasonr-engine` (the analytics port, the memory reference, the conformance suite, the rebuild, streaming answers, a tenant's stores), `reasonr-postgres` (the PostgreSQL adapter), `reasonr-clickhouse` (new: the ClickHouse adapter), `reasonr-dist` (`reasonrd` with both), `reasonr-deploy` (ClickHouse in the three ways, a tenant's own clusters), `reasonr-web` and `reasonr-mobile` (charts, pivot tables, export, the user's zone), the other engine kind's private repository (its own plan), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

Measured on the code of 0.7.7:

- **A search does not group.** `[Type].where(…).sort(…).page(…)` or `.limit(…)` (≤ 100) reads records; `.totals(field)` counts by an enumeration's values, each count bounded by 1,000 (plan 0026). A sum over a period has to read every record into the query and add them up there, which the limit of 100 forbids.
- **So models keep counters by hand.** The pilot's Reporting context keeps `RideDay` (rides by day and class) and `DriverDay` (a driver's day: 16 counters added up from a `Tally` in each fact's unit of work): one more entity written by every ride, a report fixed at the moment it was designed (a new cut means a new counter and its back-fill), a day taken in UTC (`at.date`), and no report over history older than the counter.
- **The engine has nothing columnar.** The event store `ev_events` keeps an event's fields as `jsonb` (RFC §31.2). RFC §31 names ClickHouse as the event store's other adapter, and plan 0003 lists it in the adapters' backlog (E6), but no adapter exists.
- **Every tenant shares one database** (a `tenant` column and RLS). Plan 0003 named a schema or a database per tenant as a later stage, and it was never built. So a large client cannot get its own cluster, and nothing could hand a tenant's analysts direct access to their own data.
- **What products ask for** (the requirements of the products being moved to ReasonR, without the counters):
  - hours written off, by person, team, role and project, over any range of dates: tens of thousands of records per window;
  - active users by day, week and month, by role;
  - plan against actual, and the share of requests answered within their SLA;
  - the sales pipeline as it stood every Friday of a quarter, and its change explained by cause;
  - in the pilot: rides and earnings by day, class and zone, drivers' utilization, the booking funnel.

## 2. The analytics row

**Every event of every entity** (D10) gives one row:

| Column | Content |
|---|---|
| `type`, `id` | the entity that raised it |
| `event` | the event's name |
| `committedAt`, `position`, `seq` | the time of the unit of work, its position, the event's number in it |
| the event's fields | a column per field |

- **Only the event's fields** (D2). The entity's fields are not copied: a report reads what its events carry.
- **Sensitive fields never enter it** (RFC §20). `forget` has nothing to shred there.
- **Types.** Value objects are flattened into columns (`price.amount`, `price.currency`). Lists and sets become arrays, enumerations their names (low-cardinality), identifiers text, `decimal` a 128-bit decimal with 18 digits (the same exact sum everywhere). `timestamp` becomes microseconds in UTC, `date` a date. A `file` keeps its size and media type only, and maps are left out.
- **Where it comes from.** The events are already in the outbox, so the unit of work pays nothing new. The analytics sink, an outbox consumer like the event store (RFC §31), appends the rows after commit. A query with `after` waits for its position, as asynchronous projections do (plan 0003, decision 4). So a caller sees its own command, and the test driver always passes `after`.
- **Append-only.** A row is never changed: a renamed field (`@was`) reads both columns as one, a new field is a new column (empty in older rows), and a removed field keeps its column for history.
- **A rebuild.** `reasonrd analytics rebuild [--tenant] [--type]` copies the event store into the rows: its own events and its archived history alike. A migration from a legacy system creates events wherever it can (D14), so its history reaches the reports as events too.

### What a model's events carry

Analytics then depends on the events, and the guide, the cheat sheet and the agents' rules say so:
- **An event carries the values a report needs at that moment**: the ride's class, zone and fare on `completed`, not only its id.
- **A quantity that changes carries its change.** When a write-off of 5 hours is corrected to 3, `imported(hours: 5)` and then `changed(hours: 3, change: -2)` give the right total by `sum(change)`. `sum(hours)` over both events gives 8.
- **A state at a moment is an event.** The pipeline on every Friday is a timer that raises a `snapshot` event of each open deal with its stage and amount.

## 3. The language

A query of an entity reads the rows of its own events:

| Source | The rows |
|---|---|
| `[Ride.completed]` | the rows of one event |
| `[Ride.events]` | the rows of every event of the type; `event` names the event, and a field an event does not have is `none` |

In `.where`, `.group` and `.select`, bare names are the event's fields. `id`, `event` and `committedAt` are the row's own columns, and an event field with one of these names is an error for an aggregate query.

```rr fragment
value DayClassRow
  day date
  classCode string
  rides int
  fares decimal
  late int

aggregate Ride
  ...
  ## Completed rides and fares by day and class, in the caller's zone
  query(Staff) ByDay(from date, to date, z zone = callerZone, pageReq PageRequest) page<DayClassRow>
    return [Ride.completed]
      .where(committedAt >= from.at(time"00:00", z) && committedAt < to.addDays(1).at(time"00:00", z))
      .group(day: committedAt.dateIn(z), classCode: classCode)
      .sort(day, classCode)
      .page(pageReq)
      .select(DayClassRow(
        day: day,
        classCode: classCode,
        rides: count(),
        fares: sum(amount),
        late: count(if: minutesLate > 5),
      ))
```

- **`.group(key: expr, …)`** names the keys. `.select` builds the value from the keys and from aggregates, and a field that is neither is an error. Without `.group` the query returns one value: the totals.
- **Aggregates:**
  - `count()`, `sum(x)`, `avg(x)`, `min(x)` and `max(x)`;
  - `countDistinct(x)`;
  - `quantile(x, q)`;
  - each with `if: condition` (a conditional aggregate: a share is `count(if: …)` over `count()`).
- **Time buckets** in a zone:
  - `t.dateIn(z)`, `t.hourIn(z)` (they exist: plan 0028);
  - `t.weekIn(z)`, the ISO week's Monday;
  - `t.monthIn(z)`, the month's first day.
- **The zone is a parameter of the report** (D7). `callerZone` is the zone the caller's app sends: the browser's or the phone's. It is UTC for a caller that sends none, such as the API or MCP. It is the parameter's default, and the caller may pass another zone.
- **`.having(cond)`** filters groups by their aggregates. `.sort` takes keys and aggregates (`desc(sum(amount))`), so a top N is `.sort(…).limit(n)` with n ≤ 100.
- **What the database can compute.** Keys, conditions and aggregates' arguments are expressions the stores translate: fields, constants, arithmetic, comparisons, `&&`/`||`/`!`, `??`, `in`, enumeration values, the time buckets, `string(x)`. Anything else (a call to a query, a method of a value) is a compile error. The query may call other queries on the groups of its answer, each at most once per group (a driver's name for each driver of a top 10).
- **No joins.** What a report groups by is a field of the event. A fact of another context reaches the event through an ACL reaction to a command of this context, which puts it into the event.
- **Scopes and access** (RFC §19, plan 0029) filter the rows before they are summed, **by the entity's current fields** (D8). A driver who moved from the North base to the South last month counts, with all their past rides, in the South's reports. The analytics store keeps, per type with scopes, a small table of each entity's current values of the fields its scopes read, kept from the outbox like the rows. A query joins it by `id`. A scope over a sensitive field cannot be kept there, so it makes the type's aggregate queries an error for that actor.
- **`@mcp`** works on aggregate queries as on any query, so the assistant's analyst (plan 0040) gets every report as a tool.

### Rollups

A dashboard read often is served by a **rollup**: aggregates kept per group as the rows come, like ClickHouse's aggregating tables. They are the counters models keep by hand today, kept by the engine instead, rebuilt from the rows and checked against them.

```rr fragment
## Rides by day, class and zone, for the office's dashboard
rollup RidesByDay from Ride.completed
  group day committedAt.dateIn(zone"Europe/Berlin"), classCode classCode, zone zone
  rides count()
  fares sum(amount)
  riders countDistinct(rider)
```

- **Read by name** (D9): `[RidesByDay].where(…).group(…).select(…)`. A query can re-group on fewer keys, adding sums and counts, merging distinct counts and taking `avg` as a sum over a count.
- **A rollup's buckets have a fixed zone**: its groups are computed when the rows come, before any caller. A dashboard in other zones reads the rows.
- `quantile` is not allowed in a rollup: exact quantiles do not merge.
- The engine keeps a rollup in the tenant's analytics store at the same position as the rows. `reasonrd analytics rebuild --rollup RidesByDay` builds it again from the rows, and a check compares the rollup with the same query on the rows.

## 4. Answers: pages and streams

**An answer never holds more than 100 items** (D6). A large report is read in pages or as a stream, and no part keeps the whole report in memory:

- **Pages.** An aggregate query returns `page<Row>` with `.page(pageReq)`, at most 100 groups. The cursor is the sort keys of the last group, and the next page computes the groups after it (`having (keys) > cursor`).
- **Streams.** A query that returns `stream<Row>` answers with as many groups as the report has, sent in chunks: NDJSON over HTTP, and CSV or XLSX for a download. The engine reads the database's result as it comes:
  - ClickHouse's blocks over its native protocol;
  - PostgreSQL's rows by a cursor, a thousand at a time.

  It holds a bounded buffer: 4 blocks by default (`analytics.streamBuffer`). When the client reads slowly, the engine stops reading the database until the buffer drains, and TCP carries the pressure back to the database. Memory stays the same however large the report is. A stream is for the API, a download, a BI tool and the assistant, while a screen shows pages.
- **The databases spill instead of failing.** A large group or sort goes to disk: ClickHouse's `max_bytes_before_external_group_by` and `max_bytes_before_external_sort`, PostgreSQL's `work_mem` with its hash aggregation spilling. A query past `analytics.limits.time` (10 s for a page, 10 min for a stream by default) stops with `tooHeavy`, and the metrics count it per query.
- **The test drivers** read a stream whole and check its rows like a list.

## 5. The stores and the tenants

**Every tenant's analytics is a database of its own** (D11): no table holds two tenants' rows, so a BI tool connected for one tenant cannot reach another's data. Each tenant's analytics database has:
- a user of its own for the engine;
- a read-only user for the tenant's BI, its secret in Vault (plan 0042).

The BI user sees the tenant's whole analytics. The model's scopes apply only through the engine's queries, so the BI user is given to those who may see the tenant's whole history. Sensitive fields are not there at all.

| | memory | PostgreSQL | ClickHouse |
|---|---|---|---|
| **For** | tests, the reference | small tenants, one server to run | large tenants |
| **A tenant's database** | a map per tenant | a schema per tenant on the shared analytics server, a database of its own on a tenant's own cluster (D15) | a database per tenant |
| **The rows** | in time order per type | a table per type (PostgreSQL has at most 1,600 columns), partitioned by month, a BRIN index on `committedAt` | **one wide table** (D1), `MergeTree` ordered by `(type, event, committedAt)`, partitioned by month, sparse columns for the fields of other events, LZ4/ZSTD by column |
| **Repeated delivery** (the outbox is at least once) | by position | `on conflict do nothing` by `(position, seq)`, the cursor, the scope tables and the rollups in the same transaction | blocks by position range with `insert_deduplication_token`, the cursor written after the block; rollups from the engine's own blocks, not a materialized view (§11) |
| **Rollups** | maps | tables updated by `insert … on conflict … do update set x = x + excluded.x` | `AggregatingMergeTree` with `-State` columns |

- **The same query, the same result.** The compiler gives the engine an aggregation plan (`port.AggSpec`, as `FindSpec` is for a search): the source, conditions, keys, aggregates, `having`, sort, the page or the stream, the scopes. Each adapter translates it to its own SQL. `count`, `sum`, `countDistinct` (`uniqExact`) and `quantile` (`quantileExact`, PostgreSQL's `percentile_disc`) are exact everywhere (D5), so memory, PostgreSQL and ClickHouse give equal results. The conformance suite (`port/porttest`) checks that on the same rows.
- **A tenant's placement.** `engine.yaml` names, per tenant, its main store and its analytics store; the defaults are shared servers. A large client gets clusters of its own, one for its main store and one for its analytics, so its load never touches the other tenants:

  ```yaml
  stores:
    main:      { type: postgres, dsn: "postgres://app@db/main" }
    analytics: { type: postgres, dsn: "postgres://app@an/analytics" }
    acme-main: { type: postgres, dsn: "postgres://app@acme-db/main" }
    acme-an:   { type: clickhouse, dsn: "clickhouse://acme-ch:9000" }
  tenants:
    default: { extension: base }
    acme:    { extension: base, main: acme-main, analytics: acme-an }
  analytics: analytics          # the tenants without their own
  ```

  - A main store of its own has the tenant's tables, timers, outbox, keys and sequences. The dispatcher keeps a cursor per main store, and migrations run on each.
  - `reasonrd tenant move --tenant acme --main acme-main` copies the tenant by `export` and `import` (RFC §32), catches up the units of work committed meanwhile, then stops the tenant's commands for seconds while the last units are copied and the tenant is switched. The apps repeat those commands (plan 0046), and then the old rows are dropped.
  - `reasonrd analytics move --tenant acme --to acme-an` rebuilds the tenant's analytics in the new store from the event store, catches up, switches, and drops the old database.
- **The event store is required** when analytics is on: the rows are rebuilt from it, so the backups of plan 0042 do not copy the analytics databases (D12).

## 6. The other engine kind

Its plan, in its private repository: the rows come from its journal through the same port, and the queries run on the same adapters. This plan's language, conformance suite and proof are its criterion.

## 7. Load

- **The unit of work pays nothing**: the sink reads the events the outbox already carries.
- **Targets**, measured in the pilot's load:
  - PostgreSQL, 10 million events in a tenant: a page of a month by day and class in under 1 s, of a year in under 3 s;
  - ClickHouse, 1 billion events in a tenant: a page of a year by day, class and zone in under 1 s; a stream of a million groups with the engine's memory flat;
  - a rollup's dashboard: under 100 ms in both.

## 8. The interface

- **Charts.** `Chart<Row>` (a bar per row) gets `LineChart<Row>(x, series…)`, `BarChart<Row>(x, series…, stacked)` and `Funnel<Row>(stage, amount)`. They read a `page<Row>` and fetch the pages of a period the screen shows (a year by day is four pages).
- **`PivotTable<Row>(rows, columns, amount)`** with totals, paged by rows.
- **`PeriodInput`**: a range of dates with presets (this week, last month, a quarter) in the user's zone.
- **`ExportButton`** downloads a `stream<Row>` query as CSV or XLSX.
- **The user's zone.** The web runtime sends the browser's zone (`Intl.DateTimeFormat().resolvedOptions().timeZone`) and the phone the device's, in a header on every call, and the engine gives it to queries as `callerZone`.
- All of it in the standard catalog, on the web and the phone, with each primitive's own test (the rule of every primitive). The test drivers read a chart as its rows, as they read a list, so a report's test checks the numbers on the screen.

## 9. Stages

| Stage | Content | Done when |
|---|---|---|
| **A0** | RFC section "Analytics" drafted; the syntax accepted by `reasonr check` behind a flag | the author reviews the section |
| **A1** | The row: the analytics port (`Append`, `Aggregate`, `Stream`), the sink from the outbox, the memory store as the reference, the conformance suite, `reasonrd analytics rebuild` from the event store and its archived history | the suite on memory; the pilot's event store rebuilt into rows |
| **A2** | The language: the two sources, `.group`, the aggregates with `if:`, `.having`, sorting by aggregates, pages by keys, `stream<Row>`, the time buckets, `callerZone`; the checks and their diagnostics with explanations; IR, bytecode, `port.AggSpec`; `--driver memory` | the pilot's reports written as queries pass on memory |
| **A3** | PostgreSQL: a schema per tenant on the shared server, a database on a tenant's own cluster (D15), the tables per type, partitions by month, the translation of `AggSpec`, cursors for streams, the positions and `after`, new columns on a model's release without blocking (plan 0046) | the suite and the pilot's tests through the API on PostgreSQL; the targets of §7 for PostgreSQL |
| **A4** | ClickHouse: the `reasonr-clickhouse` module, a database per tenant, the wide table, deduplication by block tokens, `ADD COLUMN` on a model's release, streams over the native protocol; `reasonrd` includes it | the suite and the pilot's tests on ClickHouse; the targets of §7 for ClickHouse |
| **A5** | Streams end to end: the bounded buffer and its back-pressure, NDJSON, CSV and XLSX, the databases' spills, the limits, `tooHeavy` | a stream of a million groups to a slow client with the engine's memory flat; a group by `id` over a billion rows spills, not fails |
| **A6** | Access: scopes by the current fields (the scope tables) and permissions before the sums; the BI users; aggregate queries as MCP tools | a scoped report's test on all three stores; a BI tool connected for one tenant sees none of another's; the assistant answers "rides by class last week" by the report |
| **A7** | Rollups: the declaration, keeping them in memory, PostgreSQL and ClickHouse, re-grouping, the rebuild and the check against the rows | the pilot's dashboard on a rollup, equal to the same query on the rows |
| **A8** | A tenant's placement: the main store and the analytics store per tenant, a dispatcher cursor and migrations per main store, `reasonrd tenant move`, `reasonrd analytics move` | a tenant moved to its own main and analytics clusters under the pilot's load, with no failed action (plan 0046's check) |
| **A9** | The interface: charts, the pivot table, `PeriodInput`, `ExportButton`, the user's zone from the browser and the phone; the drivers read them | the pilot's report screens tested through the UI |
| **A10** | Delivery (plan 0042): ClickHouse in Compose (one node, or two replicas with Keeper on three), Kubernetes (the operator), Linux services; a tenant's own clusters; ClickHouse's updates without downtime (plan 0046's rule); its metrics; restore = rebuild | C1–C4 run with ClickHouse; a restore drill rebuilds the analytics |
| **A11** | The pilot (§10) | §10 done |
| **A12** | Documentation: RFC section, the guide's chapter (with §2's rules for events), the cheat sheet, the agents' rules, a lesson; the counters' pattern marked as superseded | the docs' checks pass with released tools |

## 10. The pilot

- **The events carry what the reports need.** `completed` gets the ride's class, zone and fare, the driver's shift events their minutes, and so on by §2's rules.
- **The Reporting context drops its counters.** `RideDay`, `DriverDay`, the driver's month and base counters and `Tally` go away. The reports become queries over the whole history:
  - rides and earnings by day, class and zone, in the user's zone (today the day is UTC);
  - drivers' utilization: minutes on a ride over minutes on duty, by driver and by base;
  - the booking funnel by day: booked, assigned, picked up, completed, cancelled, from `[Ride.events]` with `countDistinct(id)` per stage;
  - the office's dashboard on a rollup;
  - a year of rides exported as XLSX by a stream.
- **The history:** the pilot's event store is rebuilt into rows. The events older than the new fields lack them, and the reports show those fields as `none` for that time.
- **Tenants on their own stores:** the pilot's large demo tenant on its own main cluster and its own ClickHouse, the others sharing PostgreSQL, the same tests green on both, and one tenant moved to its own clusters under load.
- **The load:** a generated history of 10 million rides for the targets of §7, in the pilot's staging (C1 on kind with the ClickHouse operator, C3 in Compose).

## 11. Risks

- **A report needs a field its events never had.** Adding the field reaches only the events after the release. The guide's rules for events (§2) and the agents' rules are what prevent it, and the rebuild cannot invent the past.
- **Sums of a changing quantity.** A model that puts only the new value on its correcting event sums wrong without any error (§2). The guide and the agents' rules say an event carries its change. The compiler warns when an aggregate query sums a field over `[T.events]` where more than one event of the record carries it.
- **Pages recompute.** Each page of an aggregate query runs the aggregation again from the cursor on. A report read through all its pages costs its pages' count in scans, and a stream reads it once.
- **Exactly once into ClickHouse.** ClickHouse has no transactions. Block tokens deduplicate a repeated block only while it is the same block within the deduplication window, so the sink must cut blocks by position the same way on a retry. A materialized view would count a deduplicated block twice in a rollup, so the engine feeds rollups from its own blocks.
- **Many tenants, many databases.** Thousands of ClickHouse databases each with their tables multiply parts and merges, and thousands of PostgreSQL databases multiply connections. PostgreSQL's shared server keeps a schema per tenant (D15) behind one connection pool; ClickHouse may need a limit of tenants per server, measured in A10.
- **Scopes by current fields lag.** The scope tables follow the outbox, so a driver moved to another base reaches the reports' scopes milliseconds after the move, as asynchronous projections do.
- **Exact `countDistinct` and quantiles cost memory** on large groups. The databases spill them to disk (§4), and approximate variants (`uniq`, `quantileTDigest`) may come later, marked as approximate.
- **Rebuilds take time** on large tenants (a billion rows). They run in the background behind a cursor and resume where they stopped, while the tenant keeps the previous rows until the switch.

## 12. Decisions

Taken by the author on 2026-12-16.

| # | Question | Decision |
|---|---|---|
| D1 | The physical layout | **One wide table per tenant in ClickHouse, a table per type in PostgreSQL**; one logical table in the language |
| D2 | What a row holds | **The event's fields only**, not the entity's: the model's events carry what its reports need (§2) |
| D3 | The sources | **Events only**: `[T.e]` and `[T.events]`. No current state and no state at a moment: a state at a moment is a snapshot event (§2) |
| D4 | Where a report reads | **The analytics store only**: an aggregate query never reads the main store |
| D5 | Exactness | **Exact everywhere** (`uniqExact`, `quantileExact`): equal results on every store, testable on memory |
| D6 | The size of an answer | **At most 100 items, always**; a larger report in pages or as a stream with a bounded buffer, so nothing runs out of memory (§4) |
| D7 | The time zone of buckets | **A parameter of each report**, by default the zone of the caller's browser or phone (`callerZone`) |
| D8 | Scopes on events | **By the entity's current fields** (§3) |
| D9 | Rollups | **Declared and read by name** |
| D10 | Which events get rows | **Every event of every entity** |
| D11 | Stores per tenant | **A tenant's analytics is always a database of its own**, so a tenant's BI never reaches another's data; **a tenant may have its own main cluster and its own analytics cluster**; PostgreSQL or ClickHouse per tenant, moved by `reasonrd analytics move` |
| D12 | Backups | **The analytics is not backed up; a restore rebuilds it** from the event store |
| D13 | MongoDB | **Not an analytics store**: a MongoDB deployment keeps its analytics in PostgreSQL or ClickHouse |
| D14 | A legacy system's history | **Nothing special**: a migration creates events wherever it can, and they reach the analytics as any events |
| D15 | PostgreSQL's separation of tenants | **A schema per tenant on the shared analytics server**, with its own users (one connection pool for all tenants); a database of its own for a tenant on its own cluster |

## 13. Progress

- **2026-12-16, A1–A3: the row, the language, PostgreSQL.** Branches `analytics` in reasonr-compiler, reasonr-engine, reasonr-postgres and reasonr-web.
  - **The language** (compiler): `[Type.event]` and `[Type.events]` with `.group(key: expr, …)`, `.having`, `.sort` by keys and aggregates (`desc(sum(amount))`), `.page` and `.limit`; without `.group` the search is the totals. The aggregates `count`, `sum`, `avg`, `min`, `max`, `countDistinct` and `quantile`, each with `if:`. A row's columns are the event's fields, a value object's fields each its own (`price.amount`), and `id`, `event`, `committedAt`; the expressions over a row are those §3 lists, checked (E1701–E1707, each explained). `weekIn` and `monthIn`; `callerZone` in queries and as a zone parameter's default (`z zone = callerZone`), from the `Reasonr-Zone` header the core sends with the device's zone. The template (`agg`) goes through IR and bytecode; bytecode stays format 8 for programs without one (the private kind's journal keeps programs of older releases), format 9 with one.
  - **The reference** (compiler `internal/runtime/agg`, `reasonr.AggregateRows`): the groups computed in memory, exact (decimals in 128 bits, `percentile_disc`), sorted with none last going up, paged by offset.
  - **The row** (engine): `kind.Analytics`, `analytics:` in `engine.yaml` (a main store in memory keeps the rows without it), the effect stream's `analytics` consumer, a query's aggregate search after its `after`. `port.AnalyticsStore`: the layout of a type's rows (its events' fields flattened), batches applied by position, the query as the port's expressions, the rebuild; the rows layer converts the values both ways by the template's types. `reasonrd analytics rebuild [--tenant]` takes the rows anew from the event store and its archive. `porttest.RunAnalytics` is the stores' conformance suite.
  - **PostgreSQL** (reasonr-postgres): a schema per tenant (`an_<tenant>`, D15), a table per type, a row per event keyed by its position and number, BRIN on the time; aggregates with `FILTER`, `percentile_disc`, the buckets in the zone, groups filtered and sorted over the grouped rows. The suite passes on PostgreSQL 19; the sample model's tests pass through the API with the rows on PostgreSQL, and its rebuild runs.
  - **Not yet:** partitions by month (BRIN alone for now), keyset cursors (offset for now), enumerations sort by name in PostgreSQL and by their order in memory, a scoped caller's report is refused until the scope tables (A6), `stream<Row>` (A5).
- **2026-12-17, A4–A7: ClickHouse, streams, access, rollups.**
  - **ClickHouse** (new module `reasonr-clickhouse`, a local repository for now): a database per tenant, one wide table of every event (D1) partitioned by month and ordered by `(type, event, at, position, seq)`, a column per field of each type's events; a block of a batch deduplicated by its positions' token, rows at or below the applied position not sent again; exact aggregates — `uniqExact`, and the quantile as `percentile_disc` over the group's sorted values (`quantileExactLow` is not it: 0.75 over 0, 0, 6, 7 gives 7, not 6). The suite passes on ClickHouse 26.11; the sample model's tests pass through the API with the rows on ClickHouse and the main store on PostgreSQL.
  - **Streams (A5):** a query that returns `stream<Row>` answers every group, its item built of the group's keys and aggregates as the store reads them (no query runs per item); the API sends NDJSON, CSV or XLSX (`?format=`, `Accept`), a chunk at a time, so a slow client slows the store's reading. A million groups went to a client reading 2 MB/s in 33 s with the engine's memory flat (82 MB, 34 MB idle, 66 MB sent). `limits.analytics_page` (10 s) and `analytics_stream` (10 min) stop a search with `tooHeavy`; ClickHouse spills a large group or sort to disk (`max_bytes_before_external_*`), PostgreSQL's hash aggregation spills by itself. Not run: a group by `id` over a billion rows.
  - **Access (A6):** a scoped caller's report counts the rows of the entities whose current fields its scopes pass (D8): the analytics keep each entity's scope fields by id from the effect stream (the main store's state, `<Type>@scope` in PostgreSQL, `scope_<Type>` in ClickHouse), and the rebuild takes them anew; granted scopes join with `||`, a scope over a sensitive field refuses the report. A dispatcher's report counts the rides of their base by the rides' current base — on memory, PostgreSQL and ClickHouse through the API. `reasonrd analytics bi --tenant t` gives a tenant's BI a read-only user of its own schema or database (D11): checked to read no other tenant's and none of the main store's tables. A stream is no MCP tool.
  - **Rollups (A7):** `rollup Name from Type.event` with its group line and its measures (count, sum, min, max, countDistinct), read by name and re-grouped; the engine adds each batch's groups — computed by the reference over the units the store has not applied — to the store's rollup with the rows and the positions (PostgreSQL: one transaction, `nulls not distinct` keys; ClickHouse: AggregatingMergeTree, read `FINAL`), a distinct count's values kept per group. `reasonrd analytics check` compares each rollup with the same search over the rows (a group broken by hand is caught, and the rebuild mends it). A rollup is not read under scopes: its groups mix the entities.
- **2026-12-17, A9–A12: the interface, the pilot, delivery, documentation.**
  - **The interface (A9):** `LineChart`, `BarChart` (`stacked`), `Funnel` and `PivotTable` (with its totals, paged by rows) over a `page<Row>` or a list, each with its `Filters`; the charts read every page of the period. `PeriodInput` over a value of `from` and `to` with presets in the user's zone; `ExportButton` over a `stream<Row>`: a screen's stream place is not read with the screen, its download goes through the screen API with `?format=` and the host saves the file (the browser's download; the phone's `setSaveFile`). On the web and the phone, each with its tests. The core sends the device's zone; the web driver's browser is in UTC, and a step that gives a query's `callerZone` parameter plays a user in that zone (`SetZone`, marked `callerZone` in the screen's description).
  - **The language, found by the pilot:** `event` reads as an own column; a column checked against `none` is narrowed in the rest of the filter, the groups and the aggregates; in `[T.events]` every parameter's column is optional (an event without it, now or later, reads none); `@was(Type.Method)` keeps the old permission of a method moved from another type of its context.
  - **The pilot (A11)** (pilot-model and pilot-ui, branches `analytics`): the Reporting context's counters are gone — `RideDay`, `DriverDay`, `Tally`. The rides' lines carry the class on completion and cancellation; the driver's events carry the fare, the payment, the call sign, the name and the base (`rode`, `moneyMoved`, `dispatched`), and the minutes on a job (`becameBusy`, `freed`). The reports are queries: rides by day and class in the user's zone (`RideLine.Days`, `@was(RideDay.Days)`), a year's download (`Export`, XLSX), the booking funnel (`Funnel`), the dashboard on a rollup (`Recent`, `@was(RideDay.Recent)`), the drivers by day (`Driver.Days`, `@was(DriverDay.Days)`), their utilization (minutes on a job over minutes on duty), the driver app's week and days. Screens: charts, a pivot table, periods, a download, a dashboard, utilization. Every pilot test passes on memory and through the web UI (686 base, 690 with the extension); on PostgreSQL through the API (686 base; one extension test timed out moving the clock a day, passes alone); on ClickHouse through the API 686 base, the extension's three failures from the Docker disk filling at the run's end pass alone.
  - **Many tenants (found by the pilot on the databases):** a tenant's tables are made with its first rows of a type, not every type's at once (a pilot tenant has some sixty); PostgreSQL's in one round trip; a tenant deleted while a batch is written is left out of it; an inner entity's sequence id is its number; ClickHouse: `async_insert` off (newer servers turn it on, which skips the deduplication token), columns `Type/field` without dots (a dotted array column belongs to a `Nested` structure), an array column empty for other types' rows, a dropped tenant's database dropped `SYNC`; a batch's tenants written eight at a time, a tenant's every column in one ALTER; a tenant deleted while its tables are made is left out of the batch (it stopped the consumer for the whole run), and a test's tenant is gone for the engine before its data is dropped.
  - **Delivery (A10)** (reasonr-deploy `analytics`): `clickhouse` is a dependency the engine's `analytics` store or the manifest's `reasonr-clickhouse` asks for, versions 25 and 26; one node in Compose, as a Linux service from the vendor's packages, a StatefulSet on Kubernetes; the engine's user may make the tenants' BI users; the native port 9010; no backups (a restore is a rebuild). The store takes `addr_env`. **Not yet:** replicas with Keeper, the operator, ClickHouse's metrics, the runs of C1–C4 with it and the restore drill.
  - **Documentation (A12):** RFC §17.1, the language page Reports, the guide's lesson 3.8 and its answer, why reports read events, the engine's `analytics` key, the ClickHouse store, the limits and the stream answers; the cheat sheet, the agents' rules 16–17 and the recipe Sums by day. **Not yet:** the translation, the generated references (`make refs` with a released compiler), a lesson in the pilot's training.
- **2026-12-17, the rest: a tenant's own main store, ClickHouse's cluster, the load, the release.**
  - **A tenant's own main store (A8):** `main_stores` and `tenants.<t>.main` name the main stores of tenants placed apart. A call goes to its tenant's store; the timers are leased from each; each store's effect stream, bus and cursors run by its own positions (the stateless kind runs a stream per store); the events stay in each main store; the effect stream's stores read a tenant's keys from its store. `reasonrd tenant move --tenant t --main store` copies the tenant's keys as wrapped, its entities, synchronous projections, responses by key and history (into the new store's archive) while it works; catches up the units committed meanwhile round after round (their entities read and written eight parts at once, the projections made equal); holds the tenant — the store it leaves locks its outbox and counters while it sets a fence, so no unit of the tenant commits after it, and its commits are unavailable for now, which the API repeats for 3 s; copies the last units' entities, the projections that differ, the timers and counters; waits until the old stream delivered the tenant's units; raises the new store's positions above and switches: the old store refuses the tenant naming the new one, and every process routes there at once (the fences are read again each second for the reads). `--drop-old` drops its rows there but its fence and analytics. On the pilot on PostgreSQL under 700 commands a second: 52 612 commands, none failed, none repeated past the API's own repeats, the tenant held 0.55 s (7.3 s before the copy was parallel and the projections caught up each round); its rows, positions (42014… after 42013), history (245 500 events archived), keys and analytics (99 398 rows before the switch, 81 723 after, the applied position continuous) checked in both databases; then `tenants.acme.main: big`, the engine rolled and `--drop-old main`. The pilot's tests pass with two main stores on PostgreSQL. **Found:** `--drop-old` must not drop the tenant's analytics, which may share the database; a copy that stopped is dropped by the next move; the zone test of the pilot depended on the hour the tests started (now Kiritimati against Pago Pago, 25 hours apart).
  - **ClickHouse's cluster (A10):** `cluster: reasonr` alone: the store finds the engines of copies the servers have (`system.table_engines`, `system.database_engines`), makes each tenant's database on every server, writes a block when most servers have it (a cluster of one server — a restore's — waits for no quorum, which never came), reads every such block, waits for the servers that answer on a change. The deduplication window of one server is the server's setting, checked when the store connects (the code names no engine of copies). reasonr-deploy makes a cluster of three servers with Keeper on each in Compose, Kubernetes (Parallel StatefulSet, a headless Service, a PodDisruptionBudget, the configuration's hash rolling it) and on Linux services, restarted one at a time; `check` asks the store to name the cluster. The conformance suite passes on kind and in Compose, with a server down too. The newer images leave a probe's exec no shell: the readiness is the HTTP ping. **A restore** gives the restored environment a ClickHouse of its own and rebuilds its analytics before traffic — in Compose the restored engine reached the environment's ClickHouse and would have written its analytics; on Linux services a restore beside refuses ClickHouse for now.
  - **The load (§7):** PostgreSQL, 10 million `RideLine` events in a tenant: a page of a month by day and class 0.37–0.72 s (target 1 s), of a year 1.4–1.5 s (3 s), the dashboard's rollup 1–3 ms (100 ms). ClickHouse, 100 million events (this machine: Docker's 12 CPUs, 8 GB; 1 billion would take 30 GB): a month 0.14–0.17 s, a year 0.87–1.18 s (the server reads 96 million rows, 3.8 GB, in 0.87 s; the bare group by in 0.55 s — the machine's pace, so about 9 s for a billion here: the target needs a server about ten times faster, or the rollup), the rollup 3–17 ms. **Found by the load:** the wide table's 540 columns made each wide part some 2 000 files and a bulk insert took the disk's inodes, and a block of a tenant's history took the server's memory: a part stays compact up to 256 MB and a rebuild writes blocks of 50 000 rows.
  - **The release:** reasonr-clickhouse on GitHub with `make check` and CI on ClickHouse 25.8 and 26.11 (red until 0.7.9 releases the engine's analytics port); a node of reasonr-release's graph with a ClickHouse service; reasonrd links it from 0.7.9 (reasonr-dist). The documentation translated (0 stale, 0 untranslated pages); its glossary takes the reports' terms.
  - **Not done:** C1–C4 run end to end with ClickHouse and their restore drills (the parts are checked one by one above); partitions by month in PostgreSQL and keyset cursors for the groups (the targets are met without them; an aggregate's page computes every group whatever its cursor); a billion events in ClickHouse (the disk; replaced on 2026-12-19 by 100 million compressed on the current machine, plan 0052 P6); `make refs` (with the released compiler).
