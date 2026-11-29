package db

import (
	"database/sql"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	s, err := OpenPath(filepath.Join(t.TempDir(), "riptide.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SetSetting("theme", "ocean"); err != nil {
		t.Fatal(err)
	}
	if got := s.GetSetting("theme", "default"); got != "ocean" {
		t.Fatalf("theme = %q, want ocean", got)
	}
	if got := s.GetSetting("missing", "fallback"); got != "fallback" {
		t.Fatalf("missing = %q, want fallback", got)
	}

	now := time.Now()
	id1, err := s.SaveTestRun(TestRun{
		Name:         "Morning",
		Kind:         "speed",
		DownloadMbps: 100,
		UploadMbps:   20,
		PingMs:       10,
		CreatedAt:    now.Add(-time.Hour),
	})
	if err != nil || id1 == 0 {
		t.Fatalf("save 1: id=%d err=%v", id1, err)
	}

	id2, err := s.SaveTestRun(TestRun{
		Name:         "Evening",
		Kind:         "speed",
		DownloadMbps: 300,
		UploadMbps:   60,
		PingMs:       20,
		CreatedAt:    now,
	})
	if err != nil || id2 == 0 {
		t.Fatalf("save 2: id=%d err=%v", id2, err)
	}

	if err := s.RenameRun(id2, "Late Evening"); err != nil {
		t.Fatal(err)
	}

	runs, err := s.LatestRuns(10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("latest: n=%d err=%v", len(runs), err)
	}
	if runs[0].Name != "Late Evening" || runs[1].Name != "Morning" {
		t.Fatalf("unexpected ordering/names: %+v", runs)
	}

	avg, err := s.Averages("speed")
	if err != nil {
		t.Fatal(err)
	}
	if avg.Count != 2 || math.Abs(avg.DownloadMbps-200) > 1e-6 || math.Abs(avg.UploadMbps-40) > 1e-6 || math.Abs(avg.PingMs-15) > 1e-6 {
		t.Fatalf("unexpected averages: %+v", avg)
	}

	if err := s.DeleteRun(id1); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.CountRuns(); n != 1 {
		t.Fatalf("count after delete = %d, want 1", n)
	}

	if err := s.Reset(false); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.CountRuns(); n != 0 {
		t.Fatalf("count after reset = %d, want 0", n)
	}
	if got := s.GetSetting("theme", "default"); got != "ocean" {
		t.Fatalf("theme was wiped on reset(false): %q", got)
	}

	if err := s.Reset(true); err != nil {
		t.Fatal(err)
	}
	if got := s.GetSetting("theme", "default"); got != "default" {
		t.Fatalf("theme not wiped on reset(true): %q", got)
	}
}

func TestLiteralPrivateDatabaseAndMissingRename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "saved # 100%.db")
	s, err := OpenPath(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.RenameRun(999, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing rename: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("literal database not populated: %v", err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0600 {
		t.Fatalf("database mode: %v", fi.Mode())
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := FormatWhen(time.Time{}); got != "—" {
		t.Fatalf("FormatWhen(zero) = %q", got)
	}
	if got := AutoName("speed", time.Date(2026, 5, 10, 14, 30, 0, 0, time.Local)); got != "Speed Test · May 10 14:30" {
		t.Fatalf("AutoName = %q", got)
	}
}
