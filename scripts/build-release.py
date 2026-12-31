#!/usr/bin/env python3
"""Build reproducible release archives locally, without uploading or signing."""

from hashlib import sha256
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo


from release_assets import (
    DOCUMENTS, LAUNCHER, ROOT, TARGETS, VERSION, check_documents, filename, launchers, verify,
)


def go_license(goroot):
    # Homebrew places the toolchain in libexec and the license one level up.
    for path in (goroot / "LICENSE", goroot.parent / "LICENSE"):
        if path.is_file():
            content = path.read_bytes()
            if content.startswith(b"Copyright 2009 The Go Authors."):
                return content
    raise FileNotFoundError(f"Cannot locate the Go license for {goroot}")


def add_file(archive, name, content, mode):
    entry = ZipInfo(f"{Path(archive.filename).stem}/{name}")
    entry.create_system = 3
    entry.external_attr = (0o100000 | mode) << 16
    archive.writestr(entry, content, compress_type=ZIP_DEFLATED, compresslevel=9)


def main():
    check_documents()
    env = dict(os.environ, GOTOOLCHAIN="local", GOTELEMETRY="off", GOPROXY="off", GOWORK="off", GOFLAGS="")
    subprocess.run(["go", "test", "-count=1", "./..."], cwd=ROOT, env=env, check=True)
    subprocess.run(["go", "vet", "./..."], cwd=ROOT, env=env, check=True)
    subprocess.run([sys.executable, "-B", "-m", "unittest", "discover", "-s", "tests"],
                   cwd=ROOT, env=env, check=True)
    yaml_dir = Path(subprocess.check_output(
        ["go", "list", "-f", "{{.Dir}}", "go.yaml.in/yaml/v3"], cwd=ROOT, env=env, text=True,
    ).strip())
    goroot = Path(subprocess.check_output(
        ["go", "env", "GOROOT"], cwd=ROOT, env=env, text=True,
    ).strip())
    documents = {name: (ROOT / source).read_bytes() for name, source in DOCUMENTS.items()}
    documents["licenses/go/LICENSE"] = go_license(goroot)
    for notice in ("LICENSE", "NOTICE"):
        documents[f"licenses/go-yaml/{notice}"] = (yaml_dir / notice).read_bytes()
    dest = ROOT / "dist" / VERSION
    dest.mkdir(parents=True, exist_ok=True)
    checksums = []
    with tempfile.TemporaryDirectory(prefix="build-", dir=dest) as temporary:
        stage = Path(temporary)
        for system, arch in TARGETS:
            name = "dev-workflows.exe" if system == "windows" else "dev-workflows"
            exe = stage / name
            command = ["go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w",
                       "-o", str(exe), "./cmd/dev-workflows"]
            subprocess.run(command, cwd=ROOT, check=True,
                           env=dict(env, CGO_ENABLED="0", GOOS=system, GOARCH=arch))
            output = stage / filename(system, arch)
            with ZipFile(output, "w") as archive:
                add_file(archive, name, exe.read_bytes(), 0o755)
                if system == "darwin":
                    add_file(archive, LAUNCHER, (ROOT / "scripts/macos-setup.command").read_bytes(), 0o755)
                for entry, source in launchers(system).items():
                    add_file(archive, entry, (ROOT / source).read_bytes(), 0o644)
                for entry, content in documents.items():
                    add_file(archive, entry, content, 0o644)
            with ZipFile(output) as archive:
                if archive.testzip() is not None or archive.read(f"{output.stem}/{name}") != exe.read_bytes():
                    raise RuntimeError(f"Invalid archive {output.name}")
            checksums.append(f"{sha256(output.read_bytes()).hexdigest()}  {output.name}\n")
            print(output.name)
            exe.unlink()
        (stage / "SHA256SUMS").write_bytes("".join(checksums).encode("ascii"))
        verify(stage)
        for output in sorted(stage.glob("*.zip")):
            output.replace(dest / output.name)
        (stage / "SHA256SUMS").replace(dest / "SHA256SUMS")


if __name__ == "__main__":
    main()
