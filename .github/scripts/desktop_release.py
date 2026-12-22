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
    if not (Path(directory) / recommended).is_file():
        raise ValueError(f"{recommended} is missing from {directory}")
    lines = [
        "Versione di prova di Nidō per Windows 11 (x64).",
        "",
        f"- **Scarica `{recommended}`**: è l'installer consigliato, senza dettatura.",
    ]
    if (Path(directory) / dictation).is_file():
        lines.append(f"- `{dictation}`: come sopra, con la dettatura. Il modello vocale non è incluso: "
                     "si scarica al primo uso e viene tenuto solo se il suo hash è quello fissato nel codice.")
    lines += [
        "- `SHA256SUMS`: le impronte dei file. In PowerShell: "
        f"`Get-FileHash {recommended}`.",
        "",
        "Se Windows mostra «PC protetto da Windows»: **Ulteriori informazioni**, poi **Esegui comunque**. "
        "Succede perché l'installer non è firmato, o perché la firma è nuova.",
        "",
        f"Commit: [`{commit[:12]}`]({base}/commit/{commit}). App e `agentctl` vengono da questo stesso commit.",
        "",
        "**Provato da GitHub Actions:** test di daemon Desk, interfaccia, core e voce su Linux; "
        "installazione e disinstallazione silenziose su Windows Server dell'installer consigliato.",
        "",
        "**Non provato su questi file:** l'uso dell'app su un PC con Windows 11, gli hook e l'invio con Claude Code "
        "vero, VS Code, microfono e dettatura, l'aggiornamento da una versione precedente. "
        f"Le prove da fare sono in [docs/windows-prove.md]({base}/blob/{commit}/docs/windows-prove.md).",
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
