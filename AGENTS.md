# AGENTS.md

Guidance for anyone, human or agent, working on **gh-tui**, a GitHub client
for the terminal built on the Charm stack. Read this before you change code.

## Goals

In priority order:

1. **Readable and maintainable.** Code is read far more often than it is written.
2. **Reliable.** Services are tested and failures degrade gracefully.
3. **Snappy.** Data loads lazily, the app caches smartly, updates are
   optimistic, and View/Update are benchmarked.
4. **Configurable.** Users can change keybindings, colors and behavior.
5. **Pleasant.** The widgets are well styled and fun to use.

## Stack

Use the v2 Charm libraries and their `charm.land` import paths:

| Purpose    | Module                                                       |
| ---------- | ------------------------------------------------------------ |
| Runtime    | `charm.land/bubbletea/v2`                                    |
| Components | `charm.land/bubbles/v2`                                      |
| Styling    | `charm.land/lipgloss/v2`                                     |
| Forms      | `charm.land/huh/v2` (when needed)                            |
| TUI tests  | `github.com/charmbracelet/x/exp/teatest/v2`                  |
| GitHub     | `github.com/cli/go-gh/v2` (host and token discovery only)    |

Before you use a library API, check the current docs (Context7, pkg.go.dev,
or the upstream UPGRADE guides). Several APIs changed in v2: `View()` returns
`tea.View`, keys arrive as `tea.KeyPressMsg`, `AdaptiveColor` was replaced by
`lipgloss.LightDark` together with `tea.BackgroundColorMsg`, and
`DefaultStyles(isDark)` is now a function.

## Layout

```
cmd/gh-tui/           main: parse flags, load config, wire services into the tui
internal/
  core/               domain value types (Repo, PullRequest, Issue, …) and errors; no I/O
  config/             loading, defaults, validation, and the keymap and theme schema
  github/             one transport client (REST, GraphQL, pagination, rate limits,
                      errors) plus domain methods in files by concept (pulls.go, …)
  cache/              in-memory LRU, optional disk layer, TTL and ETag metadata
  watch/              sync engine: polling, conditional requests, change events
  revalidate/         re-checks cached entries in the background within a budget
  browser/            opens pages in the user's browser, detached from the terminal
  buildinfo/          what the binary was built from, such as its version
  imgcaps/            whether the terminal shows images: the startup check's rules
  keyname/            key names as the config writes them, and presses of them
  cmdhist/            the command line's history, kept on disk between sessions
  images/             fetching, decoding and caching remote images
  obs/                log/slog setup, trace and request ids, counters and summaries
  logfile/            the log file, rotated by size, shared by several processes
  service/<domain>/   business logic per domain (pulls, issues, repos, notifications…)
  tui/                root model: the dashboard and repo screens and their
                      panes, the owner (user or organization) modal, the search
                      modal, the header, help, toasts, modals, and routing
                      between them
  tui/ui/             what sections share: the Section interface, theme, keys, app messages
  tui/<section>/      one package per section, adapting a service to bubbles
pkg/bubbles/<name>/   reusable Elm-style components with no knowledge of gh-tui
pkg/{markdown,mermaid,syntax,termimg,termtext}/   standalone rendering helpers
third_party/<name>/   vendored upstream code that needed changes (see Vendoring)
```

Where things live:

- Defaults are in `internal/config/default.yaml` (embedded); the schema,
  validation and key contexts are in `internal/config/*.go`, with the context
  names in `contexts.go`.
- Golden files are in `testdata/` next to the test (`internal/tui/testdata`,
  `pkg/bubbles/<name>/testdata`).
- Each service is `internal/service/<domain>`; its section is
  `internal/tui/<section>`.
- Commands: `go list ./...` lists packages, `make help` the targets, and
  `scripts/tui` drives the TUI by hand (see Testing).

Rules:

- **Dependencies point inward.** `tui` depends on interfaces for behavior. It
  may use the plain value types in `core`, which are the shared vocabulary,
  but it never imports `github`, `cache` or `watch` implementations. Only
  `cmd/` knows about concrete types and wires them together. A section may
  import its service package for query types such as `pulls.ListQuery`,
  while still declaring the small interface it calls.
- **`pkg/bubbles` imports nothing from `internal/`.** A bubble must be usable
  in another program without changes.
- **Consumers define interfaces**, and keep them small. They live next to the
  code that uses them. Producers return concrete types.
