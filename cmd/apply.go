package cmd

import (
	"github.com/AlexBurnes/sqlfab/pkg/migration"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(applyCmd)
}

var applyCmd = &cobra.Command{
	Use:   "apply",
	Short: "apply pending migration files to every configured source",
	Long: `Opens every source in sources.yaml, then applies each migration file
in directories.migrations that isn't already recorded (migration_file/
migration_apply, see baseline) for the connection(s) its "connect name;"
directives target. Already-applied files are skipped, so apply is safe to
run repeatedly.`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return migration.Apply(cmd.Context(), migration.TNSNamesFile)
	},
}
