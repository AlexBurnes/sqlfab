package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendToFrom(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T) (string, string, string)
		wantExists bool
		wantHeader string
		wantErr    bool
	}{
		{
			name: "normal",
			setup: func(t *testing.T) (string, string, string) {
				tmpDir, err := os.MkdirTemp("", "test_parse_includes_*")
				if err != nil {
					t.Fatalf("Failed to create dir: %v", err)
				}
				t.Cleanup(func() {
					if err := os.RemoveAll(tmpDir); err != nil {
						t.Fatalf("failed to remove temp dir: %v", err)
					}
				})
				dstFileName := "newfile.txt"
				srcFileName := "source.txt"
				srcFileText := ""
				srcFileHeader := "23"

				dstFilePath := filepath.Join(tmpDir, dstFileName)
				srcFilePath := filepath.Join(tmpDir, srcFileName)
				if err := os.WriteFile(dstFilePath, []byte(""), 0644); err != nil {
					t.Fatalf("failed to create dstFile: %v", err)
				}
				if err := os.WriteFile(srcFilePath, []byte(srcFileText), 0644); err != nil {
					t.Fatalf("failed to create srcFile: %v", err)
				}

				return dstFilePath, srcFilePath, srcFileHeader
			},
			wantExists: true,
			wantHeader: "23",
			wantErr:    false,
		},
		{
			name: "nonexistent dstFile",
			setup: func(t *testing.T) (string, string, string) {
				tmpDir, err := os.MkdirTemp("", "test_parse_includes_*")
				if err != nil {
					t.Fatalf("failed to create dir: %v", err)
				}
				t.Cleanup(func() {
					if err := os.RemoveAll(tmpDir); err != nil {
						t.Fatalf("failed to remove temp dir: %v", err)
					}
				})
				dstFileName := "newfile.txt"
				srcFileName := "source.txt"
				srcFileText := ""
				srcFileHeader := "23"

				dstFilePath := filepath.Join(tmpDir, dstFileName)
				srcFilePath := filepath.Join(tmpDir, srcFileName)
				if err := os.WriteFile(srcFilePath, []byte(srcFileText), 0644); err != nil {
					t.Fatalf("failed to create srcFile: %v", err)
				}

				return dstFilePath, srcFilePath, srcFileHeader
			},
			wantExists: false,
			wantHeader: "",
			wantErr:    true,
		},
		{
			name: "nonexistent srcFile",
			setup: func(t *testing.T) (string, string, string) {
				tmpDir, err := os.MkdirTemp("", "test_parse_includes_*")
				if err != nil {
					t.Fatalf("Failed to create dir: %v", err)
				}
				t.Cleanup(func() {
					if err := os.RemoveAll(tmpDir); err != nil {
						t.Fatalf("failed to remove temp dir: %v", err)
					}
				})
				dstFileName := "newfile.txt"
				srcFileName := "source.txt"
				srcFileHeader := "23"

				dstFilePath := filepath.Join(tmpDir, dstFileName)
				srcFilePath := filepath.Join(tmpDir, srcFileName)
				if err := os.WriteFile(dstFilePath, []byte{}, 0644); err != nil {
					t.Fatalf("failed to create dstFile: %v", err)
				}

				return dstFilePath, srcFilePath, srcFileHeader
			},
			wantExists: true,
			wantHeader: "",
			wantErr:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dstFile, srcFile, header := tt.setup(t)

			err := appendToFrom(dstFile, srcFile, header)
			if (err != nil) != tt.wantErr {
				t.Errorf("appendToFrom() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			fileHeader, err := os.ReadFile(dstFile)
			if err != nil {
				if !os.IsNotExist(err) {
					t.Errorf("error reading file: %v", err)
				}
			}
			var existsFlag bool
			existsFlag, err = findFileViaDir(dstFile)
			if err != nil {
				t.Errorf("error FindFileViaDir: %v", err)
				return
			}

			if existsFlag != tt.wantExists {
				t.Errorf("appendToFrom() found = %v, want %v", existsFlag, tt.wantExists)
			}
			if string(fileHeader) != tt.wantHeader {
				t.Errorf("appendToFrom() found = %v, want %v", string(fileHeader), tt.wantHeader)
			}
		})
	}
}

