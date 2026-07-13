package migration

import (
	"fmt"
	"strings"
)

// numberRequestsInContent reconstructs content with a "-- request: N"
// comment inserted immediately before each top-level SQL/PL-SQL statement
// (StatementQuery), numbered sequentially from 1. Include/connect/
// directive lines are copied through unchanged, in their original order.
//
// This is a reconstruction, not an in-place edit - safe because
// Statement.Terminator (";" or "/") lets every StatementQuery be
// rewritten byte-for-byte except for the inserted comment line (see
// ParseStatements' own doc on Terminator, and the round-trip test
// TestParseStatements_TerminatorRoundTrip this depends on).
//
// The comment is a real "--" line comment (kept in Statement.Text by the
// parser, not stripped like "#"), so `sqlfab apply` can record
// migration_apply.request_index precisely by parsing it back out, and a
// human can find "the Nth request" in a migration file with a plain text
// search - see Alex, 2026-07-13.
func numberRequestsInContent(content string) string {
	var b strings.Builder
	n := 0
	for _, stmt := range ParseStatements(content) {
		switch stmt.Kind {
		case StatementQuery:
			n++
			fmt.Fprintf(&b, "-- request: %d\n", n)
			b.WriteString(stmt.Text)
			b.WriteString(stmt.Terminator)
			b.WriteString("\n")

		case StatementInclude:
			fmt.Fprintf(&b, "@%s\n", stmt.Target)

		case StatementConnect:
			fmt.Fprintf(&b, "connect %s;\n", stmt.Target)

		case StatementDirective:
			b.WriteString(stmt.Text)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// requestNumberPrefix is the literal comment text numberRequestsInContent
// inserts before each statement ("-- request: " + N).
const requestNumberPrefix = "-- request: "

// requestIndexFromText extracts N from a leading "-- request: N" comment
// in text, if present. Returns 0, false if text doesn't start with one -
// e.g. a migration file collected before request numbering existed, or a
// hand-authored project-only migration that was never run through
// collect.
func requestIndexFromText(text string) (int, bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, requestNumberPrefix) {
		return 0, false
	}
	rest := trimmed[len(requestNumberPrefix):]
	end := strings.IndexAny(rest, "\r\n")
	if end == -1 {
		end = len(rest)
	}
	var n int
	if _, err := fmt.Sscanf(rest[:end], "%d", &n); err != nil {
		return 0, false
	}
	return n, true
}
