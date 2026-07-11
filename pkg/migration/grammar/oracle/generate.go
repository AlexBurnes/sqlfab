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
// jar version below. Requires Java. If your antlr-*-complete.jar lives
// somewhere other than the Maven-local path below, run the command by hand
// with your own -jar path instead of `go generate`.
//
//go:generate java -jar /home/burnes/.m2/repository/org/antlr/antlr4/4.13.2/antlr4-4.13.2-complete.jar -Dlanguage=Go -visitor -package oracle -o . PlSqlLexer.g4 PlSqlParser.g4
