package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeTTSPronunciations(t *testing.T) {
	long := strings.Repeat("é", 150)
	emoji := strings.Repeat("😀", 120)
	in := []TTSPronunciation{
		{Text: "  Vex \t  Thal ", Spoken: " Vecks  Thall ", Enabled: true},
		{Text: "   ", Spoken: "dropped", Enabled: true},
		{Text: "a", Spoken: "", Enabled: false},
		{Text: long, Spoken: emoji, Enabled: true},
	}
	got := normalizeTTSPronunciations(in)
	want := []TTSPronunciation{
		{Text: "Vex Thal", Spoken: "Vecks Thall", Enabled: true},
		{Text: "a", Spoken: "", Enabled: false},
		{Text: strings.Repeat("é", 100), Spoken: strings.Repeat("😀", 100), Enabled: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v", got, want)
	}

	many := make([]TTSPronunciation, MaxTTSPronunciations+20)
	for i := range many {
		many[i] = TTSPronunciation{Text: "x", Enabled: true}
	}
	if n := len(normalizeTTSPronunciations(many)); n != MaxTTSPronunciations {
		t.Errorf("row cap: got %d, want %d", n, MaxTTSPronunciations)
	}
	if got := normalizeTTSPronunciations(nil); got != nil {
		t.Errorf("nil list: got %#v, want nil", got)
	}
}

func TestTTSPronunciations_LoadAndUpdateNormalize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	const raw = `preferences:
  tts_pronunciations:
    - text: "  Cazic   Thule "
      spoken: " Kaz ick  Thool "
      enabled: true
    - text: ""
      spoken: "gone"
      enabled: true
`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	want := []TTSPronunciation{{Text: "Cazic Thule", Spoken: "Kaz ick Thool", Enabled: true}}
	if got := m.Get().Preferences.TTSPronunciations; !reflect.DeepEqual(got, want) {
		t.Errorf("after load: got %#v, want %#v", got, want)
	}

	c := m.Get()
	c.Preferences.TTSPronunciations = []TTSPronunciation{
		{Text: " Xi`Geruonask ", Spoken: "zye geh roo oh nask", Enabled: false},
		{Text: "", Spoken: "x", Enabled: true},
	}
	if err := m.Update(c); err != nil {
		t.Fatalf("Update: %v", err)
	}
	want = []TTSPronunciation{{Text: "Xi`Geruonask", Spoken: "zye geh roo oh nask", Enabled: false}}
	if got := m.Get().Preferences.TTSPronunciations; !reflect.DeepEqual(got, want) {
		t.Errorf("after update: got %#v, want %#v", got, want)
	}
	m2, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := m2.Get().Preferences.TTSPronunciations; !reflect.DeepEqual(got, want) {
		t.Errorf("after reload: got %#v, want %#v", got, want)
	}

	c = m2.Get()
	c.Preferences.TTSPronunciations = nil
	if err := m2.Update(c); err != nil {
		t.Fatalf("clear: %v", err)
	}
	m3, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("reload after clear: %v", err)
	}
	if got := m3.Get().Preferences.TTSPronunciations; len(got) != 0 {
		t.Errorf("after clear: got %#v, want empty", got)
	}
}

// The Settings page clears the list by sending null; DecodeOver must wipe
// the current list rather than keep it.
func TestTTSPronunciations_DecodeOverNullClears(t *testing.T) {
	c := Config{}
	c.Preferences.TTSPronunciations = []TTSPronunciation{{Text: "a", Spoken: "b", Enabled: true}}
	if err := DecodeOver(&c, []byte(`{"preferences":{"tts_pronunciations":null}}`)); err != nil {
		t.Fatalf("DecodeOver: %v", err)
	}
	if len(c.Preferences.TTSPronunciations) != 0 {
		t.Errorf("got %#v, want cleared", c.Preferences.TTSPronunciations)
	}
	if err := DecodeOver(&c, []byte(`{"preferences":{"tts_pronunciations":[{"text":"x","spoken":"y","enabled":true}]}}`)); err != nil {
		t.Fatalf("DecodeOver: %v", err)
	}
	if len(c.Preferences.TTSPronunciations) != 1 {
		t.Errorf("got %#v, want one row", c.Preferences.TTSPronunciations)
	}
}
