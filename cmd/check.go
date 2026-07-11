package cmd

import (
	"github.com/AlexBurnes/sqlfab/pkg/migration"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(checkCmd)
}

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "check unregistered/drifted migration files across submodules",
	Long: `Validates the project migration catalog against Git submodule migration
directories - top-level migration pairs, and @include/#migration: links
between project copies and submodule originals. Does not modify files; if
issues are found, run collect to reconcile them.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return check()
	},
}

func check() error {
	if err := migration.Check(); err != nil {
		return err
	}
	return nil
}
