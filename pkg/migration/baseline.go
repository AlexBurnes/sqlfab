package migration

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// resolveBaselineTargets returns names if non-empty, otherwise every
// configured source name (sorted for deterministic output order).
func resolveBaselineTargets(names []string) ([]string, error) {
	if len(names) > 0 {
		for _, name := range names {
			if _, ok := Sources[name]; !ok {
				return nil, fmt.Errorf("unknown source %q", name)
			}
		}
		return names, nil
	}
	all := make([]string, 0, len(Sources))
	for name := range Sources {
		all = append(all, name)
	}
	sort.Strings(all)
	return all, nil
}

// BaselineDump dumps a schema baseline for the given source names (every
// configured source, if names is empty) into outDir/<name>/. Each source's
// own Baseline.Exclude patterns and Baseline.Dictionaries (reference
// tables exported as data alongside the DDL) come from its SourceConfig -
// see sources_yaml.go.
func BaselineDump(ctx context.Context, names []string, outDir, tnsnamesPath, platformVersion string) error {
	targets, err := resolveBaselineTargets(names)
	if err != nil {
		return err
	}
	for _, name := range targets {
		source := Sources[name]
		if source.Engine != "oracle" {
			fmt.Fprintf(os.Stderr, "skip %q: baseline dump not implemented for engine %q\n", name, source.Engine)
			continue
		}
		if err := dumpOneSource(ctx, name, source, filepath.Join(outDir, name), tnsnamesPath, platformVersion); err != nil {
			return fmt.Errorf("source %q: %w", name, err)
		}
	}
	return nil
}

func dumpOneSource(ctx context.Context, name string, source SourceConfig, sourceOutDir, tnsnamesPath, platformVersion string) error {
	db, err := ConnectOracle(source, tnsnamesPath)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = db.Close() }()

	owner := strings.ToUpper(source.User)
	order, warnings, err := DumpBaselineOracle(ctx, db, owner, sourceOutDir, source.Baseline.Exclude, platformVersion)
	if err != nil {
		return fmt.Errorf("dump: %w", err)
	}
	fmt.Printf("%s: dumped %d objects, %d warnings\n", name, len(order), len(warnings))
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "WARNING:", w)
	}

	if len(source.Baseline.Dictionaries) == 0 {
		return nil
	}
	dataDir := filepath.Join(sourceOutDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	for _, table := range source.Baseline.Dictionaries {
		inserts, err := DumpTableDataOracle(ctx, db, owner, table)
		if err != nil {
			return fmt.Errorf("dump dictionary %q: %w", table, err)
		}
		path := filepath.Join(dataDir, baselineFileName(table)+".sql")
		if err := os.WriteFile(path, []byte(inserts), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		fmt.Printf("%s: dumped dictionary %s\n", name, table)
	}
	// NOTE: no sequence-catchup step yet (see SequenceCatchupSQL) - which
	// sequence/ID column owns each dictionary table isn't derived
	// automatically here. Run the catchup statement by hand for now after
	// loading dictionary data into a fresh schema.
	return nil
}

// SchemaIsEmpty reports whether owner has zero objects registered in
// ALL_OBJECTS - the guard `sqlfab baseline build` runs before applying
// anything, so it never builds on top of an already-populated schema.
func SchemaIsEmpty(ctx context.Context, db *sql.DB, owner string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM all_objects WHERE owner = :1`, owner).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("count objects for %s: %w", owner, err)
	}
	return count == 0, nil
}

// BaselineBuild applies outDir/<name>/build/_build.sql for the given
// source names (every configured source, if names is empty) - refusing,
// per source, if the target schema is not empty (see SchemaIsEmpty).
func BaselineBuild(ctx context.Context, names []string, outDir, tnsnamesPath string) error {
	targets, err := resolveBaselineTargets(names)
	if err != nil {
		return err
	}
	for _, name := range targets {
		source := Sources[name]
		if source.Engine != "oracle" {
			fmt.Fprintf(os.Stderr, "skip %q: baseline build not implemented for engine %q\n", name, source.Engine)
			continue
		}
		if err := buildOneSource(ctx, name, source, filepath.Join(outDir, name), tnsnamesPath); err != nil {
			return fmt.Errorf("source %q: %w", name, err)
		}
	}
	return nil
}

func buildOneSource(ctx context.Context, name string, source SourceConfig, sourceOutDir, tnsnamesPath string) error {
	db, err := ConnectOracle(source, tnsnamesPath)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = db.Close() }()

	owner := strings.ToUpper(source.User)
	empty, err := SchemaIsEmpty(ctx, db, owner)
	if err != nil {
		return fmt.Errorf("check schema empty: %w", err)
	}
	if !empty {
		return fmt.Errorf("schema %q is not empty, refusing to build (baseline build only targets a fresh schema)", owner)
	}

	// fsys rooted at sourceOutDir so the "@../type/name.sql" includes
	// build_script.go generates resolve correctly: filepath.Join cleans
	// "build/../table/x.sql" down to "table/x.sql" before it ever reaches
	// fs.ReadFile, and fs.FS paths must never contain ".." themselves.
	warnings, err := ApplyBaselineFile(ctx, os.DirFS(sourceOutDir), "build/_build.sql", db)
	if err != nil {
		return fmt.Errorf("apply %s: %w", filepath.Join(sourceOutDir, "build", "_build.sql"), err)
	}
	fmt.Printf("%s: build applied, %d warnings\n", name, len(warnings))
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "WARNING:", w)
	}
	return nil
}
