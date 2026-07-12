package migration

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// excludedObjectTypes mirrors roam/ddlexp's own filter: object types that
// either aren't independently creatable DDL (LOB, table/index partitions
// belong to their table), aren't portable (DATABASE LINK), or are noise
// (JAVA RESOURCE, SYNONYM - regenerated separately if ever needed).
var excludedObjectTypes = map[string]bool{
	"LOB": true, "SYNONYM": true, "TABLE PARTITION": true,
	"JAVA RESOURCE": true, "INDEX PARTITION": true,
	"LOB PARTITION": true, "DATABASE LINK": true,
}

// defaultExcludePatterns are always applied on top of any caller-supplied
// patterns - Oracle implementation-detail shadow objects that
// DBMS_METADATA.GET_DDL can never export standalone (confirmed via
// ORA-31603 on a real 2590-object schema dump, 2026-07-09): PL/SQL
// package-internal collection/record types, and Oracle 12c+ identity-
// column auto-sequences. Both are already captured inside their owning
// package/table's own DDL, so skipping them isn't a data loss, just
// avoids a doomed DBMS_METADATA round-trip per object.
var defaultExcludePatterns = []string{
	"TYPE:SYS_PLSQL_*",
	"SEQUENCE:ISEQ$$_*",
}

// ObjectFilterPattern is one "type:name" exclude pattern for
// DumpBaselineOracle. Either side may be "*" to match anything; name
// supports shell-glob wildcards (path.Match syntax: "*", "?", "[...]").
// Matching is case-insensitive (Oracle stores unquoted names uppercase in
// ALL_OBJECTS regardless of how a pattern is typed).
//
// Examples: "*:PART$*" (any type, name starts with PART$),
// "TABLE:*" (every table), "SEQUENCE:ISEQ$$_*" (identity auto-sequences).
type ObjectFilterPattern string

// matches reports whether pattern excludes obj. A malformed pattern (no
// ':') matches nothing rather than erroring - callers building filter
// lists from config should validate patterns separately if that matters.
func (pattern ObjectFilterPattern) matches(obj ObjectRef) bool {
	typePart, namePart, ok := strings.Cut(string(pattern), ":")
	if !ok {
		return false
	}
	if typePart != "*" && !strings.EqualFold(typePart, obj.Type) {
		return false
	}
	if namePart == "*" {
		return true
	}
	matched, _ := path.Match(strings.ToUpper(namePart), strings.ToUpper(obj.Name))
	return matched
}

// directlyExcluded returns the set of objects matched by any pattern in
// excludes (defaultExcludePatterns are always included on top).
func directlyExcluded(objects []ObjectRef, excludes []string) map[ObjectRef]bool {
	patterns := make([]ObjectFilterPattern, 0, len(defaultExcludePatterns)+len(excludes))
	for _, p := range defaultExcludePatterns {
		patterns = append(patterns, ObjectFilterPattern(p))
	}
	for _, p := range excludes {
		patterns = append(patterns, ObjectFilterPattern(p))
	}

	excluded := make(map[ObjectRef]bool)
	for _, obj := range objects {
		for _, p := range patterns {
			if p.matches(obj) {
				excluded[obj] = true
				break
			}
		}
	}
	return excluded
}

// filterObjectsWithDependencies drops every object matched by a name
// pattern (see directlyExcluded), THEN propagates exclusion transitively
// to every object depending on an excluded object - e.g. a CONSTRAINT or
// INDEX whose own name carries no trace of its owning table (Oracle's
// default "SYS_C##########" auto-generated constraint names, confirmed
// live against svcclrec 2026-07-09: excluding tables by name-pattern
// alone left thousands of their constraints behind, because the pattern
// had nothing to match against on the constraint's own name) still gets
// excluded once its owning table does, via the real dependency edge
// rather than a name guess.
func filterObjectsWithDependencies(objects []ObjectRef, edges []DependencyEdge, excludes []string) []ObjectRef {
	excluded := directlyExcluded(objects, excludes)

	parentsOf := make(map[ObjectRef][]ObjectRef, len(edges))
	for _, e := range edges {
		parentsOf[e.Child] = append(parentsOf[e.Child], e.Parent)
	}

	for changed := true; changed; {
		changed = false
		for _, obj := range objects {
			if excluded[obj] {
				continue
			}
			for _, p := range parentsOf[obj] {
				if excluded[p] {
					excluded[obj] = true
					changed = true
					break
				}
			}
		}
	}

	kept := make([]ObjectRef, 0, len(objects))
	for _, obj := range objects {
		if !excluded[obj] {
			kept = append(kept, obj)
		}
	}
	return kept
}

