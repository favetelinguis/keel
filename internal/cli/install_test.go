package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var expectedAllSkills = []string{
	// Batch 1
	"ask-keel",
	"grilling",
	"domain-modeling",
	"grill-with-docs",
	"triage",
	"wayfinder",
	"to-spec",
	"to-tickets",
	"research",
	"prototype",
	"writing-for-agents",
	// Batch 2
	"implement",
	"implement-spec",
	"tdd",
	"code-review",
	"pr",
	"retro",
	"improve-codebase-architecture",
	"codebase-design",
	"diagnosing-bugs",
	"handoff",
	"wait-what",
}

func TestInstallCreatesSkillsNoticeAndAgentsMD(t *testing.T) {
	dir := initGitRepo(t)

	res := execCLI(t, dir, "install")
	assertExitCode(t, res, 0)

	skillsDir := filepath.Join(dir, ".agents", "skills")
	for _, name := range expectedAllSkills {
		skillPath := filepath.Join(skillsDir, name, "SKILL.md")
		data, err := os.ReadFile(skillPath)
		if err != nil {
			t.Fatalf("expected installed skill %s at %s: %v", name, skillPath, err)
		}
		if !strings.Contains(string(data), "name: "+name) {
			t.Fatalf("skill %s missing frontmatter name: %s", name, skillPath)
		}
	}

	creditsBytes, err := os.ReadFile(filepath.Join(skillsDir, "pr", "CREDITS.md"))
	assertNoError(t, err)
	if !strings.Contains(string(creditsBytes), "Dex Horthy") {
		t.Fatalf("pr/CREDITS.md missing Dex Horthy attribution:\n%s", string(creditsBytes))
	}

	noticeBytes, err := os.ReadFile(filepath.Join(skillsDir, "NOTICE"))
	assertNoError(t, err)
	if !strings.Contains(string(noticeBytes), "Copyright (c) 2026 Matt Pocock") {
		t.Fatalf("NOTICE missing Matt Pocock copyright:\n%s", string(noticeBytes))
	}

	agentsBytes, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	assertNoError(t, err)
	agents := string(agentsBytes)
	if !strings.Contains(agents, "<!-- keel:begin -->") || !strings.Contains(agents, "<!-- keel:end -->") {
		t.Fatalf("AGENTS.md missing keel markers:\n%s", agents)
	}
	if !strings.Contains(agents, "README.md") || !strings.Contains(agents, "keel context --for") {
		t.Fatalf("AGENTS.md missing steering content:\n%s", agents)
	}
}

func TestInstalledSkillsHaveNoStaleTrackerOrDocReferences(t *testing.T) {
	dir := initGitRepo(t)

	res := execCLI(t, dir, "install")
	assertExitCode(t, res, 0)

	forbidden := []string{
		"setup-matt-pocock-skills",
		"GLOSSARY.md",
		"CODING_STANDARDS.md",
		"docs/adr/",
		".out-of-scope/",
	}

	skillsDir := filepath.Join(dir, ".agents", "skills")
	err := filepath.WalkDir(skillsDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		content := string(data)
		for _, bad := range forbidden {
			if strings.Contains(content, bad) {
				rel, _ := filepath.Rel(skillsDir, path)
				t.Errorf("installed skill file %s contains forbidden stale reference %q", rel, bad)
			}
		}
		return nil
	})
	assertNoError(t, err)
}

func TestInstallAgentsMDIdempotentAndPreservesSurrounding(t *testing.T) {
	dir := initGitRepo(t)
	agentsPath := filepath.Join(dir, "AGENTS.md")
	before := "# Custom Header\n\nUser instructions above.\n"
	after := "\n## Custom Footer\n\nUser instructions below.\n"
	initial := before + "<!-- keel:begin -->\nold stale steering\n<!-- keel:end -->" + after
	assertNoError(t, os.WriteFile(agentsPath, []byte(initial), 0o644))

	res1 := execCLI(t, dir, "install")
	assertExitCode(t, res1, 0)

	got1, err := os.ReadFile(agentsPath)
	assertNoError(t, err)
	s1 := string(got1)
	if !strings.HasPrefix(s1, before) {
		t.Fatalf("header not preserved:\n%s", s1)
	}
	if !strings.HasSuffix(s1, after) {
		t.Fatalf("footer not preserved:\n%s", s1)
	}
	if strings.Contains(s1, "old stale steering") {
		t.Fatalf("stale steering was not replaced:\n%s", s1)
	}
	if strings.Count(s1, "<!-- keel:begin -->") != 1 || strings.Count(s1, "<!-- keel:end -->") != 1 {
		t.Fatalf("expected exactly one marker pair:\n%s", s1)
	}

	// Second install must be byte-for-byte idempotent.
	res2 := execCLI(t, dir, "install")
	assertExitCode(t, res2, 0)
	got2, err := os.ReadFile(agentsPath)
	assertNoError(t, err)
	if string(got2) != s1 {
		t.Fatalf("second install was not idempotent:\ngot:\n%s\nwant:\n%s", string(got2), s1)
	}
}

