package migration

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
)

// ApplyBaselineFile runs path (and everything it @-includes, recursively -
// see build_script.go's WriteBuildScript) against a single connection.
//
// Unlike ApplyContent (migration apply, stage 3), baseline build scripts
// are always single-connection and deliberately carry no "connect name;"
// directive: a literal "connect x;" line would collide with SQL*Plus's own
// native CONNECT command if the same file is run directly via sqlplus/psql
// instead of sqlfab - baseline scripts are meant to stay runnable by the
// vendor's own standard tool, not just by sqlfab itself.
//
// A statement execution error is collected as a warning and does NOT stop
// the run - matching sqlplus's own "WHENEVER SQLERROR CONTINUE" behavior
// this tool relies on, since a handful of known-benign errors are expected
// on every real dump/build round-trip (e.g. an Index-Organized Table's
// primary-key index/constraint is already structurally part of its CREATE
// TABLE, so the separately-dumped INDEX/CONSTRAINT object for it always
// duplicates something that already exists - see docs/baseline_design.md).
// err is reserved for structural failures (a referenced file can't be
// read at all - there is no SQL to even attempt in that case).
func ApplyBaselineFile(ctx context.Context, fsys fs.FS, path string, db sqlExecutor) (warnings []string, err error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	return applyBaselineContent(ctx, fsys, filepath.Dir(path), string(data), db)
}

func applyBaselineContent(ctx context.Context, fsys fs.FS, dir, content string, db sqlExecutor) (warnings []string, err error) {
	for _, stmt := range ParseStatements(content) {
		switch stmt.Kind {
		case StatementInclude:
			includePath := filepath.ToSlash(filepath.Join(dir, stmt.Target))
			data, err := fs.ReadFile(fsys, includePath)
			if err != nil {
				return warnings, fmt.Errorf("read include %q: %w", includePath, err)
			}
			w, err := applyBaselineContent(ctx, fsys, filepath.Dir(includePath), string(data), db)
			warnings = append(warnings, w...)
			if err != nil {
				return warnings, fmt.Errorf("apply include %q: %w", includePath, err)
			}

		case StatementQuery:
			if _, err := db.ExecContext(ctx, stmt.Text); err != nil {
				warnings = append(warnings, fmt.Sprintf("%v\nstatement: %s", err, stmt.Text))
			}

		case StatementConnect, StatementDirective:
			// baseline build scripts are single-connection and carry no
			// control directives - nothing to do here.
		}
	}
	return warnings, nil
}
