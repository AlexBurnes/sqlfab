package migration

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// codeObjectTypes are PL/SQL units callable independently of any specific
// table. Confirmed live against a throwaway Oracle Free container
// (2026-07-10): CREATE OR REPLACE PACKAGE/PACKAGE BODY/FUNCTION/PROCEDURE
// succeeds even with an unresolved reference, leaving the object INVALID
// rather than failing - so their creation order (including order relative
// to each other) doesn't matter, as long as a final recompile pass runs
// afterward (see WriteBuildScript). TYPE_BODY behaves the same way and is
// included here; TYPE (the spec) is NOT, since a table column can be
// declared using a TYPE and that dependency is structural, same category
// as a table needing another table.
//
// TRIGGER and VIEW are deliberately excluded from this set even though
// they're PL/SQL-ish: a TRIGGER hard-fails (ORA-00942) if its own table
// doesn't exist yet, and a plain (non-FORCE) VIEW likewise needs its
// underlying table. Both stay dependency-bound domain objects.
var codeObjectTypes = map[string]bool{
	"PACKAGE":      true,
	"PACKAGE_BODY": true,
	"FUNCTION":     true,
	"PROCEDURE":    true,
	"TYPE_BODY":    true,
}

// smallClusterThreshold: domain clusters smaller than this merge into a
// single "common" file instead of getting their own near-empty file
// (Alex, 2026-07-09: "меньше 5-10 штук").
const smallClusterThreshold = 5

// splitCodeObjects separates standalone PL/SQL units (see codeObjectTypes)
// from domain objects (tables, views, triggers, indexes, constraints,
// sequences, TYPE specs).
func splitCodeObjects(objects []ObjectRef) (code, domain []ObjectRef) {
	for _, o := range objects {
		if codeObjectTypes[o.Type] {
			code = append(code, o)
		} else {
			domain = append(domain, o)
		}
	}
	return code, domain
}

// domainEdges drops every edge touching a code object on either end.
// Code's existence is already guaranteed by build-script phase ordering
// (code.sql always runs first), and order among code objects themselves
// doesn't matter (see codeObjectTypes) - so those edges add nothing to the
// domain topo sort/clustering and are pruned to keep the graph small and
// avoid spurious cycle warnings from the code mega-cluster (empirically,
// svcclr's package/function dependency graph forms one 106-of-166-object
// connected component - not worth dragging into the domain graph).
func domainEdges(edges []DependencyEdge) []DependencyEdge {
	var out []DependencyEdge
	for _, e := range edges {
		if codeObjectTypes[e.Child.Type] || codeObjectTypes[e.Parent.Type] {
			continue
		}
		out = append(out, e)
	}
	return out
}

// clusterDomainObjects groups domain objects into connected components of
// the undirected dependency graph. Objects in different components share
// no edge in either direction, so the resulting files can be @-included in
// any order relative to each other; only intra-cluster order
// (TopoSortObjects) matters.
func clusterDomainObjects(objects []ObjectRef, edges []DependencyEdge) [][]ObjectRef {
	parent := make(map[ObjectRef]ObjectRef, len(objects))
	inScope := make(map[ObjectRef]bool, len(objects))
	for _, o := range objects {
		parent[o] = o
		inScope[o] = true
	}

	var find func(ObjectRef) ObjectRef
	find = func(o ObjectRef) ObjectRef {
		if parent[o] != o {
			parent[o] = find(parent[o])
		}
		return parent[o]
	}
	union := func(a, b ObjectRef) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}

	for _, e := range edges {
		if inScope[e.Child] && inScope[e.Parent] {
			union(e.Child, e.Parent)
		}
	}

	groups := make(map[ObjectRef][]ObjectRef)
	for _, o := range objects {
		root := find(o)
		groups[root] = append(groups[root], o)
	}

	clusters := make([][]ObjectRef, 0, len(groups))
	for _, g := range groups {
		clusters = append(clusters, g)
	}
	return clusters
}

// clusterName derives a domain file name from the alphabetically-first
// name in the cluster, preferring TABLE objects (a domain is anchored by
// its tables - decided 2026-07-09), taking the prefix before the first
// "_". Falls back to any object's name if the cluster has no TABLE.
func clusterName(cluster []ObjectRef) string {
	candidates := make([]string, 0, len(cluster))
	for _, o := range cluster {
		if o.Type == "TABLE" {
			candidates = append(candidates, o.Name)
		}
	}
	if len(candidates) == 0 {
		for _, o := range cluster {
			candidates = append(candidates, o.Name)
		}
	}
	sort.Strings(candidates)
	first := candidates[0]
	if idx := strings.Index(first, "_"); idx > 0 {
		first = first[:idx]
	}
	return strings.ToLower(first)
}

