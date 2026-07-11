package cmd

import (
	"github.com/AlexBurnes/sqlfab/pkg/migration"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(collectCmd)
}

var collectCmd = &cobra.Command{
	Use:   "collect",
	Short: "collect migrations from submodules into the project migration catalog",
	Long: `Synchronizes the project migration catalog with submodule sources:
registers new module migrations, copies updated include files, recreates
missing project-side pairs, and removes obsolete project files/includes
when safe.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return collect()
	},
}

func collect() error {
	if err := migration.Collect(); err != nil {
		return err
	}
	return nil
}
