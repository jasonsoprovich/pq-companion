// Package apphome resolves the directory that holds all of the user's
// read-write state (config.yaml, user.db, backups, logs, TTS caches, ...).
//
// It is ~/.pq-companion unless the Electron shell passes PQ_COMPANION_HOME,
// which it always does in a packaged build. In portable mode that points at
// <exe dir>\data instead, so the app keeps everything next to itself. Dev runs
// without the shell (go run) get the classic location.
package apphome

import (
	"os"
	"path/filepath"
)

// EnvVar is set by the Electron shell when it spawns the sidecar.
const EnvVar = "PQ_COMPANION_HOME"

// PortableEnvVar is "1" when the shell runs in portable mode.
const PortableEnvVar = "PQ_COMPANION_PORTABLE"

// Portable reports whether the app home is a portable <exe dir>\data folder,
// which may move between launches (see appbackup.RelocateHome).
func Portable() bool { return os.Getenv(PortableEnvVar) == "1" }

// Dir returns the app home directory. It does not create it.
func Dir() (string, error) {
	if d := os.Getenv(EnvVar); d != "" {
		return filepath.Clean(d), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".pq-companion"), nil
}
