# The work loop

An agent changes a ReasonR model in a loop that ends when the compiler and the tests agree. The formats of the compiler's and the engine's answers are in the compiler's and the engine's `AGENTS.md`.

1. Read the task's acceptance tests first; if there are none, write them first and have a person approve them (`reasonr docs process`).
2. Edit the `*.rr` files.
3. `reasonr fmt -w <module>`.
4. `reasonr check --format json <module>`. For each error, apply its `fixes` as they are; without fixes, read `reasonr diag explain <code>`. Repeat until it exits with 0, then read every warning: a warning is almost always a mistake.
5. `reasonrd test --format json <module>` (in a project, `reasonr test --format json`); while editing, `--affected`. A failure is the model's logic or the test's expectation: rerun it with `-v <file>:<line>` to see each step.
6. Before handing back: `reasonrd test --coverage transitions,model` (and `ui` with `--driver web` when screens changed): every new command, event, error and transition is covered, or the error is an `@invariant`.

When a rule here or in `reasonr docs rules` seems to stop the task, the task is usually asking for something the model should express differently: `reasonr docs recipes` has the usual ways.

## A large model

A model larger than the context is read in three levels, never all at once; the language makes the outer two enough, since a command reaches another bounded context only through its ACL and its public commands and queries:

1. **The map first**, always: `reasonr map` (or the `model_map` tool of `reasonr mcp --dev`) — the bounded contexts, their aggregates, the ACLs between them, the apps.
2. **The surface** of the contexts the feature touches or calls: `reasonr map --surface Booking,Billing` (`context_surface`) — their public commands and queries, events, errors, ACLs and who reacts to their events. `reasonr map --find "…"` (`find`) finds where something is when the map does not say.
3. **The code** of only the contexts the feature changes: `reasonr map --files Booking` (`context_files`), with their tests.

Before finishing, `reasonr check` over the whole model: its errors show what was not read.

## Names, not text

Search and edit the model by its names, never by text search (`grep`, `sed`, a script): the compiler resolves each name, so it finds a field read through a row, a named argument and a type inside `Share.Id`, and it leaves out another type's member of the same name. A name is the full one (`Booking.Ride.Cancel`, a field `Booking.Ride.status`, a parameter `Booking.Ride.Cancel.reason`), its end (`Ride.Cancel`) or a place `file.rr:line:col`.

| Instead of | Use |
|---|---|
| searching where a name is used | `reasonr refs Booking.Ride.status` (`refs`): each use with the declaration it stands in and its part — model, ui, test, fake, demo; `--part test` for the tests only |
| reading a file to see one declaration | `reasonr show Booking.Ride.Cancel` (`show`): its text with comments, annotations and line numbers; `--refs` adds the uses |
| a search and replace of a name | `reasonr rename -w Booking.Ride.Cancel.reason why` (`rename`): every use, the `{placeholders}` of the titles; refused when the module would have more errors |
| reading a command to know what it does | `reasonr explain Booking.Ride.Cancel` (`explain`): access, checks, actions, callers, UI places |
| searching who reacts to an event, who calls a command | `reasonr refs Booking.Ride.cancelled`, `callers` |
| searching for a thing by its meaning | `reasonr map --find "cancel a ride"` (`find`), with the file and line |

The tools in parentheses are those of `reasonr mcp --dev`, for an agent that takes MCP tools. Go and TypeScript code that names the model (an integration's handlers, a primitive's props) is not renamed: `reasonr check` and their own builds find it.

