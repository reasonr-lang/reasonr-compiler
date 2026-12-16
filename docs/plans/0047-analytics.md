# Plan: analytics on a wide event table

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), item 20. Reports over any period computed by the database, on the model of ClickHouse: the counters a model keeps by hand in its units of work give way to queries that group and aggregate |
| **Status** | Draft 2026-12-16; the decisions of §11 are the author's to take |
| **Repositories** | `reasonr-compiler` (the sources, `.group`, the aggregates, rollups, checks, IR and bytecode), `reasonr-engine` (the wide row, the analytics port, the memory reference, the conformance suite, the rebuild), `reasonr-postgres` (the PostgreSQL adapter), `reasonr-clickhouse` (new: the ClickHouse adapter), `reasonr-dist` (`reasonrd` with both), `reasonr-deploy` (ClickHouse in the three ways), `reasonr-web` and `reasonr-mobile` (charts and pivot tables), the other engine kind's private repository (its own plan), the pilot, `reasonr-docs` |

---

## 1. What there is, and what is missing

Measured on the code of 0.7.7:

- **A search does not group.** `[Type].where(…).sort(…).page(…)` or `.limit(…)` (≤ 100) reads records; `.totals(field)` counts by an enumeration's values, each count bounded by 1,000 (plan 0026). A sum over a period has to read every record into the query and add them up there, which the limit of 100 forbids.
- **So models keep counters by hand.** The pilot's Reporting context keeps `RideDay` (rides by day and class) and `DriverDay` (a driver's day: 16 counters added up from a `Tally` in each fact's unit of work): one more entity written by every ride, a report fixed at the moment it was designed (a new cut means a new counter and its back-fill), a day taken in UTC (`at.date`), and no report over history older than the counter.
- **The engine has nothing columnar.** PostgreSQL keeps an entity's state as `state jsonb` with columns only for index keys (RFC §31.2); the event store `ev_events` keeps the event's arguments as `jsonb`, without the entity's fields. RFC §31 names ClickHouse as the event store's other adapter, and plan 0003 lists it in the adapters' backlog (E6), but no adapter exists.
- **What products ask for** (the requirements of the products being moved to ReasonR, without the counters):
  - hours written off, by person, team, role and project, over any range of dates: tens of thousands of records per window;
  - active users by day, week and month, by role;
  - plan against actual, and the share of requests answered within their SLA;
  - the sales pipeline as it stood every Friday of a quarter, and its change explained by cause;
  - in the pilot: rides and earnings by day, class and zone, drivers' utilization, the booking funnel.

## 2. The wide row

Every event, when its unit of work commits, gives one **wide row**:

| Column | Content |
|---|---|
| `tenant`, `type`, `id` | the entity |
| `at`, `position`, `seq` | the time of the unit of work, its position, the event's number in it |
| `event` | the event's name |
| the entity's fields | the state **after** the event, a column per field |
| the event's arguments | a column per argument, under the event's name |

- **Sensitive fields and arguments never enter it** (RFC §20). `forget` has nothing to shred there; the row still holds the subject's id, which identifies no one once the key is gone.
- **Types.** Value objects are flattened into columns (`price.amount`, `price.currency`). Lists and sets become arrays, enumerations their names (low-cardinality), identifiers text, `decimal` a 128-bit decimal with 18 digits (the same exact sum everywhere). `timestamp` becomes microseconds in UTC, `date` a date. A `file` keeps its size and media type only, and maps are left out.
- **Where it comes from.** The VM already holds the state after each event of the unit. The commit writes the non-sensitive part of it to the outbox with the event, and the analytics sink, an outbox consumer like the event store (RFC §31), appends it after commit. A query with `after` waits for its position, as asynchronous projections do (plan 0003, decision 4). So a caller sees its own command, and the test driver always passes `after`.
- **Append-only.** A row is never changed: a renamed field (`@was`) reads both columns as one, a new field is a new column (empty in older rows), and a removed field keeps its column for history.
- **A rebuild.** `reasonrd analytics rebuild [--tenant] [--type]` replays the event store through the events' bodies, entity by entity, and writes the rows again. This is how a type gets its history when analytics is switched on, and how the table is restored. The state an import brings without events (RFC §32) gives one row, `imported`, at the import's time. Archived history lines give their arguments, and their fields when the line carries them (§9).

