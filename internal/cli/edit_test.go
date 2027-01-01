package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/favetelinguis/keel/internal/cli"
)

func writeFakeEditor(t *testing.T, dir, name, script string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	content := "#!/bin/sh\nset -e\n" + script + "\n"
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		t.Fatalf("write fake editor: %v", err)
	}
	return p
}

func extractCreatedID(t *testing.T, stdout, prefix string) string {
	t.Helper()
	re := regexp.MustCompile(strings.ToUpper(prefix) + `-[0-9]{8}-[0-9a-z]+`)
	id := re.FindString(stdout)
	if id == "" {
		t.Fatalf("could not find %s ID in stdout:\n%s", prefix, stdout)
	}
	return id
}

func TestEditHappyPathAllEntities(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	// Create one of each entity.
	termRes := execCLI(t, dir, "new", "term", "Ledger", "-d", "Original term definition.")
	assertExitCode(t, termRes, 0)
	termID := extractCreatedID(t, termRes.Stdout, "term")

	issueRes := execCLI(t, dir, "new", "issue", "Original issue title", "--kind", "task")
	assertExitCode(t, issueRes, 0)
	issueID := extractCreatedID(t, issueRes.Stdout, "ISS")

	adrRes := execCLI(t, dir, "new", "adr", "Original ADR title", "-d", "Original decision rationale.")
	assertExitCode(t, adrRes, 0)
	adrID := extractCreatedID(t, adrRes.Stdout, "adr")

	mustCLI(t, dir, "new", "system", "Ledger Core", "--summary", "Owns ledger records.")
	reqRes := execCLI(t, dir, "new", "req", "--system", "ledger-core", "Original req title", "--summary", "Original summary.")
	assertExitCode(t, reqRes, 0)
	reqID := extractCreatedID(t, reqRes.Stdout, "req")

	scriptDir := t.TempDir()

	tests := []struct {
		name      string
		id        string
		sedExpr   string
		wantInOut string
	}{
		{
			name:      "term",
			id:        termID,
			sedExpr:   `s/Original term definition\./Updated term definition./g`,
			wantInOut: "Updated term definition.",
		},
		{
			name:      "issue",
			id:        issueID,
			sedExpr:   `s/Original issue title/Updated issue title/g`,
			wantInOut: "Updated issue title",
		},
		{
			name:      "draft adr",
			id:        adrID,
			sedExpr:   `s/Original decision rationale\./Updated decision rationale./g`,
			wantInOut: "Updated decision rationale.",
		},
		{
			name:      "req",
			id:        reqID,
			sedExpr:   `s/Original summary\./Updated summary./g`,
			wantInOut: "Updated summary.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			editor := writeFakeEditor(t, scriptDir, "edit-"+strings.ReplaceAll(tc.name, " ", "-")+".sh",
				`sed -i.bak '`+tc.sedExpr+`' "$1"`)
			env := append(os.Environ(), "EDITOR="+editor)

			res := execCLIWithEnv(t, dir, env, "edit", tc.id)
			assertExitCode(t, res, 0)

			showRes := execCLI(t, dir, "show", tc.id)
			assertExitCode(t, showRes, 0)
			if !strings.Contains(showRes.Stdout, tc.wantInOut) {
				t.Fatalf("expected %q in show output, got:\n%s", tc.wantInOut, showRes.Stdout)
			}
		})
	}
}

func TestEditRefusesAcceptedADRUpfront(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	adrRes := execCLI(t, dir, "new", "adr", "Immutable Decision", "-d", "We choose pure Go.")
	assertExitCode(t, adrRes, 0)
	adrID := extractCreatedID(t, adrRes.Stdout, "adr")

	assertExitCode(t, execCLI(t, dir, "update", adrID, "--accept"), 0)

	scriptDir := t.TempDir()
	marker := filepath.Join(scriptDir, "editor-was-called")
	editor := writeFakeEditor(t, scriptDir, "marker.sh", `touch "`+marker+`"`)
	env := append(os.Environ(), "EDITOR="+editor)

	res := execCLIWithEnv(t, dir, env, "edit", adrID)
	assertExitCode(t, res, 1)
	if !strings.Contains(res.Stderr, "supersedes") {
		t.Fatalf("expected supersedes hint in stderr, got:\n%s", res.Stderr)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("expected $EDITOR not to be invoked for accepted ADR")
	}
}

