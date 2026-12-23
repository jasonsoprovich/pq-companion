package spelltimer

import (
	"testing"

	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
)

func illusionTestSpell(id, targetType, buffTicks int, bardOnly bool) *db.Spell {
	s := &db.Spell{ID: id, TargetType: targetType, BuffDuration: buffTicks}
	s.EffectIDs[0] = 58
	for i := range s.ClassLevels {
		s.ClassLevels[i] = 255
	}
	if bardOnly {
		s.ClassLevels[7] = 20
	} else {
		s.ClassLevels[13] = 20 // enchanter
	}
	return s
}

func TestPlayerIllusionFloor(t *testing.T) {
	tests := []struct {
		name  string
		spell *db.Spell
		in    float64
		want  float64
	}{
		{"self illusion raised to an hour", illusionTestSpell(585, 6, 360, false), 2160, 3600},
		{"low click level still qualifies", illusionTestSpell(585, 6, 360, false), 300, 3600},
		{"short base duration untouched", illusionTestSpell(2128, 6, 4, false), 24, 24},
		{"minor illusion excluded", illusionTestSpell(287, 6, 360, false), 2160, 2160},
		{"illusion tree excluded", illusionTestSpell(601, 6, 360, false), 2160, 2160},
		{"bard song excluded", illusionTestSpell(9000, 6, 360, true), 2160, 2160},
		{"not self-only", illusionTestSpell(9001, 5, 360, false), 2160, 2160},
		{"permanent illusion kept", illusionTestSpell(585, 6, 360, false), 60000, 60000},
		{"zero duration kept", illusionTestSpell(585, 6, 360, false), 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := playerIllusionFloor(tt.spell, tt.in); got != tt.want {
				t.Errorf("playerIllusionFloor = %v, want %v", got, tt.want)
			}
		})
	}
}
