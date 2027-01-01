package cli_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/favetelinguis/keel"
	"github.com/favetelinguis/keel/internal/cli"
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

	res1 := execCLI(t, dir, "install", "--force")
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
	res2 := execCLI(t, dir, "install", "--force")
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

	if _, err := os.Stat(filepath.Join(dir, ".keel", "policy.yaml")); err != nil {
		t.Fatalf("expected .keel/policy.yaml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "ask-keel", "SKILL.md")); err != nil {
		t.Fatalf("expected embedded skills installed by init --install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatalf("expected AGENTS.md created by init --install: %v", err)
	}
}

func repoRootFromTest(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestRepoSkillsAndAgentsMDSyncedWithEmbedded(t *testing.T) {
	root := repoRootFromTest(t)
	installedDir := filepath.Join(root, ".agents", "skills")

	expected := make(map[string][]byte)
	err := fs.WalkDir(keel.SkillsFS, "skills", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		data, readErr := keel.SkillsFS.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rel := strings.TrimPrefix(path, "skills/")
		expected[rel] = data
		return nil
	})
	assertNoError(t, err)
	expected["NOTICE"] = []byte(keel.NoticeText)

	seen := make(map[string]bool, len(expected))
	err = filepath.WalkDir(installedDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(installedDir, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		want, ok := expected[rel]
		if !ok {
			t.Errorf(".agents/skills/%s has no matching file in embedded skills/ (run `go run ./cmd/keel install --force`)", rel)
			return nil
		}
		got, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if !bytes.Equal(got, want) {
			t.Errorf(".agents/skills/%s is out of sync with skills/%s (run `go run ./cmd/keel install --force`)", rel, rel)
		}
		return nil
	})
	assertNoError(t, err)

	for rel := range expected {
		if !seen[rel] {
			t.Errorf("embedded skills/%s is missing from .agents/skills/ (run `go run ./cmd/keel install --force`)", rel)
		}
	}

	// Verify AGENTS.md steering block matches templates/AGENTS-STEERING.md.
	agentsBytes, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	assertNoError(t, err)
	wantBlock := "<!-- keel:begin -->\n" + strings.TrimSpace(keel.AgentsSteeringTemplate) + "\n<!-- keel:end -->"
	if !strings.Contains(string(agentsBytes), wantBlock) {
		t.Errorf("AGENTS.md steering block is out of sync with templates/AGENTS-STEERING.md (run `go run ./cmd/keel install --force`)")
	}
}

func TestREADMEQuickstartFromPlanningToDiffReview(t *testing.T) {
	repo := initGitRepo(t)
	readme, err := os.ReadFile(filepath.Join(repoRootFromTest(t), "README.md"))
	assertNoError(t, err)
	runExample := func(heading string) string {
		t.Helper()
		_, section, found := strings.Cut(string(readme), "### "+heading+"\n")
		if !found {
			t.Fatalf("README is missing the %q example", heading)
		}
		section, _, _ = strings.Cut(section, "\n##")
		_, example, found := strings.Cut(section, "```bash\n")
		if !found {
			t.Fatalf("README section %q is missing a shell example", heading)
		}
		example, _, _ = strings.Cut(example, "\n```")
		var output strings.Builder
		for _, snippet := range extractKeelSnippets("```bash\n" + example + "\n```") {
			args := tokenizeSnippet(snippet)[1:]
			res := execCLI(t, repo, args...)
			if res.ExitCode != 0 {
				t.Fatalf("%s: exit %d\n%s\n%s", snippet, res.ExitCode, res.Stdout, res.Stderr)
			}
			output.WriteString(res.Stdout)
		}
		return output.String()
	}

	runExample("Initialize a Repository")
	if _, err := os.Stat(filepath.Join(repo, ".agents", "skills", "domain-modeling", "ADR-FORMAT.md")); err != nil {
		t.Fatalf("quickstart did not install domain-modeling guidance: %v", err)
	}
	runGit(t, repo, "add", ".keel")
	runGit(t, repo, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "Initialize Store")
	assertContains(t, runExample("Plan Systems Before Implementation"), "store: Store", "index: Search Index")
	assertContains(t, runExample("Create Other Records"), "keel check passed (0 errors, 0 warnings)")

	runGit(t, repo, "add", ".keel")
	affected, context, found := strings.Cut(runExample("Review the Diff"), "# Context Packet (diff)")
	if !found {
		t.Fatal("review example did not produce diff context")
	}
	assertContains(t, affected, "knowledge: added", "Frontier")
	assertContains(t, context, "Separate canonical YAML from the search cache", "Rebuildable Index")
}

var inlineCodeRe = regexp.MustCompile("`([^`\n]+)`")

func TestEmbeddedAndDocsKeelCLISnippetsValid(t *testing.T) {
	root := repoRootFromTest(t)
	rootCmd := cli.NewRootCommand(cli.Options{})
	// Ensure Cobra's default help/version flags are initialized before inspection.
	rootCmd.InitDefaultHelpFlag()
	rootCmd.InitDefaultVersionFlag()

	var docFiles []string
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && filepath.Ext(path) == ".md" {
			docFiles = append(docFiles, path)
		}
		return nil
	})
	assertNoError(t, err)
	docFiles = append(docFiles,
		filepath.Join(root, "templates", "AGENTS-STEERING.md"),
		filepath.Join(root, "AGENTS.md"),
		filepath.Join(root, "README.md"),
	)

	for _, file := range docFiles {
		rel, _ := filepath.Rel(root, file)
		raw, readErr := os.ReadFile(file)
		assertNoError(t, readErr)

		snippets := extractKeelSnippets(string(raw))
		for _, snip := range snippets {
			validateKeelSnippet(t, rootCmd, rel, snip)
		}
	}
}

