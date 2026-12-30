#!/usr/bin/env python3
"""Run the local ZIP in disposable profiles. No client, login or download is required."""

import argparse
from hashlib import sha256
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import tempfile
from zipfile import ZipFile

from release_assets import LAUNCHER, ROOT, TARGETS, VERSION, check_archive, filename, require


def snapshot(home):
    return {p.relative_to(home): (p.stat().st_mode, sha256(p.read_bytes()).digest() if p.is_file() else None)
            for p in home.rglob("*")}


def check_setup(dist, system, arch):
    path = dist / filename(system, arch)
    require(f"{sha256(path.read_bytes()).hexdigest()}  {path.name}" in (dist / "SHA256SUMS").read_text().splitlines(),
            f"check {path.name}")
    check_archive(path, system, arch)
    with tempfile.TemporaryDirectory(prefix="dev-workflows-setup-") as tmp:
        base = Path(tmp).resolve()
        home, package, project = base / "测试 user's home", base / "解压 folder", base / "empty"
        for folder in (home, package, project):
            folder.mkdir()
        with ZipFile(path) as archive:
            archive.extractall(package)
            for entry in archive.infolist():
                (package / entry.filename).chmod(entry.external_attr >> 16 & 0o777)
        binary = package / ("dev-workflows.exe" if system == "windows" else "dev-workflows")
        launcher = [package / LAUNCHER] if system == "darwin" else [binary, "setup"]
        env = {k: os.environ[k] for k in ("SystemRoot", "WINDIR", "PATHEXT", "COMSPEC") if k in os.environ}
        env.update(HOME=str(home), USERPROFILE=str(home), PATH=os.defpath, TMPDIR=str(base), TMP=str(base),
                   TEMP=str(base), CODEX_HOME=str(home / ".codex"), CLAUDE_CONFIG_DIR=str(home / ".claude"),
                   APPDATA=str(home / "appdata"), LOCALAPPDATA=str(home / "local"), LANG="en_US.UTF-8")

        def invoke(argv, data="", code=0):
            proc = subprocess.run(argv, env=env, cwd=project, input=data, encoding="utf-8",
                                  stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=45)
            require(proc.returncode == code, f"{argv} exited {proc.returncode}\n{proc.stdout}")
            return proc.stdout

        def run(*args, command=binary):
            return json.loads(invoke([command, *args, "--json"]))

        for f in (".zshrc", ".bashrc", ".claude/settings.json", ".codex/AGENTS.md",
                  ".cursor/cli-config.json", "Documents/PowerShell/Microsoft.PowerShell_profile.ps1"):
            source = home / f
            source.parent.mkdir(exist_ok=True, parents=True)
            source.write_text("personal content\n", encoding="utf-8")
        # Cross-architecture emulators may cache the program on startup.
        # Take the profile baseline only after the version check.
        require(run("version")["version"] == VERSION, "wrong version")
        before = snapshot(home)
        require("已取消" in invoke(launcher, "t all\nd\n\n"), "enter should cancel")
        require("已取消" in invoke(launcher, "t 1\np 4,5\nq\n"), "q should cancel")
        require(snapshot(home) == before, "wizard wrote before confirmation")
        text = invoke(launcher, "t all\ny\n")
        require(text.count("12/12") == 3 and "已跳过" in text, "inaccurate postflight")
        manager = home / ".local/bin" / binary.name

        def check_suggestion(output, args):
            prefix = (r'& "$HOME\.local\bin\dev-workflows.exe"' if system == "windows"
                      else '"$HOME/.local/bin/dev-workflows"')
            suggestion = f"{prefix} {args}"
            lines = [line.strip() for line in output.splitlines()]
            require(suggestion in lines, f"missing copyable {suggestion}")
            # Execute only exact, allowlisted lines from this locally built release.
            if system != "windows":
                return invoke(["/bin/sh", "-c", suggestion])
            return invoke([manager, *args.split()])

        require(check_suggestion(text, "guidance") == invoke([binary, "guidance"]),
                "guidance hint did not print the installed instructions")
        check_suggestion(text, "doctor")
        after = snapshot(home)
        for name, state in before.items():
            require(after.get(name) == state, f"existing configuration changed {name}")
        for client in ("codex", "claude-code", "cursor"):
            row, = run("doctor", "--tool", client, "--pack", "all", command=manager)["verification"]
            require(row["tool"] == client and row["verifiedSkills"] == 12 and row["runtime"] == "unverified",
                    f"incomplete {client}")
        run("uninstall")
        require(snapshot(home) == before, "uninstall changed personal files")
        print(f"PASS · {system}-{arch} · setup · cancel · 3 × 12 · preserved settings")

        run("setup", "--tool", "cursor", "--yes")
        text = invoke([binary, "setup", "--tool", "codex", "--yes"])
        standalone = snapshot(home)
        check_suggestion(text, "optimize --dry-run")
        check_suggestion(invoke([manager, "doctor", "--tool", "cursor"]), "optimize --dry-run")
        require(snapshot(home) == standalone, "optimization preview wrote files")
        run("optimize")
        run("rollback")
        require(snapshot(home) == standalone, "independent Cursor copy was not restored")
        run("uninstall")
        require(snapshot(home) == before, "personal files changed after sharing")
        print("PASS · copyable doctor, guidance and optimize commands outside PATH")

        bindir = home / "bin"
        bindir.mkdir(mode=0o700)
        env["PATH"] = os.pathsep.join((str(bindir), os.defpath))
        if system == "windows":
            env["PATHEXT"] = ".EXE;.CMD"
        before = snapshot(home)
        data = run("setup", "--tool", "codex", "--yes")
        require(data["plan"]["manager"].get("commandMode") == "bin", "missing private bin command")
        if system != "windows":
            require(run("version", command="dev-workflows")["version"] == VERSION, "command lookup")
        run("uninstall")
        require(snapshot(home) == before, "private bin uninstall changed files")
        print("PASS · existing ~/bin · manager · uninstall")

        if system != "windows":
            env["PATH"] = os.defpath
            for shell in ("zsh", "bash"):
                executable = shutil.which(shell, path=os.defpath)
                if not executable:
                    print(f"SKIP · {shell} not found")
                    continue
                profile = home / f".{shell}rc"
                profile.unlink()  # Remove only our disposable fixture.
                before = snapshot(home)
                run("install", "--manager-only", "--command-mode", shell)
                flags = ["-f"] if shell == "zsh" else ["--noprofile", "--norc"]
                cmd = f'. "$HOME/.{shell}rc" && dev-workflows version --json'
                result = invoke([executable, *flags, "-c", cmd])
                require(json.loads(result)["version"] == VERSION, f"command not available via {shell}")
                run("uninstall")
                require(snapshot(home) == before, f"uninstall of {shell} entry")
                print(f"PASS · {shell} · explicitly requested command · uninstall")
        require(not any(project.iterdir()), "test project changed")


def main():
    machine = platform.machine().lower()
    arch = {"aarch64": "arm64", "x86_64": "amd64"}.get(machine, machine)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", type=Path, default=ROOT / "dist" / VERSION)
    parser.add_argument("--target", default=f"{platform.system().lower()}-{arch}",
                        choices=[f"{s}-{a}" for s, a in TARGETS])
    args = parser.parse_args()
    check_setup(args.directory, *args.target.split("-"))


if __name__ == "__main__":
    main()
