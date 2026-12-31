"""Exercise the release gates with disposable archives and an in-memory mirror."""

from hashlib import sha256
from io import BytesIO
from pathlib import Path
import runpy
import shutil
from struct import pack_into
import sys
import tempfile
import unittest
from zipfile import ZipFile


ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
try:
    import release_assets as assets
    BUILD = runpy.run_path(str(ROOT / "scripts/build-release.py"))
    CHECK = runpy.run_path(str(ROOT / "scripts/verify-release.py"))
finally:
    sys.path.pop(0)


def header(system, arch):
    data = bytearray(256)
    if system == "darwin":
        pack_into("<II", data, 0, 0xFEEDFACF, 0x100000C if arch == "arm64" else 0x1000007)
    elif system == "linux":
        data[:6] = b"\x7fELF\x02\x01"
        pack_into("<H", data, 18, 183 if arch == "arm64" else 62)
    else:
        data[:2] = b"MZ"
        pack_into("<I", data, 60, 128)
        pack_into("<IH", data, 128, 0x4550, 0xAA64 if arch == "arm64" else 0x8664)
    return data


def make_zip(directory, system, arch, defect=None):
    file = directory / assets.filename(system, arch)
    binary = "dev-workflows.exe" if system == "windows" else "dev-workflows"
    with ZipFile(file, "w") as archive:
        write = BUILD["add_file"]
        write(archive, binary, header(system, "amd64" if defect == "arch" else arch), 0o755)
        if system == "darwin" and defect != "missing":
            write(archive, assets.LAUNCHER, (ROOT / "scripts/macos-setup.command").read_bytes(),
                  0o644 if defect == "mode" else 0o755)
        for entry, source in assets.launchers(system).items():
            if defect != "session":
                write(archive, entry, (ROOT / source).read_bytes(), 0o644)
        for entry, source in assets.DOCUMENTS.items():
            data = (ROOT / source).read_bytes()
            write(archive, entry, b"outdated" if defect == "stale" and entry == "README.md" else data, 0o644)
        for entry in assets.NOTICES:
            write(archive, entry, b"license", 0o644)
        if defect == "flat":
            archive.writestr("README.md", "do not prompt for an existing README")
        if defect == "escape":
            archive.writestr(file.stem + "/../setup.zsh", "escape")
        if defect == "extra":
            write(archive, "unrelated.txt", b"no", 0o644)
    return file


class ReleaseAssets(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.directory = Path(temp.name)

    def test_stale_links_stop_the_build(self):
        assets.check_documents()
        for doc in ("README.md", "README.en.md", "CHANGELOG.md", "LICENSE"):
            shutil.copyfile(ROOT / doc, self.directory / doc)
        original = (ROOT / "README.md").read_text("utf-8")
        for wrong in (original.replace(assets.REPO, "https://github.com/former-account/dev-workflows"),
                      original.replace(assets.TAG, assets.REPO + "/releases/tag/v0.0.1"),
                      original.replace(assets.filename("windows", "arm64"), "wrong.zip")):
            (self.directory / "README.md").write_text(wrong, encoding="utf-8")
            with self.assertRaises(ValueError):
                assets.check_documents(self.directory)

    def test_launchers_are_not_optional_and_archive_must_match_source(self):
        for defect in ("missing", "mode", "arch", "extra", "stale", "session", "flat", "escape"):
            with self.subTest(defect=defect):
                file = make_zip(self.directory, "darwin", "arm64", defect)
                with self.assertRaises(ValueError):
                    assets.check_archive(file, "darwin", "arm64")

    def test_all_targets_checksum_and_read_only_mirror(self):
        files = [make_zip(self.directory, *t) for t in assets.TARGETS]
        sums = self.directory / "SHA256SUMS"
        sums.write_bytes("".join(f"{sha256(f.read_bytes()).hexdigest()}  {f.name}\n" for f in files).encode())
        assets.verify(self.directory)
        for file in files:
            with ZipFile(file) as archive:
                self.assertEqual({name.split("/")[0] for name in archive.namelist()}, {file.stem})
                self.assertIn(file.stem + "/README.md", archive.namelist())
        mirror = {assets.DOWNLOAD + f.name: f.read_bytes() for f in [sums, *files]}
        mirror[assets.TAG] = b"tag"
        seen = []

        def fetch(url, timeout):
            self.assertGreater(timeout, 0)
            seen.append(url)
            result = BytesIO(mirror[url])
            result.status = 200
            return result

        CHECK["check_online"](self.directory, fetch)
        self.assertCountEqual(seen, mirror.keys())
        mirror[assets.DOWNLOAD + sums.name] += b"changed"
        with self.assertRaises(ValueError):
            CHECK["check_online"](self.directory, fetch)
        sums.write_bytes(b"corrupt")
        with self.assertRaises(ValueError):
            assets.verify(self.directory)

    def test_practice_and_licenses_in_every_archive(self):
        self.assertTrue({"tests/check-request.py", "examples/request-248/README.md",
                         "examples/request-248/approval.py", "examples/request-248/test_approval.py",
                         "LICENSE", "usage.md"} <= set(assets.DOCUMENTS))
        self.assertIn(b"./dev-workflows setup", (ROOT / "scripts/macos-setup.command").read_bytes())
