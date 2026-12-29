// Package ralph holds the operating doc `ralph docs` prints and the paths it
// is rendered with, so the doc cannot drift from the defaults the code uses.
package ralph

import _ "embed"

// OperatingDoc is the operating doc template (operating.md), embedded at
// build time. Render it with agentdoc.Render and Facts().
//
//go:embed operating.md
var OperatingDoc string
