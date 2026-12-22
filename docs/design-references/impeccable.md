# Design reference: Impeccable

> **Status: a reference for the final pass before a release. It isn't part of everyday
> work.** Nidō doesn't install Impeccable for anyone. Nidō's finishing rules are in
> [DESIGN-RULES.md](../DESIGN-RULES.md) (approved on 18 December 2026; the items "to decide" remain open).

## Source and license

| | |
| --- | --- |
| Repo | <https://github.com/pbakaus/impeccable> |
| Commit read | `e27f603ee6259fd7a7bc1429b9006a1bb3f16bca` (README read for the parts on commands, detector and installation, not line by line) |
| CLI tried | `impeccable` 4.13.16, from `npx` |
| Documentation | pages on `impeccable.style/docs`: *Automatic design checks*, *Run a detector scan*, *Context files*, *Configuration & ignores* |
| Read and tried on | 18 December 2026 |
| License | Apache-2.0 (the repo's `LICENSE` file, same commit) |

No Impeccable file is copied into the repo. With Apache-2.0, if one day code or
text were copied, license and notices must be kept.

## What it is

A set of commands for agents (`/impeccable …`, in Codex `$impeccable …`) to review and
polish web interfaces, plus a terminal detector (`impeccable detect`) with fixed rules,
with no model and no API key. According to the README: 24 commands and 63 rules.

The commands useful to Nidō are the review and closing ones:

| Command | What it does (from the README) |
| --- | --- |
| `/impeccable critique <target>` | usability review with a score, with the things to fix in order |
| `/impeccable audit <target>` | technical report on accessibility, performance, themes and responsiveness, with levels from P0 (blocking) to P3 (polish) |
| `/impeccable polish <target>` | last pass before release |
| `npx impeccable detect <path or URL>` | only the detector, **works without an agent** |

The README recommends narrow targets: a single component reviewed up close yields more than a
whole page.

## What it is for in Nidō

As a last check before a release, on two things: a second opinion on the pill (`critique`,
`audit`, `polish`) and the scan for known signals (`detect`). It decides nothing: it flags. What
changes is set by DESIGN-RULES.

## When to use it

- Once, at the end of the work, before a release, on one component at a time (for example
  `desktop/src/components/Pill.svelte`).
- `detect` when a mechanical check is enough and no agent is needed.

## When NOT to use it

- **In everyday work.** For this the automatic hook stays off (below).
- **`init` and `document`.** They write `PRODUCT.md` and `DESIGN.md` (see "Product context").
- **The commands that change the style** (`bolder`, `colorize`, `overdrive`, `delight`, `typeset`…)
  and **`live`**. They change identity and code; `live` modifies the source and rewrites what is accepted.
  Nidō's identity is in PRODUCT.md and DESIGN-RULES, not in another skill's hand.
- **The Pixel characters, voice, permissions and native controls.** Outside its field.

## How to launch it, when needed

Commands checked against the README and the `--help` guide and tried on 18 December 2026 (section
"What I tried" for results).

```bash
# Detector only: no agent, no installation in the repo
npx impeccable detect desktop/src/              # sources
npx impeccable detect desktop/src/components/Pill.svelte   # one file
npx impeccable detect --viewport 400x600 http://localhost:5173   # rendered page

# With an agent, after an installation chosen by the owner
/impeccable critique <a component>
/impeccable audit <a component>
/impeccable polish <a component>
```

- Nidō's dev server is Vite's: `npm run dev` from `desktop/`, port 5173 by default.
- For the rendered page the detector uses an installed Chrome or Edge. In the Linux container where I tried it I pointed
  at the installed Chromium with `CHROME_PATH`; without it I didn't try.
- Exit codes: `0` no primary problem, `2` there are findings, `1` a target wasn't
  analyzed. `--json` for use in scripts, `--quiet` for just the count, `--no-advisory`
  to hide advisories.
- `--viewport` exists (documented); Nidō's window starts at 400 × 600, the detector uses
  1280 × 800 unless told otherwise. With `400x600` **I didn't try**.

## The automatic hook: how to say no

The README says of its installer: "Accept the hook. Say yes". **For Nidō the answer is no.** The hook
analyzes every interface file at every change by the agent (official documentation: `PostToolUse`
and `Stop` hooks; in project installations they go in `.claude/settings.local.json`).

| Situation | What to do |
| --- | --- |
| First installation | `npx impeccable install --no-hooks` |
| Update | `npx impeccable update --no-hooks` |
| Already installed with the hook | `/impeccable hooks status`, then `/impeccable hooks off` |
| A single process | environment variable `IMPECCABLE_HOOK_DISABLED` (the documentation says it takes precedence over configuration) |

- Turning the hook off does **not** turn off manual `detect`, which remains available.
- **Installation as a plugin** (`/plugin marketplace add pbakaus/impeccable`, from the README): the
  documentation says plugins "can bring their own hooks". Whether the hook really starts that
  way **I haven't verified**. After an installation, check with `/hooks` in Claude Code.
- **What the installer writes into the repo** (skill folders, `.impeccable/…`, Claude Code
  settings) **I haven't verified**: I didn't run it. Choose the installation type
  (project or global) and look at `git status` before committing.
- Telemetry: `npx impeccable telemetry status` answered "not set yet. Nothing is sent until
  you answer … or run telemetry on/off". To turn it off in advance: `npx impeccable telemetry off`.
  The privacy page **I haven't read**.

## Product context: `PRODUCT.md`

**Don't launch `/impeccable init` and don't create `PRODUCT.md` in the root.**

Before adding `.agents/context/PRODUCT.md`, tried in a temporary folder with a
copy of `docs/PRODUCT.md`: `npx impeccable context` chose `docs/PRODUCT.md` as product context (`"productPath":"docs/PRODUCT.md"`). The
documentation lists where it looks, in order: root, `.agents/context/`, `docs/`; it uses the first
folder that contains a context. So:

- Without the new file, Impeccable would read Nidō's roadmap as if it were its `PRODUCT.md`. It isn't in the format
  it expects (audience, goals, `## Platform`) and without `## Platform` it assumes "web".
- `/impeccable init` **writes** that file. I don't know whether it would update `docs/PRODUCT.md` or create
  a new one in the root (which would take precedence). In neither case should it be done.
- A `DESIGN.md` in the root or in `docs/` would be used by the detector to check fonts,
  colors, radii and text sizes. That is why `docs/DESIGN-RULES.md` has a different name and the note
  on Awesome Design MD won't be called `DESIGN.md`.

**Decided by the owner on 18 December 2026:** the context for Impeccable is in
[`.agents/context/PRODUCT.md`](../../.agents/context/PRODUCT.md), a short file (audience, goals,
what the interface is, constraints, brand commitments, terms, and `## Platform` with value `web`: the
documentation lists only `web`, `ios`, `android`, `adaptive`, and the interface is a page in
a Tauri window). It comes before `docs/` in the search order, so `docs/PRODUCT.md` is no longer
used by Impeccable.

- The file derives from `docs/PRODUCT.md`, `AGENTS.md` and DESIGN-RULES and says it has no news about the
  state of the work, so it doesn't age. If it disagrees with `docs/PRODUCT.md`, the latter applies.
- **Tried** in a temporary folder with a copy of both files: `npx impeccable context`
  now resolves `".agents/context/PRODUCT.md"` with `"platform":"web"`.
- Only Impeccable reads the file. I haven't added it to anything else and don't use it as a product source.
- Otherwise the ban on `init` still holds (it could rewrite it or create one in the root,
  which would take precedence), and on `document`.

## Limits

- **It is designed for web pages.** A Tauri window is a page inside a native window.
- **`.svelte` files only get regular-expression rules.** The scan's warning says
  the results are "an undercount, not a clean bill of health". The documentation suggests
  treating `.svelte` as HTML with `detector.extensions` in `.impeccable/config.json`: I didn't
  do it, because it writes into the repo.
- **Some checks run only on the rendered page:** contrast and small text. That is why
  you point at the dev server (`http://localhost:5173`).
- **What a scan of the dev server doesn't cover in a native window** (from comparing with what
  Nidō is; none measured):
  - the window itself: transparent, always on top, borderless, with the drag
    region (`desktop/src-tauri/tauri.conf.json`);
  - the glass over the desktop's real background: in the browser the page sits over nothing, so
    contrast and readability on the glass can't be judged;
  - the rendering engine: the detector uses Chrome or Edge; Nidō runs on WebKitGTK, WKWebView or
    WebView2, depending on the system;
  - window resizing (`fit`) and behavior on Linux/X11, macOS and Windows;
  - states that need an action (open panel, permission, voice draft, mouse
    hover): the scan looks at the loaded page. I don't know if it can drive it.
