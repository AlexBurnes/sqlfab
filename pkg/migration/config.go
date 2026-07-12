package migration

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	CfgFile      string
	Debug        bool
	NoColor      bool
	MiniHelpDir  string
	MigrationDir string
	IncludeHelp  bool
	SourcesFile  string
	BaselineDir  string
	TNSNamesFile string
	Sources      map[string]SourceConfig
)

// SourceConfig is one named entry in sqlfab's own sources file (see
// LoadSourcesYAML). It is what a "connect name;" directive inside a
// migration file resolves against: Engine determines which stage-2 ANTLR
// grammar checks the SQL syntax of statements sent to that connection,
// Base/User/Pswd are the connection parameters needed to actually open it
// (stage 3, apply), and Baseline configures `sqlfab baseline dump`/`build`
// for this source.
//
// For Oracle, Base is a tnsnames.ora alias (e.g. "SK"), not a host:port -
// see ResolveTNSAlias in tnsnames.go.
type SourceConfig struct {
	Engine   string
	Base     string
	User     string
	Pswd     string
	Baseline BaselineConfig
}

func InitConfig() {
	if CfgFile != "" {
		viper.SetConfigFile(CfgFile)
	} else {
		viper.AddConfigPath(".")

		home, err := os.UserHomeDir()
		cobra.CheckErr(err)
		viper.AddConfigPath(home)

		viper.SetConfigName("config")

		viper.SetConfigType("yaml")
	}

	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	} else {
		fmt.Fprintln(os.Stderr, "No config file found, using defaults")
		setDefaults()
	}
}

func setDefaults() {
	viper.SetDefault("help.include", true)
	viper.SetDefault("directories.mini_help", "migration.template.sql")
	viper.SetDefault("directories.migrations", "./migrations")
	viper.SetDefault("directories.sources", "./sources.yaml")
	viper.SetDefault("directories.baseline", "./baseline")
	viper.SetDefault("directories.tnsnames", os.Getenv("TNS_ADMIN")+"/tnsnames.ora")
}

func LoadConfigToConstants() {
	MiniHelpDir = viper.GetString("directories.mini_help")
	MigrationDir = viper.GetString("directories.migrations")
	IncludeHelp = viper.GetBool("help.include")
	SourcesFile = viper.GetString("directories.sources")
	BaselineDir = viper.GetString("directories.baseline")
	TNSNamesFile = viper.GetString("directories.tnsnames")

	// Sources ("connect name;" -> engine, plus per-source baseline
	// settings) come from sqlfab's own sources file - see sources_yaml.go.
	sources, err := LoadSourcesYAML(SourcesFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "WARNING: failed to load sources from", SourcesFile, ":", err)
		sources = make(map[string]SourceConfig)
	}
	Sources = sources
}
