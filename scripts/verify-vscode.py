#!/usr/bin/env python3
"""Opt-in macOS smoke test with temporary VS Code profiles and real process tasks."""

import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import signal
import subprocess
import tempfile
from zipfile import ZipFile

from release_assets import ROOT, VERSION, filename, require, verify


def run_editor(command, env, project, log):
    proc = subprocess.Popen(command, env=env, cwd=project, stdin=subprocess.DEVNULL,
                            stdout=subprocess.DEVNULL, stderr=log, start_new_session=True)
    try:
        code = proc.wait(70)
        require(code == 0, f"{env['DW_MODE']} · VS Code exited with {code}")
    except BaseException:
        if proc.poll() is None:
            os.killpg(proc.pid, signal.SIGTERM)
            try:
                proc.wait(5)
            except subprocess.TimeoutExpired:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()
        raise


def check_mode(app, package, mode, base):
    home, project, ext, data, extensions, tmp, portable = (
        base / name for name in ("user profile", "empty", "probe", "data", "ext", "tmp", "portable")
    )
    for folder in (home, project, ext, data, extensions, tmp, portable):
        folder.mkdir(mode=0o700)
    path = "/usr/bin:/bin:/usr/sbin:/sbin"
    require(shutil.which("dev-workflows", path=path) is None, "unexpected system command")
    manager = home / ".dev-workflows/manager/dev-workflows"
    if mode in ("bin", "primary"):
        public = home / ("bin" if mode == "bin" else ".local/bin")
        public.mkdir(mode=0o700, parents=True)
        path = str(public) + ":" + path
    personal = {}
    if mode in ("launcher", "negative", "exec"):
        for dotfile in (".bashrc", ".bash_profile", ".zshrc", ".zprofile"):
            f = home / dotfile
            f.write_text("# existing personal configuration\n", encoding="utf-8")
            personal[f] = (f.stat().st_mode, f.read_bytes())
    result = base / "result.json"
    env = dict(
        HOME=home, CFFIXED_USER_HOME=home, USERPROFILE=home, ZDOTDIR=home, HISTFILE=os.devnull,
        PATH=path, SHELL="/bin/zsh", TMPDIR=str(tmp) + "/", TMP=tmp, TEMP=tmp, USER="verify",
        LOGNAME="verify", LANG="en_US.UTF-8", TERM="dumb", CODEX_HOME=home / ".codex",
        XDG_CONFIG_HOME=home / ".config", XDG_CACHE_HOME=home / ".cache",
        XDG_DATA_HOME=home / ".local/share", XDG_STATE_HOME=home / ".local/state",
        VSCODE_PORTABLE=portable, VSCODE_SKIP_WELCOME="1", VSCODE_DISABLE_TELEMETRY="1",
        GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull, HTTP_PROXY="http://127.0.0.1:1",
        HTTPS_PROXY="http://127.0.0.1:1", NO_PROXY="localhost,127.0.0.1",
        DW_RESULT=result, DW_PROJECT=project, DW_MODE=mode, DW_VERSION=VERSION, DW_PACKAGE=package,
    )
    settings = data / "User"
    settings.mkdir()
    (settings / "settings.json").write_text(json.dumps({
        "update.mode": "none", "telemetry.telemetryLevel": "off", "extensions.autoUpdate": False,
        "extensions.autoCheckUpdates": False, "workbench.startupEditor": "none", "git.enabled": False,
        "workbench.enableExperiments": False, "chat.disableAIFeatures": True,
        "terminal.integrated.enablePersistentSessions": False,
    }), encoding="utf-8")
    shutil.copytree(settings, portable / "user-data/User")
    (ext / "package.json").write_text(json.dumps({
        "name": "command-lookup", "version": "0.0.1", "publisher": "localtest",
        "engines": {"vscode": "^1.80.0"}, "main": "./empty.js",
    }), encoding="utf-8")
    (ext / "empty.js").write_text("exports.activate = function() {};", encoding="utf-8")
    shutil.copyfile(ROOT / "tests/vscode-command.js", ext / "probe.js")
    command = [
        app, f"--user-data-dir={data}", f"--extensions-dir={extensions}",
        f"--extensionDevelopmentPath={ext}", f"--extensionTestsPath={ext / 'probe.js'}",
        "--disable-extensions", "--disable-gpu", "--skip-welcome", "--skip-release-notes",
        "--disable-updates", "--disable-telemetry", "--disable-crash-reporter",
        "--disable-workspace-trust", "--disable-background-networking", "--use-inmemory-secretstorage",
        "--proxy-server=http://127.0.0.1:1", "--new-window", project,
    ]

    def manage(*args):
        subprocess.run([package / "dev-workflows", *args, "--yes"], env=env, cwd=project,
                       timeout=30, check=True, stdout=subprocess.DEVNULL)

    try:
        if mode == "session":
            command = ["/bin/zsh", "-df", "-c",
                       'source "$DW_PACKAGE/setup.zsh" --tool codex --yes || exit 5; exec "$@"',
                       "dev-workflows-test", *command]
        elif mode == "recommended":
            subprocess.run([package / "dev-workflows", "setup", "--tool", "codex"], cwd=project,
                           env=env, input=b"y\n", timeout=30, check=True, stdout=subprocess.DEVNULL)
            require((home / ".zshrc").is_file(), "missing fresh Zsh startup file")
        elif mode == "launcher":
            editor = "Cursor" if app.name.lower() == "cursor" else "VS Code"
            manage("setup", "--tool", "codex", "--command-mode", "recommended",
                   "--ide-launcher", "cursor" if editor == "Cursor" else "vscode")
            launcher = home / f".dev-workflows/launchers/{editor}.command"
            require(launcher.is_file(), f"missing {editor} launcher")
            command = [launcher, *command[1:]]
        else:
            manage("setup", "--tool", "codex")
            if mode == "exec":
                command = [manager, "exec", "--", *command]
            elif mode == "bin":
                manage("setup", "--tool", "codex", "--command-mode", "bash")
                require((home / "bin/dev-workflows").is_file(), "Bash replaced the IDE launcher")
        with (base / "editor.log").open("w+b") as log:
            try:
                run_editor(command, env, project, log)
            except Exception:
                log.seek(0)
                print(log.read()[-1800:].decode(errors="replace"))
                raise
        record = json.loads(result.read_bytes())
        if mode == "negative":
            require(record["error"] == "ENOENT", "independent IDE unexpectedly resolved command")
        else:
            require(record["child"] == 0 and record["task"] == 0, "process task failed")
            require(record["terminal"] == "passed", "integrated terminal failed")
        print(f"PASS · {mode} · {record}", flush=True)
    finally:
        if (home / ".dev-workflows/state.json").exists():
            manage("uninstall")
    require(not manager.exists() and not (home / ".dev-workflows/launchers").exists(), "manager remains")
    require(not (home / ".local/bin/dev-workflows").exists(), "personal launcher remains")
    for f, original in personal.items():
        require((f.stat().st_mode, f.read_bytes()) == original, f"changed {f.name}")
    require(not list(project.iterdir()), "IDE test changed empty project")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--app", type=Path, required=True, help="Path to the macOS VS Code executable")
    parser.add_argument("--directory", type=Path, default=ROOT / "dist" / VERSION)
    args = parser.parse_args()
    require(platform.system() == "Darwin", "macOS only")
    app = args.app.resolve(strict=True)
    arch = {"arm64": "arm64", "x86_64": "amd64"}[platform.machine()]
    verify(args.directory)
    archive = args.directory / filename("darwin", arch)
    # macOS has a short Unix socket path limit. A nested TMPDIR plus the
    # editor's per-instance data path can exceed it before any test runs.
    with tempfile.TemporaryDirectory(prefix="dw-vsc-", dir="/private/tmp") as td:
        root = Path(td).resolve()
        with ZipFile(archive) as z:
            z.extractall(root)
        package = root / archive.stem
        (package / "dev-workflows").chmod(0o700)
        for mode in ("recommended", "session", "primary", "bin", "exec", "launcher", "negative"):
            base = root / mode
            base.mkdir()
            check_mode(app, package, mode, base)


if __name__ == "__main__":
    main()
