# AGENTS.md

Guidance for agents (and humans) changing this repository. Keep it current: when
a change makes a line here wrong, fix the line in the same commit.

## What this is

KiiChat is a lightweight, reading-first desktop chat client for Magpie and any
OpenAI-compatible endpoint: manage providers, fetch models, pick a model and
reasoning effort, and chat with streamed Markdown. One window, one reading
column, one binary.

The 0.2 release is a full rewrite in Go with MyGo's native UI. The old
Rust/GPUI implementation is gone; do not add Cargo files or Rust sources back.

## Stack (do not mix versions)

| Part | Version / source |
| --- | --- |
| Language | Go 1.27.5 (module `github.com/luzov/kiichat`) |
| App framework | `github.com/egoist/mygo v1.0.0-beta.11` |
| Native UI | `github.com/egoist/mygo/ui` (retained, signal-based) |
| Markdown | `github.com/egoist/mygo/ui/markdown` |
| Styling | `github.com/egoist/mygo/style` (`s.Palette` tokens) |
| CLI | `go tool mygo` (pinned by the `tool` line in `go.mod`) |
| Icons | Lucide (ISC), embedded SVGs in `internal/app/icons/` |

Rules:

- MyGo is pure Go, no cgo, no webview for this app. Do not add a web frontend.
- Bump MyGo only as a set with the CLI tool line and re-verify the window opens.
- `Cargo.lock` is gone; `go.sum` is the source of truth for Go modules.
- The app is a single window. There is no second window, tray, or menu bar.

## Layout

```
main.go                    app bootstrap, single-instance lock, window options
internal/app/app.go        state, signals, shell, title bar, page header, palette, settings sheet
internal/app/sidebar.go    grouped history rail, accordion sections, collapse state
internal/app/chat.go       reading column, turns, thinking strip, composer, model picker, streaming
internal/app/settings.go   appearance / network / chat / models sections, provider editor, catalog
internal/app/theme.go      six theme specs, palette tokens, themeFor
internal/app/icons.go      embedded Lucide assets
internal/app/icons/        the SVG set (ISC)
internal/api/api.go        request builder, three API shapes, SSE stream, /models
internal/api/proxy_*.go    system proxy (Windows registry / env elsewhere)
internal/store/store.go    durable state, config path, atomic save, key obfuscation
internal/*/*_test.go       store/api tests, headless UI tests
resources/icon.png         1024×1024 app icon (paper + ink speech bubble)
mygo.json                  app name/identifier/version for MyGo packaging
docs/                     README screenshots and icon
scripts/                  Windows UIA / capture helpers
```

## How the pieces fit

### One view, signals, sidebar and page

- `App.View` runs once. Layout is made once; only properties bound to signals
  update. Structure that changes uses `ui.Show`, `ui.For`, `ui.Dynamic`,
  `ui.DynamicOn`; a plain `if` on a signal is read once and never reacts.
- The body is a Row: the history sidebar (`internal/app/sidebar.go`) and the
  main column. The sidebar is a 248 DIP rail of date-grouped history and is the
  only conversation list; the main column is a current-title header, a notice
  bar, the reading area, and the composer. Settings is a modal sheet; the
  palette is a modal dialog. Do not add a second horizontal tab list: the
  sidebar and a deck duplicated navigation and were removed.
- The sidebar can be collapsed from the title bar; `Store.SidebarCollapsed`
  persists it. Its groups (今天 / 昨天 / 过去 7 天 / 过去 30 天 / 更早) are
  accordions whose open signals live in `groupOpen`.
- `Session.UpdatedAt` is Unix seconds of the last send; zero means an old
  config. `sessionGroupOf` maps it to a group and `sessionsInGroup` sorts by
  it. Sends update it in `startStream`.
- Theme and appearance are signals too (`themeName`, `dark`, `appearance`).
  Settings shows a `ui.Segmented` appearance switch: 跟随系统 / 浅色 / 深色.
  `Store.FollowSystem` makes `applyTheme` call `c.SetThemes(light, dark)` so the
  window follows the OS; choosing an explicit lightness leaves follow mode.
