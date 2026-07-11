package migration

import "testing"

func TestCheckSyntax_UnknownEngine(t *testing.T) {
	_, err := CheckSyntax("postgres", "select 1;")
	if err == nil {
		t.Fatal("expected error for a not-yet-implemented engine")
	}
}

func TestCheckOracleSyntax_ValidStatements(t *testing.T) {
	cases := []string{
		"select 1 from dual",
		"insert into t(a, b) values (1, 2)",
		"create or replace procedure p is begin null; end;",
		"alter table t add x number", // Oracle ALTER TABLE ADD has no COLUMN keyword
		"update t set a = 1 where b = 2",
		"delete from t where a = 1",
	}
	for _, sql := range cases {
		issues, err := CheckSyntax("oracle", sql)
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", sql, err)
		}
		if len(issues) != 0 {
			t.Errorf("%q: expected no syntax issues, got %+v", sql, issues)
		}
	}
}

func TestCheckOracleSyntax_InvalidStatements(t *testing.T) {
	cases := []string{
		"select from where",
		"alter table t ad x number", // typo: ad instead of add
		"creat table t (a number)",         // typo: creat instead of create
	}
	for _, sql := range cases {
		issues, err := CheckSyntax("oracle", sql)
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", sql, err)
		}
		if len(issues) == 0 {
			t.Errorf("%q: expected syntax issues, got none", sql)
		}
	}
}

func TestCheckOracleSyntax_EmptyText(t *testing.T) {
	issues, err := CheckSyntax("oracle", "   \n  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(issues) != 0 {
		t.Errorf("expected no issues for empty text, got %+v", issues)
	}
}

// End-to-end: stage 1 (ParseStatements) feeding stage 2 (CheckSyntax),
// exactly how the `syntax` command will use them together.
func TestParseStatementsThenCheckSyntax(t *testing.T) {
	src := "connect clr;\nselect from where;\ninsert into t(a) values (1);\n"
	stmts := ParseStatements(src)

	var found int
	for _, s := range stmts {
		if s.Kind != StatementQuery {
			continue
		}
		issues, err := CheckSyntax("oracle", s.Text)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(issues) > 0 {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("expected exactly 1 statement with syntax issues, got %d", found)
	}
}
