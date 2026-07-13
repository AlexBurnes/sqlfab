package migration

import "testing"

func TestFileVersion_StripsProjectPrefix(t *testing.T) {
	v, err := fileVersion("roam-support-1.2.3-1", "roam-support")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v != "1.2.3" {
		t.Fatalf("got %q, want %q", v, "1.2.3")
	}
}

func TestFileVersion_HandlesHyphenatedPrerelease(t *testing.T) {
	v, err := fileVersion("roam-support-1.2.3-rc.1-1", "roam-support")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v != "1.2.3-rc.1" {
		t.Fatalf("got %q, want %q", v, "1.2.3-rc.1")
	}
}

func TestFileVersion_ErrorsWhenPrefixDoesNotMatchProject(t *testing.T) {
	if _, err := fileVersion("other-project-1.2.3-1", "roam-support"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestFileVersion_ErrorsWhenNothingParsesAsVersion(t *testing.T) {
	if _, err := fileVersion("roam-support-notaversion", "roam-support"); err == nil {
		t.Fatal("expected error, got nil")
	}
}
