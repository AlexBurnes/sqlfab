# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
go build -o migration-go .          # build
go test ./...                       # all tests
go test ./pkg/migration/... -run TestFoo  # single test
golangci-lint run                   # lint (errcheck, govet, staticcheck, revive, gocyclo, gocritic, exhaustive)
goreleaser build --snapshot --clean # local release build → dist/
```

Run the binary from a directory containing `config.yaml` (or pass `--config`):

```bash
./migration-go check
./migration-go add
./migration-go collect
```

## Architecture

Entry point is `main.go` → `cmd.Execute()`. All Cobra subcommands live in `cmd/`; they are thin wrappers that call into `pkg/migration`.

**`pkg/migration/`** — all business logic:

| File | Purpose |
|------|---------|
| `config.go` | Viper init; exposes package-level globals `MigrationDir`, `MiniHelpDir`, `IncludeHelp` |
| `git.go` | `versionGetter` interface + `realVersionGetter` wrapping `version-go`; `getModuleDir` parses `.gitmodules` |
| `add.go` | `Add()` — creates up/down migration pair named `{project}-{version}-{release}-{N+1}` |
| `check.go` | `Check()` → `migrationList()` — reads project dir + submodule dirs, diffs them, returns `listResults` |
| `collect.go` | `Collect()` — applies fixes from `migrationList` results: copies missing pairs/includes, deletes obsolete ones |
| `file.go` | Low-level helpers: `fileMD5`, `concatMD5`, `stripDir`, `findFileViaDir` |
| `log.go` | `ld`/`lw`/`le` debug/warning/error log helpers; `colorize` respects `NoColor` global |

### Key data structures

- **`migrationInfo`** — prefix, ext, dir, up/down filenames for one migration pair
- **`meta`** — wraps `migrationInfo` + MD5; `meta.isOriginal()` is true when MD5 is empty (no `#migration:` header)
- **`listResults`** — full diff output from `migrationList`: missed files, missed pairs, missed includes, deleted files/includes, project/module maps
- **`parseContext`** — used by `parseIncludes` for recursive `@include` resolution and loop detection

### Core flow in `check`/`collect`

`migrationList` runs several phases with `errgroup` parallel goroutines:
1. Build `projectEntriesMap` (top-level migration dir) and `moduleEntriesMap` (each submodule's `migrations/`) concurrently
2. Build `MetaMap` (reads `#migration:` headers) and `ModuleMap` (MD5-keyed) concurrently
3. Fill `ProjectMigrations`, `ModuleMigrations`, `DeletedFiles` concurrently
4. Check pairs (up/down completeness) in project and module dirs concurrently
5. Parse `@include` chains for project, module, and meta contexts concurrently
6. Cross-reference to find `MissedFiles`, `MissedIncludes`, `DeletedIncludes`

### Migration file metadata

Project-side files that are collected copies of submodule originals contain:
```
#migration: <submodule/relative/path>.up.sql;<md5_up><md5_down>
```
MD5 is computed as `hex(md5(up_content)) + hex(md5(down_content))` (concatenated strings, not a joint hash).

### `versionGetter` interface

`git.go` defines `versionGetter` so tests can inject a fake; `realVersionGetter` wraps `github.com/AlexBurnes/version-go`. Always pass the interface, not the concrete type, to functions that need Git version info.

## Configuration

Loaded by Viper in priority order: `--config` flag → `./config.yaml` → `$HOME/config.yaml`. Environment variables override YAML (AutomaticEnv). Defaults: `help.include=true`, `directories.mini_help=migration.template.sql`, `directories.migrations=./migrations`.

The repo's own `config.yaml` points migrations at `./test/migrations` for development/testing.

## Release

Tagged pushes (`v*`) trigger `.github/workflows/release.yaml` → GoReleaser. Version string is injected via ldflags into `cmd.version`. Scoop bucket is updated automatically on release.
