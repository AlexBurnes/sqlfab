# Baseline / Apply / Version Tracking — Design Notes

Working notes from the 2026-07-06/07 mentoring session, kept so the work
can continue on another machine without re-deriving context. This is a
design-in-progress document, not a finished spec — update it as decisions
change.

## What exists already (stage 1 + stage 2, done)

- **Stage 1** (`pkg/migration/sqlparse.go`): splits a migration file into
  statements and directives. Recognizes `connect name;` (switches active
  connection), `@ path` (include another file), and roam-sql's own
  control commands `whenever`/`print`/`set` (tagged `StatementDirective`,
  never sent to a grammar). Mirrors `roam-sql.pl`'s `prepare()` tokenizer:
  quoted strings (`'...'`, `"..."`, Postgres `$tag$...$tag$`, Oracle
  `q'[...]'`), line/block comments, and PL/SQL blocks (`begin`/`declare`/
  `create [or replace ...] trigger|function|procedure|package`, closed by
  a lone `/`) whose `;` don't split the statement.
- **Stage 2** (`pkg/migration/syntax.go` + `pkg/migration/grammar/oracle/`):
  checks each statement's SQL against the vendored Oracle PL/SQL ANTLR
  grammar (`antlr/grammars-v4`, generated via `go:generate`, **not
  committed** — 12.7MB/366k lines, see `grammar/oracle/generate.go`).
  `CheckSyntax(engine, text)` dispatches by engine; only `"oracle"` is
  implemented.
- Connections resolve through the real Svyazcom config format
  (`pkg/migration/svyazcomconfig.go` parses `db.conf`'s curly-brace
  `sources { name { engine = ...; base = ...; user = ...; pswd = ... } }`
  blocks — not an invented YAML schema).
- `cmd/syntax.go` wires stage 1 + stage 2 into a `syntax` CLI command.

Running `syntax` against the real `roam/mts` repo found 10 confirmed bugs
in production migration files (missing `COLUMN`/`SEQUENCE` keywords,
malformed `drop column index`, stray `()` in an INSERT column list) after
fixing 3 real lexer bugs of our own along the way (CREATE OR REPLACE
EDITIONABLE PACKAGE detection, whenever-directive misparse, `$` inside
Oracle identifiers breaking dollar-quote detection - Oracle's own
`sq$`/`tr$` naming convention).

## Stage 3 — baseline / apply / version tracking (in progress)

### Baseline is a snapshot, not a generic installer

Corrected direction: a **baseline is the DB at a specific version**, not
a generic from-scratch install script. Migrations apply **sequentially**
and cover everything - DDL *and* stateless code (packages/procedures/
triggers) - unlike the reference project `dms_base` (Postgres, see
`gitsrv.svyazcom.ru/dms/dms_base`), which regenerates views/functions
fresh after every migration via a pgmigrate `afterAll` callback. That
split doesn't fit here: this platform's migration files mix DDL and
PL/SQL code together, so everything must flow through the same
sequential chain to know what state a schema is really in.

### Version/state tracking (replaces filesystem symlinks)

Current problem: applied-migration tracking is done via filesystem
symlinks. Rejected in favor of a DB-native scheme, three levels of
granularity:

1. **Main/control schema**: platform version + file-level ledger (file
   name + MD5 checksum + applied/not-applied). Coarse, platform-wide
   view - "has this file run at all, anywhere".
2. **Each individual schema**: version + file + **statement number**
   (maps directly to the index into `ParseStatements`' output for that
   file). Fine-grained, because one migration file can `connect` to
   *multiple* schemas - need to know exactly which statements landed in
   *this* schema, not just "the file ran".
3. If a file has zero statements targeting a given schema (all its
   `connect` directives point elsewhere), that schema trivially records
   the file as applied - nothing to do.

Rationale for the fine-grained layer: on drift (MD5 mismatch, or a
schema's version doesn't match after a restore-from-backup), the system
can report **exactly which statements from which file** still need to be
(re-)applied to a specific schema, instead of either blindly re-running
whole files or refusing outright. A hard checksum mismatch (file content
changed unexpectedly) still means "fix by hand, no auto-apply".

Not yet decided/built: the actual table schema for this ledger, and
whether the "main schema" also *dictates* the platform version (current
lean: yes) or purely aggregates per-schema state for reporting.

### CLI surface still to design/build

- `apply` - runs baseline then pending migrations against a real
  connection. Needs `--dry-run` (list pending files + verify connections
  reachable, no execution) and a way to target test vs. prod connections
  explicitly (not yet decided how - separate config profile? explicit
  flag?).
- `confirm` / `repair --force <file>` - Flyway-style: mark a migration as
  applied in the ledger without actually running it (for migrations
  applied out-of-band, or accepting an intentional re-run after drift).

### Mechanics already built (untested against a real DB - see below)

