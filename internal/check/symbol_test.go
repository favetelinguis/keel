package check_test

import (
	"testing"

	"github.com/favetelinguis/keel/internal/check"
)

func TestMatchSymbol(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		content string
		symbol  string
		want    bool
	}{
		// Go
		{
			name:    "go top-level function",
			path:    "internal/index/index.go",
			content: "package index\n\nfunc Open(st *store.Store) (*Index, error) {\n\treturn nil, nil\n}\n",
			symbol:  "Open",
			want:    true,
		},
		{
			name:    "go method with pointer receiver",
			path:    "internal/index/index.go",
			content: "package index\n\nfunc (idx *Index) Sync() error {\n\treturn nil\n}\n",
			symbol:  "Sync",
			want:    true,
		},
		{
			name:    "go type struct",
			path:    "internal/model/req.go",
			content: "package model\n\ntype Requirement struct {\n\tID string\n}\n",
			symbol:  "Requirement",
			want:    true,
		},
		{
			name:    "go const and var",
			path:    "internal/model/req.go",
			content: "package model\n\nconst MaxReqSummaryChars = 400\nvar ErrNotFound = errors.New(\"not found\")\n",
			symbol:  "MaxReqSummaryChars",
			want:    true,
		},
		{
			name:    "go does not match call site or comment",
			path:    "internal/index/caller.go",
			content: "package index\n\n// Sync is called here\nfunc Run() { idx.Sync() }\n",
			symbol:  "Sync",
			want:    false,
		},

		// Rust
		{
			name:    "rust pub async fn",
			path:    "src/lib.rs",
			content: "pub async fn rebuild_index(path: &Path) -> Result<()> {\n    Ok(())\n}\n",
			symbol:  "rebuild_index",
			want:    true,
		},
		{
			name:    "rust struct and trait",
			path:    "src/model.rs",
			content: "pub struct Store {\n    root: PathBuf,\n}\npub trait Indexer {}\n",
			symbol:  "Store",
			want:    true,
		},
		{
			name:    "rust macro_rules",
			path:    "src/macros.rs",
			content: "macro_rules! keel_err {\n    () => {};\n}\n",
			symbol:  "keel_err",
			want:    true,
		},
		{
			name:    "rust missing symbol",
			path:    "src/lib.rs",
			content: "// rebuild_index()\nfn other() { rebuild_index(); }\n",
			symbol:  "rebuild_index",
			want:    false,
		},

		// TypeScript / JavaScript
		{
			name:    "ts exported async function",
			path:    "web/api.ts",
			content: "export async function fetchPacket(id: string): Promise<Packet> {\n  return {};\n}\n",
			symbol:  "fetchPacket",
			want:    true,
		},
		{
			name:    "ts interface and type",
			path:    "web/types.tsx",
			content: "export interface ContextPacket {\n  budget: number;\n}\nexport type EntityKind = 'req' | 'adr';\n",
			symbol:  "ContextPacket",
			want:    true,
		},
		{
			name:    "js const arrow function",
			path:    "scripts/build.mjs",
			content: "export const formatRow = (row) => row.id;\n",
			symbol:  "formatRow",
			want:    true,
		},
		{
			name:    "ts class",
			path:    "web/store.ts",
			content: "export default class LocalStore {\n  load() {}\n}\n",
			symbol:  "LocalStore",
			want:    true,
		},
		{
			name:    "ts does not match call site",
			path:    "web/caller.ts",
			content: "fetchPacket('REQ-1');\n",
			symbol:  "fetchPacket",
			want:    false,
		},

		// Python
		{
			name:    "python async def",
			path:    "tools/sync.py",
			content: "async def sync_store(root: str) -> None:\n    pass\n",
			symbol:  "sync_store",
			want:    true,
		},
		{
			name:    "python class",
			path:    "tools/models.py",
			content: "class RequirementValidator:\n    pass\n",
			symbol:  "RequirementValidator",
			want:    true,
		},
		{
			name:    "python missing symbol",
			path:    "tools/caller.py",
			content: "# sync_store\nresult = sync_store('.')\n",
			symbol:  "sync_store",
			want:    false,
		},

		// Kotlin / Java
		{
			name:    "kotlin suspend fun",
			path:    "src/Main.kt",
			content: "class Indexer {\n    suspend fun rebuildIndex(path: String): Unit {}\n}\n",
			symbol:  "rebuildIndex",
			want:    true,
		},
		{
			name:    "java class and method",
			path:    "src/Store.java",
			content: "public final class YamlStore {\n    public static String computeSeal(byte[] data) { return \"\"; }\n}\n",
			symbol:  "computeSeal",
			want:    true,
		},
		{
			name:    "java missing symbol",
			path:    "src/Caller.java",
			content: "public class Caller { void run() { YamlStore.computeSeal(null); } }\n",
			symbol:  "computeSeal",
			want:    false,
		},

		// SQL
		{
			name:    "sql create table if not exists",
			path:    "migrations/001_init.sql",
			content: "CREATE TABLE IF NOT EXISTS entities_fts (\n  id TEXT\n);\n",
			symbol:  "entities_fts",
			want:    true,
		},
		{
			name:    "sql create or replace function",
			path:    "migrations/002_fn.sql",
			content: "CREATE OR REPLACE FUNCTION public.refresh_index() RETURNS void AS $$ $$ LANGUAGE sql;\n",
			symbol:  "refresh_index",
			want:    true,
		},
		{
			name:    "sql does not match select",
			path:    "queries/list.sql",
			content: "SELECT * FROM entities_fts;\n",
			symbol:  "entities_fts",
			want:    false,
		},

		// Bash
		{
			name:    "bash posix function",
			path:    "scripts/check.sh",
			content: "#!/usr/bin/env bash\nrun_checks() {\n  echo ok\n}\n",
			symbol:  "run_checks",
			want:    true,
		},
		{
			name:    "bash function keyword",
			path:    "scripts/deploy.bash",
			content: "function deploy_release {\n  true\n}\n",
			symbol:  "deploy_release",
			want:    true,
		},
		{
			name:    "bash does not match invocation",
			path:    "scripts/caller.sh",
			content: "run_checks --fast\n",
			symbol:  "run_checks",
			want:    false,
		},

		// Unknown extension fallback (word-boundary token match)
		{
			name:    "unknown extension matches word boundary",
			path:    "config/schema.graphql",
			content: "type Requirement {\n  id: ID!\n}\n",
			symbol:  "Requirement",
			want:    true,
		},
		{
			name:    "unknown extension rejects partial token",
			path:    "config/notes.txt",
			content: "MyRequirementName is here\n",
			symbol:  "Requirement",
			want:    false,
		},
		{
			name:    "empty symbol returns false",
			path:    "internal/index/index.go",
			content: "package index\n",
			symbol:  "",
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := check.MatchSymbol(tc.path, []byte(tc.content), tc.symbol)
			if got != tc.want {
				t.Fatalf("MatchSymbol(%q, %q) = %v, want %v", tc.path, tc.symbol, got, tc.want)
			}
		})
	}
}