// DumpBaselineOracle extracts every object owned by owner into
// outDir/<type>/<name>.sql (type/name lowercase - see lowercaseUnquotedSQL
// for why), ordered so a fresh schema can be recreated by running the
// files in the returned order (dependencies before dependents - see
// TopoSortObjects). It queries ALL_OBJECTS / ALL_DEPENDENCIES /
// ALL_INDEXES / ALL_CONSTRAINTS (not the DBA_* views ddlexp used - see
// roam/ddlexp/ddlexp/*.sql), so it runs under a normal schema-owner
// connection, no sysdba required.
//
// excludePatterns are "type:name" glob patterns (see ObjectFilterPattern)
// for objects to skip entirely - e.g. svcclrec's PKG_PARTITION-managed
// partition tables, driven by that schema's own part$table registry
// rather than hardcoded names. defaultExcludePatterns (Oracle
// implementation-detail shadow objects) are always applied on top.
//
// DDL text comes from DBMS_METADATA.GET_DDL with the same transform
// params ddlexp sets (PRETTY on, SQLTERMINATOR on, SEGMENT_ATTRIBUTES/
// STORAGE off, TABLESPACE on) so the output is portable, readable SQL
// rather than a verbatim dump of this instance's physical storage.
func DumpBaselineOracle(ctx context.Context, db *sql.DB, owner, outDir string, excludePatterns []string, platformVersion string) (order []ObjectRef, warnings []string, err error) {
	if err := setOracleDDLTransformParams(ctx, db); err != nil {
		return nil, nil, fmt.Errorf("set transform params: %w", err)
	}

	objects, err := queryOracleObjects(ctx, db, owner)
	if err != nil {
		return nil, nil, fmt.Errorf("query objects: %w", err)
	}
	edges, err := queryOracleDependencies(ctx, db, owner)
	if err != nil {
		return nil, nil, fmt.Errorf("query dependencies: %w", err)
	}
	objects = filterObjectsWithDependencies(objects, edges, excludePatterns)

	order, warnings, err = TopoSortObjects(objects, edges)
	if err != nil {
		return nil, warnings, fmt.Errorf("order objects: %w", err)
	}

	for _, obj := range order {
		ddl, err := getOracleDDL(ctx, db, obj)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skip %s: %v", obj, err))
			continue
		}
		if err := writeBaselineFile(outDir, obj, lowercaseUnquotedSQL(ddl)); err != nil {
			return order, warnings, fmt.Errorf("write %s: %w", obj, err)
		}
	}

	if err := WriteBuildScript(outDir, order, edges, owner, platformVersion); err != nil {
		return order, warnings, fmt.Errorf("write build script: %w", err)
	}

	invalid, err := queryInvalidObjects(ctx, db, owner)
	if err != nil {
		return order, warnings, fmt.Errorf("query invalid objects: %w", err)
	}
	if err := WriteKnownInvalidList(outDir, invalid); err != nil {
		return order, warnings, fmt.Errorf("write known_invalid.txt: %w", err)
	}
	return order, warnings, nil
}

// queryInvalidObjects returns every object in owner's schema whose status
// isn't 'VALID' on the source database - i.e. already broken before this
// dump ever ran (confirmed live, 2026-07-10: CHANGE_TC_RELATION_SERVICES
// has a parameter with no declared type in the real production source
// itself, ALL_SOURCE and all). Recorded via WriteKnownInvalidList so a
// later rebuild-and-validate pass can subtract these instead of blaming
// the build script for pre-existing production defects.
func queryInvalidObjects(ctx context.Context, db *sql.DB, owner string) ([]ObjectRef, error) {
	var objs []ObjectRef
	rows, err := db.QueryContext(ctx, `
		SELECT object_type, object_name
		FROM all_objects
		WHERE owner = :1 AND status != 'VALID' AND object_name NOT LIKE 'BIN$%'
	`, owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var objType, name string
		if err := rows.Scan(&objType, &name); err != nil {
			return nil, err
		}
		objs = append(objs, ObjectRef{Owner: owner, Type: normalizeType(objType), Name: name})
	}
	return objs, rows.Err()
}

// WriteKnownInvalidList writes outDir/known_invalid.txt, one "TYPE:NAME"
// line per object - the same format ObjectFilterPattern already parses, so
// the file doubles as a ready-made exclude list when diffing a rebuilt
// schema's invalid objects against what was already broken before the
// dump ran.
func WriteKnownInvalidList(outDir string, objects []ObjectRef) error {
	sorted := make([]ObjectRef, len(objects))
	copy(sorted, objects)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Type != sorted[j].Type {
			return sorted[i].Type < sorted[j].Type
		}
		return sorted[i].Name < sorted[j].Name
	})
	var b strings.Builder
	for _, o := range sorted {
		fmt.Fprintf(&b, "%s:%s\n", o.Type, o.Name)
	}
	return os.WriteFile(filepath.Join(outDir, "known_invalid.txt"), []byte(b.String()), 0o644)
}

