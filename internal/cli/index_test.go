package cli_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIndexConcurrentReaders(t *testing.T) {
	repo := initSystemRepo(t, "catalog/README.md")
	addSystem(t, repo, "catalog", "catalog")
	for i := 1; i <= 30; i++ {
		mustCLI(t, repo, "new", "term", fmt.Sprintf("Glossary Item %02d", i), "-d", "A catalog entry.")
	}
	commitIndexFixture(t, repo)
	path := filepath.Join(repo, ".keel", "index.db")

	bin := buildKeelCLI(t)
	readers := []indexReader{
		{[]string{"context", "--system", "catalog"}, "Catalog area"},
		{[]string{"list", "--type", "term", "--tsv"}, "\tGlossary Item 30\n"},
		{[]string{"search", "Glossary Item 30"}, "Glossary Item 30"},
	}
	for trial := 1; trial <= 5; trial++ {
		// The previous trial has waited for every child before removing the fixture cache.
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		t.Run(fmt.Sprintf("cold-%d", trial), func(t *testing.T) { runIndexReaders(t, bin, repo, readers) })
		t.Run(fmt.Sprintf("warm-%d", trial), func(t *testing.T) { runIndexReaders(t, bin, repo, readers) })
	}
	t.Run("obsolete", func(t *testing.T) {
		db, err := sql.Open("sqlite", path)
		assertNoError(t, err)
		_, err = db.Exec("PRAGMA user_version = 1")
		closeErr := db.Close()
		assertNoError(t, err)
		assertNoError(t, closeErr)
		runIndexReaders(t, bin, repo, readers)
	})
	assertIndexFixtureUnchanged(t, repo)

	t.Run("stale", func(t *testing.T) {
		// Update opens the Index before saving; the first concurrent readers,
		// not a preliminary search, must sync the changed canonical record.
		mustCLI(t, repo, "update", "catalog", "--summary", "Indexes chartreuse items.")
		commitIndexFixture(t, repo)
		runIndexReaders(t, bin, repo, []indexReader{
			{[]string{"context", "--system", "catalog"}, "Indexes chartreuse items."},
			readers[1],
			{[]string{"search", "chartreuse"}, "Catalog area"},
		})
		assertIndexFixtureUnchanged(t, repo)
	})
}

func TestIndexSyncFailurePreservesCache(t *testing.T) {
	repo := initSystemRepo(t, "catalog/README.md")
	addSystem(t, repo, "catalog", "catalog")
	mustCLI(t, repo, "list", "--tsv")
	cache, err := os.Open(filepath.Join(repo, ".keel", "index.db"))
	assertNoError(t, err)
	t.Cleanup(func() { _ = cache.Close() })
	before, err := cache.Stat()
	assertNoError(t, err)

	bad := filepath.Join(".keel", "term", "TERM-20260405-0001.yaml")
	writeRepoFile(t, repo, bad, "invalid: [yaml\n")
	res := execCLI(t, repo, "list", "--tsv")
	assertExitCode(t, res, 1)
	assertContains(t, res.Stderr, "TERM-20260405-0001.yaml", "yaml:")
	after, err := os.Stat(cache.Name())
	assertNoError(t, err)
	if !os.SameFile(before, after) {
		t.Fatal("sync failure replaced the Index")
	}
	assertNoError(t, os.Remove(filepath.Join(repo, bad)))
	assertContains(t, mustCLI(t, repo, "list", "--tsv"), "Catalog area")
}

func commitIndexFixture(t *testing.T, repo string) {
	t.Helper()
	indexFixtureGit(t, repo, "add", ".keel")
	indexFixtureGit(t, repo, "-c", "user.name=Keel Test", "-c", "user.email=test@example.com", "commit", "-qm", "Snapshot canonical Store")
}

func assertIndexFixtureUnchanged(t *testing.T, repo string) {
	t.Helper()
	if got := indexFixtureGit(t, repo, "status", "--porcelain", "--", ".keel"); got != "" {
		t.Fatalf("reader changed canonical files:\n%s", got)
	}
}

func indexFixtureGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func buildKeelCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "keel")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/keel").CombinedOutput(); err != nil {
		t.Fatalf("build keel: %v\n%s", err, out)
	}
	return bin
}

type indexReader struct {
	args []string
	want string
}

func runIndexReaders(t *testing.T, bin, repo string, readers []indexReader) {
	t.Helper()
	type child struct {
		cmd         *exec.Cmd
		out, stderr bytes.Buffer
		want        string
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var children []*child
	for _, r := range append(readers, readers...) {
		cmd := exec.CommandContext(ctx, bin, r.args...)
		cmd.Dir = repo
		p := &child{cmd: cmd, want: r.want}
		cmd.Stdout, cmd.Stderr = &p.out, &p.stderr
		if err := cmd.Start(); err != nil {
			t.Errorf("start %v: %v", r.args, err)
			continue
		}
		children = append(children, p)
	}
	for _, p := range children {
		if err := p.cmd.Wait(); err != nil || p.stderr.Len() != 0 || !strings.Contains(p.out.String(), p.want) {
			t.Errorf("%v: want success with %q and no diagnostics, got %v\nstdout: %s\nstderr: %s", p.cmd.Args[1:], p.want, err, p.out.String(), p.stderr.String())
		}
	}
}
