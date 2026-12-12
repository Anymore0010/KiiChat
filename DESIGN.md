# DESIGN.md — KiiChat

## 1. Objective

KiiChat is a local reading instrument for talking with models: a quiet reading column beside a date-grouped history rail, a paper surface, and controls that step back until you need them. It should feel like a well-made notebook on the desk, not a product page, not a dashboard, not another Cherry Studio clone.

Quality bar: someone opens it, types, reads an answer, and never notices the chrome. Every decorative element must earn its place; anything that competes with the answer is removed.

## 2. Product context

- **What it does:** desktop chat against Magpie by default, or any OpenAI-compatible endpoint. Providers, models, reasoning effort, streamed Markdown, branches, retries.
- **Who it is for:** a Chinese-speaking developer or power user who already has a local gateway or API key. Lives in a terminal or editor. Wants to open, type, read.
- **Register:** technical, calm, local-first. Not playful, not corporate, not “AI companion”.
- **Reference points:** Kero's paper washes for color and calm; a printed page for the transcript; Spotlight/Raycast for the command palette; the DeepSeek chat demo for the grouped history rail. The old heavy KiiChat sidebar is gone; this rail is quiet, folded by date, and secondary to the page.

## 3. The shape

```
┌────────────────────────────────────────────────────────────────────┐
│  ◼ KiiChat                                  ▣  +  ⌕  ☾  ⚙  − □ × │  title bar, 40
├──────────────────┬─────────────────────────────────────────────────┤
│  + 新建对话       │      ( 会话胶囊 ) ( 会话胶囊 ) ( + 新对话 )      │  deck
│  对话             │                                                 │
│  v 今天       2   │              [ 从一句话开始 ]                   │  reading
│    会话           │                                                 │
│    会话           │      ┌──────────────────────────────┐           │
│  > 昨天       1   │      │ 写点什么…                    │           │  composer
│  > 更早       3   │      │ model   think       hint  ↑  │           │
│  ⚙ 设置           │      └──────────────────────────────┘           │
└──────────────────┴─────────────────────────────────────────────────┘
```

- **Sidebar + single reading column.** A 248 DIP history rail on the left, a 720 DIP reading column centered in the rest. The sidebar collapses from the title bar; its date groups are accordions. The top session deck remains the quick recent switch.
- **History rail.** New-chat pill, then 今天 / 昨天 / 过去 7 天 / 过去 30 天 / 更早. Groups with sessions show a chevron, label and count; clicking the header folds the group with a height/fade transition. Rows are 34 DIP, title only, active row on `SurfaceHover` with accent ink, × on hover. Settings sits at the foot.
- **Session deck.** Recent conversations as horizontal capsules above the reading column. Unselected capsules have a light hairline border; the active one has a small ink dot, a surface fill and a stronger border. Hovering a capsule expands its title to full width and, only when that title is overlong, compresses the other capsules to ellipses. New conversation is a dashed capsule at the end. Horizontal overflow scrolls, scrollbar hidden.
- **Title bar.** 40 DIPs, paper surface, hairline under it: the app icon (the paper/ink speech bubble) and wordmark at the left, utility icons at the right, system controls stay native. The bar drags the window.
- **Command palette.** `⌘K` / `Ctrl+K` or the search icon opens a centered 560 DIP palette: a search field, filtered conversations, then actions (新对话 / 打开设置 / 切换明暗).
- **Composer dock.** A floating 720 DIP card at the foot of the column. Two quiet pills sit at the bottom-left — the model, and the thinking intensity; the hint and send/stop circle sit at the bottom-right.
- **Settings sheet.** A 920×660 dialog over a dimmed backdrop: title row, 184 DIP index on the left, scrolling content on the right. No settings page in the main column.
- **Two popovers.** The model pill opens a searchable model list; the thinking pill opens four effort rows. They are siblings, so choosing a model never looks like choosing how hard it thinks.

## 4. Visual foundations

### 4a. Color

Every theme is a wash of paper with ink on it. Accent fires on primary actions, selected capsules, the app icon's ink, focus rings, and the send button only. Surfaces are told apart by hairline borders and one step of lightness, not by shadow.

Six built-in themes; each has a light and dark appearance:

| Theme | Light wash | Accent (light / dark) |
| --- | --- | --- |
| 纸面 paper | warm cream `#F6F1E8` | deep ink blue `#2F4A5A` / `#9FB6C0` |
| 晨雾 mist | cool blue-grey `#EDF1F6` | slate `#3B5B7A` / `#9DB7CE` |
| 草甸 meadow | green-tinted `#EEF3EC` | moss `#3F6047` / `#A5C2A4` |
| 暮色 dusk | mauve `#F4EEF3` | plum `#6A4661` / `#C0A0B7` |
| 潮汐 tide | sea-glass `#ECF4F3` | teal `#2E5F63` / `#9CC7C9` |
| 杏色 apricot | warm apricot `#F7EEE5` | umber `#7A4A32` / `#D0A78D` |

Text and muted ink are shared per appearance (light `#26231E` / `#7C7569`; dark `#ECE5D8` / `#A79D8E`). Danger is a deeper red, not the accent. Every color in the UI comes from a `s.Palette` token; the extra surfaces map like this:

| UI surface | Token |
| --- | --- |
| page | `Background` |
| user note | `Selection` |
| card, composer | `Surface` |
| hover / selected capsule | `SurfaceHover` |
| thinking body, code | `SurfacePressed` |
| hairline | `Border` |
| stronger outline | `BorderStrong` |
| accent rule / buttons | `Accent` |
| failed reply | `Danger` |

### 4b. Typography

System UI stack; no bundled fonts. One family for UI and body.

- Sizes: 10 (meta), 11 (hints), 12 (small controls/labels), 13 (controls), 14 (UI), 15 (body Markdown), 19–24 (settings/empty-state headings).
- Weights: 400 body, 500 medium for names, 600 only for headings and the wordmark. No 700.
- Markdown body: 15px, line-height 1.65, paragraph spacing 1.0. Code: system mono, 4-column tabs.
- Chinese and Latin share the same stack; no pairing tricks.

### 4c. Spacing and density

- Unit 4. Scale 2, 4, 6, 8, 10, 12, 16, 24, 32.
- Title bar 40; session deck capsules 28; composer card radius 14; settings sheet radius 14.
- Reading column 720; window margin 24; transcript row padding 8/24; gap between turns 6–8 plus Markdown block spacing.
- Message actions: 24 high, 11px text, visible on hover/focus.
- Settings: index 184, content max 640, section gap 18, field gap 10.

### 4d. Shape

- Radius: 6–8 controls and rows; 10 cards; 12 popovers/dialogs; 14 composer/settings sheet; 999 capsules.
- Borders: 1px hairlines; 2px only for the selected theme card and the user note's accent rule.
- Shadow: one soft 1px/6px shadow under the composer; no other drop shadows.

### 4e. Motion

- Motion is feedback, not theater: 120–170 ms ease-out, no bounce, no long fades.
- **Session tabs grow.** At rest a capsule is exactly as wide as its title. Hovering or keyboard-focusing it expands the reserved close slot from 0 to 24 DIPs and fades the × in; the title is `NoShrink`, so the slot never passes through an ellipsis. If its title is wider than the normal capsule, the other tabs compress to ellipses and glide to their new places. A short title does not force its neighbours to shrink.
- **Actions fade.** Copy/branch/retry appear with an opacity transition on group hover or focus.
- **Thinking opens smoothly.** The reasoning body expands/collapses its height and fades; the header stays put.
- **Sidebar folders fold.** Header chevrons rotate; their session lists collapse their height and fade. Changing a session's date group reflows the rail without rebuilding the transcript.
- **The transcript follows the end.** Sending, switching and receiving a reply keep the latest row in view while the reader stays at the bottom; scrolling up stops following until they return.
- **Overlays rise.** Settings, palette, model/effort popovers and the catalog fade in, scale from 0.985 and rise 6 DIPs; closing reverses it.
- **Composer controls respond.** Send/stop swap with a small scale/fade; hover colors on pills, buttons and rows transition.
- Theme and appearance changes remain instant: recoloring the whole page is not a transition.
- Streaming text is content, not decoration; Markdown fades words at its own pace.
- Reduced motion: keep durations short and let MyGo's collapsible behavior stand; no animation is required to understand state.

## 5. Components

### Sidebar