- **Services expose reads the same way:** `CachedList(q ListQuery)` and
  `List(ctx, q)`, `CachedGet(…)` and `Get(ctx, …)`, and for paged sub-lists
  such as comments `CachedComments(q CommentsQuery)` and `Comments(ctx, q)`.
  Query structs carry `Cursor` (the previous page's `Next`) and `PageSize`
  (0 for the default), and both are part of the cache key. `Cached…` reads
  never do I/O.
- **Name unexported helpers in `internal/github` after their domain**
  (`restIssue`, `pullComment`), since several branches add to that package
  at once. Shared shapes live in `types.go`.
- **Split packages and files by concept, not by size.** If a file needs a table
  of contents, split it up. Typical bubble files are `model.go`, `update.go`,
  `view.go`, `keys.go`, `styles.go` and `options.go`.

### The search modal

Search is an overlay modal, opened with `S` from anywhere. From inside
another modal, `S` opens the search over it, and esc returns; on the
search itself it only refocuses the query. The query takes no keys until
`/` starts typing, and the find of the results and preview has no key
there. A query runs only on
submit (enter), never while typing. The frame has two panes, Results and
Preview. A type strip above the results picks the kind with the digits 1
to 7: repositories, issues, pull requests, code, users and organizations,
commits and topics. Repositories, issues and pull requests show their
counts at the right of Results; user rows are a glyph and the login only.
`J` and `K` scroll the pane that has not the focus: the preview from the
results, the results from the preview. The zoomed split
panes of the pull request and issue modals work alike: `J` and `K` scroll
the preview from the list, and move the list from the preview. From the
search, `.` and `@` close the modal first, then show the repository or the
owner. From the pull request and issue modals, `@` opens the author's page
over the modal; back returns to it.

Enter acts on the result by kind: a commit opens the commit view, a user or
an organization opens the owner, and a topic runs a `topic:<name>`
repositories search. The search's own key contexts are `search_modal`,
`search_query`, `search_results` and `search_preview`; `search_prompt` is
the line that takes a search typed over the text of a pager or a log.

## Bubbles (`pkg/bubbles`)

Each bubble is a self-contained Elm component: model, `Init`, `Update`, and `View`.

- **Build with options.** Construct with `New(opts ...Option)` using `WithX`
  options, the same way `bubbles/table` does. After construction, use
  `SetX`/`X()` accessors. Don't export mutable fields.
- **Producers are injected.** Any data a bubble needs arrives as a function
  type that the bubble itself declares. The bubble calls the function inside a
  `tea.Cmd`, so its Update never blocks:

  ```go
  // Fetch returns the page after cursor. An empty next cursor means the end.
  type Fetch func(ctx context.Context, cursor string) (items []Item, next string, err error)

  func New(fetch Fetch, opts ...Option) Model
  ```

  The tui adapts service calls to these signatures. Bubbles never see services.
- **Customization follows Charm conventions.** Expose `KeyMap` and
  `NewKeyMap(look keymap.Lookup)`, `Styles` and `DefaultStyles(isDark bool)`,
  `SetKeyMap`, `SetStyles` and `SetSize(width, height)`. Implement
  `help.KeyMap` (`ShortHelp`/`FullHelp`). A bubble holds no keys of its
  own: tag each binding with `keymap:"action"` and `help:"…"`, and
  `NewKeyMap` fills the map with `keymap.Fill` from the keys the config
  gives; a bubble made without a key map has every binding disabled. A
  bubble's tests fill it from a literal table of keys, with `keytest.Table`.
- **Adding a key** takes two lines: the action under the context of the
  pane in `internal/config/default.yaml`, and a field tagged `keymap:"action"`
  and `help:"…"` in the key map. `TestNoKeysInGo` fails on a key name
  written in Go (only `ctrl+c`, which always quits, is listed), and
  `TestEveryActionRead` on an action that nothing reads or that the config
  lacks. The help finds a binding by its config path too, such as
  `keys.pulls.merge`: `keymap.Fill` and `ui.In(...).Binding` record the
  action of each binding they make, and a binding made from others
  records theirs with `keymap.Derive`. A new context needs an entry in
  `internal/config/contexts.go` and a state in `keyContexts` that reaches
  it. The editing keys of the text input and area stay with their
  library.
- **Full help lists every binding.** `KeyMap.FullHelp()` returns every
  binding exactly once. State shows through `Enabled()`, never by leaving a
  binding out, and `Model.FullHelp()` returns the same set with the model's
  state applied, so the help can tell a disabled key from a missing one.
  Check each key map with `keytest.Complete` and `keytest.NoConflicts`,
  and `keytest.Tagged` and `keytest.HelpTags` for its `keymap` and `help` tags.
  In the tui, sections and modals list their keys as `ui.Keyed` layers in
  the order they match keys, a composite joining its children's, and the
  help reads them from there.
- **Components render strings.** A bubble's `View()` returns a string that
  fits its size exactly; only the root returns a `tea.View`.
- **Interactive bubbles start blurred**, and the parent focuses the one in
  use. A resize that reveals rows not yet loaded fetches them on the next
  `Update`.
- **Copy slices you keep or change.** Models are values, so copies share
  their slices.
- **Messages are scoped.** Each instance gets an ID, and its messages carry
  that ID, so two instances of the same bubble never react to each other's
  messages.
- **Reuse before you build.** Start from `bubbles` (list, table, viewport,
  textinput, textarea, spinner, help, paginator), then from other Charm
  projects such as `glamour` for markdown and `huh`. Wrapping or composing
  an existing bubble is better than writing a new one.

### Pane navigation and zoom

Every host of panes (the dashboard and repository screens, and the owner,
issue, pull request, release, Actions and History modals) follows one rule:

- Digits always switch pane, zoomed or not.
- Tab and Shift+Tab cycle panes only while nothing is zoomed. Zoomed, they
  flip between the list and the preview of the focused pane when the layout
  is a split, and do nothing when it has no preview (a pane without one, or a
  narrow or zoomed-narrow layout).
- Backspace drops a user zoom first.
- `z` zooms a pane and `Z` maximizes the modal. Nothing zooms below the pane.
- In a split a preview is just a preview: J/K scroll it from the list, j/k
  scroll it with preview focus, and Tab switches focus. There is no `v` key.
- The narrow and zoomed-narrow layouts show no preview, by design, so Tab has
  nothing to switch to there. A wide zoomed pane keeps its split.

The state lives in `pkg/bubbles/panes` as the key-agnostic `Controller`. A new
host uses it, and never mutates `Nav` or `Zoom` directly. Help and hints list
only keys that work: gate the zoom key by `CanZoom`, the pane steps by `CanStep`, and
disable the digit of the focused pane, as the pull request modal does.

### Vendoring

If an upstream component can't be customized through its public API, vendor
it into `third_party/<name>/`. Keep its LICENSE and add a `README.md` with the
upstream module, the commit, and a short list of local changes. Keep the
changes minimal so that pulling in new upstream versions stays easy.

## Data

- **Lazy by default.** Fetch only what is on screen and prefetch the next page
  when the user nears the end. A detail never embeds an unbounded list such
  as comments; those are paged reads of their own.
- **Fetch in fixed chunks, render a window.** Services fetch pages of a fixed
  size per resource (their default, or the user's config), never sized to the
  terminal, so cache keys and cursors survive a resize. A bubble keeps the
  chunks around its viewport, renders only the visible rows, and prefetches
  the next chunk near the end. Resizing only moves the window.
- **Choose the right API for each call.** Use GraphQL when you need nested or
  batched data in one round trip, such as a PR with its reviews, checks and
  labels. Use REST where it is simpler or cheaper, for example conditional
  requests with `ETag`/`If-None-Match` (a 304 doesn't count against the rate
  limit), notifications (`Last-Modified`, `X-Poll-Interval`), and endpoints
  that have no GraphQL equivalent.
- **Respect rate limits.** Read the rate-limit headers or the GraphQL
  `rateLimit` field, then back off and surface the limit to the user.
- **Cancel with context.** Every call takes a `context.Context`. Navigating
  away cancels the work in flight.

### Cache

- The in-memory LRU sits in front of every read. The disk layer
  (`cache/disk`) is optional and makes cold starts faster; a service reads
  memory, then disk, then the network, and writes what it fetches through.
  `Cached…` reads stay in memory.
- Put on disk what a hash names, since it never needs revalidating: git
  blobs by their SHA, and listings by the commit their ref resolved to. Keep
  a ref's resolved SHA and validators on disk too, so a new session
  revalidates it with a free 304. Fall back to the disk copy only when
  GitHub can't be reached, never on a 401, 403 or 404.
- Keep lists, details and comment pages on a `cache.Shelf`, in a directory
  per account (`<host>/entry/<account>`, a hash of host and the login gh
  is logged in as, or of host and token when the token comes from the
  environment and no start has learned its login yet), so no account
  reads another's. A read that misses memory warms it from the
  shelf in its `tea.Cmd`. A kept list page, dashboard value or page of
  branches comes back at once with `Stale` set, to every reader until
  any write replaces it: the revalidator, a poll, a read with `Again` set,
  or a change's stored response. So views that read it at once all show it
  at once. A read that follows a value that came back `Stale` must set
  `Again` on its query, or it is served the kept value again; feeds do
  (`feed.ErrStale`), and their reads again share one request. A kept
  detail counts as cached, so the list's update time still vouches for it.
  A kept entry fetched or revalidated within the TTL is fresh, like one
  this session fetched.
- Keep only what GitHub sent. Optimistic changes stay in memory until
  GitHub confirms them, and what is kept after a change has no validators.
  An outage serves the kept entry with `Offline` set, and a rate limit
  with `Limited` set, until any answer, a 304 too; a refusal drops it
  (`service/fallback`). A read served for a rate limit also tells
  `core.ServedLimited`, so that reads ahead, which watch with
  `core.WatchLimit`, stop as they do on the limit's error. Views read
  what they were served so again on a `ui.OnlineMsg`, once GitHub
  answers or the last rate limit lifts; feeds do it through
  `feed.ErrKept`. Bump a shelf's schema when its value type changes
  shape.
- Use stale-while-revalidate: serve cached data at once, refresh it in the
  background, and emit an update message if the data changed.
- Store the `ETag`/`Last-Modified` for each entry so that revalidation costs
  almost nothing. GraphQL has no validators, so GraphQL reads refetch stale
  entries in full; prefer REST when a free 304 matters more than one round
  trip.
- Key entries by the query plus its variables. A mutation invalidates only the
  keys it affects.

### Sync engine

- Owns polling for the views that are currently subscribed. Honor
  `X-Poll-Interval` and slow down when the app is idle or unfocused.
- Publishes typed change events. The tui turns these into `tea.Msg` through
  one long-lived `tea.Cmd` subscription.
- Deduplicates and coalesces events so a burst of changes produces one
  re-render.

### Revalidation

- `internal/revalidate` re-checks kept entries in the background, one
  conditional request each, so a load finds them fresh. It knows nothing of
  GitHub: each service lists what it can check (`Kept()`, built with
  `service/recheck` over `cache.Shelf.Kept` and `Recheck`) and says what a
  check found. Only entries with validators are listed; content named by a
  SHA never changes, and GraphQL entries are left to the probes (`Poll`,
  whose ETags are kept too) and the update times (`service/seen`). A
  pull list page carries the probe's ETag, so it is listed and confirmed
  with the probe; one the probe can't confirm is left to the views, so
  the background spends no GraphQL quota on it.
- A 304 marks the entry fetched now, in memory and on disk, without a
  re-render. A 200 stores the new value and returns a sync key, which the
  revalidator publishes through the sync engine (`watch.Engine.Publish`),
  once per key per batch, so the views read the cache again.
- It keeps to a budget of requests per minute (a 304 is free against the
  primary rate limit, not the secondary ones), checks the selected
  repository first and then what was used most recently, pauses while
  offline or rate limited, and slows down while unfocused. Its `Pass`
  reports carry the counts to log.

### Optimistic updates

User actions such as merging, closing, labeling, starring or marking as read
follow the same four steps:

1. Apply the change to local state and the cache right away.
2. Send the mutation.
3. When it succeeds, reconcile with the server's response.
4. When it fails, roll back to the previous snapshot and show a non-blocking
   error toast.

Keep the snapshot and rollback logic in the service layer so the tui only
reacts to messages. Concretely:

- A service mutation method changes the cache at once (`cache.Mutate` or
  `cache.MutateTag`, which returns rollbacks) and returns an
  `*optimistic.Op`. It does no I/O.
- The tui calls it in `Update`, re-renders from the cache, and runs `Op.Do`
  in a `tea.Cmd`. `Do` sends the mutation and rolls the cache back if it
  fails; on success the send function stores the server's response.
- Prefer mutation endpoints that return the updated resource, so there is
  something to reconcile with. When an endpoint returns nothing, reconcile
  by applying the change again, or by marking the affected entries stale.

## Logging

- Logs are JSON Lines through `log/slog`, written to `log.file` (default
  `$XDG_STATE_HOME/gh-tui/gh-tui.log`, else `~/.local/state/gh-tui/gh-tui.log`,
  on macOS too; `%LocalAppData%` on Windows), mode 0600, rotated at
  `log.max_size` keeping `log.keep` files. Nothing goes to stdout or stderr
  while the app runs. `GH_TUI_LOG=debug`, `--debug` or gh's `GH_DEBUG` raise
  the level for one run.
- Every record has a `session_id`. The `start` record says what the binary
  was built from, how it is set up and the terminal, and the `session`
  record, once the host is picked, who the session is; every record after
  it carries `host` and `account`. The `config` record that follows says
  whether the file's settings for the host and a profile apply, and which
  settings the session's config changes from the defaults. The `server`
  record, at GitHub's first answer, says what it told of the server, and
  the `terminal` record the terminal's size, color profile and version.
  Start a trace where a user action or a background job starts
  (`obs.WithTrace` or `obs.Begin`, which also logs the
  end and the error) and pass its context down; records logged with it carry
  `trace_id` and `trace`. Each HTTP attempt gets a `request_id`, and
  GitHub's `X-GitHub-Request-Id` as `gh_request_id`. `span` names the layer.
- Log with the context: `slog.InfoContext(ctx, "msg", "span", "service.x",
  …)`. Levels: debug for per-item detail (cache lookups, checks, reads
  ahead), info for requests and decisions, warn for what degrades
  (rollbacks, rate limits, 4xx), error for failures with `err`.
- Count what a summary should report in `obs.Stats` (`obs.CountCache`,
  `obs.CountPrefetch`, …); the summary is logged every `log.summary` and on
  exit.
- Never log tokens, headers, request or response bodies, comment text or
  file contents. Keep logging out of `View` and per-frame `Update`, and
  guard the arguments of hot debug records with `obs.Enabled`.
  `pkg/bubbles` doesn't log.
- Log paths with the home directory as `~` (`ui.ShortPath`, `obs.ShortHome`
  in text). Log keys through `obs.LogKey`, and keep what the user typed
  after a key's `?`; a request's `query` names such values by their length.
  A log may still name private repositories (`repo`, `here`, `goto`) at
  info, and cursors at debug: ask a user to look for those before they
  share one.
- A background loop's requests that went well log at debug, since the
  loop's own record (`sync poll`, `revalidate pass`) sums them up.
  `:set log.level` changes the level for the session.

## Performance

- `View` is pure and cheap. Build lipgloss styles once, when the styles
  change, not on every render. Cache rendered fragments that are expensive to
  produce, such as markdown or long lists, and invalidate them by width or
  content.
- `Update` never blocks. All I/O runs in a `tea.Cmd`.
- Render only the visible rows.
- Every bubble and the root model have `BenchmarkView` and `BenchmarkUpdate`,
  written with `b.Loop()` and `b.ReportAllocs()`. Record the before and after
  numbers (`benchstat`) in a PR when you optimize.

## Testing

- **Bubbles** are tested with plain function producers, so they need no
  services and no mocks. Use table-driven tests for Update, golden files for
  View, and include benchmarks.
- **Tests that drive the program** (keys in, output and final model out) use
  `teatest`. Refresh golden files with `go test ./<pkg> -update`. Tests in
  `internal/tui` run in parallel, which is safe for `-update` since each test
  writes its own golden files. A test stays serial, and says why in a
  comment, if it uses `t.Setenv`, replaces the global slog default, starts the
  process-wide `config.WatchReads` watcher, or writes a package-level test
  variable.
- **Services** are tested with small hand-written fakes of the interfaces they
  consume. For the API clients, use `httptest.Server` with recorded fixtures.
  Cover error paths, pagination, cache hits and misses, and rollback.
- **Time-dependent code**, such as the sync engine, is tested with
  `testing/synctest`, so it uses a fake clock and no real sleeps.
- Before a commit, run `go test -race` on the packages you changed, plus
  their direct dependents if you changed an exported API. See Tooling.

## Configuration

- The config file is `$GH_TUI_CONFIG`, or `gh-tui/config.yaml` in
  `os.UserConfigDir()` (`$XDG_CONFIG_HOME` on Linux). It is validated on load
  and every field has a sensible default.
- The default of every setting is in `internal/config/default.yaml`,
  embedded and commented, and only there. The user's file merges over it:
  mappings key by key, while lists and scalars replace, and an empty value
  is refused, except null on a prefetch knob that inherits, which hands it
  back to the layer above. A new setting goes into default.yaml
  (`TestDefaultsComplete`).
  A constant in Go that looks like a default must either move there or be
  listed as a true constant in `internal/config/testdata/constants.allow`
  (`TestNoDefaultsInGo`).
- A setting that is read once, at startup, is tagged `when:"startup"` with
  a `why:` that `:set` shows when it refuses it. Every other setting must
  be read where the settings are applied when `:set` changes them: the
  `configure` functions of the sections, the function given to
  `tui.WithSettings`, and what reads the session's config in `cmd/gh-tui`
  (`TestLiveSettingsAreRead`). A setting that may only be set at the top
  level of the file, not per host or profile, is tagged `scope:"global"`.
  `:set key&` drops what the session set of a key, back to what gh-tui
  started with.
- A setting that is renamed gets a line in `renames`
  (`internal/config/renamed.go`): for one release the old name is read as
  the new one, with a warning at startup and a line in the log for each;
  then its `move` goes, and the old name is refused with an error that
  names the new one.
- The file's `hosts.<host>` and `profiles.<name>` (for the `accounts`,
  `login@host`, it lists) hold settings that go over its top level for a
  session on that host, or as that account: `config.Load` reads the
  layers, and `File.Resolve(host, login)` lays those that apply over each
  other, once the host and the token's account are known. Load validates
  every combination that can apply. A field tagged `scope:"global"` is set
  only at the top level; the log opens on the top level, before the host
  is known. The profile is picked once, at startup, by the login of the
  token's account: the one gh stores the token for, or, for a token from
  the environment (`GH_TOKEN`, `GITHUB_TOKEN`, `GH_ENTERPRISE_TOKEN`),
  the one GitHub named at an earlier start. A background `GET /user` asks
  for it, and the answer is kept by a hash of host and token below the
  host's disk cache (`cmd/gh-tui/login.go`). Startup never waits for it:
  the first start with a token applies no profile, and the login applies
  from the next start, with a warning when that changes the profile. A
  token GitHub refuses to name, such as an Actions token, is asked about
  again a day later.
- `:config` shows the session's config in the pager, each value that isn't
  the default with where it came from (the file and its line, with the
  `hosts` or `profiles` entry it is under, the startup flags, or `:set`),
  and `:config defaults` shows default.yaml. Neither writes anything. The
  lines are found only when `:config` opens, from the layers that
  `File.Resolve` keeps in its `Source`.
- Keybindings map action names to keys, by context (`keys.pulls.merge`),
  and are applied through each bubble's `SetKeyMap`. The focused pane or
  modal is the context, and contexts nest in three layers: `global` works
  everywhere; a screen or modal (`repo`, `actions`) works in each of its
  panes; and a pane (`pulls`, `actions_log`) works there only. A context
  never binds a key of an outer one, so `internal/config/keys.go`
  refuses a key that two layers of one chain share, one key on two
  actions of a context, an action outside its context (a global one in
  another context, or a typo) and `ctrl+c`, which always quits and is
  not in default.yaml. A clash is reported at the setting the user's file
  has, with its line. A content modal that replaces another
  is a screen-layer context of its own, and
  so is an overlay modal, such as the filter of the runs: the keys of what is under it don't work in it. A step that shows inside a modal
  and takes keys only now and then, such as the checks of a pull request,
  has panes of that modal instead: its keys work there, unless the step
  types or asks.
  Widgets that take every key while open (the command line, a prompt) are
  contexts outside the chain, and typing ones: a printable key bound there
  is refused, except for the actions the context lists in `Printable`
  (`help.close`). `picker_normal`, the picker's keys before a key starts
  the search, is a separate context that does not type. An action of another context that those widgets must see the keys
  before, such as `global.dismiss`, is listed in its context's `Typed` and
  refuses printable keys too. What a
  global key does depends on what has the focus: a pane implements such an
  intent (`global.select`, `global.refresh`) and labels it in help, but
  never binds its key. Every context is listed in
  `internal/config/contexts.go` with no keys, which live in default.yaml
  (the shared bubbles hold none either, so validation and the clash rule
  cover every key); a pane builds its bindings with `ui.In(keys, "pulls")`,
  where a dotted name such as `global.select` names another context's
  action, and lists them in help as one layer of its context. An
  unknown context or action is rejected so typos don't pass silently, and
  so are key names no press has (`internal/keyname`). `[]` unbinds an
  action, and `ui.Binding` gives it a disabled binding with no key, so
  code that names a key in a hint must leave the hint out when the key is
  "".
  Every action of a context that isn't a capturing one is also a command of
  the `:` line, named as the action is without its context, unless its name
  is in `config.Navigation` (the moves, `select`, `back`, `dismiss`, the
  pane and tab keys and the keys that edit a form): `:merge` is
  `pulls.merge` or `pull_modal.merge`, whichever is in the focused chain,
  the innermost first. The line presses the action as its key does
  (`keymap.ActionPress`, which `keymap.Matches` takes for the key of an
  action whether the config binds it or not), so it passes the same
  gates and asks the same questions; code that handles a key therefore
  matches it with `keymap.Matches`, never `key.Matches`, except in a widget
  that takes every key. A built-in command of the table in `command.go` has
  its name first, so an action never shadows `goto`, `config`, `copy`,
  `set`, `raw`, `images`, `q`, `auth`, `references`, `switch`, `n` or `p`. An action outside the
  focused chain is refused with the places it works in, and the line
  completes the focused chain's actions before the rest.
- The only command-line flags are `--debug`, `--hostname`, `--user` and
  `--version`; gh-tui takes no arguments, and `:goto` opens a repository,
  pull request or issue, or the page of a user or organization
  (`:goto @login`). The host is `--hostname`, else the current repository's
  (`GH_REPO` or the git remotes), else `GH_HOST` or gh's default host, as
  gh picks it, and one session talks to one host. `--user` picks the login
  on that host, read from gh's stored tokens without changing gh's active
  account; the app switches account by quitting and starting itself again
  with both flags. `:switch user NAME`, `:switch host NAME` or
  `:switch USER@HOST` does it (`target.Parse`; the missing half stays the
  session's): the tui calls the function given to `tui.WithSwitcher`, which
  `cmd/gh-tui` builds from `github.Accounts.ResolveAccount`, in a command,
  toasts why an account can't be used, and otherwise asks to confirm that
  history, filters and unsaved drafts reset before it sends `RestartMsg`.
  It is refused over a modal, and completes `user`, `host` and the session's
  login and host without the network.
- Hex colors must be quoted in YAML, since an unquoted `#` starts a comment.
- Themes are named palettes that each have a light and a dark variant. They
  are resolved once after `tea.BackgroundColorMsg` and applied through
  `SetStyles`.

## Styling

- Aim for a consistent, calm palette with one accent color. Use borders
  sparingly. Keep spacing and alignment consistent across views.
- Loading uses spinners or skeletons, empty states tell the user what to do,
  and errors are inline and recoverable.
- Modals are kept by one manager, and each type has a rank in
  `modalPriorities` (`internal/tui/modal_priority.go`; a test fails for a
  type without one). A modal of a higher rank than the open one covers
  it, such as a filter or a confirm, and closing it returns to what is
  under it. One of the same rank replaces the open one, and back returns
  to it. One that ranks lower than a modal held in the trail is refused
  with a toast naming the modal to close first. The search and the
  notifications, of a negative rank, open over anything, once each, and
  are never replaced. Held modals are capped, and the oldest goes first.
  The same modal is never opened twice: opening the one on top only
  refocuses it. A modal that needs several views,
  such as a list and its detail, shows them as panes or steps inside its
  own frame. Backspace steps back one step, or returns to the modal that
  the open one replaced; esc clears what is transient on a list (its find or
  quick filter), then closes and returns to what is under it; a pager, a
  diff or a log closes at once, over its search or filter; a diff drops a
  range being picked first.
- A modal that holds unsent text, or that must not close at once, is
  guarded: the manager asks its guard when it is dismissed, covered or
  quit. The guard saves and closes, or keeps the modal open with a toast.
  `ctrl+c` saves every held modal that is a `ui.Saver` and quits; `:q`
  asks the guards first and stays open if one keeps its modal.
- Everything must stay legible in both light and dark terminals and at 80
  columns.

## Code style

- Follow [Effective Go](https://go.dev/doc/effective_go), the
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments), and the
  [Google Go Style Guide](https://google.github.io/styleguide/go/).
- Keep names short and clear, with no stutter (`pulls.Service`, not
  `pulls.PullsService`). Return early and keep the happy path unindented.
- Use modern Go: generics where they reduce duplication, `iter`, `slices`,
  `maps`, `min`/`max`, and `for range n`. Run the gopls modernize analyzers
  (`go fix ./...`) and apply what they suggest.
- Comments explain *why*, in plain language, and only when the code can't say
  it. Every exported identifier has a doc comment that starts with its name.
  Don't narrate what the code does.
- Wrap errors with context (`fmt.Errorf("list pulls: %w", err)`). Don't panic
  in library code.

### Tooling

```sh
go vet ./internal/foo/...
golangci-lint run ./internal/foo/...   # config in .golangci.yml (v2)
golangci-lint fmt --diff ./internal/foo/...   # gofmt and goimports
go test -race ./internal/foo/...
make bench                       # every benchmark in the module
```

Before you commit, run these on the packages you changed only, plus their
direct dependents if you changed an exported API. Don't run the whole
module's suite locally: CI runs `go test -race ./...`, lint, bench, schema
and cross-compilation on every PR and is the gate. gopls diagnostics must be
clean, hints too: `make gopls` checks them as CI does. To check that every
commit on a branch builds on its own:

```sh
git rebase -x 'go build ./... && go vet ./internal/foo/...' origin/main
```

Read code by function or line range, not whole files. Run `git diff --stat`
before a full diff, then diff single paths.

To check the TUI by hand, use `scripts/tui` (needs tmux): `start NAME
[COLSxROWS]` builds this worktree and runs it in a tmux server of its own,
`keys NAME [-l] KEY...` sends keys and waits for the screen to settle,
`wait NAME REGEX [SECS]` waits for text, `cap NAME` prints the screen, `stop
NAME` ends it. Navigate with `:goto`, since the CLI takes no arguments. Never
confirm a mutation against real GitHub. Check 80x24 and 120x40, and check
again after a rebase. Agent skills, such as the one for this script, live
in `.agents/skills`.

Review visual changes, and golden or snapshot churn, with screenshots rather
than pasted text screens: capture the screen with its colours
(`tmux -L NAME capture-pane -e -p`) to a file under `.tmp/`, render it to a
PNG with vhs, and open the image. The TUI skill
has the recipe.

## Git workflow

### Worktrees

The repository is a bare clone, and every branch is checked out in its own
worktree next to it:

```
gh-tui/
  .bare/            bare repository
  .git              "gitdir: ./.bare"
  main/             worktree for main (read-only by convention)
  <branch-name>/    one worktree per feature branch
```

```sh
git fetch origin
git worktree add -b feat/cache-lru cache-lru origin/main
# after merge
git worktree remove cache-lru && git branch -D feat/cache-lru
```

### Branches and PRs

- **Never commit to `main` directly.** All changes land through PRs.
- **One branch per feature or component**, for example `feat/prlist-bubble`
  or `feat/cache-lru`. Keep PRs small enough to review in one sitting.
- **PR bodies are short and meant for people.** Say what changed and anything
  a reviewer must know, in a few lines. Skip file-by-file summaries,
  boilerplate sections and long rationale.
- **Verify before you open a PR.** Run the checks under Tooling on what you
  changed. Don't wait on CI after you push: whoever merges checks it.
  Reviewers read the diff and the CI status and don't re-run the suite.
- **Merge with rebase and merge only.**
- **Use `gh` with care.** Run explicit, single-purpose commands, check the
  result of each one, and don't take destructive or bulk actions without
  asking first.
- **Use [Conventional Commits](https://www.conventionalcommits.org/)**:
  `type(scope): summary`. Add a body only when the reason for the change
  isn't obvious. Keep it short and never force one.
- **Every commit is atomic and passes on its own**, meaning it builds, passes
  lint and passes tests. The history should tell the story of the work. If
  you find something you left out of an earlier commit, fold it into that
  commit. Don't add "fix typo" commits:

  ```sh
  git commit --fixup=<sha>
  # merge-base keeps the branch on its current base
  GIT_SEQUENCE_EDITOR=: git rebase -i --autosquash $(git merge-base HEAD origin/main)
  ```
- **No AI attribution** in commit messages, trailers or PR descriptions.