func TestMissedFiles(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(t *testing.T) string
		wantCollectedCnt int
		wantProjectErr   bool
		wantErr          bool
	}{
		{
			name: "nothing to collect",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_missed_files_*", true)
				populateCompleteMigrationGrid(t, repo, 5, 4)
				return "migrations"
			},
			wantCollectedCnt: 0,
			wantProjectErr:   false,
			wantErr:          false,
		},
		{
			name: "2 missing files",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_missed_files_*", true)
				populateMissedFilesMigrationGrid(t, repo)
				return "migrations"
			},
			wantCollectedCnt: 2,
			wantProjectErr:   true,
			wantErr:          false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			savedMigrationDir := MigrationDir
			t.Cleanup(func() { MigrationDir = savedMigrationDir })
			migrationRelDir := tt.setup(t)
			MigrationDir = migrationRelDir
			fsys := os.DirFS(".")
			rslts, err := migrationList(fsys, migrationRelDir)
			if err != nil {
				t.Errorf("migrationList failed: %v", err)
				return
			}
			collected, err := missedFiles(rslts.MissedFiles, mockVersionGetter{})
			if (err != nil) != tt.wantErr {
				t.Errorf("missedFiles() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if (len(rslts.MissedFiles) != 0) != tt.wantProjectErr {
				t.Errorf("missedFiles() found = %v, want %v", (len(rslts.MissedFiles) != 0), tt.wantProjectErr)
			}
			if collected != tt.wantCollectedCnt {
				t.Errorf("missedFiles() found = %v, want %v", collected, tt.wantCollectedCnt)
			}
		})
	}
}

type mockVersionGetter struct{}

func (r mockVersionGetter) GetProjectFromGit(dir string) (string, error) {
	return "test-project", nil
}

func (r mockVersionGetter) GetVersion(dir string) (string, error) {
	return "0.1.0", nil
}

func (r mockVersionGetter) GetRelease() string {
	return "1"
}

func (r mockVersionGetter) GetFull(dir string) (string, error) {
	return "test-project-0.1.0-1", nil
}

func TestDeletedFiles(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(t *testing.T) string
		wantCollectedCnt int
		wantProjectErr   bool
		wantErr          bool
	}{
		{
			name: "nothing to collect",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_deleted_files_*", false)
				populateCompleteMigrationGrid(t, repo, 5, 4)
				return "migrations"
			},
			wantCollectedCnt: 0,
			wantProjectErr:   false,
			wantErr:          false,
		},
		{
			name: "2 missing files",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_deleted_files_*", false)
				populateDeletedFilesMigrationGrid(t, repo)
				return "migrations"
			},
			wantCollectedCnt: 2,
			wantProjectErr:   true,
			wantErr:          false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			savedMigrationDir := MigrationDir
			t.Cleanup(func() { MigrationDir = savedMigrationDir })
			migrationRelDir := tt.setup(t)
			MigrationDir = migrationRelDir
			fsys := os.DirFS(".")
			rslts, err := migrationList(fsys, migrationRelDir)
			if err != nil {
				t.Errorf("migrationList failed: %v", err)
				return
			}
			collected, err := deletedFiles(rslts.DeletedFiles)
			if (err != nil) != tt.wantErr {
				t.Errorf("deletedFiles() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if (len(rslts.DeletedFiles) != 0) != tt.wantProjectErr {
				t.Errorf("deletedFiles() found = %v, want %v", (len(rslts.DeletedFiles) != 0), tt.wantProjectErr)
			}
			if collected != tt.wantCollectedCnt {
				t.Errorf("deletedFiles() found = %v, want %v", collected, tt.wantCollectedCnt)
			}
		})
	}
}

func TestMissedPairs(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(t *testing.T) string
		wantCollectedCnt int
		wantProjectErr   bool
		wantErr          bool
	}{
		{
			name: "nothing to collect",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_missed_pairs_*", true)
				populateCompleteMigrationGrid(t, repo, 5, 4)
				return "migrations"
			},
			wantCollectedCnt: 0,
			wantProjectErr:   false,
			wantErr:          false,
		},
		{
			name: "2 missing files",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_missed_pairs_*", true)
				populateMissedPairsMigrationGrid(t, repo)
				return "migrations"
			},
			wantCollectedCnt: 2,
			wantProjectErr:   true,
			wantErr:          false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			savedMigrationDir := MigrationDir
			t.Cleanup(func() { MigrationDir = savedMigrationDir })
			migrationRelDir := tt.setup(t)
			MigrationDir = migrationRelDir
			fsys := os.DirFS(".")
			rslts, err := migrationList(fsys, migrationRelDir)
			if err != nil {
				t.Errorf("migrationList failed: %v", err)
				return
			}
			collected, err := missedPairs(rslts.MissedPairs, rslts.ModuleMigrations, rslts.ProjectMigrations)
			if (err != nil) != tt.wantErr {
				t.Errorf("missedPairs() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if (len(rslts.MissedPairs) != 0) != tt.wantProjectErr {
				t.Errorf("missedPairs() found = %v, want %v", (len(rslts.MissedPairs) != 0), tt.wantProjectErr)
			}
			if collected != tt.wantCollectedCnt {
				t.Errorf("missedPairs() found = %v, want %v", collected, tt.wantCollectedCnt)
			}
		})
	}
}

