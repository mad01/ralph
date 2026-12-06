package upgradenotes_test

import (
	"os/exec"
	"strings"
	"testing"
)

// allowedDeps are the packages outside the standard library that this package
// may build on. Another module imports it, and inherits whatever it imports,
// so nothing under ralph's internal tree and no colour library may come in.
var allowedDeps = map[string]bool{
	"github.com/mad01/ralph/upgradenotes": true,
	"gopkg.in/yaml.v3":                    true,
}

func TestImportsOnlyStdlibAndYAML(t *testing.T) {
	out, err := exec.Command(
		"go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		if !allowedDeps[dep] {
			t.Errorf(
				"upgradenotes depends on %s; only the standard library and gopkg.in/yaml.v3 are allowed",
				dep,
			)
		}
		for _, banned := range []string{"github.com/mad01/ralph/internal", "fatih/color"} {
			if strings.Contains(dep, banned) {
				t.Errorf("upgradenotes depends on %s, which matches the banned %q", dep, banned)
			}
		}
	}
}
