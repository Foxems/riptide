package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db   *sql.DB
	path string
}

type TestRun struct {
	ID           int64
	Name         string
	Kind         string // "speed" | "bandwidth"
	DownloadMbps float64
	UploadMbps   float64
	PingMs       float64
	DownloadPeak float64
	UploadPeak   float64
	Server       string
	CreatedAt    time.Time
}

type Averages struct {
	Count        int
	DownloadMbps float64
	UploadMbps   float64
	PingMs       float64
}

// Open opens (or creates) riptide.db under the user's config directory.
func Open() (*Store, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}
	return OpenPath(filepath.Join(dir, "riptide.db"))
}

// OpenPath opens a SQLite store at the given path.
func OpenPath(path string) (*Store, error) {
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single connection prevents SQLITE_BUSY under concurrent reads/writes.
	d.SetMaxOpenConns(1)
	s := &Store{db: d, path: path}
	if err := s.migrate(); err != nil {
		_ = d.Close()
		return nil, err
	}
	return s, nil
}

func configDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", fmt.Errorf("resolve config dir: %v / %v", err, herr)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "riptide"), nil
}

func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY NOT NULL,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS test_runs (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	name           TEXT    NOT NULL,
	kind           TEXT    NOT NULL,
	download_mbps  REAL    NOT NULL DEFAULT 0,
	upload_mbps    REAL    NOT NULL DEFAULT 0,
	ping_ms        REAL    NOT NULL DEFAULT 0,
	download_peak  REAL    NOT NULL DEFAULT 0,
	upload_peak    REAL    NOT NULL DEFAULT 0,
	server         TEXT    NOT NULL DEFAULT '',
	created_at     TEXT    NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_test_runs_created ON test_runs(created_at DESC);
`)
	return err
}

func (s *Store) GetSetting(key, def string) string {
	if s == nil {
		return def
	}
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

func (s *Store) SetSetting(key, value string) error {
	if s == nil {
		return nil
	}
	_, err := s.db.Exec(`
INSERT INTO settings(key, value) VALUES(?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value
`, key, value)
	return err
}

func (s *Store) SaveTestRun(r TestRun) (int64, error) {
	if s == nil {
		return 0, fmt.Errorf("database not open")
	}
	if strings.TrimSpace(r.Name) == "" {
		r.Name = "Untitled"
	}
	if r.Kind == "" {
		r.Kind = "speed"
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	res, err := s.db.Exec(`
INSERT INTO test_runs(
	name, kind, download_mbps, upload_mbps, ping_ms,
	download_peak, upload_peak, server, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`, r.Name, r.Kind, r.DownloadMbps, r.UploadMbps, r.PingMs,
		r.DownloadPeak, r.UploadPeak, r.Server, r.CreatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) RenameRun(id int64, name string) error {
	if s == nil {
		return fmt.Errorf("database not open")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Untitled"
	}
	_, err := s.db.Exec(`UPDATE test_runs SET name = ? WHERE id = ?`, name, id)
	return err
}

func (s *Store) DeleteRun(id int64) error {
	if s == nil {
		return fmt.Errorf("database not open")
	}
	_, err := s.db.Exec(`DELETE FROM test_runs WHERE id = ?`, id)
	return err
}

func (s *Store) LatestRuns(n int) ([]TestRun, error) {
	if s == nil {
		return nil, nil
	}
	if n <= 0 {
		n = 10
	}
	rows, err := s.db.Query(`
SELECT id, name, kind, download_mbps, upload_mbps, ping_ms,
       download_peak, upload_peak, server, created_at
FROM test_runs
ORDER BY datetime(created_at) DESC, id DESC
LIMIT ?
`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TestRun
	for rows.Next() {
		var r TestRun
		var created string
		if err := rows.Scan(
			&r.ID, &r.Name, &r.Kind, &r.DownloadMbps, &r.UploadMbps, &r.PingMs,
			&r.DownloadPeak, &r.UploadPeak, &r.Server, &created,
		); err != nil {
			return nil, err
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339, created)
		if r.CreatedAt.IsZero() {
			r.CreatedAt, _ = time.Parse("2006-01-02 15:04:05", created)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CountRuns() (int, error) {
	if s == nil {
		return 0, nil
	}
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM test_runs`).Scan(&n)
	return n, err
}

func (s *Store) Averages(kind string) (Averages, error) {
	if s == nil {
		return Averages{}, nil
	}
	if kind == "" {
		kind = "speed"
	}
	var a Averages
	err := s.db.QueryRow(`
SELECT COUNT(*),
       COALESCE(AVG(download_mbps), 0),
       COALESCE(AVG(upload_mbps), 0),
       COALESCE(AVG(ping_ms), 0)
FROM test_runs
WHERE kind = ?
`, kind).Scan(&a.Count, &a.DownloadMbps, &a.UploadMbps, &a.PingMs)
	if err != nil {
		return Averages{}, err
	}
	return a, nil
}

func (s *Store) Reset(wipeSettings bool) error {
	if s == nil {
		return fmt.Errorf("database not open")
	}
	if _, err := s.db.Exec(`DELETE FROM test_runs`); err != nil {
		return err
	}
	if wipeSettings {
		if _, err := s.db.Exec(`DELETE FROM settings`); err != nil {
			return err
		}
	}
	_, _ = s.db.Exec(`VACUUM`)
	return nil
}

func FormatWhen(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	local := t.Local()
	now := time.Now()
	if local.Year() == now.Year() && local.YearDay() == now.YearDay() {
		return local.Format("15:04")
	}
	if local.Year() == now.Year() {
		return local.Format("Jan 02 15:04")
	}
	return local.Format("2006-01-02 15:04")
}

func AutoName(kind string, t time.Time) string {
	if t.IsZero() {
		t = time.Now()
	}
	label := "Speed Test"
	if strings.EqualFold(kind, "bandwidth") {
		label = "Bandwidth"
	}
	return fmt.Sprintf("%s · %s", label, t.Local().Format("Jan 02 15:04"))
}
