package pipertts

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Voice/engine compatibility.
//
// In November 2026 the rhasspy/piper-voices repo on Hugging Face began
// retraining voices (en_US-amy-medium among them) with Piper 1.5+. Their
// .onnx.json configs now map multi-character "vowel cluster" phonemes such as
// "aɪ" and "eɪ" to single ids, and the models were trained on those merged
// tokens. The frozen 2023 standalone piper.exe (v1.2.0) requires every
// phoneme key to be one codepoint, so it refuses to load such a voice with
// `"aɪ" is not a single codepoint`. Stripping the clusters out of the config
// would let it load but garble every diphthong ("I", "my", "say"), so instead
// we detect the mismatch and tell the user how to fix it: use the maintained
// Python piper (piper1-gpl, which speaks the same -m/-f/stdin CLI) or download
// the voice's pre-retrain version.

// LegacyVoiceRevision is the last piper-voices commit before the retrain; the
// voice files at this revision load in the 2023 standalone piper.exe.
const LegacyVoiceRevision = "e7229f7d33a10e145e109b886d661984201ac3c4"

// legacyVoiceMsg is shown when a new-format voice meets the old standalone exe.
const legacyVoiceMsg = "this voice was made for Piper 1.5+ and won't load in " +
	"the 2023 standalone piper.exe — install the Python piper " +
	"(pip install piper-tts) and point at its piper.exe, or download the " +
	"older copy of this voice (see the voice catalog link above)"

// maxVoiceConfigBytes bounds how much of a voice config we read. Real configs
// are tens of KB; this only guards against pointing at something huge.
const maxVoiceConfigBytes = 8 << 20

// voiceConfigNeedsClusters reports whether the voice config at path uses
// multi-codepoint phonemes, which only Piper 1.5+ can load. Any read or parse
// failure returns false: compatibility is advisory and must never make an
// otherwise-working install look broken.
func voiceConfigNeedsClusters(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxVoiceConfigBytes))
	if err != nil {
		return false
	}
	var cfg struct {
		PhonemeIDMap  map[string]json.RawMessage `json:"phoneme_id_map"`
		VowelClusters [][]string                 `json:"vowel_clusters"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return false
	}
	if len(cfg.VowelClusters) > 0 {
		return true
	}
	for k := range cfg.PhonemeIDMap {
		if utf8.RuneCountInString(k) > 1 {
			return true
		}
	}
	return false
}

var versionRe = regexp.MustCompile(`(\d+)\.(\d+)(?:\.\d+)?`)

// isLegacyPiperVersion reports whether a "--version" string belongs to a Piper
// older than 1.5 (the 2023 standalone prints a bare "1.2.0"; the Python
// piper1-gpl prints "piper 1.9.1"). An unparseable or empty string returns
// false — an unknown version is never treated as incompatible.
func isLegacyPiperVersion(v string) bool {
	m := versionRe.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major < 1 || (major == 1 && minor < 5)
}

// friendlySynthError rewrites a known piper stderr failure into an actionable
// message. Returns "" when the stderr isn't recognized.
func friendlySynthError(stderr string) string {
	if strings.Contains(stderr, "is not a single codepoint") {
		return legacyVoiceMsg
	}
	return ""
}
