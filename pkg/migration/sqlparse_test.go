package migration

import (
	"strings"
	"testing"
)

func TestParseStatements_SimpleQueries(t *testing.T) {
	stmts := ParseStatements("select 1; select 2;")
	if len(stmts) != 2 {
		t.Fatalf("expected 2 statements, got %d: %+v", len(stmts), stmts)
	}
	for _, s := range stmts {
		if s.Kind != StatementQuery {
			t.Errorf("expected StatementQuery, got %v", s.Kind)
		}
	}
	if !strings.Contains(stmts[0].Text, "select 1") {
		t.Errorf("unexpected text: %q", stmts[0].Text)
	}
}

func TestParseStatements_SemicolonInsideQuotes(t *testing.T) {
	stmts := ParseStatements(`insert into t(v) values ('a;b');`)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement (semicolon in quotes must not split), got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "a;b") {
		t.Errorf("quoted content lost: %q", stmts[0].Text)
	}
}

func TestParseStatements_PostgresDollarQuote(t *testing.T) {
	stmts := ParseStatements(`select $tag$a;b$tag$ as x;`)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "$tag$a;b$tag$") {
		t.Errorf("dollar-quoted content lost: %q", stmts[0].Text)
	}
}

func TestParseStatements_OracleQQuote(t *testing.T) {
	stmts := ParseStatements(`select q'[a;b]' from dual;`)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "q'[a;b]'") {
		t.Errorf("q-quoted content lost: %q", stmts[0].Text)
	}
}

func TestParseStatements_LineCommentKept(t *testing.T) {
	// the comment sits between the two statements, so it belongs to
	// whatever text follows it (the second statement), not the first.
	stmts := ParseStatements("select 1; -- a comment with ; inside\nselect 2;")
	if len(stmts) != 2 {
		t.Fatalf("expected 2 statements, got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[1].Text, "-- a comment with ; inside") {
		t.Errorf("line comment not preserved: %q", stmts[1].Text)
	}
}

func TestParseStatements_MetaCommentDropped(t *testing.T) {
	stmts := ParseStatements("#migration: some/path.sql;deadbeef\nselect 1;")
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement (meta comment dropped), got %d: %+v", len(stmts), stmts)
	}
	if strings.Contains(stmts[0].Text, "#migration") {
		t.Errorf("meta comment leaked into query text: %q", stmts[0].Text)
	}
}

func TestParseStatements_BlockComment(t *testing.T) {
	stmts := ParseStatements("select /* has ; inside */ 1;")
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "/* has ; inside */") {
		t.Errorf("block comment not preserved: %q", stmts[0].Text)
	}
}

func TestParseStatements_PlSqlBlockNotSplitBySemicolons(t *testing.T) {
	src := "create or replace procedure p is\nbegin\n  null;\n  null;\nend;\n/\n"
	stmts := ParseStatements(src)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement (PL/SQL block), got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "null;") {
		t.Errorf("block body lost: %q", stmts[0].Text)
	}
}

// Regression test: found via `syntax` against real production migrations
// (roam/mts roam-web/migrations/ClearingManager-web-clr-1.29.4.22-1-8.down.sql).
// "CREATE OR REPLACE EDITIONABLE PACKAGE ... IS ... END x;" was not
// recognised as a PL/SQL block because "EDITIONABLE" sits between
// "REPLACE" and "PACKAGE" - every ';' inside the package spec then split
// it into broken fragments sent to the Oracle grammar individually.
func TestParseStatements_PlSqlBlockCreateOrReplaceEditionablePackage(t *testing.T) {
	src := "CREATE OR REPLACE EDITIONABLE PACKAGE \"SVCCLR\".\"PKG_MATRIX\" is\n" +
		"  INV_TYPE_IN  constant number := 1;\n" +
		"  function get_filial(p_id number) return varchar2;\n" +
		"end pkg_matrix;\n/\n"
	stmts := ParseStatements(src)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement (package spec is one PL/SQL block), got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "INV_TYPE_IN") || !strings.Contains(stmts[0].Text, "end pkg_matrix") {
		t.Errorf("package body content lost: %q", stmts[0].Text)
	}
}

func TestParseStatements_PlSqlBlockPackageBody(t *testing.T) {
	src := "create or replace package body pkg_x is\n  procedure p is begin null; end;\nend pkg_x;\n/\n"
	stmts := ParseStatements(src)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement (package body is one PL/SQL block), got %d: %+v", len(stmts), stmts)
	}
}

