# Plan 0066. Screens across bounded contexts

| | |
|---|---|
| **Basis** | A project's console has a settings page whose tabs belong to three bounded contexts (a person's notifications, their chat channels, their API keys), and record pages that other contexts add to (an agent's page with its evaluations, its conversations, its knowledge). A context's screen cannot name another context's screen (E0704), so each tab became a separate screen. The author (2026-12-23): the interface must be as the original product's; the screens need something like micro-frontends, wrapped in an ACL, because a foreign screen belongs to another model |
| **Status** | Done (2026-12-23): the author's decisions (§6), implemented as §7 says |
| **Repositories** | `reasonr-compiler` (the language, its checks, the schema, the screen descriptions, the UI types), `reasonr-engine` (screen data of embedded screens), `reasonr-web` and `reasonr-mobile` (the frame of a section, embedded screens, the drivers), `reasonr-docs` |

---

## 1. What there is

- A screen belongs to one bounded context and sees only that context's names. Another context's model is visible only in the context's ACL, and the ACL holds queries, actors and event handlers (§6 of the cheat sheet), no screens.
- An app sees every context: its `Menu` lists screens of any of them, and its `default(...)` pickers name any context's queries.
- `Tabs`, `Link`, `onOpen:`, `onDone:` name screens of the screen's own context. A `Tabs` item, like a menu item, is a link: each tab is a screen of its own that repeats the `Tabs` line, and the runtime marks the current one. Nothing renders one screen inside another; the node kind `screen` is a navigation item.
- Access is the model's: a node whose method the caller may not call is hidden. A screen of a context whose actor the app does not include is not in the app.

## 2. The cases

| # | Case | Example | Today |
|---|---|---|---|
| 1 | A page of tabs that several contexts own, with no parameters | Settings: Profile (Organization), Notifications (Notifications), Channels (Channels), API keys (Organization) | Three separate screens in the menu |
| 2 | A record page that other contexts add tabs to | An agent's page: Overview and Versions (Agents), Evaluations (Evals), Conversations (Conversations), Knowledge (Knowledge) | Each context's part is a separate screen, reached from the menu |
| 3 | A link from a row, a card or a field to another context's screen | An agent's knowledge bases open the base's page; a run opens its agent | Not possible; the person goes through the menu |
| 4 | Another context's screen, or a part of it, shown inside a page | An agent's page shows its latest runs; a dataset's page shows the evaluation runs on it | Not possible |
| 5 | Another context's form opened from a page | "New knowledge base" on the agent's page, the new base then picked | Not possible: a context's screen may not bind another context's command |
| 6 | The app's menu | Any context's screen | Works |
| 7 | A picker of another context's records | An agent's bases picked by name | Works: the context's own id type, its ACL query, the app's `default` |
| 8 | A tour or a hint across contexts | A first-visit tour that ends on Settings → Channels | A tour step names a screen of the app: works once the screens are in the app |
| 9 | Contexts in separate processes (plan 0050) | The agent's page in one process, its evaluations in another | Each screen's data comes from the process that serves its context; a page of several contexts needs each part's data from its own |

Cases 1 and 2 are a page made of several contexts' screens, which nobody owns alone (1), or which one context owns and others extend (2). Cases 3–5 are a context depending on another context's screen, as it depends on its queries today.

## 3. Design

Two mechanisms, one for each kind of case.

### 3.1 A foreign screen through the ACL (cases 3, 4, 5)

The consuming context imports another context's screen in its ACL, as it imports a query: under a local name, with parameters in its own types, translated at the boundary.

```rr
# contexts/Agents/acl/knowledge.acl.rr
acl Knowledge
  ## A knowledge base's page
  screen BasePage(baseId Base.Id) = Knowledge.BasePage(baseId: Knowledge.KnowledgeBase.Id(baseId))

  ## A new base, for the agent to use
  screen NewBase = Knowledge.NewBase
```

The context's screens then use the local name like one of their own:

```rr
screen AgentPage(agentId Agent.Id)
  Card(Agent.Card)
    bases(Items)
      Link(BasePage)                    # case 3: the row's baseId by name
  Embed(Conversations.RecentRuns)       # case 4, imported in acl Conversations
  Toolbar
    Link(NewBase, label: "New knowledge base")   # case 5: the foreign form as a screen
```

- **Translation**: the right-hand side is the foreign screen with its parameters as expressions over the local ones. They may only be identifier translations (`Knowledge.KnowledgeBase.Id(baseId)`), constructors and enumerations by value names, as in an ACL query. A foreign screen's parameter that is not given is an error, like a query's argument.
- **Use**: `Link`, `onOpen:`, `onDone:`, a `Tabs` item, a `Menu` item, and the new `Embed`. Arguments come from the scope by name, as a link's do (§22.4): a row's `baseId` fills `BasePage`'s `baseId`.
- **Embed** is a new standard primitive, `primitive Embed binds(screen)`: it renders the screen's nodes in place, with its own data request (`GET /app/{app}/{screen}?…` of the embedded screen), its own live updates and its own places. An embedded screen shows no title of its own; its toolbar stays its own. A screen embedding itself, directly or through others, is an error.
- **Access stays the foreign context's**: the foreign screen's nodes are hidden when its actor is not the caller, as on its own page. An app that shows the consuming screen must include the foreign context's actor, or the embed and the links to it are unreachable (an error, not a hidden node, because it is known at compile time).
- **Dependency**: a foreign screen's parameters become part of its context's interface, like a public query's. Renaming one breaks the importing ACLs at compile time, which is where the translation is fixed.
- **Visibility**: only a screen marked `@exported` may be imported; importing another is an error. A context's screens stay its own unless it offers them, as a context's private queries do; an exported screen's parameters are the part of its interface that importers depend on.

### 3.2 Sections: pages other contexts add to (cases 1, 2)

A section is a named page frame, such as a title and tabs. Screens declare that they belong to it. The section does not list its members, and its members do not import each other. This is the registry of a micro-frontend shell, checked by the compiler.

A section with no parameters is shared by the project, declared in `src/sections/` like a shared primitive, and names no context type (case 1):

```rr
# src/sections/settings.rr
## Your configuration: your profile, your notifications, your channels, your keys
@title("Settings")
section Settings

# contexts/Notifications/screens/settings.rr
@title("Notifications") @icon(bell)
screen NotificationSettings in Settings(order: 60)
  Form(Preferences.Set)
```

A section with parameters belongs to the context whose record it shows. Another context adds a screen to it through its ACL, with the parameters translated (case 2):

```rr
# contexts/Agents/screens/agent.rr
@title("{name}")
section AgentPage(agentId Agent.Id) reads Agent.Card

@title("Overview")
screen AgentOverview(agentId Agent.Id) in AgentPage(order: 10)
  Card(Agent.Card)

# contexts/Evals/acl/agents.acl.rr
acl Agents
  section AgentPage(agentId Agent.Id) = Agents.AgentPage(agentId: Agents.Agent.Id(agentId))

# contexts/Evals/screens/agent.rr
@title("Evaluations")
screen AgentEvals(agentId Agent.Id) in AgentPage(order: 40)
  Table(Suite.ForAgent)
```

- **The frame is a primitive**: a section is an instance of a primitive that its members are put into. The primitive declares that it takes a section, as `Embed` takes a screen; the section names it with its parameters:

  ```rr
  # src/primitives/sections.rr
  ## The members as a list beside the current one
  primitive SideNav(collapsible bool = false) binds(section)

  # src/sections/settings.rr
  @title("Settings")
  section Settings = SideNav(collapsible: true)
  ```

  The primitive gets the section's title (`reads` gives a parameterized section the query its title reads), its members in their order (label, icon, link, the current one) and the current member's nodes to render inside itself. A section with no `= …` is std `SectionTabs`: tabs above the member, as the original product's settings. How the frame looks in a given situation — many members, a narrow window, a phone — is the primitive's own: its parameters and its catalog's code, as for any primitive. A project adds frames as it adds primitives, in `src/primitives`, and each catalog implements them (on a phone, as a list of members, then the member).
- **Members the caller sees**: a member whose screen the caller cannot enter (its context's actor is not the caller, its every node is hidden by access) is not among the tabs. A section with no member the caller sees is not in the menu.
- **The app**: `Menu` lists a section like a screen. It opens its first member the caller sees. A member's screen stays a screen of its own: its address, its places and its tests are unchanged, so moving a screen into a section changes no test.
- **Parameters**: a member has exactly the section's parameters, by name and type, after the ACL's translation (an error otherwise). A shared section has none.
- **Order, label and icon**: the member's `order:`, its `@title` and its `@icon`. Two members with the same order are an error, so that the order does not depend on which file the compiler reads first.

### 3.3 Why both

| | A foreign screen through the ACL | A section |
|---|---|---|
| Who depends on whom | The consumer on the provider, explicitly | Each member on the section only; the section on nobody |
| Good for | Links, embeds, forms across contexts: one place uses one foreign screen | Pages that several contexts add to: settings, a record's tabs |
| A new context adds a tab | Edits the page's context | Declares its screen `in` the section; nothing else changes |
| Checked | Parameters, types, access, cycles | Parameters, order, access, an empty section |

With the ACL alone, a settings page would be a screen in one context that imports every other context's settings screens, and every member's screen would repeat that list, one copy per context. With sections alone, there would be no link or embed from one context's page to another's.

## 4. Changes

| Where | What |
|---|---|
| Language | `screen Local(params) = Context.Screen(args)` in an `acl`; `section Name(params) [reads T.Query]` in `src/sections/` or a context; `screen X(...) in Section(order: n)`; an ACL's `section Local(params) = Context.Section(args)`; `@icon` and `@exported` on a screen; `section Name = Primitive(args)` and `binds(section)` on a primitive; std `Embed` and `SectionTabs`. Formatter, the language server (go to definition across the ACL), the explanations |
| Checks | A foreign screen's translation (each parameter given, translation only), an import of a screen not `@exported`, an imported screen the app cannot show (the foreign actor missing), an embed cycle, a member's parameters against its section's, a section's primitive that does not bind a section, a repeated order, an unknown section, a section in no app's menu (warning). New codes follow E0720 and E1426 |
| Schema and descriptions | `UIScreen.Section` and `Order`; `UISection` in the manifest (title, members by order, parameters); an embed node naming its screen; the screen description of a member carries its frame's members so the runtime draws the tabs without another request |
| Engine | Unchanged for links and sections. An embed is the embedded screen's own data request; its live updates are its own subscription. Contexts in separate processes (plan 0050): an embedded screen's data request goes to the process that serves its context, as its own page's does |
| Web and mobile runtimes | `Embed` (a nested `ScreenPage` with its own data), the frame of a section (the section's primitive around the member), links to imported screens (an imported screen is an ordinary screen of the app by its own name) |
| UI types | `EmbedProps`, the props of a section's primitive (`SectionTabsProps`: the title, the members: label, icon, the link, current; the current member's nodes) |
| Drivers | Places of an embedded screen are candidates on the host screen too (a step may reach the place on either). `--navigate` reaches a section's member through the menu and the section's tabs. Coverage counts a place by its own screen, whichever page it was reached on |
| Docs | The cheat sheet §6 and §7, the RFC §22–23, the docs' pages on contexts and screens, an example in `examples/` with a section and an imported screen |
| Tests | `sema/testdata` for each check; uiview golden files for a member's description and the manifest's sections; web: the frame, an embed's own data and its errors, a hidden member; the driver: a place reached inside an embed; mobile: the frame as a list |

## 5. Not in this plan

- Embedding a screen of another app (another set of actors) or of another project: a screen's place is within one app.
- A foreign screen of a context in another module (another project's model): its description would come from that project's engine. The same syntax would fit; the build would need that context's UI schema.
- Sharing layout fragments between screens: patterns already do that within a module (plan 0060).

## 6. The author's decisions (2026-12-23)

1. Both mechanisms: sections for the settings page and a record's tabs, the ACL import for links, embeds and forms.
2. `Embed` is in this plan, with its own data, live updates and places.
3. Only screens marked `@exported` may be imported (§3.1).
4. A shared section lives in `src/sections/`.
5. A section is a primitive its members are put into: the section names it (`section Settings = SideNav(...)`), and how it looks in a situation is the primitive's own (§3.2).

## 7. As built

- The language as §3 and §6 say: `screen Local(params) = Context.Screen(args)` and `section Local(params) = Context.Section(args)` in an ACL, `@exported`, `section Name(params) [reads T.Query] [= Primitive(args)]` in `src/sections/` or a context, `screen X(...) in Section(order: n)`, `@icon`, `binds(section)`; E0721 and E0722 with their explanations; the formatter.
- The embedding primitive is **`EmbedScreen`**, not `Embed`: a project's app may be called Embed (a widget's often is), and a catalog name may not be redeclared.
- The compiler puts a member's lines into its section's frame: the member's first node is the frame primitive, its binding the query the title reads, with the links to every member (`UINode.Section`, `frame`), not a place and keyed `Frame`, so moving a screen into a section changes none of its place names.
- The engine says which members the caller sees (a frame's state `members`, a section's menu item hidden when none), translates an id 1:1 when a member of another context passes its own id of the record to the frame's query, and frames a member whose title's record it cannot read.
- The runtimes: the core draws the frame (`SectionFrame`: the title with the record's fields, the members the user sees) and `EmbedScreen` (its own description and data, read again with the screen around it); std-ui and std-mobile have `SectionTabs`; a screen framed by its section leaves its title to the frame.
- Not done: an embedded screen's own live subscription (it reads again when the screen around it does); go to definition through an ACL goes to the imported screen itself.