- Sidebar rows are `ui.For` rows keyed by id and title. Hovering a row reveals
  a small × that closes the conversation immediately (`closeSession`) and shows
  an undo toast; the context menu's 删除 still asks for confirmation. Rename
  swaps the row for an inline field. Do not animate the row's selected color:
  an instant highlight avoids the click flash.
- The transcript is a `ui.ListState` equivalent here: `ui.List` keyed by message
  id, with `FollowEnd().FollowAnimation(ui.Smooth)`. The list must have a
  bounded parent (`Grow(1)`, `MinHeight(0)`), not a `ScrollView`.
  `jumpTranscriptToEnd` runs on send/switch and after a frame;
  `followTranscript` runs on deltas and only when the reader is already at the
  end.
- The message page has its own segmented "accordion" scrollbar
  (`chat.go: scrollRail`): ten horizontal marks at the far right, each a Button
  that scrolls to a share of the conversation. `scrollSegment` tracks the
  active mark, `scrollHover` widens one, and `scrollable` hides the rail when
  content fits. `refreshScrollIndicator` runs after scrolls, sends and width
  changes. Do not replace it with the native list scrollbar.
- `messageView` holds the live signals (`text`, `thinking`, `done`, `errMsg`,
  `stopped`, `thinkOpen`) per message. Durable `store.Message` holds the plain
  text. A streamed token only wakes the Markdown view, not the list.

### Streaming

- `api.Stream` blocks on a goroutine with `net/http`; the UI starts it with a
  context. Events go back through `c.Post` and run on the main thread.
- `streamRun.id` is monotonic; late events from a cancelled worker are dropped.
  Cancelling keeps the partial answer, marks `stopped`, and shows
  「已停止生成」.
- Thinking/text builders live on the main thread (`onStreamEvent`). Do not read
  or write them from the network goroutine.
- While a reply has no text and no thinking yet, the assistant turn shows a
  compact bubble with `ui.Spinner` and 「正在等待回复…」. The condition is
  `!done && text == "" && thinking == ""`; the first delta or reasoning chunk
  replaces it. Error/cancel exits it via `done`.
- On completion, `finishStream` collapses the thinking strip
  (`view.thinkOpen.Set(false)`), sets `done`, and persists. An empty successful
  reply becomes a red error, not assistant text.
- Only one completion at a time. Switching, creating, branching, deleting,
  editing and retrying cancel the active stream first.

### API shapes

- Three formats behind one provider setting: Chat Completions, Responses, and
  Anthropic Messages. `api.buildRequest` is pure and pinned by tests.
- System prompt + system messages merge once: leading `system` message for
  Chat, top-level `instructions` for Responses, top-level `system` for
  Anthropic. Temperature is clamped to 1.0 for Anthropic and omitted when
  extended thinking is on.
- There is no output-limit setting. Chat Completions and Responses send no
  `max_tokens` / `max_output_tokens`; Messages requires `max_tokens`, so the
  app uses the model's catalog output limit (`ModelInfo.MaxTokens`), falling
  back to 8192, and raises it above the thinking budget when needed.
  Reasoning maps to `reasoning_effort`, `reasoning.effort`, or
  `thinking.budget_tokens`.
- SSE: data lines are accumulated until a blank line; `[DONE]`, shape-specific
  final events, nested `error.message`, and a 120 s idle timeout are handled.
  A stalled socket must never leave the composer stuck in “生成中”.

### Magpie is the default provider

- `store.Default()` seeds Magpie: id `magpie`, name `Magpie`, base URL
  `http://127.0.0.1:3425/v1`, API key `magpie`, model
  `group/deepseek-flash`, selected.
- `normalize` adds Magpie once to an existing config (`MagpieSeeded`), selects
  it for new conversations, and leaves existing sessions' provider bindings
  alone. Deleting Magpie after that keeps it deleted.
- The default key is plaintext in memory and encoded on save. `SaveTo` encodes
  keys on a copy; do not make `Default()` write `install.key`.
