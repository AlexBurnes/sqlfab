package migration

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// PartitionManagedExcludePatterns queries PART$TABLE and PART$VIEWS - the
// PKG_PARTITION registry (see roam/ddlexp/devel/PKG_PARTITION.pkg/.pkb) -
// and returns one "*:<base-name>*" exclude pattern per registered entry.
//
// PKG_PARTITION creates physical objects from a template stored in
// PART$TABLE.CREATE_SCRIPT with a "{p}" placeholder substituted for the
// actual partition suffix at create time (e.g. "TREC_IOT_{p}" becomes
// "TREC_IOT_20260709" for a daily partition, per PART$TABLE.PERIOD_TYPE/
// PERIOD_VALUE). Indexes and triggers declared in that same template
// script (e.g. "trec_iot_{p}$src") share the base name as a literal
// prefix too, so a bare name-prefix glob - not restricted to TABLE type -
// catches the whole family of generated objects, not just the tables.
//
// The glob is built as base-name+"*" with no inserted separator: some
// registered names already end in "_" (confirmed live in PART$VIEWS,
// 2026-07-09: "rap_rec_"), so adding another "_" would break the match:
// "*" alone matches zero-or-more, so it's correct whether or not the
// stored name already ends with a separator.
func PartitionManagedExcludePatterns(ctx context.Context, db *sql.DB) ([]string, error) {
	var patterns []string
	for _, spec := range []struct{ table, column string }{
		{`"PART$TABLE"`, "TABLE_NAME"},
		{`"PART$VIEWS"`, "VIEW_NAME"},
	} {
		//nolint:gosec // spec.table/spec.column are hardcoded constants above, not user input
		query := fmt.Sprintf(`SELECT DISTINCT %s FROM %s`, spec.column, spec.table)
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("query %s: %w", spec.table, err)
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan %s: %w", spec.table, err)
			}
			patterns = append(patterns, "*:"+strings.ToUpper(name)+"*")
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, fmt.Errorf("iterate %s: %w", spec.table, err)
		}
	}
	return patterns, nil
}
