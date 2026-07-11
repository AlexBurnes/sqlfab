package migration

import (
	"fmt"
	"sort"
)

// ObjectRef identifies one database object for baseline dump ordering.
// Type follows the same normalization as ddlexp (roam/ddlexp): spaces
// replaced with underscores (e.g. "PACKAGE_BODY"), plus the synthetic
// "CONSTRAINT"/"REF_CONSTRAINT" pseudo-types for dba_constraints rows.
type ObjectRef struct {
	Owner string
	Type  string
	Name  string
}

func (o ObjectRef) String() string {
	return fmt.Sprintf("%s.%s.%s", o.Owner, o.Type, o.Name)
}

// DependencyEdge records that Child depends on Parent (Parent must be
// created first). Sourced from all_dependencies / all_indexes /
// all_constraints - see roam/ddlexp/ddlexp/exp_dep.sql for the original
// query this mirrors.
type DependencyEdge struct {
	Child  ObjectRef
	Parent ObjectRef
}

// TopoSortObjects orders objects so that every dependency (per edges)
// comes before what depends on it - a direct port of roam/ddlexp's
// prep_dep.pl algorithm (DFS over the dependency graph), adapted to
// operate on parsed ObjectRef/DependencyEdge instead of spooled text.
//
// A dependency cycle does not error out: the object that closes the loop
// is force-appended (matching prep_dep.pl's own "WARNING: object
// dependency loop detected, force create it" behaviour) and reported in
// the returned warnings, since Oracle itself allows creating objects with
// unresolved forward references in some cases (e.g. mutually recursive
// package specs) and a hard failure here would block the whole dump.
// Self-edges (an object listed as its own dependency - happens for
// PACKAGE/PACKAGE_BODY pairs sharing a name in the source data) are
// ignored, same as prep_dep.pl's explicit "avoid PACKAGE and PACKAGE_BODY
// dependency on the same object" case.
func TopoSortObjects(objects []ObjectRef, edges []DependencyEdge) (order []ObjectRef, warnings []string, err error) {
	type node struct {
		ref      ObjectRef
		parents  []ObjectRef
		visiting bool
		done     bool
	}

	nodes := make(map[ObjectRef]*node, len(objects))
	for _, o := range objects {
		nodes[o] = &node{ref: o}
	}
	for _, e := range edges {
		if e.Child == e.Parent {
			continue // self-edge, e.g. PACKAGE vs PACKAGE_BODY sharing a name
		}
		child, ok := nodes[e.Child]
		if !ok {
			continue // dependency on an object outside this dump's scope
		}
		if _, ok := nodes[e.Parent]; !ok {
			continue
		}
		child.parents = append(child.parents, e.Parent)
	}

	// Deterministic traversal order (sorted input) so output is stable
	// across runs - real dump output should diff cleanly in git.
	sorted := make([]ObjectRef, len(objects))
	copy(sorted, objects)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Type != sorted[j].Type {
			return sorted[i].Type < sorted[j].Type
		}
		return sorted[i].Name < sorted[j].Name
	})
	var visit func(n *node) error
	visit = func(n *node) error {
		if n.done {
			return nil
		}
		if n.visiting {
			warnings = append(warnings, fmt.Sprintf("dependency loop detected at %s, forcing creation now", n.ref))
			return nil
		}
		n.visiting = true
		parents := make([]ObjectRef, len(n.parents))
		copy(parents, n.parents)
		sort.Slice(parents, func(i, j int) bool { return parents[i].String() < parents[j].String() })
		for _, p := range parents {
			pn := nodes[p]
			if pn.done {
				continue
			}
			if err := visit(pn); err != nil {
				return err
			}
		}
		n.visiting = false
		n.done = true
		order = append(order, n.ref)
		return nil
	}

	for _, o := range sorted {
		if err := visit(nodes[o]); err != nil {
			return nil, warnings, err
		}
	}
	return order, warnings, nil
}
