package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jasonsoprovich/pq-companion/backend/internal/config"
	"github.com/jasonsoprovich/pq-companion/backend/internal/zeal"
)

// A save is refused only when the macros themselves changed on disk, not when
// the client rewrote another part of the file.
func TestUpdateMacros_Conflict(t *testing.T) {
	const socials = "[Socials]\r\nPage2Button1Name=Inc\r\nPage2Button1Color=0\r\nPage2Button1Line1=/g inc\r\n"
	tests := []struct {
		name, onDisk string
		want         int
	}{
		{"other settings changed", "[Defaults]\r\nX=2\r\n" + socials, http.StatusOK},
		{"macros changed", "[Defaults]\r\nX=1\r\n" + socials + "Page2Button1Line2=/sit\r\n", http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "Awut_pq.proj.ini")
			write := func(s string) {
				if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			mgr, err := config.LoadFrom(filepath.Join(t.TempDir(), "config.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			cfg := mgr.Get()
			cfg.EQPath = dir
			if err := mgr.Update(cfg); err != nil {
				t.Fatal(err)
			}
			write("[Defaults]\r\nX=1\r\n" + socials)
			loaded, err := zeal.ParseMacros(path, "Awut")
			if err != nil {
				t.Fatal(err)
			}
			write(tt.onDisk)

			body, _ := json.Marshal(map[string]any{
				"character": "Awut",
				"base_hash": loaded.Hash,
				"buttons":   []zeal.MacroButton{{Page: 2, Button: 1, Name: "Mine", Lines: []string{"/x", "", "", "", ""}}},
			})
			rec := httptest.NewRecorder()
			(&zealHandler{cfgMgr: mgr}).updateMacros(rec, httptest.NewRequest(http.MethodPut, "/api/zeal/macros", strings.NewReader(string(body))))
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			got, _ := os.ReadFile(path)
			if saved := strings.Contains(string(got), "Name=Mine"); saved != (tt.want == http.StatusOK) {
				t.Errorf("saved = %v, file:\n%s", saved, got)
			}
			if tt.want == http.StatusOK && !strings.Contains(string(got), "X=2") {
				t.Error("the client's other settings were lost")
			}
		})
	}
}
