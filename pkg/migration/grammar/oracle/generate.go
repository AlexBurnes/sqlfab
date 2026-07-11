// Package oracle provides an ANTLR4-generated syntax checker for Oracle
// PL/SQL, used by stage 2 of migration-go's `syntax` command to validate
// the SQL text of individual statements produced by stage 1
// (pkg/migration.ParseStatements).
//
// PlSqlLexer.g4 / PlSqlParser.g4 are vendored from antlr/grammars-v4
// (sql/plsql, Apache 2.0 license), with the "this." -> "p."/"l." rewrite
// their own Go/transformGrammar.py applies for the Go target. Do not hand-
// edit the generated *.go files this produces - edit the .g4 sources and
// regenerate instead.
package oracle

// Regenerate after any change to the .g4 files or after bumping the ANTLR
// jar version in generate.sh. Requires Java. Jar path is $ANTLR_JAR if set
// (CI: a freshly-downloaded jar, see .gitlab-ci.yml), otherwise falls back
// to the Maven-local dev path - matches how svc-dbi's ClickHouse driver
// resolves antlr4/openjdk as Conan deps instead of a hardcoded path, just
// without Conan since this is a pure Go module.
//
//go:generate sh generate.sh
