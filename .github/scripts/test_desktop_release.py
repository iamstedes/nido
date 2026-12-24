"""Tests of desktop_release.py on a made-up tree. Standard library only."""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import desktop_release as dr  # noqa: E402


class DesktopRelease(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.tauri = self.root / "desktop" / "src-tauri"
        self.tauri.mkdir(parents=True)
        self.write("package.json", {"version": "1.2.3"})
        self.write("package-lock.json", {"version": "1.2.3", "packages": {"": {"version": "1.2.3"}}})
        self.write("src-tauri/tauri.conf.json", {"version": "1.2.3"})
        self.write("src-tauri/tauri.windows.conf.json", {"productName": "Nido"})
        (self.tauri / "Cargo.toml").write_text('[package]\nname = "nido"\nversion = "1.2.3"\n')
        self.lock("1.2.3")

    def write(self, name, data):
        (self.root / "desktop" / name).write_text(json.dumps(data), "utf-8")

    def lock(self, version):
        (self.tauri / "Cargo.lock").write_text(
            '[[package]]\nname = "other"\nversion = "9.9.9"\n'
            f'[[package]]\nname = "nido"\nversion = "{version}"\n')

    def test_agreeing_versions(self):
        self.assertEqual(dr.check(self.root), "1.2.3")
        self.assertEqual(dr.check(self.root, "desktop-v1.2.3"), "1.2.3")
        self.assertEqual(dr.check(self.root, "desktop-v1.2.3-prova.1"), "1.2.3-prova.1")

    def test_bad_tags(self):
        for tag in ("v1.2.3", "desktop-v1.2", "desktop-v01.2.3", "desktop-v1.2.3-", "desktop-v1.2.3 x",
                    "desktop-v1.2.3-a/b", "desktop-v1.2.3\n", "desktop-v1.2.4"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                dr.check(self.root, tag)

    def test_each_file_is_checked(self):
        cases = {
            "package.json": {"version": "1.2.4"},
            "package-lock.json": {"version": "1.2.3", "packages": {"": {"version": "1.2.4"}}},
            "src-tauri/tauri.conf.json": {"version": "1.2.4"},
            "src-tauri/tauri.windows.conf.json": {"version": "1.2.4"},
        }
        for name, data in cases.items():
            with self.subTest(name=name):
                self.setUp()
                self.write(name, data)
                with self.assertRaisesRegex(ValueError, "1.2.4"):
                    dr.check(self.root, "desktop-v1.2.3")
        self.setUp()
        self.lock("1.2.4")
        with self.assertRaisesRegex(ValueError, "Cargo.lock"):
            dr.check(self.root)

    def test_notes(self):
        tag, commit = "desktop-v1.2.3-prova.1", "a" * 40
        with self.assertRaisesRegex(ValueError, "missing"):
            dr.notes(self.root, tag, commit, "example/nido", self.root)
        names = ["Nido_1.2.3-prova.1_x64-setup.exe", "Nido_1.2.3-prova.1_macos-intel.dmg",
                 "Nido_1.2.3-prova.1_macos-apple-silicon.dmg"]
        for name in names:
            with self.assertRaisesRegex(ValueError, "missing"):
                dr.notes(self.root, tag, commit, "example/nido", self.root)
            (self.root / name).touch()
        text = dr.notes(self.root, tag, commit, "example/nido", self.root)
        self.assertIn(commit, text)
        for name in names:
            self.assertIn(name, text)
        self.assertIn("Not tested", text)
        self.assertNotIn("dettatura-setup", text)
        self.assertNotIn("## Files", text)
        (self.root / "docs" / "releases").mkdir(parents=True)
        # The tag's suffix doesn't count: two trials of a version have the same news.
        (self.root / "docs" / "releases" / "1.2.3.md").write_text("## What's new\n\n- One thing.\n", "utf-8")
        text = dr.notes(self.root, tag, commit, "example/nido", self.root)
        self.assertLess(text.index("- One thing."), text.index("## Files"))
        self.assertLess(text.index("## Files"), text.index(names[0]))
        (self.root / "Nido_1.2.3-prova.1_x64-dettatura-setup.exe").touch()
        self.assertIn("dettatura-setup", dr.notes(self.root, tag, commit, "example/nido", self.root))


if __name__ == "__main__":
    unittest.main()