- 248 DIP, `Surface`, 1px right `Border`; no shadow, no rounded outer corner.
- Top: a 36 DIP pill “新建对话” with a plus, `Background` fill and `Border`; then a small “对话” label.
- Sections: 26 DIP header, 11px muted label, 11px chevron that rotates −90° when closed, count on the right. The sessions under a header are indented by the row's own 8 DIP radius, not a tree line.
- Session row: 34 DIP, 8 radius, 12.5px single-line title; hover `SurfaceHover`; active `SurfaceHover` + accent text; hover × to close with undo, right-click rename/delete.
- Footer: 34 DIP quiet “设置” button above a top hairline.
- Each folder folds with `Collapse` + fade; the rail itself is shown/hidden from the title bar's panel button, and the choice persists.

### Session capsule

- Height 28, radius 999, 12px label, single line, max 320 (title), `NoShrink`.
- Idle: transparent, muted ink; hover: `SurfaceHover`.
- Active: `Surface` fill, `BorderStrong` outline, ink text, 5px accent dot before the title.
- New: dashed `BorderStrong`, plus icon, “新对话”.
- Unselected: transparent fill, `Border` hairline. Active: `Surface` fill, `BorderStrong`, ink dot.
- At rest the capsule is as wide as its title plus normal padding; the close slot is 0 wide. Hover/focus expands it to 24 DIPs with a size transition, fading the × in. If the title is overlong, the others compress to a short 60-DIP title with an ellipsis; otherwise they keep their width. It closes the conversation immediately and offers 撤销 in a toast; the context menu's 删除 stays a confirmed, permanent delete. Close and delete are different weights.
- Right-click: 重命名 / 删除. Rename replaces the capsule with a compact field and check/x.

### User turn

- Right-aligned note, max 84% of the reading column.
- `Selection` fill, 10 radius, 9/13 padding, 2px left accent rule, no shadow.
- Markdown text, selectable.
- Actions (`复制 / 分支 / 编辑`) right aligned under the note, 11px muted, revealed on group hover/focus.
- Editing swaps the note for a bordered text area and 取消 / 保存并重发.

### Assistant turn

- Full reading column, no bubble. Markdown is the page.
- Before the first token or reasoning chunk, a compact bordered bubble shows a spinner and 「正在等待回复…」; the first delta replaces it. It is a status, not a message: it never enters the transcript or the request context.
- Thinking strip above the answer: chevron + “思考中…” / “思考 · N 字” / “收起思考”; body is a `SurfacePressed` block with a 2px `BorderStrong` left rule, 12.5px muted, max height 200.
- Failed reply: `SurfacePressed` block with a 2px `Danger` left rule and red text; retry in the actions row becomes red “重试”.
- Stopped reply: muted “已停止生成”.
- Actions (`复制 / 分支 / 重新生成`) left aligned under the answer, revealed on hover/focus.

### Composer

- A 720 max card: `Surface`, 1px `Border`, 14 radius, 14 padding, soft shadow, `FocusWithin` border becomes `BorderStrong`.
- Borderless multiline field, 1–8 lines, placeholder “写点什么…”.
- Bottom row: model pill and thinking pill (12px, chevron) on the left; hint “Enter 发送 · Shift+Enter 换行” and a 30px accent circle on the right. While streaming, the circle becomes stop and the hint says “生成中…”.
- The model pill opens the model list; the thinking pill (brain glyph + “思考 中” / “思考 默认”) opens the effort list. Opening one closes the other, and neither reflows the transcript.

### Model popover

- 380 wide, 8 padding, `Surface`, `BorderStrong`, 12 radius.
- Search field, then rows with the catalog's display name (or id), the id in 10px muted when it differs, and the provider on the right; a dot marks the current choice. Footer count and “选择第一个”.
- No root sheet: the model list is the first thing shown, because thinking now has its own pill.

### Thinking popover

- 280 wide, same surface treatment. Header “思考强度”, then 默认 / 低 / 中 / 高 with one-line descriptions; the current choice has a dot.
- Choosing a level binds it to the session and closes the popover; the pill reads “思考 默认” or “思考 高”.

### Command palette

- 560 wide, centered, `Surface`, `BorderStrong`, 12 radius.
- Borderless search field at the top with a bottom hairline; section labels 10px; session rows 8/10 and 13px; “当前” on the active session.
- Actions below: 新建对话 / 打开设置 / 切换明暗.
- Enter opens the first result; Escape or an outside press closes.

### Settings sheet

