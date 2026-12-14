package chatwindow

import (
	"testing"
	"time"
)

func TestLevelCon(t *testing.T) {
	cases := []struct {
		player, npc int
		want        string
	}{
		{60, 60, ConWhite}, {60, 61, ConYellow}, {60, 62, ConYellow}, {60, 63, ConRed},
		{60, 59, ConBlue}, {60, 45, ConBlue}, {60, 44, ConLightBlue}, {60, 40, ConLightBlue},
		{60, 39, ConGreen}, {5, 2, ConBlue}, {5, 1, ConGreen}, {11, 7, ConLightBlue},
		{11, 5, ConGreen}, {29, 27, ConBlue}, {65, 40, ConGreen},
	}
	for _, tc := range cases {
		if got := LevelCon(tc.player, tc.npc); got != tc.want {
			t.Errorf("LevelCon(%d, %d) = %s, want %s", tc.player, tc.npc, got, tc.want)
		}
	}
}

func TestConLineColor(t *testing.T) {
	kc := newKindClassifier()
	kc.setConOf(func(npc string) string {
		if npc == "a gnoll" {
			return LevelCon(60, 40)
		}
		return ""
	})
	c := kc.classifyLine(1000, "Osui",
		"a gnoll scowls at you, ready to attack -- You could probably win this fight.")
	if c.kind != KindMisc || c.con != ConLightBlue {
		t.Errorf("gnoll con: %+v", c)
	}
	c = kc.classifyLine(1000, "Osui", "a bat regards you indifferently -- looks like an even fight.")
	if c.con != "" {
		t.Errorf("unknown level colored: %+v", c)
	}
}

func TestDoTWearOff(t *testing.T) {
	kc := newKindClassifier()
	if k, _ := kc.classify(1000, "Osui", "Your Asphyxiate spell has worn off."); k != KindSpells {
		t.Errorf("unseen DoT wear-off: %s", k)
	}
	kc.classify(2000, "Osui", "a gnoll has taken 48 damage from your Asphyxiate.")
	if k, w := kc.classify(3000, "Osui", "Your Asphyxiate spell has worn off."); k != KindDoTs || w != WhoYou {
		t.Errorf("DoT wear-off: %s %s", k, w)
	}
	if k, _ := kc.classify(3000, "Osui", "Your Tashanian spell has worn off."); k != KindSpells {
		t.Errorf("other wear-off: %s", k)
	}
}

func TestZealSpamLeavesRaidSay(t *testing.T) {
	for _, msg := range []string{
		"Soandso tells the raid,  'ZEALTAG | SLOW | Kaas Thox Xi Aten Ha Ra | 131'",
		"Soandso tells the group, 'ZT | MEZ | a gnoll | 12'",
		"Soandso tells the raid,  'ZEAL_MAP: /map marker 1620 -240 Tunare'",
	} {
		l := lineFromLog(time.Unix(1, 0), msg, "Osui", newKindClassifier())
		if l.Channel != ChannelOther || l.Kind != KindZeal || l.Text == "" {
			t.Errorf("%q: %+v", msg, l)
		}
	}
	l := lineFromLog(time.Unix(1, 0), "Soandso tells the raid,  'ZEALOTS assemble'", "Osui", nil)
	if l.Channel != ChannelRaid {
		t.Errorf("ordinary raid line moved: %+v", l)
	}
}
