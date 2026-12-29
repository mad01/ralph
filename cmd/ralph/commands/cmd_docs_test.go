package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// docs is what a user reads when ralph is broken, so a config that does not
// parse must not stop it.
func TestDocsCmd_PrintsWithBrokenConfig(t *testing.T) {
	home := isolateHome(t)
	dir := filepath.Join(home, ".config", "ralph")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("not toml ["), 0o644); err != nil {
		t.Fatal(err)
	}

	resetFlags(rootCmd)
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetArgs([]string{"docs"})
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetArgs(nil)
		resetFlags(rootCmd)
	})
	if err := executeRoot(); err != nil {
		t.Fatalf("ralph docs error = %v", err)
	}
	if !strings.HasPrefix(out.String(), "# operating ralph\n") {
		t.Errorf("ralph docs output starts with %.60q", out.String())
	}
}
