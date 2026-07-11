package cmd

import (
	"fmt"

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

	rootCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		fmt.Println(`sqlfab - multi-engine migration and baseline toolkit for SQL databases
usage: sqlfab [-h|--help] [-V|--version] add
options:
	-h|--help	print this help and exit
	-V|--version	print cli version and exit
	-d|--debug	enable debug messages
	--no-color	disable colored log output
	--config	path to yaml config file
commands:
	add		add new migrations script with properly defined name
	collect		collect migrations on submodules between commits into migrations catalog
	check		check unregistered migrations files at submodules`)
	})

	rootCmd.PersistentFlags().StringVar(&migration.CfgFile, "config", "", "config file is:")
	rootCmd.PersistentFlags().BoolVar(&migration.NoColor, "no-color", false, "non-color logs")
	rootCmd.PersistentFlags().BoolVarP(&migration.Debug, "debug", "d", false, "debug")
	rootCmd.Flags().BoolP("version", "V", false, "print script version and exit")
	rootCmd.Flags().BoolP("help", "h", false, "print this help and exit")
}
