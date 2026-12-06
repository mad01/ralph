package dotfile

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"text/template"

	"github.com/fatih/color"
	"github.com/mad01/ralph/internal/config"
)

// ProcessTemplate takes a source file path, processes it as a Go template,
// and returns the processed content as a byte slice.
// It uses data from the ralphConfig and environment variables for templating.
func ProcessTemplate(
	sourcePath string,
	ralphConfig *config.Config,
	templateData map[string]any,
) ([]byte, error) {
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read template file '%s': %w", sourcePath, err)
	}

	tmpl, err := template.New(filepath.Base(sourcePath)).
		Funcs(template.FuncMap{ // Add any custom template functions here if needed
			"env": os.Getenv,
		}).
		Parse(string(content))
	if err != nil {
		return nil, fmt.Errorf("failed to parse template '%s': %w", sourcePath, err)
	}

	data := make(map[string]any)

	// Add ralph config if available - provides access to global config like DotfilesRepoPath
	if ralphConfig != nil {
		data["RalphConfig"] = ralphConfig
		data["DotterConfig"] = ralphConfig // backward compatibility
		maps.Copy(data, ralphConfig.TemplateVariables)
	}

	maps.Copy(data, templateData)

	var processedContent bytes.Buffer
	if err := tmpl.Execute(&processedContent, data); err != nil {
		return nil, fmt.Errorf("failed to execute template '%s': %w", sourcePath, err)
	}

	return processedContent.Bytes(), nil
}

// WriteProcessedTemplateToFile renders a template to a temporary file and
// returns its path. The caller copies that file to the target.
// If dryRun is true, it processes the template (to catch errors) but does not write the file,
// and returns a placeholder path.
func WriteProcessedTemplateToFile(
	w io.Writer,
	sourcePath string,
	ralphConfig *config.Config,
	templateData map[string]any,
	dryRun bool,
) (string, error) {
	processedBytes, err := ProcessTemplate(sourcePath, ralphConfig, templateData)
	if err != nil {
		return "", err // Error in processing is an error regardless of dryRun
	}

	if dryRun {
		fmt.Fprintf(
			w,
			"    %s would process template %s\n",
			color.CyanString("[dry run]"),
			faint(filepath.Base(sourcePath)),
		)
		// Return a placeholder path for the dry run's copy step to name.
		return filepath.Join(
			os.TempDir(),
			"ralph_dry_run_processed_template",
			filepath.Base(sourcePath)+".processed",
		), nil
	}

	tempDir := filepath.Join(os.TempDir(), "ralph", "processed_templates")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return "", fmt.Errorf("failed to create temp directory for processed templates: %w", err)
	}

	tempFile, err := os.CreateTemp(tempDir, filepath.Base(sourcePath)+".*.processed")
	if err != nil {
		return "", fmt.Errorf("failed to create temporary file for processed template: %w", err)
	}
	defer tempFile.Close()

	_, err = tempFile.Write(processedBytes)
	if err != nil {
		return "", fmt.Errorf("failed to write processed template to temporary file: %w", err)
	}

	return tempFile.Name(), nil
}
