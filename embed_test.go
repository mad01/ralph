package ralph

import (
	"os"
	"strings"
	"testing"

	"github.com/mad01/ralph/internal/agentdoc"
	"github.com/mad01/ralph/internal/agentdoc/agentdoctest"
	"github.com/mad01/ralph/internal/paths"
	"github.com/mad01/ralph/internal/testutil"
)

func TestMain(m *testing.M) {
	testutil.ClearRalphEnv()
	os.Exit(m.Run())
}

func TestOperatingDocRenders(t *testing.T) {
	agentdoctest.VerifyOperatingDoc(t, OperatingDoc, Facts())
}

func TestOperatingDocMentionsPathsAndDoctor(t *testing.T) {
	f := Facts()
	out, err := agentdoc.Render(OperatingDoc, f)
	if err != nil {
		t.Fatalf("Render(OperatingDoc) error = %v", err)
	}
	for _, want := range []string{f.ConfigPath, f.StateDir + "/" + paths.RecipeStateFile, "ralph doctor"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered doc does not mention %s", want)
		}
	}
}

// The documented paths are the ones ralph resolves with no environment
// variable set.
func TestFactsMatchResolvedPaths(t *testing.T) {
	testutil.WithHome(t)
	f := Facts()
	for _, tc := range []struct {
		name       string
		documented string
		resolve    func() (string, error)
	}{
		{"config file", f.ConfigPath, paths.ConfigFile},
		{"state directory", f.StateDir, paths.StateDir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.resolve()
			if err != nil {
				t.Fatalf("resolve error = %v", err)
			}
			want, err := paths.Expand(tc.documented)
			if err != nil {
				t.Fatalf("Expand(%q) error = %v", tc.documented, err)
			}
			if got != want {
				t.Errorf("resolved %q, documented %q", got, want)
			}
		})
	}
}
