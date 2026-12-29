package ralph

import (
	"github.com/mad01/ralph/internal/agentdoc"
	"github.com/mad01/ralph/internal/paths"
)

// defaultStateDir is the state directory when no environment variable moves
// the config or the state. A test pins it to paths.StateDir.
const defaultStateDir = "~/.config/ralph"

// Facts returns the facts rendered into OperatingDoc.
func Facts() agentdoc.Facts {
	return agentdoc.Facts{
		Bin:        "ralph",
		ConfigPath: defaultStateDir + "/" + paths.ConfigFileName,
		StateDir:   defaultStateDir,
	}
}
