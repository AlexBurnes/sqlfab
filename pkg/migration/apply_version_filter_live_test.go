//go:build live

package migration

import (
	"context"
	"database/sql"
	"testing"

	go_ora "github.com/sijms/go-ora/v2"
)

// go test -tags live -run TestLive_BelowBaselineForAllTargets ./pkg/migration/
// against the disposable oracle-test container (SVCCLR schema, migration_version
// seeded with '9.9.9-migtest' by the earlier per-statement-tracking work).
func TestLive_BelowBaselineForAllTargets(t *testing.T) {
	url := go_ora.BuildUrl("localhost", 1521, "FREEPDB1", "SVCCLR", "SvcclrTest123", nil)
	db, err := sql.Open("oracle", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	dbs := map[string]*sql.DB{"main": db}
	ctx := context.Background()

	cases := []struct {
		name       string
		prefix     string
		wantSkip   bool
	}{
		{"below baseline", "proj-1.0.0-1", true},
		{"equal to baseline", "proj-9.9.9-1", true},
		{"above baseline", "proj-10.0.0-1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fv, err := fileVersion(c.prefix, "proj")
			if err != nil {
				t.Fatalf("fileVersion: %v", err)
			}
			skip, err := belowBaselineForAllTargets(ctx, dbs, []string{"main"}, fv)
			if err != nil {
				t.Fatalf("belowBaselineForAllTargets: %v", err)
			}
			if skip != c.wantSkip {
				t.Fatalf("prefix %q version %q: skip = %v, want %v", c.prefix, fv, skip, c.wantSkip)
			}
		})
	}
}
