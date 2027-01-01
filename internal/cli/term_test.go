package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/cli"
)

func TestNewTermTemplate(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	res := execCLI(t, repo, "new", "term", "--template")
	assertExitCode(t, res, 0)
	if res.Stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", res.Stderr)
	}

	var doc map[string]any
	if err := yaml.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("template output is not valid YAML: %v\n%s", err, res.Stdout)
	}
	if doc["type"] != "term" {
		t.Fatalf("expected type=term, got %v", doc["type"])
	}

	if _, ok := doc["system"]; ok {
		t.Fatalf("obsolete membership in template: %s", res.Stdout)
	}
	help := mustCLI(t, repo, "new", "term", "--help")
	if strings.Contains(help, "--system") {
		t.Fatalf("obsolete flag in help: %s", help)
	}

	// Must not write anything to .keel/term/
	termDir := filepath.Join(repo, ".keel", "term")
	if _, err := os.Stat(termDir); err == nil {
		entries, _ := os.ReadDir(termDir)
		if len(entries) > 0 {
			t.Fatalf("expected no files in .keel/term/, found %d", len(entries))
		}
	}
}

func TestNewTermCreateAndValidation(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	t.Run("creates canonical YAML with creation-time ID", func(t *testing.T) {
		res := execCLICustom(t, cli.Options{
			WorkDir: repo,
			Clock:   func() time.Time { return time.Date(2026, 4, 5, 14, 30, 0, 0, time.UTC) },
			Rand:    bytes.NewReader([]byte{0xab, 0xcd}),
		}, "new", "term", "Context Packet",
			"--definition", "A single budget-capped summary assembled dynamically by the **Index**.",
			"--avoid", "prompt dump",
			"--avoid", "doc bundle",
		)
		assertExitCode(t, res, 0)
		if res.Stderr != "" {
			t.Fatalf("expected empty stderr, got: %s", res.Stderr)
		}
		if !strings.Contains(res.Stdout, "TERM-20260405-abcd") {
			t.Fatalf("expected ID TERM-20260405-abcd in stdout:\n%s", res.Stdout)
		}
		if !strings.Contains(res.Stdout, "NEXT:") {
			t.Fatalf("expected NEXT: footer in stdout:\n%s", res.Stdout)
		}

		yamlPath := filepath.Join(repo, ".keel", "term", "TERM-20260405-abcd.yaml")
		data, err := os.ReadFile(yamlPath)
		assertNoError(t, err)

		var parsed struct {
			ID         string   `yaml:"id"`
			Type       string   `yaml:"type"`
			Name       string   `yaml:"name"`
			Definition string   `yaml:"definition"`
			Avoid      []string `yaml:"avoid"`
			CreatedAt  string   `yaml:"created_at"`
			UpdatedAt  string   `yaml:"updated_at"`
		}
		assertNoError(t, yaml.Unmarshal(data, &parsed))
		var fields map[string]any
		assertNoError(t, yaml.Unmarshal(data, &fields))
		if _, ok := fields["system"]; ok {
			t.Fatalf("obsolete membership in canonical YAML:\n%s", data)
		}
		if !regexp.MustCompile(`^TERM-\d{8}-[0-9a-f]{4}$`).MatchString(parsed.ID) {
			t.Fatalf("invalid ID format: %s", parsed.ID)
		}
		if parsed.Type != "term" || parsed.Name != "Context Packet" {
			t.Fatalf("unexpected parsed term: %+v", parsed)
		}
		if len(parsed.Avoid) != 2 || parsed.Avoid[0] != "prompt dump" || parsed.Avoid[1] != "doc bundle" {
			t.Fatalf("unexpected avoid list: %+v", parsed.Avoid)
		}
		if _, err := time.Parse(time.RFC3339, parsed.CreatedAt); err != nil {
			t.Fatalf("created_at not RFC3339: %s", parsed.CreatedAt)
		}
		if _, err := time.Parse(time.RFC3339, parsed.UpdatedAt); err != nil {
			t.Fatalf("updated_at not RFC3339: %s", parsed.UpdatedAt)
		}
	})

	t.Run("enforces definition 280 char cap", func(t *testing.T) {
		longDef := strings.Repeat("a", 281)
		res := execCLI(t, repo, "new", "term", "TooLong", "--definition", longDef)
		assertExitCode(t, res, 1)
		if res.Stdout != "" {
			t.Fatalf("expected empty stdout on error, got: %s", res.Stdout)
		}
		if !strings.Contains(res.Stderr, "280") {
			t.Fatalf("expected 280 char cap error on stderr, got: %s", res.Stderr)
		}
	})

	t.Run("rejects the removed flag without creating a record", func(t *testing.T) {
		declareSystems(t, repo, "core")
		res := execCLI(t, repo, "new", "term", "BadSys", "--definition", "Valid def.", "--system", "core")
		if res.ExitCode == 0 {
			t.Fatalf("obsolete --system flag succeeded: %s", res.Stdout)
		}
		assertContains(t, res.Stderr, "unknown flag: --system")
		entries, err := os.ReadDir(filepath.Join(repo, ".keel", "term"))
		assertNoError(t, err)
		if len(entries) != 1 || entries[0].Name() != "TERM-20260405-abcd.yaml" {
			t.Fatalf("rejected create changed the Store: %v", entries)
		}
	})
}