func TestEditInvalidYAMLAbortsNonInteractiveWithoutModifyingStore(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	termRes := execCLI(t, dir, "new", "term", "Ledger", "-d", "Original term definition.")
	assertExitCode(t, termRes, 0)
	termID := extractCreatedID(t, termRes.Stdout, "term")

	pathRes := execCLI(t, dir, "show", termID, "--path")
	assertExitCode(t, pathRes, 0)
	yamlPath := filepath.Join(dir, strings.TrimSpace(pathRes.Stdout))
	beforeBytes, err := os.ReadFile(yamlPath)
	assertNoError(t, err)

	scriptDir := t.TempDir()
	// Write a definition exceeding the 280-char brevity cap.
	longDef := strings.Repeat("x", 300)
	editor := writeFakeEditor(t, scriptDir, "bad-cap.sh",
		`sed -i.bak 's/Original term definition\./`+longDef+`/g' "$1"`)
	env := append(os.Environ(), "EDITOR="+editor)

	// Non-interactive (empty stdin) should abort cleanly without modifying the Store.
	res := execCLIWithEnv(t, dir, env, "edit", termID)
	assertExitCode(t, res, 1)
	if !strings.Contains(res.Stderr, "validation error:") {
		t.Fatalf("expected validation diagnostics in stderr, got:\n%s", res.Stderr)
	}

	afterBytes, err := os.ReadFile(yamlPath)
	assertNoError(t, err)
	if string(beforeBytes) != string(afterBytes) {
		t.Fatalf("expected store file to remain unmodified on validation failure")
	}
}

func TestEditInteractiveReEditLoop(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	termRes := execCLI(t, dir, "new", "term", "Ledger", "-d", "Original term definition.")
	assertExitCode(t, termRes, 0)
	termID := extractCreatedID(t, termRes.Stdout, "term")

	scriptDir := t.TempDir()
	counterFile := filepath.Join(scriptDir, "count")
	// First invocation writes invalid YAML syntax; second invocation fixes it.
	editor := writeFakeEditor(t, scriptDir, "retry-editor.sh", `
if [ ! -f "`+counterFile+`" ]; then
  touch "`+counterFile+`"
  printf "invalid: [unterminated\n" > "$1"
else
  cat <<'EOF' > "$1"
id: `+termID+`
type: term
name: Ledger
definition: Fixed definition after re-edit.
EOF
fi
`)
	env := append(os.Environ(), "EDITOR="+editor)

	res := execCLICustom(t, cli.Options{
		Stdin:   strings.NewReader("e\n"),
		WorkDir: dir,
		Env:     env,
	}, "edit", termID)
	assertExitCode(t, res, 0)
	if !strings.Contains(res.Stderr, "validation error:") || !strings.Contains(res.Stderr, "Re-edit or abort?") {
		t.Fatalf("expected validation error and prompt in stderr, got:\n%s", res.Stderr)
	}

	showRes := execCLI(t, dir, "show", termID)
	assertExitCode(t, showRes, 0)
	if !strings.Contains(showRes.Stdout, "Fixed definition after re-edit.") {
		t.Fatalf("expected fixed definition in show output, got:\n%s", showRes.Stdout)
	}
}

func TestNewEditAllEntities(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)
	mustCLI(t, dir, "new", "system", "Core", "--summary", "Owns the core rules.")

	scriptDir := t.TempDir()

	tests := []struct {
		entityType string
		prefix     string
		sedExpr    string
		wantInShow string
	}{
		{
			entityType: "term",
			prefix:     "TERM",
			sedExpr:    `s/Example Term/Edited Term/g`,
			wantInShow: "Edited Term",
		},
		{
			entityType: "issue",
			prefix:     "ISS",
			sedExpr:    `s/Example issue title/Edited issue title/g`,
			wantInShow: "Edited issue title",
		},
		{
			entityType: "adr",
			prefix:     "ADR",
			sedExpr:    `s/Example Architectural Decision/Edited ADR Title/g`,
			wantInShow: "Edited ADR Title",
		},
		{
			entityType: "req",
			prefix:     "REQ",
			sedExpr:    `s/Example requirement title/Edited Req Title/g`,
			wantInShow: "Edited Req Title",
		},
	}

	for _, tc := range tests {
		t.Run(tc.entityType, func(t *testing.T) {
			editor := writeFakeEditor(t, scriptDir, "new-"+tc.entityType+".sh",
				`sed -i.bak '`+tc.sedExpr+`' "$1"`)
			env := append(os.Environ(), "EDITOR="+editor)

			args := []string{"new", tc.entityType, "--edit"}
			if tc.entityType == "req" {
				args = append(args, "--system", "core")
			}
			res := execCLIWithEnv(t, dir, env, args...)
			assertExitCode(t, res, 0)

			id := extractCreatedID(t, res.Stdout, tc.prefix)
			showRes := execCLI(t, dir, "show", id)
			assertExitCode(t, showRes, 0)
			if !strings.Contains(showRes.Stdout, tc.wantInShow) {
				t.Fatalf("expected %q in show output, got:\n%s", tc.wantInShow, showRes.Stdout)
			}
		})
	}
}

