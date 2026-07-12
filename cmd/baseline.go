package cmd

import (
	"github.com/AlexBurnes/sqlfab/pkg/migration"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(baselineCmd)
	baselineCmd.AddCommand(baselineDumpCmd)
	baselineCmd.AddCommand(baselineBuildCmd)

	baselineDumpCmd.Flags().StringVar(&baselineConnect, "connect", "", "source name to dump (default: every source in sources.yaml)")
	baselineBuildCmd.Flags().StringVar(&baselineConnect, "connect", "", "source name to build (default: every source in sources.yaml)")
}

var baselineConnect string

var baselineCmd = &cobra.Command{
	Use:   "baseline",
	Short: "dump a schema baseline and rebuild it from scratch",
	Long: `Dumps a full schema (DDL + configured reference-table data) to
directories.baseline/<name>/, and rebuilds a fresh schema from that dump.
See dump and build subcommands.`,
}

var baselineDumpCmd = &cobra.Command{
	Use:   "dump",
	Short: "dump schema DDL and reference-table data for one or every configured source",
	Long: `Connects to the target source(s), exports every DDL object in
dependency order plus a ready-to-run build script (see build), and exports
each source's configured Baseline.Dictionaries tables as data. Without
--connect, every source in sources.yaml is dumped.`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		names := connectNames()
		return migration.BaselineDump(cmd.Context(), names, migration.BaselineDir, migration.TNSNamesFile)
	},
}

var baselineBuildCmd = &cobra.Command{
	Use:   "build",
	Short: "apply a dumped baseline's build script to recreate the schema",
	Long: `Connects to the target source(s) and runs directories.baseline/
<name>/build/_build.sql against it. Refuses per source if that schema
already has any objects registered - baseline build only ever targets a
fresh, empty schema. Without --connect, every source in sources.yaml is
built.`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		names := connectNames()
		return migration.BaselineBuild(cmd.Context(), names, migration.BaselineDir, migration.TNSNamesFile)
	},
}

func connectNames() []string {
	if baselineConnect == "" {
		return nil
	}
	return []string{baselineConnect}
}
