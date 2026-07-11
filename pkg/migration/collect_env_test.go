package migration

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const (
	collectTestBaseProject = "test-project-0.1.0"
	collectTestBaseModule  = "test-module-0.1.0"
	collectTestBaseInclude = "test-include"
)

// collectTestRepo holds migration paths in a temp git repo (cwd is already the repo root).
type collectTestRepo struct {
	ProjectMigrationsDir string
	ProjectIncludes      string
	ModuleMigrationsDir  string
	ModuleIncludes       string
}

func setupCollectTestRepo(t *testing.T, tempPrefix string, withIncludes bool) *collectTestRepo {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", tempPrefix)
	if err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(tmpDir); err != nil {
			t.Fatalf("failed to remove temp dir: %v", err)
		}
	})
	testChdirRepo(t, tmpDir)

	repo := &collectTestRepo{
		ProjectMigrationsDir: filepath.Join(tmpDir, "migrations"),
		ModuleMigrationsDir:  filepath.Join(tmpDir, "module", "migrations"),
	}
	if withIncludes {
		repo.ProjectIncludes = filepath.Join(repo.ProjectMigrationsDir, "includes")
		repo.ModuleIncludes = filepath.Join(repo.ModuleMigrationsDir, "includes")
	}

	gitmodules := filepath.Join(tmpDir, ".gitmodules")
	if err := os.WriteFile(gitmodules, []byte("[submodule \"module\"]\n\tpath = module\n\turl = ./module"), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}

	if withIncludes {
		if err := os.MkdirAll(repo.ProjectIncludes, 0755); err != nil {
			t.Fatalf("error creating directory: %v", err)
		}
		if err := os.MkdirAll(repo.ModuleIncludes, 0755); err != nil {
			t.Fatalf("error creating directory: %v", err)
		}
	} else {
		if err := os.MkdirAll(repo.ProjectMigrationsDir, 0755); err != nil {
			t.Fatalf("error creating directory: %v", err)
		}
		if err := os.MkdirAll(repo.ModuleMigrationsDir, 0755); err != nil {
			t.Fatalf("error creating directory: %v", err)
		}
	}
	return repo
}

type migrationPair struct {
	projectNameUp, projectNameDown string
	moduleNameUp, moduleNameDown   string
	projectFileUp, projectFileDown string
	moduleFileUp, moduleFileDown   string
}

func newMigrationPair(repo *collectTestRepo, i, j int) migrationPair {
	projectNameUp := fmt.Sprintf("%s-%v-%v.up.sql", collectTestBaseProject, i, j)
	projectNameDown := fmt.Sprintf("%s-%v-%v.down.sql", collectTestBaseProject, i, j)
	moduleNameUp := fmt.Sprintf("%s-%v-%v.up.sql", collectTestBaseModule, i, j)
	moduleNameDown := fmt.Sprintf("%s-%v-%v.down.sql", collectTestBaseModule, i, j)
	return migrationPair{
		projectNameUp:   projectNameUp,
		projectNameDown: projectNameDown,
		moduleNameUp:    moduleNameUp,
		moduleNameDown:  moduleNameDown,
		projectFileUp:   filepath.Join(repo.ProjectMigrationsDir, projectNameUp),
		projectFileDown: filepath.Join(repo.ProjectMigrationsDir, projectNameDown),
		moduleFileUp:    filepath.Join(repo.ModuleMigrationsDir, moduleNameUp),
		moduleFileDown:  filepath.Join(repo.ModuleMigrationsDir, moduleNameDown),
	}
}

func collectIncludeName(i, j int) string {
	return fmt.Sprintf("%s-%v.%v.sql", collectTestBaseInclude, i, j)
}

