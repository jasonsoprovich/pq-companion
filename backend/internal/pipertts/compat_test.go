package pipertts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsLegacyPiperVersion(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"1.2.0", true},        // 2023 standalone piper.exe
		{"piper 1.9.1", false}, // pip piper1-gpl
		{"piper 1.5.0", false},
		{"1.4.2", true},
		{"0.9", true},
		{"2.0.0", false},
		{"", false},
		{"garbage", false},
	}
	for _, c := range cases {
		if got := isLegacyPiperVersion(c.in); got != c.want {
			t.Errorf("isLegacyPiperVersion(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestVoiceConfigNeedsClusters(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, body string
		want       bool
	}{
		{"legacy", `{"phoneme_id_map":{"a":[1],"ɪ":[2]}}`, false},
		{"cluster key", `{"phoneme_id_map":{"a":[1],"aɪ":[161]}}`, true},
		{"vowel_clusters", `{"phoneme_id_map":{"a":[1]},"vowel_clusters":[["a","ɪ"]]}`, true},
		{"bad json", `{nope`, false},
	}
	for _, c := range cases {
		p := filepath.Join(dir, c.name+".onnx.json")
		if err := os.WriteFile(p, []byte(c.body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := voiceConfigNeedsClusters(p); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if voiceConfigNeedsClusters(filepath.Join(dir, "missing.json")) {
		t.Error("missing file should report false")
	}
}

func TestFriendlySynthError(t *testing.T) {
	raw := `[2026-12-14 10:56:55.827] [piper] [error] "aɪ" is not a single codepoint (ids=161,)`
	if got := friendlySynthError(raw); !strings.Contains(got, "Piper 1.5+") {
		t.Errorf("unexpected friendly message: %q", got)
	}
	if got := friendlySynthError("some other failure"); got != "" {
		t.Errorf("unrecognized stderr should map to empty, got %q", got)
	}
}
