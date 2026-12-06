package config

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/mad01/ralph/internal/gitutil"
)

// makeSourceRepo creates a local git repo shaped like a recipe source: a
// recipes/<recipeName>/recipe.toml declaring one dotfile whose source lives
// next to it. Returns the repo path and the two commit hashes (first has the
// tag "v1.0.0"; second is the branch tip of main).
func makeSourceRepo(t *testing.T, recipeName string) (repoPath, first, second string) {
	t.Helper()
	repoPath = t.TempDir()

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repoPath
		cmd.Env = append(
			os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@test",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@test",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	recipeDir := filepath.Join(repoPath, "recipes", recipeName)
	if err := os.MkdirAll(recipeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	recipe := `
[recipe]
name = "` + recipeName + `"

[dotfiles.` + recipeName + `_conf]
source = "files/app.conf"
target = "~/.config/` + recipeName + `/app.conf"
`
	if err := os.WriteFile(filepath.Join(recipeDir, "recipe.toml"), []byte(recipe), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(recipeDir, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(recipeDir, "files", "app.conf"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	run("init", "-b", "main")
	run("add", ".")
	run("commit", "-m", "first")
	first = gitutil.GetGitHash(repoPath)
	run("tag", "v1.0.0")

	if err := os.WriteFile(filepath.Join(recipeDir, "files", "app.conf"), []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-m", "second")
	second = gitutil.GetGitHash(repoPath)

	return repoPath, first, second
}

func TestEnsureSourceCheckout_PinTypes(t *testing.T) {
	src, first, second := makeSourceRepo(t, "app")

	tests := []struct {
		name string
		ref  string
		want string
	}{
		{"branch", "main", second},
		{"tag", "v1.0.0", first},
		{"commit", first, first},
		{"default branch", "", second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sourcesDir := t.TempDir()
			source := RecipeSource{Name: "app", URL: src, Ref: tt.ref}

			checkout, err := EnsureSourceCheckout(io.Discard, source, sourcesDir)
			if err != nil {
				t.Fatalf("ensure failed: %v", err)
			}
			if checkout != filepath.Join(sourcesDir, "app") {
				t.Errorf("checkout = %q, want %q", checkout, filepath.Join(sourcesDir, "app"))
			}
			if got := gitutil.GetGitHash(checkout); got != tt.want {
				t.Errorf("HEAD = %s, want %s", got, tt.want)
			}

			// Ensure again: idempotent, no error, same state.
			if _, err := EnsureSourceCheckout(io.Discard, source, sourcesDir); err != nil {
				t.Fatalf("re-ensure failed: %v", err)
			}
			if got := gitutil.GetGitHash(checkout); got != tt.want {
				t.Errorf("HEAD after re-ensure = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestEnsureSourceCheckout_RefChangeMovesCheckout(t *testing.T) {
	src, first, second := makeSourceRepo(t, "app")
	sourcesDir := t.TempDir()

	if _, err := EnsureSourceCheckout(io.Discard, RecipeSource{Name: "app", URL: src, Ref: "main"}, sourcesDir); err != nil {
		t.Fatalf("ensure failed: %v", err)
	}
	checkout := filepath.Join(sourcesDir, "app")
	if got := gitutil.GetGitHash(checkout); got != second {
		t.Fatalf("HEAD = %s, want %s", got, second)
	}

	// Repin to the tag: the existing checkout must move.
	if _, err := EnsureSourceCheckout(io.Discard, RecipeSource{Name: "app", URL: src, Ref: "v1.0.0"}, sourcesDir); err != nil {
		t.Fatalf("re-pin failed: %v", err)
	}
	if got := gitutil.GetGitHash(checkout); got != first {
		t.Errorf("HEAD = %s, want tag commit %s", got, first)
	}
}

func TestProcessRecipes_RemoteSource(t *testing.T) {
	src, _, _ := makeSourceRepo(t, "app")

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	cfg := &Config{
		DotfilesRepoPath: t.TempDir(),
		RecipeSources:    []RecipeSource{{Name: "moon", URL: src, Ref: "main"}},
	}
	if err := ProcessRecipes(cfg, "testhost"); err != nil {
		t.Fatalf("ProcessRecipes failed: %v", err)
	}

	df, ok := cfg.Dotfiles["app_conf"]
	if !ok {
		t.Fatalf("dotfile app_conf not merged; have %v", cfg.Dotfiles)
	}
	wantPrefix := filepath.Join(home, ".config", "ralph", "sources", "moon")
	if !filepath.IsAbs(df.Source) || !strings.HasPrefix(df.Source, wantPrefix) {
		t.Errorf("source = %q, want absolute path under %q", df.Source, wantPrefix)
	}
	if df.OwnerRecipe != "moon/app" {
		t.Errorf("owner = %q, want moon/app", df.OwnerRecipe)
	}

	var loaded *LoadedRecipeInfo
	for i := range cfg.LoadedRecipes {
		if cfg.LoadedRecipes[i].Name == "moon/app" {
			loaded = &cfg.LoadedRecipes[i]
		}
	}
	if loaded == nil {
		t.Fatalf("no LoadedRecipes entry moon/app; have %+v", cfg.LoadedRecipes)
	}
	if !filepath.IsAbs(loaded.Dir) {
		t.Errorf("loaded dir = %q, want absolute", loaded.Dir)
	}
	if loaded.RecipeSource != "moon" {
		t.Errorf("loaded recipe source = %q, want moon", loaded.RecipeSource)
	}

	// The merged source file must actually exist in the checkout.
	if _, err := os.Stat(df.Source); err != nil {
		t.Errorf("merged source does not exist: %v", err)
	}
}

func TestProcessRecipes_RemoteSource_DisabledByOverride(t *testing.T) {
	src, _, _ := makeSourceRepo(t, "app")

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	disabled := false
	cfg := &Config{
		DotfilesRepoPath: t.TempDir(),
		RecipeSources:    []RecipeSource{{Name: "moon", URL: src}},
		RecipesConfig: RecipesConfig{
			Overrides: map[string]RecipeOverride{
				"moon/app": {Enable: &disabled},
			},
		},
	}
	if err := ProcessRecipes(cfg, "testhost"); err != nil {
		t.Fatalf("ProcessRecipes failed: %v", err)
	}
	if _, ok := cfg.Dotfiles["app_conf"]; ok {
		t.Error("dotfile merged despite moon/app disabled override")
	}
}

func TestProcessRecipes_RemoteSource_DisabledSource(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	disabled := false
	cfg := &Config{
		DotfilesRepoPath: t.TempDir(),
		// URL points nowhere: a disabled source must not be cloned at all.
		RecipeSources: []RecipeSource{
			{Name: "moon", URL: "/nonexistent/repo.git", Enable: &disabled},
		},
	}
	if err := ProcessRecipes(cfg, "testhost"); err != nil {
		t.Fatalf("ProcessRecipes failed: %v", err)
	}
}

func TestProcessRecipes_RemoteSource_Profiles(t *testing.T) {
	tests := []struct {
		name               string
		machineProfiles    []string
		sourceProfiles     []string
		invalidURL         bool
		wantMerged         bool
		wantFilteredSource string
	}{
		{
			name:            "personal source on personal machine",
			machineProfiles: []string{"personal"},
			sourceProfiles:  []string{"personal"},
			wantMerged:      true,
		},
		{
			name:               "work source on personal machine",
			machineProfiles:    []string{"personal"},
			sourceProfiles:     []string{"work"},
			invalidURL:         true,
			wantFilteredSource: "moon",
		},
		{
			name:            "source without profiles on work machine",
			machineProfiles: []string{"work"},
			wantMerged:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", "")

			url := "/nonexistent/recipe-source.git"
			if !tt.invalidURL {
				url, _, _ = makeSourceRepo(t, "app")
			}
			cfg := &Config{
				DotfilesRepoPath: t.TempDir(),
				Profiles:         tt.machineProfiles,
				RecipeSources: []RecipeSource{
					{Name: "moon", URL: url, Profiles: tt.sourceProfiles},
				},
			}

			if err := ProcessRecipes(cfg, "testhost"); err != nil {
				t.Fatalf("ProcessRecipes() error = %v", err)
			}
			_, merged := cfg.Dotfiles["app_conf"]
			if merged != tt.wantMerged {
				t.Errorf("app_conf merged = %v, want %v", merged, tt.wantMerged)
			}

			checkout := filepath.Join(home, ".config", "ralph", "sources", "moon")
			_, statErr := os.Stat(checkout)
			if tt.wantMerged && statErr != nil {
				t.Errorf("active source checkout error = %v", statErr)
			}
			if !tt.wantMerged && !os.IsNotExist(statErr) {
				t.Errorf("filtered source checkout error = %v, want not exist", statErr)
			}
			if tt.wantFilteredSource == "" {
				if len(cfg.HostFilteredRecipes) != 0 {
					t.Errorf("HostFilteredRecipes = %v, want empty", cfg.HostFilteredRecipes)
				}
				if len(cfg.ProfileFilteredRecipeSources) != 0 {
					t.Errorf(
						"ProfileFilteredRecipeSources = %v, want empty",
						cfg.ProfileFilteredRecipeSources,
					)
				}
			} else if len(cfg.ProfileFilteredRecipeSources) != 1 ||
				cfg.ProfileFilteredRecipeSources[0] != tt.wantFilteredSource {
				t.Errorf(
					"ProfileFilteredRecipeSources = %v, want [%s]",
					cfg.ProfileFilteredRecipeSources,
					tt.wantFilteredSource,
				)
			}
		})
	}
}

func TestEnsureSourceCheckout_RePinToRemoteOnlyBranch(t *testing.T) {
	src, _, second := makeSourceRepo(t, "app")

	// Create a branch in the origin that the checkout has never tracked.
	cmd := exec.Command("git", "branch", "feature")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git branch: %v\n%s", err, out)
	}

	sourcesDir := t.TempDir()
	if _, err := EnsureSourceCheckout(io.Discard, RecipeSource{Name: "app", URL: src, Ref: "main"}, sourcesDir); err != nil {
		t.Fatalf("initial ensure failed: %v", err)
	}

	// Re-pin to the branch that exists only on the remote: checkout DWIM must
	// create the local tracking branch instead of failing.
	if _, err := EnsureSourceCheckout(io.Discard, RecipeSource{Name: "app", URL: src, Ref: "feature"}, sourcesDir); err != nil {
		t.Fatalf("re-pin to remote-only branch failed: %v", err)
	}
	checkout := filepath.Join(sourcesDir, "app")
	if got := gitutil.GetGitHash(checkout); got != second {
		t.Errorf("HEAD = %s, want %s", got, second)
	}
	if got := gitutil.CurrentBranch(checkout); got != "feature" {
		t.Errorf("branch = %q, want feature", got)
	}
}

func TestMergeLocalConfig_RecipeSources(t *testing.T) {
	base := &Config{DotfilesRepoPath: "~/dots"}
	local := &Config{
		RecipeSources: []RecipeSource{
			{Name: "moon", URL: "git@github.com:mad01/thismoon.git"},
		},
	}
	mergeLocalConfig(base, local)
	if len(base.RecipeSources) != 1 || base.RecipeSources[0].Name != "moon" {
		t.Errorf("recipe sources not merged from local overlay: %+v", base.RecipeSources)
	}
}

func TestJoinSourcePath(t *testing.T) {
	if got := JoinSourcePath("/repo", "recipes/x/file"); got != "/repo/recipes/x/file" {
		t.Errorf("relative join = %q", got)
	}
	if got := JoinSourcePath("/repo", "/abs/checkout/file"); got != "/abs/checkout/file" {
		t.Errorf("absolute passthrough = %q", got)
	}
}

func TestDecodeRecipeSources(t *testing.T) {
	raw := `
dotfiles_repo_path = "~/dots"

[[recipe_sources]]
name = "thismoon"
url  = "git@github.com:mad01/thismoon.git"
ref  = "main"
update = true
recipes_dir = "recipes"
profiles = ["personal", "homelab"]
`
	var cfg Config
	if _, err := toml.Decode(raw, &cfg); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(cfg.RecipeSources) != 1 {
		t.Fatalf("expected 1 recipe source, got %d", len(cfg.RecipeSources))
	}
	src := cfg.RecipeSources[0]
	if src.Name != "thismoon" {
		t.Errorf("name = %q, want thismoon", src.Name)
	}
	if src.URL != "git@github.com:mad01/thismoon.git" {
		t.Errorf("url = %q", src.URL)
	}
	if src.Ref != "main" {
		t.Errorf("ref = %q, want main", src.Ref)
	}
	if !src.Update {
		t.Error("update = false, want true")
	}
	if src.RecipesDir != "recipes" {
		t.Errorf("recipes_dir = %q, want recipes", src.RecipesDir)
	}
	if len(src.Profiles) != 2 ||
		src.Profiles[0] != "personal" ||
		src.Profiles[1] != "homelab" {
		t.Errorf("profiles = %v, want [personal homelab]", src.Profiles)
	}
}

func TestValidateRecipeSources(t *testing.T) {
	valid := RecipeSource{
		Name: "thismoon",
		URL:  "git@github.com:mad01/thismoon.git",
		Ref:  "main",
	}

	tests := []struct {
		name    string
		sources []RecipeSource
		wantErr string
	}{
		{
			name:    "valid single source",
			sources: []RecipeSource{valid},
		},
		{
			name: "valid minimal source",
			sources: []RecipeSource{
				{Name: "x", URL: "https://github.com/mad01/x.git"},
			},
		},
		{
			name: "empty name",
			sources: []RecipeSource{
				{URL: "https://github.com/mad01/x.git"},
			},
			wantErr: "name cannot be empty",
		},
		{
			name: "name with slash",
			sources: []RecipeSource{
				{Name: "a/b", URL: "https://github.com/mad01/x.git"},
			},
			wantErr: "invalid characters",
		},
		{
			name: "name is dot-dot",
			sources: []RecipeSource{
				{Name: "..", URL: "https://github.com/mad01/x.git"},
			},
			wantErr: "invalid",
		},
		{
			name: "name with leading dash",
			sources: []RecipeSource{
				{Name: "-x", URL: "https://github.com/mad01/x.git"},
			},
			wantErr: "invalid",
		},
		{
			name: "duplicate names",
			sources: []RecipeSource{
				valid,
				{Name: "thismoon", URL: "https://github.com/mad01/other.git"},
			},
			wantErr: "duplicate",
		},
		{
			name: "empty url",
			sources: []RecipeSource{
				{Name: "x"},
			},
			wantErr: "url cannot be empty",
		},
		{
			name: "unsafe url",
			sources: []RecipeSource{
				{Name: "x", URL: "ext::sh -c whoami"},
			},
			wantErr: "unsafe url",
		},
		{
			name: "unsafe ref",
			sources: []RecipeSource{
				{Name: "x", URL: "https://github.com/mad01/x.git", Ref: "--upload-pack=evil"},
			},
			wantErr: "unsafe ref",
		},
		{
			name: "recipes_dir with parent traversal",
			sources: []RecipeSource{
				{
					Name:       "x",
					URL:        "https://github.com/mad01/x.git",
					RecipesDir: "../outside",
				},
			},
			wantErr: "must not contain '..'",
		},
		{
			name: "absolute recipes_dir",
			sources: []RecipeSource{
				{Name: "x", URL: "https://github.com/mad01/x.git", RecipesDir: "/etc"},
			},
			wantErr: "must be relative",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				DotfilesRepoPath: "~/dots",
				RecipeSources:    tt.sources,
			}
			err := ValidateConfig(cfg)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestRecordSourceMove(t *testing.T) {
	repo, first, second := makeSourceRepo(t, "app")

	tests := []struct {
		name    string
		dir     string
		oldHead string
		want    []SourceMove
	}{
		{
			name: "HEAD moved", dir: repo, oldHead: first,
			want: []SourceMove{{Name: "app", Dir: repo, OldHead: first, NewHead: second}},
		},
		{name: "no old head, as before a first clone", dir: repo},
		{name: "HEAD did not move", dir: repo, oldHead: second},
		{name: "no checkout", oldHead: first},
		{name: "not a git checkout", dir: t.TempDir(), oldHead: first},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{}

			cfg.RecordSourceMove("app", tt.dir, tt.oldHead)

			if !slices.Equal(cfg.SourceMoves, tt.want) {
				t.Errorf("SourceMoves = %+v, want %+v", cfg.SourceMoves, tt.want)
			}
		})
	}
}

// A normal load records a move when it moves a checkout to a changed pin, and
// none for the first clone or a checkout already at its pin.
func TestSourceCheckout_RecordsMoveOnRepin(t *testing.T) {
	repo, first, second := makeSourceRepo(t, "app")
	sourcesDir := t.TempDir()
	cfg := &Config{}
	load := func(ref string) {
		t.Helper()
		src := RecipeSource{Name: "app", URL: repo, Ref: ref}
		if _, _, err := sourceCheckout(cfg, src, sourcesDir, false); err != nil {
			t.Fatalf("sourceCheckout(%s): %v", ref, err)
		}
	}

	load(first)
	load(first)
	if len(cfg.SourceMoves) != 0 {
		t.Fatalf("clone and a load at the pin recorded %+v, want no move", cfg.SourceMoves)
	}
	load(second)
	want := []SourceMove{
		{Name: "app", Dir: filepath.Join(sourcesDir, "app"), OldHead: first, NewHead: second},
	}
	if !slices.Equal(cfg.SourceMoves, want) {
		t.Errorf("SourceMoves = %+v, want %+v", cfg.SourceMoves, want)
	}
}
