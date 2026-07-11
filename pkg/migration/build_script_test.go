package migration

import "testing"

func TestSplitCodeObjects(t *testing.T) {
	pkg := ObjectRef{Type: "PACKAGE", Name: "PKG_A"}
	body := ObjectRef{Type: "PACKAGE_BODY", Name: "PKG_A"}
	fn := ObjectRef{Type: "FUNCTION", Name: "F1"}
	table := ObjectRef{Type: "TABLE", Name: "T1"}
	trg := ObjectRef{Type: "TRIGGER", Name: "TR1"}
	view := ObjectRef{Type: "VIEW", Name: "V1"}
	typeSpec := ObjectRef{Type: "TYPE", Name: "TY1"}

	code, domain := splitCodeObjects([]ObjectRef{pkg, body, fn, table, trg, view, typeSpec})

	if len(code) != 3 {
		t.Errorf("expected 3 code objects (package/body/function), got %d: %+v", len(code), code)
	}
	if len(domain) != 4 {
		t.Errorf("expected 4 domain objects (table/trigger/view/type-spec), got %d: %+v", len(domain), domain)
	}
}

func TestDomainEdges_DropsCodeTouchingEdges(t *testing.T) {
	table := ObjectRef{Type: "TABLE", Name: "T1"}
	trg := ObjectRef{Type: "TRIGGER", Name: "TR1"}
	pkg := ObjectRef{Type: "PACKAGE", Name: "PKG_A"}

	edges := []DependencyEdge{
		{Child: trg, Parent: table},       // domain-domain: keep
		{Child: trg, Parent: pkg},         // domain-code: drop
		{Child: pkg, Parent: pkg},         // code-code: drop
	}

	out := domainEdges(edges)
	if len(out) != 1 || out[0].Child != trg || out[0].Parent != table {
		t.Errorf("expected only the trigger->table edge to survive, got %+v", out)
	}
}

func TestClusterDomainObjects_SeparatesUnrelatedComponents(t *testing.T) {
	t1 := ObjectRef{Type: "TABLE", Name: "T1"}
	idx1 := ObjectRef{Type: "INDEX", Name: "IDX1"}
	t2 := ObjectRef{Type: "TABLE", Name: "T2"}
	idx2 := ObjectRef{Type: "INDEX", Name: "IDX2"}

	objects := []ObjectRef{t1, idx1, t2, idx2}
	edges := []DependencyEdge{
		{Child: idx1, Parent: t1},
		{Child: idx2, Parent: t2},
	}

	clusters := clusterDomainObjects(objects, edges)
	if len(clusters) != 2 {
		t.Fatalf("expected 2 separate clusters, got %d: %+v", len(clusters), clusters)
	}
	for _, c := range clusters {
		if len(c) != 2 {
			t.Errorf("expected each cluster to have 2 objects, got %+v", c)
		}
	}
}

func TestClusterDomainObjects_MergesConnectedObjects(t *testing.T) {
	t1 := ObjectRef{Type: "TABLE", Name: "T1"}
	idx1 := ObjectRef{Type: "INDEX", Name: "IDX1"}
	trg1 := ObjectRef{Type: "TRIGGER", Name: "TR1"}

	objects := []ObjectRef{t1, idx1, trg1}
	edges := []DependencyEdge{
		{Child: idx1, Parent: t1},
		{Child: trg1, Parent: t1},
	}

	clusters := clusterDomainObjects(objects, edges)
	if len(clusters) != 1 || len(clusters[0]) != 3 {
		t.Fatalf("expected single 3-object cluster, got %+v", clusters)
	}
}

func TestClusterName_PrefersTableAlphabeticalPrefix(t *testing.T) {
	cluster := []ObjectRef{
		{Type: "VIEW", Name: "AAA_VIEW"},
		{Type: "TABLE", Name: "TREC_IOT_MAIN"},
		{Type: "TABLE", Name: "TREC_SUB"},
	}
	name := clusterName(cluster)
	if name != "trec" {
		t.Errorf("expected 'trec' (alphabetically-first TABLE name's prefix before '_'), got %q", name)
	}
}

func TestClusterName_FallsBackWhenNoTable(t *testing.T) {
	cluster := []ObjectRef{
		{Type: "VIEW", Name: "ZZZ_VIEW"},
		{Type: "VIEW", Name: "AAA_VIEW"},
	}
	name := clusterName(cluster)
	if name != "aaa" {
		t.Errorf("expected fallback to alphabetically-first object name, got %q", name)
	}
}

func TestGroupIntoDomainFiles_MergesSmallClustersIntoCommon(t *testing.T) {
	big := make([]ObjectRef, smallClusterThreshold)
	for i := range big {
		big[i] = ObjectRef{Type: "TABLE", Name: "BIG_T"}
	}
	small := []ObjectRef{{Type: "TABLE", Name: "SMALL_T"}}

	files := groupIntoDomainFiles([][]ObjectRef{big, small})

	if _, ok := files["big"]; !ok {
		t.Errorf("expected big cluster to get its own file, got keys %v", keysOf(files))
	}
	if common, ok := files["common"]; !ok || len(common) != 1 {
		t.Errorf("expected small cluster merged into common, got %+v", files["common"])
	}
}

func keysOf(m map[string][]ObjectRef) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
