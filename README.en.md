# dev-workflows

Bring 12 development skills to Codex, Claude Code and Cursor. Install once for your user account, then use the skills across repositories. Start with an idea, design an interaction, review a patch, or go straight from an approved ticket and UI design to implementation and local tests.

[中文](README.md) · [Download v0.1.8](https://github.com/Pickbiter/dev-workflows/releases/tag/v0.1.8) · [MIT](LICENSE)

The CLI output, skill instructions, menus and detailed guides are primarily in Chinese. You can request an English response in your prompt.

## Install

1. Download a ZIP from the [release assets](https://github.com/Pickbiter/dev-workflows/releases/tag/v0.1.8) for `darwin` (macOS), `windows` or `linux`. Choose `arm64` for Apple silicon or another ARM64 system, and `amd64` for x86-64. The release includes a standalone executable. The source archives require a build.
2. Save the matching [SHA256SUMS](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/SHA256SUMS) beside the ZIP. Use the [single checksum command for your platform and architecture](docs/quickstart.md#下载和校验). Extract the whole ZIP only after `OK`. These builds are unsigned and have no notarization.
3. Open the versioned folder bearing the ZIP name, then open a terminal beside the executable and setup scripts. Run **one** of these commands to install and enable the manager in the current shell.

**Zsh**

```zsh
source ./setup.zsh
```

**Bash**

```bash
source ./setup.bash
```

**Windows PowerShell** (include the leading dot and space)

```powershell
. .\setup.ps1
```

You can also double-click `安装工作流.command` on macOS or `dev-workflows.exe` on Windows, then choose whether to open a temporary shell. Running `./dev-workflows setup` or `.\dev-workflows.exe setup` on its own starts the wizard in a child process. Follow its activation instructions to enable the command in the parent terminal.

The wizard selects clients with a detected program and all 12 skills. A leftover profile alone stays unchecked. Choose `t 1,3` for Codex and Cursor, `t 2` for Claude Code, or `t all` for all three. Choose `p 4,5` for engineering, quality and core. Use `d` for file paths. Confirm with `y` or press Enter to cancel. For a nonstandard `CODEX_HOME` or `CLAUDE_CONFIG_DIR`, choose `l custom` for an existing private directory under your home or `l standard` for the standard layout. Keep the original environment when maintaining a custom installation.

The first interactive setup previews **Recommended** (`c 1`). It can place forwarders in existing, safe `~/.local/bin` and `~/bin` directories on PATH. It never creates either directory. It also checks which login and interactive startup files it can safely add, and may offer Linux user service settings or a Windows user PATH addition. Existing files stay intact. Review the preview before pressing `y`. Use `c 2` for temporary activation or `c 3` for the manager and skills only. Scripted `setup --yes` uses conservative `auto` unless you request `--command-mode recommended`.

If setup reports a name conflict, keep using the original command and skip the short commands below. Run `"$HOME/.dev-workflows/manager/dev-workflows" doctor` on macOS or Linux, or `& "$HOME\.dev-workflows\manager\dev-workflows.exe" doctor` in PowerShell. Skills remain available in the client.

To launch VS Code or Cursor with a scoped PATH, choose `i vscode`, `i cursor` or `i all` in setup. Fully exit the editor and run its script in `~/.dev-workflows/launchers/`. Use `i off` to remove these launchers. Editor settings and workspace files stay untouched. Add `--environment terminal`, `--environment script`, `--environment ide-terminal` or `--environment ide` to `doctor --check-command` in the corresponding environment. Only that invocation is tested.

Change directories and verify the manager.

```sh
dev-workflows version
```

Then check the installation.

```sh
dev-workflows doctor
```

Expect `12/12` per client for all packs. A later check of 9 skills retains the 3 unselected ones. The total stays at 12. Reload Cursor and start a fresh conversation.

Running `doctor` by absolute path checks the installation. If the command directory is missing from PATH, this can succeed while `doctor --check-command` exits with `1`. Test lookup in each terminal, script runner or IDE process task that will use the manager.

```sh
dev-workflows doctor --check-command
```

A terminal can pass `~/.dev-workflows/bin` to its children. An unrelated task may have a separate PATH. Test a fresh terminal and a real IDE process task. If a task lacks the command directory, launch the script with a child-only PATH. For example, on macOS or Linux run the following check.

```sh
"$HOME/.dev-workflows/manager/dev-workflows" exec -- /bin/sh -c 'dev-workflows doctor --check-command'
```

You can also launch a trusted program directly with `exec --` followed by its executable and arguments. On Windows use `& "$HOME\.dev-workflows\manager\dev-workflows.exe" exec --` followed by the program. Fully exit any running IDE first. For a conflicting name use the absolute path to the manager. Skills work independently of PATH.

## Try a skill

Open a fresh session and try a task with an observable result.

> Summarize progress and blockers in two sentences using only this message. The login endpoint is ready. All 18 unit tests passed. We are waiting for an SMS test account. Respond in English.

Check the client's tool log for the selected skill and any unexpected project access. To choose the skill yourself, use the relevant menu or invocation.

| Client | Explicit selection |
|---|---|
| Codex | Type `$report-progress` or look in `/skills` |
| Claude Code | Type `/report-progress` |
| Cursor | Type `/` in Agent chat and search for `report-progress` |

Try `design-interactions` for an app's offline retry flow, `implement-feature` for a confirmed backend contract, or `review-code` for a read-only patch review. See the [skill catalog](skills/catalog.json) and [practice project](examples/request-248/README.md). A successful `doctor` check verifies the installed files. Automatic selection and execution depend on the client, model and context.

## Manage an installation

Upgrades preserve registered preferences. A verified former manager at `~/.local/bin/dev-workflows` becomes a compatibility entry when there is no name conflict. If another command is detected, migration stops. Review `update --command-mode off --dry-run` before choosing to retire the former path and its entries. Update any scripts that depend on them.

For upgrades from 0.1.0 through 0.1.7, use the **newly extracted executable**. Review the preview, then run it again without `--dry-run` to apply.

```sh
./dev-workflows update --version 0.1.8 --dry-run
```

Other previews include `./dev-workflows optimize --dry-run`, `./dev-workflows rollback --dry-run`, `./dev-workflows recover --dry-run` and `./dev-workflows uninstall --dry-run`. Terminal writes prompt for confirmation. `--yes` skips it. Noninteractive and JSON automation keep their previous behavior.

- Updates use bundled content and keep the installed client and pack selections. Rollback covers the last effective update or optimization. Use `recover` for interrupted changes reported by `doctor`.
- New installations try to add [session guidance](docs/session-guidance.md) where this can be done safely. Use `--guidance keep` to skip new guidance while keeping existing rules. `--guidance off` removes unchanged managed guidance. Upgrades keep existing preferences unless you explicitly select `--guidance auto` or another mode.
- The manager targets local user directories. It stops on conflicts with managed content and leaves existing personal instructions intact. Project-level installation and automatic downloads are outside the scope of this release.
- Cursor rule activation needs verification in the editor. Both Windows packages have been cross-compiled and checked as archives. Native Windows execution remains unverified.

If you installed Cursor first, `optimize` can replace registered standalone copies with shared packs of the same version. Preview the affected files and provider. An effective `update` or `optimize` replaces the single rollback snapshot. The ZIP includes the practice project and its Python acceptance checks.

## Build from source

Use Git and Go 1.25 or later.

```sh
git clone https://github.com/Pickbiter/dev-workflows.git
cd dev-workflows
go mod download
go build -trimpath -buildvcs=false -o bin/ ./cmd/dev-workflows
./bin/dev-workflows list
```

[Installation and upgrades](docs/quickstart.md) · [Usage](docs/usage.md) · [CLI reference](docs/cli.md) · [Contributing](CONTRIBUTING.md) · [Report an issue](https://github.com/Pickbiter/dev-workflows/issues)

Released under the [MIT License](LICENSE). Third-party licenses and notices are included in the distribution archives.
