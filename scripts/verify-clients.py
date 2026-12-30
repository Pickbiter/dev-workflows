#!/usr/bin/env python3
"""Check native discovery in a temporary home. No user prompts or model calls."""

import argparse
from collections import Counter
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def isolated_env(base):
    env = {k: os.environ[k] for k in ("PATH", "SystemRoot", "SYSTEMROOT", "WINDIR", "PATHEXT") if k in os.environ}
    home = base / "home"
    home.mkdir()
    (home / ".codex").mkdir()
    temp = base / "tmp"
    temp.mkdir()
    env.update({
        "HOME": str(home), "USERPROFILE": str(home),
        "CODEX_HOME": str(home / ".codex"), "CLAUDE_CONFIG_DIR": str(home / ".claude"),
        "TMPDIR": str(temp), "TEMP": str(temp), "TMP": str(temp),
        "APPDATA": str(home / "appdata"), "LOCALAPPDATA": str(home / "local"),
        "TERM": "dumb", "LANG": "en_US.UTF-8", "NO_COLOR": "1",
        "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1",
    })
    return env


def exchange(argv, messages, project, env):
    # Keep stdin open between initialization and discovery. Some clients
    # cancel outstanding queries immediately when stdin reaches EOF.
    with subprocess.Popen(argv, cwd=project, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, text=True, encoding="utf-8") as proc:
        timer = threading.Timer(25, proc.kill)
        timer.start()
        try:
            for message, accepts in messages:
                proc.stdin.write(json.dumps(message) + "\n")
                proc.stdin.flush()
                if accepts is None:
                    continue
                for line in proc.stdout:
                    response = json.loads(line)
                    if accepts(response):
                        break
                else:
                    raise RuntimeError("未收到预期的本地客户端响应，请核对该客户端的协议版本")
            proc.stdin.close()
            check(proc.wait() == 0, "客户端启动或退出异常")
            return response
        finally:
            timer.cancel()
            if proc.poll() is None:
                proc.kill()


def codex_commands(binary, project, env, catalog=None):
    init = {"clientInfo": {"name": "dev_workflows_discovery", "version": "1.0.0"}}
    query = {"cwds": [str(project)], "forceReload": True}
    response = exchange([binary, "app-server", "--stdio"], [
        ({"id": 1, "method": "initialize", "params": init}, lambda r: r.get("id") == 1),
        ({"method": "initialized", "params": {}}, None),
        ({"id": 2, "method": "skills/list", "params": query}, lambda r: r.get("id") == 2),
    ], project, env)
    [group] = response["result"]["data"]
    check(not group.get("errors"), "Codex 报告技能加载错误")
    enabled = [s for s in group["skills"] if s["scope"] == "user" and s["enabled"]]
    if catalog is not None:
        for skill in enabled:
            name = skill["name"]
            if name not in catalog:
                continue
            path = Path(env["HOME"]) / ".agents/skills" / name / "SKILL.md"
            check(Path(skill["path"]).resolve() == path.resolve(), f"Codex 技能来源不符 {name}")
            description = path.read_text(encoding="utf-8").splitlines()[2].removeprefix("description: ")
            interface = skill.get("interface") or {}
            check(skill["description"] == description and interface.get("shortDescription") == catalog[name]["summary"]
                  and interface.get("defaultPrompt") == f"${name} {catalog[name]['prompt']}",
                  f"Codex 候选描述或显式提示不符 {name}")
    return [s["name"] for s in enabled]