## 3. The language

A query of an entity reads three sources:

| Source | The rows |
|---|---|
| `[Ride.completed]` | the wide rows of one event |
| `[Ride.events]` | the wide rows of every event of the type; `event` names the event |
| `[Ride]` with `.group` | the current state: the latest row of each entity |
| `[Ride].asOf(t)` | the state at `t`: each entity's latest row at or before `t` |

In `.where`, `.group` and `.select`, bare names are the entity's fields at that row's moment, as in a search. `event.<arg>` reads the event's argument (`event` is reserved, so it clashes with nothing), and `at`, `id` and `event` are the row's own columns.

```rr fragment
value DayClassRow
  day date
  classCode string
  rides int
  fares decimal
  late int

aggregate Ride
  ...
  ## Completed rides and fares by day and class, in the tenant's zone
  query(Staff) ByDay(from date, to date) list<DayClassRow>
    let z = tenant.zone
    return [Ride.completed]
      .where(at >= from.at(time"00:00", z) && at < to.addDays(1).at(time"00:00", z))
      .group(day: at.dateIn(z), classCode: classCode)
      .sort(day, classCode)
      .limit(1000)
      .select(DayClassRow(
        day: day,
        classCode: classCode,
        rides: count(),
        fares: sum(event.amount),
        late: count(if: event.minutesLate > 5),
      ))
```

- **`.group(key: expr, …)`** names the keys. `.select` builds the value from the keys and from aggregates, and a field that is neither is an error. Without `.group` the query returns one value: the totals.
- **Aggregates:**
  - `count()`, `sum(x)`, `avg(x)`, `min(x)` and `max(x)`;
  - `countDistinct(x)`;
  - `quantile(x, q)`;
  - each with `if: condition` (a conditional aggregate: a share is `count(if: …)` over `count()`).
- **Time buckets** in a zone:
  - `at.dateIn(z)`, `at.hourIn(z)` (they exist: plan 0028);
  - `at.weekIn(z)`, the ISO week's Monday;
  - `at.monthIn(z)`, the month's first day.

  `tenant.zone` is the tenant's zone (§11, D7).
- **`.having(cond)`** filters groups by their aggregates. `.sort` takes keys and aggregates (`desc(sum(event.amount))`), so a top N is `.sort(…).limit(n)`.
- **What is bounded is the groups returned, not the rows read:** `.limit(n)` is required with `.group`, n ≤ 1,000. A query over a year by day returns 365 groups whatever it reads. What it reads is bounded by time: the store's limits of §6, and `tooHeavy` when a query passes them.
- **What the database can compute.** Keys, conditions and aggregates' arguments are expressions the stores translate: fields, arguments, constants, arithmetic, comparisons, `&&`/`||`/`!`, `??`, `in`, enumeration values, the time buckets, `string(x)`. Anything else (a call to a query, a method of a value) is a compile error. The query may call other queries on the groups it returned, each at most once per group (a driver's name for each driver of a top 10).
- **No joins.** What a report groups by must be a field of the entity at that moment, or an argument of its event. A fact of another context reaches the entity through an ACL reaction, as the pilot's `RideLine` does today. The wide row then keeps the value it had: a driver moved to another base keeps their past rides in the old base.
- **Scopes and access** (RFC §19, plan 0029) apply to the rows before they are summed. A scope's filter compares the row's fields at that moment, so a caller who sees only their base sums only their base's rows. A scope over a sensitive field, which the wide row does not have, makes the type's aggregate queries an error for that actor.
- **`@mcp`** works on aggregate queries as on any query, so the assistant's analyst (plan 0040) gets every report as a tool.

### Rollups

A dashboard read often is served by a **rollup**: aggregates kept per group as the rows come, like ClickHouse's aggregating tables.

```rr fragment
## Rides by day, class and zone, for the office's dashboard
rollup RidesByDay from Ride.completed
  group day at.dateIn(tenant.zone), classCode classCode, zone zone
  rides count()
  fares sum(event.amount)
  riders countDistinct(rider)
```

