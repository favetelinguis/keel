package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/favetelinguis/keel/internal/cli"
)

func TestNewADRTemplate(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	res := execCLI(t, repo, "new", "adr", "--template")
	assertExitCode(t, res, 0)
	if res.Stderr != "" {
		t.Fatalf("expected empty stderr, got: %s", res.Stderr)
	}

	var doc map[string]any
	if err := yaml.Unmarshal([]byte(res.Stdout), &doc); err != nil {
		t.Fatalf("template output is not valid YAML: %v\n%s", err, res.Stdout)
	}
	if doc["type"] != "adr" {
		t.Fatalf("expected type=adr, got %v", doc["type"])
	}
	if doc["status"] != "draft" {
		t.Fatalf("expected status=draft, got %v", doc["status"])
	}

	adrDir := filepath.Join(repo, ".keel", "adr")
	if _, err := os.Stat(adrDir); err == nil {
		entries, _ := os.ReadDir(adrDir)
		if len(entries) > 0 {
			t.Fatalf("expected no files in .keel/adr/, found %d", len(entries))
		}
	}
}

func TestNewADRCreateAndApply(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	cfgPath := filepath.Join(repo, ".keel", "config.yaml")
	assertNoError(t, os.WriteFile(cfgPath, []byte("default_branch: main\nsystems:\n  - core\n  - cli\n"), 0o644))

	t.Run("new adr creates draft canonical YAML with creation-time ID", func(t *testing.T) {
		res := execCLICustom(t, cli.Options{
			WorkDir: repo,
			Clock:   func() time.Time { return time.Date(2026, 4, 5, 14, 30, 0, 0, time.UTC) },
			Rand:    bytes.NewReader([]byte{0xab, 0xcd}),
		}, "new", "adr", "Use Pure-Go SQLite",
			"--decision", "Use modernc.org/sqlite so builds stay CGO_ENABLED=0.",
			"--system", "core",
			"--option", "mattn/go-sqlite3:Requires CGO and C compiler",
			"--consequence", "Single static binary across platforms",
			"--source", "https://pkg.go.dev/modernc.org/sqlite|Pure Go SQLite driver",
		)
		assertExitCode(t, res, 0)
		if res.Stderr != "" {
			t.Fatalf("expected empty stderr, got: %s", res.Stderr)
		}
		if !strings.Contains(res.Stdout, "ADR-20260405-abcd") {
			t.Fatalf("expected ID ADR-20260405-abcd in stdout:\n%s", res.Stdout)
		}

		yamlPath := filepath.Join(repo, ".keel", "adr", "ADR-20260405-abcd.yaml")
		data, err := os.ReadFile(yamlPath)
		assertNoError(t, err)

		var parsed struct {
			ID       string `yaml:"id"`
			Type     string `yaml:"type"`
			Title    string `yaml:"title"`
			Status   string `yaml:"status"`
			System   string `yaml:"system"`
			Decision string `yaml:"decision"`
			Options  []struct {
				Name      string `yaml:"name"`
				Rationale string `yaml:"rationale"`
			} `yaml:"options"`
			Consequences []string `yaml:"consequences"`
			Sources      []struct {
				URL  string `yaml:"url"`
				Note string `yaml:"note"`
			} `yaml:"sources"`
			Seal      string `yaml:"seal"`
			CreatedAt string `yaml:"created_at"`
			UpdatedAt string `yaml:"updated_at"`
		}
		assertNoError(t, yaml.Unmarshal(data, &parsed))
		if !regexp.MustCompile(`^ADR-\d{8}-[0-9a-f]{4}$`).MatchString(parsed.ID) {
			t.Fatalf("invalid ID format: %s", parsed.ID)
		}
		if parsed.Type != "adr" || parsed.Status != "draft" || parsed.Title != "Use Pure-Go SQLite" || parsed.System != "core" {
			t.Fatalf("unexpected parsed adr: %+v", parsed)
		}
		if len(parsed.Options) != 1 || parsed.Options[0].Name != "mattn/go-sqlite3" || parsed.Options[0].Rationale != "Requires CGO and C compiler" {
			t.Fatalf("unexpected options: %+v", parsed.Options)
		}
		if len(parsed.Consequences) != 1 || parsed.Consequences[0] != "Single static binary across platforms" {
			t.Fatalf("unexpected consequences: %+v", parsed.Consequences)
		}
		if len(parsed.Sources) != 1 || parsed.Sources[0].URL != "https://pkg.go.dev/modernc.org/sqlite" || parsed.Sources[0].Note != "Pure Go SQLite driver" {
			t.Fatalf("unexpected sources: %+v", parsed.Sources)
		}
		if parsed.Seal != "" {
			t.Fatalf("draft ADR must not have seal, got %q", parsed.Seal)
		}
	})

	t.Run("enforces decision 1200 char cap", func(t *testing.T) {
		longDec := strings.Repeat("a", 1201)
		res := execCLI(t, repo, "new", "adr", "TooLong", "--decision", longDec)
		assertExitCode(t, res, 1)
		if !strings.Contains(res.Stderr, "1200") {
			t.Fatalf("expected 1200 char cap error on stderr, got: %s", res.Stderr)
		}
	})

	t.Run("apply -f - creates draft ADR from YAML stdin", func(t *testing.T) {
		input := `type: adr
title: Two-Layer ADR Immutability
system: core
decision: Seal accepted ADRs with SHA-256 and verify against Git base ref.
options:
  - name: Mutable status headers
    rationale: Forces editing historical files on supersession.
consequences:
  - Accepted ADR files never change.
supersedes:
  - ADR-20260405-abcd
sources:
  - url: https://adr.github.io/
    note: ADR background
`
		res := execCLICustom(t, cli.Options{
			Stdin:   strings.NewReader(input),
			WorkDir: repo,
			Clock:   func() time.Time { return time.Date(2026, 4, 6, 9, 0, 0, 0, time.UTC) },
			Rand:    bytes.NewReader([]byte{0x12, 0x34}),
		}, "apply", "-f", "-")
		assertExitCode(t, res, 0)
		if !strings.Contains(res.Stdout, "Created adr ADR-20260406-1234") {
			t.Fatalf("unexpected stdout:\n%s", res.Stdout)
		}

		data, err := os.ReadFile(filepath.Join(repo, ".keel", "adr", "ADR-20260406-1234.yaml"))
		assertNoError(t, err)
		if !strings.Contains(string(data), "status: draft") || !strings.Contains(string(data), "ADR-20260405-abcd") {
			t.Fatalf("unexpected applied YAML:\n%s", string(data))
		}
	})
}