func TestApplyTerm(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	yamlInput := `id: TERM-20260405-1111
type: term
name: Store
definition: The Git-tracked .keel/ directory holding canonical YAML records.
avoid:
  - vault
  - wiki
created_at: 2026-04-05T10:00:00Z
updated_at: 2026-04-05T10:00:00Z
`
	t.Run("creates record from stdin", func(t *testing.T) {
		res := execCLIWithInput(t, repo, strings.NewReader(yamlInput), "apply", "-f", "-")
		assertExitCode(t, res, 0)
		if res.Stderr != "" {
			t.Fatalf("expected empty stderr, got: %s", res.Stderr)
		}
		if !strings.Contains(res.Stdout, "TERM-20260405-1111") || !strings.Contains(res.Stdout, "NEXT:") {
			t.Fatalf("unexpected stdout:\n%s", res.Stdout)
		}
		if _, err := os.Stat(filepath.Join(repo, ".keel", "term", "TERM-20260405-1111.yaml")); err != nil {
			t.Fatalf("expected YAML file to exist: %v", err)
		}
	})

	t.Run("updates existing record from file path", func(t *testing.T) {
		updatedYAML := strings.ReplaceAll(yamlInput, "canonical YAML records.", "one canonical YAML file per record.")
		tmpFile := filepath.Join(t.TempDir(), "store-term.yaml")
		assertNoError(t, os.WriteFile(tmpFile, []byte(updatedYAML), 0o644))

		res := execCLI(t, repo, "apply", "-f", tmpFile)
		assertExitCode(t, res, 0)

		data, err := os.ReadFile(filepath.Join(repo, ".keel", "term", "TERM-20260405-1111.yaml"))
		assertNoError(t, err)
		if !strings.Contains(string(data), "one canonical YAML file per record.") {
			t.Fatalf("expected updated definition on disk, got:\n%s", string(data))
		}
	})

	t.Run("rejects obsolete membership on create and update", func(t *testing.T) {
		repo := initGitRepo(t)
		mustCLI(t, repo, "init")
		assertExitCode(t, execCLIWithInput(t, repo, strings.NewReader(yamlInput), "apply", "-f", "-"), 0)
		termDir := filepath.Join(repo, ".keel", "term")
		path := filepath.Join(termDir, "TERM-20260405-1111.yaml")
		before, err := os.ReadFile(path)
		assertNoError(t, err)
		for _, field := range []string{"system: core", "systems: [core]"} {
			for _, id := range []string{"TERM-20260405-1111", "TERM-20260405-2222"} {
				input := strings.Replace(yamlInput, "TERM-20260405-1111", id, 1) + field + "\n"
				res := execCLIWithInput(t, repo, strings.NewReader(input), "apply", "-f", "-")
				assertExitCode(t, res, 1)
				assertContains(t, res.Stderr, "field "+strings.SplitN(field, ":", 2)[0]+" not found")
			}
		}
		after, err := os.ReadFile(path)
		assertNoError(t, err)
		if !bytes.Equal(before, after) {
			t.Fatalf("rejected updates changed the record:\n%s", after)
		}
		if _, err := os.Stat(filepath.Join(termDir, "TERM-20260405-2222.yaml")); !os.IsNotExist(err) {
			t.Fatalf("rejected creates should leave no record, stat error: %v", err)
		}
	})

	t.Run("edited definition and synonyms survive an Index rebuild", func(t *testing.T) {
		repo := initGitRepo(t)
		mustCLI(t, repo, "init")
		assertExitCode(t, execCLIWithInput(t, repo, strings.NewReader(yamlInput), "apply", "-f", "-"), 0)
		editor := writeFakeEditor(t, t.TempDir(), "edit-term.sh", `sed -i.bak -e 's/canonical YAML records/an edited glossary definition/' -e 's/vault/repository vault/' "$1"`)
		res := execCLIWithEnv(t, repo, append(os.Environ(), "EDITOR="+editor), "edit", "store")
		assertExitCode(t, res, 0)
		indexPath := filepath.Join(repo, ".keel", "index.db")
		assertNoError(t, os.Remove(indexPath))

		shown := mustCLI(t, repo, "show", "Store", "--json")
		assertContains(t, shown, "TERM-20260405-1111", "an edited glossary definition", "repository vault", "wiki")
		for _, synonym := range []string{"vault", "wiki"} {
			found := mustCLI(t, repo, "search", synonym, "--json")
			assertContains(t, found, "TERM-20260405-1111", "an edited glossary definition", "repository vault", "wiki")
			var hits []map[string]any
			assertNoError(t, json.Unmarshal([]byte(found), &hits))
			if len(hits) != 1 || hits[0]["system"] != nil || hits[0]["systems"] != nil {
				t.Fatalf("unexpected search results: %s", found)
			}
		}
	})

	t.Run("rejects invalid schema or cap on stdin", func(t *testing.T) {
		badYAML := "id: TERM-20260405-2222\ntype: term\nname: Bad\ndefinition: " + strings.Repeat("x", 281) + "\n"
		res := execCLIWithInput(t, repo, strings.NewReader(badYAML), "apply", "-f", "-")
		assertExitCode(t, res, 1)
		if res.Stdout != "" {
			t.Fatalf("expected empty stdout on error, got: %s", res.Stdout)
		}
		if !strings.Contains(res.Stderr, "280") {
			t.Fatalf("expected cap error on stderr, got: %s", res.Stderr)
		}
	})
}

