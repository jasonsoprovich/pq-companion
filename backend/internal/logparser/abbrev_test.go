package logparser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChatNormalizer(t *testing.T) {
	n := NewChatNormalizer("Jas", "")
	n.Normalize("Channels: 1=Seechanters(2),2=General(614),3=Lfg(628)")
	tests := []struct{ in, want string }{
		{"[G] [Xues]: 53 cleric lfg", "Xues tells the guild, '53 cleric lfg'"},
		{"[G] [Jas]: hi all", "You say to your guild, 'hi all'"},
		{"[P] [Bob]: inc", "Bob tells the group, 'inc'"},
		{"[P] [Jas]: inc", "You tell your party, 'inc'"},
		{"[R] [Bengins]: all good", "Bengins tells the raid, 'all good'"},
		{"[R] [Jas]: ok", "You tell your raid, 'ok'"},
		{"[S] [a gnoll]: Hail", "a gnoll says, 'Hail'"},
		{"[S] [Jas]: Hail", "You say, 'Hail'"},
		{"[Sh] [Bob]: train", "Bob shouts, 'train'"},
		{"[A] [Bob]: WTS Bone Chips", "Bob auctions, 'WTS Bone Chips'"},
		{"[O] [Bob]: lol", "Bob says out of character, 'lol'"},
		{"[O] [Jas]: lol", "You say out of character, 'lol'"},
		{"[B] [GM]: reboot", "GM BROADCASTS, 'reboot'"},
		{"[Fr] [Bob]: hey", "Bob tells you, 'hey'"},
		{"[To] [Bob]: hey", "You told Bob, 'hey'"},
		{"[2] [Bob]: wts", "Bob tells General:2, 'wts'"},
		{"[3] [Jas]: lfg", "You tell Lfg:3, 'lfg'"},
		{"[9] [Bob]: x", "Bob tells Channel9:9, 'x'"},
		{"[G] [Xues]: it's 'quoted'", "Xues tells the guild, 'it's 'quoted''"},
		// Not abbreviated chat.
		{"You have entered The North Karana.", "You have entered The North Karana."},
		{"[AFK Kick] something", "[AFK Kick] something"},
		{"[1-100]: 57 rolled by Bob.", "[1-100]: 57 rolled by Bob."},
	}
	for _, tt := range tests {
		if got := n.Normalize(tt.in); got != tt.want {
			t.Errorf("Normalize(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestChatNormalizerNil(t *testing.T) {
	var n *ChatNormalizer
	if got := n.Normalize("[G] [Jas]: hi"); got != "Jas tells the guild, 'hi'" {
		t.Errorf("nil normalizer: %q", got)
	}
	if got := n.Normalize("Channels: 1=General(3)"); got != "Channels: 1=General(3)" {
		t.Errorf("nil normalizer channels: %q", got)
	}
}

func TestChatNormalizerReadsBackChannels(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "eqlog_Jas_pq.proj.txt")
	log := "[Mon Apr 13 06:00:00 2026] Channels: 1=General(789),2=Ports(796)\n" +
		"[Mon Apr 13 06:00:01 2026] You have entered Qeynos.\n"
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	n := NewChatNormalizerForLog(path)
	if got := n.Normalize("[2] [Jas]: wtb port"); got != "You tell Ports:2, 'wtb port'" {
		t.Errorf("got %q", got)
	}
}

func TestCharacterFromLogPath(t *testing.T) {
	for in, want := range map[string]string{
		"C:/EQ/eqlog_Jas_pq.proj.txt":          "Jas",
		"eqlog_Jas_pq.proj.2026-12-01.bak.zip": "Jas",
		"/x/notalog.txt":                       "",
	} {
		if got := CharacterFromLogPath(in); got != want {
			t.Errorf("CharacterFromLogPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizedParseLine(t *testing.T) {
	n := NewChatNormalizer("Jas", "")
	ev, ok := n.ParseLine("[Mon Apr 13 06:00:00 2026] [1-100]: 57 rolled by Bob.")
	if !ok || ev.Type != EventRollResult {
		t.Fatalf("roll: ok=%v type=%v", ok, ev.Type)
	}
	d := ev.Data.(RollResultData)
	if d.Min != 1 || d.Max != 100 || d.Value != 57 || d.Roller != "Bob" {
		t.Errorf("roll data %+v", d)
	}
	ev, ok = n.ParseLine("[Mon Apr 13 06:00:00 2026] [Fr] [Bob]: hey")
	if ok && ev.Message != "Bob tells you, 'hey'" {
		t.Errorf("message not normalized: %q", ev.Message)
	}
}
