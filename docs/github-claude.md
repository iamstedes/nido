# Claude on GitHub: @claude

The automatic review of every PR with Claude (`claude-code-review.yml`) was removed: PRs are reviewed by
Codex, already active on the repository. One workflow remains:

| File | When it runs | What it does |
|---|---|---|
| `.github/workflows/claude.yml` | when someone with write access writes `@claude` in an issue, a comment or a review | answers, explains, reviews again or, if you ask, makes the changes and pushes them to the PR's branch |

It uses `anthropics/claude-code-action@v1` and your Claude subscription (Pro, Max, Team…),
not a pay-per-use API key.

## To do once

1. **Install the Claude GitHub App** on the `nido` repository:
   https://github.com/apps/claude, then *Configure*, then select the repository. If you already
   installed it for this cloud session, just check the repository is included.
2. **Create the token** on your computer, in the terminal:
   ```sh
   claude setup-token
   ```
   It prints a token tied to your subscription. Don't paste it into a chat or a file in the repository.
3. **Add the secret** on GitHub: *Settings → Secrets and variables → Actions → New repository
   secret*, named `CLAUDE_CODE_OAUTH_TOKEN`, with the token as its value.
4. **Get the workflow onto `main`.** It runs only from the default branch (GitHub runs comment
   workflows from `main`).

Instead of steps 1–3: in a terminal in the repository folder run `claude` and then
`/install-github-app`. It does everything itself and opens a PR with its own workflows; in that case keep
theirs or these, not both.

## How to use it

- In a PR comment: `@claude why is this a problem?`, `@claude fix point 2`,
  `@claude review again`.

## Good to know

- **Usage:** every `@claude` uses your subscription's quota.
- **Personal token:** the token is tied to whoever ran `claude setup-token`. If the repository is ever
  shared with others, an API key (`ANTHROPIC_API_KEY`) is better.
- **CI, by hand only:** Actions → `desktop` → Run workflow, choosing the branch. It runs on Linux: Go (vet,
  Desk tests, builds for macOS and Windows), desktop app (UI and Tauri core) and voice crate. Since 22
  December 2026 it no longer starts by itself on `main` and on PRs, to keep the free plan's minutes for
  the exes (`desktop-release`). So no check appears on a PR: **before merging, tests are run
  locally** (commands in [AGENTS.md](../AGENTS.md), section "Before a pull request").
  The upstream CI `ci.yml` (macOS, Windows, Flutter, firmware) is manual too: macOS minutes
  count tenfold.
- Anthropic also offers a **managed Code Review**, with no workflow, but only for Team and
  Enterprise plans.
