# Design reference: Awesome Design MD (Linear)

> **Status: a document to read when deciding, not a skill to invoke.** The repo holds no
> copy of Linear's or Apple's files: here there is only a summary and links. Copying them
> requires the owner's explicit OK (see "If a copy in the repo is wanted"). Nidō's finishing
> rules are in [DESIGN-RULES.md](../DESIGN-RULES.md), approved on 18 December 2026; the items "to decide" remain open.

## Source and license

| | |
| --- | --- |
| Repo | <https://github.com/VoltAgent/awesome-design-md> |
| Commit read | `f263c872e7ca1d41581cfee762df0017ce9018cc` |
| Read on | 18 December 2026 |
| Main file | [`design-md/linear.app/DESIGN.md`](https://github.com/VoltAgent/awesome-design-md/blob/f263c872e7ca1d41581cfee762df0017ce9018cc/design-md/linear.app/DESIGN.md), 548 lines, **read in full** |
| File not to use | [`design-md/apple/DESIGN.md`](https://github.com/VoltAgent/awesome-design-md/blob/f263c872e7ca1d41581cfee762df0017ce9018cc/design-md/apple/DESIGN.md), 562 lines, **read in part**: description, overview, "Elevation & Depth" section, index |
| Collection | 134 folders in `design-md/` (counted) |
| License | MIT, "Copyright (c) 2026 VoltAgent" (`LICENSE` file, same commit) |

**What the license covers, and what it doesn't.** The MIT is that of VoltAgent's collection. In the README,
CONTRIBUTING and LICENSE I found no statement about trademarks, graphics or
relationship with the analyzed sites (searched for "trademark", "affiliat", "brand", "legal"). So the
license **grants no right** over Linear's or Apple's trademark, logo, fonts or images.
The files describe the style of third-party products: using them as a reference for
method is fine, imitating them to the point of being mistaken for them isn't.

## What it is

One markdown file, `DESIGN.md`, per analyzed site: at the top tokens (colors, typography, radii,
spacing, components, with `version: alpha`), then text on overview, colors, typography,
layout, elevation, shapes, components, do's and don'ts, behavior at various widths.
They are analyses of public pages, not official specifications of the companies.

The collection's README recommends **putting it in the project root** so an agent reads
it. For Nidō **no**: a `DESIGN.md` in the root or in `docs/` would be read as the project's design
context, for example by Impeccable, which uses it to check fonts, colors,
radii and text sizes (see [impeccable.md](impeccable.md)). For the same reason this
document isn't called `DESIGN.md`.

## Why Linear, and what it really is

Main reference for the **cleanliness and restraint** of a dark, discreet window, for these
reasons, all from the file read:

- dark theme, stepped surfaces (`canvas`, `surface-1` … `surface-4`) with 1 px borders
  (`hairline`): hierarchy is in the steps and borders, not in shadows ("resists drop shadows
  on dark almost entirely");
- **a single accent** used sparingly (brand, main action, focus ring, links);
- a light line on the top edge of "raised" panels;
- Inter indicated as a free substitute for the proprietary font;
- a 4 px grid and a radius scale with few steps.

**Careful: it describes Linear's marketing site, not its app.** The analyzed pages are
home, `/intake`, `/pricing`, `/contact/sales`, `/build`. The file itself admits, among its limits,
that the app's rich palette (priorities, labels) isn't documented, and that field error
states are missing. Linear's "app restraint" isn't in this file. It doesn't describe
motion or transitions either (no occurrence of "animation", "transition", "motion", "duration",
"easing" or "spring").

## What we take and what we don't

| Idea in the file | In Nidō | Where it falls in DESIGN-RULES |
| --- | --- | --- |
| Hierarchy with surface steps and 1 px borders, not shadows | **To consider** for internal panels. Nidō already makes them flat with `1px solid var(--rule)` | 5 · Shadow and glass |
| A single, scarce accent | **To discuss.** Nidō has orange and a fixed blue for "Allow" | 3 · Color per state |
| A single focus ring (2 px, accent tint at 50%) | **To consider.** Nidō has two different ones | 3 |
| Light line on the top edge of panels | Already there: `inset 0 1px 0 #ffffff17` in `.island` | 5 |
| Radius scale with few steps (4, 6, 8, 12, 16; 24 "rare") | **To consider.** Nidō has 24, 14, 12, 999 and 6 px | 5 |
| Linear's colors (lavender `#5e6ad2`, background `#010102`) | **No.** They are its brand; Nidō has its own (`app.css`) | — |
| Linear's fonts | **No.** Proprietary; Nidō uses Inter and Share Tech Mono, already OFL licensed | — |
| "No second color with a meaning" | **No, as a rule.** Nidō needs state colors (working, needs the user, error). The file has only one (success green), and says the app uses more without describing them | 3 |
| "No shadows" | **To decide.** The pill is a transparent window without a system shadow: today the shadow is in CSS | 5 |
| "Don't pill-round buttons" | **To decide.** "Allow" and "Deny" are pill-shaped (999 px) | 5 |
| Layout, product screens, pricing, hero, wide margins, 40–44 px touch targets | **No.** They are choices of a marketing page | — |

They aren't values to copy: the file says how Linear reasons, and Nidō must decide its own
in DESIGN-RULES.

## Why not Apple

`design-md/apple/DESIGN.md` describes a **photographic** marketing site: full-width
sections alternating light and dark backgrounds, with the product photo as the protagonist. The
file's description says "no shadows on chrome, only the one signature drop-shadow under product
imagery", and the elevation section confirms: **a single shadow in the whole system, applied to
photos**, never to cards or buttons. The only blurred background is on the site's fixed bars, on an
80% light ground. There is no dark glass pill floating over a desktop.

For **materials** (glass, blur, depth, reduced motion) the reference is the
`apple-design` skill, described in [apple-design.md](apple-design.md).

## When to read it

- When deciding radii, internal panel surfaces, borders, focus ring or use of
  the accent, and a restrained idea to compare with is needed.
- Once, to get oriented, before approving the DESIGN-RULES rules that touch those points.

## When NOT to use it

- For **motion and transitions**: the file doesn't talk about them.
- For **glass and blur**: there is no surface like the pill. See apple-design.
- For the **Pixel characters**, voice, permissions or logic: outside its field.
- As a **model to reproduce**: don't copy Linear's colors, fonts, proportions or layout.
  Nidō has its own identity (PRODUCT.md: dark glass, Pixel characters, orange owl).
- As a file to put in the root or in `docs/` under the name `DESIGN.md`.

## Where it disagrees with Nidō's rules

DESIGN-RULES is approved (18 December 2026) and these points touch items **to decide**: they aren't
violations, they are differences to resolve there.

1. **Accent.** The file forbids a second chromatic accent (it cites orange, pink and green). Nidō has
   the orange of the "needs the user" state and of the Claude owl, plus the fixed blue of "Allow".
   It matches the inconsistencies already noted at point 3 of DESIGN-RULES.
2. **Shadow.** The file prefers not to have shadows; the pill has one (`0 5px 18px #040a1838`).
   Point 5.
3. **Radii and buttons.** The file keeps buttons at 8 px and says "don't pill-round CTAs"; Nidō has
   pill buttons. Point 5.
4. **Black.** The file says not to use `#000000` as background; Nidō uses `#040508` for the pill and
   `#0A0A0A` for the terminal (`--term`): no conflict.

## If a copy in the repo is wanted

**Not done.** The owner's explicit OK is needed, because the file describes the style of a
third-party product. If it came, the proposal is a file in `docs/design-references/` with a name that
isn't `DESIGN.md` (for the reasons above), the collection's MIT license next to it, and a note saying
that brand and graphics aren't covered. The original file stays linked at the commit read.

## Verified and not verified

| | |
| --- | --- |
| Verified | repo, license and commit; existence and path of the two files; number of folders (134); `linear.app/DESIGN.md` read in full; the cited excerpts of `apple/DESIGN.md`; absence of trademark statements in the three license and README files; the Nidō values cited (read in `desktop/src/`) |
| Not verified | the `apple/DESIGN.md` file line by line; the `getdesign.md` site, where the README of Linear's folder says it moved the details; whether the files reflect Linear's site of today; the check command `npx @google/design.md lint` cited in the file; any effect of these references on the running pill |
