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
import sys
import tempfile
from zipfile import ZipFile

from release_assets import LAUNCHER, ROOT, TARGETS, VERSION, check_archive, filename, require


def snapshot(home):
    return {p.relative_to(home): (p.stat().st_mode, sha256(p.read_bytes()).digest() if p.is_file() else None)
            for p in home.rglob("*")}



def verify_unix_sessions(home, package, project, invoke, run, env, before):
    """Use real shell resolution in the same process, then in a fresh one."""
    original_path = env["PATH"]
    env["DW_BUNDLE"] = str(package)
    env["DW_PROJECT"] = str(project)
    env["DW_PYTHON"] = sys.executable
    env["DW_PROBE"] = str(project.parent / "child.py")
    Path(env["DW_PROBE"]).write_text("""
import json, os, subprocess
report = json.loads(subprocess.check_output(["dev-workflows", "doctor", "--check-command", "--environment", "script", "--json"],
                                           cwd=os.environ["DW_PROJECT"], timeout=20))
assert report["commandAccess"]["lookup"] == "available"
assert report["commandAccess"]["script"] == "passed"
assert report["commandAccess"]["ideTerminal"] == "unverified"
assert report["commandAccess"]["childProcess"] == "passed"
assert report["commandAccess"]["ide"] == "unverified"
assert report["commandAccess"]["newTerminal"] == "unverified"
assert report["home"] == os.environ["HOME"]
print("python child ok")
""", encoding="utf-8")
    env["TERM"] = "dumb"
    env["HISTFILE"] = os.devnull
    for name in ("zsh", "bash"):
        program = shutil.which(name)
        if not program:
            print(f"SKIP · {name} not found")
            continue
        flags = ["-df"] if name == "zsh" else ["--noprofile", "--norc"]
        entry = f'source "$DW_BUNDLE/setup.{name}"'
        env["DW_SOURCE"] = str(package / ("setup." + name))

        def shell(script, data="", code=0):
            return invoke([program, *flags, "-ic", script], data, code)

        for args, data in [(" --dry-run", ""), ("", "q\n"), ("", "\n")]:
            shell(f'{entry} --tool codex{args} && ! command -v dev-workflows', data)
            require(snapshot(home) == before, f"{name} wrote on preview/cancel")
        shell(f"{entry} --tool invalid", code=2)
        require(snapshot(home) == before, f"{name} wrote on argument failure")
        # Pre-existing aliases/functions are visible only to the caller.
        for definition, confirm in (("function dev-workflows { printf original; }",
                                     'test "$(dev-workflows)" = original'),
                                    ("alias dev-workflows='printf personal'",
                                     'alias dev-workflows | grep personal')):
            text = shell(f"""set -eu
original="$PATH"
{definition}
{entry} --tool codex --command-mode recommended --yes
test "$PATH" = "$original"
test ! -e "$HOME/.dev-workflows/bin"
test ! -e "$HOME/.dev-workflows/shell"
test ! -e "$HOME/.local/bin"
test -x "$HOME/.dev-workflows/manager/dev-workflows"
{confirm}
"$HOME/.dev-workflows/manager/dev-workflows" doctor
""")
            require("保留同名" in text and "12/12" in text, f"{name} missing conflict warning")
            run("uninstall")
            require(snapshot(home) == before, f"{name} pre-existing alias/function changed")
        text = shell('''set -eu
original="$PATH"
source "$DW_SOURCE" --tool codex
cd "$DW_PROJECT"
type dev-workflows
dev-workflows version
dev-workflows list
dev-workflows doctor
test "$PATH" = "$original:$HOME/.dev-workflows/bin"
env dev-workflows version
"$DW_PYTHON" -I -B "$DW_PROBE"
/bin/sh -c 'dev-workflows list >/dev/null && dev-workflows doctor --check-command'
source "$DW_SOURCE" --tool codex --yes
test "$PATH" = "$original:$HOME/.dev-workflows/bin"
dev-workflows doctor
''', "y\n")
        require("12/12" in text and f"dev-workflows {VERSION}" in text and "独立子进程 · 通过" in text and "python child ok" in text,
                f"{name} current shell and inherited script")
        require("无需重复加载" in text and "已保留现有" not in text, f"{name} misclassified its own shell function")
        require("任意目录运行 dev-workflows doctor" in text, f"{name} list advice after cd")
        shell('! command -v dev-workflows')
        text = shell('source "$HOME/.dev-workflows/shell/activate.sh" && dev-workflows doctor')
        require("12/12" in text, f"{name} later shell")
        installed = snapshot(home)
        for startup, check in [("function dev-workflows { printf original; }",
                                'test "$(dev-workflows)" = original'),
                               ("alias dev-workflows='printf personal'",
                                'alias dev-workflows | grep personal')]:
            shell(f'original="$PATH"\n{startup}\n{entry} --tool codex --yes\ntest "$original" = "$PATH" && {check}')
            require(snapshot(home) == installed, f"{name} re-install changed files")
        shell("""source "$HOME/.dev-workflows/shell/activate.sh"
function dev-workflows { printf custom; }
source "$HOME/.dev-workflows/shell/activate.sh"
test "$(dev-workflows)" = custom""")
        shell("""original="$PATH"
source "$HOME/.dev-workflows/shell/activate.sh" && dev-workflows uninstall --yes &&
! command -v dev-workflows && test "$original" = "$PATH" """)
        require(snapshot(home) == before, f"{name} changed existing shell profiles")
        shell(f"{entry} --tool codex --command-mode off --yes && ! command -v dev-workflows")
        run("uninstall")
        require(snapshot(home) == before, "disabled session")
        text = shell(f"""{entry} --tool codex --yes
"$DW_BUNDLE/dev-workflows" uninstall --yes
dev-workflows version
test "$?" = 127 && ! command -v dev-workflows""")
        require("已清理当前终端的临时入口" in text and snapshot(home) == before, "stale session function")
        print(f"PASS · {name} · same terminal, cd, PATH, cancel, aliases, later terminal, uninstall")
        for directory in (".local/bin", "bin"):
            target = home / directory
            target.mkdir(mode=0o700, parents=True)
            original = snapshot(home)
            env["PATH"] = str(target) + os.pathsep + original_path
            text = shell(f"{entry} --tool codex --yes && cd / && dev-workflows version")
            require(VERSION in text and "当前终端可用" in text and "已保留现有" not in text,
                    f"{name} installed command on PATH misreported as a conflict")
            if directory == "bin":
                require("~/bin/dev-workflows 转发" in text, f"{name} missing launcher confirmation")
            require("12/12" in shell("cd / && dev-workflows doctor"), f"{name} fresh PATH")
            require("python child ok" in invoke([sys.executable, "-I", "-B", env["DW_PROBE"]]),
                    f"{name} external Python interpreter")
            login = ["-dil"] if name == "zsh" else ["--noprofile", "--norc", "-il"]
            result = invoke([program, *login, "-c", "cd / && env dev-workflows doctor --check-command"])
            require("独立子进程 · 通过" in result, f"{name} login with existing PATH")
            text = shell('source "$HOME/.dev-workflows/shell/activate.sh" && dev-workflows version')
            require("当前终端可用" in text and "已保留现有" not in text, f"{name} false PATH conflict")
            run("uninstall")
            require(snapshot(home) == original, f"{name} left PATH files")
            target.rmdir()
            if directory == ".local/bin":
                target.parent.rmdir()
            env["PATH"] = original_path
        require(snapshot(home) == before, f"{name} cleanup")
        print(f"PASS · {name} · independent new terminals with ~/.local/bin and ~/bin")


