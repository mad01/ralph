package agentdoctest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mad01/ralph/internal/agentdoc"
)

// recordingTB stands in for the test VerifyOperatingDoc fails, so the
// failure it reports can be checked instead of failing this test.
type recordingTB struct {
	testing.TB
	failures []string
}

func (r *recordingTB) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recordingTB) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
}

// reported says whether any recorded failure contains want.
func (r *recordingTB) reported(want string) bool {
	return slices.ContainsFunc(r.failures, func(f string) bool { return strings.Contains(f, want) })
}

// TestVerifyOperatingDoc pins the helper's happy path: a doc naming the
// binary with every placeholder rendered passes untouched.
func TestVerifyOperatingDoc(t *testing.T) {
	f := agentdoc.Facts{Bin: "sample", StateDir: "~/.local/state/sample"}
	doc := "run {{.Bin}}, store in {{.StateDir}}\n"
	VerifyOperatingDoc(t, doc, f)
}

// TestVerifyOperatingDocFailsOnBadDoc: each doc breaks one rule, and the
// helper must fail the test with a message that names that rule.
func TestVerifyOperatingDocFailsOnBadDoc(t *testing.T) {
	f := agentdoc.Facts{Bin: "sample", StateDir: "~/.local/state/x"}
	cases := []struct {
		name string
		doc  string
		want string
	}{
		{
			name: "does not render",
			doc:  "run {{.Bin} in {{.StateDir}}\n",
			want: "Render(operating doc) error",
		},
		{
			name: "unknown placeholder",
			doc:  "run {{.Bin}} in {{.StateDir}} on {{.Port}}\n",
			want: "Render(operating doc) error",
		},
		{
			name: "binary missing",
			doc:  "run it in {{.StateDir}}\n",
			want: `does not mention the binary "sample"`,
		},
		{
			name: "placeholder survives",
			doc:  "run {{.Bin}}, then {{`{{.Bin}}`}}\n",
			want: "unrendered placeholder",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tb := &recordingTB{TB: t}
			VerifyOperatingDoc(tb, tc.doc, f)
			if !tb.reported(tc.want) {
				t.Errorf("VerifyOperatingDoc(%q) failures = %q, want one containing %q",
					tc.doc, tb.failures, tc.want)
			}
		})
	}
}