- **`pkg/migration/apply.go`** - `ApplyContent`/`ApplyFile`: recursively
  resolves `@include` like real `roam-sql` (not just validates it, like
  stage 1's own include-checking in `check.go` does), switches the active
  connection across multiple already-open DB handles on `connect name;`,
  executes each `StatementQuery` via `ExecContext`. `StatementDirective`
  is a no-op (roam-sql control commands have no SQL equivalent). Tested
  against a fake in-memory executor (`apply_test.go`, 7 cases) - no real
  DB available in the dev sandbox this was written in.
- **`pkg/migration/oracle_conn.go`** - `ConnectOracle(source, tnsPath)`
  opens a real connection via `github.com/sijms/go-ora/v2`.
- **`pkg/migration/tnsnames.go`** - parses `tnsnames.ora` (`ParseTNSNames`/
  `ResolveTNSAlias`) since go-ora needs a real `host:port:service_name`
  and does not read `tnsnames.ora` itself; `db.conf`'s `base` field is
  (usually) a tnsnames alias name, resolved through this.
  **Known gap**: found a `tnsnames.ora` variant
  (`roam-web/docker/tnsnames.ora`) where `base`'s value (`testdb`) matches
  the entry's `SERVICE_NAME`, not its alias name (`SK`). `ResolveTNSAlias`
  currently only matches by alias name - needs a fallback lookup by
  service name too. **Not fixed yet.**
- **`pkg/migration/toposort.go`** - `TopoSortObjects`: orders DB objects
  so dependencies come before dependents. Ported from
  `~/projects/svyazcom/roam/ddlexp/ddlexp/prep_dep.pl`'s DFS-over-
  `dba_dependencies` algorithm. Cycles don't error - the object that
  closes the loop is force-appended with a warning (matches the Perl
  original's own behaviour). Self-edges (PACKAGE vs PACKAGE_BODY sharing
  a name) are ignored. Fully unit-tested without a DB (`toposort_test.go`,
  6 cases).
- **`pkg/migration/baseline_dump.go`** - `DumpBaselineOracle(db, owner,
  outDir)`: the actual dump. Queries `ALL_OBJECTS`/`ALL_DEPENDENCIES`/
  `ALL_INDEXES`/`ALL_CONSTRAINTS` (**not** the `DBA_*` views the original
  `ddlexp` tool used - runs under a normal schema-owner login, no sysdba
  needed, per explicit direction: the old tool "was written before we
  understood you could do this without DBA"). Orders objects via
  `TopoSortObjects`, pulls DDL via `DBMS_METADATA.GET_DDL` with the same
  transform params `ddlexp` set (`PRETTY`/`SQLTERMINATOR` on,
  `SEGMENT_ATTRIBUTES`/`STORAGE` off, `TABLESPACE` on), writes
  `outDir/<TYPE>/<name>.sql`.

### Driver choice: go-ora, not godror

Hard requirement: binaries are built on Ubuntu 24.04 but must run
**unmodified on CentOS 6** (very old glibc) without carrying an install
step for the target machine. `godror` needs CGO + Oracle Instant Client -
breaks static linking across distros. `github.com/sijms/go-ora/v2` is
pure Go (reimplements the Oracle wire protocol itself, no Instant Client,
no CGO). Confirmed: `CGO_ENABLED=0 go build` produces a binary `ldd`
reports as "not a dynamic executable" - fully static, portable as
required.

### Domain landmine: "versioned tables" (MTS platform)

Found in `~/projects/svyazcom/roam/docs/ClearingManager_db_mts_1_0_190923.pdf`
(149-page DB design doc - searched via `pdftotext` + grep for
"шаблон"/"temporal"):

- `TABLE$CREATE` (TABLE_TYPE, SEGMENT_NAME, SEGMENT_TYPE, SEGMENT_ORDER,
  `SEGMENT_SCRIPT` [CLOB, a creation-script *template*], SEGMENT_VERSION,
  SEGMENT_DELETE) - per-table-type templated scripts for creating related
  objects, in a defined order.
- `TABLE$FIELD` (TABLE_TYPE, FIELD_NAME, FIELD_TYPE, FIELD_POSITION,
  FIELD_VERSION, FIELD_CONSTRAINT, FIELD_COMMENT, FIELD_LENGTH) - fields
  added to a "versioned table" over time, keyed by TABLE_TYPE +
  FIELD_VERSION.
- Separately (related infra, not the same mechanism): `PART$PATTERN`
  (PATTERN_NAME, PATTERN_TEXT) - trigger *templates* used by
  `PKG_PARTITION` (see `~/projects/svyazcom/roam/ddlexp/devel/
  PKG_PARTITION.pkg`/`.pkb`) when creating new partitions.

Implication: some tables' real column sets are likely assembled at
runtime from a `TABLE$CREATE` template plus accumulated `TABLE$FIELD`
rows via some package (not yet located/read - not `PKG_PARTITION`),
rather than existing as one static `CREATE TABLE` anywhere.
`DBMS_METADATA.GET_DDL` will still report a table's actual current
columns correctly regardless (Oracle's catalog is always physically
accurate), so baseline dump itself isn't at risk. The open question is
whether migration files are expected to interact with this system
directly (insert a `TABLE$FIELD` row + call a package to "apply" a new
field, instead of a plain `ALTER TABLE ... ADD`) - if so, stage 1's
plain-SQL lexer has no special awareness of that pattern yet.

## Next steps (in order)

1. Fix `ResolveTNSAlias` to fall back to matching by `SERVICE_NAME` when
   no alias-name match is found (see the `roam-web/docker/tnsnames.ora`
   gap above).
2. On a machine with real network access to the Oracle DB (this was
   blocked from home - `172.18.1.85:1521` timed out and `clr-db` didn't
   resolve, even over VPN): get working connection details, then actually
   run `DumpBaselineOracle` against a real schema (`svcclr`) and fix
   whatever surfaces (untested against a live DB so far).
3. Find and read the package that interprets `TABLE$CREATE`/
   `TABLE$FIELD` (not `PKG_PARTITION`) to determine whether migrations
   need special handling for "versioned tables".
4. Design the actual ledger table schema (main-schema file ledger +
   per-schema statement ledger) once the above is settled.
5. Build `apply` (with `--dry-run`) and `confirm`/`repair --force`.
