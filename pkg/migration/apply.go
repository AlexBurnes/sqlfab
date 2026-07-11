package migration

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path/filepath"
)

// sqlExecutor is the subset of *sql.DB that ApplyContent needs. Real code
// passes a *sql.DB (opened via ConnectOracle or a future engine's
// connector); tests pass a fake that records statements instead of
// hitting a real database.
type sqlExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// OpenConnections resolves every entry in sources to an open connection,
// keyed by connection name - the same names a "connect name;" directive
// switches between. Only engines with a connector implemented are opened
// (currently: oracle); other engines are skipped, not an error, since a
// migration tree that never targets them will never need them open.
func OpenConnections(sources map[string]SourceConfig, tnsnamesPath string) (map[string]*sql.DB, error) {
	conns := map[string]*sql.DB{}
	for name, source := range sources {
		if source.Engine == "oracle" {
			db, err := ConnectOracle(source, tnsnamesPath)
			if err != nil {
				return nil, fmt.Errorf("open connection %q: %w", name, err)
			}
			conns[name] = db
		}
	}
	return conns, nil
}

// ApplyContent runs content (already-read file text) against execs,
// following the same rules as stage 1 (ParseStatements): "connect name;"
// switches which executor subsequent statements run against, "@ path"
// recursively applies another file first (roam-sql.pl's own @file
// semantics - inline execution, not a separate step), and StatementQuery
// runs via ExecContext against the currently active connection.
//
// dir is the directory @ paths are resolved relative to (the migration
// file's own directory, matching roam-sql.pl). activeConn is the
// connection active on entry (empty if none yet); ApplyContent returns
// the connection active on exit, so a caller applying multiple files in
// sequence can carry it over exactly like a real roam-sql session would.
//
// There is no per-engine dispatch here: statements run as plain SQL text
// against whichever executor is active, unchanged from what stage 1
// extracted. Engine-specific syntax validation is stage 2's job (see
// syntax.go), not apply's.
func ApplyContent(ctx context.Context, fsys fs.FS, dir, content string, execs map[string]sqlExecutor, activeConn string) (string, error) {
	for _, stmt := range ParseStatements(content) {
		switch stmt.Kind {
		case StatementConnect:
			if _, ok := execs[stmt.Target]; !ok {
				return activeConn, fmt.Errorf("connect %q: no open connection for this name", stmt.Target)
			}
			activeConn = stmt.Target

		case StatementInclude:
			includePath := filepath.ToSlash(filepath.Join(dir, stmt.Target))
			data, err := fs.ReadFile(fsys, includePath)
			if err != nil {
				return activeConn, fmt.Errorf("read include %q: %w", includePath, err)
			}
			activeConn, err = ApplyContent(ctx, fsys, filepath.Dir(includePath), string(data), execs, activeConn)
			if err != nil {
				return activeConn, fmt.Errorf("apply include %q: %w", includePath, err)
			}

		case StatementDirective:
			// roam-sql control commands (whenever/print/set) are not SQL
			// and have no equivalent effect here - see sqlparse.go.

		case StatementQuery:
			if activeConn == "" {
				return activeConn, fmt.Errorf("statement has no active connection: %q", stmt.Text)
			}
			exec, ok := execs[activeConn]
			if !ok {
				return activeConn, fmt.Errorf("connection %q is not open", activeConn)
			}
			if _, err := exec.ExecContext(ctx, stmt.Text); err != nil {
				return activeConn, fmt.Errorf("connection %q: %w\nstatement: %s", activeConn, err, stmt.Text)
			}
		}
	}
	return activeConn, nil
}

// ApplyFile reads path from fsys and applies it - see ApplyContent.
func ApplyFile(ctx context.Context, fsys fs.FS, path string, execs map[string]sqlExecutor, activeConn string) (string, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return activeConn, fmt.Errorf("read %q: %w", path, err)
	}
	return ApplyContent(ctx, fsys, filepath.Dir(path), string(data), execs, activeConn)
}