// Regression test: found live 2026-07-11 dumping a real TYPE BODY
// (JSON$B$V1_3_0) - "type"/"type body" was missing from createBlockPattern,
// so CREATE...TYPE BODY never set inBlock, and the first member
// procedure's own local variable declaration (";" before its "begin") split
// the statement mid-header, corrupting the rest of the file.
func TestParseStatements_PlSqlBlockTypeBodyWithMemberLocalVarBeforeBegin(t *testing.T) {
	src := "create or replace editionable type body x is\n" +
		"  final member procedure p(v in clob) is\n" +
		"    local_var some_type;\n" +
		"  begin\n" +
		"    null;\n" +
		"  end;\n" +
		"  final member procedure q is\n" +
		"  begin\n" +
		"    null;\n" +
		"  end;\n" +
		"end;\n/\n"
	stmts := ParseStatements(src)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement (type body is one PL/SQL block), got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "local_var") || !strings.Contains(stmts[0].Text, "final member procedure q") {
		t.Errorf("type body content lost: %q", stmts[0].Text)
	}
}

// Regression test: found alongside the package-spec bug above. "whenever
// error ... continue|break;" is roam-sql's own control directive (see
// roam-sql.pl help()), not SQL - it must never reach an engine's grammar.
func TestParseStatements_WheneverIsDirectiveNotQuery(t *testing.T) {
	stmts := ParseStatements("whenever error continue;\nselect 1;\n")
	if len(stmts) != 2 {
		t.Fatalf("expected 2 statements, got %d: %+v", len(stmts), stmts)
	}
	if stmts[0].Kind != StatementDirective {
		t.Errorf("expected 'whenever' to be StatementDirective, got %+v", stmts[0])
	}
	if stmts[1].Kind != StatementQuery {
		t.Errorf("expected 'select 1' to remain StatementQuery, got %+v", stmts[1])
	}
}

// Regression test: found via `syntax` against real production migrations
// (roam/mts migrations/ClearingManager-mts-1.7.0.3-1-5.up.sql). Oracle
// identifiers commonly embed '$' (this codebase's own sq$/tr$ naming
// convention, e.g. "contract_operator_prices$sq$id"). Before the fix,
// isBoundary treated '$' as ending a word, so the main dispatch loop saw
// the '$' fresh and tryDollarQuote misread "$sq$" as a postgres-style
// dollar-quote *opening* tag - then searched forward for the next literal
// "$sq$" ANYWHERE later in the file to "close" it. Since the same
// identifier legitimately reappears in a later statement (a trigger
// referencing the sequence), everything between the two occurrences -
// including an entire CREATE TRIGGER - was swallowed as one bogus string
// literal instead of being tokenized.
func TestParseStatements_DollarInIdentifierIsNotPostgresQuote(t *testing.T) {
	src := "CREATE SEQUENCE s$sq$id CACHE 20;\n\n" +
		"CREATE OR REPLACE TRIGGER t$tr$bi before insert on x\nbegin\n  :new.id := s$sq$id.nextval;\nend;\n/\n"
	stmts := ParseStatements(src)
	if len(stmts) != 2 {
		t.Fatalf("expected 2 statements (sequence, then trigger as one PL/SQL block), got %d: %+v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0].Text, "CACHE 20") || strings.Contains(stmts[0].Text, "TRIGGER") {
		t.Errorf("statement 0 should be just the CREATE SEQUENCE, got %q", stmts[0].Text)
	}
	if !strings.Contains(stmts[1].Text, "end;") {
		t.Errorf("statement 1 should be the whole trigger block, got %q", stmts[1].Text)
	}
}

func TestParseStatements_PrintAndSetAreDirectives(t *testing.T) {
	stmts := ParseStatements("print 'hello';\nset x=1;\n")
	if len(stmts) != 2 {
		t.Fatalf("expected 2 statements, got %d: %+v", len(stmts), stmts)
	}
	for _, s := range stmts {
		if s.Kind != StatementDirective {
			t.Errorf("expected StatementDirective, got %+v", s)
		}
	}
}

func TestParseStatements_Include(t *testing.T) {
	stmts := ParseStatements("select 1;\n@ tables/users.sql\nselect 2;")
	if len(stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d: %+v", len(stmts), stmts)
	}
	if stmts[1].Kind != StatementInclude || stmts[1].Target != "tables/users.sql" {
		t.Errorf("expected include directive, got %+v", stmts[1])
	}
}

func TestParseStatements_ConnectSwitchesActiveConnection(t *testing.T) {
	src := "connect clr;\nselect 1;\nconnect crm;\nselect 2;\n"
	stmts := ParseStatements(src)

	var queries []Statement
	for _, s := range stmts {
		if s.Kind == StatementQuery {
			queries = append(queries, s)
		}
	}
	if len(queries) != 2 {
		t.Fatalf("expected 2 queries, got %d: %+v", len(queries), queries)
	}
	if queries[0].Connection != "clr" {
		t.Errorf("expected first query on 'clr', got %q", queries[0].Connection)
	}
	if queries[1].Connection != "crm" {
		t.Errorf("expected second query on 'crm', got %q", queries[1].Connection)
	}

	names := ConnectionsUsed(stmts)
	if len(names) != 2 || names[0] != "clr" || names[1] != "crm" {
		t.Errorf("unexpected ConnectionsUsed: %+v", names)
	}
}

func TestParseStatements_NoConnectLeavesConnectionEmpty(t *testing.T) {
	stmts := ParseStatements("select 1;")
	if len(stmts) != 1 || stmts[0].Connection != "" {
		t.Fatalf("expected empty connection with no connect directive, got %+v", stmts)
	}
}

func TestParseStatements_TerminatorSemicolonForPlainStatement(t *testing.T) {
	stmts := ParseStatements("select 1;\nselect 2;\n")
	if len(stmts) != 2 {
		t.Fatalf("expected 2 statements, got %d: %+v", len(stmts), stmts)
	}
	for i, s := range stmts {
		if s.Terminator != ";" {
			t.Errorf("statement %d: expected terminator ';', got %q", i, s.Terminator)
		}
	}
}

func TestParseStatements_TerminatorSlashForPlSqlBlock(t *testing.T) {
	src := "create or replace procedure p is\nbegin\n  null;\nend;\n/\n"
	stmts := ParseStatements(src)
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d: %+v", len(stmts), stmts)
	}
	if stmts[0].Terminator != "/" {
		t.Errorf("expected terminator '/', got %q", stmts[0].Terminator)
	}
}

