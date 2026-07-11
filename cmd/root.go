package cmd

import (
	"github.com/AlexBurnes/sqlfab/pkg/migration"

	"github.com/spf13/cobra"
)

var (
	version = "dev"
)

var (
	rootCmd = &cobra.Command{
		Use:          "sqlfab",
		Short:        "Multi-engine migration and baseline toolkit for SQL databases",
		Long:         `Multi-engine migration and baseline toolkit for SQL databases`,
		Version:      version,
		SilenceUsage: true,
	}
)

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	cobra.OnInitialize(migration.InitConfig, migration.LoadConfigToConstants)

	rootCmd.PersistentFlags().StringVar(&migration.CfgFile, "config", "", "config file is:")
	rootCmd.PersistentFlags().BoolVar(&migration.NoColor, "no-color", false, "non-color logs")
	rootCmd.PersistentFlags().BoolVarP(&migration.Debug, "debug", "d", false, "debug")
	rootCmd.Flags().BoolP("version", "V", false, "print script version and exit")
	rootCmd.Flags().BoolP("help", "h", false, "print this help and exit")
}