// lowercaseUnquotedSQL lowercases SQL keywords and unquoted identifiers,
// leaving the contents of "double-quoted identifiers" and 'single-quoted
// string literals' exactly as-is. DBMS_METADATA.GET_DDL returns Oracle's
// default UPPERCASE style; per Alex's convention, unquoted SQL should read
// lowercase while quoted identifiers keep whatever case Oracle actually
// stores (and string literal contents/data must never be altered).
//
// Handles Oracle's doubled-quote escape (e.g. 'it''s', "a""b") - a quote
// character immediately followed by itself is content, not a terminator.
func lowercaseUnquotedSQL(ddl string) string {
	var b strings.Builder
	b.Grow(len(ddl))
	runes := []rune(ddl)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r != '"' && r != '\'' {
			b.WriteRune(unicodeToLower(r))
			continue
		}
		quote := r
		b.WriteRune(r)
		i++
		for i < len(runes) {
			b.WriteRune(runes[i])
			if runes[i] == quote {
				if i+1 < len(runes) && runes[i+1] == quote {
					b.WriteRune(runes[i+1])
					i += 2
					continue
				}
				break
			}
			i++
		}
	}
	return b.String()
}

func unicodeToLower(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

func setOracleDDLTransformParams(ctx context.Context, db *sql.DB) error {
	params := []struct {
		name  string
		value bool
	}{
		{"PRETTY", true},
		{"SQLTERMINATOR", true},
		{"SEGMENT_ATTRIBUTES", false},
		{"STORAGE", false},
		{"TABLESPACE", true},
		{"CONSTRAINTS_AS_ALTER", false},
		{"REF_CONSTRAINTS", false},
		{"SPECIFICATION", true},
		{"BODY", true},
		{"CONSTRAINTS", false},
	}
	for _, p := range params {
		q := fmt.Sprintf(
			"BEGIN DBMS_METADATA.SET_TRANSFORM_PARAM(DBMS_METADATA.SESSION_TRANSFORM, '%s', %t); END;",
			p.name, p.value,
		)
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
	}
	return nil
}

// normalizeType mirrors ddlexp's replace(object_type,' ','_').
func normalizeType(objectType string) string {
	return strings.ReplaceAll(objectType, " ", "_")
}

func queryOracleObjects(ctx context.Context, db *sql.DB, owner string) ([]ObjectRef, error) {
	var objects []ObjectRef

	rows, err := db.QueryContext(ctx, `
		SELECT object_type, object_name
		FROM all_objects
		WHERE owner = :1 AND object_name NOT LIKE 'BIN$%'
	`, owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var objType, name string
		if err := rows.Scan(&objType, &name); err != nil {
			return nil, err
		}
		if excludedObjectTypes[objType] {
			continue
		}
		objects = append(objects, ObjectRef{Owner: owner, Type: normalizeType(objType), Name: name})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	crows, err := db.QueryContext(ctx, `
		SELECT DECODE(constraint_type, 'R', 'REF_CONSTRAINT', 'CONSTRAINT'), constraint_name
		FROM all_constraints
		WHERE owner = :1 AND constraint_name NOT LIKE 'BIN$%'
	`, owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = crows.Close() }()
	for crows.Next() {
		var ctype, name string
		if err := crows.Scan(&ctype, &name); err != nil {
			return nil, err
		}
		objects = append(objects, ObjectRef{Owner: owner, Type: ctype, Name: name})
	}
	return objects, crows.Err()
}

// queryOracleDependencies mirrors roam/ddlexp/ddlexp/exp_dep.sql's first
// query, using ALL_* views (owner's own privileges) instead of DBA_*.
func queryOracleDependencies(ctx context.Context, db *sql.DB, owner string) ([]DependencyEdge, error) {
	var edges []DependencyEdge

	rows, err := db.QueryContext(ctx, `
		SELECT d.owner, d.type, d.name, d.referenced_owner, d.referenced_type, d.referenced_name
		FROM all_dependencies d
		WHERE d.referenced_owner = :1 AND d.owner = :1 AND d.referenced_name IS NOT NULL
	`, owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var co, ct, cn, po, pt, pn string
		if err := rows.Scan(&co, &ct, &cn, &po, &pt, &pn); err != nil {
			return nil, err
		}
		edges = append(edges, DependencyEdge{
			Child:  ObjectRef{Owner: co, Type: normalizeType(ct), Name: cn},
			Parent: ObjectRef{Owner: po, Type: normalizeType(pt), Name: pn},
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	irows, err := db.QueryContext(ctx, `
		SELECT i.owner, i.index_name, i.table_owner, i.table_type, i.table_name
		FROM all_indexes i
		WHERE i.owner = :1
	`, owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = irows.Close() }()
	for irows.Next() {
		var io, iname, to, ttype, tname string
		if err := irows.Scan(&io, &iname, &to, &ttype, &tname); err != nil {
			return nil, err
		}
		edges = append(edges, DependencyEdge{
			Child:  ObjectRef{Owner: io, Type: "INDEX", Name: iname},
			Parent: ObjectRef{Owner: to, Type: normalizeType(ttype), Name: tname},
		})
	}
	if err := irows.Err(); err != nil {
		return nil, err
	}

	constrows, err := db.QueryContext(ctx, `
		SELECT
			c.owner,
			DECODE(c.constraint_type, 'R', 'REF_CONSTRAINT', 'CONSTRAINT'),
			c.constraint_name,
			DECODE(c.constraint_type, 'R', c.r_owner, c.owner),
			DECODE(c.constraint_type, 'R', 'CONSTRAINT', 'C', 'TABLE', 'INDEX'),
			DECODE(c.constraint_type, 'R', c.r_constraint_name, 'C', c.table_name, c.index_name)
		FROM all_constraints c
		WHERE c.owner = :1
	`, owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = constrows.Close() }()
	for constrows.Next() {
		var co, ct, cn, po, pt, pn string
		if err := constrows.Scan(&co, &ct, &cn, &po, &pt, &pn); err != nil {
			return nil, err
		}
		edges = append(edges, DependencyEdge{
			Child:  ObjectRef{Owner: co, Type: ct, Name: cn},
			Parent: ObjectRef{Owner: po, Type: normalizeType(pt), Name: pn},
		})
	}
	if err := constrows.Err(); err != nil {
		return nil, err
	}

	fkEdges, err := queryForeignKeyOwnTableEdges(ctx, db, owner)
	if err != nil {
		return nil, err
	}
	return append(edges, fkEdges...), nil
}

// queryForeignKeyOwnTableEdges returns, for every REF_CONSTRAINT (foreign
// key) in owner's schema, an edge to its OWN table - not just the
// referenced constraint queryOracleDependencies' main query already
// captures. Confirmed live 2026-07-11: PART$VIEWS$FK ended up clustered
// with PART$VIEW (the referenced table) instead of PART$VIEWS (its own
// table) because this edge was missing entirely, and build failed with
// ORA-00942 ("PART$VIEWS does not exist") since nothing enforced PART$VIEWS
// being created first.
func queryForeignKeyOwnTableEdges(ctx context.Context, db *sql.DB, owner string) ([]DependencyEdge, error) {
	var edges []DependencyEdge
	rows, err := db.QueryContext(ctx, `
		SELECT c.owner, c.constraint_name, c.owner, c.table_name
		FROM all_constraints c
		WHERE c.owner = :1 AND c.constraint_type = 'R'
	`, owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var co, cn, to, tn string
		if err := rows.Scan(&co, &cn, &to, &tn); err != nil {
			return nil, err
		}
		edges = append(edges, DependencyEdge{
			Child:  ObjectRef{Owner: co, Type: "REF_CONSTRAINT", Name: cn},
			Parent: ObjectRef{Owner: to, Type: "TABLE", Name: tn},
		})
	}
	return edges, rows.Err()
}

func getOracleDDL(ctx context.Context, db *sql.DB, obj ObjectRef) (string, error) {
	metadataType := obj.Type
	switch obj.Type {
	case "JOB":
		metadataType = "PROCOBJ"
	case "QUEUE":
		metadataType = "AQ_QUEUE"
	}
	var ddl string
	row := db.QueryRowContext(ctx, `SELECT DBMS_METADATA.GET_DDL(:1, :2, :3) FROM dual`,
		metadataType, obj.Name, obj.Owner)
	if err := row.Scan(&ddl); err != nil {
		return "", err
	}
	return ddl, nil
}

func writeBaselineFile(outDir string, obj ObjectRef, ddl string) error {
	dir := filepath.Join(outDir, strings.ToLower(obj.Type))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	filePath := filepath.Join(dir, baselineFileName(obj.Name)+".sql")
	return os.WriteFile(filePath, []byte(ddl), 0o644)
}
