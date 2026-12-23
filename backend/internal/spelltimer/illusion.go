package spelltimer

import (
	"github.com/jasonsoprovich/pq-companion/backend/internal/buffmod"
	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
)

// Self-only player illusions last at least an hour (EQMacEmu
// Mob::CalcBuffDuration, ikiris PR #510, merged 2026-12-16): after duration
// focuses, a result under 600 ticks is raised to 600. Only spells whose base
// DB duration is at least 100 ticks qualify, so low-level clickies (Mask of
// Deception) get the hour while short combat forms and bard songs don't.
const (
	playerIllusionFloorSecs   = 600 * eqTickSeconds
	playerIllusionMinBaseTics = 100
	spellMinorIllusion        = 287
	spellIllusionTree         = 601
)

// isPlayerIllusionSpell mirrors EQMacEmu's IsPlayerIllusionSpell: a
// self-only spell with an illusion effect, minus Minor Illusion and
// Illusion: Tree.
func isPlayerIllusionSpell(spell *db.Spell) bool {
	if spell.TargetType != targetTypeSelf ||
		spell.ID == spellMinorIllusion || spell.ID == spellIllusionTree {
		return false
	}
	return buffmod.HasIllusionEffect(spell.EffectIDs[:])
}

// playerIllusionFloor applies the one-hour floor to durationSecs. A
// self-only spell always lands on its caster, so no caster check is needed.
// Permanent Illusion's longer override is already in durationSecs and
// passes through untouched.
func playerIllusionFloor(spell *db.Spell, durationSecs float64) float64 {
	if durationSecs <= 0 || durationSecs >= playerIllusionFloorSecs ||
		spell.BuffDuration < playerIllusionMinBaseTics ||
		isBardSong(spell) || !isPlayerIllusionSpell(spell) {
		return durationSecs
	}
	return playerIllusionFloorSecs
}
