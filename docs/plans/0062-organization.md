# Plan: the organization reasonr-lang and release 0.8.0

| | |
|---|---|
| **Basis** | [Roadmap](../roadmap.md), §2 item 16. The author (2026-12-21): the framework moves from a personal account to the GitHub organization `reasonr-lang`, with its own domain `reasonr.dev` and mail; the VS Code extension published; the Go module paths become `github.com/reasonr-lang/...`, which is release 0.8.0 |
| **Status** | Approved by the author on 2026-12-21: the organization, the domain `reasonr.dev`, the module paths on GitHub (no domain of their own), 0.8.0. D4 and D5 as proposed (the author, the same day). Built together with plans 0057–0061 and 0063, released with them as 0.8.0 |
| **Repositories** | every repository of the framework and of the pilot; `reasonr-release` (the owner, the rewrite, the publishing); the compiler's `vscode/` |

---

## 1. What moves

| What | Now | After |
|---|---|---|
| Repositories | `github.com/tycheg/<name>` | `github.com/reasonr-lang/<name>`, the names kept (D4) |
| Go modules | `github.com/tycheg/reasonr-engine`, `…/port`, the kinds, the adapters, the compiler | `github.com/reasonr-lang/…` |
| A model's modules | `requires: github.com/tycheg/reasonr-auth: v0.7.x` in `reasonr.yaml` | `github.com/reasonr-lang/reasonr-auth: v0.8.0` |
| npm | `@tycheg/reasonr-core`, `-runtime`, `-std-ui`, `-vite`, `-mobile`, `-std-mobile` and the rest | `@reasonr/core`, `@reasonr/runtime`, … (D5) |
| Images | `ghcr.io/tycheg/reasonrd`, the builder | `ghcr.io/reasonr-lang/…` |
| Signatures | the certificate identity of `tycheg`'s workflows | `reasonr-lang`'s; the verification commands in the documentation follow |
| The VS Code extension | publisher `tycheg`, `.vsix` files built locally | publisher `reasonr` on the Visual Studio Marketplace and on Open VSX, published by the release |
| Links in the documentation | `github.com/tycheg/reasonr-docs/blob/main/…` | the portal's pages (plan 0063) |

The versions released before stay where they are: the Go module proxy keeps `github.com/tycheg/…@v0.7.x`, npm keeps `@tycheg/…`, so an old project builds as before.

## 2. Design

### 2.1 The domain and mail

- `reasonr.dev` at Cloudflare's registrar (at cost), its DNS at Cloudflare: the apex and `www` to GitHub Pages (plan 0063), the organization's domain verified on GitHub.
- Mail: Cloudflare's Email Routing forwards `hello@`, `security@` and `releases@` to the author's mailbox; the accounts of the npm organization, the Marketplace's publisher and Open VSX are on `releases@`. A mailbox of its own (Fastmail or Zoho) when mail must be sent from the domain.
- `SECURITY.md` in every public repository names `security@reasonr.dev`.

### 2.2 The organization

- Created by the author on the free plan (public and private repositories); the npm organization `reasonr` is free too while its packages are public, and the Marketplace's publisher and the Open VSX namespace cost nothing; the author an owner; the release's GitHub App installed on the organization; the organization's secrets (the npm token, the Marketplace's and Open VSX's tokens) instead of each repository's.
- The repositories transferred (GitHub keeps redirects for the old addresses of git and the web); their secrets, environments, Pages and branch rules checked after the transfer.
- The Mac mini's runner group (plan 0061: the author's current machine) registered on the organization, for the private repositories only.

### 2.3 The rewrite

- `reasonr-release move-owner --from tycheg --to reasonr-lang`: the module paths in every `go.mod`, the imports, `reasonr.yaml`'s `requires`, the npm names and their imports, the images, `release.yaml`'s `owner`, the templates of `reasonr new`, the documentation's links; a dry run lists every change; the checks of every repository after it.
- `reasonr fix --move-owner` rewrites a project made before: its `reasonr.yaml`, its integrations' `go.mod` and imports, its `package.json`; the upgrade guide of 0.8.0 says so.
- The old npm packages deprecated with a message naming the new ones, the release candidates' versions with them (they wait for this instead of being unpublished one by one; the author's one-time code is needed for it).

