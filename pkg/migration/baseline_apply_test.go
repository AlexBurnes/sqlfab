package migration

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
)

func TestApplyBaselineFile_RunsIncludedFilesInOrder(t *testing.T) {
	exec := &fakeExecutor{}
	fsys := fstest.MapFS{
		"build/_build.sql": &fstest.MapFile{Data: []byte("@a.sql\n@b.sql\n")},
		"build/a.sql":       &fstest.MapFile{Data: []byte("select 1;\n")},
		"build/b.sql":       &fstest.MapFile{Data: []byte("select 2;\n")},
	}

	warnings, err := ApplyBaselineFile(context.Background(), fsys, "build/_build.sql", exec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %+v", warnings)
	}
	if len(exec.statements) != 2 || exec.statements[0] != "select 1" || exec.statements[1] != "select 2" {
		t.Errorf("unexpected statements executed: %+v", exec.statements)
	}
}

func TestApplyBaselineFile_ParentDirIncludeResolvesCorrectly(t *testing.T) {
	exec := &fakeExecutor{}
	fsys := fstest.MapFS{
		"build/_build.sql": &fstest.MapFile{Data: []byte("@../table/t.sql\n")},
		"table/t.sql":       &fstest.MapFile{Data: []byte("create table t (id number);\n")},
	}

	_, err := ApplyBaselineFile(context.Background(), fsys, "build/_build.sql", exec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(exec.statements) != 1 {
		t.Fatalf("expected 1 statement, got %+v", exec.statements)
	}
}

// A statement execution error is collected as a warning and does not stop
// the run - matching sqlplus's own "WHENEVER SQLERROR CONTINUE", since a
// handful of known-benign errors (e.g. IOT primary-key duplication) are
// expected on every real dump/build round-trip.
func TestApplyBaselineFile_StatementErrorBecomesWarningNotFatal(t *testing.T) {
	exec := &fakeExecutor{failOn: "select 1"}
	fsys := fstest.MapFS{
		"build/_build.sql": &fstest.MapFile{Data: []byte("select 1;\nselect 2;\n")},
	}

	warnings, err := ApplyBaselineFile(context.Background(), fsys, "build/_build.sql", exec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %+v", warnings)
	}
	if len(exec.statements) != 1 || strings.TrimSpace(exec.statements[0]) != "select 2" {
		t.Errorf("expected the second statement to still run after the first failed, got %+v", exec.statements)
	}
}

func TestApplyBaselineFile_MissingIncludeIsFatal(t *testing.T) {
	exec := &fakeExecutor{}
	fsys := fstest.MapFS{
		"build/_build.sql": &fstest.MapFile{Data: []byte("@missing.sql\n")},
	}

	_, err := ApplyBaselineFile(context.Background(), fsys, "build/_build.sql", exec)
	if err == nil {
		t.Fatal("expected an error for a missing include file")
	}
}