func TestListShowSearchAndIndexRebuild(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)
	declareSystems(t, repo, "core", "cli")

	// Create two terms.
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0x00, 0x01}),
	}, "new", "term", "Store",
		"--definition", "The Git-tracked .keel/ directory holding canonical YAML files.",
		"--avoid", "vault,wiki",
	), 0)

	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0x00, 0x02}),
	}, "new", "term", "Frontier",
		"--definition", "The set of open, unblocked, unassigned issues eligible next.",
		"--avoid", "backlog,sprint",
	), 0)

	t.Run("list human, tsv, json, filters, and limit truncation", func(t *testing.T) {
		res := execCLI(t, repo, "list", "--type", "term")
		assertExitCode(t, res, 0)
		if res.Stderr != "" {
			t.Fatalf("expected empty stderr, got: %s", res.Stderr)
		}
		if !strings.Contains(res.Stdout, "TERM-20260405-0001") || !strings.Contains(res.Stdout, "TERM-20260405-0002") {
			t.Fatalf("expected both terms in list stdout:\n%s", res.Stdout)
		}
		if !strings.Contains(res.Stdout, "NEXT:") {
			t.Fatalf("expected NEXT: footer in human mode:\n%s", res.Stdout)
		}

		filtered := mustCLI(t, repo, "list", "--type", "term", "--system", "core", "--tsv")
		if filtered != "" {
			t.Fatalf("global Terms matched a System filter: %s", filtered)
		}
		tsvRes := execCLI(t, repo, "list", "--type", "term", "--limit", "1", "--tsv")
		assertExitCode(t, tsvRes, 0)
		if strings.Contains(tsvRes.Stdout, "NEXT:") {
			t.Fatalf("NEXT: footer must be suppressed in --tsv mode:\n%s", tsvRes.Stdout)
		}
		lines := strings.Split(strings.TrimSpace(tsvRes.Stdout), "\n")
		if len(lines) != 1 {
			t.Fatalf("expected 1 TSV line with --limit 1, got %d:\n%s", len(lines), tsvRes.Stdout)
		}
		cols := strings.Split(lines[0], "\t")
		if len(cols) != 7 {
			t.Fatalf("expected 7 tsv columns (id\\ttype\\tkind\\tstatus\\tmeta\\tsystem\\ttitle), got %d: %q", len(cols), lines[0])
		}
		if cols[0] != "TERM-20260405-0001" || cols[1] != "term" || cols[2] != "" || cols[5] != "" || cols[6] != "Store" {
			t.Fatalf("unexpected tsv columns: %#v", cols)
		}

		// --json
		jsonRes := execCLI(t, repo, "list", "--json")
		assertExitCode(t, jsonRes, 0)
		if strings.Contains(jsonRes.Stdout, "NEXT:") {
			t.Fatalf("NEXT: footer must be suppressed in --json mode:\n%s", jsonRes.Stdout)
		}
		assertContains(t, jsonRes.Stdout, `"TERM-20260405-0001"`)
		var rows []map[string]any
		assertNoError(t, json.Unmarshal([]byte(jsonRes.Stdout), &rows))
		for _, row := range rows {
			if row["type"] == "term" && (row["system"] != nil || row["systems"] != nil) {
				t.Fatalf("list output shows Term membership:\n%s", jsonRes.Stdout)
			}
		}

		// --limit truncation hint
		limRes := execCLI(t, repo, "list", "--limit", "1")
		assertExitCode(t, limRes, 0)
		if !strings.Contains(limRes.Stdout, "showing 1 of 4") {
			t.Fatalf("expected truncation hint in stdout:\n%s", limRes.Stdout)
		}
	})

	t.Run("show by ID, canonical name, --path, --color=always, --json, and fuzzy did-you-mean", func(t *testing.T) {
		byID := execCLI(t, repo, "show", "TERM-20260405-0001")
		assertExitCode(t, byID, 0)
		if !strings.Contains(byID.Stdout, "Store") || !strings.Contains(byID.Stdout, "NEXT:") {
			t.Fatalf("unexpected show by ID stdout:\n%s", byID.Stdout)
		}

		byName := execCLI(t, repo, "show", "Frontier")
		assertExitCode(t, byName, 0)
		if !strings.Contains(byName.Stdout, "TERM-20260405-0002") {
			t.Fatalf("unexpected show by name stdout:\n%s", byName.Stdout)
		}

		pathRes := execCLI(t, repo, "show", "Store", "--path")
		assertExitCode(t, pathRes, 0)
		if strings.TrimSpace(pathRes.Stdout) != ".keel/term/TERM-20260405-0001.yaml" {
			t.Fatalf("unexpected --path stdout: %q", pathRes.Stdout)
		}

		colorRes := execCLI(t, repo, "show", "Store", "--color=always")
		assertExitCode(t, colorRes, 0)
		if !strings.Contains(colorRes.Stdout, "\x1b[") {
			t.Fatalf("expected ANSI escape codes with --color=always:\n%q", colorRes.Stdout)
		}

		jsonRes := execCLI(t, repo, "show", "Store", "--json")
		assertExitCode(t, jsonRes, 0)
		if strings.Contains(jsonRes.Stdout, "NEXT:") || !strings.Contains(jsonRes.Stdout, `"name": "Store"`) {
			t.Fatalf("unexpected --json output:\n%s", jsonRes.Stdout)
		}

		var term map[string]any
		assertNoError(t, json.Unmarshal([]byte(jsonRes.Stdout), &term))
		if term["system"] != nil || term["systems"] != nil || strings.Contains(byID.Stdout, "System:") {
			t.Fatalf("show output shows Term membership:\n%s\n%s", jsonRes.Stdout, byID.Stdout)
		}

		missRes := execCLI(t, repo, "show", "TERM-20260405-0009")
		assertExitCode(t, missRes, 1)
		if missRes.Stdout != "" {
			t.Fatalf("expected empty stdout on miss, got: %s", missRes.Stdout)
		}
		if !strings.Contains(missRes.Stderr, "did you mean") || !strings.Contains(missRes.Stderr, "TERM-20260405-0001") {
			t.Fatalf("expected fuzzy suggestion on stderr, got: %s", missRes.Stderr)
		}
	})

	t.Run("search queries FTS5 including term.avoid[] synonyms", func(t *testing.T) {
		res := execCLI(t, repo, "search", "backlog")
		assertExitCode(t, res, 0)
		if res.Stderr != "" {
			t.Fatalf("expected empty stderr, got: %s", res.Stderr)
		}
		if !strings.Contains(res.Stdout, "TERM-20260405-0002") || !strings.Contains(res.Stdout, "Frontier") {
			t.Fatalf("expected search for avoided synonym 'backlog' to return Frontier:\n%s", res.Stdout)
		}
		if !strings.Contains(res.Stdout, "NEXT:") {
			t.Fatalf("expected NEXT: footer in search human mode:\n%s", res.Stdout)
		}

		tsvRes := execCLI(t, repo, "search", "backlog", "--tsv")
		assertExitCode(t, tsvRes, 0)
		lines := strings.Split(strings.TrimSpace(tsvRes.Stdout), "\n")
		if len(lines) != 1 {
			t.Fatalf("expected 1 search --tsv line, got %d:\n%s", len(lines), tsvRes.Stdout)
		}
		cols := strings.Split(lines[0], "\t")
		if len(cols) != 7 {
			t.Fatalf("expected 7 TSV columns, got %d: %q", len(cols), lines[0])
		}
		if cols[0] != "TERM-20260405-0002" || cols[4] != "avoid=backlog" || cols[6] != "Frontier" {
			t.Fatalf("expected avoid=backlog in TSV meta column, got %#v", cols)
		}
	})

	t.Run("deleting or corrupting index.db rebuilds losslessly on next read", func(t *testing.T) {
		indexPath := filepath.Join(repo, ".keel", "index.db")
		if _, err := os.Stat(indexPath); err != nil {
			t.Fatalf("expected index.db to exist: %v", err)
		}

		// Delete index.db
		assertNoError(t, os.Remove(indexPath))
		res := execCLI(t, repo, "search", "vault")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "TERM-20260405-0001") {
			t.Fatalf("expected lossless rebuild after delete:\n%s", res.Stdout)
		}

		// Corrupt index.db with garbage bytes
		assertNoError(t, os.WriteFile(indexPath, []byte("not a valid sqlite database!"), 0o644))
		res2 := execCLI(t, repo, "list", "--tsv")
		assertExitCode(t, res2, 0)
		if !strings.Contains(res2.Stdout, "TERM-20260405-0001") || !strings.Contains(res2.Stdout, "TERM-20260405-0002") {
			t.Fatalf("expected lossless rebuild after corruption:\n%s", res2.Stdout)
		}
	})
}

