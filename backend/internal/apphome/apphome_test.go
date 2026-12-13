package apphome

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirEnvOverride(t *testing.T) {
	want := filepath.Join(t.TempDir(), "data")
	t.Setenv(EnvVar, want+string(filepath.Separator))
	got, err := Dir()
	if err != nil || got != want {
		t.Fatalf("Dir() = %q, %v; want %q", got, err, want)
	}
}

func TestDirDefault(t *testing.T) {
	t.Setenv(EnvVar, "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	got, err := Dir()
	if err != nil || got != filepath.Join(home, ".pq-companion") {
		t.Fatalf("Dir() = %q, %v", got, err)
	}
}
