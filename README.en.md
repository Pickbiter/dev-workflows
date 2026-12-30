# dev-workflows

Bring 12 development skills to Codex, Claude Code and Cursor. Install once for your user account, then use the skills across repositories. Start with an idea, design an interaction, review a patch, or go straight from an approved ticket and UI design to implementation and local tests.

[中文](README.md) · [Download v0.1.3](https://github.com/MichaelYao129/dev-workflows/releases/tag/v0.1.3) · [MIT](LICENSE)

The CLI output, skill instructions, menus and detailed guides are primarily in Chinese. You can request an English response in your prompt.

## Install

1. Download a ZIP from the [release assets](https://github.com/MichaelYao129/dev-workflows/releases/tag/v0.1.3) for `darwin` (macOS), `windows` or `linux`. Choose `arm64` for Apple silicon or another ARM64 system, and `amd64` for x86-64. The release includes a standalone executable. The source archives require a build.
2. Compare the ZIP's SHA-256 with the matching entry in [SHA256SUMS](https://github.com/MichaelYao129/dev-workflows/releases/download/v0.1.3/SHA256SUMS). Use `shasum -a 256 FILE.zip` on macOS, `sha256sum FILE.zip` on Linux or `Get-FileHash FILE.zip -Algorithm SHA256` in PowerShell. This release has no development certificate signature or notarization.
3. Extract the ZIP and open a terminal in that directory. Keep this copy for upgrades and removal.

For a **new installation**, preview all 12 skills for the clients detected on your machine.

```sh
./dev-workflows install --tool all --pack all --dry-run
```

Check the paths and selected clients. To install for one client, replace `all` after `--tool` with `codex`, `claude-code` or `cursor` in both commands. Run the following when ready.

```sh
./dev-workflows install --tool all --pack all
./dev-workflows doctor
```

In Windows PowerShell use `.\dev-workflows.exe` in place of `./dev-workflows`. The manager is installed to `~/.local/bin`. It leaves your shell settings and `PATH` unchanged. Use the executable in the extracted directory if your shell cannot find it.

For a team with approved requirements and designs, `--pack engineering --pack quality` installs nine skills including `core`. Omitting `--pack` installs the four core skills. The other packs are `product` and `design`.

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

For upgrades from 0.1.0 through 0.1.2, use the **newly extracted executable**. Each command below is a separate preview. Review the output and remove `--dry-run` from the one you intend to run.

```sh
./dev-workflows update --version 0.1.3 --dry-run
./dev-workflows rollback --dry-run
./dev-workflows recover --dry-run
./dev-workflows uninstall --scope user --dry-run
```

- Updates use bundled content and keep the installed client and pack selections. Rollback covers the last effective update. Use `recover` for interrupted changes reported by `doctor`.
- New installations try to add [session guidance](docs/session-guidance.md) where this can be done safely. Use `--guidance off` to skip it. Upgrades keep existing preferences unless you explicitly select `--guidance auto` or another mode.
- The manager targets standard local user directories. It stops on conflicts with managed content and leaves existing personal instructions intact. Project-level installation and automatic downloads are outside the scope of this release.
- Cursor rule activation needs verification in the editor. Both Windows packages have been cross-compiled and checked as archives. Native Windows execution remains unverified.

## Build from source

Use Git and Go 1.25 or later.

```sh
git clone https://github.com/MichaelYao129/dev-workflows.git
cd dev-workflows
go mod download
go build -trimpath -buildvcs=false -o bin/ ./cmd/dev-workflows
./bin/dev-workflows list
```

[Installation and upgrades](docs/quickstart.md) · [Usage](docs/usage.md) · [CLI reference](docs/cli.md) · [Contributing](CONTRIBUTING.md) · [Report an issue](https://github.com/MichaelYao129/dev-workflows/issues)

Released under the [MIT License](LICENSE). Third-party licenses and notices are included in the distribution archives.
