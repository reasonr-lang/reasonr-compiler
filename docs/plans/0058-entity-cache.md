# Plan: the entity cache of the stateless engine

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 12. The author (2026-12-21): an entity read by its identifier should not cost a trip to the database every time |
| **Status** | Approved by the author on 2026-12-21: the design of §3 as proposed, but personal values kept opened in the cache (D3). Built together with plans 0057–0063, released with them as 0.8.0 |
| **Repositories** | `reasonr-engine` (the cache, the change feed's keys), `reasonr-engine/port` (`ChangeBatch`), `reasonr-postgres`, `reasonr-kafka` and `reasonr-mongodb` (the hubs carrying the keys), `reasonr-stateless`, the other engine kind (its gateway's cache moves into the engine), `reasonr-dist`, `reasonr-docs`, the pilot |

---

## 1. What there is

- **The other engine kind's gateway** keeps an LRU cache of entities by memory (`cache: 256MB` by default): the leader sends the gateways a stream of (tenant, type, id, version), a record older than a change is dropped, versions from the stream are kept for a few seconds against the read–change race, a broken stream clears the cache, `reads: linearizable` bypasses it.
- **The stateless kind** keeps none: every `Load` by identifier — a command's target, a query by id, an ACL's reaction, a `prepare` — reads the main store. What it caches is the grants and scopes (admission, plan 0029, dropped by the change feed) and the subjects' keys (dropped by the forget hub).
- **The change feed** (`port.ChangeFeed`) carries per committed unit its tenant, position and the types it wrote, not the records.
- **Commits check versions** of the records a unit writes; a unit that only reads a record does not check it.

## 2. What it gives

A read by identifier from the instance's memory when the record has not changed since; the database read only on a miss. Measured first (S0): the store reads per command and per query of the pilot's load.

## 3. Design