func TestADRDraftUpdateAcceptAndImmutability(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	createRes := execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0xaa, 0xbb}),
	}, "new", "adr", "Initial Draft Title", "--decision", "Initial decision.")
	assertExitCode(t, createRes, 0)

	const id = "ADR-20260405-aabb"
	adrPath := filepath.Join(repo, ".keel", "adr", id+".yaml")

	t.Run("draft ADR can be updated via update and apply", func(t *testing.T) {
		updRes := execCLICustom(t, cli.Options{
			WorkDir: repo,
			Clock:   func() time.Time { return time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC) },
		}, "update", id, "--title", "Refined Title", "--decision", "Refined decision rationale.")
		assertExitCode(t, updRes, 0)

		applyInput := `id: ADR-20260405-aabb
type: adr
title: Final Draft Title
status: draft
decision: Final draft decision rationale.
consequences:
  - Fast local queries
`
		appRes := execCLICustom(t, cli.Options{
			Stdin:   strings.NewReader(applyInput),
			WorkDir: repo,
			Clock:   func() time.Time { return time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC) },
		}, "apply", "-f", "-")
		assertExitCode(t, appRes, 0)

		data, err := os.ReadFile(adrPath)
		assertNoError(t, err)
		if !strings.Contains(string(data), "Final Draft Title") || !strings.Contains(string(data), "Fast local queries") {
			t.Fatalf("expected updated draft content, got:\n%s", string(data))
		}
	})

	t.Run("update --accept transitions to accepted, stamps accepted_at, and embeds valid sha256 seal", func(t *testing.T) {
		accTime := time.Date(2026, 4, 5, 15, 0, 0, 0, time.UTC)
		res := execCLICustom(t, cli.Options{
			WorkDir: repo,
			Clock:   func() time.Time { return accTime },
		}, "update", id, "--accept")
		assertExitCode(t, res, 0)
		if res.Stderr != "" {
			t.Fatalf("expected empty stderr, got: %s", res.Stderr)
		}

		raw, err := os.ReadFile(adrPath)
		assertNoError(t, err)

		var parsed struct {
			Status     string `yaml:"status"`
			AcceptedAt string `yaml:"accepted_at"`
			Seal       string `yaml:"seal"`
		}
		assertNoError(t, yaml.Unmarshal(raw, &parsed))
		if parsed.Status != "accepted" {
			t.Fatalf("status = %q, want accepted", parsed.Status)
		}
		if parsed.AcceptedAt != accTime.Format(time.RFC3339) {
			t.Fatalf("accepted_at = %q, want %q", parsed.AcceptedAt, accTime.Format(time.RFC3339))
		}
		if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(parsed.Seal) {
			t.Fatalf("invalid seal format: %q", parsed.Seal)
		}

		// Independently verify seal by removing the seal line from canonical YAML and hashing.
		var lines []string
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "seal: ") {
				continue
			}
			lines = append(lines, line)
		}
		withoutSeal := []byte(strings.Join(lines, "\n"))
		sum := sha256.Sum256(withoutSeal)
		wantSeal := "sha256:" + hex.EncodeToString(sum[:])
		if parsed.Seal != wantSeal {
			t.Fatalf("seal mismatch: got %s, want %s\nYAML without seal:\n%s", parsed.Seal, wantSeal, string(withoutSeal))
		}
	})

	t.Run("mutations to accepted ADR via update or apply are refused with self-correcting hint", func(t *testing.T) {
		before, err := os.ReadFile(adrPath)
		assertNoError(t, err)

		updRes := execCLI(t, repo, "update", id, "--decision", "Tampered decision.")
		assertExitCode(t, updRes, 1)
		if !strings.Contains(updRes.Stderr, "supersedes: ["+id+"]") {
			t.Fatalf("expected self-correcting supersedes hint on stderr, got:\n%s", updRes.Stderr)
		}

		reAcceptRes := execCLI(t, repo, "update", id, "--accept")
		assertExitCode(t, reAcceptRes, 1)
		if !strings.Contains(reAcceptRes.Stderr, "supersedes: ["+id+"]") {
			t.Fatalf("expected self-correcting supersedes hint on stderr, got:\n%s", reAcceptRes.Stderr)
		}

		applyInput := `id: ADR-20260405-aabb
type: adr
title: Tampered
status: draft
decision: Tampered via apply.
`
		appRes := execCLIWithInput(t, repo, strings.NewReader(applyInput), "apply", "-f", "-")
		assertExitCode(t, appRes, 1)
		if !strings.Contains(appRes.Stderr, "supersedes: ["+id+"]") {
			t.Fatalf("expected self-correcting supersedes hint on stderr, got:\n%s", appRes.Stderr)
		}

		after, err := os.ReadFile(adrPath)
		assertNoError(t, err)
		if !bytes.Equal(before, after) {
			t.Fatalf("accepted ADR file was modified!\nbefore:\n%s\nafter:\n%s", string(before), string(after))
		}
	})
}

