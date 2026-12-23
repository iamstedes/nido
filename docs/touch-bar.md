# Nidō on the Touch Bar

For the MacBook Pros that have one (2016 to 2022). On every other computer the module does nothing and its
setting isn't shown.

## What it shows

| Part | Width | Content |
| --- | --- | --- |
| State | 461 pt | the bird in the pose of the state, still; the session's name; one line in the state's colour |
| Answers | 216 pt | **Approve** and **Deny**, 104 × 30 pt each, while a permission is open; otherwise how many sessions are open |

- **Which agent:** an open permission first (the one of the agent open in the pill, else the oldest), then the agent
  open in the pill, then who waits, who works or has just finished, and the most recent. Among equals it doesn't change.
- **Colours:** those of the pill's theme. The bar is always black, so Paper uses Essential's.
- **No motion:** the bird is the first frame of its pose. Buttons and count share one place, so nothing moves.
- **Not there:** tokens and time of the day (the contract has only totals per session, and history is in memory),
  dollars (removed on 18 December 2026), questions' options, slash commands.

## How an answer leaves

The bar only draws. `touch-bar.ts` decides the content from the same tree as the pill. A touch goes back to the page with
the id of the request it was drawn for, and leaves by `store.decide`, as from the pill's buttons:
`decide_permission`, then `POST /desk/v1/permissions/{id}`. A touch is ignored, and the bar says so, in the first 400 ms
after the request arrives or Nidō takes the focus. If the request closed in the meantime nothing is sent.

## The limit of the public API

macOS shows an app's `NSTouchBar` **only while that app has the focus**. When a permission arrives while the person is
writing in VS Code the bar is still VS Code's: a click on the pill brings Nidō's.
Keeping it there all the time takes undocumented calls (`DFRFoundation`, `presentSystemModalTouchBar`). They are **not** used.

While a text field of Nidō has the focus, WebKit's bar (emoji and suggestions) takes the place of this one.

## The code

- `desktop/src/lib/desk/touch-bar.ts`: which agent, which words, which colours. `TouchBar.svelte` keeps the bar in step.
- `desktop/src-tauri/src/touch_bar/`: the models that have one, and the AppKit views. It is Rust over `objc2-app-kit`, already
  used for the window: no Swift, no new package in the lock file.
- Settings → "Touch Bar" turns it off (`touchBar` in `settings.json`, on at the start).

## Tested

On a MacBook Pro 16" 2019 (`MacBookPro16,1`), macOS 26.7.5, 23 December 2026, with a **separate test program** that has the same
views and widths over a `WKWebView`, not with Nidō:

| Measure | Result |
| --- | --- |
| Room for an app next to the Control Strip | 685 × 30 pt (1370 × 60 px of 2008) |
| State + gap + answers | 461 + 8 + 216 = 685 pt, both buttons whole |
| Window visible without the focus, or a non-activating panel | the bar stays empty |
| A button of the page with the focus | the bar stays |
| A text field of the page with the focus | WebKit's bar replaces it |
| State wider than the room | the buttons end up off the edge: hence the fixed widths |

The same day, on the same Mac, with **Nidō itself** (debug build of `1445777`) on the fake daemon (`desk-mock`), 36 captures of the
bar over three and a half minutes: working, permission with both buttons whole, question, done and paused, for the session and its
subagents. The bar follows the agent open in the pill. Three permissions were approved 2 to 3 seconds after they arrived: the
history has them as `allowed`, and the maintainer reports having touched the bar (the history doesn't say from where).

![Working](../desktop/docs/screenshots/touch-bar/working.png)
![Permission](../desktop/docs/screenshots/touch-bar/permission.png)
![Done](../desktop/docs/screenshots/touch-bar/done.png)

Not tested: Deny, an error, the switch in the settings, a real Claude Code session, the other models.