- 920×660, `Background`, 14 radius, `BorderStrong`, clipped.
- Header 52: “设置”, close X.
- Index 184: 外观 / 对话 / 网络 / 模型, 7/9 rows, accent text on the active one.
- Content: 19px section title, 12px description, 24/28 padding, scrolling.
- Sections are separated by hairlines, not nested cards. The provider editor is one `Surface` block with fields; provider selection is a row of chips above it.
- The provider editor's format row has the three formats plus 「自动检测」; there is no output-limit field. The detection status line explains what was found.
- The model catalog is a second dialog on top: 600 wide, search and 全选/清空, then rows with the display name, id, context/output limits, thinking levels, modalities, tools and price; footer 已保留 N / M and 取消 / 完成并保存.

### Empty conversation

- Centered in the reading area: “从一句话开始” 24 medium; one line of guidance; if no provider, a ghost “添加接口” action.
- No mascot, illustration, or slogan.

## 6. Accessibility

- Body contrast ≥ 4.5:1; muted ink is the floor on its surface; accent text is chosen per theme.
- Every icon-only button has `Label` and `Tooltip` in Chinese; text actions are real buttons.
- Focus ring: 2px accent, 1px offset, from the theme.
- Actions hidden by opacity remain focusable; `GroupFocusWithin` reveals them for keyboard users.
- Minimum hit target 24, most controls 28–32.
- Theme choices are named in text, not color alone; selected state adds a border and “当前”.
- No motion required to understand state.

## 7. Voice

- Technical, calm, Chinese UI. Short clauses; verbs first.
- Uses: 「新建对话」「获取模型」「自动检测」「思考强度」「已停止生成」「重试」「复制」「分支」.
- Refuses: 「开启智能之旅」「赋能」「无缝体验」「您的专属 AI 伙伴」.
- Empty states teach the next action, not the brand.

## 8. Implementation practices

- **Theme specs are data.** `internal/app/theme.go` holds six `themeSpec` values; each has a light and dark `paletteSpec`. `themeFor(name, dark)` builds a `ui.Theme`.
- **All color comes from `s.Palette`.** No per-theme color globals. This is what lets a theme switch be one `c.SetTheme` call with no rebuild.
- **Theme persistence:** `Store.Theme` is the theme name, `Store.Dark` the appearance. Old `"theme": "light" | "dark"` values migrate to paper + dark.
- **Markdown** uses palette tokens for code background/border, so code blocks follow themes too.
- **One visual move per component.** The user note has the accent rule; the composer has the shadow; the settings sheet has the index. Do not repeat all three everywhere.
- **No output-limit field.** Chat Completions and Responses leave the budget to the model; Anthropic's required `max_tokens` comes from the catalog's output capability. A model's output limit is a property shown in its row, not a setting the user maintains per provider.
- **Close is lighter than delete.** Hover × closes with an undo toast; the context menu's delete still confirms. Never make the two feel the same.
- **Reading width is a contract.** 720 DIP; do not let settings or provider tables widen it.
- **Hairline over shadow.** Cards are `Surface` + `Border`; the composer is the only lifted surface.

## 9. Anti-patterns

- No persistent left sidebar, no conversation tree, no card dashboard.
- No role headings (“User”, “Assistant”) or avatars; the note/page contrast is enough.
- No filled accent everywhere; one primary action per surface.
- No mock chat API in the repo; verify against Magpie.
- No gradients or glass in the app chrome; paper is opaque.
- No centered marketing empty state with slogans or illustrations.
- No tiny gray metadata that disappears below 4.5:1.
- No per-theme hard-coded hexes outside `theme.go`.

## 10. Decision making

1. **The answer wins.** If chrome competes with the transcript, shrink or hide the chrome.
2. **One column, one focus.** Navigation lives above the column, settings live over it.
3. **Quiet by default, clear on intent.** Actions appear with hover/focus; failure turns red and explicit.
4. **Local-tool density.** 28–32px rows; no phone-sized touch targets in the desktop chrome.
5. **Themes are washes, not skins.** Structure and type stay fixed; only color changes.
6. **Accessibility is not a theme option.** Contrast, labels and focus are non-negotiable.

## 11. Workflow

1. Name the state: empty, chat, streaming, failed, stopped, palette, settings/theme, settings/models, catalog.
2. List what the user reads first; the answer or the next action must be first.
3. Use theme tokens only; add a token to all six specs if a new surface is needed.
4. Run the anti-pattern pass: sidebar, bubble grid, equal CTAs, slogan, gradient.
5. Run the accessibility pass: labels, contrast, focus, 24px targets.
6. Verify with `go test`, UIA and a capture against Magpie; update this file with the code.
