package index

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/favetelinguis/keel/internal/model"
	"github.com/favetelinguis/keel/internal/store"
)

const schemaVersion = 7

const schemaSQL = `
CREATE TABLE IF NOT EXISTS file_state (
	path TEXT PRIMARY KEY,
	mtime_ns INTEGER NOT NULL,
	sha256 TEXT NOT NULL,
	entity_id TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS entities (
	id TEXT PRIMARY KEY,
	type TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT '',
	triage TEXT NOT NULL DEFAULT '',
	meta TEXT NOT NULL DEFAULT '',
	system TEXT NOT NULL DEFAULT '',
	systems TEXT NOT NULL DEFAULT '[]',
	parent TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL,
	body TEXT NOT NULL DEFAULT '',
	avoid TEXT NOT NULL DEFAULT '',
	yaml_path TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS entity_labels (
	entity_id TEXT NOT NULL,
	label TEXT NOT NULL,
	PRIMARY KEY (entity_id, label)
);

CREATE TABLE IF NOT EXISTS adr_supersedes (
	adr_id TEXT NOT NULL,
	supersedes_id TEXT NOT NULL,
	PRIMARY KEY (adr_id, supersedes_id)
);

CREATE VIRTUAL TABLE IF NOT EXISTS entities_fts USING fts5(
	id UNINDEXED,
	type UNINDEXED,
	title,
	body,
	avoid
);
`

