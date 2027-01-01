"""Regression tests for exactly what a new user copies from the guide."""

import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
VERSION = json.loads((ROOT / "skills/catalog.json").read_text("utf-8"))["version"]
GUIDE = ROOT / "docs/quickstart.md"
BLOCK = re.compile(r"^```(sh|zsh|bash|powershell)\n(.*?)\n```$", re.M | re.S)


class InstallationGuide(unittest.TestCase):
    def test_one_installation_action_per_copy_button(self):
        for path in (ROOT / "README.md", ROOT / "README.en.md", GUIDE,
                     ROOT / "docs/usage.md", ROOT / "docs/cli.md", ROOT / "CONTRIBUTING.md"):
            text = path.read_text("utf-8")
            with self.subTest(file=path.name):
                self.assertEqual(text.count("```") % 2, 0)
                self.assertEqual(text.count("## 全新安装\n"), int(path == GUIDE))
                for _, block in BLOCK.findall(text):
                    self.assertNotRegex(block, r"(?m)^\s*#")
                    if re.search(r"dev-workflows(?:\.exe)? (setup|install|update|uninstall|rollback|recover|optimize)\b", block):
                        self.assertEqual(len(block.splitlines()), 1, block)
                        self.assertFalse("--dry-run" in block and "--yes" in block, block)
                        self.assertNotIn("&&", block)
                if path in (ROOT / "README.md", ROOT / "README.en.md", GUIDE):
                    blocks = [c for _, c in BLOCK.findall(text)]
                    for line in ("source ./setup.zsh", "source ./setup.bash", r". .\setup.ps1",
                                 "dev-workflows version", "dev-workflows doctor"):
                        self.assertEqual(blocks.count(line), 1, line)

    def test_process_lookup_and_opt_in_modes(self):
        for path in (ROOT / "README.md", ROOT / "README.en.md", GUIDE, ROOT / "docs/usage.md"):
            with self.subTest(file=path.name):
                text = path.read_text("utf-8")
                self.assertIn("dev-workflows doctor --check-command", [s for _, s in BLOCK.findall(text)])
                for part in ("IDE", "PATH", ".dev-workflows/"):
                    self.assertIn(part, text)
        guide = GUIDE.read_text("utf-8")
        self.assertIn(f"dev-workflows-{VERSION}-darwin-arm64/", guide)
        cli = (ROOT / "docs/cli.md").read_text("utf-8")
        for mode in ("auto", "off", "recommended", "temporary", "zsh", "zsh-login", "bash", "bash-login",
                     "pwsh", "powershell", "user-path",
                     "local-bin", "tools-bin", "scripts-bin", "commands", "environment"):
            self.assertIn(f"`c {mode}`", guide)
            self.assertIn(f"`{mode}`", cli)

    def test_recommended_scoped_launch_and_legacy_upgrade(self):
        for doc in ("README.md", "README.en.md", "docs/quickstart.md", "docs/usage.md"):
            text = (ROOT / doc).read_text("utf-8")
            for token in ("`c 1`", "`c 2`", "`c 3`", "exec --"):
                self.assertIn(token, text, doc)
        guide = GUIDE.read_text("utf-8")
        self.assertIn("0.1.0 至 0.1.7", guide)
        self.assertIn("`c zsh,bash`", guide)
        self.assertIn("--command-mode recommended", guide)
        self.assertIn("`.bash_login`", guide)
        self.assertIn("`.profile`", guide)
        usage = (ROOT / "docs/usage.md").read_text("utf-8")
        self.assertIn('exec -- /bin/sh -c', usage)
        self.assertIn("exec -- powershell.exe -NoProfile", usage)

    def test_private_manager_conflicts_and_scoped_checks(self):
        for doc in ("README.md", "README.en.md", "docs/quickstart.md", "docs/usage.md"):
            with self.subTest(doc=doc):
                text = (ROOT / doc).read_text("utf-8")
                for token in (".dev-workflows/manager/dev-workflows", r".dev-workflows\manager\dev-workflows.exe",
                              "i vscode", "i cursor", "i all", ".dev-workflows/launchers/", "--environment ide"):
                    self.assertIn(token, text)
                for _, cmd in BLOCK.findall(text):
                    self.assertNotIn("$HOME/.local/bin/dev-workflows", cmd)
                    self.assertNotIn(r"$HOME\.local\bin\dev-workflows.exe", cmd)
        guide = GUIDE.read_text("utf-8")
        self.assertIn("update --command-mode off --dry-run", guide)
        self.assertIn("同名冲突", guide)
        usage = (ROOT / "docs/usage.md").read_text("utf-8")
        for scope in ("terminal", "script", "ide-terminal", "ide"):
            self.assertIn(f"doctor --check-command --environment {scope}`", usage)
        cli = (ROOT / "docs/cli.md").read_text("utf-8")
        for value in ("--ide-launcher", "commandConflict", "privateOnly", "disable-planned", "disabled", "disable-failed", "compat"):
            self.assertIn(value, cli)

    def test_each_target_has_one_automatic_checksum(self):
        commands = [cmd for _, cmd in BLOCK.findall(GUIDE.read_text("utf-8")) if "SHA256SUMS" in cmd]
        self.assertEqual(len(commands), 6)
        for system in ("darwin", "linux", "windows"):
            for arch in ("arm64", "amd64"):
                file = f"dev-workflows-{VERSION}-{system}-{arch}.zip"
                with self.subTest(target=file):
                    (cmd,) = [c for c in commands if file in c.replace("[.]", ".")]
                    self.assertEqual(len(cmd.splitlines()), 1)
                    if system == "windows":
                        self.assertIn(f"Get-FileHash -LiteralPath .\\{file} -Algorithm SHA256", cmd)
                        self.assertIn(f".Hash + '  {file}'", cmd)
                        self.assertIn("throw 'SHA256 FAIL'", cmd)
                        continue
                    utility = "shasum -a 256" if system == "darwin" else "sha256sum"
                    pattern = file.replace(".", "[.]")
                    expected = f"grep -E '^[[:xdigit:]]{{64}}  {pattern}$' SHA256SUMS | {utility} -c -"
                    self.assertEqual(cmd, expected)
                    if not shutil.which(utility.split()[0]) or not shutil.which("grep") or os.name == "nt":
                        continue
                    with tempfile.TemporaryDirectory() as directory:
                        raw = b"fixture"
                        root = Path(directory)
                        (root / "SHA256SUMS").write_text(
                            f"{hashlib.sha256(raw).hexdigest()}  {file}\n{'0'*64}  other.zip\n", encoding="ascii")
                        for good in (True, False):
                            (root / file).write_bytes(raw if good else b"changed")
                            reply = subprocess.run(["/bin/sh", "-c", expected], cwd=root, timeout=15,
                                                   capture_output=True, env={"PATH": os.environ["PATH"], "HOME": directory})
                            self.assertEqual(reply.returncode == 0, good, reply)
                            self.assertEqual(b"OK" in reply.stdout, good, reply)
