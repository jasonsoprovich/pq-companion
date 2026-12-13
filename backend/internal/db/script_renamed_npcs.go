package db

import "strings"

// ScriptRenamedNPCs maps names that exist only at runtime to the npc_types
// row the server actually spawned. A quest script can pass a name override
// to eq.spawn2, so the mob carries that name in game while npc_types still
// holds the original. A lookup by the in-game name finds nothing, and the
// overlay shows "No NPC database record". Keyed by zone short name, then by
// the db-name form (spaces→underscores); fetchVariants (overlay/npc.go)
// adds these rows as script-spawned candidates.
//
// Plane of Time B (SecretsOTheP/quests potimeb/encounters/Phase1*.lua,
// Phase2.lua, Phase3.lua): when a raid has already killed a boss earlier in
// its lockout, the encounter respawns that boss as a "Shadow_of_..." copy
// with its loot cleared (ClearItemList). It is the same npc type, so stats
// and abilities match the original. The loot table does not apply.
var ScriptRenamedNPCs = map[string]map[string][]int{
	"potimeb": {
		// Phase 1
		"Shadow_of_Kazrok": {223018}, // Kazrok_of_Fire
		"Shadow_of_Rythor": {223029}, // Rythor_of_the_Undead
		"Shadow_of_Terlok": {223032}, // Terlok_of_Earth
		"Shadow_of_Anar":   {223037}, // Anar_of_Water
		"Shadow_of_Neimon": {223044}, // Neimon_of_Air
		// Phase 2
		"Shadow_of_the_Overseer":  {223072}, // Earthen_Overseer
		"Shadow_of_the_War_Beast": {223073}, // Gutripping_War_Beast
		"Shadow_of_the_Emissary":  {223074}, // War_Shapen_Emissary
		"Shadow_of_the_Warlord":   {223075}, // Windshapen_Warlord_of_Air
		"Shadow_of_Ralthos":       {223076}, // Ralthos_Enrok
		// Phase 3
		"Shadow_of_the_Ferocious_Warboar": {223084},
		"Shadow_of_Blackheart":            {223083},
		"Shadow_of_Xeroan":                {223090},
		"Shadow_of_Kraksmaal":             {223091},
		"Shadow_of_the_Deadly_Warboar":    {223096},
		"Shadow_of_Skullsmash":            {223097},
		"Shadow_of_Herlsoakian":           {223101},
		"Shadow_of_Sinrunal":              {223105},
		"Shadow_of_Rianit":                {223109},
		"Shadow_of_a_Needletusk_Warboar":  {223108},
		"Shadow_of_Xerskel":               {223115},
		"Shadow_of_Dersool":               {223116},
		"Shadow_of_the_Squad_Leader":      {223124},
		"Shadow_of_the_Dark_Knight":       {223123},
		"Shadow_of_the_Champion":          {223132},
		"Shadow_of_Dreamwarp":             {223131},
		"Shadow_of_the_Avatar":            {223134},
		"Shadow_of_the_Guardian":          {223133},
	},
}

// IsLootClearedScriptCopy reports whether displayName (spaces or
// underscores) in zoneShort is one of the ScriptRenamedNPCs copies, all of
// which have their loot cleared at spawn.
func IsLootClearedScriptCopy(zoneShort, displayName string) bool {
	_, ok := ScriptRenamedNPCs[zoneShort][strings.ReplaceAll(displayName, " ", "_")]
	return ok
}