// EntityRow is a projected summary of an indexed entity.
type EntityRow struct {
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	Kind         string   `json:"kind,omitempty"`
	Status       string   `json:"status,omitempty"`
	Triage       string   `json:"triage,omitempty"`
	Meta         string   `json:"meta,omitempty"`
	System       string   `json:"system,omitempty"` // System slug or singular membership on unconverted records.
	Systems      []string `json:"systems,omitempty"`
	Parent       string   `json:"parent,omitempty"`
	Labels       []string `json:"labels,omitempty"`
	Title        string   `json:"title"`
	Body         string   `json:"body,omitempty"`
	Avoid        string   `json:"avoid,omitempty"`
	YAMLPath     string   `json:"yaml_path"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
	SupersededBy []string `json:"superseded_by,omitempty"`
}

// SystemColumn formats all memberships in the existing single display column.
func (r EntityRow) SystemColumn() string {
	if len(r.Systems) > 0 {
		return strings.Join(r.Systems, ",")
	}
	return r.System
}

// ListFilter filters list and search queries.
type ListFilter struct {
	Type   string
	System string
	Status string
	Triage string
	Label  string
	Limit  int
}

// SearchResult is a ranked FTS5 search hit.
type SearchResult struct {
	EntityRow
	MatchedAvoid string `json:"matched_avoid,omitempty"`
}

// NotFoundError is returned when an entity ID or Term name cannot be resolved.
type NotFoundError struct {
	Query       string
	Suggestions []string
}

func (e *NotFoundError) Error() string {
	if len(e.Suggestions) == 0 {
		return fmt.Sprintf("record %q not found", e.Query)
	}
	return fmt.Sprintf("record %q not found; did you mean: %s?", e.Query, strings.Join(e.Suggestions, ", "))
}

// Index manages the ephemeral local SQLite FTS5 cache (.keel/index.db).
type Index struct {
	db    *sql.DB
	store *store.Store
	lease *cacheLease
}

// Open opens (or transparently recreates) .keel/index.db and incrementally syncs it from the Store.
func Open(st *store.Store) (*Index, error) {
	idx, err := openShared(st)
	if !needsRebuild(err) {
		return idx, err
	}
	if err := rebuildIfNeeded(st); err != nil {
		return nil, fmt.Errorf("rebuild index: %w", err)
	}
	return openShared(st)
}

func openShared(st *store.Store) (*Index, error) {
	lease, err := acquireCacheLease(st.IndexPath(), "deferred")
	if err != nil {
		return nil, err
	}
	idx, err := openSynced(st)
	if err != nil {
		_ = lease.close()
		return nil, err
	}
	idx.lease = lease
	return idx, nil
}

// Close closes SQLite before releasing the lease that protects its files.
func (idx *Index) Close() error {
	return errors.Join(idx.db.Close(), idx.lease.close())
}

// The companion DB is only a lock target: no data is written to it and it is
// never replaced. Its rollback-mode SHARED lock lets readers coexist, while
// EXCLUSIVE waits for every open Index (and its WAL handles) to close.
// SQLite releases both locks on process exit, including after a crash.
type cacheLease struct {
	db *sql.DB
	tx *sql.Tx
}

func acquireCacheLease(path, mode string) (*cacheLease, error) {
	db, err := openSQLite(path+".lock", mode)
	if err != nil {
		return nil, fmt.Errorf("open index lock: %w", err)
	}
	tx, err := db.Begin()
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("lock index: %w", err)
	}
	lease := &cacheLease{db: db, tx: tx}
	// BEGIN DEFERRED does not lock until the first read.
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		_ = lease.close()
		return nil, fmt.Errorf("read index lock: %w", err)
	}
	return lease, nil
}

func (l *cacheLease) close() error {
	return errors.Join(l.tx.Rollback(), l.db.Close())
}

func openSQLite(path, mode string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	u := url.URL{Path: filepath.ToSlash(abs)}
	return sql.Open("sqlite", "file:"+u.EscapedPath()+"?_busy_timeout=10000&_synchronous=NORMAL&_txlock="+mode)
}

var errRebuild = errors.New("index needs rebuilding")

func needsRebuild(err error) bool {
	if errors.Is(err, errRebuild) {
		return true
	}
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) {
		switch sqliteErr.Code() & 0xff { // Primary code, ignoring extended bits.
		case sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB:
			return true
		}
	}
	return false
}

func openSynced(st *store.Store) (_ *Index, err error) {
	path := st.IndexPath()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, errRebuild
	} else if err != nil {
		return nil, err
	}
	db, err := openSQLite(path, "immediate")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	if version != schemaVersion {
		return nil, fmt.Errorf("%w: schema version %d, want %d", errRebuild, version, schemaVersion)
	}
	var check string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&check); err != nil {
		return nil, err
	}
	if check != "ok" {
		return nil, fmt.Errorf("%w: integrity check failed: %s", errRebuild, check)
	}
	idx := &Index{db: db, store: st}
	if err := idx.Sync(); err != nil {
		return nil, fmt.Errorf("sync index: %w", err)
	}
	return idx, nil
}

func rebuildIfNeeded(st *store.Store) error {
	path := st.IndexPath()
	lease, err := acquireCacheLease(path, "exclusive")
	if err != nil {
		return err
	}
	defer func() { _ = lease.close() }()

	// Another initializer may have repaired the cache while we waited.
	idx, err := openSynced(st)
	if err == nil {
		return idx.db.Close()
	}
	if !needsRebuild(err) {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm", ""} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	db, err := openSQLite(path, "immediate")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(schemaSQL); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// Sync incrementally updates the SQLite index from .keel/ YAML files.
func (idx *Index) Sync() error {
	// Acquire the WAL writer lock before observing YAML and cached file state.
	// Concurrent syncs cannot act on a stale cache snapshot or race to upgrade
	// a read transaction to a write transaction.
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	files, err := idx.store.ScanEntityFiles()
	if err != nil {
		return err
	}

	type cachedFile struct {
		mtimeNS  int64
		sha256   string
		entityID string
	}
	existing := make(map[string]cachedFile)
	rows, err := tx.Query("SELECT path, mtime_ns, sha256, entity_id FROM file_state")
	if err != nil {
		return err
	}
	for rows.Next() {
		var p, h, eid string
		var m int64
		if err := rows.Scan(&p, &m, &h, &eid); err != nil {
			_ = rows.Close()
			return err
		}
		existing[p] = cachedFile{mtimeNS: m, sha256: h, entityID: eid}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	seen := make(map[string]bool, len(files))
	for i := range files {
		f := &files[i]
		seen[f.RelPath] = true

		if prev, ok := existing[f.RelPath]; ok && prev.mtimeNS == f.MtimeNS {
			continue
		}
		if err := f.ReadAndHash(); err != nil {
			return fmt.Errorf("read %s: %w", f.RelPath, err)
		}
		if prev, ok := existing[f.RelPath]; ok && prev.sha256 == f.SHA256 {
			if _, err := tx.Exec("UPDATE file_state SET mtime_ns = ? WHERE path = ?", f.MtimeNS, f.RelPath); err != nil {
				return err
			}
			continue
		}

		row, supersedes, err := parseEntityRow(f)
		if err != nil {
			return err
		}

		members, err := json.Marshal(append([]string{}, row.Systems...))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`
			INSERT INTO entities (id, type, kind, status, triage, meta, system, systems, parent, title, body, avoid, yaml_path, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				type=excluded.type, kind=excluded.kind, status=excluded.status, triage=excluded.triage, meta=excluded.meta,
				system=excluded.system, systems=excluded.systems, parent=excluded.parent, title=excluded.title, body=excluded.body,
				avoid=excluded.avoid, yaml_path=excluded.yaml_path,
				created_at=excluded.created_at, updated_at=excluded.updated_at
		`, row.ID, row.Type, row.Kind, row.Status, row.Triage, row.Meta, row.System, string(members), row.Parent, row.Title, row.Body, row.Avoid, row.YAMLPath, row.CreatedAt, row.UpdatedAt); err != nil {
			return err
		}

		if _, err := tx.Exec("DELETE FROM entity_labels WHERE entity_id = ?", row.ID); err != nil {
			return err
		}
		for _, lbl := range row.Labels {
			if _, err := tx.Exec("INSERT OR IGNORE INTO entity_labels (entity_id, label) VALUES (?, ?)", row.ID, lbl); err != nil {
				return err
			}
		}

		if _, err := tx.Exec("DELETE FROM adr_supersedes WHERE adr_id = ?", row.ID); err != nil {
			return err
		}
		for _, supID := range supersedes {
			if _, err := tx.Exec("INSERT OR IGNORE INTO adr_supersedes (adr_id, supersedes_id) VALUES (?, ?)", row.ID, supID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec("DELETE FROM entities_fts WHERE id = ?", row.ID); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO entities_fts (id, type, title, body, avoid) VALUES (?, ?, ?, ?, ?)",
			row.ID, row.Type, row.Title, row.Body, row.Avoid); err != nil {
			return err
		}

		if _, err := tx.Exec(`
			INSERT INTO file_state (path, mtime_ns, sha256, entity_id)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(path) DO UPDATE SET
				mtime_ns=excluded.mtime_ns, sha256=excluded.sha256, entity_id=excluded.entity_id
		`, f.RelPath, f.MtimeNS, f.SHA256, row.ID); err != nil {
			return err
		}
	}

	for path, prev := range existing {
		if seen[path] {
			continue
		}
		if _, err := tx.Exec("DELETE FROM entities WHERE id = ?", prev.entityID); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM entity_labels WHERE entity_id = ?", prev.entityID); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM adr_supersedes WHERE adr_id = ?", prev.entityID); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM entities_fts WHERE id = ?", prev.entityID); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM file_state WHERE path = ?", path); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func parseEntityRow(f *store.EntityFile) (EntityRow, []string, error) {
	switch f.Type {
	case model.TypeTerm:
		t, err := store.LoadTermFile(f.Path)
		if err != nil {
			return EntityRow{}, nil, err
		}
		return EntityRow{
			ID:        t.ID,
			Type:      string(model.TypeTerm),
			Status:    "active",
			Meta:      "",
			Title:     t.Name,
			Body:      t.Definition,
			Avoid:     strings.Join(t.Avoid, ", "),
			YAMLPath:  f.RelPath,
			CreatedAt: t.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			UpdatedAt: t.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}, nil, nil
	case model.TypeIssue:
		iss, err := store.LoadIssueFile(f.Path)
		if err != nil {
			return EntityRow{}, nil, err
		}
		var bodyParts []string
		if iss.Description != "" {
			bodyParts = append(bodyParts, iss.Description)
		}
		for _, ac := range iss.AcceptanceCriteria {
			bodyParts = append(bodyParts, ac.Text)
		}
		for _, c := range iss.Comments {
			bodyParts = append(bodyParts, c.Body)
		}
		if iss.CloseReason != "" {
			bodyParts = append(bodyParts, iss.CloseReason)
		}
		meta := iss.Triage
		if meta == "" && len(iss.Labels) > 0 {
			meta = iss.Labels[0]
		}
		return EntityRow{
			ID:        iss.ID,
			Type:      string(model.TypeIssue),
			Kind:      iss.Kind,
			Status:    iss.Status,
			Triage:    iss.Triage,
			Meta:      meta,
			Systems:   iss.Systems,
			Parent:    iss.Parent,
			Labels:    iss.Labels,
			Title:     iss.Title,
			Body:      strings.Join(bodyParts, "\n"),
			YAMLPath:  f.RelPath,
			CreatedAt: iss.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			UpdatedAt: iss.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}, nil, nil
	case model.TypeADR:
		a, err := store.LoadADRFile(f.Path)
		if err != nil {
			return EntityRow{}, nil, err
		}
		var bodyParts []string
		bodyParts = append(bodyParts, a.Decision)
		for _, opt := range a.Options {
			bodyParts = append(bodyParts, opt.Name+": "+opt.Rationale)
		}
		bodyParts = append(bodyParts, a.Consequences...)
		return EntityRow{
			ID:        a.ID,
			Type:      string(model.TypeADR),
			Status:    string(a.Status),
			Meta:      "",
			System:    a.System,
			Title:     a.Title,
			Body:      strings.Join(bodyParts, "\n"),
			Avoid:     "",
			YAMLPath:  f.RelPath,
			CreatedAt: a.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			UpdatedAt: a.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}, a.Supersedes, nil
	case model.TypeReq:
		r, err := store.LoadReqFile(f.Path)
		if err != nil {
			return EntityRow{}, nil, err
		}
		var bodyParts []string
		bodyParts = append(bodyParts, r.Summary)
		bodyParts = append(bodyParts, r.Flow...)
		bodyParts = append(bodyParts, r.Must...)
		bodyParts = append(bodyParts, r.Dont...)
		bodyParts = append(bodyParts, r.Scope...)
		for _, a := range r.ImplementedBy {
			bodyParts = append(bodyParts, a.Path, a.Symbol, a.How)
		}
		for _, a := range r.VerifiedBy {
			bodyParts = append(bodyParts, a.Path, a.Symbol, a.How)
		}
		return EntityRow{
			ID:        r.ID,
			Type:      string(model.TypeReq),
			Status:    string(r.Status),
			Meta:      string(r.Level) + "/" + string(r.Verification),
			System:    r.System,
			Title:     r.Title,
			Body:      strings.Join(bodyParts, "\n"),
			YAMLPath:  f.RelPath,
			CreatedAt: r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			UpdatedAt: r.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}, nil, nil
	case model.TypeSystem:
		sys, err := store.LoadSystemFile(f.Path)
		if err != nil {
			return EntityRow{}, nil, err
		}
		bodyParts := []string{sys.Slug, sys.Summary}
		bodyParts = append(bodyParts, sys.Scope...)
		for _, d := range sys.DependsOn {
			bodyParts = append(bodyParts, d.System, d.Contract)
		}
		meta := ""
		if len(sys.DependsOn) > 0 {
			meta = fmt.Sprintf("deps=%d", len(sys.DependsOn))
		}
		return EntityRow{
			ID:        sys.ID,
			Type:      string(model.TypeSystem),
			Status:    string(sys.Status),
			Meta:      meta,
			System:    sys.Slug,
			Title:     sys.Title,
			Body:      strings.Join(bodyParts, "\n"),
			YAMLPath:  f.RelPath,
			CreatedAt: sys.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			UpdatedAt: sys.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}, nil, nil
	default:
		return EntityRow{}, nil, fmt.Errorf("unsupported entity type %q in %s", f.Type, f.RelPath)
	}
}

// SupersededBy returns the sorted list of ADR IDs that declare supersedes: [adrID].
func (idx *Index) SupersededBy(adrID string) ([]string, error) {
	rows, err := idx.db.Query("SELECT adr_id FROM adr_supersedes WHERE supersedes_id = ? ORDER BY adr_id ASC", adrID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (idx *Index) enrichRow(r *EntityRow) error {
	if r.Type != string(model.TypeADR) {
		return nil
	}
	supBy, err := idx.SupersededBy(r.ID)
	if err != nil {
		return err
	}
	if len(supBy) > 0 {
		r.SupersededBy = supBy
		r.Meta = "superseded_by=" + strings.Join(supBy, ",")
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEntityRow(sc rowScanner) (EntityRow, error) {
	var r EntityRow
	var members string
	if err := sc.Scan(&r.ID, &r.Type, &r.Kind, &r.Status, &r.Triage, &r.Meta, &r.System, &members, &r.Parent, &r.Title, &r.Body, &r.Avoid, &r.YAMLPath, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return r, err
	}
	if err := json.Unmarshal([]byte(members), &r.Systems); err != nil {
		return r, fmt.Errorf("decode systems for %s: %w", r.ID, err)
	}
	return r, nil
}

func buildFilterWhere(tableAlias string, filter ListFilter, extraWhere []string, extraArgs []any) (string, []any) {
	prefix := ""
	idCol := "entities.id"
	if tableAlias != "" {
		prefix = tableAlias + "."
		idCol = tableAlias + ".id"
	}

	where := make([]string, 0, len(extraWhere)+5)
	args := make([]any, 0, len(extraArgs)+5)
	where = append(where, extraWhere...)
	args = append(args, extraArgs...)

	if filter.Type != "" {
		where = append(where, prefix+"type = ?")
		args = append(args, filter.Type)
	}
	if filter.System != "" {
		where = append(where, "("+prefix+"system = ? OR EXISTS (SELECT 1 FROM json_each("+prefix+"systems) AS member WHERE member.value = ?))")
		args = append(args, filter.System, filter.System)
	}
	if filter.Status != "" {
		where = append(where, prefix+"status = ?")
		args = append(args, filter.Status)
	}
	if filter.Triage != "" {
		where = append(where, prefix+"triage = ?")
		args = append(args, filter.Triage)
	}
	if filter.Label != "" {
		where = append(where, "EXISTS (SELECT 1 FROM entity_labels el WHERE el.entity_id = "+idCol+" AND el.label = ?)")
		args = append(args, filter.Label)
	}
	if len(where) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(where, " AND "), args
}

// List returns entities matching filter up to filter.Limit, along with the total matching count.
func (idx *Index) List(filter ListFilter) ([]EntityRow, int, error) {
	whereClause, args := buildFilterWhere("", filter, nil, nil)

	var total int
	if err := idx.db.QueryRow("SELECT COUNT(*) FROM entities "+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	var queryArgs []any
	queryArgs = append(queryArgs, args...)
	limitSQL := ""
	if filter.Limit > 0 {
		limitSQL = "\n\t\tLIMIT ?"
		queryArgs = append(queryArgs, filter.Limit)
	}
	rows, err := idx.db.Query(`
		SELECT id, type, kind, status, triage, meta, system, systems, parent, title, body, avoid, yaml_path, created_at, updated_at
		FROM entities `+whereClause+`
		ORDER BY created_at ASC, id ASC`+limitSQL+`
	`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	var out []EntityRow
	for rows.Next() {
		r, err := scanEntityRow(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		if err := idx.enrichRow(&out[i]); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

// OpenChildIssues returns the IDs of non-closed issues whose parent is parentID.
func (idx *Index) OpenChildIssues(parentID string) ([]string, error) {
	rows, err := idx.db.Query(`
		SELECT id FROM entities
		WHERE type = 'issue' AND parent = ? AND status != 'closed'
		ORDER BY id ASC
	`, parentID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Resolve looks up an entity by exact ID, exact System slug, or (for Terms)
// case-insensitive canonical name, in that order of precedence.
func (idx *Index) Resolve(idOrName string) (EntityRow, error) {
	r, err := scanEntityRow(idx.db.QueryRow(`
		SELECT id, type, kind, status, triage, meta, system, systems, parent, title, body, avoid, yaml_path, created_at, updated_at
		FROM entities
		WHERE id = ? OR (type = 'system' AND system = ?) OR (type = 'term' AND LOWER(title) = LOWER(?))
		ORDER BY CASE WHEN id = ? THEN 0 WHEN type = 'system' THEN 1 ELSE 2 END
		LIMIT 1
	`, idOrName, idOrName, idOrName, idOrName))
	if err == nil {
		if err := idx.enrichRow(&r); err != nil {
			return EntityRow{}, err
		}
		return r, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return EntityRow{}, err
	}

	suggestions := idx.suggestSimilar(idOrName, 3)
	return EntityRow{}, &NotFoundError{Query: idOrName, Suggestions: suggestions}
}

// Search queries FTS5 over titles, bodies, and term.avoid[] synonyms.
func (idx *Index) Search(query string, filter ListFilter) ([]SearchResult, int, error) {
	ftsQuery := buildFTSQuery(query)
	if ftsQuery == "" {
		return nil, 0, nil
	}

	whereClause, args := buildFilterWhere("e", filter, []string{"entities_fts MATCH ?"}, []any{ftsQuery})

	var total int
	if err := idx.db.QueryRow(`
		SELECT COUNT(*)
		FROM entities_fts
		JOIN entities e ON e.id = entities_fts.id
		`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	var queryArgs []any
	queryArgs = append(queryArgs, args...)
	limitSQL := ""
	if filter.Limit > 0 {
		limitSQL = "\n\t\tLIMIT ?"
		queryArgs = append(queryArgs, filter.Limit)
	}
	rows, err := idx.db.Query(`
		SELECT e.id, e.type, e.kind, e.status, e.triage, e.meta, e.system, e.systems, e.parent, e.title, e.body, e.avoid, e.yaml_path, e.created_at, e.updated_at
		FROM entities_fts
		JOIN entities e ON e.id = entities_fts.id
		`+whereClause+`
		ORDER BY bm25(entities_fts), e.created_at ASC`+limitSQL+`
	`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	qLower := strings.ToLower(strings.TrimSpace(query))
	var out []SearchResult
	for rows.Next() {
		r, err := scanEntityRow(rows)
		if err != nil {
			return nil, 0, err
		}
		matchedAvoid := ""
		if r.Avoid != "" {
			for _, syn := range strings.Split(r.Avoid, ",") {
				s := strings.TrimSpace(syn)
				if s != "" && strings.Contains(strings.ToLower(s), qLower) {
					matchedAvoid = s
					break
				}
			}
		}
		out = append(out, SearchResult{EntityRow: r, MatchedAvoid: matchedAvoid})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		if err := idx.enrichRow(&out[i].EntityRow); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

func buildFTSQuery(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(fields))
	for _, f := range fields {
		clean := strings.ReplaceAll(f, `"`, `""`)
		quoted = append(quoted, `"`+clean+`"`)
	}
	return strings.Join(quoted, " ")
}

