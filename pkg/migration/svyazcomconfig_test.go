package migration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSourcesConfig_Direct(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "db.conf")
	content := `
sources {
    clr {
        engine = Oracle
        base   = testdb
        user   = svcclr
        pswd   = secret
    }
    repo {
        engine = SQLite
        base   = /opt/svyazcom/var/repo/local.db
    }
}
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	sources, err := LoadSourcesConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sources["clr"].Engine != "oracle" {
		t.Errorf("expected clr engine 'oracle', got %+v", sources["clr"])
	}
	if sources["repo"].Engine != "sqlite" {
		t.Errorf("expected repo engine 'sqlite', got %+v", sources["repo"])
	}
}

func TestLoadSourcesConfig_ViaInclude(t *testing.T) {
	// mirrors production layout: roam-ctrl.conf has top-level keys and
	// "include db.conf", db.conf has the "sources { }" block.
	dir := t.TempDir()

	dbConf := `
sources {
    svcclr {
        engine = Oracle
    }
}
`
	if err := os.WriteFile(filepath.Join(dir, "db.conf"), []byte(dbConf), 0o644); err != nil {
		t.Fatalf("write db.conf: %v", err)
	}

	roamCtrl := `
# manage roam parsers
process = roam-ctrl
user = clr

include db.conf
`
	ctrlPath := filepath.Join(dir, "roam-ctrl.conf")
	if err := os.WriteFile(ctrlPath, []byte(roamCtrl), 0o644); err != nil {
		t.Fatalf("write roam-ctrl.conf: %v", err)
	}

	sources, err := LoadSourcesConfig(ctrlPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sources["svcclr"].Engine != "oracle" {
		t.Errorf("expected svcclr engine 'oracle' via include, got %+v", sources["svcclr"])
	}
}

func TestLoadSourcesConfig_MissingFile(t *testing.T) {
	_, err := LoadSourcesConfig("/does/not/exist.conf")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadSourcesConfig_NoSourcesBlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.conf")
	if err := os.WriteFile(path, []byte("process = roam-ctrl\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	sources, err := LoadSourcesConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sources) != 0 {
		t.Errorf("expected no sources, got %+v", sources)
	}
}
