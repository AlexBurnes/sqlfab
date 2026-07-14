# Development Plan

Status tracker for sqlfab. For what the tool currently does, see
[tool_overview.md](tool_overview.md). For historical design reasoning
behind stage 3, see [baseline_design.md](baseline_design.md) (kept as-is,
not updated in lockstep with this file — treat it as "why", this file as
"what's done"). For a dated timeline of individual work sessions, see
[session_log.md](session_log.md).

Legend: ✅ done · 🔄 in progress · ⬜ planned/open

## Stage 1 — statement splitting

✅ `pkg/migration/sqlparse.go` — splits a migration file into statements/
directives (`connect`, `@include`, roam-sql `whenever`/`print`/`set`),
mirroring `roam-sql.pl`'s tokenizer (quoted strings, PL/SQL blocks closed
by `;` or a lone `/`).

✅ `Statement.Terminator` — tracks whether a statement was closed by `;`,
`/`, or reached EOF with neither, so a statement's exact original text can
be reconstructed (needed for inserting the request-numbering comment
without corrupting syntax). Round-trip tested.

## Stage 2 — syntax checking

✅ `pkg/migration/syntax.go` + vendored Oracle ANTLR grammar
(`grammar/oracle/`). `sqlfab syntax` command wired up. Only `oracle`
implemented.

## Stage 3 — baseline / apply / version tracking

✅ Baseline dump (`baseline_dump.go`) — DDL export via topological sort +
`DBMS_METADATA.GET_DDL`, runs without DBA privileges, includes the
FK-constraint-to-own-table dependency edge fix (was missing, found via
`PART$VIEWS`).

✅ Reference-table data export (`data_export.go`) — `Baseline.Dictionaries`
tables exported as `INSERT` statements with preserved IDs.

✅ Baseline build (`baseline_apply.go`) — runs a dump's build script
against a fresh schema, refuses if the schema already has objects.

✅ Migration tracking schema (`migration_tables.go`) — `migration_version`/
`migration_file`/`migration_apply`, written as the first file in every
baseline's build script, seeded with `--platform-version` (or `./VERSION`).

✅ `sqlfab apply` command (`cmd/apply.go` + `apply_command.go`) — opens
every `sources.yaml` connection, applies pending files in order.

✅ Per-statement request numbering — `collect` inserts `-- request: N`
before each statement in collected files (`request_numbering.go`);
`apply` reads it back to record `migration_apply.request_index` precisely
instead of a placeholder. Verified live: idempotent re-run, and a genuine
resume-after-failure scenario (request 2 fails, file fixed, re-run skips
request 1, retries request 2, then request 3) — the failed attempt stays
in `migration_apply` as history alongside the successful retry.

✅ Baseline-version filter — `apply_version_filter.go`. A file is skipped
entirely if its own version is at or below the minimum recorded version
in `migration_version` for every connection it targets. Verified live
(below/equal/above baseline cases against the disposable Oracle
container).

⬜ `ResolveTNSAlias` service-name fallback — known gap, not fixed. A
`tnsnames.ora` variant exists (`roam-web/docker/tnsnames.ora`) where
`sources.yaml`'s `base` matches a `SERVICE_NAME`, not the alias name;
`ResolveTNSAlias` only matches by alias today.

⬜ `apply --dry-run` — list pending files + verify connections reachable,
no execution. Not built.

⬜ `confirm` / `repair --force <file>` — Flyway-style: mark a migration
applied in the ledger without running it (out-of-band applies, or an
intentional re-run after drift). Not built.

⬜ "Versioned tables" (`TABLE$CREATE`/`TABLE$FIELD`, MTS platform) — open
question whether migrations need special handling for this
runtime-assembled-columns pattern, or whether `DBMS_METADATA.GET_DDL`
(baseline dump) already covers it transparently (current belief: dump is
fine either way, only *migrations that add new fields via this system*
might need lexer awareness — not yet investigated further).

## Next

⬜ **buildfab integration-test stage** — a stage/action in sqlfab's own
`.project.yml` that spins up a disposable Oracle container, points
`sources.yaml` at it, and runs `baseline dump` → `baseline build` →
`apply` as a repeatable test. Deliberately plain shell commands in a
buildfab action, not new Go orchestration code in sqlfab itself — the
manual version of this loop (the `oracle-test` container used throughout
this work) has already validated the mechanics live.

⬜ **Go port of `roam-sql`'s query runner/report generator, proposed name
`sqlexec`** — `roam-sql.pl`
(roam-support, now at v0.7.14) grew a `-o|--output-format csv|table|html|json|all`
and an experimental `-w|--write DIR` mode: runs statements, captures each
result set + timing, and renders either to stdout or to a self-contained
static report (`index.html` + `queryN.json` + `statistic.json`, per-query
tabs with client-side sort/filter/pagination, Bootstrap from a CDN).
Direction agreed with Alex 2026-07-13: a **separate** utility/subcommand,
not folded into `apply` (apply only executes DDL and never captures
results today) — but it reuses sqlfab's existing statement splitter
(`pkg/migration/sqlparse.go` already handles `connect`/`@include`/
`whenever`/`print`/`set` and `;`/`/` terminators) rather than re-parsing
from scratch. The new part is only the executor+formatter: run each
statement, collect rows/timing, emit csv/table/html/json (and the
`--write` static-report mode). Not started; no decision yet on whether
it lives in this repo (new `cmd/`) or a separate module.

## Housekeeping

🔄 MR #1 `fix/subcommand-help-text` — open, unmerged.
🔄 MR #2 `feat/baseline-command` — open, unmerged, contains all of stage 3
above.

⬜ GitHub (`origin`, `AlexBurnes/sqlfab`) has its own stray auto-generated
"Initial commit" (LICENSE-only stub) unreconciled with gitlab's `master`.
No merge/reconciliation decision made yet — do not push to `origin`
without explicit go-ahead.
