package spelltimer

import (
	"testing"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
)

// Dark Cloak of the Sky (27731) clicks Haste (998) for a flat hour since the
// 2026-12-16 patch. Haste is also on other items, so only carrying the cloak
// gets the override; otherwise the formula duration stands.
func TestClickBuffOverride_DarkCloakHaste(t *testing.T) {
	tests := []struct {
		name  string
		owned []int
		hour  bool
	}{
		{"cloak carried", []int{27731}, true},
		{"cloak not carried", []int{12345}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := ownershipEngine(t, tt.owned)
			now := time.Now()
			e.mu.Lock()
			e.lastCastSpell = "Haste"
			e.lastCastAt = now
			e.mu.Unlock()
			e.onSpellLanded(now, logparser.SpellLandedData{
				Kind:      logparser.SpellLandedKindYou,
				SpellName: "Haste",
			})
			timers := e.GetState().Timers
			if len(timers) != 1 {
				t.Fatalf("want one Haste timer, got %+v", timers)
			}
			got := timers[0].DurationSeconds
			if tt.hour && got != clickBuffOverrideSecs {
				t.Fatalf("duration = %v, want %v", got, clickBuffOverrideSecs)
			}
			if !tt.hour && got == clickBuffOverrideSecs {
				t.Fatalf("override applied without the cloak")
			}
		})
	}
}
