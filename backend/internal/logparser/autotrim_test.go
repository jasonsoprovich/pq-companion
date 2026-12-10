package logparser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeLog writes a log with one line per day from daysAgo..1 days before now,
// padded so the file is roughly size bytes, and backdates its mtime.
func writeTrimLog(t *testing.T, dir, char string, now time.Time, daysAgo int, size int, mtimeAgo time.Duration) string {
	t.Helper()
	var b strings.Builder
	pad := strings.Repeat("x", 200)
	for d := daysAgo; d >= 1; d-- {
		ts := now.AddDate(0, 0, -d).Format("[Mon Jan 02 15:04:05 2006]")
		for b.Len() < size*(daysAgo-d+1)/daysAgo {
			b.WriteString(ts + " You say, '" + pad + "'\n")
		}
	}
	p := filepath.Join(dir, "eqlog_"+char+"_pq.proj.txt")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	mt := now.Add(-mtimeAgo)
	if err := os.Chtimes(p, mt, mt); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAutoTrimDue(t *testing.T) {
	now := time.Now()
	days := AutoTrimPolicy{Opts: TrimOptions{KeepDays: 14}, TriggerBytes: 100_000}
	size := AutoTrimPolicy{Opts: TrimOptions{KeepBytes: 150_000}, TriggerBytes: 100_000}

	tests := []struct {
		name     string
		policy   AutoTrimPolicy
		daysAgo  int
		size     int
		mtimeAgo time.Duration
		archive  bool // an archive dated today already exists
		want     bool
	}{
		{"over threshold, old entries, idle", days, 30, 200_000, time.Hour, false, true},
		{"under threshold", days, 30, 50_000, time.Hour, false, false},
		{"recently written", days, 30, 200_000, time.Minute, false, false},
		{"days window removes nothing", days, 10, 200_000, time.Hour, false, false},
		{"already archived today", days, 30, 200_000, time.Hour, true, false},
		{"trigger disabled", AutoTrimPolicy{Opts: TrimOptions{KeepDays: 14}}, 30, 200_000, time.Hour, false, false},
		{"size mode over keep", size, 30, 200_000, time.Hour, false, true},
		{"size mode within keep", size, 30, 120_000, time.Hour, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := writeTrimLog(t, dir, "Osui", now, tc.daysAgo, tc.size, tc.mtimeAgo)
			if tc.archive {
				a := filepath.Join(dir, "eqlog_Osui_pq.proj."+now.Format("2006-01-02")+".bak.txt")
				if err := os.WriteFile(a, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// Entries are 1+ days old, so "recently written" hinges on mtime.
			got, why := autoTrimDue(p, tc.policy, now)
			if got != tc.want {
				t.Fatalf("autoTrimDue = %v (%s), want %v", got, why, tc.want)
			}
		})
	}
}

func TestRunAutoTrimTrimsAndArchives(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	p := writeTrimLog(t, dir, "Osui", now, 30, 200_000, time.Hour)
	before, _ := os.Stat(p)
	res, err := RunAutoTrim(dir, AutoTrimPolicy{Opts: TrimOptions{KeepDays: 14}, TriggerBytes: 100_000}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 {
		t.Fatalf("got %d results, want 1", len(res))
	}
	after, _ := os.Stat(p)
	if after.Size() >= before.Size() {
		t.Fatalf("log not trimmed: %d -> %d", before.Size(), after.Size())
	}
	if _, err := os.Stat(res[0].ArchivePath); err != nil {
		t.Fatalf("archive missing: %v", err)
	}
	// Second run the same day is a no-op.
	res, _ = RunAutoTrim(dir, AutoTrimPolicy{Opts: TrimOptions{KeepDays: 1}, TriggerBytes: 1}, now)
	if len(res) != 0 {
		t.Fatalf("second run trimmed again: %+v", res)
	}
	if LastAutoTrim() == nil {
		t.Fatal("LastAutoTrim not recorded")
	}
}
