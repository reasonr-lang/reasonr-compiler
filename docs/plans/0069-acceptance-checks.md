# Plan 0069. Events in then, and tests that wait

| | |
|---|---|
| **Basis** | When an existing system moves to a model, its acceptance criteria are written before the model is done. Two things could not be said. (1) That a command raised an event once, or not at all: a second grant of a group a member already has must raise no event, yet every query shows the same set either way, and a query written only for a test adds to the public API and its access. Events are the model's surface: extensions react to them, analytics counts them. (2) A test whose behavior is not made yet: run, thousands of such tests hide the regressions of the part that works; in comments, or on a branch, they lose the checks of names, types and fields the day a signature changes |
| **Status** | Done (2027-01-02): both, with the limits of §3 |
| **Repositories** | `reasonr-compiler` (syntax, checks, IR, bytecode, VM, scenarios, the editor's test list), `reasonr-engine` (the drivers' events, the test API, the run and its reports) |

---

## 1. Events in then

```rr
test "A grant again raises no event"
  given
    [m1].Admit().as(manager)
    [m1].Grant(group: "a").as(manager)
  when
    [m1].Grant(group: "a").as(manager)
  then
    event([m1].granted(), count: 0)
    Member.Groups(memberId: m1).as(manager).matches(groups: ["a"])
```

- `event([x].name(fields))` — an event of instance x; `event(Type.name(fields))` — of any instance of an aggregate or an actor.
- Only the written fields are compared, as in `notification` and `request`.
- Without `count` — at least once; `count: n` — exactly n times, a number as is (0, 1, 2…). Two equal checks do not prove a multiplicity: `count` does.
- Other events are allowed, and their order is not checked: an extension's independent event breaks no base test.
- The events counted are those of the units of work the when step committed: its command's, the reactions in its unit, the timers of `when clock(…)`, the fakes' cascade it set off. Not given's, not meanwhile's steps', not a unit an error cancelled: `error(…)` and `count: 0` go together.
- E0804 before a run: an unknown event, a type with no events, a wrong field or type, a count that is not a number as is. Renaming the event renames the check; references find it.
- A failure says the check, the counts expected and raised, and the events of the type raised — sensitive and free-text fields hidden.
- The drivers: memory reads the engine's outbox; api and web read `GET /_test/{tenant}/captured?events=K` (`{"type", "id", "event", "args"}`).

## 2. Tests that wait

```rr
@pending("the check of a blocked member")
test "A blocked member gets no group"
  ...
```

- The test is checked as any: names, types, fields, access. A reference to what is not declared stays an error.
- It runs on no driver by default: not even its given. `reasonrd test --pending` runs the ones `--run` or `file:line` choose, with the usual diagnostics; the mark stays until the author removes it.
- The reason is required (E0809); `@pending` does not go with `@required` — a base guarantee runs always — nor with `@lesson`.
- The reports: the text summary says `pending: N`, and `PENDING` instead of `ok` when nothing ran but pending tests; `-v` lists them. The JSON has `pending` (name, file, line, reason), `declared` and `pendingAll` beside `passed` and `failed`.
- A pending test covers nothing: it does not run.
- `reasonrd test --no-pending` fails a model with any pending test, whatever `--run`, `file:line` or `--affected` choose — before a release.
- `--affected`: a test whose mark goes is affected, though its code is the same (its node's hash holds the mark).
- The editor's test list shows the reason; a pending test runs when chosen itself, and is skipped in a module's run. `reasonr scenarios` has `pending`.

## 3. Not done

| What | Why |
|---|---|
| The order of events | No case yet where two events swapped break a requirement |
| A coverage report of events checked, beside raised | Until models check events, it would list every event |
| Refusing a test moved from active to pending against a base revision | A project's CI does it: `reasonr scenarios --format json` of both revisions |
| One reason for a group of tests | A mark is removed from one test; a shared reason would make that an edit of a shared place |

## 4. Progress

| Stage | Status |
|---|---|
| Syntax, checks (E0804, E0809), the formatter, the editor | Done |
| IR `expect.event`, bytecode `expect.event` (after the others: their numbers stay), the VM | Done |
| The drivers: memory, the test API and api, web through it | Done |
| `@pending`: the run, `--pending`, `--no-pending`, the reports, the coordinator, impact | Done |
| The RFC and the documentation | Done |