- Magpie speaks Chat Completions and exposes models with `reasoning_levels`
  (`low`, `high`, `max`). The UI's three effort levels are generic; the gateway
  decides what it accepts. Do not add Magpie-specific branching unless a
  concrete failure requires it.
- Verify against the live Magpie gateway. There is no mock model API in the
  repo. Unit tests use `httptest` with synthetic SSE.

### Model catalog and protocol detection

- `ModelInfo` keeps the parameters the catalog reports: display name, context
  window, output limit, reasoning levels, input/output modalities, tool
  support, and input/output price per million tokens. The API parser fills
  these from vendor aliases; the catalog dialog shows them in each row, and
  they are saved with the kept model.
- `api.Detect` probes a provider: `/models` with Bearer, then with Anthropic
  headers; when both are possible it sends one minimal request to
  `/chat/completions` (preferred) and `/responses`. A 4xx about the model or a
  parameter still means the route exists; only 404/405 or an explicit
  "not found" means it does not.
- The editor's 「自动检测」 button runs detection and fills the format. It is
  explicit rather than automatic on save, so a click does not spend model
  calls without intent. 「获取模型」 remains a separate action.
- The catalog has 全选 / 清空 and +/−; closing it without saving does not
  change the provider's models.

### Themes

- `internal/app/theme.go` holds six `themeSpec` values (`paper`, `mist`,
  `meadow`, `dusk`, `tide`, `apricot`), each with a light and a dark
  `paletteSpec`.
- `themeFor(name, dark)` builds a `ui.Theme`. All app styles use `s.Palette`
  tokens (`Background`, `Surface`, `SurfaceHover`, `SurfacePressed`, `Border`,
  `BorderStrong`, `Selection`, `Accent`, `Danger`, `Scrollbar`). Do not add
  package-level theme colors; a theme switch is one `c.SetTheme` call and must
  recolor the whole window without rebuilding.
- User turns use `SurfaceHover` (kept out of `Selection`, which MyGo dims in an
  inactive window); thinking/code use `SurfacePressed`; the composer
  and cards use `Surface`; hairlines use `Border`.
- Markdown options use palette tokens for `CodeBlockBackground`/`CodeBlockBorder`,
  so code follows the theme too.
- Persistence: `Store.Theme` is the theme name, `Store.Dark` is the last
  explicit lightness, and `Store.FollowSystem` says whether the OS decides it.
  Old `"theme": "light" | "dark"` configs migrate to `paper` + dark.

### Motion

- Shared transitions live in `internal/app/theme.go` (`fadeMotion`,
  `pressMotion`, `overlayMotion`, `overlayEnter`/`overlayExit`); durations are
  120–170 ms ease-out. Reuse them rather than inventing local timings.
- Sidebar rows do not animate their selected color: selection is instant, which
  avoids the click flash. Only the close action fades.
- Message action rows fade with `fadeMotion` on `GroupHover`/`GroupFocusWithin`.
- Thinking body uses `Enter`/`Exit` with `s.Collapse(true)` and a size/opacity
  transition.
- Dialogs, palette, model/effort popovers and the catalog use `overlayMotion`
  plus an `overlayEnter`/`overlayExit` rise-and-scale. Settings sections switch
  instantly: a fade there read as a flash when clicking the index.
- The sidebar enters/exits with `s.Collapse(true)` and a Size/opacity
  transition, so collapsing gives its width back smoothly.
- The segmented scrollbar marks animate width/color; the active mark is the
  longest.
- Tests with animation must `Hover` and then `Advance` (~250 ms) before
  clicking a control that is still entering or leaving.

### Layout lessons (hard-won)

- `ui.Row` centers its children vertically by default. A full-height pane inside
  a Row must set `s.Align(s.Stretch)`, and its own height (`s.Height(s.Fill)`)
  or it overflows above and below. This is exactly how the settings sheet once
  rendered its content outside the panel.
- The settings sheet panel needs `s.Overflow(s.Clip)` and an explicit height;
  the right pane is a `ScrollView` with `Grow(1)`, `MinHeight(0)`.
