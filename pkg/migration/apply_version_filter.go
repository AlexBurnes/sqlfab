package migration

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

	versiongo "github.com/AlexBurnes/version-go/pkg/version"
)

// fileVersion extracts the semver portion of a migration file's Prefix
// ("{project}-{version}-{release}-{N}") by stripping the known project
// name and taking the longest remaining hyphen-joined segment that still
// parses as a valid version - handles semver pre-release identifiers,
// which can themselves contain hyphens (e.g. "1.2.3-pre.1"), not just
// plain "major.minor.patch". Project names can contain hyphens too, so
// there's no reliable way to split "{project}-{version}" apart without
// knowing the project name up front - see Alex, 2026-07-13 ("платформа
// миграционные файлы всегда имеют префикс строго одного и того же имени").
func fileVersion(prefix, project string) (string, error) {
	rest := strings.TrimPrefix(prefix, project+"-")
	if rest == prefix {
		return "", fmt.Errorf("prefix %q doesn't start with project %q", prefix, project)
	}
	parts := strings.Split(rest, "-")
	best := ""
	for i := 1; i <= len(parts); i++ {
		candidate := strings.Join(parts[:i], "-")
		if _, err := versiongo.Parse(candidate); err != nil {
			break
		}
		best = candidate
	}
	if best == "" {
		return "", fmt.Errorf("no valid version found in %q", rest)
	}
	return best, nil
}

// minRecordedVersion returns the smallest version (semver-aware
// comparison via versiongo.Compare, not string comparison) recorded in
// db's migration_version table - the version this schema was baselined
// at (see migration_tables.go), or has never moved below since.
//
// ok is false (err is always nil in that case) if migration_version
// doesn't exist yet, is empty, or nothing in it parses as a valid
// version - callers should treat that as "no baseline information
// available, don't filter anything on it" rather than a fatal error:
// this filter is a safety/efficiency optimization on top of the
// per-statement OK-tracking Apply already does, not something Apply's
// correctness depends on.
func minRecordedVersion(ctx context.Context, db *sql.DB) (version string, ok bool, err error) {
	rows, queryErr := db.QueryContext(ctx, `SELECT version FROM migration_version`)
	if queryErr != nil {
		return "", false, nil
	}
	defer func() { _ = rows.Close() }()

	var min *versiongo.Version
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return "", false, nil
		}
		parsed, parseErr := versiongo.Parse(v)
		if parseErr != nil {
			continue
		}
		if min == nil || versiongo.Compare(parsed, min) < 0 {
			min = parsed
			version = v
		}
	}
	if rows.Err() != nil || min == nil {
		return "", false, nil
	}
	return version, true, nil
}

// belowBaselineForAllTargets reports whether fileVer is at or below the
// minimum recorded migration_version for every one of targets - i.e. the
// file's effect is already baked into every schema it would apply to, and
// it can be skipped entirely. False (never skip) if fileVer can't be
// parsed, or if any target has no usable baseline info (see
// minRecordedVersion).
func belowBaselineForAllTargets(ctx context.Context, dbs map[string]*sql.DB, targets []string, fileVer string) (bool, error) {
	parsedFile, err := versiongo.Parse(fileVer)
	if err != nil {
		return false, nil
	}
	for _, name := range targets {
		db, isOpen := dbs[name]
		if !isOpen {
			return false, fmt.Errorf("connect %q: no open connection", name)
		}
		minVer, ok, err := minRecordedVersion(ctx, db)
		if err != nil {
			return false, fmt.Errorf("connection %q: %w", name, err)
		}
		if !ok {
			return false, nil
		}
		parsedMin, err := versiongo.Parse(minVer)
		if err != nil {
			return false, nil
		}
		if versiongo.Compare(parsedFile, parsedMin) > 0 {
			return false, nil
		}
	}
	return true, nil
}

// warnCannotDetermineFileVersion is a small helper so Apply's fallback
// path (proceed without version filtering when the file's own version
// can't be parsed) is visible to whoever runs it, not silent.
func warnCannotDetermineFileVersion(fileName string, err error) {
	fmt.Fprintf(os.Stderr, "WARNING: %s: cannot determine migration version (%v), applying without baseline-version filtering\n", fileName, err)
}