func TestADRSupersessionIndexListAndShow(t *testing.T) {
	repo := initGitRepo(t)
	assertExitCode(t, execCLI(t, repo, "init"), 0)

	// Create and accept ADR1.
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0x00, 0x01}),
	}, "new", "adr", "Use JSON Files", "--decision", "Store records as JSON."), 0)

	const adr1ID = "ADR-20260405-0001"
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC) },
	}, "update", adr1ID, "--accept"), 0)

	adr1Path := filepath.Join(repo, ".keel", "adr", adr1ID+".yaml")
	adr1Before, err := os.ReadFile(adr1Path)
	assertNoError(t, err)

	// Create and accept ADR2 superseding ADR1.
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 6, 10, 0, 0, 0, time.UTC) },
		Rand:    bytes.NewReader([]byte{0x00, 0x02}),
	}, "new", "adr", "Use Canonical YAML", "--decision", "Store records as canonical YAML.", "--supersedes", adr1ID), 0)

	const adr2ID = "ADR-20260406-0002"
	assertExitCode(t, execCLICustom(t, cli.Options{
		WorkDir: repo,
		Clock:   func() time.Time { return time.Date(2026, 4, 6, 11, 0, 0, 0, time.UTC) },
	}, "update", adr2ID, "--accept"), 0)

	// ADR1 file on disk must be untouched.
	adr1After, err := os.ReadFile(adr1Path)
	assertNoError(t, err)
	if !bytes.Equal(adr1Before, adr1After) {
		t.Fatalf("ADR1 file was modified on supersession")
	}

	t.Run("keel list shows both accepted and effective superseded state", func(t *testing.T) {
		human := execCLI(t, repo, "list", "--type", "adr")
		assertExitCode(t, human, 0)
		if !strings.Contains(human.Stdout, adr1ID) || !strings.Contains(human.Stdout, "accepted") || !strings.Contains(human.Stdout, "superseded") {
			t.Fatalf("expected accepted and superseded state in human list:\n%s", human.Stdout)
		}

		tsv := execCLI(t, repo, "list", "--type", "adr", "--tsv")
		assertExitCode(t, tsv, 0)
		if !strings.Contains(tsv.Stdout, adr1ID+"\tadr\t\taccepted\tsuperseded_by="+adr2ID) {
			t.Fatalf("expected TSV meta superseded_by=%s for %s, got:\n%s", adr2ID, adr1ID, tsv.Stdout)
		}

		js := execCLI(t, repo, "list", "--type", "adr", "--json")
		assertExitCode(t, js, 0)
		var rows []struct {
			ID           string   `json:"id"`
			Status       string   `json:"status"`
			SupersededBy []string `json:"superseded_by"`
		}
		assertNoError(t, json.Unmarshal([]byte(js.Stdout), &rows))
		if len(rows) != 2 {
			t.Fatalf("expected 2 ADR rows, got %d", len(rows))
		}
		if rows[0].ID != adr1ID || rows[0].Status != "accepted" || len(rows[0].SupersededBy) != 1 || rows[0].SupersededBy[0] != adr2ID {
			t.Fatalf("unexpected ADR1 row: %+v", rows[0])
		}
		if rows[1].ID != adr2ID || rows[1].Status != "accepted" || len(rows[1].SupersededBy) != 0 {
			t.Fatalf("unexpected ADR2 row: %+v", rows[1])
		}
	})

	t.Run("keel show displays accepted and effective superseded state", func(t *testing.T) {
		show1 := execCLI(t, repo, "show", adr1ID)
		assertExitCode(t, show1, 0)
		for _, want := range []string{adr1ID, "Use JSON Files", "accepted", "superseded", adr2ID, "sha256:"} {
			if !strings.Contains(show1.Stdout, want) {
				t.Fatalf("expected %q in show output:\n%s", want, show1.Stdout)
			}
		}

		show1JSON := execCLI(t, repo, "show", adr1ID, "--json")
		assertExitCode(t, show1JSON, 0)
		var view struct {
			ID              string   `json:"id"`
			Status          string   `json:"status"`
			EffectiveStatus string   `json:"effective_status"`
			SupersededBy    []string `json:"superseded_by"`
		}
		assertNoError(t, json.Unmarshal([]byte(show1JSON.Stdout), &view))
		if view.Status != "accepted" || view.EffectiveStatus != "superseded" || len(view.SupersededBy) != 1 || view.SupersededBy[0] != adr2ID {
			t.Fatalf("unexpected show --json view: %+v", view)
		}

		show2 := execCLI(t, repo, "show", adr2ID)
		assertExitCode(t, show2, 0)
		if !strings.Contains(show2.Stdout, "Supersedes:") || !strings.Contains(show2.Stdout, adr1ID) {
			t.Fatalf("expected Supersedes %s in ADR2 show output:\n%s", adr1ID, show2.Stdout)
		}
	})
}
