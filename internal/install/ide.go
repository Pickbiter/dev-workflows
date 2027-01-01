package install

import (
	"runtime"
	"slices"
	"strings"
)

// Each optional launcher is a fixed, reversible file under our own
// directory. It never writes editor settings, a workspace or a shortcut
// belonging to another application.
var ideModes = []string{"ide-vscode", "ide-cursor"}

func ideMode(mode string) bool        { return slices.Contains(ideModes, mode) }
func ValidIDELauncher(id string) bool { return id == "off" || id == "all" || ideMode("ide-"+id) }
func isIDEPath(name string) bool {
	for _, id := range ideModes {
		if name == ideFile(id).name {
			return true
		}
	}
	return false
}

func ideFile(id string) file {
	label, command, exe := "VS Code", "code", "Visual Studio Code.app/Contents/MacOS/Code"
	if id == "ide-cursor" {
		label, command, exe = "Cursor", "cursor", "Cursor.app/Contents/MacOS/Cursor"
	}
	name := baseDir + "/launchers/" + label
	var body string
	switch runtime.GOOS {
	case "darwin":
		name += ".command"
		body = `#!/bin/sh
# Managed by dev-workflows. Launch a new editor process, never change its settings.
for editor in "/Applications/@EXE@" "$HOME/Applications/@EXE@"; do
    if [ -x "$editor" ]; then
        exec "$HOME/.dev-workflows/manager/dev-workflows" exec -- "$editor" "$@"
    fi
done
printf '%s\n' 'Editor not found. Use the manager with exec -- and the absolute application path.' >&2
exit 1
`
	case "windows":
		name += ".ps1"
		body = `# Managed by dev-workflows. Invoke the actual editor, not a PATH alias.
$paths = @((Join-Path $env:LOCALAPPDATA 'Programs\@WIN@'), (Join-Path $env:ProgramFiles '@WIN@'))
foreach ($editor in $paths) {
    if (Test-Path -LiteralPath $editor -PathType Leaf) {
        & (Join-Path $HOME '.dev-workflows\manager\dev-workflows.exe') exec -- $editor @args
        exit $LASTEXITCODE
    }
}
throw 'Editor not found. Use the manager with exec -- and the absolute application path.'
`
		win := `Microsoft VS Code\Code.exe`
		if id == "ide-cursor" {
			win = `cursor\Cursor.exe`
		}
		body = strings.ReplaceAll(strings.ReplaceAll(body, "@WIN@", win), "\n", "\r\n")
	default:
		name += ".sh"
		body = `#!/bin/sh
# Managed by dev-workflows. Only the editor and its children inherit the additional path.
exec "$HOME/.dev-workflows/manager/dev-workflows" exec -- @COMMAND@ "$@"
`
	}
	return file{name, []byte(strings.NewReplacer("@EXE@", exe, "@COMMAND@", command).Replace(body))}
}