func TestDeletedIncludes(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(t *testing.T) string
		wantCollectedCnt int
		wantProjectErr   bool
		wantErr          bool
	}{
		{
			name: "nothing to collect",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_deleted_includes_*", true)
				populateCompleteIncludeGrid(t, repo, 5, 4, includeContentNamed)
				return "migrations"
			},
			wantCollectedCnt: 0,
			wantProjectErr:   false,
			wantErr:          false,
		},
		{
			name: "1 missing include in module",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_deleted_includes_*", true)
				populateDeletedIncludesGrid(t, repo)
				return "migrations"
			},
			wantCollectedCnt: 1,
			wantProjectErr:   true,
			wantErr:          false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			savedMigrationDir := MigrationDir
			t.Cleanup(func() { MigrationDir = savedMigrationDir })
			migrationRelDir := tt.setup(t)
			MigrationDir = migrationRelDir
			fsys := os.DirFS(".")
			rslts, err := migrationList(fsys, migrationRelDir)
			if err != nil {
				t.Errorf("migrationList failed: %v", err)
				return
			}
			collected, err := deletedIncludes(rslts.DeletedIncludes, rslts.ProjectIncludes, rslts.ModuleIncludes)
			if (err != nil) != tt.wantErr {
				t.Errorf("deletedIncludes() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if (len(rslts.DeletedIncludes) != 0) != tt.wantProjectErr {
				t.Errorf("deletedIncludes() found = %v, want %v", (len(rslts.DeletedIncludes) != 0), tt.wantProjectErr)
			}
			if collected != tt.wantCollectedCnt {
				t.Errorf("deletedIncludes() collected = %v, want %v", collected, tt.wantCollectedCnt)
			}
		})
	}
}

func TestMissedIncludes(t *testing.T) {
	tests := []struct {
		name             string
		setup            func(t *testing.T) string
		wantCollectedCnt int
		wantProjectErr   bool
		wantErr          bool
	}{
		{
			name: "nothing to collect",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_missed_includes_*", true)
				populateCompleteIncludeGrid(t, repo, 5, 4, includeContentNamed)
				return "migrations"
			},
			wantCollectedCnt: 0,
			wantProjectErr:   false,
			wantErr:          false,
		},
		{
			name: "1 changed 1 missing include in project",
			setup: func(t *testing.T) string {
				repo := setupCollectTestRepo(t, "test_missed_includes_*", true)
				populateMissedIncludesGrid(t, repo)
				return "migrations"
			},
			wantCollectedCnt: 2,
			wantProjectErr:   true,
			wantErr:          false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			savedMigrationDir := MigrationDir
			t.Cleanup(func() { MigrationDir = savedMigrationDir })
			migrationRelDir := tt.setup(t)
			MigrationDir = migrationRelDir
			fsys := os.DirFS(".")
			rslts, err := migrationList(fsys, migrationRelDir)
			if err != nil {
				t.Errorf("migrationList failed: %v", err)
				return
			}
			collected, err := missedIncludes(rslts.MissedIncludes)
			if (err != nil) != tt.wantErr {
				t.Errorf("missedIncludes() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if (len(rslts.MissedIncludes) != 0) != tt.wantProjectErr {
				t.Errorf("missedIncludes() found = %v, want %v", (len(rslts.MissedIncludes) != 0), tt.wantProjectErr)
			}
			if collected != tt.wantCollectedCnt {
				t.Log(rslts.MissedIncludes)
				t.Errorf("missedIncludes() collected = %v, want %v", collected, tt.wantCollectedCnt)
			}
		})
	}
}

func TestAppendToFromNumbered_WritesHeaderThenNumberedContent(t *testing.T) {
	tmpDir := t.TempDir()
	dstPath := filepath.Join(tmpDir, "new.sql")
	srcPath := filepath.Join(tmpDir, "src.sql")

	if err := os.WriteFile(dstPath, []byte(""), 0644); err != nil {
		t.Fatalf("create dst: %v", err)
	}
	if err := os.WriteFile(srcPath, []byte("select 1;\nselect 2;\n"), 0644); err != nil {
		t.Fatalf("create src: %v", err)
	}

	if err := appendToFromNumbered(dstPath, srcPath, "#migration: header\n"); err != nil {
		t.Fatalf("appendToFromNumbered: %v", err)
	}

	got, err := os.ReadFile(dstPath)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	content := string(got)

	if !strings.HasPrefix(content, "#migration: header\n") {
		t.Errorf("expected header to be written first, got:\n%s", content)
	}
	if !strings.Contains(content, "-- request: 1") || !strings.Contains(content, "-- request: 2") {
		t.Errorf("expected numbered requests, got:\n%s", content)
	}
}
