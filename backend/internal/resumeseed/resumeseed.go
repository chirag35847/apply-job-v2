// Package resumeseed embeds a starting resume.tex so the app has something
// usable in the editor on first run, before the user has saved their own.
package resumeseed

import _ "embed"

//go:embed default_resume.tex
var Default string