func writeModuleMigrationPair(t *testing.T, p migrationPair) {
	t.Helper()
	if err := os.WriteFile(p.moduleFileUp, []byte(fmt.Sprintf("# %s", p.moduleNameUp)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
	if err := os.WriteFile(p.moduleFileDown, []byte(fmt.Sprintf("# %s", p.moduleNameDown)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func modulePairConcatMD5(t *testing.T, p migrationPair) string {
	t.Helper()
	concatMD5, err := concatMD5(p.moduleFileUp, p.moduleFileDown)
	if err != nil {
		t.Fatalf("error getting concat md5 of files: %v", err)
	}
	return concatMD5
}

func writeProjectMigrationPairWithMeta(t *testing.T, p migrationPair) {
	t.Helper()
	concatMD5 := modulePairConcatMD5(t, p)
	relativeModuleFileUp := testMetaPathForModuleFile(p.moduleNameUp)
	relativeModuleFileDown := testMetaPathForModuleFile(p.moduleNameDown)
	if err := os.WriteFile(p.projectFileUp, []byte(fmt.Sprintf("# %s\n#migration: %s;%s", p.projectNameUp, relativeModuleFileUp, concatMD5)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
	if err := os.WriteFile(p.projectFileDown, []byte(fmt.Sprintf("# %s\n#migration: %s;%s", p.projectNameDown, relativeModuleFileDown, concatMD5)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func writeProjectMigrationUpWithMeta(t *testing.T, p migrationPair) {
	t.Helper()
	concatMD5 := modulePairConcatMD5(t, p)
	relativeModuleFileUp := testMetaPathForModuleFile(p.moduleNameUp)
	if err := os.WriteFile(p.projectFileUp, []byte(fmt.Sprintf("# %s\n#migration: %s;%s", p.projectNameUp, relativeModuleFileUp, concatMD5)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func writeProjectMigrationDownWithMeta(t *testing.T, p migrationPair) {
	t.Helper()
	concatMD5 := modulePairConcatMD5(t, p)
	relativeModuleFileDown := testMetaPathForModuleFile(p.moduleNameDown)
	if err := os.WriteFile(p.projectFileDown, []byte(fmt.Sprintf("# %s\n#migration: %s;%s", p.projectNameDown, relativeModuleFileDown, concatMD5)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func writeProjectMigrationPairWithFakeMD5(t *testing.T, p migrationPair, i, j int) {
	t.Helper()
	relativeModuleFileUp := testMetaPathForModuleFile(p.moduleNameUp)
	relativeModuleFileDown := testMetaPathForModuleFile(p.moduleNameDown)
	fakeMD5 := fmt.Sprintf("402bf15aa941b224e8f570%df62f30d9301f26a78304b90d67c%d1c3331144ae56\n", j, i)
	if err := os.WriteFile(p.projectFileUp, []byte(fmt.Sprintf("# %s\n#migration: %s;%s", p.projectNameUp, relativeModuleFileUp, fakeMD5)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
	if err := os.WriteFile(p.projectFileDown, []byte(fmt.Sprintf("# %s\n#migration: %s;%s", p.projectNameDown, relativeModuleFileDown, fakeMD5)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func writeCompleteMigrationPair(t *testing.T, repo *collectTestRepo, i, j int) {
	t.Helper()
	p := newMigrationPair(repo, i, j)
	writeModuleMigrationPair(t, p)
	writeProjectMigrationPairWithMeta(t, p)
}

func populateCompleteMigrationGrid(t *testing.T, repo *collectTestRepo, maxI, maxJ int) {
	t.Helper()
	for i := 1; i < maxI; i++ {
		for j := 1; j < maxJ; j++ {
			writeCompleteMigrationPair(t, repo, i, j)
		}
	}
}

func populateMissedFilesMigrationGrid(t *testing.T, repo *collectTestRepo) {
	t.Helper()
	for i := 1; i < 5; i++ {
		for j := 1; j < 4; j++ {
			p := newMigrationPair(repo, i, j)
			switch {
			case i == 3 && j == 2:
				writeModuleMigrationPair(t, p)
			case i == 2 && j == 3:
				continue
			default:
				writeModuleMigrationPair(t, p)
				writeProjectMigrationPairWithMeta(t, p)
			}
		}
	}
}

func populateMissedPairsMigrationGrid(t *testing.T, repo *collectTestRepo) {
	t.Helper()
	for i := 1; i < 5; i++ {
		for j := 1; j < 4; j++ {
			p := newMigrationPair(repo, i, j)
			switch {
			case i == 3 && j == 2:
				writeModuleMigrationPair(t, p)
				writeProjectMigrationUpWithMeta(t, p)
			case i == 2 && j == 3:
				writeModuleMigrationPair(t, p)
				writeProjectMigrationDownWithMeta(t, p)
			default:
				writeModuleMigrationPair(t, p)
				writeProjectMigrationPairWithMeta(t, p)
			}
		}
	}
}

func populateDeletedFilesMigrationGrid(t *testing.T, repo *collectTestRepo) {
	t.Helper()
	for i := 1; i < 5; i++ {
		for j := 1; j < 4; j++ {
			p := newMigrationPair(repo, i, j)
			switch {
			case i == 3 && j == 2:
				writeProjectMigrationPairWithFakeMD5(t, p, i, j)
			case i == 2 && j == 3:
				continue
			default:
				writeModuleMigrationPair(t, p)
				writeProjectMigrationPairWithMeta(t, p)
			}
		}
	}
}

type includePairContent struct {
	project, module string
}

func writeModuleMigrationWithInclude(t *testing.T, p migrationPair, includeName string) {
	t.Helper()
	if err := os.WriteFile(p.moduleFileUp, []byte(fmt.Sprintf("# %s\n@includes/%s", p.moduleNameUp, includeName)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
	if err := os.WriteFile(p.moduleFileDown, []byte(fmt.Sprintf("# %s", p.moduleNameDown)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func writeIncludeFiles(t *testing.T, repo *collectTestRepo, includeName string, content includePairContent) {
	t.Helper()
	projectIncludePath := filepath.Join(repo.ProjectIncludes, includeName)
	moduleIncludePath := filepath.Join(repo.ModuleIncludes, includeName)
	if err := os.WriteFile(projectIncludePath, []byte(content.project), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
	if err := os.WriteFile(moduleIncludePath, []byte(content.module), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func writeProjectMigrationPairWithIncludeMeta(t *testing.T, p migrationPair, includeName string) {
	t.Helper()
	concatMD5, err := concatMD5(p.moduleFileUp, p.moduleFileDown)
	if err != nil {
		t.Fatalf("error getting concat md5 of files: %v", err)
	}
	relativeModuleFileUp := testMetaPathForModuleFile(p.moduleNameUp)
	relativeModuleFileDown := testMetaPathForModuleFile(p.moduleNameDown)
	if err := os.WriteFile(p.projectFileUp, []byte(fmt.Sprintf("# %s\n#migration: %s;%s\n@includes/%s", p.projectNameUp, relativeModuleFileUp, concatMD5, includeName)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
	if err := os.WriteFile(p.projectFileDown, []byte(fmt.Sprintf("# %s\n#migration: %s;%s", p.projectNameDown, relativeModuleFileDown, concatMD5)), 0644); err != nil {
		t.Fatalf("error creating file: %v", err)
	}
}

func writeCompleteIncludeMigrationPair(t *testing.T, repo *collectTestRepo, i, j int, content includePairContent) {
	t.Helper()
	includeName := collectIncludeName(i, j)
	p := newMigrationPair(repo, i, j)
	writeModuleMigrationWithInclude(t, p, includeName)
	writeIncludeFiles(t, repo, includeName, content)
	writeProjectMigrationPairWithIncludeMeta(t, p, includeName)
}

func populateCompleteIncludeGrid(t *testing.T, repo *collectTestRepo, maxI, maxJ int, contentFor func(i, j int) includePairContent) {
	t.Helper()
	for i := 1; i < maxI; i++ {
		for j := 1; j < maxJ; j++ {
			writeCompleteIncludeMigrationPair(t, repo, i, j, contentFor(i, j))
		}
	}
}

func includeContentNamed(i, j int) includePairContent {
	name := collectIncludeName(i, j)
	return includePairContent{project: name, module: name}
}

func populateDeletedIncludesGrid(t *testing.T, repo *collectTestRepo) {
	t.Helper()
	for i := 1; i < 10; i++ {
		for j := 1; j < 10; j++ {
			includeName := collectIncludeName(i, j)
			p := newMigrationPair(repo, i, j)
			switch {
			case i == 2 && j == 4:
				writeModuleMigrationWithInclude(t, p, includeName)
				projectIncludePath := filepath.Join(repo.ProjectIncludes, includeName)
				if err := os.WriteFile(projectIncludePath, []byte(includeName), 0644); err != nil {
					t.Fatalf("error creating file: %v", err)
				}
				writeProjectMigrationPairWithIncludeMeta(t, p, includeName)
			case i == 3 && j == 5:
				continue
			default:
				writeModuleMigrationWithInclude(t, p, includeName)
				writeIncludeFiles(t, repo, includeName, includePairContent{})
				writeProjectMigrationPairWithIncludeMeta(t, p, includeName)
			}
		}
	}
}

func populateMissedIncludesGrid(t *testing.T, repo *collectTestRepo) {
	t.Helper()
	for i := 1; i < 10; i++ {
		for j := 1; j < 10; j++ {
			includeName := collectIncludeName(i, j)
			p := newMigrationPair(repo, i, j)
			switch {
			case i == 2 && j == 4:
				writeModuleMigrationWithInclude(t, p, includeName)
				writeIncludeFiles(t, repo, includeName, includePairContent{project: "t", module: ""})
				writeProjectMigrationPairWithIncludeMeta(t, p, includeName)
			case i == 3 && j == 5:
				writeModuleMigrationWithInclude(t, p, includeName)
				moduleIncludePath := filepath.Join(repo.ModuleIncludes, includeName)
				if err := os.WriteFile(moduleIncludePath, []byte(""), 0644); err != nil {
					t.Fatalf("error creating file: %v", err)
				}
				writeProjectMigrationPairWithIncludeMeta(t, p, includeName)
			default:
				writeModuleMigrationWithInclude(t, p, includeName)
				writeIncludeFiles(t, repo, includeName, includePairContent{})
				writeProjectMigrationPairWithIncludeMeta(t, p, includeName)
			}
		}
	}
}
