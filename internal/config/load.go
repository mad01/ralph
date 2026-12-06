package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"

	"github.com/mad01/ralph/internal/paths"
)

// DefaultConfigFileName is the expected name of the configuration file.
const DefaultConfigFileName = paths.ConfigFileName

// GetDefaultConfigPath defines the function to get the default config path.
// This is a variable to allow for easier testing.
var GetDefaultConfigPath = getDefaultConfigPathInternal

// LoadOptions changes how LoadConfigWithOptions loads the config. The zero
// value is the load LoadConfig does.
type LoadOptions struct {
	// Host filters recipes and items for this host; empty means the current
	// host.
	Host string
	// ReadOnly loads without writing anything, for a dry run or a check: a
	// recipe source that is not cloned stays uncloned and loads no recipes,
	// and a checkout off its pinned ref is neither fetched nor moved. Each
	// case prints a warning on stderr (docs/adr/0005).
	ReadOnly bool
}

// LoadConfig attempts to load the ralph configuration from the default location.
// Default location: $XDG_CONFIG_HOME/ralph/config.toml or ~/.config/ralph/config.toml.
func LoadConfig() (*Config, error) {
	return LoadConfigWithOptions(LoadOptions{})
}

// LoadConfigWithHost loads the ralph configuration with a specific host for filtering.
// If host is empty, it uses the current host.
func LoadConfigWithHost(host string) (*Config, error) {
	return LoadConfigWithOptions(LoadOptions{Host: host})
}

// LoadConfigWithOptions loads the ralph configuration from the default
// location the way opts asks.
func LoadConfigWithOptions(opts LoadOptions) (*Config, error) {
	configPath, err := GetDefaultConfigPath()
	if err != nil {
		return nil, fmt.Errorf("failed to determine config path: %w", err)
	}

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return nil, fmt.Errorf(
			"configuration file not found at %s. Run 'ralph init' to create one",
			configPath,
		)
	}

	cfg, _, err := LoadUserConfig(configPath)
	if err != nil {
		return nil, err
	}

	// Validate the base config first
	if err := ValidateConfig(cfg); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	// Process recipes if configured
	currentHost := opts.Host
	if currentHost == "" {
		currentHost = GetCurrentHost()
	}

	if err := processRecipes(cfg, currentHost, opts.ReadOnly); err != nil {
		return nil, fmt.Errorf("recipe processing failed: %w", err)
	}

	// Validate the merged config (recipes may have added items)
	if err := validateLoaded(os.Stderr, cfg, opts.ReadOnly); err != nil {
		return nil, fmt.Errorf("merged configuration validation failed: %w", err)
	}

	return cfg, nil
}

// validateLoaded is ValidateMergedConfig, with one exception for a read-only
// load that left a recipe source unloaded: a depends_on entry naming a build
// or package that does not exist warns on w instead of failing, since the
// unloaded source may declare it. A normal load clones the source and fails
// on the same entry if the source does not declare it either.
func validateLoaded(w io.Writer, cfg *Config, readOnly bool) error {
	if !readOnly || !hasMissingSourceRecipes(cfg) {
		return ValidateMergedConfig(cfg)
	}
	if err := validateMergedItems(cfg); err != nil {
		return err
	}
	unknown, err := checkDependencies(cfg)
	if err != nil {
		return err
	}
	for _, u := range unknown {
		fmt.Fprintf(w,
			"Warning: %v; a recipe source that is not loaded may declare it, "+
				"so this preview may be incomplete\n",
			u)
	}
	return nil
}

// hasMissingSourceRecipes reports whether the recipes of a recipe source did
// not load because its recipes directory is missing (or, on a read-only load,
// the source is not cloned).
func hasMissingSourceRecipes(cfg *Config) bool {
	for _, dir := range cfg.MissingRecipeDirs {
		if dir.Source != "" {
			return true
		}
	}
	return false
}

// LoadUserConfig decodes the main config file at mainPath and merges the
// optional, git-ignored config.local.toml overlay sitting next to it. Unlike
// LoadConfig it stops there — no validation, no recipe processing — so the
// result mirrors what the user's own files say. It reports whether an overlay
// file was found and merged.
func LoadUserConfig(mainPath string) (*Config, bool, error) {
	var cfg Config
	if _, err := toml.DecodeFile(mainPath, &cfg); err != nil {
		return nil, false, fmt.Errorf("failed to decode config file %s: %w", mainPath, err)
	}

	// Overlay the optional, git-ignored config.local.toml (machine-local
	// overrides) before any validation or recipe processing, so the merged
	// result is validated as one config and recipe overrides set locally apply.
	localPresent, err := loadLocalOverlay(&cfg, mainPath)
	if err != nil {
		return nil, false, fmt.Errorf("failed to load local config overlay: %w", err)
	}
	return &cfg, localPresent, nil
}

// getDefaultConfigPathInternal is the actual implementation for GetDefaultConfigPath.
// paths.ConfigFile owns the lookup order (RALPH_CONFIG, then the XDG path).
func getDefaultConfigPathInternal() (string, error) {
	configPath, err := paths.ConfigFile()
	if err != nil {
		return "", err
	}
	// A RALPH_CONFIG file must exist: fail loudly rather than let a typo look
	// like a fresh machine. Only `ralph init`, which creates the file, skips
	// this check by calling paths.ConfigFile directly.
	if envPath := os.Getenv(paths.ConfigEnv); envPath != "" {
		if _, err := os.Stat(configPath); err != nil {
			return "", fmt.Errorf("%s=%s: %w", paths.ConfigEnv, envPath, err)
		}
	}
	return configPath, nil
}

// DefaultPackagesDir returns the directory remote packages clone into when
// packages_dir is unset: pkg/ in the state directory (paths.StateDir).
func DefaultPackagesDir() (string, error) {
	dir, err := paths.StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pkg"), nil
}