- A query reads it by name, `[RidesByDay].where(…).group(…).select(…)`: it can re-group on fewer keys, adding sums and counts, merging distinct counts and taking `avg` as a sum over a count.
- `quantile` is not allowed in a rollup: exact quantiles do not merge.
- The engine keeps a rollup in the same store and position as the table. `reasonrd analytics rebuild --rollup RidesByDay` builds it again from the table, and a check compares the rollup with the same query on the table.

## 4. The stores

One logical table; the layout is the store's:

| | memory | PostgreSQL | ClickHouse |
|---|---|---|---|
| **For** | tests, the reference | small tenants, one database to run | large tenants |
| **The table** | rows per tenant and type in time order | a table per type (PostgreSQL has at most 1,600 columns), partitioned by month, a BRIN index on `at`, a B-tree on `(tenant, at)` | **one wide table**, `MergeTree` ordered by `(tenant, type, at)`, partitioned by month, sparse columns for the fields of other types, LZ4/ZSTD by column |
| **The current state** | the latest row in memory | a table of each entity's latest row, written with the row | `ReplacingMergeTree` by `(tenant, type, id)` with the position as its version, read with `FINAL` or `argMax` |
| **Repeated delivery** (the outbox is at least once) | by position | `on conflict do nothing` by `(tenant, position, seq)`, the cursor and the rollups in the same transaction | blocks by position range with `insert_deduplication_token`, the cursor written after the block; a rollup from the engine's own blocks, not a materialized view (§10) |
| **Rollups** | maps | tables updated by `insert … on conflict … do update set x = x + excluded.x` | `AggregatingMergeTree` with `-State` columns |

