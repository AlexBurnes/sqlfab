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
// source it targets (via "connect name;" directives), recording each
// executed request into that connection's own migration_file/
// migration_apply tables (see migration_tables.go) as it goes.
//
// Tracking is per-statement: request_index comes from the "-- request: N"
// comment collect's numbering inserts ahead of each statement (see
// request_numbering.go). A statement whose request_index is already
// recorded with status "OK" for this file, on this connection, is skipped
// - so re-running Apply after a mid-file failure resumes from the failed
// statement instead of re-running everything already applied.
//
// A statement with no request-number comment (a file collected before
// numbering existed, or a hand-authored migration never run through
// collect) always executes - deliberately never treated as "already
// applied", since several such statements in the same file would
// otherwise be indistinguishable from each other and risk being skipped
// even though they were never actually run.
func Apply(ctx context.Context, tnsnamesPath string) error {
	fsys := os.DirFS(".")
	rslt, err := migrationList(fsys, MigrationDir)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}

	project, err := realVersionGetter{}.GetProjectFromGit(".")
	if err != nil {
		return fmt.Errorf("get project name: %w", err)
	}

	files := make([]migrationInfo, 0, len(rslt.ProjectMigrations))
	for _, info := range rslt.ProjectMigrations {
		files = append(files, info)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].UpFileName < files[j].UpFileName })

	dbs, err := OpenConnections(Sources, tnsnamesPath)
	if err != nil {
		return fmt.Errorf("open connections: %w", err)
	}
	defer func() {
		for _, db := range dbs {
			_ = db.Close()
		}
	}()

	for _, info := range files {
		upPath := filepath.ToSlash(filepath.Join(info.Dir, info.UpFileName))
		content, err := fs.ReadFile(fsys, upPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", upPath, err)
		}

		if targets := ConnectionsUsed(ParseStatements(string(content))); len(targets) > 0 {
			fv, err := fileVersion(info.Prefix, project)
			if err != nil {
				warnCannotDetermineFileVersion(info.UpFileName, err)
			} else {
				skip, err := belowBaselineForAllTargets(ctx, dbs, targets, fv)
				if err != nil {
					return fmt.Errorf("%s: check baseline version: %w", upPath, err)
				}
				if skip {
					fmt.Printf("skip %s: version %s already covered by baseline\n", info.UpFileName, fv)
					continue
				}
			}
		}

		if _, err := applyMigrationContent(ctx, fsys, info.Dir, string(content), dbs, info.UpFileName, info.Prefix, ""); err != nil {
			return fmt.Errorf("%s: %w", upPath, err)
		}
		fmt.Printf("applied %s\n", info.UpFileName)
	}
	return nil
}

// applyMigrationContent mirrors ApplyContent's own connect/@include rules
// (see apply.go) - "connect name;" switches the active connection,
// "@ path" recursively applies another file first - but additionally
// records each executed StatementQuery into the currently-active
// connection's own migration_file/migration_apply tables, and skips a
// statement whose request_index is already recorded OK for fileName on
// that connection.
func applyMigrationContent(ctx context.Context, fsys fs.FS, dir, content string, dbs map[string]*sql.DB, fileName, migrationVersion, activeConn string) (string, error) {
	for _, stmt := range ParseStatements(content) {
		switch stmt.Kind {
		case StatementConnect:
			if _, ok := dbs[stmt.Target]; !ok {
				return activeConn, fmt.Errorf("connect %q: no open connection for this name", stmt.Target)
			}
			activeConn = stmt.Target

		case StatementInclude:
			includePath := filepath.ToSlash(filepath.Join(dir, stmt.Target))
			data, err := fs.ReadFile(fsys, includePath)
			if err != nil {
				return activeConn, fmt.Errorf("read include %q: %w", includePath, err)
			}
			activeConn, err = applyMigrationContent(ctx, fsys, filepath.Dir(includePath), string(data), dbs, fileName, migrationVersion, activeConn)
			if err != nil {
				return activeConn, fmt.Errorf("apply include %q: %w", includePath, err)
			}

		case StatementDirective:
			// roam-sql control commands (whenever/print/set), not SQL -
			// no equivalent effect here, same as ApplyContent.

		case StatementQuery:
			if activeConn == "" {
				return activeConn, fmt.Errorf("statement has no active connection: %q", stmt.Text)
			}
			db, ok := dbs[activeConn]
			if !ok {
				return activeConn, fmt.Errorf("connection %q is not open", activeConn)
			}
			if err := applyMigrationQuery(ctx, db, fileName, migrationVersion, stmt); err != nil {
				return activeConn, fmt.Errorf("connection %q: %w", activeConn, err)
			}
		}
	}
	return activeConn, nil
}

// applyMigrationQuery runs one StatementQuery against db, skipping it if
// its request_index (see requestIndexFromText) is already recorded OK for
// fileName, and recording the outcome (OK or the error text) either way.
func applyMigrationQuery(ctx context.Context, db *sql.DB, fileName, migrationVersion string, stmt Statement) error {
	requestIndex, hasIndex := requestIndexFromText(stmt.Text)
	if hasIndex {
		done, err := isRequestApplied(ctx, db, fileName, requestIndex)
		if err != nil {
			return fmt.Errorf("check request %d applied: %w", requestIndex, err)
		}
		if done {
			return nil
		}
	}

	_, execErr := db.ExecContext(ctx, stmt.Text)
	status := "OK"
	if execErr != nil {
		status = "ERROR: " + execErr.Error()
	}
	if err := recordApplied(ctx, db, fileName, migrationVersion, requestIndex, stmt.Text, status); err != nil {
		return fmt.Errorf("record request %d: %w", requestIndex, err)
	}
	if execErr != nil {
		return fmt.Errorf("%w\nstatement: %s", execErr, stmt.Text)
	}
	return nil
}

func isRequestApplied(ctx context.Context, db *sql.DB, fileName string, requestIndex int) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM migration_file mf
		JOIN migration_apply ma ON ma.migration_file_id = mf.id
		WHERE mf.file_name = :1 AND ma.request_index = :2 AND ma.status = 'OK'
	`, fileName, requestIndex).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func recordApplied(ctx context.Context, db *sql.DB, fileName, migrationVersion string, requestIndex int, requestText, status string) error {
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
		`INSERT INTO migration_apply (migration_file_id, request_index, request_text, status) VALUES (:1, :2, :3, :4)`,
		fileID, requestIndex, requestText, status,
	)
	return err
}