func TestNewEditUnchangedCancelsCleanly(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	scriptDir := t.TempDir()
	editor := writeFakeEditor(t, scriptDir, "noop.sh", `true`)
	env := append(os.Environ(), "EDITOR="+editor)

	res := execCLIWithEnv(t, dir, env, "new", "term", "--edit")
	assertExitCode(t, res, 0)

	listRes := execCLI(t, dir, "list", "--type", "term", "--tsv")
	assertExitCode(t, listRes, 0)
	if strings.TrimSpace(listRes.Stdout) != "" {
		t.Fatalf("expected no term created when editor made no changes, got:\n%s", listRes.Stdout)
	}
}

func TestFzfCompositionPrimitivesAllEntities(t *testing.T) {
	dir := initGitRepo(t)
	assertExitCode(t, execCLI(t, dir, "init"), 0)

	termRes := execCLI(t, dir, "new", "term", "Ledger", "-d", "Append-only record.")
	assertExitCode(t, termRes, 0)
	termID := extractCreatedID(t, termRes.Stdout, "TERM")

	issueRes := execCLI(t, dir, "new", "issue", "Implement ledger", "--kind", "feature")
	assertExitCode(t, issueRes, 0)
	issueID := extractCreatedID(t, issueRes.Stdout, "ISS")

	adrRes := execCLI(t, dir, "new", "adr", "Use append-only ledger", "-d", "Ensures auditability.")
	assertExitCode(t, adrRes, 0)
	adrID := extractCreatedID(t, adrRes.Stdout, "ADR")

	mustCLI(t, dir, "new", "system", "Ledger Core", "--summary", "Owns ledger records.")
	reqRes := execCLI(t, dir, "new", "req", "--system", "ledger-core", "Ledger append flow", "--summary", "All writes append.")
	assertExitCode(t, reqRes, 0)
	reqID := extractCreatedID(t, reqRes.Stdout, "REQ")

	// 1. Verify stable 7-column TSV output (id\ttype\tkind\tstatus\tmeta\tsystem\ttitle) with no NEXT: footer.
	tsvRes := execCLI(t, dir, "list", "--tsv")
	assertExitCode(t, tsvRes, 0)
	if strings.Contains(tsvRes.Stdout, "NEXT:") {
		t.Fatalf("expected no NEXT: footer in --tsv output, got:\n%s", tsvRes.Stdout)
	}

	lines := strings.Split(strings.TrimSpace(tsvRes.Stdout), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 TSV rows, got %d:\n%s", len(lines), tsvRes.Stdout)
	}

	seen := map[string]string{}
	seenKind := map[string]string{}
	for _, line := range lines {
		cols := strings.Split(line, "\t")
		if len(cols) != 7 {
			t.Fatalf("expected 7 TSV columns (id\\ttype\\tkind\\tstatus\\tmeta\\tsystem\\ttitle), got %d in %q", len(cols), line)
		}
		seen[cols[0]] = cols[1]
		seenKind[cols[0]] = cols[2]
	}
	if seenKind[issueID] != "feature" {
		t.Fatalf("TSV row for %s has kind %q, want %q", issueID, seenKind[issueID], "feature")
	}

	expectedTypes := map[string]string{
		termID:  "term",
		issueID: "issue",
		adrID:   "adr",
		reqID:   "req",
	}
	for id, wantType := range expectedTypes {
		if seen[id] != wantType {
			t.Fatalf("TSV row for %s has type %q, want %q", id, seen[id], wantType)
		}

		// 2. Verify `keel show <id> --color=always` preview formatting includes ANSI color codes.
		previewRes := execCLI(t, dir, "show", id, "--color=always")
		assertExitCode(t, previewRes, 0)
		if !strings.Contains(previewRes.Stdout, "\x1b[") {
			t.Fatalf("expected ANSI color codes in `show %s --color=always`, got:\n%s", id, previewRes.Stdout)
		}
		if !strings.Contains(previewRes.Stdout, id) {
			t.Fatalf("expected ID %s in preview output, got:\n%s", id, previewRes.Stdout)
		}

		// 3. Verify `keel show <id> --path` returns the exact existing YAML path.
		pathRes := execCLI(t, dir, "show", id, "--path")
		assertExitCode(t, pathRes, 0)
		relPath := strings.TrimSpace(pathRes.Stdout)
		if !strings.HasSuffix(relPath, ".yaml") {
			t.Fatalf("expected .yaml path for %s, got %q", id, relPath)
		}
		if _, err := os.Stat(filepath.Join(dir, relPath)); err != nil {
			t.Fatalf("expected file at %s to exist: %v", relPath, err)
		}
	}
}