func TestInstallNoAgentsMDFlag(t *testing.T) {
	dir := initGitRepo(t)

	res := execCLI(t, dir, "install", "--no-agents-md")
	assertExitCode(t, res, 0)

	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("expected AGENTS.md not to be created with --no-agents-md, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "ask-keel", "SKILL.md")); err != nil {
		t.Fatalf("expected skills to be installed with --no-agents-md: %v", err)
	}
}

func TestInstallSkipsLocallyModifiedSkillUnlessForce(t *testing.T) {
	dir := initGitRepo(t)

	res1 := execCLI(t, dir, "install")
	assertExitCode(t, res1, 0)

	skillPath := filepath.Join(dir, ".agents", "skills", "grilling", "SKILL.md")
	custom := "# Locally customized grilling skill\n"
	assertNoError(t, os.WriteFile(skillPath, []byte(custom), 0o644))

	// Without --force: must skip with a warning and preserve local edit.
	res2 := execCLI(t, dir, "install")
	assertExitCode(t, res2, 0)
	if !strings.Contains(res2.Stderr, "grilling/SKILL.md") || !strings.Contains(res2.Stderr, "warning") {
		t.Fatalf("expected warning mentioning grilling/SKILL.md on stderr, got:\n%s", res2.Stderr)
	}
	got, err := os.ReadFile(skillPath)
	assertNoError(t, err)
	if string(got) != custom {
		t.Fatalf("locally modified skill was overwritten without --force:\n%s", string(got))
	}

	// With --force: must overwrite back to embedded content.
	res3 := execCLI(t, dir, "install", "--force")
	assertExitCode(t, res3, 0)
	gotForced, err := os.ReadFile(skillPath)
	assertNoError(t, err)
	if string(gotForced) == custom || !strings.Contains(string(gotForced), "name: grilling") {
		t.Fatalf("expected --force to restore embedded skill, got:\n%s", string(gotForced))
	}
}

func TestInstallGlobalInstallsToHomeSkillsDir(t *testing.T) {
	dir := initGitRepo(t)
	fakeHome := t.TempDir()

	res := execCLIWithEnv(t, dir, []string{"HOME=" + fakeHome}, "install", "--global")
	assertExitCode(t, res, 0)

	globalSkill := filepath.Join(fakeHome, ".agents", "skills", "ask-keel", "SKILL.md")
	if _, err := os.Stat(globalSkill); err != nil {
		t.Fatalf("expected global skill at %s: %v", globalSkill, err)
	}
	if _, err := os.Stat(filepath.Join(fakeHome, ".agents", "skills", "NOTICE")); err != nil {
		t.Fatalf("expected global NOTICE: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills")); !os.IsNotExist(err) {
		t.Fatalf("expected repo-local .agents/skills not to be created on --global")
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("expected repo-local AGENTS.md not to be created on --global")
	}
}

func TestInitWithInstallFlagInstallsSkillsAndAgentsMD(t *testing.T) {
	dir := initGitRepo(t)

	res := execCLI(t, dir, "init", "--install")
	assertExitCode(t, res, 0)

	if _, err := os.Stat(filepath.Join(dir, ".keel", "config.yaml")); err != nil {
		t.Fatalf("expected .keel/config.yaml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "ask-keel", "SKILL.md")); err != nil {
		t.Fatalf("expected embedded skills installed by init --install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatalf("expected AGENTS.md created by init --install: %v", err)
	}
}
