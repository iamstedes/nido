# Design reference: apple-design

> **Status: a reference to read, not a rule.** Nidō doesn't copy the skill into the repo and doesn't
> install it for anyone. Nidō's finishing rules are in [DESIGN-RULES.md](../DESIGN-RULES.md)
> (approved on 18 December 2026; the items "to decide" remain open).

## Source and license

| | |
| --- | --- |
| Repo | <https://github.com/emilkowalski/skills> |
| File | `skills/apple-design/SKILL.md` (a single file, 291 lines, 17 sections) |
| Commit read | `82d613b20ae1ef6e8c1951232d8f8edabf784f95` |
| Read on | 18 December 2026, in full |
| License | MIT, "Copyright (c) 2026 Emil Kowalski" (the repo's `LICENSE` file, same commit) |

The license covers the skill's text. If one day the file is copied into the repo, it must be copied with the
license next to it. For now it isn't copied.

## What it is

A skill for agents (Claude Code and the like) that collects, for the web, Apple's principles of interface and
"fluid" motion. The file declares as sources the WWDC talks: *Designing Fluid
Interfaces* (2018), *The Details of UI Typography* (2020), *Designing Audio-Haptic Experiences* and
*Principles of Great Design* (indicated by the file as WWDC 2026). **I didn't verify the talks**: I
only read how the skill summarizes them.

From the file read: it doesn't download or cite the Human Interface Guidelines pages. The only external
link is to the author's examples page. The sections are: instant response, direct
manipulation, interruptibility, springs, velocity handoff, momentum projection,
spatial coherence, hinting in the direction of the gesture, rubber-banding, gesture details,
frame fluidity, materials and depth, multimodal feedback, reduced motion,
typography, eight design principles, process.

The text is written for web pages and uses the Motion library (`motion`, `framer-motion`) in its
examples. **Nidō doesn't depend on that library**: `desktop/package.json` has Svelte 5 and Tauri's
APIs, not Motion. The examples need translating, and I don't add dependencies in this PR.

## What it is for in Nidō

It helps decide, by hand, three things about the pill: motion, glass, reduced motion.

| Skill section | Where it touches Nidō | Rule in DESIGN-RULES |
| --- | --- | --- |
| §4 Springs (damping 1.0 by default; bounce only if the gesture had momentum) | opening and closing of the pill (`reveal` in `Pill.svelte`), character enlargement (`PillStrip.svelte`) | 1 · Springs instead of curves; 2 · Durations |
| §3 Interruptibility (start from the on-screen value; never block input) | `reveal` reverses in place; PRODUCT.md asks closing to leave the center still | 4 · Nothing moves |
| §7 Spatial coherence (leave the way you came; anchored origin) | the panel is born top center (`transform-origin: top center`) | 4 |
| §12 Materials and depth (glass as a layer, never two light glasses stacked, the material "materializes") | `.island` in `Pill.svelte`: blur, background, shadow | 5 · Shadow and glass |
| §14 Reduced motion, transparency and contrast | `prefers-reduced-motion`, `prefers-reduced-transparency`, `prefers-contrast` already handled in `Pill.svelte` | 5 and 6 |
| §13 Feedback and §16 "Simplicity", "Craft" | general use to judge what to remove | 6 · Everything else removed |

## When to use it

- When deciding **how** a pill surface moves or renders: opening, closing,
  enlargement, panels, glass.
- When reviewing a change to the glass or reduced motion.
- As a list of questions to ask before choosing a number. The skill also gives values (for
  example response 0.3–0.4 s, damping 1.0), but **they are Apple's values for touch
  gestures**: for Nidō they are to be decided in DESIGN-RULES, not copied from here.

## When NOT to use it

- **Gestures, dragging, momentum, rubber-banding** (§2, §5, §6, §9, §10). The pill is used with
  the mouse and the window moves with Tauri's drag region
  (`data-tauri-drag-region`, only when not locked at center). There's no gesture to track 1:1.
- **The Pixel characters.** They change frame in steps (`frameMs = 80`), by choice. The skill's springs and
  fluidity don't apply. For poses, Pixelcore applies (see `AGENTS.md`).
- **Typography** (§15). Nidō uses Inter and Share Tech Mono with fixed pixel sizes; the skill
  asks for `rem` units and the system font. It's a product choice, not a mistake.
- **Product principles** (§16). Nidō's interaction rules are in
  [PRODUCT.md](../PRODUCT.md) (for example: "no action changes recipient while the user is
  choosing it"). If the skill says otherwise, PRODUCT.md applies.
- **Voice, sessions, permissions.** Nothing to do with it: it mustn't be used to decide about those.
- In sessions on daemon, protocol or voice it isn't needed: the skill starts by itself only if the
  request matches its description, but it's better not to invoke it there.

## Where it disagrees with Nidō's rules

DESIGN-RULES is approved (18 December 2026) but the points touched here are all items **to decide**: until
they are decided, these aren't violations, they are differences to resolve there. None has been seen on a real desktop; they come from comparing the two texts.

1. **Bounce without a gesture.** The skill: bounce only after a gesture with momentum, "a menu that fades in
   and bounces feels wrong". Nidō: the character's enlargement on mouse hover
   uses `cubic-bezier(.2,1.42,.4,1)` (goes above 1) without any momentum gesture.
   Touches rule 1.
2. **Reduced motion.** The skill: replace with short fades, "it doesn't mean no
   feedback". Nidō: with `prefers-reduced-motion` every animation and transition of the pill goes to
   zero and `reveal` lasts 0 ms. Touches rule 6.
3. **Slow oscillations.** The skill: avoid slow, repeated oscillations near 0.2 Hz. Nidō:
   `breathe` lasts 1.8 s with `alternate`, so a 3.6 s cycle (about 0.28 Hz). It is close to the
   threshold. Touches rule 6.
4. **The glass "materializes".** The skill: animate blur and scale together. Nidō: `reveal`
   animates opacity and a 10 px slide, not the blur. It isn't a contradiction: it is a
   difference to decide in rule 5.

## How to install it, if wanted

**Nothing is installed in this PR.** There are three routes; the choice is the owner's.
The single-skill command is copied from the CLI's `--help` guide (`skills`), I didn't run it.
The source repo's README describes the other two.

| Route | Command | Pros | Cons |
| --- | --- | --- | --- |
| **A. apple-design only, copied** (recommended) | `npx skills@latest add emilkowalski/skills --skill apple-design --agent claude-code --copy` | just one skill of 23; the file stays a copy frozen at install time; same scheme as Pixelcore in `AGENTS.md` | no automatic updates; the file refers to `../animation-performance/SKILL.md`, which isn't copied |
| **B. The whole repo or the plugin** | `npx skills@latest add emilkowalski/skills`, or in Claude Code `/plugin marketplace add emilkowalski/skills` and `/plugin install emil@emilkowalski` | updates, and the `animation-performance` skill reachable | 23 skills, many off topic (React Native, the Sonner toast library, `mobile-native`); with the plugin names become `/emil:...` |
| **C. Read it without installing** | open `SKILL.md` at the commit above, or `npx skills use emilkowalski/skills@apple-design` | nothing to install | doesn't start by itself when needed |

To know before choosing A or B:
- By default the CLI installs into the project and may write a lock file (`skills-lock.json`) and
  send a telemetry event. The `--no-lockfile`, `--no-telemetry` and `--gitignore` options
  exist (from `--help`). **I haven't verified which files it actually creates** because I didn't run it.
- If installed, the skill starts by itself when a request matches its description (gestures,
  springs, glass, reduced motion). The file doesn't say how to invoke it by hand: the README only says
  that plugin skills have the `/emil:` prefix. `/apple-design` on its own **isn't verified**.
- Without a request, the skill answers with a single welcome sentence (§ "Initial Response").
- **Don't use variants that download Apple's HIG pages.** This one doesn't.

## Verified and not verified

| | |
| --- | --- |
| Verified | repo, license, commit and file path (cloned and read on 18 December 2026); the repo's 23 skills (`--list`, without installing); the CLI options (`--help`); the skill's sections (read in full); the Nidō values cited (read in `desktop/src/`) |
| Not verified | the WWDC talks; the effect of installing the skill in a real project; the `/apple-design` invocation; what the CLI writes in the repo; any effect of the skill on the running pill |
