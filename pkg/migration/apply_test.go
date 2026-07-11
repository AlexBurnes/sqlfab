package migration

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"
)

type fakeExecutor struct {
	statements []string
	failOn     string
}

func (f *fakeExecutor) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	if f.failOn != "" && strings.TrimSpace(query) == f.failOn {
		return nil, errFakeExec
	}
	f.statements = append(f.statements, query)
	return nil, nil
}

var errFakeExec = fakeExecError("fake exec error")

type fakeExecError string

func (e fakeExecError) Error() string { return string(e) }

func TestApplyContent_SimpleStatements(t *testing.T) {
	clr := &fakeExecutor{}
	execs := map[string]sqlExecutor{"clr": clr}
	fsys := fstest.MapFS{}

	content := "connect clr;\nselect 1;\nselect 2;\n"
	activeConn, err := ApplyContent(context.Background(), fsys, ".", content, execs, "")
	if err != nil {
		t.Fatal(err)
	}
	if activeConn != "clr" {
		t.Errorf("expected active connection clr, got %q", activeConn)
	}
	if len(clr.statements) != 2 {
		t.Fatalf("expected 2 statements executed, got %d: %v", len(clr.statements), clr.statements)
	}
}

func TestApplyContent_QueryWithoutConnectionFails(t *testing.T) {
	execs := map[string]sqlExecutor{}
	fsys := fstest.MapFS{}
	_, err := ApplyContent(context.Background(), fsys, ".", "select 1;\n", execs, "")
	if err == nil {
		t.Fatal("expected error for a query with no active connection")
	}
}

func TestApplyContent_ConnectToUnknownNameFails(t *testing.T) {
	execs := map[string]sqlExecutor{"clr": &fakeExecutor{}}
	fsys := fstest.MapFS{}
	_, err := ApplyContent(context.Background(), fsys, ".", "connect nope;\nselect 1;\n", execs, "")
	if err == nil {
		t.Fatal("expected error connecting to an unopened connection name")
	}
}

func TestApplyContent_IncludeResolvedAndApplied(t *testing.T) {
	clr := &fakeExecutor{}
	execs := map[string]sqlExecutor{"clr": clr}
	fsys := fstest.MapFS{
		"included.sql": &fstest.MapFile{Data: []byte("select 2;\n")},
	}
	content := "connect clr;\nselect 1;\n@included.sql\nselect 3;\n"
	_, err := ApplyContent(context.Background(), fsys, ".", content, execs, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(clr.statements) != 3 {
		t.Fatalf("expected 3 statements (1 direct + 1 included + 1 direct), got %d: %v", len(clr.statements), clr.statements)
	}
}

func TestApplyContent_ConnectionSwitchAcrossSchemas(t *testing.T) {
	clr := &fakeExecutor{}
	rec := &fakeExecutor{}
	execs := map[string]sqlExecutor{"clr": clr, "svcclrec": rec}
	fsys := fstest.MapFS{}

	content := "connect clr;\nselect 1;\nconnect svcclrec;\nselect 2;\n"
	activeConn, err := ApplyContent(context.Background(), fsys, ".", content, execs, "")
	if err != nil {
		t.Fatal(err)
	}
	if activeConn != "svcclrec" {
		t.Errorf("expected final active connection svcclrec, got %q", activeConn)
	}
	if len(clr.statements) != 1 || len(rec.statements) != 1 {
		t.Errorf("expected 1 statement each, got clr=%d svcclrec=%d", len(clr.statements), len(rec.statements))
	}
}

func TestApplyContent_ExecErrorPropagates(t *testing.T) {
	clr := &fakeExecutor{failOn: "select 1"}
	execs := map[string]sqlExecutor{"clr": clr}
	fsys := fstest.MapFS{}

	_, err := ApplyContent(context.Background(), fsys, ".", "connect clr;\nselect 1;\n", execs, "")
	if err == nil {
		t.Fatal("expected exec error to propagate")
	}
}

func TestApplyContent_DirectiveSkipped(t *testing.T) {
	clr := &fakeExecutor{}
	execs := map[string]sqlExecutor{"clr": clr}
	fsys := fstest.MapFS{}

	content := "connect clr;\nwhenever error continue;\nselect 1;\n"
	_, err := ApplyContent(context.Background(), fsys, ".", content, execs, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(clr.statements) != 1 {
		t.Fatalf("expected only the select to be executed, got %v", clr.statements)
	}
}

func TestApplyFile_ReadsFromFS(t *testing.T) {
	clr := &fakeExecutor{}
	execs := map[string]sqlExecutor{"clr": clr}
	fsys := fstest.MapFS{
		"migrations/V0001.sql": &fstest.MapFile{Data: []byte("connect clr;\nselect 1;\n")},
	}
	_, err := ApplyFile(context.Background(), fsys, "migrations/V0001.sql", execs, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(clr.statements) != 1 {
		t.Fatalf("expected 1 statement, got %v", clr.statements)
	}
}
