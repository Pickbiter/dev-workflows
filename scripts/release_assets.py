"""Shared manifest and offline checks for the distributable ZIP files."""

from hashlib import sha256
from itertools import product
import json
from pathlib import Path
import re
from struct import unpack_from
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]
REPO = "https://github.com/Pickbiter/dev-workflows"
VERSION = json.loads((ROOT / "skills/catalog.json").read_bytes())["version"]
TARGETS = list(product(("darwin", "linux", "windows"), ("amd64", "arm64")))
DOCUMENTS = {
    "README.md": "docs/quickstart.md",
    "usage.md": "docs/usage.md",
    "cli.md": "docs/cli.md",
    "session-guidance.md": "docs/session-guidance.md",
    "CHANGELOG.md": "CHANGELOG.md",
    "catalog.json": "skills/catalog.json",
    "LICENSE": "LICENSE",
    "examples/request-248/README.md": "examples/request-248/README.md",
    "examples/request-248/approval.py": "examples/request-248/approval.py",
    "examples/request-248/test_approval.py": "examples/request-248/test_approval.py",
    "tests/check-request.py": "tests/check-request.py",
}
NOTICES = {"licenses/go/LICENSE", "licenses/go-yaml/LICENSE", "licenses/go-yaml/NOTICE"}
LAUNCHER = "安装工作流.command"
DOWNLOAD = f"{REPO}/releases/download/v{VERSION}/"
TAG = f"{REPO}/releases/tag/v{VERSION}"


def launchers(system):
    names = ["setup.ps1"] if system == "windows" else ["setup.zsh", "setup.bash"]
    return {name: f"scripts/{name}" for name in names}


def filename(system, arch):
    return f"dev-workflows-{VERSION}-{system}-{arch}.zip"


def require(condition, description):
    if not condition:
        raise ValueError(description)


def check_documents(root=ROOT):
    """Reject stale owner, asset or tag references before a release build."""
    owner = re.compile(r"https://github\.com/[^/\s]+/dev-workflows(?![\w-])", re.I)
    download_set = {DOWNLOAD + filename(*t) for t in TARGETS}
    for file in [*root.glob("*.md"), *(root / "docs").glob("*.md")]:
        body = file.read_text("utf-8")
        require(all(url == REPO for url in owner.findall(body)), f"{file.name} repository URL")
        if file.name in ("acceptance.md", "CHANGELOG.md"):
            continue  # These documents also describe older releases.
        tags = re.findall(re.escape(REPO) + r"/(?:releases/(?:tag|download)|blob|tree|archive/refs/tags)/v(\d+\.\d+\.\d+)", body)
        require(all(v == VERSION for v in tags), f"{file.name} release tag")
        if file.name in ("README.md", "README.en.md", "quickstart.md"):
            require(TAG in body and DOWNLOAD + "SHA256SUMS" in body, f"{file.name} release links")
            require("dev-workflows setup" in body, f"{file.name} setup")
        if file.name == "README.md":
            links = set(re.findall(r"\]\(([^)\s]+\.zip)\)", body))
            require(links == download_set, "README.md expected exactly six current downloads")
    require(f"## {VERSION} " in (root / "CHANGELOG.md").read_text("utf-8"), "missing changelog entry")
    require(REPO.split("/")[-2] in (root / "LICENSE").read_text("utf-8"), "check copyright identity")


def check_binary(data, system, arch):
    """Check the architecture in the actual Mach-O, ELF or PE header."""
    if system == "darwin":
        ok = data[:4] == b"\xcf\xfa\xed\xfe" and unpack_from("<I", data, 4)[0] == {
            "amd64": 0x01000007, "arm64": 0x0100000C}[arch]
    elif system == "linux":
        ok = data[:6] == b"\x7fELF\x02\x01" and unpack_from("<H", data, 18)[0] == {
            "amd64": 62, "arm64": 183}[arch]
    else:
        offset = unpack_from("<I", data, 60)[0]
        ok = data[:2] == b"MZ" and data[offset:offset + 4] == b"PE\0\0" and unpack_from("<H", data, offset + 4)[0] == {
            "amd64": 0x8664, "arm64": 0xAA64}[arch]
    require(ok, f"wrong executable for {system}-{arch}")


def check_archive(path, system, arch, root=ROOT):
    exe = "dev-workflows.exe" if system == "windows" else "dev-workflows"
    sources = dict(DOCUMENTS)
    sources.update(launchers(system))
    programs = {exe}
    if system == "darwin":
        sources[LAUNCHER] = "scripts/macos-setup.command"
        programs.add(LAUNCHER)
    with ZipFile(path) as archive:
        prefix = Path(filename(system, arch)).stem + "/"
        require(all(name.startswith(prefix) for name in archive.namelist()), f"{path.name} top-level directory")
        names = [name.removeprefix(prefix) for name in archive.namelist()]
        require(len(set(names)) == len(names) and set(names) == set(sources) | NOTICES | {exe},
                f"{path.name} unexpected, duplicate or missing entries")
        for entry in archive.infolist():
            expected = 0o100755 if entry.filename.removeprefix(prefix) in programs else 0o100644
            require(entry.external_attr >> 16 == expected, f"{path.name} permissions for {entry.filename}")
        for name, source in sources.items():
            require(archive.read(prefix + name) == (root / source).read_bytes(), f"{path.name} stale {name}")
        for name in NOTICES:
            require(archive.read(prefix + name).strip(), f"{path.name} empty {name}")
        check_binary(archive.read(prefix + exe), system, arch)


def verify(directory):
    check_documents()
    expected = []
    for system, arch in TARGETS:
        path = directory / filename(system, arch)
        check_archive(path, system, arch)
        expected.append(f"{sha256(path.read_bytes()).hexdigest()}  {path.name}\n")
    require((directory / "SHA256SUMS").read_bytes() == "".join(expected).encode("ascii"), "SHA256SUMS mismatch")
    require({p.name for p in directory.glob("*.zip")} == {filename(*t) for t in TARGETS}, "unexpected ZIP")
