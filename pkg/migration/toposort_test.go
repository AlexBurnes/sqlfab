package migration

import "testing"

func indexOf(order []ObjectRef, ref ObjectRef) int {
	for i, o := range order {
		if o == ref {
			return i
		}
	}
	return -1
}

func TestTopoSortObjects_SimpleChain(t *testing.T) {
	table := ObjectRef{Owner: "SVCCLR", Type: "TABLE", Name: "T"}
	index := ObjectRef{Owner: "SVCCLR", Type: "INDEX", Name: "T_IDX"}
	trigger := ObjectRef{Owner: "SVCCLR", Type: "TRIGGER", Name: "T_TRG"}

	objects := []ObjectRef{trigger, index, table} // deliberately unsorted input
	edges := []DependencyEdge{
		{Child: index, Parent: table},
		{Child: trigger, Parent: table},
	}

	order, warnings, err := TopoSortObjects(objects, edges)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	if indexOf(order, table) >= indexOf(order, index) {
		t.Errorf("table must come before index: %+v", order)
	}
	if indexOf(order, table) >= indexOf(order, trigger) {
		t.Errorf("table must come before trigger: %+v", order)
	}
}

func TestTopoSortObjects_TransitiveChain(t *testing.T) {
	a := ObjectRef{Owner: "SVCCLR", Type: "TABLE", Name: "A"}
	b := ObjectRef{Owner: "SVCCLR", Type: "VIEW", Name: "B"} // depends on A
	c := ObjectRef{Owner: "SVCCLR", Type: "VIEW", Name: "C"} // depends on B

	objects := []ObjectRef{c, b, a}
	edges := []DependencyEdge{
		{Child: b, Parent: a},
		{Child: c, Parent: b},
	}

	order, _, err := TopoSortObjects(objects, edges)
	if err != nil {
		t.Fatal(err)
	}
	if indexOf(order, a) >= indexOf(order, b) || indexOf(order, b) >= indexOf(order, c) {
		t.Errorf("expected order A, B, C, got %+v", order)
	}
}

func TestTopoSortObjects_SelfEdgeIgnored(t *testing.T) {
	pkg := ObjectRef{Owner: "SVCCLR", Type: "PACKAGE", Name: "PKG_X"}
	body := ObjectRef{Owner: "SVCCLR", Type: "PACKAGE_BODY", Name: "PKG_X"}

	objects := []ObjectRef{body, pkg}
	edges := []DependencyEdge{
		{Child: body, Parent: pkg},
		{Child: pkg, Parent: pkg}, // self-edge, must be ignored
	}

	order, warnings, err := TopoSortObjects(objects, edges)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("self-edge should not produce a loop warning: %v", warnings)
	}
	if indexOf(order, pkg) >= indexOf(order, body) {
		t.Errorf("package spec must come before body: %+v", order)
	}
}

func TestTopoSortObjects_CycleForcesCreationWithWarning(t *testing.T) {
	x := ObjectRef{Owner: "SVCCLR", Type: "PACKAGE", Name: "X"}
	y := ObjectRef{Owner: "SVCCLR", Type: "PACKAGE", Name: "Y"}

	objects := []ObjectRef{x, y}
	edges := []DependencyEdge{
		{Child: x, Parent: y},
		{Child: y, Parent: x}, // genuine cycle
	}

	order, warnings, err := TopoSortObjects(objects, edges)
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 {
		t.Fatalf("expected both objects still present despite cycle, got %+v", order)
	}
	if len(warnings) == 0 {
		t.Error("expected a loop warning")
	}
}

func TestTopoSortObjects_UnrelatedObjectsKeepDeterministicOrder(t *testing.T) {
	a := ObjectRef{Owner: "SVCCLR", Type: "TABLE", Name: "A"}
	b := ObjectRef{Owner: "SVCCLR", Type: "TABLE", Name: "B"}

	order1, _, err := TopoSortObjects([]ObjectRef{b, a}, nil)
	if err != nil {
		t.Fatal(err)
	}
	order2, _, err := TopoSortObjects([]ObjectRef{a, b}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if order1[0] != order2[0] || order1[1] != order2[1] {
		t.Errorf("expected deterministic order regardless of input order: %+v vs %+v", order1, order2)
	}
}

func TestTopoSortObjects_DependencyOutsideScopeIgnored(t *testing.T) {
	child := ObjectRef{Owner: "SVCCLR", Type: "VIEW", Name: "V"}
	outside := ObjectRef{Owner: "OTHERSCHEMA", Type: "TABLE", Name: "T"}

	order, _, err := TopoSortObjects([]ObjectRef{child}, []DependencyEdge{
		{Child: child, Parent: outside},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 1 || order[0] != child {
		t.Errorf("expected just the in-scope object, got %+v", order)
	}
}