func TestTSVUncappedByDefault(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	base := time.Date(2026, 4, 6, 9, 0, 0, 0, time.UTC)
	for i := 1; i <= 25; i++ {
		ts := base.Add(time.Duration(i) * time.Minute)
		b := [2]byte{0x40, byte(i)}
		assertExitCode(t, execCLICustom(t, cli.Options{
			WorkDir: repo,
			Clock:   func() time.Time { return ts },
			Rand:    bytes.NewReader(b[:]),
		}, "new", "term", fmt.Sprintf("Concept %02d", i), "-d", "Shared bulkterm definition."), 0)

		issID := createIssueAt(t, repo, ts, [2]byte{0x41, byte(i)}, fmt.Sprintf("Ready task %02d", i), "--kind", "task")
		assertExitCode(t, execCLI(t, repo, "update", issID, "--triage", "ready-for-agent"), 0)
	}

	t.Run("list --tsv returns all rows unless --limit is explicitly set", func(t *testing.T) {
		res := execCLI(t, repo, "list", "--type", "term", "--tsv")
		assertExitCode(t, res, 0)
		lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		if len(lines) != 25 {
			t.Fatalf("expected 25 uncapped list --tsv rows, got %d", len(lines))
		}

		limited := execCLI(t, repo, "list", "--type", "term", "--tsv", "--limit", "5")
		assertExitCode(t, limited, 0)
		limLines := strings.Split(strings.TrimSpace(limited.Stdout), "\n")
		if len(limLines) != 5 {
			t.Fatalf("expected 5 rows with explicit --limit 5, got %d", len(limLines))
		}

		humanAll := execCLI(t, repo, "list", "--type", "term", "--limit", "0")
		assertExitCode(t, humanAll, 0)
		if strings.Contains(humanAll.Stdout, "showing 20 of 25") {
			t.Fatalf("expected --limit 0 to disable truncation:\n%s", humanAll.Stdout)
		}
		if !strings.Contains(humanAll.Stdout, "Concept 25") {
			t.Fatalf("expected Concept 25 in --limit 0 output:\n%s", humanAll.Stdout)
		}
	})

	t.Run("search --tsv returns all matches uncapped", func(t *testing.T) {
		res := execCLI(t, repo, "search", "bulkterm", "--tsv")
		assertExitCode(t, res, 0)
		lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		if len(lines) != 25 {
			t.Fatalf("expected 25 uncapped search --tsv rows, got %d", len(lines))
		}
	})

	t.Run("ready --tsv returns all frontier issues uncapped", func(t *testing.T) {
		res := execCLI(t, repo, "ready", "--tsv")
		assertExitCode(t, res, 0)
		lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		if len(lines) != 25 {
			t.Fatalf("expected 25 uncapped ready --tsv rows, got %d", len(lines))
		}
	})
}
