package cmd

import (
	"github.com/AlexBurnes/sqlfab/pkg/migration"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(addCmd)
}

var addCmd = &cobra.Command{
	Use:   "add",
	Short: "add new migration script with a properly defined name",
	Long: `Creates a new up/down migration pair in directories.migrations.

Reads project, version, and release from Git (same semantics as the legacy
"describe" shell helper), builds the base name "{project}-{version}-
{release}", finds the highest existing increment N for files matching
"{base}-N.up.sql", and creates "{base}-{N+1}.up.sql" / "{base}-{N+1}.down.sql".`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return add()
	},
}

func add() error {
	if err := migration.Add(); err != nil {
		return err
	}
	return nil
}