// SearchAny queries FTS5 using OR-joined tokens, returning results ordered by BM25.
func (idx *Index) SearchAny(tokens []string, filter ListFilter) ([]SearchResult, error) {
	if len(tokens) == 0 {
		return nil, nil
	}
	quoted := make([]string, 0, len(tokens))
	seen := make(map[string]bool, len(tokens))
	for _, tok := range tokens {
		t := strings.TrimSpace(tok)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		clean := strings.ReplaceAll(t, `"`, `""`)
		quoted = append(quoted, `"`+clean+`"`)
	}
	if len(quoted) == 0 {
		return nil, nil
	}
	ftsQuery := strings.Join(quoted, " OR ")

	whereClause, args := buildFilterWhere("e", filter, []string{"entities_fts MATCH ?"}, []any{ftsQuery})

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	args = append(args, limit)
	rows, err := idx.db.Query(`
		SELECT e.id, e.type, e.kind, e.status, e.triage, e.meta, e.system, e.systems, e.parent, e.title, e.body, e.avoid, e.yaml_path, e.created_at, e.updated_at
		FROM entities_fts
		JOIN entities e ON e.id = entities_fts.id
		`+whereClause+`
		ORDER BY bm25(entities_fts), e.created_at ASC
		LIMIT ?
	`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []SearchResult
	for rows.Next() {
		r, err := scanEntityRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, SearchResult{EntityRow: r})
	}
	return out, rows.Err()
}

func (idx *Index) suggestSimilar(query string, max int) []string {
	rows, err := idx.db.Query("SELECT id, type, title FROM entities")
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	type candidate struct {
		label string
		dist  int
	}
	qLower := strings.ToLower(query)
	var candidates []candidate

	for rows.Next() {
		var id, etype, title string
		if err := rows.Scan(&id, &etype, &title); err != nil {
			continue
		}
		dID := levenshtein(qLower, strings.ToLower(id))
		best := dID
		if etype == string(model.TypeTerm) {
			if dTitle := levenshtein(qLower, strings.ToLower(title)); dTitle < best {
				best = dTitle
			}
		}
		candidates = append(candidates, candidate{label: id, dist: best})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].dist != candidates[j].dist {
			return candidates[i].dist < candidates[j].dist
		}
		return candidates[i].label < candidates[j].label
	})

	var out []string
	for _, c := range candidates {
		if len(out) >= max {
			break
		}
		out = append(out, c.label)
	}
	return out
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}
