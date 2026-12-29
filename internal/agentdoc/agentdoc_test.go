package agentdoc

import "testing"

func TestRender(t *testing.T) {
	facts := Facts{
		Bin:        "sample",
		ConfigPath: "~/.config/sample/config.toml",
		StateDir:   "~/.local/state/sample",
	}
	tests := []struct {
		name    string
		doc     string
		want    string
		wantErr bool
	}{
		{
			name: "fills every placeholder",
			doc:  "{{.Bin}} reads {{.ConfigPath}} and writes {{.StateDir}}",
			want: "sample reads ~/.config/sample/config.toml and writes ~/.local/state/sample",
		},
		{name: "unknown placeholder", doc: "see {{.StateDri}}", wantErr: true},
		{name: "malformed template", doc: "see {{.StateDir", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Render(tc.doc, facts)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Render(%q) error = %v, wantErr %v", tc.doc, err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("Render(%q) = %q, want %q", tc.doc, got, tc.want)
			}
		})
	}
}
