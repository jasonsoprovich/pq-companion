package appbackup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/jasonsoprovich/pq-companion/backend/internal/config"
)

func TestRelocateMapperBoundary(t *testing.T) {
	fn := relocateMapper(`C:\A\data`, `D:\B\data`, true)
	// filepath.Join uses the host separator, so only check prefix matching
	// on the host; boundary and case behaviour is what matters here.
	if _, ok := fn(`C:\A\data-other\x.wav`); ok {
		t.Error("prefix collision: data-other matched data")
	}
	if _, ok := fn(`C:\Sounds\x.wav`); ok {
		t.Error("path outside old home was rewritten")
	}
	host := relocateMapper(filepath.Join("old", "data"), filepath.Join("new", "data"), false)
	got, ok := host(filepath.Join("old", "data", "sounds", "x.wav"))
	if !ok || got != filepath.Join("new", "data", "sounds", "x.wav") {
		t.Errorf("got %q, %v", got, ok)
	}
	if _, ok := host(filepath.Join("old", "data-other", "x.wav")); ok {
		t.Error("host prefix collision matched")
	}
	fold := relocateMapper(filepath.Join("Old", "Data"), filepath.Join("new"), true)
	if _, ok := fold(filepath.Join("old", "data", "x.wav")); !ok {
		t.Error("case-insensitive match failed with fold=true")
	}
}

func writeConfig(t *testing.T, path string, cfg config.Config) {
	t.Helper()
	data, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readConfig(t *testing.T, path string) config.Config {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg config.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestRelocateHome(t *testing.T) {
	root := t.TempDir()
	oldHome := filepath.Join(root, "old", "data")
	home := filepath.Join(root, "new", "data")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(home, "user.db")
	cfgPath := filepath.Join(home, "config.yaml")
	inAction := filepath.Join(oldHome, "sounds", "a.wav")
	outside := filepath.Join(root, "elsewhere", "b.wav")
	makeTriggersDB(t, dbPath, inAction, outside)
	writeConfig(t, cfgPath, config.Config{Preferences: config.Preferences{
		CustomTimerAlert: &config.TimerAlertPref{SoundPath: filepath.Join(oldHome, "sounds", "c.wav")},
		WishlistWatch:    config.WishlistWatchSettings{SoundPath: outside},
	}})
	if err := os.WriteFile(filepath.Join(home, homeMarkerName), []byte(oldHome+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ { // second run must be a no-op
		if err := RelocateHome(home, dbPath, cfgPath); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}

	got, err := collectTriggerSoundPaths(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(got, "|")
	if !strings.Contains(joined, filepath.Join(home, "sounds", "a.wav")) || strings.Contains(joined, oldHome) {
		t.Errorf("trigger paths not relocated: %v", got)
	}
	if !strings.Contains(joined, outside) {
		t.Errorf("outside path lost: %v", got)
	}
	cfg := readConfig(t, cfgPath)
	if p := cfg.Preferences.CustomTimerAlert.SoundPath; p != filepath.Join(home, "sounds", "c.wav") {
		t.Errorf("config path = %q", p)
	}
	if p := cfg.Preferences.WishlistWatch.SoundPath; p != outside {
		t.Errorf("outside config path changed: %q", p)
	}
	if m, _ := os.ReadFile(filepath.Join(home, homeMarkerName)); string(m) != home {
		t.Errorf("marker = %q, want %q", m, home)
	}
}

func TestRelocateHomeFreshWritesMarker(t *testing.T) {
	home := t.TempDir()
	if err := RelocateHome(home, filepath.Join(home, "user.db"), filepath.Join(home, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if m, _ := os.ReadFile(filepath.Join(home, homeMarkerName)); string(m) != filepath.Clean(home) {
		t.Errorf("marker = %q", m)
	}
	if _, err := os.Stat(filepath.Join(home, "user.db")); err == nil {
		t.Error("relocation created user.db")
	}
}

func TestRelocateHomeFailureKeepsMarker(t *testing.T) {
	home := t.TempDir()
	oldHome := filepath.Join(t.TempDir(), "old")
	cfgPath := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("preferences: [not, a, map"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(home, homeMarkerName)
	if err := os.WriteFile(marker, []byte(oldHome), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RelocateHome(home, filepath.Join(home, "user.db"), cfgPath); err == nil {
		t.Fatal("want error for unparsable config")
	}
	if m, _ := os.ReadFile(marker); string(m) != oldHome {
		t.Errorf("marker advanced after failure: %q", m)
	}
}