1. **One cache in the engine** for both kinds: the gateway's (keys, versions, tombs of the change stream, the epoch, a size by memory, metrics) moved into the engine and exported through `kind`; the other kind uses it instead of its copy.
2. **Where it sits:** in front of the rows store's `Load`, per process, for every tenant: (tenant, type, id) → (version, record). Searches, histories and projections are not cached.
3. **The change feed carries keys:** `ChangeBatch.Keys` — the (type, id, version) of each record a unit wrote. A hub whose message is limited (PostgreSQL's `NOTIFY`, 8,000 bytes) sends the types only when the keys do not fit, and the receivers drop that tenant's records of those types. Behind the framework flag `port.changeKeys` (plan 0056) until every hub sends them.
4. **Correctness:**
   - an instance's own commit puts the new versions in its cache at once, so its caller reads its own writes;
   - another instance's commit drops the record when its key arrives (milliseconds through the hub); a query carrying `after` waits for the feed to pass that position, else reads the store;
   - a command that writes a cached record is protected by the commit's version check: a conflict drops the record and the unit runs again from the store;
   - a command that ends without writing a record it read from the cache (an error, a refusal by state) confirms the record's version with the store before it answers (one indexed read of the version), and runs again when it was stale;
   - a lost feed (the channel closed) clears the cache and starts a new epoch, so reads started before cannot put old records back.
5. **Personal data:** records are kept as the instance uses them, with their personal values opened (D3); a `forget` drops the subject's records on every instance through the forget hub, as the subjects' keys are dropped today, so nothing forgotten is served from memory.
6. **Configuration:** `stateless: {cache: 256MB, reads: cached | linearizable}`, as the other kind's; `cache: 0` turns it off; the test mode runs with it on so the suites see it.
7. **Metrics:** `reasonr_cache_hits_total`, `_misses_total`, `_bytes`, `_dropped_total{reason}` (change, conflict, stale, forget, epoch) in the metrics' catalog (plan 0048), on the generated dashboards.

## 4. Stages

| Stage | Content | Done when |
|---|---|---|
| **S0. Measure** | Store reads per command and query on the pilot's load (a counter in the rows store) | The numbers before, in §6 |
| **S1. The shared cache** | The cache moved into the engine, the other kind on it | The other kind's tests and the distribution's pass unchanged |
| **S2. Keys in the feed** | `ChangeBatch.Keys` behind `port.changeKeys`; memory, PostgreSQL (with the fallback to types), Kafka; conformance for both paths | `porttest` passes with the flag on and off |
| **S3. The stateless cache** | §3 items 2–7; the version probe for commands without a write | Conformance: two instances, a change on one is not read stale on the other after the feed; a forgotten subject's record is not served; a lost feed clears |
| **S4. The pilot** | The pilot's load on two instances and PostgreSQL with the cache on | Store reads by identifier down by at least 90 % on a load of reads, and fewer on the evening peak with no time lost (the target as the author put it on 2026-12-22, §6); every acceptance test green on memory, API and the web with it on |
| **S5. Documentation** | The engine's configuration and operations pages, the metrics, how to check it | The docs' checks pass |

## 5. Decisions (taken 2026-12-21)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | One cache or two | **One, in the engine, for both kinds** | Two copies |
| D2 | Commands from the cache | **Yes, guarded by the commit's version check and a version probe when nothing is written** | Commands always from the store: half the benefit |
| D3 | Personal values in the cache | **Opened, dropped on `forget`** (the author) | Sealed, opened per read |
| D4 | On by default | **Yes, 256 MB, as the other kind** | Off until asked |

## 6. Progress

Built 2026-12-22 (unreleased, branches `v0.8`):

- **S1.** `internal/entitycache` in the engine, `kind.EntityCache`; the other kind's gateway uses it, its own copy removed.
- **S2.** `port.ChangeBatch.Keys` and the flag `port.changeKeys` (on from 0.8.0): the keys ride in the change signal after its types, so every hub carries them as it carries the signal (PostgreSQL's large messages already go through a row); a unit of more than 256 records sends its types only. The kernel's tests pass with the flag on and off.
- **S3.** The kernel reads records by identifier through the cache (commands and queries); its own commit puts the new versions; a conflict runs the command again from the store; a record a command only read is confirmed by a version probe; a query with `after` reads the store until the feed passed it; a forgotten subject drops its tenant's records; a lost feed clears it; blind writes and sharded counters are not cached. Found on the way: the host never passed the change feed to a kind's kernel, so the stateless kind's admission cache of plan 0029 had run without it; now the kernel gets the feed when a hub links the instances or in test mode's one process, and caches nothing without it (instances without a hub would read each other's changes stale). `stateless: {cache, reads}`; the metrics.
- **S4.** The pilot's evening peak (`peak.perf.rr`, 20 paths a second on each of two instances on PostgreSQL with its hub, 40 s):

| | Loads by identifier from the store, per instance | Cache hits / misses | p50 | p95 |
|---|---|---|---|---|
| `cache: 0` | 21,674 | — | 2.35 ms | 5.87 ms |
| `cache: 256MB` | 13,215 (−39 %) | 8,758 / 7,432 | 1.71 ms | 4.99 ms |

Not 90 % on this load, nor can it be: it books and calls, so a record changed on one instance is dropped from the other's cache by the feed and read from the store there again, and most misses are such reads or the first reads of records just made. The hits are bounded by how many times a record is read between its changes; the cache is right to miss them. The author (2026-12-22): not a problem — the target of 90 % is a load of reads'. On a load of reads (2026-12-22, `cards.perf.rr`: the office opens five drivers' cards, 50 paths a second on each of two instances, 40 s) it is:

| | Loads by identifier from the store, per instance | Cache hits / misses | p50 | p95 |
|---|---|---|---|---|
| `cache: 0` | 20,005 | — | 1.35 ms | 1.60 ms |
| `cache: 256MB` | 5 (−99.98 %) | 20,000 / 5 | 0.26 ms | 0.34 ms |

The pilot's tests pass on memory and the API with the cache on (702 and 706).
- **S5.** Done: the engine kinds' page has the cache's settings (`stateless: {cache, reads}`), how it stays right across instances, what it does not cache, its metrics, the pilot's numbers and how to check it; the framework flags' page has `port.changeKeys`; the metrics' reference comes from the engine's catalog at the release. The docs' checks pass.
