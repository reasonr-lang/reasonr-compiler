# The rules

The rules an agent must keep when it writes a ReasonR model, each with its reason in one line: the reason is what decides a case no rule names. The guide for product engineers explains each at length (https://github.com/reasonr-lang/reasonr-docs/blob/main/08-guide/README.md).

## Changing state

1. **A field changes only in an event; an event only assigns fields.** No `if`, calls, `now`, `new` or rules in an event (E0301, E0302). Why: events are applied again to rebuild a record and must give the same result.
2. **Decide in the command, record in the event.** Compute values in the command and pass them as the event's parameters.
3. **In a command, fields are the snapshot at its start**, even after it raised events; `after` is the record with the command's events applied. Check outcomes ("at most three") against `after`, preconditions against the fields.
4. **An error does not stop a command; any error at its end cancels everything it did**, in every record it touched. Collect the checks, then `if hasErrors` / `return`. Errors cannot be caught: a record that must react to another's situation is called through a command.
5. **Fields, parameters and local names are all different** (E0103): `driver = driverId`.
6. **A record exists once an event happened to it.** Refuse a second creation with `if [id]`; there is no insert and no delete. A record no longer used gets a status; personal data is erased with `forget`.

## Other records

7. **A command reaches another record only by identifier**: `if [x]`, `if ![x]`, `[x].cmd(…)`, `[x]?.cmd(…)` when it may be missing. It never reads another record's fields (E0217) and never searches.
8. **The record that owns the data keeps its rule.** "No two in one slot", "at most three open visits": the record whose field holds the data checks it in its own command, which the others call. A rule placed elsewhere does not hold when two requests come at once.
9. **What a command must know of others comes as arguments, or from `prepare`** (typed `let`s calling queries, before the unit of work). What `prepare` read is a snapshot: a rule that must hold is checked again by its owner's command.
10. **Everything one request causes is one unit of work**: all its records' events apply together or not at all.
11. **For many records, `fanout`**, a unit of work per row; there are no bulk updates.

## Reading

12. **A query returns a value object, a `page<V>` or a `list<V>`**, never a record, and has no effects. Every path ends with `return value`, or an error and a bare `return`.
13. **Every list is bounded**: `.page(pageReq)` or `.limit(n ≤ 100)` (E0505); `.select(…)` comes last; `.where` is `&&` of field-against-value comparisons, no `||`, no field-to-field (use `in` with a list, or a projection); a filter the user may leave empty is `field == value?`.
14. **A search needs an index**; W1240 names the index to add. Uniqueness is `@unique(error) index`, never check-then-write.
15. **A query reads only its own type's records**; another type's data comes from that type's query.
16. **A report over many records is an aggregate search over their events**: `[T.events]` or `[T.event]` with `.group`, the aggregates and `.page`, `.limit` or a `stream<Row>` query; a dashboard read at once is a `rollup`. Never counters kept only for a report. Why: the events hold the whole history, so any period and any grouping is a query, not a new counter.
17. **An event carries what its reports will read**: the class, the amount, the time of the fact, the names a report shows; a correction carries its change, not the new total. Why: a report reads events only, and an event cannot gain a field for the past.

## Time and the outside

18. **A command never waits.** A request to another system returns nothing and leaves after commit; the answer is a public command with the system's role; a deadline is a timer passed as `timeout` or a machine `timeout`. A value needed before acting is an external query in `prepare`.
19. **Status flows are machines**: `machine(field, [state: [next…]])`, `@when(state)` on commands, `timeout(state, …)` for "after 15 minutes", `on enter`/`on leave` for what every arrival does.
20. **Later is a timer on the record** (`schedule`, `cancel`), never a job that scans.
21. **A notification is not stored**, goes to the initiator unless `to:` names an actor or `role(r)`; a command run by a timer or a fan-out always names `to:`.

## People and data

22. **Access is in the parentheses**: roles, actor types (`me`), `self`, a field holding the actor. Never check the caller by hand.
23. **"Only their own" is a `scope`**, not a condition repeated in queries.
24. **Sensitive data (personal data, tokens, secrets) is `@sensitive` on the field and on every parameter it travels through**, always optional; it flows only to sensitive places (E0901), never into an error's argument (E0908): the error names the mistake without the value. A value a query answers holds its subject's id and marks the field `@sensitive(<id field>)`, or its sensitive field cannot go to an external request (E0909).
25. **Money is `decimal`**, never `float`; no implicit conversions: `decimal(x)`, `int(x)`, `string(x)`.
26. **A value object is checked when made**: put its invariants in `check(…)`.
27. **Every public command and query an agent may call has `@mcp("…")`**: when to call it and what to ask first; `@mcp(hidden)` for one agents must not call (W1011).

## Structure and change

28. **A bounded context sees another only in its ACL** (E1407): reactions `on Other.Type.event`, `actor X = Other.Actor`, ACL queries; translate identifiers, values and enums there.
29. **A customer's difference is an extension**: `extend`, replaced `rule`s, `on` reactions, `exclude(test:, reason:)` for a base test it breaks on purpose. Never a copy of the model.
30. **Unfinished work goes behind a `feature` flag**; old tests stay unchanged, new behavior gets `@feature(flag)` tests.
31. **A released API keeps its names**: rename with `@was(old)`, give a new parameter a default, retire with `reasonr api deprecate`.
32. **An event's parameters are never removed or retyped**; a new parameter has a default; a new meaning is a new event.

## Tests

33. **Write the acceptance tests first and keep them unchanged** unless the requirement changed: they are the contract the person approved.
34. **A test uses only public commands and queries**, `.as(role or actor)`; errors are exact, notifications and requests are "contains"; `clock(±d)` moves time; fakes are set up without `.as`.
35. **Every new command, event, error, transition and screen place is covered by a test**, or the error is an `@invariant` with its `##` saying which invariant.

## Screens

36. **A screen is primitives, bindings, labels, `visible:` and transitions**; no styles, loops or expressions. A block the catalog lacks is a declared `primitive`, ordered from the UI developers.
37. **Arguments bind by name**: name a query's value fields like the command's parameters so a form fills itself; an identifier input needs a `default(Type.Id, EntityPicker(…))`.
