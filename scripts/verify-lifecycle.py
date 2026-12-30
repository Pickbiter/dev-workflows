#!/usr/bin/env python3
"""Exercise the real offline 0.1.0–0.1.4 releases in disposable profiles."""

import argparse
from hashlib import sha256
import json
import os
from pathlib import Path
import platform
import subprocess
import tempfile
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]
VERSION = json.loads((ROOT / "skills/catalog.json").read_bytes())["version"]
EXE = "dev-workflows.exe" if os.name == "nt" else "dev-workflows"
TOOLS = ["--tool", "codex", "--tool", "claude-code", "--tool", "cursor", "--pack", "all"]


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def tree(root):
    return {
        p.relative_to(root).as_posix(): (p.stat().st_mode, sha256(p.read_bytes()).digest() if p.is_file() else None)
        for p in root.rglob("*")
    }


def unpack(base, dist, version, target):
    folder = dist / version
    archive = folder / f"dev-workflows-{version}-{target}.zip"
    expected = f"{sha256(archive.read_bytes()).hexdigest()}  {archive.name}"
    check(expected in (folder / "SHA256SUMS").read_text().splitlines(), f"{archive.name} checksum")
    program = base / version / EXE
    program.parent.mkdir()
    with ZipFile(archive) as package:
        check(package.testzip() is None, archive.name)
        program.write_bytes(package.read(EXE))
    program.chmod(0o700)
    return program


