# Plan 0065. Streams, and who made a change

| | |
|---|---|
| **Basis** | A model of LLM agent runs: a run's answer arrives as hundreds of chunks a person watches come in, which are not facts; and its audit asks who did each thing, under impersonation too. The rule kept: the framework gets only what a model cannot write itself |
| **Status** | Done 2026-12-23 on the branches `streams-callers` (compiler, engine, web, postgres, clickhouse, docs); for 0.8.1 |
| **Repositories** | `reasonr-compiler`, `reasonr-engine`, `reasonr-web`, `reasonr-postgres`, `reasonr-clickhouse`, `reasonr-docs` |

## 1. F2: who made a change

Plan 0049 already writes the caller into every unit of work (`By`) and `history` reads it as `by`. Missing were:

| Gap | Change |
|---|---|
| Acting as someone else (`X-Reasonr-Act-As`), the unit named only the person acted as; the real caller was a line in the server's log | The unit's `By` keeps both: `Riders.Rider:… impersonated by Auth.User:…` (`kind.WithImpersonator`, like `ByOperator`); a replay takes the caller without it (`kind.CallerOfBy`) |
| A report could not read who made an event | `[T.events]` and `[T.event]` have a fourth own column, `committedBy` (`string?`; `none` for rows written before), so an audit is an ordinary search: `[Agent.events].where(committedBy != none && committedAt >= since).group(who: committedBy, event: event)`. The analytics port's row carries `By`; memory, `memrows`, PostgreSQL (`_by`) and ClickHouse (`by`) keep it, the existing tables get the column on their next `EnsureAnalytics` |
| A uuid with a zero high half (`0000…c1`) read as a number in `By` | Formatted by the type's identifier strategy |

The name is `committedBy`, not `by`: events of existing models have fields named `by` (E1707 would refuse them).

## 2. F1: streams

```rr fragment
external(llm) Llm
  request complete(run Run.Id, prompt string)
  stream output(runId Run.Id) reads Run.Card

screen RunPage(runId Run.Id)
  Card(Run.Card)
    answer(StreamText(source: Llm.output))
```

| Part | What |
|---|---|
| Language | `stream name(key T.Id) reads T.Query` in an external system: one parameter, a record's id; `reads` a public query of that type taking the id alone (E1292). A command sending a stream is E1293. The schema marks the request `TextStream` with `ReadsType`/`ReadsQuery`; the integrations contract lists streams in `x-reasonr-streams` |
| Engine | `POST /api/_streams/{System}/{stream}` by the system's role: the key checked by the codec, the text passed to the subscribers (`internal/streams`, a hub per process), 202 with their number, nothing stored. `GET /app/{app}/_streams/{System}/{stream}?key=…`: an event stream of `event: text`, for a caller the `reads` query admits with the key |
| Interface | A primitive parameter of kind `stream` (`source stream`), bound like a command's arguments (the key from the rows, the data, the screen, `me`; E0708 when nothing gives it); TypeScript `(onText) => () => void`. `StreamText(source stream) binds(field string)`: the stream while the field is empty, then the field. Web only: React Native's `fetch` reads no body as it comes |

Left out on purpose:
- chunks other than text;
- streams across processes (the system posts to the process the apps watch through);
- `emit` in fakes and `streamed` in tests: a model does not depend on chunks, its answer command carries the whole text.

Each is a later step if a model needs it.

## 3. Tests

| Where | What |
|---|---|
| Compiler | `sema/testdata/streams.rr`, `streams_ui.rr` (each E1292 case, E1293, E0708, E0716); the formatter; the explanations' examples |
| Engine | `internal/streams` (fan-out, a slow subscriber, the end); `appapi.TestStreams` (subscribe, post, the key spelled otherwise, role, a refused key, no key); `appapi.TestActAs` (the history names the impersonator); `porttest.RunAnalytics` (`committedBy` grouped and filtered) on memory, `memrows`, PostgreSQL, ClickHouse; `testdata/analytics` "Who made the events" |
| Web | `StreamText`: streams then shows the field, stops its subscription, does not subscribe when the field is there |

## 4. Found while a project used it

| What | Fixed |
|---|---|
| A system with a fake had its streams skipped; a system named short was not found; the reads type was a type reference | `e0edd38`, engine `5a8bd4e` |
| A stream's key could not come from the data of a primitive bound to one value (a conversation's card with its run): only a list's rows were in scope | `c6f36be` (`streams_ui.rr`: `Answer(Run.Latest, source: Llm.output)`) |
| The children of a context's own row type (`children(TaskRow)` of `list<TaskRow>`) were typed `Item[]`, though the runtime renders them per row | `bedc33a` (uigen `contexts`: `Sales.Board`) |