// groupIntoDomainFiles names each cluster and merges clusters smaller than
// smallClusterThreshold into a single "common" bucket, avoiding a build/
// directory full of near-empty per-domain files for trivial clusters.
func groupIntoDomainFiles(clusters [][]ObjectRef) map[string][]ObjectRef {
	files := make(map[string][]ObjectRef)
	var common []ObjectRef
	for _, c := range clusters {
		if len(c) < smallClusterThreshold {
			common = append(common, c...)
			continue
		}
		files[clusterName(c)] = append(files[clusterName(c)], c...)
	}
	if len(common) > 0 {
		files["common"] = common
	}
	return files
}

// baselineFileName mirrors writeBaselineFile's own name mangling (see
// baseline_dump.go) so include files reference the exact same path.
func baselineFileName(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), "$", "_a_")
}

// WriteBuildScript writes outDir/build/: code.sql (flat, standalone PL/SQL
// units), one file per domain cluster plus common.sql (each in dependency
// order via TopoSortObjects), and _build.sql that @-includes all of them in
// the order proven safe live (2026-07-10): code first (order-independent,
// left INVALID if unresolved), domain files second (clusters may run in
// any relative order - no edges cross components by construction), then a
// final UTL_RECOMP.RECOMP_SERIAL pass to fix anything still INVALID.
func WriteBuildScript(outDir string, objects []ObjectRef, edges []DependencyEdge, owner, platformVersion string) error {
	code, domain := splitCodeObjects(objects)
	dEdges := domainEdges(edges)

	clusters := clusterDomainObjects(domain, dEdges)
	files := groupIntoDomainFiles(clusters)

	buildDir := filepath.Join(outDir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return err
	}

	var includes []string

	// First: sqlfab's own tracking tables, seeded with the platform
	// version this dump was taken at - see migration_tables.go. No
	// dependency on anything else in the schema, so placement ahead of
	// everything is safe and keeps tracking available from the very start
	// of the build.
	if err := WriteMigrationTablesFile(buildDir, platformVersion); err != nil {
		return err
	}
	includes = append(includes, "migration_tables.sql")

	if len(code) > 0 {
		sort.Slice(code, func(i, j int) bool {
			if code[i].Type != code[j].Type {
				return code[i].Type < code[j].Type
			}
			return code[i].Name < code[j].Name
		})
		if err := writeIncludeFile(buildDir, "code.sql", code); err != nil {
			return err
		}
		includes = append(includes, "code.sql")
	}

	names := make([]string, 0, len(files))
	for name := range files {
		if name != "common" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if _, ok := files["common"]; ok {
		names = append(names, "common")
	}

	for _, name := range names {
		ordered, _, err := TopoSortObjects(files[name], dEdges)
		if err != nil {
			return err
		}
		fname := name + ".sql"
		if err := writeIncludeFile(buildDir, fname, ordered); err != nil {
			return err
		}
		includes = append(includes, fname)
	}

	return writeBuildSQL(buildDir, includes, owner)
}

func writeIncludeFile(buildDir, filename string, objs []ObjectRef) error {
	var b strings.Builder
	for _, o := range objs {
		rel := filepath.Join("..", strings.ToLower(o.Type), baselineFileName(o.Name)+".sql")
		b.WriteString("@" + rel + "\n")
	}
	return os.WriteFile(filepath.Join(buildDir, filename), []byte(b.String()), 0o644)
}

func writeBuildSQL(buildDir string, includes []string, owner string) error {
	var b strings.Builder
	for _, inc := range includes {
		b.WriteString("@" + inc + "\n")
	}
	b.WriteString("\n")
	// SYS.-qualified: confirmed live (2026-07-10) that UTL_RECOMP has no
	// PUBLIC synonym on a stock Oracle Free install, so an unqualified
	// call fails PLS-00201 even with EXECUTE granted directly.
	//
	// A real PL/SQL block, not SQL*Plus's "EXEC ..." shorthand: EXEC is a
	// client-side convenience SQL*Plus expands to this same block before
	// sending it to the server - a plain BEGIN/END works identically via
	// sqlplus AND via a database/sql ExecContext call (sqlfab's own
	// baseline build executor has no SQL*Plus client to expand it for us).
	fmt.Fprintf(&b, "BEGIN\n  SYS.UTL_RECOMP.RECOMP_SERIAL('%s');\nEND;\n/\n", strings.ToUpper(owner))
	return os.WriteFile(filepath.Join(buildDir, "_build.sql"), []byte(b.String()), 0o644)
}
