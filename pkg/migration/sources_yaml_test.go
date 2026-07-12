package migration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSourcesYAML_ParsesSourcesAndBaseline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.yaml")
	content := `
sources:
  svcclr:
    engine: oracle
    base: SK
    user: svcclr
    pswd: secret
    baseline:
      exclude:
        - "TYPE:SYS_PLSQL_*"
      dictionaries:
        - dic_list
        - dic_term
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write sources.yaml: %v", err)
	}

	sources, err := LoadSourcesYAML(path)
	if err != nil {
		t.Fatalf("LoadSourcesYAML: %v", err)
	}

	src, ok := sources["svcclr"]
	if !ok {
		t.Fatalf("expected 'svcclr' source, got %+v", sources)
	}
	if src.Engine != "oracle" || src.Base != "SK" || src.User != "svcclr" || src.Pswd != "secret" {
		t.Errorf("unexpected connection fields: %+v", src)
	}
	if len(src.Baseline.Exclude) != 1 || src.Baseline.Exclude[0] != "TYPE:SYS_PLSQL_*" {
		t.Errorf("unexpected Baseline.Exclude: %+v", src.Baseline.Exclude)
	}
	if len(src.Baseline.Dictionaries) != 2 || src.Baseline.Dictionaries[0] != "dic_list" {
		t.Errorf("unexpected Baseline.Dictionaries: %+v", src.Baseline.Dictionaries)
	}
}

func TestLoadSourcesYAML_MissingFile(t *testing.T) {
	_, err := LoadSourcesYAML("/nonexistent/sources.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadSourcesYAML_EmptySourcesBlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.yaml")
	if err := os.WriteFile(path, []byte("sources: {}\n"), 0o644); err != nil {
		t.Fatalf("write sources.yaml: %v", err)
	}

	sources, err := LoadSourcesYAML(path)
	if err != nil {
		t.Fatalf("LoadSourcesYAML: %v", err)
	}
	if len(sources) != 0 {
		t.Errorf("expected empty sources map, got %+v", sources)
	}
}
