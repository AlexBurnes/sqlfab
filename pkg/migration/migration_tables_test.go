package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteMigrationTablesFile_ContainsAllThreeTablesAndSeedRow(t *testing.T) {
	dir := t.TempDir()

	if err := WriteMigrationTablesFile(dir, "1.2.3"); err != nil {
		t.Fatalf("WriteMigrationTablesFile: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "migration_tables.sql"))
	if err != nil {
		t.Fatalf("read migration_tables.sql: %v", err)
	}
	content := string(data)

	for _, want := range []string{
		"create table migration_version",
		"create table migration_file",
		"create table migration_apply",
		"constraint migration_apply_a_file_a_fk foreign key (migration_file_id)",
		"insert into migration_version (version) values ('1.2.3');",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("expected content to contain %q, got:\n%s", want, content)
		}
	}
}

func TestWriteMigrationTablesFile_EscapesPlatformVersion(t *testing.T) {
	dir := t.TempDir()

	if err := WriteMigrationTablesFile(dir, "it's-a-version"); err != nil {
		t.Fatalf("WriteMigrationTablesFile: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "migration_tables.sql"))
	if err != nil {
		t.Fatalf("read migration_tables.sql: %v", err)
	}
	if !strings.Contains(string(data), "'it''s-a-version'") {
		t.Errorf("expected escaped quote in platform version, got:\n%s", data)
	}
}
