# Session Log

Chronological record of sqlfab work sessions (Claude Code). Timestamps
are local time (UTC+8, matching `git log`'s own commit timestamps).
Append new entries at the bottom; don't rewrite past entries beyond
fixing errors.

## 2026-07-13

**22:58** — commit `48aa388` — Per-statement request numbering: `collect`
now inserts a `-- request: N` comment before every top-level statement in
collected migration files (`request_numbering.go`), and `apply` reads it
back to record `migration_apply.request_index` precisely instead of a
placeholder 0 — a statement already recorded `OK` for a file/connection
is skipped, so a re-run resumes from a mid-file failure instead of
redoing everything. Verified live against the disposable `oracle-test`
Oracle container: idempotent re-run (no duplicate work) and a genuine
resume-after-failure scenario (request 2 fails, file fixed, re-run skips
request 1, retries request 2, then runs request 3). Also fixed a
self-inflicted commit-message corruption (a heredoc collided with the
literal word "EOF" in the message text) via `git commit --amend -F`,
with Alex's explicit permission.

## 2026-07-14

**06:19** — commit `519296c` — Baseline-version filter
(`apply_version_filter.go`): before attempting a migration file, `apply`
now skips it entirely if its own version (extracted from its filename
prefix by stripping the known project name) is at or below the minimum
version recorded in `migration_version` for every connection the file
targets. Verified live: below-baseline and equal-to-baseline versions
get skipped, above-baseline still applies.

**06:25** — commit `e4124d3` — Added `docs/tool_overview.md` (what
sqlfab does today: every command, the tracking tables, config, driver
choice) and `docs/development_plan.md` (done/in-progress/planned status
per stage, plus open MRs and the unreconciled github state). Renamed
`docs/BASELINE_DESIGN.md` → `docs/baseline_design.md` per a new
doc-naming rule agreed with Alex: lowercase filenames, except
`README.md`/`CLAUDE.md`/`CHANGELOG.md`.

**~06:30–06:52** — Reviewed roam-support's `roam-sql.pl` (the Perl
migration/query runner sqlfab's own design has been informed by
throughout). Alex updated his local roam-support checkout mid-review:
`version/0.7.9` → `0.7.14` (master), and `roam-sql.pl` had grown from
1153 to 2774 lines in that update, adding `-o|--output-format
csv|table|html|json|all` and an experimental `-w|--write DIR` mode that
renders a self-contained static report (`index.html` + `queryN.json` +
`statistic.json`, per-query tabs with client-side sort/filter/
pagination, Bootstrap from a CDN). Agreed direction: port this as a
**separate** utility (proposed name `sqlexec`), not folded into `apply`
— but reusing sqlfab's existing statement splitter
(`pkg/migration/sqlparse.go`) rather than re-parsing from scratch; the
new part is only the executor+formatter (run each statement, collect
rows/timing, emit csv/table/html/json/static-report).

**06:52** — commit `4c6769c` — Recorded the `sqlexec` port as a planned
item in `docs/development_plan.md`.

**06:54** — commit `7bec1f7` — Named it `sqlexec` in the plan entry
(follow-up to the previous commit).
