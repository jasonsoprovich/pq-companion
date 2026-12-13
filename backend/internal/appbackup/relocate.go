package appbackup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/jasonsoprovich/pq-companion/backend/internal/config"
)

// homeMarkerName records, inside a portable app home, the absolute path that
// home had the last time the app ran from it.
const homeMarkerName = ".home"

// RelocateHome keeps custom sound references working when a portable app
// home moves (folder renamed, copied to another drive or PC, or seeded by
// the first-run import from ~/.pq-companion, which writes the old path into
// the marker). Every sound_path under the previous home, in the triggers
// table and config.yaml, is rewritten to the same file under appHome. Paths
// outside the previous home are left alone.
//
// Call it after pending reset/import handling and before config.Load. The
// marker only advances once both rewrites succeed, and the rewrite is
// idempotent, so a failure simply retries on the next launch.
func RelocateHome(appHome, userDBPath, configPath string) error {
	cur := filepath.Clean(appHome)
	marker := filepath.Join(cur, homeMarkerName)
	raw, err := os.ReadFile(marker)
	if errors.Is(err, os.ErrNotExist) {
		return writeFileAtomic(marker, []byte(cur))
	}
	if err != nil {
		return err
	}
	old := strings.TrimSpace(string(raw))
	fold := runtime.GOOS == "windows"
	if old == "" {
		return writeFileAtomic(marker, []byte(cur))
	}
	old = filepath.Clean(old)
	if pathEqual(old, cur, fold) {
		return nil
	}
	fn := relocateMapper(old, cur, fold)

	if _, err := os.Stat(userDBPath); err == nil {
		if err := rewriteTriggerSoundPathsFn(userDBPath, fn); err != nil {
			return fmt.Errorf("relocate trigger sound paths: %w", err)
		}
	}
	if data, err := os.ReadFile(configPath); err == nil {
		var cfg config.Config
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("relocate config sound paths: %w", err)
		}
		rewritten, changed, err := rewriteSoundPathsInConfigFn(cfg, fn)
		if err != nil {
			return fmt.Errorf("relocate config sound paths: %w", err)
		}
		if changed {
			if err := config.WriteFile(configPath, rewritten); err != nil {
				return fmt.Errorf("write relocated config: %w", err)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeFileAtomic(marker, []byte(cur))
}

// relocateMapper maps a path at or under oldDir to the same place under
// newDir. Matching stops at a path boundary, so C:\A\data never matches
// C:\A\data-other.
func relocateMapper(oldDir, newDir string, fold bool) soundMapper {
	sep := string(filepath.Separator)
	prefix := strings.TrimSuffix(oldDir, sep) + sep
	return func(p string) (string, bool) {
		if p == "" {
			return p, false
		}
		if pathEqual(filepath.Clean(p), oldDir, fold) {
			return newDir, true
		}
		if len(p) <= len(prefix) || !pathEqual(p[:len(prefix)], prefix, fold) {
			return p, false
		}
		return filepath.Join(newDir, p[len(prefix):]), true
	}
}

func pathEqual(a, b string, fold bool) bool {
	if fold {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
