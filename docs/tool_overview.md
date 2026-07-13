# sqlfab — Tool Overview

Multi-engine migration and baseline toolkit for SQL databases (currently
Oracle only). Manages a Git-tracked catalog of versioned migration
file pairs, keeps that catalog in sync with Git submodule sources,
validates SQL syntax, and can dump/rebuild/apply schemas against real
database connections.

This document describes what the tool does *today*. For historical
design reasoning and open questions, see [baseline_design.md](baseline_design.md).
For what's done vs. planned, see [development_plan.md](development_plan.md).

## Commands

Run from the project root (where `config.yaml`/`sources.yaml` and the
migration catalog live).

### `add`

Creates a new up/down migration pair in `directories.migrations`, named
`{project}-{version}-{release}-{N}.{up|down}.sql` — project/version/release
come from Git (`version-go`), `N` auto-increments per that prefix.

### `check`

Read-only. Scans the project migration catalog and every Git submodule's
own `migrations/` directory, and reports drift: unregistered submodule
files, missing project-side copies, obsolete includes, MD5 mismatches
between a project copy and its submodule source. Non-zero exit if issues
are found; suggests `collect`.

### `collect`

Reconciles drift found by `check`: copies new submodule migration pairs
into the project catalog, copies missing `@include` targets, removes
obsolete project-side files/includes. Every copied file (up and down) is
rewritten with a `-- request: N` comment inserted before each top-level
SQL statement (`numberRequestsInContent`, see `pkg/migration/request_numbering.go`)
— this is what `apply`'s per-statement tracking keys on. The
`#migration: path;md5` header always hashes the *original submodule
source*, never the numbered copy, so numbering never trips drift
detection.

### `syntax`

Splits every migration file into statements (`pkg/migration/sqlparse.go`)
and checks each one against the target engine's ANTLR grammar
(`pkg/migration/grammar/oracle/`, vendored `antlr/grammars-v4`, generated
via `go:generate`, not committed — 12.7MB). Only `oracle` has a grammar
implemented; other engines are skipped here (see `check` for structural
validation regardless of engine).

### `baseline dump [--connect name] [--platform-version v]`

Connects to one or every source in `sources.yaml`, exports every DDL
object in dependency order (topological sort over `ALL_DEPENDENCIES`,
runs under a normal schema-owner login — no DBA privileges needed) plus
each source's configured `Baseline.Dictionaries` reference tables as
`INSERT` data, and writes a ready-to-run build script to
`directories.baseline/<name>/`. The build script's first file is
`migration_tables.sql` — DDL for `migration_version`/`migration_file`/
`migration_apply` (see below) plus a seed row in `migration_version` for
`--platform-version` (falls back to `./VERSION`).

### `baseline build [--connect name]`

Runs a dumped baseline's `build/_build.sql` against the target source(s).
Refuses per-source if that schema already has any objects registered —
only ever targets a fresh, empty schema.

### `apply`

Applies every pending migration file in `directories.migrations` against
every source it targets (`connect name;` directives inside the file), in
filename order. For each file:

1. **Baseline-version filter** — the file's own version is extracted from
   its filename prefix (strip the known project name, parse the
   remainder as a version). If that version is at or below the *minimum*
   recorded version in `migration_version` for **every** connection the
   file touches, the whole file is skipped — its effect is already baked
   into the baseline. If the file's version can't be determined, or a
   target has no baseline info yet, the filter backs off and the file is
   attempted normally.
2. **Per-statement apply** — each `StatementQuery` is matched to its
   `-- request: N` comment (from `collect`'s numbering). If that
   `request_index` is already recorded `status = 'OK'` for this file on
   this connection, it's skipped. Otherwise it's executed and the outcome
   (`OK` or the error text) is recorded in `migration_apply`, whether it
   succeeded or not. A statement with no request-number comment (a
   hand-authored file never run through `collect`) always executes.

This makes `apply` safe to re-run: already-applied files/statements are
skipped, and a mid-file failure resumes from the failed statement on the
next run instead of redoing everything ahead of it.

## Migration tracking tables

Written by `baseline dump`'s `migration_tables.sql`, one set per schema:

| Table | Purpose |
|---|---|
| `migration_version` | Version(s) this schema's baseline was built at. `apply`'s version filter reads the *minimum* recorded here. |
| `migration_file` | One row per migration file that has had at least one statement recorded against this schema. |
| `migration_apply` | One row per executed statement: `migration_file_id`, `request_index`, `request_text`, `status` (`varchar2(4000)` — not `clob`, Oracle rejects `=` on CLOB). |

## Configuration

`config.yaml` (or `--config`):

| Key | Default | Purpose |
|---|---|---|
| `help.include` | `true` | Append `directories.mini_help` template into new `add`-created pairs. |
| `directories.mini_help` | `migration.template.sql` | Template injected by `add`. |
| `directories.migrations` | `./migrations` | Project migration catalog. |
| `directories.sources` | `./sources.yaml` | Path to sqlfab's own connection config (below). |
| `directories.baseline` | `./baseline` | Where `baseline dump`/`build` read/write. |
| `directories.tnsnames` | `$TNS_ADMIN/tnsnames.ora` | Resolves Oracle connection aliases. |

`sources.yaml` — sqlfab's own connection config (replaces reading
production `db.conf` directly):

```yaml
sources:
  main:
    engine: oracle
    base: SK          # tnsnames.ora alias
    user: svcclr
    pswd: ...
    baseline:
      exclude: ["INDEX:SYS_*"]
      dictionaries: ["REF_STATUS", "REF_TYPE"]
```

`engine` picks the syntax grammar (`syntax`) for statements sent to that
connection via `connect name;`; `base`/`user`/`pswd` open the real
connection (`apply`, `baseline`); `baseline` configures dump behavior for
that source.

## Driver

Oracle connections use `github.com/sijms/go-ora/v2` — a pure-Go
reimplementation of the wire protocol, not `godror`. Hard requirement:
binaries built on Ubuntu 24.04 must run unmodified on CentOS 6 (old
glibc); `godror` needs CGO + Oracle Instant Client, which breaks static
linking across distros. `CGO_ENABLED=0 go build` produces a fully static
binary.

## Migration file format

See [README.md](../README.md) for the full syntax reference (naming
pattern, `#migration:` metadata, `@include` rules, directory layout
conventions) — that part hasn't changed. This document covers what's new
since: per-statement `-- request: N` numbering (written by `collect`,
consumed by `apply`) and the `connect name;` / baseline-version-aware
apply behavior above.