- **The same query, the same result.** The compiler gives the engine an aggregation plan (`port.AggSpec`, as `FindSpec` is for a search): sources, conditions, keys, aggregates, `having`, sort and limit, scopes joined in. Each adapter translates it to its own SQL. `count`, `sum`, `countDistinct` (`uniqExact`) and `quantile` (`quantileExact`, PostgreSQL's `percentile_disc`) are exact everywhere, so memory, PostgreSQL and ClickHouse give equal results. The conformance suite (`port/porttest`) checks that on the same rows.
- **Per tenant.** The store is chosen per tenant:

  ```yaml
  stores:
    main: { type: postgres, dsn: "postgres://app@db/main" }
    ch:   { type: clickhouse, dsn: "clickhouse://ch:9000/analytics" }
  analytics:
    default: main      # small tenants: the wide table in the main store's database
    tenants: { acme: ch }
  ```

  `reasonrd analytics move --tenant acme --to ch` rebuilds the tenant's rows in the new store from the event store, catches up to the head, switches, and then drops the old rows.
- **The event store is required** when analytics is on: the table is rebuilt from it, so the backups of plan 0042 do not copy the wide table (D12).

## 5. The other engine kind

Its plan, in its private repository: the wide rows come from its journal through the same port, and the queries run on the same adapters. This plan's language, conformance suite and proof are its criterion.

## 6. Limits and load

- **The rows read are not bounded by the language**, so the store bounds a query by time and memory: `analytics.limits` in `engine.yaml` (by default 10 s and 1 GiB per query, ClickHouse's `max_execution_time` and `max_memory_usage`, PostgreSQL's `statement_timeout` and `work_mem`). A query past a limit is `tooHeavy`, and the metrics count it per query.
- **The cost of the row in the unit of work.** The outbox gets the non-sensitive state after each event. Its budget on the pilot's load (plan 0017): at most +10% on p99 of a command and on the outbox's size per unit. Above that, the outbox carries the fields an event changed, and the sink completes the row from the entity's latest row (§10).
- **Targets**, measured in the pilot's load:
  - PostgreSQL, 10 million events in a tenant: a month by day and class in under 1 s, a year in under 3 s;
  - ClickHouse, 1 billion events over all tenants: a year by day, class and zone of a tenant in under 1 s;
  - a rollup's dashboard: under 100 ms in both.

## 7. The interface

- **Charts.** `Chart<Row>` (a bar per row) gets `LineChart<Row>(x, series…)`, `BarChart<Row>(x, series…, stacked)` and `Funnel<Row>(stage, amount)`.
- **`PivotTable<Row>(rows, columns, amount)`** with totals.
- **`PeriodInput`**: a range of dates with presets (this week, last month, a quarter) in the tenant's zone.
- All of it in the standard catalog, on the web and the phone, with each primitive's own test (the rule of every primitive).
- **The test drivers** read a chart as its rows, as they read a list, so a report's test checks the numbers on the screen.

## 8. Stages

| Stage | Content | Done when |
|---|---|---|
| **A0** | This plan's decisions; RFC section "Analytics" drafted; the syntax accepted by `reasonr check` behind a flag | the author's decisions in §11 |
| **A1** | The wide row: the VM's state after each event in the outbox (non-sensitive), the analytics port (`Append`, `Aggregate`, `Latest`), the memory store as the reference, the conformance suite, `reasonrd analytics rebuild` from the event store with the `imported` rows | the suite on memory; the pilot's event store rebuilt into rows that match its entities' state |
| **A2** | The language: the four sources, `.group`, the aggregates with `if:`, `.having`, sorting by aggregates, `.limit` ≤ 1,000, the time buckets, `tenant.zone`; the checks and their diagnostics with explanations; IR, bytecode, `port.AggSpec`; `--driver memory` | the pilot's reports written as queries pass on memory |
| **A3** | PostgreSQL: the tables per type, partitions by month, the latest rows, the translation of `AggSpec`, the positions and `after`, new columns on a model's release without blocking (plan 0046) | the suite and the pilot's tests through the API on PostgreSQL; the targets of §6 for PostgreSQL |
| **A4** | ClickHouse: the `reasonr-clickhouse` module, the wide table and the latest rows, deduplication by block tokens, `ADD COLUMN` on a model's release, per-tenant stores and `analytics move`; `reasonrd` includes it | the suite and the pilot's tests on ClickHouse; the targets of §6 for ClickHouse |
| **A5** | Rollups: the declaration, keeping them in memory, PostgreSQL and ClickHouse, re-grouping, the rebuild and the check against the table | the pilot's dashboard on a rollup, equal to the same query on the table |
| **A6** | Access: scopes and permissions before the sums; aggregate queries as MCP tools | a scoped report's test on all three stores; the assistant answers "rides by class last week" by the report |
| **A7** | The interface: charts, the pivot table, `PeriodInput` on the web and the phone; the drivers read them | the pilot's report screens tested through the UI |
| **A8** | Delivery (plan 0042): ClickHouse in Compose (one node, or two replicas with Keeper on three), Kubernetes (the operator), Linux services; its updates without downtime (plan 0046's rule); its metrics; restore = rebuild | C1–C4 run with ClickHouse; a restore drill rebuilds the table |
| **A9** | The pilot (§9) | §9 done |
| **A10** | Documentation: RFC section, the guide's chapter, the cheat sheet, the agents' rules, a lesson; the counters' pattern marked as superseded | the docs' checks pass with released tools |

## 9. The pilot

- **The Reporting context drops its counters.** `RideDay`, `DriverDay`, the driver's month and base counters and `Tally` go away. `RideLine` and the driver's facts stay as sources, and the reports become queries over the whole history:
  - rides and earnings by day, class and zone, in the tenant's zone (today the day is UTC);
  - drivers' utilization: minutes on a ride over minutes on duty, by driver and by base;
  - the booking funnel by day: booked, assigned, picked up, completed, cancelled, from `[Ride.events]` with `countDistinct(id)` per stage;
  - the driver's week in the app, read from a rollup.
- **The history:** the pilot's event store is rebuilt into the wide rows, so the new reports show the past the counters never had.
- **A tenant on each store:** the pilot's large demo tenant on ClickHouse, the others on PostgreSQL, the same tests green on both, and one tenant moved between them under load.
- **The load:** a generated history of 10 million rides for the targets of §6, in the pilot's staging (C1 on kind with the ClickHouse operator, C3 in Compose).
- **The import's history:** the import format's archived history lines get optional `fields`, the entity's state at that line, written by the mapper when the legacy system knows it. Then `.asOf` and the funnel cover the time before the import too.

## 10. Risks

- **The outbox grows.** Every event carries its entity's non-sensitive state. On types with many fields and frequent events this may break §6's budget. Then the outbox carries the changed fields only, and the sink completes the row from the latest row. That is a read per row in ClickHouse, so it would be batched per block.
- **Exactly once into ClickHouse.** ClickHouse has no transactions. Block tokens deduplicate a repeated block only while it is the same block within the deduplication window, so the sink must cut blocks by position the same way on a retry. A materialized view would count a deduplicated block twice in a rollup, so the engine feeds rollups from its own blocks.
- **Exact `countDistinct` and quantiles cost memory** on large groups. The limits of §6 stop them, and approximate variants (`uniq`, `quantileTDigest`) may come later, marked as approximate, with results that differ between stores.
- **A wide row is the state at that moment.** A report by a field that changes (the driver's base) gives history, not today's view. The guide says so, and `[Type]` (the current state) is there for today's view.
- **Rebuilds take time** on large tenants (a billion rows). They run in the background behind a cursor and resume where they stopped, while the tenant keeps the previous rows until the switch.
- **Archived history without fields** gives `.asOf` nothing before the import. §9's `fields` fill it only where the legacy system had the state.

## 11. Decisions to take

| # | Question | Proposal | The alternative |
|---|---|---|---|
| D1 | The physical layout | **One wide table in ClickHouse, a table per type in PostgreSQL**; one logical table in the language | A table per type everywhere: simpler migrations, but no query over several types in ClickHouse |
| D2 | What a row holds | **The entity's non-sensitive fields after the event and the event's non-sensitive arguments** (`event.<arg>`) | The fields only (the roadmap's wording): sums of what an event adds (a fare, a tip) would need a field for each |
| D3 | The sources | **Events (`[T.e]`, `[T.events]`), the current state (`[T]` with `.group`) and the state at a moment (`.asOf`)** | Events only: the pipeline on each Friday and a breakdown of today's records would stay counters |
| D4 | Where the current state is aggregated | **In the analytics store** (asynchronous, `after` for one's own command): heavy reads never load the main store | In the main store, on `state jsonb`: no lag, but a scan of jsonb on the transactional database |
| D5 | Exactness | **Exact everywhere** (`uniqExact`, `quantileExact`): equal results on every store, testable on memory | Approximate in ClickHouse: faster and smaller, but its results would differ from PostgreSQL's and from the tests |
| D6 | The groups returned | **`.limit(n)` required, n ≤ 1,000** | No limit: an accidental group by id returns millions of rows to the caller |
| D7 | The time zone of buckets | **A tenant setting `zone` (UTC by default), `tenant.zone` in the language**; the buckets take a zone explicitly | Only an explicit zone parameter: every report asks the caller |
| D8 | Scopes on events | **The row's fields at that moment** | The entity's current fields: a join per row, and history rewritten by today's access |
| D9 | Rollups | **Declared and read by name**; the compiler checks they merge | Matched automatically, like ClickHouse's projections: invisible, but hard to predict and to test |
| D10 | Which types get rows | **Every type with events**: ad-hoc reports and the assistant's analyst need no release | Only the types an aggregate query or rollup reads: a smaller outbox, but a new report needs a rebuild |
| D11 | Stores per tenant | **PostgreSQL by default, ClickHouse per tenant** in `engine.yaml`, `analytics move` between them | One store per deployment |
| D12 | Backups | **The table is not backed up; a restore rebuilds it** from the event store | Back it up too (`clickhouse-backup`): a faster restore, a second backup to drill |
| D13 | MongoDB | **Not an analytics store**: a MongoDB deployment keeps its analytics in PostgreSQL or ClickHouse | Aggregation pipelines over a wide collection |
| D14 | The import's history | **Optional `fields` on archived history lines** (§9) | No state before the import |

## 12. Progress

No stage started.
