package migration

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// DumpTableDataOracle exports every row of owner.table as a lowercase SQL
// `insert into` statement, one per row, in a single text blob - for
// reference/dictionary tables (e.g. dic_list, dic_term) that must be
// seeded with their exact original values (including primary key columns)
// when recreating a schema from baseline, rather than left empty for the
// application to populate.
//
// Column values come back from go-ora as Go `string` for BOTH text and
// NUMBER columns (NUMBER as a ready-to-use numeric literal string, not
// float64 - confirmed live against a real table on 2026-07-09), so which
// literal style to emit is decided from the driver's DatabaseTypeName,
// not the runtime Go type.
func DumpTableDataOracle(ctx context.Context, db *sql.DB, owner, table string) (string, error) {
	//nolint:gosec // owner/table come from our own config/ALL_OBJECTS, not user input
	query := fmt.Sprintf(`SELECT * FROM "%s"."%s"`, owner, table)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return "", fmt.Errorf("query %s.%s: %w", owner, table, err)
	}
	defer func() { _ = rows.Close() }()

	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return "", err
	}
	lowerCols := make([]string, len(cols))
	for i, c := range cols {
		lowerCols[i] = strings.ToLower(c)
	}
	columnList := strings.Join(lowerCols, ", ")
	tableLower := strings.ToLower(table)

	var b strings.Builder
	dest := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range dest {
		ptrs[i] = &dest[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return "", fmt.Errorf("scan row of %s.%s: %w", owner, table, err)
		}
		literals := make([]string, len(cols))
		for i, v := range dest {
			literals[i] = formatOracleValue(v, types[i].DatabaseTypeName())
		}
		fmt.Fprintf(&b, "insert into %s (%s) values (%s);\n", tableLower, columnList, strings.Join(literals, ", "))
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("iterate rows of %s.%s: %w", owner, table, err)
	}
	return b.String(), nil
}

// formatOracleValue renders one column value as an Oracle SQL literal,
// dispatching on the driver-reported column type rather than the runtime
// Go type (see DumpTableDataOracle doc comment for why that distinction
// matters with go-ora).
func formatOracleValue(v any, dbType string) string {
	if v == nil {
		return "NULL"
	}
	switch dbType {
	case "NUMBER", "FLOAT", "BINARY_DOUBLE", "BINARY_FLOAT":
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	case "DATE", "TIMESTAMP", "TIMESTAMP WITH TIME ZONE", "TIMESTAMP WITH LOCAL TIME ZONE":
		if t, ok := v.(time.Time); ok {
			return fmt.Sprintf("to_date('%s', 'yyyy-mm-dd hh24:mi:ss')", t.Format("2006-01-02 15:04:05"))
		}
		return quoteOracleString(fmt.Sprintf("%v", v))
	default: // CHAR, NCHAR, VARCHAR2, NVARCHAR2, CLOB, NCLOB, ...
		return quoteOracleString(fmt.Sprintf("%v", v))
	}
}

func quoteOracleString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// SequenceCatchupSQL generates a PL/SQL block that advances seqName past
// the current max(idColumn) in tableName, safe to run after seeding a
// table with explicit primary-key values (an "insert into ... values
// (id, ...)" dump doesn't touch the sequence, so the sequence's next
// value could collide with an already-loaded id on the next natural
// insert without this).
//
// Uses the classic version-portable Oracle idiom (bump-read-reset via
// ALTER SEQUENCE INCREMENT BY) rather than 12c+'s "ALTER SEQUENCE
// RESTART START WITH", since the target Oracle version isn't guaranteed
// to be 12c Release 2+.
func SequenceCatchupSQL(tableName, idColumn, seqName string) string {
	tableName = strings.ToLower(tableName)
	idColumn = strings.ToLower(idColumn)
	seqName = strings.ToLower(seqName)
	return fmt.Sprintf(`declare
  v_max number;
  v_cur number;
begin
  select nvl(max(%s), 0) into v_max from %s;
  select %s.nextval into v_cur from dual;
  if v_max > v_cur then
    execute immediate 'alter sequence %s increment by ' || (v_max - v_cur) || ' nocache';
    select %s.nextval into v_cur from dual;
    execute immediate 'alter sequence %s increment by 1 nocache';
  end if;
end;
/
`, idColumn, tableName, seqName, seqName, seqName, seqName)
}