- **The rules are generic** (too common fonts, gradients, cards inside cards). They are
  signals, not verdicts.
- `critique`, `audit` and `polish` are commands for the agent: I haven't tried their judgments.

## What I tried

A **copy** of `desktop/src/` and `desktop/` in a temporary folder outside the repo, on 18
December 2026, with `impeccable` 4.13.16. The repo wasn't modified; the working folder,
after the source scan, contained only `src/` (checked with `ls -a`).

| Scan | Result |
| --- | --- |
| `detect src/` (52 files, regular expressions only) | 1 finding: `overused-font`, line 4 of `app.css` (Inter). 1 advisory: `bounce-easing`, `PillStrip.svelte` line 69 (`cubic-bezier(.2, 1.42, .4, 1)`). |
| `detect http://127.0.0.1:5173` (Vite dev server, Chromium with `CHROME_PATH`, 1280 × 800) | 1 finding: `tiny-text`, "11px body text". Exit code 2. |

How to read them:
- **Inter** is Nidō's interface font, shipped with an OFL license
  (`desktop/src/assets/fonts/`). It is an existing choice. If kept, the documentation indicates
  `npx impeccable ignores add-value overused-font Inter --reason "…"`; **it writes to
  `.impeccable/config.json`** (shared) or with `--local` to `config.local.json`. I didn't run it.
