package migration

import (
	"strings"
	"testing"
	"time"
)

func TestFormatOracleValue_Null(t *testing.T) {
	if got := formatOracleValue(nil, "NUMBER"); got != "NULL" {
		t.Errorf("got %q, want NULL", got)
	}
}

func TestFormatOracleValue_NumberAsString(t *testing.T) {
	got := formatOracleValue("719", "NUMBER")
	if got != "719" {
		t.Errorf("got %q, want 719 (unquoted)", got)
	}
}

func TestFormatOracleValue_TextQuotedAndEscaped(t *testing.T) {
	got := formatOracleValue("it's here", "VARCHAR2")
	want := "'it''s here'"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatOracleValue_UnicodeTextPreserved(t *testing.T) {
	got := formatOracleValue("Статус CDR-файла", "NCHAR")
	want := "'Статус CDR-файла'"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatOracleValue_Date(t *testing.T) {
	d := time.Date(2016, 8, 25, 13, 35, 58, 0, time.UTC)
	got := formatOracleValue(d, "DATE")
	want := "to_date('2016-08-25 13:35:58', 'yyyy-mm-dd hh24:mi:ss')"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSequenceCatchupSQL_ContainsExpectedPieces(t *testing.T) {
	sql := SequenceCatchupSQL("DIC_LIST", "ID", "DIC_LIST$SQ$ID")
	for _, want := range []string{
		"select nvl(max(id), 0) into v_max from dic_list;",
		"select dic_list$sq$id.nextval into v_cur from dual;",
		"if v_max > v_cur then",
		"alter sequence dic_list$sq$id increment by",
		"alter sequence dic_list$sq$id increment by 1 nocache",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected generated SQL to contain %q, got:\n%s", want, sql)
		}
	}
}

func TestSequenceCatchupSQL_LowercasesInput(t *testing.T) {
	sql := SequenceCatchupSQL("DIC_LIST", "ID", "DIC_LIST$SQ$ID")
	if strings.ContainsAny(sql, "DICLQ") { // no uppercase letters from the identifiers should survive
		t.Errorf("expected fully lowercase identifiers, got:\n%s", sql)
	}
}
