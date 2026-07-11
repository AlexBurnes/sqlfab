package migration

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempTNSNames(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tnsnames.ora")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseTNSNames_SingleLineServiceName(t *testing.T) {
	path := writeTempTNSNames(t, `SK = (DESCRIPTION = (ADDRESS_LIST = (ADDRESS = (PROTOCOL = TCP)(HOST = clr-db)(PORT = 1521)))(CONNECT_DATA = (SERVER = DEDICATED)(SERVICE_NAME = SK)))`)
	all, err := ParseTNSNames(path)
	if err != nil {
		t.Fatal(err)
	}
	desc, ok := all["SK"]
	if !ok {
		t.Fatalf("alias SK not found: %+v", all)
	}
	if desc.Host != "clr-db" || desc.Port != 1521 || desc.ServiceName != "SK" {
		t.Errorf("unexpected descriptor: %+v", desc)
	}
}

func TestParseTNSNames_CaseInsensitiveAlias(t *testing.T) {
	path := writeTempTNSNames(t, `SK = (DESCRIPTION = (ADDRESS = (PROTOCOL = TCP)(HOST = clr-db)(PORT = 1521))(CONNECT_DATA = (SERVICE_NAME = SK)))`)
	desc, err := ResolveTNSAlias(path, "sk")
	if err != nil {
		t.Fatal(err)
	}
	if desc.Host != "clr-db" {
		t.Errorf("unexpected host: %q", desc.Host)
	}
}

func TestParseTNSNames_SidFallback(t *testing.T) {
	path := writeTempTNSNames(t, `TESTDB = (DESCRIPTION = (ADDRESS = (PROTOCOL = TCP)(HOST = dbhost)(PORT = 1522))(CONNECT_DATA = (SID = TESTDB)))`)
	desc, err := ResolveTNSAlias(path, "TESTDB")
	if err != nil {
		t.Fatal(err)
	}
	if desc.ServiceName != "TESTDB" || desc.Port != 1522 {
		t.Errorf("unexpected descriptor: %+v", desc)
	}
}

func TestParseTNSNames_MultipleAliases(t *testing.T) {
	path := writeTempTNSNames(t, `
# comment line, should be ignored
SK = (DESCRIPTION = (ADDRESS = (PROTOCOL = TCP)(HOST = clr-db)(PORT = 1521))(CONNECT_DATA = (SERVICE_NAME = SK)))
GP = (DESCRIPTION = (ADDRESS = (PROTOCOL = TCP)(HOST = gp-db)(PORT = 1521))(CONNECT_DATA = (SERVICE_NAME = GP)))
`)
	all, err := ParseTNSNames(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 aliases, got %d: %+v", len(all), all)
	}
	if all["SK"].Host != "clr-db" || all["GP"].Host != "gp-db" {
		t.Errorf("unexpected result: %+v", all)
	}
}

func TestParseTNSNames_MultipleNamesForOneEntry(t *testing.T) {
	path := writeTempTNSNames(t, `SK,SK_ALIAS = (DESCRIPTION = (ADDRESS = (PROTOCOL = TCP)(HOST = clr-db)(PORT = 1521))(CONNECT_DATA = (SERVICE_NAME = SK)))`)
	all, err := ParseTNSNames(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := all["SK"]; !ok {
		t.Error("expected alias SK present")
	}
	if _, ok := all["SK_ALIAS"]; !ok {
		t.Error("expected alias SK_ALIAS present")
	}
}

func TestResolveTNSAlias_NotFound(t *testing.T) {
	path := writeTempTNSNames(t, `SK = (DESCRIPTION = (ADDRESS = (PROTOCOL = TCP)(HOST = clr-db)(PORT = 1521))(CONNECT_DATA = (SERVICE_NAME = SK)))`)
	_, err := ResolveTNSAlias(path, "NOPE")
	if err == nil {
		t.Fatal("expected error for missing alias")
	}
}
