package migration

import "testing"

func TestObjectFilterPattern_ExactTypeAndName(t *testing.T) {
	p := ObjectFilterPattern("TABLE:PART$TABLE")
	if !p.matches(ObjectRef{Type: "TABLE", Name: "PART$TABLE"}) {
		t.Error("expected exact match")
	}
	if p.matches(ObjectRef{Type: "TABLE", Name: "OTHER"}) {
		t.Error("expected no match on different name")
	}
	if p.matches(ObjectRef{Type: "VIEW", Name: "PART$TABLE"}) {
		t.Error("expected no match on different type")
	}
}

func TestObjectFilterPattern_WildcardType(t *testing.T) {
	p := ObjectFilterPattern("*:PART$TABLE")
	if !p.matches(ObjectRef{Type: "TABLE", Name: "PART$TABLE"}) {
		t.Error("expected match regardless of type")
	}
	if !p.matches(ObjectRef{Type: "VIEW", Name: "PART$TABLE"}) {
		t.Error("expected match regardless of type")
	}
}

func TestObjectFilterPattern_WildcardName(t *testing.T) {
	p := ObjectFilterPattern("TABLE:*")
	if !p.matches(ObjectRef{Type: "TABLE", Name: "ANYTHING"}) {
		t.Error("expected match on any name")
	}
	if p.matches(ObjectRef{Type: "VIEW", Name: "ANYTHING"}) {
		t.Error("expected no match on different type")
	}
}

func TestObjectFilterPattern_GlobName(t *testing.T) {
	p := ObjectFilterPattern("TYPE:SYS_PLSQL_*")
	if !p.matches(ObjectRef{Type: "TYPE", Name: "SYS_PLSQL_4542B165_1259_1"}) {
		t.Error("expected glob prefix match")
	}
	if p.matches(ObjectRef{Type: "TYPE", Name: "MY_CUSTOM_TYPE"}) {
		t.Error("expected no match for unrelated name")
	}
}

func TestObjectFilterPattern_CaseInsensitive(t *testing.T) {
	p := ObjectFilterPattern("table:part$table")
	if !p.matches(ObjectRef{Type: "TABLE", Name: "PART$TABLE"}) {
		t.Error("expected case-insensitive match")
	}
}

func TestObjectFilterPattern_Malformed(t *testing.T) {
	p := ObjectFilterPattern("no-colon-here")
	if p.matches(ObjectRef{Type: "TABLE", Name: "X"}) {
		t.Error("malformed pattern should never match")
	}
}

func TestFilterObjectsWithDependencies_AppliesDefaultsAndCustom(t *testing.T) {
	objects := []ObjectRef{
		{Type: "TYPE", Name: "SYS_PLSQL_123_1_1"},
		{Type: "SEQUENCE", Name: "ISEQ$$_456"},
		{Type: "TABLE", Name: "PART$TABLE"},
		{Type: "TABLE", Name: "REAL_TABLE"},
	}
	kept := filterObjectsWithDependencies(objects, nil, []string{"TABLE:PART$TABLE"})
	if len(kept) != 1 || kept[0].Name != "REAL_TABLE" {
		t.Errorf("expected only REAL_TABLE to survive, got %+v", kept)
	}
}

func TestFilterObjectsWithDependencies_NoExcludesStillAppliesDefaults(t *testing.T) {
	objects := []ObjectRef{
		{Type: "TYPE", Name: "SYS_PLSQL_123_1_1"},
		{Type: "TABLE", Name: "REAL_TABLE"},
	}
	kept := filterObjectsWithDependencies(objects, nil, nil)
	if len(kept) != 1 || kept[0].Name != "REAL_TABLE" {
		t.Errorf("expected default excludes to still apply, got %+v", kept)
	}
}

// This is the exact scenario that broke against real svcclrec (2026-07-09):
// a constraint with an Oracle auto-generated name (SYS_C00100000) carries
// no trace of its owning table's name, so a name-only filter can never
// match it - only propagation through the real dependency edge can.
func TestFilterObjectsWithDependencies_PropagatesToConstraintWithUnrelatedName(t *testing.T) {
	table := ObjectRef{Type: "TABLE", Name: "TREC_IOT_20260709"}
	constraint := ObjectRef{Type: "CONSTRAINT", Name: "SYS_C00100000"}
	keptTable := ObjectRef{Type: "TABLE", Name: "REAL_TABLE"}

	objects := []ObjectRef{table, constraint, keptTable}
	edges := []DependencyEdge{
		{Child: constraint, Parent: table},
	}

	kept := filterObjectsWithDependencies(objects, edges, []string{"*:TREC_IOT*"})
	if len(kept) != 1 || kept[0] != keptTable {
		t.Errorf("expected only REAL_TABLE to survive (constraint should follow its excluded table), got %+v", kept)
	}
}

func TestFilterObjectsWithDependencies_TransitiveThroughTwoHops(t *testing.T) {
	table := ObjectRef{Type: "TABLE", Name: "EXCLUDED_TABLE"}
	index := ObjectRef{Type: "INDEX", Name: "SOME_INDEX"}
	trigger := ObjectRef{Type: "TRIGGER", Name: "SOME_TRIGGER"} // depends on the index, not the table directly

	objects := []ObjectRef{table, index, trigger}
	edges := []DependencyEdge{
		{Child: index, Parent: table},
		{Child: trigger, Parent: index},
	}

	kept := filterObjectsWithDependencies(objects, edges, []string{"TABLE:EXCLUDED_TABLE"})
	if len(kept) != 0 {
		t.Errorf("expected exclusion to propagate transitively through two hops, got %+v", kept)
	}
}

func TestFilterObjectsWithDependencies_UnrelatedObjectsSurvive(t *testing.T) {
	table := ObjectRef{Type: "TABLE", Name: "EXCLUDED_TABLE"}
	unrelated := ObjectRef{Type: "PACKAGE", Name: "PKG_UTILS"}

	objects := []ObjectRef{table, unrelated}
	kept := filterObjectsWithDependencies(objects, nil, []string{"TABLE:EXCLUDED_TABLE"})
	if len(kept) != 1 || kept[0] != unrelated {
		t.Errorf("expected unrelated object to survive, got %+v", kept)
	}
}
