package logparser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/config"
)

// AutoTrimIdle is how long a log must have gone unwritten before auto-trim
// touches it. EverQuest keeps its own write handle open for the whole session,
// and BackupAndPurge rewrites the file in place, so a log is only trimmed once
// the game is closed. This is the safety net when the process check can't
// answer, and a second guard against a client that just exited.
const AutoTrimIdle = 10 * time.Minute

// TrimOptionsFor maps the configured Archive & Trim mode onto TrimOptions.
func TrimOptionsFor(lt config.LogTrimSettings) TrimOptions {
	if lt.Mode == config.LogTrimModeSize {
		mb := lt.KeepMB
		if mb <= 0 {
			mb = config.DefaultLogTrimKeepMB
		}
		return TrimOptions{KeepBytes: int64(mb) * 1024 * 1024}
	}
	days := lt.KeepDays
	if days <= 0 {
		days = config.DefaultLogTrimKeepDays
	}
	return TrimOptions{KeepDays: days}
}

// AutoTrimPolicy decides which logs auto-trim archives and how far it trims
// them.
type AutoTrimPolicy struct {
	Opts TrimOptions
	// TriggerBytes: only logs at least this large are trimmed (the "flag log
	// files larger than" threshold). <= 0 disables auto-trim.
	TriggerBytes int64
}

// autoTrimDue reports whether the log at path should be auto-trimmed now, and
// why not when it shouldn't (for debug logging).
func autoTrimDue(path string, p AutoTrimPolicy, now time.Time) (bool, string) {
	if p.TriggerBytes <= 0 {
		return false, "trigger disabled"
	}
	st, err := os.Stat(path)
	if err != nil {
		return false, "stat failed"
	}
	if st.Size() < p.TriggerBytes {
		return false, "under threshold"
	}
	if now.Sub(st.ModTime()) < AutoTrimIdle {
		return false, "recently written"
	}
	info, err := GetFileInfo(path, 0)
	if err != nil {
		return false, "read failed"
	}
	if !info.NewestEntry.IsZero() && now.Sub(info.NewestEntry) < AutoTrimIdle {
		return false, "recently written"
	}
	// Skip when the trim would remove nothing — otherwise a window that's
	// larger than the threshold would archive the same log over and over.
	if p.Opts.KeepBytes > 0 {
		if st.Size() <= p.Opts.KeepBytes {
			return false, "nothing to trim"
		}
	} else {
		cutoff := now.AddDate(0, 0, -p.Opts.KeepDays)
		if info.OldestEntry.IsZero() || !info.OldestEntry.Before(cutoff) {
			return false, "nothing to trim"
		}
	}
	// At most one automatic archive per log per day: each archive holds the
	// whole log, so trimming again the same day would mostly duplicate it.
	char := CharacterFromLogPath(path)
	today := now.Format("2006-01-02")
	for _, a := range DiscoverArchives(filepath.Dir(path), char) {
		if a.ArchivedAt.Format("2006-01-02") == today {
			return false, "already archived today"
		}
	}
	return true, ""
}

// AutoTrimResult records one automatic Archive & Trim.
type AutoTrimResult struct {
	File        string    `json:"file"`
	ArchivePath string    `json:"archive_path"`
	At          time.Time `json:"at"`
	BytesBefore int64     `json:"bytes_before"`
	BytesAfter  int64     `json:"bytes_after"`
	Error       string    `json:"error,omitempty"`
}

var (
	lastAutoTrimMu sync.Mutex
	lastAutoTrim   *AutoTrimResult
)

// LastAutoTrim returns the most recent automatic trim this session, or nil.
func LastAutoTrim() *AutoTrimResult {
	lastAutoTrimMu.Lock()
	defer lastAutoTrimMu.Unlock()
	if lastAutoTrim == nil {
		return nil
	}
	r := *lastAutoTrim
	return &r
}

// RunAutoTrim archives and trims every character log in eqPath that is due
// under p. It does nothing while EverQuest is running: the game holds the logs
// open, and boxed clients mean any character's log may be live.
func RunAutoTrim(eqPath string, p AutoTrimPolicy, now time.Time) ([]AutoTrimResult, error) {
	if eqPath == "" || p.TriggerBytes <= 0 {
		return nil, nil
	}
	if running, known := EQRunning(); known && running {
		return nil, nil
	}
	var out []AutoTrimResult
	for _, c := range DiscoverCharacters(eqPath) {
		path := filepath.Join(eqPath, "eqlog_"+c.Name+"_pq.proj.txt")
		if ok, _ := autoTrimDue(path, p, now); !ok {
			continue
		}
		res := AutoTrimResult{File: filepath.Base(path), At: now}
		if st, err := os.Stat(path); err == nil {
			res.BytesBefore = st.Size()
		}
		archive, err := BackupAndPurge(path, p.Opts)
		res.ArchivePath = archive
		if err != nil {
			res.Error = err.Error()
		} else if st, err := os.Stat(path); err == nil {
			res.BytesAfter = st.Size()
		}
		out = append(out, res)
		lastAutoTrimMu.Lock()
		r := res
		lastAutoTrim = &r
		lastAutoTrimMu.Unlock()
	}
	var errs []string
	for _, r := range out {
		if r.Error != "" {
			errs = append(errs, r.File+": "+r.Error)
		}
	}
	if len(errs) > 0 {
		return out, fmt.Errorf("auto-trim: %s", strings.Join(errs, "; "))
	}
	return out, nil
}
