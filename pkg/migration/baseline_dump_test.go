package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLowercaseUnquotedSQL_KeywordsAndUnquotedIdents(t *testing.T) {
	got := lowercaseUnquotedSQL("CREATE TABLE FOO (BAR NUMBER)")
	want := "create table foo (bar number)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLowercaseUnquotedSQL_QuotedIdentifierPreserved(t *testing.T) {
	got := lowercaseUnquotedSQL(`CREATE TABLE "SVCCLR"."CONTRACT_DOC_ITEMS" (X NUMBER)`)
	want := `create table "SVCCLR"."CONTRACT_DOC_ITEMS" (x number)`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLowercaseUnquotedSQL_StringLiteralPreserved(t *testing.T) {
	got := lowercaseUnquotedSQL(`COMMENT ON COLUMN X.Y IS 'Идентификатор ДОГОВОРА'`)
	want := `comment on column x.y is 'Идентификатор ДОГОВОРА'`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLowercaseUnquotedSQL_DoubledSingleQuoteEscape(t *testing.T) {
	got := lowercaseUnquotedSQL(`INSERT INTO X VALUES ('IT''S HERE')`)
	want := `insert into x values ('IT''S HERE')`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLowercaseUnquotedSQL_DoubledDoubleQuoteEscape(t *testing.T) {
	got := lowercaseUnquotedSQL(`SELECT 1 AS "A""B" FROM DUAL`)
	want := `select 1 as "A""B" from dual`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLowercaseUnquotedSQL_MixedRealDDL(t *testing.T) {
	ddl := `
  CREATE TABLE "SVCCLR"."CONTRACT_DOC_ITEMS"
   (	"RID" NUMBER,
	"ID" NUMBER,
	"ITEM_VALUE" VARCHAR2(4000 CHAR)
   ) ;`
	want := `
  create table "SVCCLR"."CONTRACT_DOC_ITEMS"
   (	"RID" number,
	"ID" number,
	"ITEM_VALUE" varchar2(4000 char)
   ) ;`
	got := lowercaseUnquotedSQL(ddl)
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWriteKnownInvalidList_FormatAndOrder(t *testing.T) {
	dir := t.TempDir()
	objects := []ObjectRef{
		{Type: "PROCEDURE", Name: "CHANGE_TC_RELATION_SERVICES"},
		{Type: "TYPE", Name: "JSON_LIST$C$V1_1_0"},
		{Type: "PACKAGE", Name: "PKG_BILL"},
	}

	if err := WriteKnownInvalidList(dir, objects); err != nil {
		t.Fatalf("WriteKnownInvalidList: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "known_invalid.txt"))
	if err != nil {
		t.Fatalf("read known_invalid.txt: %v", err)
	}

	want := "PACKAGE:PKG_BILL\nPROCEDURE:CHANGE_TC_RELATION_SERVICES\nTYPE:JSON_LIST$C$V1_1_0\n"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// Every line must itself be a valid ObjectFilterPattern - the whole
	// point is that this file doubles as a ready-made exclude list.
	for _, line := range strings.Split(strings.TrimSpace(string(got)), "\n") {
		p := ObjectFilterPattern(line)
		var matchedAny bool
		for _, o := range objects {
			if p.matches(o) {
				matchedAny = true
			}
		}
		if !matchedAny {
			t.Errorf("line %q didn't match any known object as an ObjectFilterPattern", line)
		}
	}
}