def claude_commands(binary, project, env):
    message = {"type": "control_request", "request_id": "local-discovery", "request": {"subtype": "initialize"}}
    response = exchange([
        binary, "--print", "--verbose", "--input-format", "stream-json", "--output-format", "stream-json",
        "--no-session-persistence", "--strict-mcp-config", "--setting-sources", "user",
    ], [(message, lambda r: r.get("type") == "control_response" and
         r.get("response", {}).get("request_id") == "local-discovery")], project, env)
    return [entry["name"] for entry in response["response"]["response"]["commands"]]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, default=Path("bin/dev-workflows.exe" if os.name == "nt" else "bin/dev-workflows"))
    parser.add_argument("--codex", type=Path, help="本地 Codex CLI 路径")
    parser.add_argument("--claude-code", type=Path, help="本地 Claude Code CLI 路径")
    args = parser.parse_args()
    binary = args.binary.resolve(strict=True)

    with tempfile.TemporaryDirectory(prefix="dev-workflows-") as tmp:
        base = Path(tmp).resolve()
        env = isolated_env(base)
        project = base / "empty-project"
        project.mkdir()

        def run(*command, expected_code=0):
            process = subprocess.run(
                [binary, *command, "--json"], env=env, cwd=project, timeout=25, stdout=subprocess.PIPE,
            )
            result = json.loads(process.stdout)
            check(process.returncode == expected_code, f"{command} 退出码异常 {process.returncode} {result.get('error', '')}")
            return result

        catalog = run("list")
        expected = {s["name"] for s in catalog["skills"]}
        print(f"dev-workflows {catalog['version']} · {len(expected)} skills")
        tools = ["--tool", "codex", "--tool", "claude-code", "--tool", "cursor", "--pack", "all"]
        preview = run("setup", *tools, "--dry-run")
        check(not any((base / "home/.codex").iterdir()) and len(list((base / "home").iterdir())) == 1,
              "预览修改了用户目录")
        alias = base / "home/.agents/skills/team/weekly/SKILL.md"
        alias.parent.mkdir(parents=True)
        original = b"---\nname: report-progress\ndescription: Existing weekly report\n---\nSample.\n"

        def verify_collision(source):
            if args.codex:
                client = str(args.codex.absolute())
                check(codex_commands(client, project, env).count("report-progress") == 1, "Codex 未发现预置同名技能")
            for operation in (("install", "--dry-run"), ("install",)):
                blocked = run(*operation, *tools, expected_code=1)
                check(blocked["plan"]["conflicts"] and not blocked.get("applied"), "未阻断重名安装")
                check(source.read_bytes() == original and not (base / "home/.dev-workflows").exists(),
                      "冲突阻断时修改了安装目录")
            if args.codex:
                check(codex_commands(client, project, env).count("report-progress") == 1, "阻断后 Codex 出现同名入口")

        alias.write_bytes(original)
        verify_collision(alias)
        alias.unlink()
        if os.name != "nt":
            linked = base / "home/resources/reporting/SKILL.md"
            linked.parent.mkdir(parents=True)
            linked.write_bytes(original)
            link = base / "home/.agents/skills/alias"
            link.symlink_to("../../resources/reporting", target_is_directory=True)
            verify_collision(linked)
            link.unlink()
        print("PASS · 安装前同名阻断，原文件保留")
        installed = run("setup", *tools, "--yes")
        verified = installed.get("verification", [])
        check({v["tool"] for v in verified} == {"codex", "cursor", "claude-code"} and
              all(v["expectedSkills"] == v["verifiedSkills"] == 12 and v["runtime"] == "unverified"
                  for v in verified), "逐端复核范围异常")
        check(installed["applied"] and installed["plan"]["newFiles"] == preview["plan"]["newFiles"], "安装与预览不符")
        check(run("install", *tools)["plan"]["newFiles"] == 0, "重复安装有变更")
        diagnostics = run("doctor", *tools)
        for tool in ("codex", "claude-code", "cursor"):
            paths = [base / "home" / e["root"] / name / "SKILL.md"
                     for e in diagnostics["plan"]["entries"] if e["tool"] == tool for name in e["skills"]]
            check(Counter(p.parent.name for p in paths if p.is_file()) == Counter(expected), f"{tool} 文件不匹配")
        print("PASS · 三工具安装、预览、诊断、文件清单和重复安装")
        receipt = base / "home/.dev-workflows/installs/cursor/quality.json"
        saved = receipt.read_bytes()
        receipt.unlink()
        issues = run("doctor", expected_code=1)["plan"]["entries"]
        missing = [(entry["tool"], entry["pack"]) for entry in issues if entry["state"] != "ok"]
        check(missing == [("cursor", "quality")] and not receipt.exists(), "默认诊断漏报或修改了缺失登记")
        repair = run("install", "--tool", "cursor", "--pack", "quality")
        check(repair["plan"]["newFiles"] == 1 and receipt.read_bytes() == saved, "补登记范围或内容不符")
        run("doctor")
        alias.write_bytes(original)
        check(run("doctor", expected_code=1)["plan"]["conflicts"] >= 1, "安装后的别名冲突未被发现")
        alias.unlink()
        print("PASS · 默认诊断发现共享登记丢失和安装后的重名，按包补回单份登记")
        for label, executable, discover in [
            ("Codex", args.codex, codex_commands), ("Claude Code", args.claude_code, claude_commands)
        ]:
            if executable is None:
                print(f"SKIP · {label} 未指定可执行文件")
                continue
            # Preserve executable symlink names used by multi-call binaries.
            client = str(executable.absolute())
            version = subprocess.check_output([client, "--version"], env=env, cwd=project, timeout=15, text=True).strip()
            kwargs = {"catalog": {s["name"]: s for s in catalog["skills"]}} if label == "Codex" else {}
            found = Counter(discover(client, project, env, **kwargs))
            wrong = [name for name in sorted(expected) if found[name] != 1]
            check(not wrong, f"{label} 缺失或重复 {wrong}")
            print(f"PASS · {version} · 原生清单包含 {len(expected)} 个唯一入口")
            with tempfile.TemporaryDirectory(prefix="workflow-profile-") as separate:
                custom = isolated_env(Path(separate).resolve())
                tool, key = ("codex", "CODEX_HOME") if label == "Codex" else ("claude-code", "CLAUDE_CONFIG_DIR")
                folder = Path(custom["HOME"]) / "profiles" / (tool + " work")
                folder.mkdir(parents=True, mode=0o700)
                custom[key] = str(folder)
                subprocess.run([binary, "setup", "--tool", tool, "--profile-mode", "custom", "--yes"],
                               env=custom, cwd=project, check=True, stdout=subprocess.DEVNULL, timeout=20)
                active = Counter(discover(client, project, custom, **kwargs))
                check(all(active[name] == 1 for name in expected), f"{label} 自定义配置目录入口异常")
                print(f"PASS · {label} · 自定义 {key} · {len(expected)} 个唯一入口")
        print("MANUAL · Cursor 菜单、三工具的自动选择及实际业务执行需另行验收")
        check(not any(project.iterdir()), "空项目产生了文件")


if __name__ == "__main__":
    main()
