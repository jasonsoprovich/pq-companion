package config

import (
	"strings"
	"unicode/utf8"
)

// TTSPronunciation is one "phonetic transform": every spoken alert replaces
// whole-word, case-insensitive matches of Text with Spoken before it is
// spoken (GINA/EQNag-style). Spoken may be empty, which drops the word.
// The matching itself happens in the frontend (lib/ttsPronunciations.ts).
type TTSPronunciation struct {
	Text    string `yaml:"text" json:"text"`
	Spoken  string `yaml:"spoken" json:"spoken"`
	Enabled bool   `yaml:"enabled" json:"enabled"`
}

const (
	// MaxTTSPronunciations caps the list; extra rows are dropped.
	MaxTTSPronunciations = 500
	// MaxTTSPronunciationRunes caps each field, counted in runes (code
	// points), matching the frontend's [...s].length.
	MaxTTSPronunciationRunes = 100
)

// normalizePronunciationField trims, collapses internal whitespace runs to
// one space, and caps at MaxTTSPronunciationRunes. Mirrored exactly by the
// frontend normalizePronunciation.
func normalizePronunciationField(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > MaxTTSPronunciationRunes {
		s = strings.TrimSpace(string([]rune(s)[:MaxTTSPronunciationRunes]))
	}
	return s
}

// normalizeTTSPronunciations returns the cleaned list: fields normalized,
// rows with an empty Text dropped, capped at MaxTTSPronunciations. Disabled
// rows and empty Spoken are kept. Returns nil for an empty result.
func normalizeTTSPronunciations(in []TTSPronunciation) []TTSPronunciation {
	var out []TTSPronunciation
	for _, p := range in {
		p.Text = normalizePronunciationField(p.Text)
		p.Spoken = normalizePronunciationField(p.Spoken)
		if p.Text == "" {
			continue
		}
		out = append(out, p)
		if len(out) == MaxTTSPronunciations {
			break
		}
	}
	return out
}

// pronunciationsEqual reports whether two lists are identical.
func pronunciationsEqual(a, b []TTSPronunciation) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
