package migration

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Apply applies every pending migration file in MigrationDir against every
// source it targets (via "connect name;" directives), recording each file
// into that connection's own migration_file/migration_apply tables (see
// migration_tables.go) as it goes - so re-running Apply is idempotent, a
// file already recorded with status "OK" for a given connection is
// skipped.
//
// Tracking granularity here is per-FILE, not per-statement (request_index
// is always 0, request_text is the whole file) - a deliberate first-pass
// simplification. True per-statement tracking (matching migration_apply's
// column design) needs collect to number each request with a comment, and
// ApplyContent to expose a per-statement hook; neither exists yet.
func Apply(ctx context.Context, tnsnamesPath string) error {
	fsys := os.DirFS(".")
	rslt, err := migrationList(fsys, MigrationDir)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}

	files := make([]migrationInfo, 0, len(rslt.ProjectMigrations))
	for _, info := range rslt.ProjectMigrations {
		files = append(files, info)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].UpFileName < files[j].UpFileName })

	conns, err := OpenConnections(Sources, tnsnamesPath)
	if err != nil {
		return fmt.Errorf("open connections: %w", err)
	}
	defer func() {
		for _, db := range conns {
			_ = db.Close()
		}
	}()
	execs := make(map[string]sqlExecutor, len(conns))
	for name, db := range conns {
		execs[name] = db
	}

	for _, info := range files {
		upPath := filepath.ToSlash(filepath.Join(info.Dir, info.UpFileName))
		content, err := fs.ReadFile(fsys, upPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", upPath, err)
		}
		targets := ConnectionsUsed(ParseStatements(string(content)))
		for _, connName := range targets {
			db, ok := conns[connName]
			if !ok {
				return fmt.Errorf("%s: connect %q has no open connection", upPath, connName)
			}
			applied, err := isFileApplied(ctx, db, info.UpFileName)
			if err != nil {
				return fmt.Errorf("%s on %q: check applied: %w", upPath, connName, err)
			}
			if applied {
				continue
			}
			if _, err := ApplyContent(ctx, fsys, info.Dir, string(content), execs, connName); err != nil {
				_ = recordApplied(ctx, db, info.UpFileName, info.Prefix, string(content), "ERROR: "+err.Error())
				return fmt.Errorf("%s on %q: %w", upPath, connName, err)
			}
			if err := recordApplied(ctx, db, info.UpFileName, info.Prefix, string(content), "OK"); err != nil {
				return fmt.Errorf("%s on %q: record applied: %w", upPath, connName, err)
			}
			fmt.Printf("%s: applied %s\n", connName, info.UpFileName)
		}
	}
	return nil
}

func isFileApplied(ctx context.Context, db *sql.DB, fileName string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM migration_file mf
		JOIN migration_apply ma ON ma.migration_file_id = mf.id
		WHERE mf.file_name = :1 AND ma.status = 'OK'
	`, fileName).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func recordApplied(ctx context.Context, db *sql.DB, fileName, migrationVersion, requestText, status string) error {
	var fileID int64
	err := db.QueryRowContext(ctx, `SELECT id FROM migration_file WHERE file_name = :1`, fileName).Scan(&fileID)
	if err == sql.ErrNoRows {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO migration_file (file_name, migration_version) VALUES (:1, :2)`,
			fileName, migrationVersion,
		); err != nil {
			return fmt.Errorf("register file: %w", err)
		}
		err = db.QueryRowContext(ctx, `SELECT id FROM migration_file WHERE file_name = :1`, fileName).Scan(&fileID)
	}
	if err != nil {
		return fmt.Errorf("resolve file id: %w", err)
	}
	_, err = db.ExecContext(ctx,
		`INSERT INTO migration_apply (migration_file_id, request_index, request_text, status) VALUES (:1, 0, :2, :3)`,
		fileID, requestText, status,
	)
	return err
}
