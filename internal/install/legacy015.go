package install

import (
	_ "embed"
	"runtime"
)

// Keep exact bytes for old profile ownership, upgrades, recovery and rollback.
//
//go:embed legacy015/activate.sh
var oldUnixSession []byte

//go:embed legacy015/activate.ps1
var oldWindowsSession []byte

func oldActivation() file {
	if runtime.GOOS == "windows" {
		return file{baseDir + "/shell/activate.ps1", oldWindowsSession}
	}
	return file{baseDir + "/shell/activate.sh", oldUnixSession}
}

// Command entries are finite, deterministic files. No directory from PATH,
// command output or user-provided path is used as a write destination.
func legacyCommandFiles() map[string]file {
	if runtime.GOOS == "windows" {
		init := []byte("# Managed by dev-workflows. Only exposes this command.\r\n" +
			"if (!(Get-Command dev-workflows -ErrorAction SilentlyContinue)) {\r\n" +
			"    function global:dev-workflows { & (Join-Path $HOME '.local\\bin\\dev-workflows.exe') @args }\r\n}\r\n")
		return map[string]file{
			"bin":        {"bin/dev-workflows.cmd", []byte("@\"%USERPROFILE%\\.local\\bin\\dev-workflows.exe\" %*\r\n")},
			"pwsh":       {"Documents/PowerShell/Microsoft.PowerShell_profile.ps1", init},
			"powershell": {"Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1", init},
		}
	}
	init := []byte(`# Managed by dev-workflows. Only exposes this command.
if [ -x "$HOME/.local/bin/dev-workflows" ] && ! command -v dev-workflows >/dev/null 2>&1; then
    function dev-workflows { "$HOME/.local/bin/dev-workflows" "$@"; }
fi
`)
	return map[string]file{
		"bin": {"bin/dev-workflows", []byte("#!/bin/sh\nexec \"$HOME/.local/bin/dev-workflows\" \"$@\"\n")},
		"zsh": {".zshrc", init}, "bash": {".bashrc", init},
	}
}