def verify(binary, dist, version, target):
    with tempfile.TemporaryDirectory(prefix="workflows-old-") as td:
        base = Path(td).resolve()
        old = unpack(base, dist, version, target)
        if version in ("0.1.3", "0.1.4"):
            pins = json.loads((ROOT / f"internal/install/managers{version.replace('.', '')}.json").read_bytes())
            check(sha256(old.read_bytes()).hexdigest() == pins[target][0], "unrecognized previous release")
        project, home = base / "empty-project", base / "profile with spaces"
        project.mkdir()
        home.mkdir()
        env = {k: os.environ[k] for k in ("SystemRoot", "WINDIR", "PATHEXT") if k in os.environ}
        env.update(HOME=str(home), USERPROFILE=str(home), PATH=str(home / ".local/bin"),
                   CODEX_HOME=str(home / ".codex"), CLAUDE_CONFIG_DIR=str(home / ".claude"),
                   TMPDIR=str(base), TMP=str(base), TEMP=str(base), XDG_CACHE_HOME=str(base / "cache"))

        def run(*args, program=binary, code=0):
            p = subprocess.run([program, *args, "--json"], cwd=project, env=env, timeout=40,
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            result = json.loads(p.stdout)
            check(p.returncode == code, f"{args} exit {p.returncode} {result.get('error', '')}")
            return result

        fixtures = [".zshrc", ".codex/config.toml", ".claude/CLAUDE.md", ".claude/settings.json",
                    ".claude/rules/company.md", ".cursor/hooks.json", ".cursor/plugins/local/other/README.md"]
        for name in fixtures:
            file = home / name
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(f"keep this user's {name}\n", encoding="utf-8")
        original = tree(home)
        run("install", *TOOLS, program=old)
        check(run("version", program=old)["version"] == version, "wrong source version")
        baseline = tree(home)
        owner = home / ".dev-workflows/installs/codex/core.json"
        originals = {home / name: (home / name).read_bytes()
                     for name in json.loads(owner.read_bytes())["sha256"]}
        originals[owner] = owner.read_bytes()
        diagnosis = run("doctor")
        check(diagnosis["status"] == "outdated", "old version misdiagnosed")
        before = diagnosis["plan"]
        check({e["receiptVersion"] for e in before["entries"]} == {version}, "wrong old receipts")
        check(len(before["entries"]) == 15 and before["manager"]["status"] == ("installed" if version in ("0.1.3", "0.1.4") else "absent"), "incomplete old installation")
        args = ["update", "--version", VERSION, "--guidance", "auto"]
        preview = run(*args, "--dry-run")["plan"]
        check(tree(home) == baseline, "dry-run changed profile")
        plan = run(*args)["plan"]
        check(plan["changes"] == preview["changes"] and plan["checkpoint"] == "save", "plan drift")
        check(plan["updatedFiles"] == {"0.1.2": 15, "0.1.3": 18, "0.1.4": 18}.get(version, 51), f"unexpected replacements {plan['updatedFiles']}")
        check(plan["newFiles"] == {"0.1.0": 13, "0.1.3": 2, "0.1.4": 2}.get(version, 8), f"unexpected additions {plan['newFiles']}")
        manager = home / plan["manager"]["path"]
        check(manager.read_bytes() == binary.read_bytes(), "manager mismatch")
        report = run("doctor", program=manager)
        check(report["status"] == "installed", "installation misdiagnosed")
        installed = report["plan"]
        check({e["receiptVersion"] for e in installed["entries"]} == {VERSION}, "mixed release")
        check(all(g["status"] == "installed" for g in installed["guidance"]), "missing guidance")
        upgraded = tree(home)
        if version in ("0.1.0", "0.1.1"):
            # Only the owner is restored from an intact, older backup.
            # Each receipt is byte-valid separately, but the shared files differ.
            current = {file: file.read_bytes() for file in originals}
            for file, data in originals.items():
                file.write_bytes(data)
            partial = tree(home)
            run("doctor", code=1)
            run("doctor", "--tool", "cursor", code=1)
            run("uninstall", "--tool", "cursor", "--dry-run", code=1)
            check(tree(home) == partial, "changed the partially restored profile")
            for file, data in current.items():
                file.write_bytes(data)
        check(not run("update", program=manager)["plan"].get("changes"), "update not idempotent")
        run("uninstall", "--tool", "codex", code=1)
        run("rollback", "--dry-run")
        check(tree(home) == upgraded, "unexpected writes after update")
        run("rollback")
        check(tree(home) == baseline, f"{version} rollback differs in modes, files or directories")
        run("doctor", program=old)
        if version in ("0.1.3", "0.1.4"):
            check(run("version", program=manager)["version"] == version, "manager rollback")
        # Legacy users opt in explicitly. Test that a default update omits rules.
        if version in ("0.1.3", "0.1.4"):
            # A scoped manager migration must not rewrite Cursor's independent plugin.
            plugin = home / ".cursor/plugins/local/dev-workflows-guidance"
            old_plugin = tree(plugin)
            run("update", "--tool", "claude-code")
            check(tree(plugin) == old_plugin, "unselected Cursor changed")
            run("doctor")
            run("rollback")
            check(tree(home) == baseline, "partial migration rollback mismatch")
        run("update")
        plain = run("doctor", program=manager)["plan"]
        check(all(g["status"] == ("installed" if version in ("0.1.3", "0.1.4") else "off") for g in plain["guidance"]),
              "old guidance preference changed")
        run("uninstall", program=manager if os.name != "nt" else binary)
        left = tree(home)
        check(all(left.get(k) == v for k, v in original.items()), "original files changed")
        check({k for k, (_, digest) in left.items() if digest} == set(fixtures), "managed files remain")
        if version == "0.1.4":
            # A user who opted out in 0.1.4 should not receive a new shell
            # entry just because the activation script was introduced.
            run("install", "--manager-only", "--command-mode", "off", program=old)
            disabled = tree(home)
            run("update")
            report = run("doctor", program=manager)
            check(not report["plan"]["manager"].get("activation") and
                  not (home / ".dev-workflows/shell").exists(), "disabled command became active")
            run("rollback")
            check(tree(home) == disabled, "disabled command rollback mismatch")
            run("uninstall", program=old)
            check(tree(home) == left, "disabled command cleanup mismatch")
        check(not list(project.iterdir()), "project directory changed")
        print(f"PASS · {target} · {version} → {VERSION} · rollback · update · uninstall", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, default=ROOT / "bin" / EXE)
    parser.add_argument("--dist", type=Path, default=ROOT / "dist")
    machine = platform.machine().lower()
    arch = {"aarch64": "arm64", "x86_64": "amd64"}.get(machine, machine)
    parser.add_argument("--target", default=f"{platform.system().lower()}-{arch}")
    args = parser.parse_args()
    for version in ("0.1.0", "0.1.1", "0.1.2", "0.1.3", "0.1.4"):
        verify(args.binary.resolve(strict=True), args.dist.resolve(strict=True), version, args.target)


if __name__ == "__main__":
    main()
