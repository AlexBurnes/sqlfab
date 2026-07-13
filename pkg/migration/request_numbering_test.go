package migration

import (
	"strings"
	"testing"
)

func TestNumberRequestsInContent_NumbersSequentially(t *testing.T) {
	src := "select 1;\nselect 2;\nselect 3;\n"
	numbered := numberRequestsInContent(src)

	for i, want := range []string{"-- request: 1", "-- request: 2", "-- request: 3"} {
		if !strings.Contains(numbered, want) {
			t.Errorf("request %d: expected %q in:\n%s", i+1, want, numbered)
		}
	}
}

func TestNumberRequestsInContent_PreservesPlSqlBlockTerminator(t *testing.T) {
	src := "create or replace procedure p is\nbegin\n  null;\nend;\n/\n"
	numbered := numberRequestsInContent(src)

	if !strings.Contains(numbered, "-- request: 1") {
		t.Fatalf("expected request comment, got:\n%s", numbered)
	}
	// re-parse the numbered output and confirm it's still one clean
	// statement (terminator preserved correctly, not corrupted into ';')
	stmts := ParseStatements(numbered)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement after numbering, got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "null") {
		t.Errorf("statement content lost: %q", stmts[0].Text)
	}
}

func TestNumberRequestsInContent_LeavesIncludeAndConnectUnchanged(t *testing.T) {
	src := "connect clr;\n@other.sql\nselect 1;\n"
	numbered := numberRequestsInContent(src)

	stmts := ParseStatements(numbered)
	var kinds []StatementKind
	for _, s := range stmts {
		kinds = append(kinds, s.Kind)
	}
	if len(kinds) != 3 || kinds[0] != StatementConnect || kinds[1] != StatementInclude || kinds[2] != StatementQuery {
		t.Fatalf("expected [Connect, Include, Query], got %+v (raw stmts: %+v)", kinds, stmts)
	}
	if stmts[1].Target != "other.sql" {
		t.Errorf("include target changed: got %q", stmts[1].Target)
	}
}

func TestRequestIndexFromText_ExtractsNumber(t *testing.T) {
	n, ok := requestIndexFromText("-- request: 7\nselect 1")
	if !ok || n != 7 {
		t.Fatalf("expected (7, true), got (%d, %v)", n, ok)
	}
}

func TestRequestIndexFromText_NoCommentReturnsFalse(t *testing.T) {
	_, ok := requestIndexFromText("select 1")
	if ok {
		t.Fatal("expected false for text without a request-number comment")
	}
}