func extractKeelSnippets(md string) []string {
	var out []string
	lines := strings.Split(md, "\n")
	inFence := false
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			if strings.HasPrefix(trimmed, "keel ") {
				joined := trimmed
				for strings.HasSuffix(joined, `\`) && i+1 < len(lines) {
					joined = strings.TrimSpace(strings.TrimSuffix(joined, `\`))
					i++
					joined += " " + strings.TrimSpace(lines[i])
				}
				out = append(out, joined)
			}
			continue
		}
		for _, m := range inlineCodeRe.FindAllStringSubmatch(lines[i], -1) {
			code := strings.TrimSpace(m[1])
			if strings.HasPrefix(code, "keel ") {
				out = append(out, code)
			}
		}
	}
	return out
}

func tokenizeSnippet(s string) []string {
	var tokens []string
	var cur strings.Builder
	var quote byte
	bracketDepth := 0
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case ' ', '\t':
			flush()
		case '[':
			bracketDepth++
			cur.WriteByte(ch)
		case ']':
			if bracketDepth > 0 {
				bracketDepth--
			}
			cur.WriteByte(ch)
		case '|', ';', '#', '>':
			if cur.Len() == 0 {
				if ch == '|' && bracketDepth > 0 {
					continue
				}
				return tokens
			}
			if ch == '#' {
				flush()
				return tokens
			}
			cur.WriteByte(ch)
		default:
			cur.WriteByte(ch)
		}
	}
	flush()
	return tokens
}

func validateKeelSnippet(t *testing.T, rootCmd *cobra.Command, file, snippet string) {
	t.Helper()
	// Strip outer shell pipeline/comment tails when clearly a bash pipeline.
	if idx := strings.Index(snippet, " | \\"); idx >= 0 {
		snippet = snippet[:idx]
	}
	if idx := strings.Index(snippet, " && "); idx >= 0 {
		snippet = snippet[:idx]
	}

	tokens := tokenizeSnippet(snippet)
	if len(tokens) < 2 || tokens[0] != "keel" {
		return
	}

	// Walk Cobra subcommand chain.
	cmd := rootCmd
	idx := 1
	for idx < len(tokens) {
		tok := strings.Trim(tokens[idx], "[]")
		if tok == "" || tok == "|" {
			idx++
			continue
		}
		if strings.HasPrefix(tok, "-") {
			break
		}
		if strings.HasPrefix(tok, "<") && strings.HasSuffix(tok, ">") {
			inner := tok[1 : len(tok)-1]
			if strings.Contains(inner, "|") && cmd.HasSubCommands() {
				for _, branch := range strings.Split(inner, "|") {
					if findSubcommand(cmd, branch) == nil {
						t.Errorf("%s: snippet %q references unknown subcommand %q under %q", file, snippet, branch, cmd.CommandPath())
					}
				}
				return
			}
			if cmd == rootCmd {
				return
			}
			break
		}
		if sub := findSubcommand(cmd, tok); sub != nil {
			cmd = sub
			idx++
			continue
		}
		if cmd == rootCmd {
			t.Errorf("%s: snippet %q references unknown keel subcommand %q", file, snippet, tok)
			return
		}
		break
	}

	cmd.InitDefaultHelpFlag()

	// Validate all flags referenced on the resolved command.
	for i := idx; i < len(tokens); i++ {
		tok := strings.Trim(tokens[i], "[].,)")
		if tok == "" || tok == "|" || tok == "..." {
			continue
		}
		if strings.HasPrefix(tok, "--") {
			flagName := strings.TrimPrefix(tok, "--")
			if eq := strings.IndexByte(flagName, '='); eq >= 0 {
				flagName = flagName[:eq]
			}
			if flagName == "" {
				continue
			}
			if cmd.Flags().Lookup(flagName) == nil && cmd.InheritedFlags().Lookup(flagName) == nil {
				t.Errorf("%s: snippet %q uses unknown flag --%s on %q", file, snippet, flagName, cmd.CommandPath())
			}
			// Guard against known semantic footguns.
			nextVal := ""
			if eq := strings.IndexByte(tok, '='); eq >= 0 {
				nextVal = tok[eq+1:]
			} else if i+1 < len(tokens) {
				nextVal = tokens[i+1]
			}
			if cmd.Name() == "context" && flagName == "for" && strings.Contains(strings.ToLower(nextVal), "<id") {
				t.Errorf("%s: snippet %q passes an ID to `keel context --for` (use `--issue <id>` instead)", file, snippet)
			}
		} else if strings.HasPrefix(tok, "-") && len(tok) == 2 {
			short := tok[1:]
			if cmd.Flags().ShorthandLookup(short) == nil && cmd.InheritedFlags().ShorthandLookup(short) == nil {
				t.Errorf("%s: snippet %q uses unknown short flag -%s on %q", file, snippet, short, cmd.CommandPath())
			}
		}
	}
}

func findSubcommand(parent *cobra.Command, name string) *cobra.Command {
	for _, sub := range parent.Commands() {
		if sub.Name() == name {
			return sub
		}
		for _, alias := range sub.Aliases {
			if alias == name {
				return sub
			}
		}
	}
	return nil
}

func TestInstallSteersToSystemMap(t *testing.T) {
	repo := initGitRepo(t)
	initOut := mustCLI(t, repo, "init")
	assertContains(t, initOut, strings.TrimSpace(keel.AgentsSteeringTemplate))

	mustCLI(t, repo, "install")
	agents, err := os.ReadFile(filepath.Join(repo, "AGENTS.md"))
	assertNoError(t, err)
	assertContains(t, string(agents), "keel context --map", "keel context --system <slug>", "`system`")
}
