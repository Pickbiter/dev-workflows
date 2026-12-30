// Package docs embeds the same instructions distributed in the release archive.
package docs

import _ "embed"

//go:embed session-guidance.md
var Guidance string
