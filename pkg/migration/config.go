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
	DBConfFile   string
	Sources      map[string]SourceConfig
)

// SourceConfig is one named entry under the "sources" config key. It is
// what a "connect name;" directive inside a migration file resolves
// against: Engine determines which stage-2 ANTLR grammar checks the SQL
// syntax of statements sent to that connection, and Base/User/Pswd are
// the connection parameters needed to actually open it (stage 3, apply).
//
// For Oracle, Base is a tnsnames.ora alias (e.g. "SK"), not a host:port -
// see ResolveTNSAlias in tnsnames.go.
type SourceConfig struct {
	Engine string
	Base   string
	User   string
	Pswd   string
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
	viper.SetDefault("directories.db_conf", "/opt/svyazcom/etc/db.conf")
}

func LoadConfigToConstants() {
	MiniHelpDir = viper.GetString("directories.mini_help")
	MigrationDir = viper.GetString("directories.migrations")
	IncludeHelp = viper.GetBool("help.include")
	DBConfFile = viper.GetString("directories.db_conf")

	// Sources ("connect name;" -> engine) come from the real roam-support
	// db.conf (Svyazcom config format, not YAML) - the same file
	// roam-sql.pl resolves connections against at runtime. See
	// svyazcomconfig.go.
	sources, err := LoadSourcesConfig(DBConfFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "WARNING: failed to load sources from", DBConfFile, ":", err)
		sources = make(map[string]SourceConfig)
	}
	Sources = sources
}
