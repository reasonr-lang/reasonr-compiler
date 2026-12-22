# ReasonR for VS Code

Support for the [ReasonR](https://github.com/reasonr-lang/reasonr-compiler) business logic language (`*.rr` files).

The language, the engine and the tools: the documentation at https://reasonr.dev/docs/.

- **Highlighting**: the TextMate grammar works without the server too; with the server, semantic highlighting is added: fields, parameters, events, errors, notifications, public and private commands, sensitive data.
- **The Markdown preview**: ```` ```rr ```` blocks are highlighted with the same grammar, in the preview theme's colors; annotations (`@title`, `@sensitive`) have a color of their own, apart from the keywords.
- **Diagnostics**: compiler errors and warnings as you type, with notes and declaration places.
- **Quick fixes**: compiler hints with edits ("add an index" and others).
- **Formatting**: the same as `reasonr fmt`; the **ReasonR: Format** command or regular document formatting.
- **Hover**: the type, the signature, the `##` documentation, the subject of sensitive data.
- **Go to definition and find references**, extensions included.
- **Go to a symbol in the workspace** (Cmd+T, Ctrl+T on Windows and Linux): types, their fields, commands, queries, events and errors, external systems, roles, screens, apps and primitives of every `*.rr` file under the workspace folders, by part of the name (`RateRo` finds `RateRow`). The extension starts with a workspace that has a `reasonr.yaml`.
- **Completion**: members after `.` and `?.`, argument names, enum values, fields in `where` (index fields first), keywords for the place.
- **ReasonR: Explain command**: a description of the method at the cursor: access, checks, actions, callers (`reasonr explain`).
- **ReasonR: Show scenario**: the test at the cursor in words, as `reasonr scenarios` says it, in the Markdown preview; the hover on a test's name shows it too, and the hover on a pattern's or a template's use its lines.

## Installation

Install the extension **ReasonR** (publisher `reasonr`) from the Visual Studio Marketplace, or from Open VSX in VSCodium and the other editors on it. Its version is the framework's.

When `reasonr` and `reasonrd` are not on `PATH`, the extension offers to download them, the versions of its own, from the releases of reasonr-compiler and reasonr-dist (linux amd64 and arm64, macOS arm64), checks each archive against its release's `SHA256SUMS`, keeps them in its storage and puts them first on the `PATH` of the editor's terminals. Or install them yourself:

```
go install github.com/reasonr-lang/reasonr-compiler/cmd/reasonr@latest
go install github.com/reasonr-lang/reasonr-dist/cmd/reasonrd@latest
```

## Settings

| Setting | Default | Description |
|---|---|---|
| `reasonr.server.path` | `reasonr` | The compiler path; the server starts with the command `reasonr lsp` |
| `reasonr.test.command` | `reasonrd` | The engine that runs the test explorer's tests and the debugger |

## Development

- `npm run compile` builds `out/extension.js`;
- `npm test` checks the grammar on the RFC examples;
- F5 in VS Code with the `vscode` directory open runs the extension in a separate window.