- `TextInput`/`TextArea` fluent methods return the typed element only for
  `Placeholder`, `OnSubmit`, `Password`, `OnTextKey`, `Lines`; `Label` and
  `Style` return `ui.Element`. Keep a typed pointer if you need to call
  `Focus`, or call `Label` after the typed options.
- A `ui.Popover` panel is built each time it opens. The model and thinking
  popovers are separate anchored popovers with separate open signals; opening
  one closes the other, and neither has a back sheet.
- The title bar is `TitleBarHidden`; `c.TitleBar()` supplies the room the
  system controls take. The whole bar drags the window (`DragWindow`), while
  its buttons remain clickable. The app mark before the wordmark is the
  embedded `icons/app.png` decoded once into `ui.Bitmap` (`appIcon`); the
  full-size icon lives in `resources/icon.png` for packaging.
- Hover-revealed message actions use `Element.Group()` plus `s.GroupHover` /
  `s.GroupFocusWithin`; keep them focusable even at opacity 0.

### Persistence and keys

- Config path: `os.UserConfigDir()/KiiChat/config.json`
  (`%APPDATA%` on Windows, `~/.config` on Linux, Application Support on macOS).
- Save is atomic: write `config.json.tmp`, then rename. An unparseable file is
  moved to `config.json.invalid` and the app starts empty with a notice — never
  silently overwrite it.
- Provider API keys are `enc:v1:` + base64(XOR against `install.key`). This is
  obfuscation for a casually shared config, not OS keychain encryption. Plain
  keys from old configs are migrated on the next save.
- Persist on transitions (send accepted, stream finished/stopped, rename,
  theme, provider save, model pick, proxy, session changes), not per token.

### Overlays

- Settings: `ui.Dialog(settingsOpen, ...)` with a 920×660 panel, clipped; index
  184; content max 640; background dims.
- Command palette: `ui.Dialog(paletteOpen, ...)`, 560 wide; search, sessions,
  actions; `⌘K`/`Ctrl+K`; open via search icon too.
- Model picker: `ui.Popover` anchored to the model pill, side top; it opens
  the searchable model list directly. A second pill beside it opens the
  thinking-effort popover, so model and effort are two separate choices.
- Delete confirmation: `ui.AlertDialog` for sessions and providers.
- Model catalog: a second `ui.Dialog` on top of settings; +/− rows, search,
  footer 取消 / 完成并保存.

## Conventions

- Code, comments and docs in English. User-facing UI strings in Chinese.
- Comments explain constraints, not narration. No TODO left behind.
- Go style: `gofmt`, no `log.Fatal` in library code, errors wrapped with
  context, no cgo.
- Keep dependencies deliberate: MyGo, `golang.org/x/sys` (Windows registry for
  the system proxy). Nothing else without a reason.
- App icon and palette are part of the product; do not change one without the
  other. README screenshots must be regenerated after a visible UI change.

## Build and run

```sh
go build                  # debug / current platform
go run .                  # launch
go test ./...             # store, api, headless UI tests
go vet ./...
go tool mygo dev          # rebuild + restart on save
go tool mygo build        # package for this platform under build/
```

Config lives at `%APPDATA%\KiiChat\config.json` on Windows. Deleting it resets
the app and restores the default Magpie seed.

## Verifying a change

MyGo has no headless frame test, but `ui.NewTester` runs the view without a
window. Use both that and a live launch.

1. **Tests.** `go test ./...` must pass. `internal/api` pins request shapes,
   SSE parsing, proxy headers, model aliases/parameters and the three
   protocol-detection outcomes. `internal/app` runs the view and clicks through
   welcome, settings, model picker, thinking-effort picker and theme switching.
   The session close ×/undo and catalog row layout are verified with UIA.
2. **Launch.** `go build -o kiichat-dev.exe .` then run with a **temporary
   APPDATA** for interactive tests:
   ```sh
   APPDATA=D:/tmp/kiichat-test/AppData/Roaming ./kiichat-dev.exe
   ```
   This keeps the user's real config out of verification and gives a clean
   Magpie default. Copy a config in if you need a seeded state.
