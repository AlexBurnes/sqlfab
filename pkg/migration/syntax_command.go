package migration

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// FileSyntaxIssues groups the syntax issues found in one migration file.
type FileSyntaxIssues struct {
	File   string
	Issues []SyntaxIssue
}

// Syntax is the `syntax` command (ТЗ section 3): stage 1 splits every
// project and module migration file into statements (ParseStatements),
// stage 2 checks each statement's SQL against the ANTLR grammar for its
// resolved engine (CheckSyntax, engine resolved via the active "connect
// name;" directive and the sources config - see checkConnections).
//
// Statements whose connection doesn't resolve to a known engine are
// skipped here - that is `check`'s job (UndefinedConnections). Statements
// on an engine with no grammar implemented yet (only "oracle" exists so
// far) are skipped too, not reported as errors: this command reports only
// what it can actually check.
func Syntax() error {
	fsys := os.DirFS(".")
	rslt, err := migrationList(fsys, MigrationDir)
	if err != nil {
		return fmt.Errorf("migrationList failed: %w", err)
	}

	var results []FileSyntaxIssues
	seen := make(map[string]bool)

	visit := func(info migrationInfo) error {
		for _, fileName := range []string{info.UpFileName, info.DownFileName} {
			if fileName == "" {
				continue
			}
			path := filepath.ToSlash(filepath.Join(info.Dir, fileName))
			if seen[path] {
				continue
			}
			seen[path] = true

			data, err := fs.ReadFile(fsys, path)
			if err != nil {
				continue // missing/incomplete pairs are `check`'s concern
			}

			var issues []SyntaxIssue
			for _, stmt := range ParseStatements(string(data)) {
				if stmt.Kind != StatementQuery || stmt.Connection == "" {
					continue
				}
				source, ok := Sources[stmt.Connection]
				if !ok || source.Engine == "" {
					continue // undefined connection, `check`'s concern
				}
				found, err := CheckSyntax(source.Engine, stmt.Text)
				if err != nil {
					continue // engine not implemented yet
				}
				issues = append(issues, found...)
			}
			if len(issues) > 0 {
				results = append(results, FileSyntaxIssues{File: path, Issues: issues})
			}
		}
		return nil
	}

	for _, info := range rslt.ProjectMigrations {
		if err := visit(info); err != nil {
			return err
		}
	}
	for _, info := range rslt.ModuleMigrations {
		if err := visit(info); err != nil {
			return err
		}
	}

	if len(results) == 0 {
		fmt.Printf("%s: No syntax errors!\n", colorize("[OK]", green))
		return nil
	}

	total := 0
	for _, r := range results {
		total += len(r.Issues)
	}
	le(fmt.Sprintf("there are syntax errors (%d) across %d file(s):", total, len(results)))
	for _, r := range results {
		for _, issue := range r.Issues {
			fmt.Printf("\t%s: %s\n", r.File, issue.String())
		}
	}
	return fmt.Errorf("syntax errors found")
}
