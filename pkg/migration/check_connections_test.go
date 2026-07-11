package migration

import (
	"testing"
	"testing/fstest"
)

func TestCheckConnections_UndefinedConnection(t *testing.T) {
	Sources = map[string]SourceConfig{
		"clr": {Engine: "oracle"},
	}
	defer func() { Sources = nil }()

	fsys := fstest.MapFS{
		"migrations/app-1.0.0-1-1.up.sql": &fstest.MapFile{
			Data: []byte("connect crm;\nselect 1;\n"),
		},
	}
	rslt := &listResults{
		ProjectMigrations: map[string]migrationInfo{
			"m1": {Dir: "migrations", UpFileName: "app-1.0.0-1-1.up.sql"},
		},
	}

	undefined, err := checkConnections(fsys, rslt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	name, ok := undefined["migrations/app-1.0.0-1-1.up.sql"]
	if !ok || name != "crm" {
		t.Fatalf("expected undefined connection 'crm' for the file, got %+v", undefined)
	}
}

func TestCheckConnections_DefinedConnectionIsFine(t *testing.T) {
	Sources = map[string]SourceConfig{
		"clr": {Engine: "oracle"},
	}
	defer func() { Sources = nil }()

	fsys := fstest.MapFS{
		"migrations/app-1.0.0-1-1.up.sql": &fstest.MapFile{
			Data: []byte("connect clr;\nselect 1;\n"),
		},
	}
	rslt := &listResults{
		ProjectMigrations: map[string]migrationInfo{
			"m1": {Dir: "migrations", UpFileName: "app-1.0.0-1-1.up.sql"},
		},
	}

	undefined, err := checkConnections(fsys, rslt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(undefined) != 0 {
		t.Fatalf("expected no undefined connections, got %+v", undefined)
	}
}

func TestCheckConnections_NoConnectDirectiveIsFine(t *testing.T) {
	Sources = map[string]SourceConfig{}
	defer func() { Sources = nil }()

	fsys := fstest.MapFS{
		"migrations/app-1.0.0-1-1.up.sql": &fstest.MapFile{
			Data: []byte("select 1;\n"),
		},
	}
	rslt := &listResults{
		ProjectMigrations: map[string]migrationInfo{
			"m1": {Dir: "migrations", UpFileName: "app-1.0.0-1-1.up.sql"},
		},
	}

	undefined, err := checkConnections(fsys, rslt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(undefined) != 0 {
		t.Fatalf("expected no undefined connections when no connect directive is used, got %+v", undefined)
	}
}