3. **Read the UIA tree.** On Windows:
   ```powershell
   powershell -ExecutionPolicy Bypass -File scripts/buttons.ps1 -Process kiichat-dev -All
   ```
   It writes UTF-8 to `%TEMP%\kiichat-buttons.txt`, with names, base64 and
   screen rects. Use it to find buttons and to confirm surfaces really exist.
4. **Invoke or click.** `scripts/invoke.ps1 -Process kiichat-dev -NameB64 ...`
   drives real buttons; `scripts/clickcap.ps1 -Process kiichat-dev -X -Y`
   brings the window to the front, clicks a screen point and captures.
   Synthetic clicks through the browser behind the window fail; the window must
   be topmost. `scripts/clickcap.ps1` does that for you.
5. **Capture and measure.** `scripts/capture.ps1` or
   `scripts/front.ps1` saves the window at true pixels. The window is 1180×800
   DIPs; at 200% the capture is 2360×1600, with a few pixels of desktop bleed
   at the right/bottom. Crop to 2334×1586 for README screenshots.
6. **Use Magpie end to end.** With Magpie running at `127.0.0.1:3425`, send a
   message and confirm a real response streams. Fetch models in settings and
   confirm the catalog opens. Do not commit a mock server.
7. **Themes.** Switch each theme and both appearances; the whole window must
   recolor, including Markdown code blocks and dialogs. A theme switch must not
   rebuild the transcript or lose the composer draft.

Hard rules:

- Never claim a UI change works from a clean compile alone.
- Never leave `kiichat-dev.exe` locked while rebuilding; stop the running app.
- Do not write the user's real config during verification.
- The browser is usually on top of the app; bring the window to front before
  judging pixels, and ignore the right/bottom bleed in captures.
- A settings pane that overflows the dialog is usually a cross-axis alignment
  bug (`Align(s.Stretch)`), not a scroll bug.

## Packaging and CI

- `main.go` uses `mygo.NewWindow` with `TitleBarHidden`,
  `StateKey: "main-sidebar"`, 1180×800, min 900×600. `mygo.json` carries the
  app name, identifier (`com.luzov.kiichat`), version and icon.
- `.github/workflows/ci.yml` runs `go vet`, `go test` and `go build` on Ubuntu
  and Windows with the Go version from `go.mod`.
- `.github/workflows/release.yml` cross-builds portable binaries for Windows,
  macOS arm64 and Linux on Ubuntu, then attaches them to a GitHub Release when
  a `v*` tag is pushed.
- Installers, app bundles and signed builds come from `go tool mygo build`;
  the release workflow deliberately does not attempt signing. Neither workflow
  runs on this machine, so check the first run on GitHub.
- `release.yml` Windows builds pass `-H=windowsgui` so a console does not open
  beside the window. A plain `go build` keeps stdout for diagnostics.

## Open items

1. **macOS and Linux are compile-tested only.** Windows is the verification
   platform (200% DPI). Window controls and fonts may need per-platform tuning.
2. **Reasoning levels vs Magpie.** Magpie models advertise `low/high/max`; the
   UI offers low/medium/high. Magpie accepts `medium` today, but a model that
   rejects it would show a request error. A future model-aware effort picker
   would fix this.
3. **API keys are obfuscated, not OS-keychain encrypted.** Threat model is
   “don't paste config.json in chat”.
4. **No tool calls, images, attachments, voice.** The API layer ignores them.
5. **Global system prompt and temperature.** Per-conversation overrides would
   need a `Session` field and a new settings surface.
6. **Branches copy messages**, they do not share the rest of a conversation.
7. **The app is unsigned.** SmartScreen will warn on other machines.
8. **The old Rust config is read and migrated**, but there is no downgrade path
   back to 0.1.x.

## Repository hygiene

- `build/`, `.mygo/`, `dist/`, `kiichat-dev.exe`, `kiichat.exe` are ignored and
  must never be tracked.
- Run `gofmt` and `go vet ./...` before committing.
- Commit after each verified change as `type: summary` (`feat:`, `fix:`,
  `docs:`, `chore:`), and push.
- Keep README's feature list, the theme list and the app icon in sync with what
  the app actually does.
