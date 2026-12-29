// Package agentdoctest holds the test gate run over the embedded operating
// doc, so the embed test is one call instead of a hand-rolled copy.
package agentdoctest

import (
	"strings"
	"testing"

	"github.com/mad01/ralph/internal/agentdoc"
)

// VerifyOperatingDoc asserts doc renders cleanly against f: Render
// succeeds, the output names the binary, and no template placeholder
// survives.
func VerifyOperatingDoc(t testing.TB, doc string, f agentdoc.Facts) {
	t.Helper()
	out, err := agentdoc.Render(doc, f)
	if err != nil {
		t.Fatalf("Render(operating doc) error: %v", err)
	}
	if !strings.Contains(out, f.Bin) {
		t.Errorf("rendered doc does not mention the binary %q", f.Bin)
	}
	if strings.Contains(out, "{{") {
		t.Errorf("rendered doc has an unrendered placeholder:\n%s", out)
	}
}