- **The bounce advisory** matches point 1 of DESIGN-RULES (the only curve with
  overshoot above 1). No correction in this PR.
- **11 px**: Nidō uses 11–14 px sizes. DESIGN-RULES has no rule on small text: to
  be decided whether one is needed.
- On this page I don't know which pill states were visible: I didn't look at the browser
  screen, only at the detector's output.

## Where it disagrees with Nidō's rules

DESIGN-RULES is approved (18 December 2026) and these points touch items **to decide**: they aren't
violations, they are differences to resolve there.

1. `tiny-text` suggests at least 14 px; Nidō uses 11–14 px. DESIGN-RULES doesn't decide.
2. `bounce-easing` recommends exponential curves; PRODUCT.md says "short spring motion". Neither
   exponential curve nor spring is decided in DESIGN-RULES (point 1).
3. `overused-font` flags Inter; Nidō uses it by choice.

## Verified and not verified

| | |
| --- | --- |
| Verified | repo, license and commit; `detect`, `--viewport`, `--json` commands, exit codes, `--no-hooks`, `hooks off`, `PRODUCT.md` search order (on the documentation pages and with `context` in a temporary folder, with and without `.agents/context/PRODUCT.md`); the two results in the table (run) |
| Not verified | the installation (what it writes, with or without `--no-hooks`); the plugin's hook; `critique`, `audit`, `polish` on Nidō; `--viewport 400x600`; the scan with Chrome or Edge on macOS and Windows; privacy; what `init` would do; any behavior on the real Tauri window |