### 2.4 The extension

- The publisher `reasonr` created by the author on the Marketplace (a Microsoft account) and the namespace `reasonr` on Open VSX (an Eclipse account and its publisher agreement).
- The extension's version follows the framework's (0.8.0), so its LSP client matches the compiler; `vsce publish` and `ovsx publish` in the release, after the compiler's tag; the `.vsix` files leave the repository.
- Its README: install `reasonr` (the release's archives or `go install`), then the extension; the `reasonr.server.path` setting when `reasonr` is not on `PATH`.

### 2.5 Release 0.8.0

- The first minor release since 0.7.0: everything of plans 0057–0063 in it, the module paths' change its breaking change (every repository's `Breaks-API:` names it).
- After it, the rule of the last number holds again: 0.8.1, 0.8.2 …
- `reasonr-release`'s verification on a clean machine with `reasonr new` at the new paths, and a 0.7.11 project moved by `reasonr fix --move-owner`.

## 3. Stages

| Stage | Content | Done when |
|---|---|---|
| **O1. The domain and mail** | `reasonr.dev`, DNS, the forwarding, the addresses | A mail to `hello@reasonr.dev` arrives |
| **O2. The organization** | The organization, the App, the secrets, the transfers, the runner group | Every repository under `reasonr-lang`; the old addresses redirect |
| **O3. The rewrite** | `move-owner`, `reasonr fix --move-owner`, the npm organization `reasonr` | Every repository's checks pass at the new paths, before the release |
| **O4. The extension** | The publisher, the namespace, the release's steps | The extension installs from both registries and starts `reasonr lsp` |
| **O5. Release 0.8.0** | The release with the new owner; the old packages deprecated; the upgrade guide | `reasonr new` at 0.8.0 passes `make tools check` on a clean machine; a 0.7.11 project moved and green |

## 4. Decisions (taken 2026-12-21)

| # | Question | Decision | Alternatives |
|---|---|---|---|
| D1 | The organization | **`reasonr-lang`** (the author, 2026-12-21) | |
| D2 | The domain | **`reasonr.dev`** (the author) | `reasonr.io`, `reasonr.org` (free on 2026-12-21; `reasonr.com` is taken) |
| D3 | The module paths | **`github.com/reasonr-lang/…`, as release 0.8.0** (the author) | A domain of their own (`reasonr.dev/engine`) |
| D4 | The repositories' names | **Kept** (`reasonr-lang/reasonr-engine`): the checkouts, the scripts and the release's manifest stay as they are | Without the prefix (`reasonr-lang/engine`): shorter paths, every directory renamed |
| D5 | The npm names | **`@reasonr/<package>` without the prefix** (`@reasonr/core`) | `@reasonr/reasonr-core` |
| D6 | The registrar and mail | **Cloudflare's registrar and Email Routing; a mailbox later** | Namecheap or Porkbun with their mail; Google Workspace |

## 5. Progress

- **O1.** Done by the author (2026-12-21): `reasonr.dev` at Cloudflare, Email Routing (MX, SPF, DKIM); the DMARC record (p=reject) and the domain's verification on GitHub done 2026-12-22.
- **O2.** Done 2026-12-22: the organization, the release's App moved to it and renamed `reasonr-release`; the 25 repositories of the manifest and `reasonr-factory` transferred (the old addresses redirect); the runners registered (plan 0061). The organization's secrets are left.
- **O3.** Partly: `reasonr-release move-owner` (1,384 files in 25 repositories, `--dry` lists them) and `reasonr fix --move-owner` built; the rewrite is applied to the branches `v0.8` last, before the release.
- **O4.** Prepared: the extension's publisher `reasonr`, its version the release's (a pin of `release.yaml`), the workflow `vscode.yml` on a release's tag (the Marketplace by trusted publishing, Open VSX by `OVSX_TOKEN`), the `.vsix` files out of the repository, its README's installation from the registries. It needs the Marketplace's publisher and its policy, the Open VSX namespace and the organization's `OVSX_TOKEN`; the Marketplace's trusted publishing is to be confirmed at the first publish.
- **O5.** Not done: the release; it needs the npm organization `reasonr` too.
