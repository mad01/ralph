package commands

import (
	"fmt"

	"github.com/mad01/ralph"
	"github.com/mad01/ralph/internal/agentdoc"
	"github.com/spf13/cobra"
)

var docsCmd = &cobra.Command{
	Use:   "docs",
	Short: "Print the operating doc for agents and humans debugging ralph",
	Long: `Prints the operating doc built into this binary: how ralph runs, where its
config and state live, the known failure modes, and the first moves when
something is off. It reads no config, so it works when the config is broken.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		out, err := agentdoc.Render(ralph.OperatingDoc, ralph.Facts())
		if err != nil {
			return err
		}
		fmt.Fprint(cmd.OutOrStdout(), out)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(docsCmd)
}
