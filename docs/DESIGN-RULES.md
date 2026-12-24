# Nidō — finishing rules

> **Status: approved by the product owner on 18 December 2026**, as is. The six rules
> hold as principles. The **to be decided** items not listed below remain open: until they are decided,
> no number is mandatory and a change can't cite them to justify itself. The values in the
> tables are the ones the code uses today (with the source file), not target values.
> No number here is new. I verified nothing in this document on a real desktop.
>
> **Decided on 18 December 2026** by the owner: the durations (section 2), the colour of the
> "other" state and the focus ring (section 3). These are document decisions: **the app's code is not
> aligned yet** and keeps the values in use listed in the tables. Aligning it is separate
> work, not done here.
>
> **Decided on 18 December 2026, from the owner's handwritten notes**, and **already in the code**
> (PR #47, not yet seen on a real desktop): the colours of "Approve"/"Deny" (section 3), the list
> of what is removed from the pill (section 6), the expiry bar on the edge and the opening for a
> question (section 4). Where a table says "today in the code", it now describes that code.

They serve one thing: to compare design references against something written
(see [docs/design-references](design-references)) and future changes to the
pill. The product and its interactions stay in [PRODUCT.md](PRODUCT.md).

Legend, the same as [PLAN.md](PLAN.md): **[V-code]** read in the repository's code (file given).
**[Not verified]** I neither measured it nor tried it on a real desktop. No line of this
document was verified by watching the pill run.

## 1. Springs instead of curves

**Proposed rule.** Opening and touch response motion is short and springy, not a
fixed-duration curve. It is already the intent stated in PRODUCT.md ("short springy motion").

**Today in the code.**
- No real spring. There is no `spring` function nor spring library. [V-code]
- Opening and closing of the pill: Svelte's `cubicOut`, 310 ms, sliding from −10 px to 0 and
  opacity from 0 to 1 (`reveal` in `desktop/src/components/Pill.svelte`).
- The only curve with overshoot is the enlargement of the pointed character:
  `cubic-bezier(.2,1.42,.4,1)`, 250 ms, `translateY(-1px) scale(1.25)`
  (`PillStrip.svelte`). The value 1.42 is over 1: it imitates a spring, it isn't one.
- Everything else uses `ease-out`, `ease-in-out`, `linear` or the browser's default easing.
- The characters use no curves: they change frame in steps (see rule 6).

**To be decided.**
- Whether a real spring (stiffness, damping) replaces `cubicOut` and the overshoot bezier, or whether
  the curves stay.
- Whether springs are used in the permission buttons too.
- How a spring is interrupted halfway: PRODUCT.md requires the closing to leave the centre still; the
  `reveal` function today reverses in place, which must be kept.

## 2. Consistent durations

**Proposed rule.** Few durations, chosen by role (touch response, state change,
panel opening), not one per component.

**Today in the code** [V-code]:

| Where | Duration | Easing | What |
| --- | --- | --- | --- |
| `Pill.svelte` `reveal` | 310 ms | `cubicOut` | panel opening and closing |
| `Pill.svelte` timer | 360 ms | — | delay before closing again after the mouse |
| `Pill.svelte` timer | 370 ms | — | release of the native clickable area if leaving is interrupted (0 with "Reduce motion") |
| `Pill.svelte` `.island` | 180 ms · 200 ms | `ease-out` · default | spacing · border colour |
| `Pill.svelte` `.hint` | 110 ms | `ease-out` | the name appearing under the pill |
| `Pill.svelte` colours | 260 ms | `ease-out` | colour of `.node`, `.dot`, `.line` |
| `PillStrip.svelte` | 180 ms · 250 ms · 240 ms | `ease-out` · bezier · default | return · enlargement · width and colour of the state mark |
| `PermissionActions.svelte` | 180 ms · 150 ms | `ease-out` | colour and opacity · scale −4% on press |
| `PermissionActions.svelte` bar | 0.5 s | `linear` | request expiry, in the row (list, details) |
| `Pill.svelte` `.expiry` | 0.5 s | `linear` | request expiry, on the pill's bottom edge (quick panel) |
| `PillStrip.svelte` chevron | 150 ms | — | 180° rotation when the panel is open |

That is eight different durations for response (110, 150, 180, 200, 240, 250, 260, 310 ms).

**Decided (18 December 2026).** Three durations, chosen by role. All already present in the code:

| Role | Duration | What falls in it (value in use today → decided value) |
| --- | --- | --- |
| Touch response | **150 ms** | pressing the permission buttons (150 ms, already so); colour and opacity of buttons (180 → 150); the name appearing (110 → 150); the character returning after enlargement (180 → 150); pill spacing (180 → 150) |
| State change | **260 ms** | colour of `.node`, `.dot` and `.line` (260, already so); colour of the pill's border (200 → 260); width and colour of the state mark in the strip (240 → 260) |
| Panel opening and closing | **310 ms** | `reveal` (310 ms, already so) |

What the rule **doesn't** cover:
- **The character's enlargement (250 ms with `cubic-bezier(.2,1.42,.4,1)`)** stays as it is until
  springs and curves are decided (section 1, still open).
- **The timers** (360 and 370 ms in `Pill.svelte`): they are waits, not transitions.
- **The permissions' expiry bars** (0.5 s linear, in the row and on the edge): they are a countdown.
- **The continuous loops** (breathing, blinking, character frames): they are in section 6.

**Still to be decided.** The curves of these durations (`ease-out` or other) and whether a spring replaces them.

## 3. One meaningful colour per state

**Proposed rule.** Colour says the state and doesn't decorate. Each state has a colour and the state
stays readable without colour (PRODUCT.md: "state readable even without colour or animation").

**Themes (22 December 2026).** The owner chose the black theme as the base and other themes the
person can pick, in Settings → Theme. The colours are in `desktop/src/themes.css`, one block per theme;
components use only the tokens. `theme.test.ts` checks that every theme has all of them and that texts
are readable (contrast 4.5:1; 3:1 for marks and focus ring). The themes are shown in the app as
Essential, Paper and Sunset; their identifiers are `essenziale`, `carta`, `tramonto`.

| State | Token | Essential (base) | Paper | Sunset | Shape, to read it without colour |
| --- | --- | --- | --- | --- | --- |
| Working | `--ok` | `#ffffff` | `#15803d` | `#6ff0c0` | 11 px wide mark in the strip |
| Needs the person | `--orange` | `#ff7a1a` | `#b93c0a` | `#ffc53d` | 15 px wide mark, the pill's border and breathing |
| Completed | `--done` | `#8f8f8f` | `#443a2c` | `#ffffff` | 4 px mark |
| Final answer, not opened yet | `--finish` | `#4ade80` | `#7c3aed` | `#ffffff` | 6 px round lit mark; the pill's border for 2 s |
| Other / resting | `--muted` | `#8f8f8f` | `#6f6350` | `#c9bef5` | 4 px mark |
| Error (texts) | `--err` | `#ff8a8a` | `#b91c1c` | `#ffc0ca` | text only |

In Essential, "completed" and "resting" have the same grey: text and pose tell them apart.
In Sunset, "Approve" is yellow like "needs the person": a choice of the theme, the button stays recognisable
by icon and label.

Inconsistencies found:
- The "other" state has two different colours: `--muted` in `PillStrip.svelte`, `--rule` in
  `AgentNode.svelte`.
- (Resolved on 18 December 2026: "Approve" was a fixed blue `#0063d8` and "Deny" a grey `#35353a`, outside
  the tokens. See "Decided" below.)
- Orange also means Claude (`.harness.claude` in `SessionCard.svelte` and `SilentRun.svelte`)
  besides "needs the person". The orange owl identifies Claude only when the person chooses one bird per tool.
- The focus ring is a fixed `#a6d9ff` in two places (`Pill.svelte`, `PermissionActions.svelte`);
  the list uses `1px solid var(--edge)` instead (`AgentNode.svelte`).

**Decided (18 December 2026).**
- **"Other / resting" state: `--muted` everywhere.** Today the list uses `--rule`
  (`#3B3A36`), which is the colour of borders.
- **A single focus ring: 2 px `--focus`** (was `#a6d9ff`), the one already used in `Pill.svelte` and
  `PermissionActions.svelte`. The list (`AgentNode.svelte`) today uses `1px solid var(--edge)`.
- **"Approve" filled `--main`, text `--on-main`; "Deny" transparent with `--edge` border.** Only the pill's
  tokens: green is "working" and orange is "needs the person", so neither on the
  confirm button. The ✓ and ✕ icons and the labels remain, so they aren't told apart by
  colour only. In the code: `PermissionActions.svelte`.

**Still to be decided.**
- Whether orange can mean both Claude and "needs the person", or one of the two changes.

## 4. Nothing moves while the person is looking

**Proposed rule.** What the person is looking at or about to touch doesn't change place or
recipient. Interaction rules already in PRODUCT.md: hovering leaves the panel
closed; during closing the centre stays still; no action changes the recipient while
the person is choosing.

**Today in the code** [V-code]:
- The window is always at the top centre by setting (`nido.centered`, "yes" if not
  set; since 18 December 2026 it changes only from the settings, no longer from a row in the pill). The size changes with `transport.fit(height, width, lock)`, grouped in
  a `requestAnimationFrame` (`Pill.svelte`).
- The pointed avatar grows 25% and rises 1 px; the others stay still. It has `pointer-events: none`
  (`PillStrip.svelte`).
- The Tauri window is borderless, transparent, always on top and with `focus: false`
  (`desktop/src-tauri/tauri.conf.json`): it doesn't take focus at start. Whether it takes focus at
  other times I haven't verified.
- The name under the pill appears with −3 px → 0 in 110 ms (`.hint`).
- The quick panel opens by itself for a waiting permission and, since 18 December 2026, for an agent's
  question (`attention.kind: question`), when no permission is waiting. It doesn't open for a
  free `input` (the prompt of a resting session would open it continually), nor for a
  completion: that only pulses (section 6). Nidō shows the question and the options as light
  rows; where the daemon allows it (`capabilities.choose`) one click answers at once and the last row
  takes a written answer (`chooseText`), otherwise you answer in Claude (`Question.svelte`,
  decided on 19 December 2026). Esc closes it; a new question reopens it.

**To be decided.**
- How far an element may move while the person is looking: today the code shows −10 px, −3 px and
  −1 px, but no written threshold.
- Whether the window may resize while the pointer is over the pill.
- Behaviour on the other systems: **[Not verified]** on macOS and Windows; the repository's
  reference is Linux/X11.

## 5. The right shadow and glass

**Proposed rule.** Glass and shadow are only on the main surface (the pill);
inside, the panels are flat. With reduced transparency or motion, the glass turns off.

**Today in the code** [V-code, `Pill.svelte`, class `.island`]:
- Background `--island` (solid in Essential and Paper, gradient in Sunset), blur `blur(20px) saturate(145%)`, radius 24 px.
- 1 px border `--island-edge`; with the pointer near `--island-near`.
- Shadow `inset 0 1px 0 #ffffff17, 0 5px 18px var(--shadow)`.
- The window has `shadow: false`: the system shadow is off, only the CSS one remains.
- With `prefers-reduced-transparency` or `prefers-contrast: more` the background becomes `--island-solid` and
  the blur disappears.
- Inner panels: `1px solid var(--rule)` borders, no shadow. Exceptions: the
  "Approve"/"Deny" buttons (`inset 0 1px 0 #ffffff17, 0 2px 5px #0002`).
- Radii in use: 24 px (pill), 14 px (command buttons), 12 px (strip and name), 999 px
  ("Approve"/"Deny"), 6 px (`Welcome.svelte`), sharp corners in cards.

**Observation, not measured.** With the background at 96% opacity the blur behind the pill
is hardly visible. **[Not verified]** on a real desktop.

**To be decided.**
- Whether the glass must let the background show through (so opacity drops) or is a finish.
- A single set of radii.
- Whether the permission buttons keep their own shadow.
- The result of blur and transparency on macOS and Windows: **[Not verified]**; the code is
  the same, but I haven't seen it on the two systems.

## 6. Everything else removed

**Proposed rule.** Every element of the pill must say something or allow a gesture. Decorative
motion stops with "Reduce motion". A continuous animation serves only to
say that the person is needed or that something is happening.

**Today in the code** [V-code]:
- Continuous animations: the border breathing while waiting for the person (1.8 s, opacity 0.25–0.95,
  `Pill.svelte`);
  the listening microphone blinking (1 s, `steps(2)`, `PttButton.svelte`); the speech bubble and movement
  of the speaking character (0.3 s and 0.45 s in steps, `avatar.css`).
- The characters change frame in steps: `frameMs = 80` (12.5 frames per second)
  (`desktop/src/lib/pixel/avatar.ts`). Sizes: 32 px in the strip, 40 px in cards,
  60 px in details.
- "Reduce motion" (`prefers-reduced-motion`) is handled: in the pill `animation` and `transition`
  go to zero for all of `.shell`; the avatar shows the first frame and the timer doesn't start
  (`Avatar.svelte`); the permission buttons don't grow on press; `reveal`'s
  duration is 0. It applies to the pulses below too: without motion only the widths of the
  state mark remain (4, 11 and 15 px).
- Notification pulses (since 18 December 2026, `PillStrip.svelte`, `lib/desk/pulse.ts`): a node
  that becomes "completed" or "paused" pulses twice (700 ms each) on its mark and then
  stops, **without opening the pill**; a node that "needs the person" makes its mark breathe (1.8 s),
  besides the border's breathing; a "working" node doesn't pulse. Nothing pulses at the first
  load. The pulse tells of an event, not a state.
- Final answer (since 23 December 2026, `Pill.svelte`, `lib/desk/finish.ts`): when a session's main agent
  finishes, the pill's whole border lights up once in `--finish` for 2 s, **without opening the pill**, and its
  mark stays lit until the person opens that session or it works again. Subagents and intermediate steps don't
  light it. With "Reduce motion" the border is lit for the same 2 s, without fading.
- Closed after an error (since 24 December 2026, `PillStrip.svelte`, `lib/desk/closed.ts`): a triangle with an
  exclamation mark and the number of sessions, named in words for screen readers and in the tooltip. It is there to be
  read, not a request: no character, no motion, and the pill doesn't open for it. A click opens the list, where the
  reason is written out. It leaves when the errors are read.
- Present: the name under the pill, the state mark, the listening button, the chevron
  (which opens and closes). The row "Pin to top center" + "Collapse" was removed.

**Decided (18 December 2026).** What is removed from the pill and the cards, and the criterion: if it
doesn't say something that helps decide or make a gesture, it goes.
- Removed: the row "Pin to top center" / "Collapse" (the item moves to the settings); every figure
  in dollars (many people don't pay per use, the estimate was misleading); the table "What the deck
  can do", the capability chips and the sentence "this session takes no text from the deck" in cards and
  details (the table stays in the settings, `AgentsPanel`).
- Honesty about sending isn't lost: without direct send the button says "Copy to clipboard", never
  "Send", and after the click the message "Copied… paste it yourself. The draft stays here." remains.
- Added, as content: the last answer rendered as markdown in the details (a preview only if
  it is one). No session history.

**Decided (22 December 2026).** A session's panel (`Inspector.svelte`) shows one thing to do at a
time; the rest is one click away.
- Under the title a single row: folder, state and for how long (in minutes).
- When the session is waiting for you: only the request and its answers, with no orange box (the state and the
  window's border already say it). The field to write disappears, unless you are writing in it or there is a
  dictated draft; another draft leaves the row "You have a draft" with "Open".
- When it works: what it is doing and the field to write. When it has finished: the answer and the field.
- "…": bring to front, pass to, when it finishes, tell me the status.
- "Details", closed: type, duration, model, full recipient, tokens, version note.
- Always in view: a permission's command and folder, a send's outcome, the waiting message, the
  "going in circles" hint, "preview", and the recipient's full name if two open sessions have the same folder.

**Decided (22 December 2026).** The list of sessions (`SessionCard.svelte`, `AgentNode.svelte`) follows the same criterion.
- One row per session: name, folder, state and for how long. All in view, paused ones too.
- Whoever is waiting for you shows the request: for a permission what it wants to do, command, folder, buttons; for a question
  the text, and the options open with "Answer". The thin orange line on the left remains, with no background.
- Subagents that aren't waiting for you are behind a row ("2 more subagents, working").
- The row also says "may be going in circles" and "you have a draft"; the waiting message stays whole under its session.
- Removed: the Claude/Codex label (the owl and the bird say it, and the tooltip; since 24 December 2026 it is back
  before the folder while each project has its own bird, which no longer says it), the boxes, the
  role, the tool in use and the seconds, which are in the session's panel.
- With no sessions: what to do and the "New session" button.

**Decided (22 December 2026).** Settings (`SettingsPanel.svelte`, `Section.svelte`) and "Today" (`Today.svelte`,
`Summary.svelte`) follow the same criterion.
- Settings: in view the everyday choices, position, language and notifications. The rest is in closed rows that
  say how things are now: Claude Code, Codex, Dictation, Daemon and connection, "Something wrong?", Guided test.
- What isn't right stays written under the closed row: hooks to fix, untested version, shortcut or
  dictation not active, daemon stopped.
- Notifications are saved on click. Notifications and voice models don't reconnect the daemon; "Save and reconnect" does.
- "Today": a single period for everything. First who is still waiting for you, errors and finished work; the other counts in
  "More". Then the last 8 main events; a permission and its outcome are a single row.
- "All, with search" opens the full list with filters. Since when the list starts stays written.

**To be decided.**
- How many elements with continuous animation may be visible together (today: border
  breathing, mark breathing, attention dot, microphone and characters in parallel).
- Checking "Reduce motion" on a real desktop: **[Not verified]**; it is confirmed only by
  reading the code.

## How to use this document

- A change to the pill says which rule it touches and whether it changes a value in a table.
- A **to be decided** item is closed with a change to this document approved by the owner,
  not inside another PR.
- If a design reference contradicts a rule (after approval), that reference's document
  says so.
- This document doesn't replace [PRODUCT.md](PRODUCT.md) nor
  [desk-protocol.md](desk-protocol.md): it doesn't change the contract, voice or permissions.
