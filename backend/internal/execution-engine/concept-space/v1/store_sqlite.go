package conceptspace

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	// The driver is the pure-Go SQLite already used by the host.
	_ "modernc.org/sqlite"
)

// SQLiteStore is a Store backed by a single SQLite database file. SQLite is
// the embedded graph database of the concept space: concepts and edges are
// rows, learned weights and statistics live next to them, and the whole
// database stays inspectable with the sqlite3 CLI.
type SQLiteStore struct {
	db *sql.DB
}

// OpenSQLiteStore opens (or creates) the store at path (":memory:" allowed).
func OpenSQLiteStore(path string) (*SQLiteStore, error) {
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create concept space db dir: %w", err)
			}
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open concept space db: %w", err)
	}
	db.SetMaxOpenConns(1)
	for _, p := range []string{"PRAGMA journal_mode = WAL;", "PRAGMA busy_timeout = 5000;"} {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec pragma %q: %w", p, err)
		}
	}
	s := &SQLiteStore{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS concepts (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	description TEXT NOT NULL,
	kind TEXT NOT NULL,
	prior REAL NOT NULL,
	false_positive REAL NOT NULL,
	json TEXT NOT NULL,
	seeded_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS edges (
	id TEXT PRIMARY KEY,
	from_concept TEXT NOT NULL,
	to_concept TEXT NOT NULL,
	relation TEXT NOT NULL,
	p REAL NOT NULL,
	optional INTEGER NOT NULL,
	meta TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS edges_from_idx ON edges(from_concept);
CREATE INDEX IF NOT EXISTS edges_to_idx ON edges(to_concept);
CREATE TABLE IF NOT EXISTS learned (
	env TEXT NOT NULL,
	key TEXT NOT NULL,
	successes REAL NOT NULL,
	failures REAL NOT NULL,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (env, key)
);
CREATE TABLE IF NOT EXISTS env_stats (
	env TEXT NOT NULL,
	key TEXT NOT NULL,
	value REAL NOT NULL,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (env, key)
);
CREATE TABLE IF NOT EXISTS prober_scores (
	prober_id TEXT NOT NULL,
	concept_id TEXT NOT NULL,
	source TEXT NOT NULL,
	tp INTEGER NOT NULL DEFAULT 0,
	fp INTEGER NOT NULL DEFAULT 0,
	fn INTEGER NOT NULL DEFAULT 0,
	runs INTEGER NOT NULL DEFAULT 0,
	total_latency_ns INTEGER NOT NULL DEFAULT 0,
	samples INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (prober_id, concept_id, source)
);
CREATE TABLE IF NOT EXISTS episodes (
	id TEXT PRIMARY KEY,
	task_id TEXT NOT NULL,
	target TEXT NOT NULL,
	action TEXT NOT NULL,
	status TEXT NOT NULL,
	attempts INTEGER NOT NULL,
	started_at INTEGER NOT NULL,
	ended_at INTEGER NOT NULL,
	duration_ns INTEGER NOT NULL,
	detail TEXT
);
CREATE INDEX IF NOT EXISTS episodes_started_idx ON episodes(started_at);
CREATE TABLE IF NOT EXISTS prototypes (
	env TEXT NOT NULL,
	concept_id TEXT NOT NULL,
	prober_id TEXT NOT NULL,
	data TEXT NOT NULL,
	hits INTEGER NOT NULL DEFAULT 0,
	misses INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (env, concept_id, created_at)
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate concept space db: %w", err)
	}
	return nil
}

// Close closes the database.
func (s *SQLiteStore) Close() error { return s.db.Close() }

// SaveCatalog upserts concepts and edges using prepared statements, skipping
// the write when the persisted catalog already matches the graph size.
func (s *SQLiteStore) SaveCatalog(g *Graph) error {
	var cCount, eCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM concepts`).Scan(&cCount); err == nil {
		if err2 := s.db.QueryRow(`SELECT COUNT(*) FROM edges`).Scan(&eCount); err2 == nil {
			if cCount == g.ConceptCount() && eCount == len(g.Edges()) && cCount > 0 {
				return nil
			}
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	cStmt, err := tx.Prepare(`INSERT INTO concepts(id,name,description,kind,prior,false_positive,json,seeded_at) VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, description=excluded.description, kind=excluded.kind, prior=excluded.prior, false_positive=excluded.false_positive, json=excluded.json, seeded_at=excluded.seeded_at`)
	if err != nil {
		return err
	}
	defer cStmt.Close()
	for _, c := range g.Concepts() {
		raw, _ := json.Marshal(c)
		if _, err := cStmt.Exec(c.ID, c.Name, c.Description, c.Kind, c.Prior, c.FalsePositive, string(raw), now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM edges`); err != nil {
		return err
	}
	eStmt, err := tx.Prepare(`INSERT INTO edges(id,from_concept,to_concept,relation,p,optional,meta) VALUES(?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer eStmt.Close()
	for _, e := range g.Edges() {
		meta, _ := json.Marshal(e.Meta)
		optional := 0
		if e.Optional {
			optional = 1
		}
		if _, err := eStmt.Exec(e.ID, e.From, e.To, e.Relation, e.P, optional, string(meta)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LoadLearned loads the learned weights of an environment.
func (s *SQLiteStore) LoadLearned(env string) (map[string]Learned, error) {
	rows, err := s.db.Query(`SELECT key, successes, failures, updated_at FROM learned WHERE env=?`, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Learned{}
	for rows.Next() {
		var key string
		var l Learned
		var ts int64
		if err := rows.Scan(&key, &l.Successes, &l.Failures, &ts); err != nil {
			return nil, err
		}
		l.UpdatedAt = time.Unix(ts, 0)
		// Only ways and commands carry learned weights; recognition is not
		// trained (older stores may still hold such rows).
		if strings.Contains(key, "|means>") || strings.Contains(key, "|done-by>") {
			out[key] = l
		}
	}
	return out, rows.Err()
}

// SaveLearned stores one learned weight.
func (s *SQLiteStore) SaveLearned(env, key string, l Learned) error {
	_, err := s.db.Exec(`INSERT INTO learned(env,key,successes,failures,updated_at) VALUES(?,?,?,?,?)
		ON CONFLICT(env,key) DO UPDATE SET successes=excluded.successes, failures=excluded.failures, updated_at=excluded.updated_at`,
		env, key, l.Successes, l.Failures, time.Now().Unix())
	return err
}

// LoadEnvStats loads the observed frequencies of an environment.
func (s *SQLiteStore) LoadEnvStats(env string) (map[string]float64, error) {
	rows, err := s.db.Query(`SELECT key, value FROM env_stats WHERE env=?`, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var key string
		var v float64
		if err := rows.Scan(&key, &v); err != nil {
			return nil, err
		}
		out[key] = v
	}
	return out, rows.Err()
}

// SaveEnvStat stores one observed frequency.
func (s *SQLiteStore) SaveEnvStat(env, key string, value float64) error {
	_, err := s.db.Exec(`INSERT INTO env_stats(env,key,value,updated_at) VALUES(?,?,?,?)
		ON CONFLICT(env,key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		env, key, value, time.Now().Unix())
	return err
}

// LoadScores returns all prober scores.
func (s *SQLiteStore) LoadScores() ([]ProberScore, error) {
	rows, err := s.db.Query(`SELECT prober_id, concept_id, source, tp, fp, fn, runs, total_latency_ns, samples, updated_at FROM prober_scores`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProberScore
	for rows.Next() {
		var sc ProberScore
		var latency, ts int64
		if err := rows.Scan(&sc.ProberID, &sc.ConceptID, &sc.Source, &sc.TP, &sc.FP, &sc.FN, &sc.Runs, &latency, &sc.Samples, &ts); err != nil {
			return nil, err
		}
		sc.TotalLatency = time.Duration(latency)
		sc.UpdatedAt = time.Unix(ts, 0)
		out = append(out, sc)
	}
	return out, rows.Err()
}

// SaveScore upserts a prober score.
func (s *SQLiteStore) SaveScore(sc ProberScore) error {
	_, err := s.db.Exec(`INSERT INTO prober_scores(prober_id,concept_id,source,tp,fp,fn,runs,total_latency_ns,samples,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(prober_id,concept_id,source) DO UPDATE SET tp=excluded.tp, fp=excluded.fp, fn=excluded.fn, runs=excluded.runs, total_latency_ns=excluded.total_latency_ns, samples=excluded.samples, updated_at=excluded.updated_at`,
		sc.ProberID, sc.ConceptID, sc.Source, sc.TP, sc.FP, sc.FN, sc.Runs, int64(sc.TotalLatency), sc.Samples, time.Now().Unix())
	return err
}

// AppendEpisode records an episode.
func (s *SQLiteStore) AppendEpisode(ep EpisodeRecord) error {
	_, err := s.db.Exec(`INSERT INTO episodes(id,task_id,target,action,status,attempts,started_at,ended_at,duration_ns,detail) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		ep.ID, ep.TaskID, ep.Target, ep.Action, ep.Status, ep.Attempts, ep.StartedAt.UnixNano(), ep.EndedAt.UnixNano(), int64(ep.Duration), string(ep.Detail))
	return err
}

// ListEpisodes returns the most recent episodes, newest first.
func (s *SQLiteStore) ListEpisodes(limit int) ([]EpisodeRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id,task_id,target,action,status,attempts,started_at,ended_at,duration_ns,detail FROM episodes ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EpisodeRecord
	for rows.Next() {
		var ep EpisodeRecord
		var started, ended, dur int64
		var detail sql.NullString
		if err := rows.Scan(&ep.ID, &ep.TaskID, &ep.Target, &ep.Action, &ep.Status, &ep.Attempts, &started, &ended, &dur, &detail); err != nil {
			return nil, err
		}
		ep.StartedAt = time.Unix(0, started)
		ep.EndedAt = time.Unix(0, ended)
		ep.Duration = time.Duration(dur)
		if detail.Valid && detail.String != "" {
			ep.Detail = json.RawMessage(detail.String)
		}
		out = append(out, ep)
	}
	return out, rows.Err()
}

// ErrNotFound is returned for missing rows.
var ErrNotFound = errors.New("not found")

// SavePrototype stores a learned pixel prototype.
func (s *SQLiteStore) SavePrototype(env string, pt Prototype) error {
	data := make([]string, len(pt.Data))
	for i, v := range pt.Data {
		data[i] = fmt.Sprint(v)
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO prototypes(env, concept_id, prober_id, data, hits, misses, created_at) VALUES(?,?,?,?,?,?,?)`,
		env, pt.ConceptID, pt.ProberID, strings.Join(data, ","), pt.Hits, pt.Misses, pt.CreatedAt.UnixNano())
	return err
}

// LoadPrototypes loads the pixel prototypes of an environment.
func (s *SQLiteStore) LoadPrototypes(env string) ([]Prototype, error) {
	rows, err := s.db.Query(`SELECT concept_id, prober_id, data, hits, misses, created_at FROM prototypes WHERE env=? ORDER BY created_at`, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Prototype
	for rows.Next() {
		var pt Prototype
		var data string
		var ts int64
		if err := rows.Scan(&pt.ConceptID, &pt.ProberID, &data, &pt.Hits, &pt.Misses, &ts); err != nil {
			return nil, err
		}
		pt.CreatedAt = time.Unix(0, ts)
		for _, v := range strings.Split(data, ",") {
			var f float64
			if _, err := fmt.Sscan(v, &f); err == nil {
				pt.Data = append(pt.Data, float32(f))
			}
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}
