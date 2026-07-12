package migration

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// BaselineConfig holds per-source baseline dump/build settings - the
// reason sqlfab's own sources file exists instead of continuing to read
// roam-support's db.conf directly (see LoadSourcesYAML doc).
type BaselineConfig struct {
	// Exclude are "type:name" glob patterns (see ObjectFilterPattern)
	// applied on top of defaultExcludePatterns when dumping this source.
	Exclude []string `yaml:"exclude"`
	// Dictionaries are reference/lookup table names to export as data
	// (INSERT statements with preserved IDs, see DumpTableDataOracle)
	// alongside the schema DDL.
	Dictionaries []string `yaml:"dictionaries"`
}

type sourcesFile struct {
	Sources map[string]SourceConfig `yaml:"sources"`
}

// LoadSourcesYAML reads sqlfab's own sources config: name -> engine/
// connection identity, same data db.conf carried, plus a Baseline block
// db.conf has no room for (exclude patterns, reference tables to export).
//
// This replaces LoadSourcesConfig (roam-support's db.conf, curly-brace
// format) entirely - "connect name;" directives inside migration files
// are now checked against this file, not the real production db.conf.
func LoadSourcesYAML(path string) (map[string]SourceConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var f sourcesFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if f.Sources == nil {
		f.Sources = map[string]SourceConfig{}
	}
	return f.Sources, nil
}
