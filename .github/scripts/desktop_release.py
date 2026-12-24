#!/usr/bin/env python3
"""Desktop app releases (desktop-v*): the version check and the release notes.

    desktop_release.py check [--tag desktop-v0.2.0-prova.1]
    desktop_release.py notes --tag TAG --commit SHA --repo OWNER/NAME --dir dist

check prints the release's version, or fails with every file that disagrees.
The files hold X.Y.Z; only the tag carries a suffix (-prova.1), so two trials of
the same version need no commit in between. Used by
.github/workflows/desktop-release.yml. Standard library only.
"""
import argparse
import json
import re
import sys
import tomllib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
VERSION = re.compile(r"(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*)){2}")
TAG = re.compile(rf"desktop-v(?P<base>{VERSION.pattern})(?P<suffix>-[0-9A-Za-z]+(?:\.[0-9A-Za-z]+)*)?")


def versions(root):
    """Every place the app's version is written, as {place: version}."""
    desktop = root / "desktop"
    tauri = desktop / "src-tauri"
    lock = json.loads((desktop / "package-lock.json").read_text("utf-8"))
    cargo_lock = tomllib.loads((tauri / "Cargo.lock").read_text("utf-8"))
    found = {
        "desktop/package.json": json.loads((desktop / "package.json").read_text("utf-8")).get("version"),
        "desktop/package-lock.json": lock.get("version"),
        'desktop/package-lock.json (packages[""])': lock["packages"][""].get("version"),
        "desktop/src-tauri/Cargo.toml": tomllib.loads((tauri / "Cargo.toml").read_text("utf-8"))["package"].get("version"),
        "desktop/src-tauri/Cargo.lock (nido)": next(
            (p["version"] for p in cargo_lock["package"] if p["name"] == "nido"), None),
        "desktop/src-tauri/tauri.conf.json": json.loads((tauri / "tauri.conf.json").read_text("utf-8")).get("version"),
    }
    # A per-platform file may override the version: it must not disagree either.
    for path in sorted(tauri.glob("tauri.*.conf.json")):
        conf = json.loads(path.read_text("utf-8"))
        if "version" in conf:
            found[f"desktop/src-tauri/{path.name}"] = conf["version"]
    return found


def check(root, tag=None):
    """The release's version (the tag's, suffix included); ValueError if anything disagrees."""
    found = versions(root)
    if tag:
        m = TAG.fullmatch(tag)
        if not m:
            raise ValueError(f"tag {tag!r}: expected desktop-vX.Y.Z or desktop-vX.Y.Z-suffix")
        want, version, source = m["base"], m["base"] + (m["suffix"] or ""), f"tag {tag}"
    else:
        source = "desktop/src-tauri/tauri.conf.json"
        want = version = found[source]
        if not isinstance(want, str) or not VERSION.fullmatch(want):
            raise ValueError(f"{source}: version {want!r} is not X.Y.Z")
    wrong = [f"  {place}: {v}" for place, v in found.items() if v != want]
    if wrong:
        raise ValueError(f"{source} says {want}, but:\n" + "\n".join(wrong))
    return version


def notes(root, tag, commit, repo, directory):
    version = check(root, tag)
    base = f"https://github.com/{repo}"
    recommended = f"Nido_{version}_x64-setup.exe"
    dictation = f"Nido_{version}_x64-dettatura-setup.exe"
    intel = f"Nido_{version}_macos-intel.dmg"
    silicon = f"Nido_{version}_macos-apple-silicon.dmg"
    for name in (recommended, intel, silicon):
        if not (Path(directory) / name).is_file():
            raise ValueError(f"{name} is missing from {directory}")
    # What changed for the person, by hand: docs/releases/X.Y.Z.md. Without it the notes say only what the files are.
    written = root / "docs" / "releases" / f"{TAG.fullmatch(tag)['base']}.md"
    whats_new = [written.read_text("utf-8").strip(), "", "## Files", ""] if written.is_file() else []
    lines = [
        "Test build of Nidō for Windows 11 (x64) and macOS.",
        "",
        *whats_new,
        f"- **Windows: `{recommended}`**, the recommended installer, without dictation.",
    ]
    if (Path(directory) / dictation).is_file():
        lines.append(f"- `{dictation}`: as above, with dictation. The speech model is not included: "
                     "it is downloaded at first use and kept only if its hash is the one pinned in the code.")
    lines += [
        f"- **Mac with Apple Silicon (M1 or later): `{silicon}`**, without dictation.",
        f"- **Mac with Intel: `{intel}`**, without dictation.",
        "- `SHA256SUMS`: the files' checksums. In PowerShell: "
        f"`Get-FileHash {recommended}`; on a Mac: `shasum -a 256 {silicon}`.",
        "",
        "If Windows shows “Windows protected your PC”: **More info**, then **Run anyway**. "
        "It happens because the installer is not signed, or because the signature is new.",
        "",
        "On a Mac, drag Nidō into Applications and open it. If macOS blocks it: **System Settings → Privacy & "
        "Security → Open Anyway**. It happens because Apple hasn't checked the app: it is not notarized.",
        "",
        f"Commit: [`{commit[:12]}`]({base}/commit/{commit}). The app and `agentctl` come from this same commit.",
        "",
        "**Tested by GitHub Actions:** tests of the Desk daemon, UI, core and voice on Linux; "
        "silent install and uninstall of the recommended installer on Windows Server; on macOS, each app "
        "taken out of its disk image and kept open for 15 seconds, without looking at the window.",
        "",
        "**Not tested on these files:** using the app on a Windows 11 PC or on a Mac, macOS's warning at first start, hooks and sending with a real Claude "
        "Code, VS Code, microphone and dictation, upgrading from an earlier version. "
        f"The tests still to do are in [docs/windows-prove.md]({base}/blob/{commit}/docs/windows-prove.md).",
    ]
    return "\n".join(lines) + "\n"


def main():
    # The Windows runner's console isn't UTF-8 by default.
    sys.stdout.reconfigure(encoding="utf-8")
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="cmd", required=True)
    c = sub.add_parser("check")
    c.add_argument("--tag", default="")
    n = sub.add_parser("notes")
    for arg in ("--tag", "--commit", "--repo", "--dir"):
        n.add_argument(arg, required=True)
    a = p.parse_args()
    try:
        if a.cmd == "check":
            print(check(ROOT, a.tag))
        else:
            sys.stdout.write(notes(ROOT, a.tag, a.commit, a.repo, a.dir))
    except ValueError as e:
        sys.exit(f"desktop_release: {e}")


if __name__ == "__main__":
    main()