func TestParseStatements_TerminatorEmptyAtEOFWithoutExplicitTerminator(t *testing.T) {
	stmts := ParseStatements("select 1")
	if len(stmts) != 1 {
		t.Fatalf("expected 1 statement, got %d: %+v", len(stmts), stmts)
	}
	if stmts[0].Terminator != "" {
		t.Errorf("expected empty terminator for EOF without explicit terminator, got %q", stmts[0].Terminator)
	}
}

// Regression guard: a statement's own terminator must not leak into the
// next one when they're separated by an "@include" in between.
func TestParseStatements_TerminatorDoesNotLeakAcrossInclude(t *testing.T) {
	src := "select 1;\n@other.sql\nselect 2;\n"
	stmts := ParseStatements(src)
	var queries []Statement
	for _, s := range stmts {
		if s.Kind == StatementQuery {
			queries = append(queries, s)
		}
	}
	if len(queries) != 2 {
		t.Fatalf("expected 2 query statements, got %d: %+v", len(queries), stmts)
	}
	for i, s := range queries {
		if s.Terminator != ";" {
			t.Errorf("query %d: expected terminator ';', got %q", i, s.Terminator)
		}
	}
}

// Round-trip: reconstructing "text + terminator" for every StatementQuery,
// in order, and re-parsing the result must yield the same statement count
// and text content as the original - the property collect's request
// numbering (not yet implemented) will depend on.
func TestParseStatements_TerminatorRoundTrip(t *testing.T) {
	src := "select 1;\ncreate or replace procedure p is\nbegin\n  null;\nend;\n/\nselect 2;\n"
	original := ParseStatements(src)

	var rebuilt strings.Builder
	for _, s := range original {
		if s.Kind != StatementQuery {
			continue
		}
		rebuilt.WriteString(s.Text)
		rebuilt.WriteString(s.Terminator)
		rebuilt.WriteString("\n")
	}

	reparsed := ParseStatements(rebuilt.String())
	if len(reparsed) != len(original) {
		t.Fatalf("expected %d statements after round-trip, got %d\nrebuilt:\n%s", len(original), len(reparsed), rebuilt.String())
	}
	for i := range original {
		if strings.TrimSpace(reparsed[i].Text) != strings.TrimSpace(original[i].Text) {
			t.Errorf("statement %d text mismatch after round-trip:\noriginal: %q\nreparsed: %q", i, original[i].Text, reparsed[i].Text)
		}
	}
}
