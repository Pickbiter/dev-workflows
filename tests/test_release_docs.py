"""Keep the public downloads, skill examples and offline help in sync."""

import json
from pathlib import Path
import re
import runpy
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
try:
    BUILD = runpy.run_path(str(ROOT / "scripts/build-release.py"))
    from release_assets import REPO
finally:
    sys.path.pop(0)
CATALOG = json.loads((ROOT / "skills/catalog.json").read_bytes())


def links(text):
    return re.findall(r"\[[^\]\n]*\]\(([^)\s]+)\)", text)


class ReleaseDocs(unittest.TestCase):
    def test_project_urls_use_canonical_repository(self):
        # Include plain-text clone commands as well as Markdown links.
        pattern = re.compile(r"https://github\.com/[^/\s]+/dev-workflows(?![\w-])", re.I)
        for doc in [*ROOT.glob("*.md"), *(ROOT / "docs").glob("*.md")]:
            with self.subTest(file=doc.name):
                content = doc.read_text("utf-8")
                for url in pattern.findall(content):
                    self.assertEqual(url, REPO)
                if doc.name in ("README.md", "README.en.md"):
                    self.assertIn(f"git clone {REPO}.git", content)

    def test_downloads_cover_every_build_target(self):
        version = CATALOG["version"]
        base = f"{REPO}/releases/download/v{version}/"
        targets = {f"{base}dev-workflows-{version}-{system}-{arch}.zip"
                   for system, arch in BUILD["TARGETS"]}
        readme = (ROOT / "README.md").read_text("utf-8")
        self.assertEqual(set(url for url in links(readme) if url.endswith(".zip")), targets)
        for file in ("README.md", "README.en.md", "docs/quickstart.md"):
            with self.subTest(file=file):
                urls = links((ROOT / file).read_text("utf-8"))
                self.assertIn(f"{REPO}/releases/tag/v{version}", urls)
                self.assertIn(base + "SHA256SUMS", urls)

    def test_skill_examples_match_the_catalog(self):
        readme = (ROOT / "README.md").read_text("utf-8")
        usage = (ROOT / "docs/usage.md").read_text("utf-8")
        for skill in CATALOG["skills"]:
            name, pack = skill["name"], skill["pack"]
            with self.subTest(skill=name):
                self.assertIn(f"skills/{name}/SKILL.md", links(readme))
                self.assertIn(f"| `{name}` | `{pack}` |", usage)

    def test_repository_and_offline_document_links(self):
        docs = list(ROOT.glob("*.md")) + list((ROOT / "docs").glob("*.md"))
        for doc in docs:
            for url in links(doc.read_text("utf-8")):
                if url.startswith(("https://", "#")):
                    continue
                with self.subTest(source=doc.name, url=url):
                    self.assertTrue((doc.parent / url.partition("#")[0]).exists())
        files = BUILD["DOCUMENTS"]
        self.assertIn("LICENSE", files)
        for name, source in files.items():
            self.assertTrue((ROOT / source).is_file())
            if not name.endswith(".md"):
                continue
            for url in links((ROOT / source).read_text("utf-8")):
                if not url.startswith(("https://", "#")):
                    with self.subTest(archive_entry=name, url=url):
                        self.assertIn(url.partition("#")[0], files)

    def test_go_license_location_and_identity(self):
        with tempfile.TemporaryDirectory() as temporary:
            goroot = Path(temporary) / "libexec"
            goroot.mkdir()
            parent = goroot.parent / "LICENSE"
            parent.write_bytes(b"unrelated license")
            with self.assertRaises(FileNotFoundError):
                BUILD["go_license"](goroot)
            parent.write_bytes(b"Copyright 2009 The Go Authors.\nHomebrew")
            self.assertEqual(BUILD["go_license"](goroot), parent.read_bytes())
            local = goroot / "LICENSE"
            local.write_bytes(b"Copyright 2009 The Go Authors.\nStandard")
            self.assertEqual(BUILD["go_license"](goroot), local.read_bytes())
