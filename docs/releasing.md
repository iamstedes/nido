# Releasing

## The desktop app (Windows and macOS)

This is the current app (`desktop/`). Its releases have their own tags, `desktop-vX.Y.Z`, and their own workflow,
`.github/workflows/desktop-release.yml`. It is the only release workflow.

1. For a new version, write the same `X.Y.Z` in the app's files and merge that to `main`. For another trial of
   the same version, skip this step: only the tag changes (`-fledgling.2`).

   ```bash
   cd desktop
   npm version 0.2.0 --no-git-tag-version   # package.json and package-lock.json
   # by hand: "version" in src-tauri/tauri.conf.json, version in src-tauri/Cargo.toml, then:
   (cd src-tauri && cargo update -p nido)   # Cargo.lock
   npm run licenses                         # the libraries' licences, if any changed
   python3 ../.github/scripts/desktop_release.py check
   ```

   Write what changes for the person in `docs/releases/X.Y.Z.md`: it opens the release's notes.

2. Tag the commit on `main` and push the tag. Every tag has a name after the version, in lower case and to do with
   birds: 0.1.0 is Hatchling, 0.1.1 Fledgling. The release's title is `Nidō 0.1.1 “Fledgling”`.
   `git tag desktop-v0.1.1-fledgling && git push origin desktop-v0.1.1-fledgling`, or on GitHub: **Releases → Draft a new
   release**, the new tag on `main`, the title, no text, **Set as a pre-release**, **Publish release**. The workflow
   fills in the text and the files.
3. When the run is done, download `Nido_<v>_x64-setup.exe` from the release and go through
   [windows-prove.md](windows-prove.md). On a Mac take `Nido_<v>_macos-apple-silicon.dmg` or
   `Nido_<v>_macos-intel.dmg`. The release has `SHA256SUMS` and notes with the commit and what was not
   tried.
4. Every release starts as a pre-release. Once it has been tried, take the mark off:
   `gh release edit desktop-v0.1.1-fledgling --prerelease=false --latest=false`.
5. Point the README's download links at the new files. The public page takes its links and its version from there and
   is published again by itself, but "Where it has been tried" in `site/index.html` is changed by hand.

If the versions disagree, a test fails, the installer doesn't install on the runner or the Mac app doesn't stay
open, nothing is published. A
release that already has files is never overwritten: use a new tag. **Run workflow** on a branch does
the same tests and build and leaves the installers in the run for 7 days, without a release.

- **Dictation.** The recommended installer has none. To add `Nido_<v>_x64-dettatura-setup.exe`, set the
  repository variable `DESKTOP_DETTATURA` to `si` before tagging, or tick the box in **Run workflow**. If only
  that build fails, the release goes out without it. Voice models are not in the installer: the app
  downloads them when the person asks (Settings → Dictation) and keeps only a file whose hash is the one in the code.
- **Signing** is optional, with the two secrets named in the workflow (`packaging/windows/sign.ps1`). Never run: there is no certificate.
- **macOS.** Two disk images, each built and started on its own kind of Mac, without dictation. The app has only an
  ad-hoc signature and is not notarized, because there is no Apple certificate: at first start macOS blocks it until
  the person allows it in System Settings → Privacy & Security. The minimum, macOS 13, is what Go 1.27 asks for: raise
  `minimumSystemVersion` in `tauri.conf.json` when a newer Go asks for more. macOS 13 itself hasn't been tried.
- **Minutes, estimated and not measured:** about 10–15 on Linux and 15–25 on Windows per run, about 0.20–0.35 USD
  at 0.006 and 0.010 USD a minute; dictation adds about 15–25 Windows minutes. If the Linux tests fail, Windows
  and macOS don't start. macOS isn't in the estimate: in a private repository its minutes cost much more. Standard
  runners are free in a public one.

On 22 December 2026 the workflow was started on `main` for the first time and stopped before its first step: GitHub
refused the job because of the account's billing (failed payment or spending limit). On 23 December 2026, with the
repository public, a run on `main` (`8d194c5`) without a release passed: tests on Linux, the installer installed and
removed on Windows, both Mac apps opened and started. The Apple Silicon job was cancelled once because GitHub had no
free runner, and passed when run again. The first pre-release is `desktop-v0.1.0-hatchling`, from the same commit.

### Building the installer on Linux, without GitHub

Tried on 22 December 2026 on Ubuntu 24.04, without dictation: the installer builds and holds the app and `agentctl`
from the commit. It was not run on Windows. Needs `nsis`, `clang`, `lld`, `llvm`, about 1.5 GB for Microsoft's
libraries, and accepting their licence (`XWIN_ACCEPT_LICENSE`).

```bash
rustup target add x86_64-pc-windows-msvc && cargo install cargo-xwin --locked
cd desktop && npm ci && npm run sidecar -- --target x86_64-pc-windows-msvc
XWIN_ACCEPT_LICENSE=1 npm run tauri build -- --ci --runner cargo-xwin --target x86_64-pc-windows-msvc --bundles nsis -- --locked
```