def verify_new_user(package, project, parent):
    """Freshly launched shells and scripts never inherit the install process."""
    home = project.parent / "new user"
    home.mkdir(mode=0o700)
    initial = os.defpath
    exe = package / "dev-workflows"
    manager = home / ".dev-workflows/manager/dev-workflows"
    env = dict(parent, HOME=str(home), USERPROFILE=str(home), CFFIXED_USER_HOME=str(home),
               ZDOTDIR=str(home), CODEX_HOME=str(home / ".codex"), CLAUDE_CONFIG_DIR=str(home / ".claude"),
               XDG_CONFIG_HOME=str(home / ".config"), PATH=initial, DW_HOME=str(home), DW_BUNDLE=str(package),
               HISTFILE=os.devnull, TERM="dumb", DW_PYTHON=sys.executable)
    probe = project.parent / "child.py"

    def invoke(args, data="", code=0):
        p = subprocess.run(args, cwd=project, env=env, input=data, text=True, timeout=40,
                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        require(p.returncode == code, f"{args} exited {p.returncode}\n{p.stdout}")
        return p.stdout

    invoke([exe, "version"])
    baseline = snapshot(home)
    out = invoke([exe, "setup", "--tool", "codex"], "y\n")
    require("推荐安装" in out and "12/12" in out, "fresh wizard")
    for name in ("zsh", "bash"):
        shell = shutil.which(name, path=initial)
        if not shell:
            print(f"SKIP · {name} missing")
            continue
        for flags in ("-ic", "-lic"):
            # macOS normally runs its login profiles. Suppress only global
            # zsh files for the non-login case.
            args = [shell] + (["-d"] if name == "zsh" and flags == "-ic" else [])
            reply = invoke([*args, flags, """
test "$HOME" = "$DW_HOME" || exit 5
cd / || exit 6
dev-workflows version && env dev-workflows doctor --check-command --environment terminal &&
"$DW_PYTHON" -I -B "$DW_PROBE"
"""])
            require(f"dev-workflows {VERSION}" in reply and "独立子进程 · 通过" in reply and
                    "新终端 本次通过" in reply and "python child ok" in reply, f"cold {name} {flags} did not resolve the manager")
            print(f"PASS · recommended · fresh {name} {flags} · env and Python")
    require(shutil.which("dev-workflows", path=initial) is None, "system already provides this command")
    invoke([manager, "doctor", "--check-command"], code=1)
    invoke(["/bin/sh", "-c", "dev-workflows version"], code=127)
    before = snapshot(home)
    require("python child ok" in invoke([manager, "exec", "--", sys.executable, "-I", "-B", probe]),
            "independent Python via child-only PATH")
    require("独立子进程 · 通过" in invoke(
        [manager, "exec", "--", "/bin/sh", "-c", "dev-workflows doctor --check-command"]),
        "independent sh via child-only PATH")
    require(snapshot(home) == before, "exec changed the installation")
    invoke([exe, "uninstall", "--yes"])
    require(snapshot(home) == baseline, "fresh wizard left managed files")
    print("PASS · independent empty PATH lookup fails cleanly · exec for sh and Python · uninstall")

    # Regression: Bash used to cache a deleted ~/bin target and incorrectly
    # advertise it as live after selecting c bash. Also exercise an explicit
    # removal, which genuinely needs cache invalidation in the same shell.
    bash = shutil.which("bash", path=initial)
    if not bash:
        return
    bindir = home / "bin"
    bindir.mkdir(mode=0o700)
    env["PATH"] = str(bindir) + os.pathsep + initial
    original = snapshot(home)
    reply = invoke([bash, "--noprofile", "--norc", "-ic", """
set -eu
source "$DW_BUNDLE/setup.bash" --tool codex
dev-workflows version
test "$(hash -t dev-workflows)" = "$HOME/bin/dev-workflows"
hash -p /bin/echo unchanged_hash
source "$DW_BUNDLE/setup.bash" --tool codex
test -x "$HOME/bin/dev-workflows"
test "$(hash -t unchanged_hash)" = /bin/echo
test -f "$HOME/.bashrc" && test -f "$HOME/.bash_profile"
dev-workflows version
env dev-workflows doctor --check-command
"$DW_PYTHON" -I -B "$DW_PROBE"
"""], "c auto\ny\nc bash\ny\n")
    require("当前终端可用" in reply and "python child ok" in reply, "Bash lost its registered launcher")
    require("python child ok" in invoke([sys.executable, "-I", "-B", probe]), "new script lost ~/bin")
    require("独立子进程 · 通过" in invoke(["/bin/sh", "-c", "dev-workflows doctor --check-command"]),
            "new script after adding Bash")
    reply = invoke([bash, "--noprofile", "--norc", "-ic", """
set -eu
dev-workflows version
test "$(hash -t dev-workflows)" = "$HOME/bin/dev-workflows"
source "$DW_BUNDLE/setup.bash" --tool codex --command-mode temporary --yes
test ! -e "$HOME/bin/dev-workflows"
dev-workflows version
env dev-workflows doctor --check-command
hash -p "$HOME/bin/dev-workflows" dev-workflows
unset -f dev-workflows
source "$HOME/.dev-workflows/shell/activate.sh"
dev-workflows version
env dev-workflows doctor --check-command
"""])
    require(reply.count("独立子进程 · 通过") == 2 and "已保留现有" not in reply, "Bash trusted a deleted entry")
    invoke([exe, "uninstall", "--yes"])
    require(snapshot(home) == original, "existing ~/bin directory not restored")
    bindir.rmdir()
    env["PATH"] = initial
    print("PASS · cached Bash launcher · additive setup · reset · manual reactivation · clean")

    # Debian's default login profile prepends ~/.local/bin after ~/bin.
    # Reproduce the priority change on any Unix host without sourcing real profiles.
    profile = home / ".profile"
    profile.write_text("""if [ -d "$HOME/bin" ]; then PATH="$HOME/bin:$PATH"; fi
if [ -d "$HOME/.local/bin" ]; then PATH="$HOME/.local/bin:$PATH"; fi
export PATH
""", encoding="utf-8")
    bindir.mkdir(mode=0o700)
    other = bindir / "dev-workflows"
    other.write_text("#!/bin/sh\nprintf personal\n", encoding="utf-8")
    other.chmod(0o700)
    baseline = snapshot(home)
    login = [bash, "--noprofile", "--norc", "-c",
             '. "$HOME/.profile"; cd /; test "$(command -v dev-workflows)" = "$HOME/bin/dev-workflows" && dev-workflows']
    require(invoke(login) == "personal", "initial login precedence")
    for path in [initial, str(bindir) + os.pathsep + initial]:
        env["PATH"] = path
        text = invoke([exe, "setup", "--tool", "codex"], "y\n")
        require("保留同名" in text and "12/12" in text, "no conflict notice")
        require(not (home / ".local").exists() and not (home / ".dev-workflows/bin").exists(),
                "changed login priority")
        require(invoke(login) == "personal", "new login displaced original name")
        require(VERSION in invoke([manager, "version"]), "private manager unavailable")
        probe = json.loads(invoke([manager, "doctor", "--check-command", "--json"], code=1))
        require(probe["commandAccess"]["lookup"] == "conflict" and
                probe["commandAccess"]["childProcess"] == "not-run", "unsafe name resolution")
        invoke([manager, "uninstall", "--yes"])
        require(snapshot(home) == baseline and invoke(login) == "personal", "command changed after uninstall")
    print("PASS · conditional login · active and dormant commands preserved · private manager")


def verify_console(binary, project, env, home, before):
    """A real terminal must ask before applying, even on a pasted invocation."""
    import pty
    import select
    import time

    def interact(argv, exchanges):
        master, slave = pty.openpty()
        try:
            with subprocess.Popen(argv, stdin=slave, stdout=slave, stderr=slave,
                                  env=env, cwd=project) as process:
                try:
                    limit = time.monotonic() + 35
                    output = b""
                    for marker, reply in exchanges:
                        expected = marker.encode()
                        while expected not in output:
                            left = limit - time.monotonic()
                            require(left > 0 and select.select([master], [], [], left)[0],
                                    f"missing console prompt {marker!r} in {output[-300:]!r}")
                            output += os.read(master, 65536)
                        output = output.split(expected, 1)[1]
                        os.write(master, reply.encode() + b"\n")
                    # Drain the PTY until exit. Darwin may block a writer
                    # once the console buffer fills after the last prompt.
                    while process.poll() is None:
                        require(time.monotonic() < limit, f"console timed out {output[-300:]!r}")
                        if select.select([master], [], [], 0.1)[0]:
                            output += os.read(master, 65536)
                    require(process.returncode == 0, f"console failed {output[-300:]!r}")
                finally:
                    if process.poll() is None:
                        process.kill()
        finally:
            os.close(master)
            os.close(slave)

    cmd = [binary, "install", "--tool", "codex"]
    interact(cmd, [("即将执行 install", "dev-workflows uninstall --yes")])
    require(snapshot(home) == before, "pasted command approved changes")
    interact(cmd, [("即将执行 install", "y")])
    installed = snapshot(home)
    require(installed != before, "install not confirmed")
    interact([binary, "uninstall"], [("即将执行 uninstall", "")])
    require(snapshot(home) == installed, "blank reply uninstalled files")
    interact([binary, "uninstall"], [("即将执行 uninstall", "y")])
    require(snapshot(home) == before, "console uninstall changed original files")
    print("PASS · real terminal · cancel pasted command, confirm install, cancel and confirm uninstall")


def verify_powershell(home, package, project, invoke, run, env, before):
    shell = shutil.which("pwsh") or shutil.which("powershell")
    if not shell:
        print("SKIP · PowerShell not found")
        return
    env.update(DW_BUNDLE=str(package), DW_PROJECT=str(project), POWERSHELL_TELEMETRY_OPTOUT="1",
               POWERSHELL_UPDATECHECK="Off", PSModuleAnalysisCachePath=str(project.parent / "module-cache"))
    script = r"""
$ErrorActionPreference = 'Stop'
if ($HOME -ne $env:USERPROFILE) { throw "unexpected home" }
$initial = $env:PATH
Set-Location -LiteralPath $env:DW_BUNDLE
. .\setup.ps1 --tool codex --dry-run
if (Get-Command dev-workflows -ErrorAction SilentlyContinue) { throw "preview loaded a command" }
. .\setup.ps1 --tool codex --yes
if ($LASTEXITCODE) { throw "setup failed" }
Set-Location -LiteralPath $env:DW_PROJECT
$report = dev-workflows doctor --check-command --json | ConvertFrom-Json
if ($report.verification[0].verifiedSkills -ne 12 -or $report.commandAccess.childProcess -ne "passed" -or
    $env:PATH -cne "$initial;$HOME\.dev-workflows\bin") { throw "postflight" }
. "$env:DW_BUNDLE\setup.ps1" --tool codex --yes
if ($env:PATH -cne "$initial;$HOME\.dev-workflows\bin") { throw "duplicate PATH" }
$native = Get-Command dev-workflows.exe -CommandType Application
if ($native.Path -ne "$HOME\.dev-workflows\bin\dev-workflows.exe") { throw "incorrect command" }
if ((& $native.Path doctor --check-command --json | ConvertFrom-Json).commandAccess.childProcess -ne 'passed') {
    throw "native command failed"
}
& "$env:DW_BUNDLE\dev-workflows.exe" uninstall --yes
dev-workflows version
if ($LASTEXITCODE -ne 127 -or $env:PATH -cne $initial -or (Get-Command dev-workflows -ErrorAction SilentlyContinue)) {
    throw "stale session"
}
. "$env:DW_BUNDLE\setup.ps1" --tool codex --yes
function global:dev-workflows { 'original' }
. "$HOME\.dev-workflows\shell\activate.ps1"
if ((dev-workflows) -ne 'original') { throw "replaced function" }
Set-Alias -Name dev-workflows -Value Get-Location
. "$HOME\.dev-workflows\shell\activate.ps1"
if ((Get-Command dev-workflows).CommandType -ne 'Alias') { throw "replaced alias" }
"""
    invoke([shell, "-NoProfile", "-NoLogo", "-NonInteractive", "-Command", script])
    run("uninstall")
    require(all(snapshot(home).get(f) == data for f, data in before.items()), "personal profile changed")
    print("PASS · PowerShell · current session, PATH and existing aliases")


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
        original_readme = package / "README.md"
        original_readme.write_text("personal", encoding="ascii")
        with ZipFile(path) as archive:
            archive.extractall(package)
            for entry in archive.infolist():
                (package / entry.filename).chmod(entry.external_attr >> 16 & 0o777)
        require(original_readme.read_text("ascii") == "personal", "existing README overwritten")
        package = package / path.stem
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
        manager = home / ".dev-workflows/manager" / binary.name

        def check_suggestion(output, args):
            prefix = (r'& "$HOME\.dev-workflows\manager\dev-workflows.exe"' if system == "windows"
                      else '"$HOME/.dev-workflows/manager/dev-workflows"')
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
        # A working absolute path does not imply command lookup in a
        # separate process. Both reports must leave the installation intact.
        installed = snapshot(home)
        plain = run("doctor", command=manager)
        strict = json.loads(invoke([manager, "doctor", "--check-command", "--json"], code=1))
        require(plain["status"] == strict["status"] == "installed" and
                strict["commandAccess"]["lookup"] == "missing" and
                strict["commandAccess"]["childProcess"] == "not-run",
                "absolute-path check misreported a missing PATH entry")
        after = snapshot(home)
        require(after == installed, "command check modified installed files")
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

        if system == "windows":
            verify_powershell(home, package, project, invoke, run, env, before)
        else:
            verify_console(binary, project, env, home, before)
            verify_unix_sessions(home, package, project, invoke, run, env, before)
            verify_new_user(package, project, env)

        bindir = home / "bin"
        bindir.mkdir(mode=0o700)
        env["PATH"] = os.pathsep.join((str(bindir), os.defpath))
        if system == "windows":
            env["PATHEXT"] = ".EXE;.CMD"
        before = snapshot(home)
        data = run("setup", "--tool", "codex", "--yes")
        require(data["plan"]["manager"].get("commandMode") == "bin", "missing private bin command")
        check = run("doctor", "--check-command", command=manager)
        require(check["commandAccess"]["childProcess"] == "passed", "command lookup")
        if system == "windows":
            pwsh = shutil.which("pwsh") or shutil.which("powershell")
            if pwsh:
                result = invoke([pwsh, "-NoProfile", "-NonInteractive", "-Command",
                                 r'. "$HOME\.dev-workflows\shell\activate.ps1"'])
                require("Available on PATH" in result, "managed Windows launcher misidentified")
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
                startup = ["-di"] if shell == "zsh" else ["--noprofile", "-i"]
                result = invoke([executable, *startup, "-c", "cd / && dev-workflows version"])
                require(f"dev-workflows {VERSION}" in result, f"no command after {shell} startup")
                guard = """cd / || exit 1
env dev-workflows doctor --check-command || exit 2
"$DW_BUNDLE/dev-workflows" uninstall --yes || exit 3
dev-workflows version
test "$?" = 127 && ! command -v dev-workflows"""
                result = invoke([executable, *startup, "-c", guard])
                require("已清理当前终端的临时入口" in result, f"{shell} left a stale startup function")
                require(snapshot(home) == before, f"uninstall of {shell} entry")
                print(f"PASS · {shell} · new interactive terminal · script · external uninstall · clean")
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
