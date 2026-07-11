package cmd

import (
	"github.com/AlexBurnes/sqlfab/pkg/migration"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(syntaxCmd)
}

var syntaxCmd = &cobra.Command{
	Use:   "syntax",
	Short: "check SQL syntax of migration files against their target engine's grammar",
	Long: `Splits every migration file into statements (stage 1) and checks each
statement's SQL against the ANTLR grammar for the engine its active
"connect name;" directive resolves to (stage 2). Only engines with a
grammar implemented are checked (currently: oracle); undefined connections
are reported by the check command instead.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return migration.Syntax()
	},
}
