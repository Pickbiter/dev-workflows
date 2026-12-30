#!/usr/bin/env python3
"""Test native client loading using synthetic homes and a loopback-only model fixture.

This test never copies a login, sends a prompt to a real model, records a
request, or asks the client to execute a tool. The endpoint rejects each
request after counting occurrences of our own three instructions.
"""

import argparse
import gzip
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
from urllib.parse import urlsplit


def strings(value):
    if isinstance(value, str):
        yield value
    elif isinstance(value, list):
        for item in value:
            yield from strings(item)
    elif isinstance(value, dict):
        yield from strings(list(value.values()))


class Fixture(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        self.send_error(404)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        if not 0 < length <= 8 * 1024 * 1024:
            return self.send_error(413)
        body = self.rfile.read(length)
        endpoint = urlsplit(self.path).path
        if endpoint.endswith(("/responses", "/messages")):
            encoding = self.headers.get("Content-Encoding", "")
            if encoding == "gzip":
                body = gzip.decompress(body)
            elif encoding == "zstd":
                from compression import zstd
                body = zstd.decompress(body)
            content = "\n".join(strings(json.loads(body)))
            self.server.counts.append([content.count(line) for line in self.server.lines])
        error = b'{"type":"error","error":{"type":"invalid_request_error","message":"local fixture complete"}}'
        self.send_response(400)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(error)))
        self.end_headers()
        self.wfile.write(error)


def verify(binary, client, tool, custom):
    with tempfile.TemporaryDirectory(prefix="workflow-guidance-") as tmp:
        base = Path(tmp).resolve()
        home, project = base / "home", base / "empty"
        home.mkdir()
        project.mkdir()
        codex = home / ("codex work" if custom else ".codex")
        claude = home / ("claude work" if custom else ".claude")
        for folder in [codex, claude]:
            folder.mkdir(mode=0o700)
        env = {
            "HOME": str(home), "USERPROFILE": str(home), "TMPDIR": str(base),
            "CODEX_HOME": str(codex), "CLAUDE_CONFIG_DIR": str(claude),
            "PATH": os.defpath, "LANG": "en_US.UTF-8", "TERM": "dumb", "NO_COLOR": "1",
            "HTTP_PROXY": "http://127.0.0.1:1", "HTTPS_PROXY": "http://127.0.0.1:1",
            "NO_PROXY": "127.0.0.1,localhost", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
            "DISABLE_AUTOUPDATER": "1", "DO_NOT_TRACK": "1",
        }

        def manage(*args):
            return subprocess.check_output([binary, *args], cwd=project, env=env, text=True, timeout=20)

        lines = [line for line in manage("guidance").splitlines() if line and line[0].isdigit()]
        if len(lines) != 3:
            raise RuntimeError("Expected three guidance lines")
        with ThreadingHTTPServer(("127.0.0.1", 0), Fixture) as server:
            server.lines = lines
            url = "http://127.0.0.1:" + str(server.server_port)
            command = [client]
            if tool == "codex":
                (codex / "config.toml").write_text(
                    'model_provider = "fixture"\nmodel = "gpt-5"\n'
                    '[model_providers.fixture]\nname = "Local fixture"\n'
                    f'base_url = "{url}/v1"\nwire_api = "responses"\n'
                    'requires_openai_auth = false\nrequest_max_retries = 0\nstream_max_retries = 0\n',
                    encoding="utf-8",
                )
                command.extend(["exec", "--ephemeral", "--skip-git-repo-check", "--sandbox", "read-only"])
            else:
                env.update(ANTHROPIC_BASE_URL=url, ANTHROPIC_API_KEY="local-test-only")
                command.extend(["--print", "--no-session-persistence", "--strict-mcp-config",
                                "--setting-sources", "user", "--tools", "", "--"])
            command.append("Say OK.")
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                for phase, target in [("install", 1), ("keep", 1), ("disable", 0)]:
                    if phase == "install":
                        manage("install", "--tool", tool, "--pack", "all", "--yes",
                               "--profile-mode", "custom" if custom else "standard")
                    elif phase == "keep":
                        manage("install", "--tool", tool, "--guidance", "keep", "--yes")
                    else:
                        manage("update", "--tool", tool, "--guidance", "off", "--yes")
                    server.counts = []
                    run = subprocess.run(command, env=env, cwd=project, timeout=35,
                                         stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                                         stderr=subprocess.DEVNULL)
                    counts = server.counts
                    if not counts or counts[0] != [target] * 3:
                        raise RuntimeError(f"{tool} {phase}: expected {target} per line, got {counts}, exit {run.returncode}")
                    print(f"PASS · {tool} · {'custom' if custom else 'standard'} · {phase} · {counts[0]}", flush=True)
            finally:
                server.shutdown()
                thread.join()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, default=Path("bin/dev-workflows"))
    parser.add_argument("--codex", type=Path)
    parser.add_argument("--claude-code", type=Path)
    args = parser.parse_args()
    if not (args.codex or args.claude_code):
        parser.error("Provide --codex or --claude-code")
    for name, client in [("codex", args.codex), ("claude-code", args.claude_code)]:
        if client:
            for custom in (False, True):
                verify(args.binary.resolve(strict=True), client.absolute(), name, custom)


if __name__ == "__main__":
    main()
