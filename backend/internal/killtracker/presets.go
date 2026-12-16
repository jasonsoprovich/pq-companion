package killtracker

import (
	"fmt"
	"regexp"
)

// Preset is a built-in, ready-made set of counters for a known event.
//
// Every preset is taken from Project Quarm's own quest scripts
// (SecretsOTheP/quests), not upstream EQMacEmu/quests — Quarm has rewritten
// several of these encounters (Bertox, Coirnav, Fennin) with different
// announcement text, and removed the guard-count gates from Neffiken, Gurebk
// and Jeplak entirely. Re-check the script before changing a preset.
type Preset struct {
	Key         string       `json:"key"`
	Name        string       `json:"name"`
	Zone        string       `json:"zone"`
	Description string       `json:"description"`
	Counters    []CounterDef `json:"counters"`
}

// Presets returns every built-in preset, in display order.
func Presets() []Preset {
	return []Preset{
		bertoxPreset(),
		coirnavPreset(),
		fenninPreset(),
		stoneRingPreset(),
		mudRingPreset(),
		vineRingPreset(),
		dustRingPreset(),
		stonruakPreset(),
		drornokPreset(),
		poTimePhase3Preset(),
	}
}

func presetByKey(key string) (Preset, bool) {
	for _, p := range Presets() {
		if p.Key == key {
			return p, true
		}
	}
	return Preset{}, false
}

// stalePresetPatterns lists line patterns that older builds installed from a
// preset before the server changed its text. Installed counters keep their
// own copy of each pattern, so upgradePresetDef swaps in the current preset's
// pattern wherever the stored one is still one of these. Anything else is a
// user edit and is left alone.
var stalePresetPatterns = map[string]map[string]bool{
	// Quests 2026-10-25 Stone Ring rework replaced every ring emote.
	"stonering": {
		"": true,
		"The ground shudders as stone fortifications are summoned forth": true,
		`The Rock Monstrosity crumbles into mounds of rubble\.`:          true,
		"A gigantic formation of rocks appears":                          true,
		"As the last of the stone heaps collapses":                       true,
		`(?i)(?:Peregrin Rockskull|an Encrusted Dirt Cloud) (?:has been slain by .+!|died\.)|slain (?:Peregrin Rockskull|an Encrusted Dirt Cloud)!`: true,
		// Before the counters also reset when the ring is completed.
		"The Stone Ring has reset; you may attempt it again": true,
		"The Rock Monstrosity crashes apart, its weight shaking the temple|A gigantic formation of rocks appears|The Stone Ring has reset; you may attempt it again": true,
	},
}

// stalePresetClockTimings lists, per preset, clock timings that older builds
// installed before the server changed an encounter's clock. An installed
// clock whose duration and mark offsets still equal one of these takes the
// current preset's timings; a clock the user retimed is left alone.
var stalePresetClockTimings = map[string][]Clock{
	// Quests 2026-12-03: Coirnav's event window went from 900s to 1500s.
	"coirnav": {{DurationSecs: 900, Marks: coirnavMarks(900)}},
}

// sameClockTimings reports whether a and b have the same duration and the
// same mark offsets in order.
func sameClockTimings(a, b Clock) bool {
	if a.DurationSecs != b.DurationSecs || len(a.Marks) != len(b.Marks) {
		return false
	}
	for i := range a.Marks {
		if a.Marks[i].AtSecs != b.Marks[i].AtSecs {
			return false
		}
	}
	return true
}

// upgradePresetDef refreshes stale preset patterns and clock timings in an
// installed counter. It matches the counter to its preset counter by name and
// reports whether anything changed.
func upgradePresetDef(def CounterDef) (CounterDef, bool) {
	stale := stalePresetPatterns[def.Preset]
	staleClocks := stalePresetClockTimings[def.Preset]
	if stale == nil && staleClocks == nil {
		return def, false
	}
	p, _ := presetByKey(def.Preset)
	var cur *CounterDef
	for i := range p.Counters {
		pc := &p.Counters[i]
		if (def.PresetCounter != "" && pc.PresetCounter == def.PresetCounter) ||
			(def.PresetCounter == "" && pc.Name == def.Name) {
			cur = pc
		}
	}
	if cur == nil {
		return def, false
	}
	changed := false
	swap := func(have *string, want string) {
		if *have != want && stale[*have] {
			*have = want
			changed = true
		}
	}
	swap(&def.Pattern, cur.Pattern)
	swap(&def.ResetPattern, cur.ResetPattern)
	if len(def.Syncs) == len(cur.Syncs) {
		def.Syncs = append([]SyncRule(nil), def.Syncs...)
		for i := range def.Syncs {
			swap(&def.Syncs[i].Pattern, cur.Syncs[i].Pattern)
		}
	} else if presetSyncsUntouched(def.Syncs, cur.Syncs, stale) {
		// The preset gained or dropped sync lines; take its list when every
		// stored rule is still a stale or current preset rule (no user edit).
		def.Syncs = append([]SyncRule(nil), cur.Syncs...)
		changed = true
	}
	if def.Clock != nil && cur.Clock != nil {
		clock := *def.Clock
		if len(clock.Marks) == len(cur.Clock.Marks) {
			clock.Marks = append([]ClockMark(nil), clock.Marks...)
			for i := range clock.Marks {
				swap(&clock.Marks[i].Pattern, cur.Clock.Marks[i].Pattern)
			}
		}
		if len(clock.StopPatterns) == len(cur.Clock.StopPatterns) {
			clock.StopPatterns = append([]string(nil), clock.StopPatterns...)
			for i := range clock.StopPatterns {
				swap(&clock.StopPatterns[i], cur.Clock.StopPatterns[i])
			}
		}
		for _, old := range staleClocks {
			if sameClockTimings(clock, old) && !sameClockTimings(clock, *cur.Clock) &&
				len(clock.Marks) == len(cur.Clock.Marks) {
				clock.DurationSecs = cur.Clock.DurationSecs
				clock.Marks = append([]ClockMark(nil), clock.Marks...)
				for i := range clock.Marks {
					clock.Marks[i].AtSecs = cur.Clock.Marks[i].AtSecs
				}
				changed = true
				break
			}
		}
		def.Clock = &clock
	}
	return def, changed
}

// presetSyncsUntouched reports whether every stored sync rule is one the
// preset shipped: a stale pattern, or a current rule unchanged.
func presetSyncsUntouched(have, want []SyncRule, stale map[string]bool) bool {
	for _, h := range have {
		known := stale[h.Pattern]
		for _, w := range want {
			if h == w {
				known = true
			}
		}
		if !known {
			return false
		}
	}
	return true
}

// slainPattern matches any of the log's death forms for one NPC display name
// ("X has been slain by Y!", "You have slain X!", "X died.") without matching
// the combat lines that also carry the name.
func slainPattern(name string) string {
	q := regexp.QuoteMeta(name)
	return fmt.Sprintf(`(?i)^(?:%s (?:has been slain by .+!|died\.|has died\.)|(?:You have|\S+ has) slain %s!)$`, q, q)
}

// bertoxPreset models the Bertoxxulous event in the Crypt of Decay
// (codecay/encounters/Bertox.lua):
//
//   - Killing #Spectre_of_Corruption starts the event: trash spawns enable
//     350s later, the expiry warning lands 300s before the 7380s deadline.
//   - Each event Knight/Priest/Necromancer of Decay (and Elite) death bumps
//     the trash count; an Adan king spawns at 44/48/52/56 and 84/88/92/96
//     (nothing between 57 and 83), each announced zone-wide by name —
//     "We call to you, corrupted King of Lxanvom, <Name>! ..." (upstream
//     EQMacEmu ends the name with "," instead of "!"; both match).
//   - Every king death is announced zone-wide ("The corrupted king, <Name>,
//     falls."), so kings are counted from that line rather than kill lines,
//     which only reach players nearby. All eight first-tier kings dead
//     spawns the last four; all twelve spawns Bertoxxulous.
func bertoxPreset() Preset {
	trashBosses := []struct {
		at   int
		name string
	}{
		{44, "Darwol Adan"}, {48, "Feig Adan"}, {52, "Xhut Adan"}, {56, "Kavilis Adan"},
		{84, "Raddi Adan"}, {88, "Wavadozzik Adan"}, {92, "Zandal Adan"}, {96, "Akkapan Adan"},
	}
	var milestones []Milestone
	var syncs []SyncRule
	for _, b := range trashBosses {
		milestones = append(milestones, Milestone{At: b.at, Label: b.name + " spawns"})
		syncs = append(syncs, SyncRule{
			Pattern: fmt.Sprintf(`King of Lxanvom, %s[,!]`, regexp.QuoteMeta(b.name)),
			SetTo:   b.at,
		})
	}

	const (
		group = "Bertoxxulous"
		zone  = "The Crypt of Decay"
		// Spectre of Corruption's death emote — the event's real start.
		spectreDeath = `Crazed laughter is heard as you notice a foul creature standing before you`
		// Trash spawns enable 350s after the Spectre dies.
		trashStart = `Great soldiers of decay you are summoned forth`
		// The expiry warning, 300s before the 7380s deadline.
		expireWarning = `Your time is close in coming to an end`
		expired       = `Perhaps you would care to try when you are more powerful fools`
		bertoxDead    = `Bertoxxulous has been defeated`
	)
	reset := spectreDeath + "|" + trashStart

	return Preset{
		Key:  "bertox",
		Name: "Bertoxxulous",
		Zone: "Crypt of Decay",
		Description: "Event trash toward the eight trash-spawned Adan kings, Adan kills " +
			"toward the final four and Bertoxxulous, and the 123-minute event clock. " +
			"Resyncs from the zone-wide boss emotes.",
		Counters: []CounterDef{
			{
				Name:          "Event trash",
				PresetCounter: "trash",
				Group:         group,
				Enabled:       true,
				Mobs: []string{
					"Knight of Decay", "Priest of Decay", "Necromancer of Decay",
					"Elite Knight of Decay", "Elite Priest of Decay", "Elite Necromancer of Decay",
				},
				Zone:         zone,
				Goal:         96,
				Milestones:   milestones,
				WarnBefore:   2,
				Syncs:        syncs,
				ResetPattern: reset,
				Clock: &Clock{
					Label:        "Event time left",
					DurationSecs: 7380,
					Marks: []ClockMark{
						{Pattern: spectreDeath, AtSecs: 0},
						{Pattern: trashStart, AtSecs: 350},
						{Pattern: expireWarning, AtSecs: 7080},
					},
					StopPatterns: []string{expired, bertoxDead},
				},
				AlertOverlay: true,
			},
			{
				Name:          "Adan kings",
				PresetCounter: "kings",
				Group:         group,
				Enabled:       true,
				Pattern:       `^The corrupted king, .+, falls\.`,
				Zone:          zone,
				Goal:          12,
				Milestones: []Milestone{
					{At: 8, Label: "Final four Adan kings spawn"},
					{At: 12, Label: "Bertoxxulous spawns"},
				},
				Syncs: []SyncRule{
					{Pattern: regexp.QuoteMeta("We call to you the last corrupted Kings of Lxanvom"), SetTo: 8},
					{Pattern: regexp.QuoteMeta("A sinister vision enters your mind of a faceless one"), SetTo: 12},
				},
				ResetPattern: reset,
				AlertOverlay: true,
			},
		},
	}
}

// coirnavPreset models Coirnav in the Plane of Water
// (powater/encounters/Coirnav.lua): killing the Guardian starts a hard
// 25-minute deadline for the whole event (15 before the 2026-12-16 patch).
// Three timed waves (0s, 180s, 300s) of 25 vapor/ice/water fiends each — all
// 75 must die before Pwelon, Nrinda and Vamuil are summoned. Time warnings
// land 5, 3 and 1 minutes before the deadline (20, 22 and 24 minutes).
func coirnavPreset() Preset {
	return Preset{
		Key:  "coirnav",
		Name: "Coirnav",
		Zone: "Plane of Water",
		Description: "The 75 fiends that unlock Pwelon, Nrinda and Vamuil, and the hard " +
			"25-minute event clock (resynced from each wave shout and time warning).",
		Counters: []CounterDef{
			{
				Name:          "Fiends",
				PresetCounter: "fiends",
				Group:         "Coirnav",
				Enabled:       true,
				Mobs:          []string{"a triloun vaporfiend", "a hraquis icefiend", "a regrua waterfiend"},
				Zone:          "Plane of Water",
				Goal:          75,
				Milestones: []Milestone{
					{At: 75, Label: "Pwelon, Nrinda and Vamuil spawn"},
				},
				WarnBefore: 5,
				Syncs: []SyncRule{
					{Pattern: regexp.QuoteMeta("Pwelon, Nrinda and Vamuil gather before Coirnav"), SetTo: 75},
				},
				ResetPattern: regexp.QuoteMeta("imbued to me by Povar!"),
				Clock: &Clock{
					Label:        "Event time left",
					DurationSecs: 1500,
					Marks:        coirnavMarks(1500),
					StopPatterns: []string{
						regexp.QuoteMeta("These waters reject you. Be banished from our domain!"),
						regexp.QuoteMeta("Coirnav, the Avatar of Water, has fallen!"),
					},
				},
				AlertOverlay: true,
			},
		},
	}
}

// coirnavMarks returns the Coirnav clock marks for an event of eventSecs:
// the three wave shouts at fixed offsets, and the three time warnings 300s,
// 180s and 60s before the deadline.
func coirnavMarks(eventSecs int) []ClockMark {
	return []ClockMark{
		{Pattern: regexp.QuoteMeta("imbued to me by Povar!"), AtSecs: 0},
		{Pattern: regexp.QuoteMeta("imbued to me by E`ci!"), AtSecs: 180},
		{Pattern: regexp.QuoteMeta("imbued to me by Tarew Marr!"), AtSecs: 300},
		{Pattern: regexp.QuoteMeta("The powers of Povar, E`ci and Tarew Marr are bound within me"), AtSecs: eventSecs - 300},
		{Pattern: regexp.QuoteMeta("Our power gathers, and your time dwindles"), AtSecs: eventSecs - 180},
		{Pattern: regexp.QuoteMeta("Your time is nearly spent! Finish what you began"), AtSecs: eventSecs - 60},
	}
}

// fenninPreset models Fennin Ro in the Plane of Fire
// (pofire/encounters/Fennin.lua): the Guardian's death starts a 17500s
// running clock with a warning every 45 minutes. Each stage spawns when the
// previous one is fully dead: 41 army trash, then 20 (four commanders plus
// trash), then the four-member Council of Fire, then Fennin. Each stage
// change is announced zone-wide.
func fenninPreset() Preset {
	const prefix = `All of Doomfire trembles as the voice of Fennin Ro booms, "`
	warnings := []string{
		"Norrathians! Your hunger for power has carried you into my realm.",
		"You presume to command powers beyond your understanding.",
		"The balance of power will not bend to your greed!",
		"Hear the roar of Doomfire!",
		"My restraint is nearly spent!",
		"Your time dwindles, Norrathians!",
	}
	start := regexp.QuoteMeta("The Guardian of Doomfire crashes to the scorched earth")
	marks := []ClockMark{{Pattern: start, AtSecs: 0}}
	for i, w := range warnings {
		marks = append(marks, ClockMark{Pattern: regexp.QuoteMeta(prefix + w), AtSecs: (i + 1) * 2700})
	}
	return Preset{
		Key:  "fennin",
		Name: "Fennin Ro",
		Zone: "Plane of Fire",
		Description: "The Doomfire army stages (41 → 61 → Council of Fire → Fennin) and the " +
			"~4h52m event clock, resynced from the stage emotes and 45-minute warnings.",
		Counters: []CounterDef{
			{
				Name:          "Doomfire army",
				PresetCounter: "army",
				Group:         "Fennin Ro",
				Enabled:       true,
				Mobs: []string{
					"a rage reaver of flame", "a chaos healer of flame", "a dark magus of flame",
					"a doomfire darkfiend", "a doomfire chaosfiend", "a doomfire ragefiend",
					"Azobian the Darklord", "Javonn the Overlord", "Hebabbilys the Ragelord", "Reaxnous the Chaoslord",
					"Chancellor Kirtra", "Chancellor Traxom", "Omni Magus Crato", "Warlord Prollaz",
				},
				Zone: "Plane of Fire",
				Goal: 65,
				Milestones: []Milestone{
					{At: 41, Label: "Commanders spawn (Azobian, Javonn, Hebabbilys, Reaxnous)"},
					{At: 61, Label: "Council of Fire spawns"},
					{At: 65, Label: "Fennin Ro spawns"},
				},
				WarnBefore: 3,
				Syncs: []SyncRule{
					{Pattern: regexp.QuoteMeta("The first ranks fall, but the roar of battle grows louder"), SetTo: 41},
					{Pattern: regexp.QuoteMeta("The commanders collapse beneath the onslaught"), SetTo: 61},
					{Pattern: regexp.QuoteMeta("The Council of Fire falls."), SetTo: 65},
				},
				ResetPattern: start,
				Clock: &Clock{
					Label:        "Event time left",
					DurationSecs: 17500,
					Marks:        marks,
					StopPatterns: []string{
						regexp.QuoteMeta("Fennin Ro, the Tyrant of Fire, falls!"),
						regexp.QuoteMeta("Carry the memory of this failure back to your world"),
					},
				},
				AlertOverlay: true,
			},
		},
	}
}

// stoneRingPreset models the Stone Ring in the Plane of Earth
// (poeartha/encounters/StoneRing.lua): each of the four trigger mobs
// summons a batch of fortifications (43 total); the 43rd death crumbles the
// Rock Monstrosity. Killing it starts 24 stone heaps in waves of four, then
// Peregrin Rockskull (or an Encrusted Dirt Cloud) rises. The ring fails 98
// minutes after it starts. The quests 2026-10-25 rework moved the ring's
// messages to zone-wide emotes and added a failure emote; each pattern also
// accepts the older temple-only (200 unit) text.
func stoneRingPreset() Preset {
	const (
		group  = "Stone Ring"
		zone   = "Plane of Earth"
		forts  = "Massive slabs of stone wrench themselves from the earth|The ground shudders as stone fortifications are summoned forth"
		crumbs = "The last fortification shatters with a thunderous crack|The Rock Monstrosity crumbles into mounds of rubble"
		heaps  = "The Rock Monstrosity crashes apart, its weight shaking the temple|A gigantic formation of rocks appears"
		boss   = "The last stone heap shatters\\. The temple's remaining strength|As the last of the stone heaps collapses"
		failed = "The Stone Ring has reset; you may attempt it again"
		done   = "The trial of the Stone Ring is complete"
		finale = `(?i)(?:Peregrin Rockskull|an Encrusted Dirt Cloud) (?:has been slain by .+!|died\.)|slain (?:Peregrin Rockskull|an Encrusted Dirt Cloud)!|the trial of the Stone Ring is complete`
	)
	heapMilestones := []Milestone{}
	for at := 4; at < 24; at += 4 {
		heapMilestones = append(heapMilestones, Milestone{At: at, Label: "Next heap wave"})
	}
	heapMilestones = append(heapMilestones, Milestone{At: 24, Label: "Peregrin Rockskull rises"})
	return Preset{
		Key:  "stonering",
		Name: "Stone Ring",
		Zone: "Plane of Earth",
		Description: "Fortifications toward the Rock Monstrosity, stone heaps toward the ring " +
			"boss, and the 98-minute ring clock. Both counters reset when the ring is completed or fails.",
		Counters: []CounterDef{
			{
				Name:          "Stone fortifications",
				PresetCounter: "fortifications",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"A Stone Fortification"},
				Zone:          zone,
				Goal:          43,
				Milestones: []Milestone{
					{At: 43, Label: "Rock Monstrosity crumbles"},
				},
				WarnBefore: 3,
				Syncs: []SyncRule{
					{Pattern: crumbs, SetTo: 43},
					{Pattern: "Your blows have split the stone fortifications", SetTo: 22},
					{Pattern: "The last fortifications brace their fractured bodies", SetTo: 39},
				},
				ResetPattern: failed + "|" + done,
				Clock: &Clock{
					Label:        "Ring time left",
					DurationSecs: 5880,
					// Printed once per trigger mob; only the first starts the attempt.
					Marks:        []ClockMark{{Pattern: forts, AtSecs: 0, IfIdle: true, Reset: true}},
					StopPatterns: []string{finale},
				},
				AlertOverlay: true,
			},
			{
				Name:          "Stone heaps",
				PresetCounter: "heaps",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"A Stone Heap"},
				Zone:          zone,
				Goal:          24,
				Milestones:    heapMilestones,
				Syncs: []SyncRule{
					{Pattern: boss, SetTo: 24},
				},
				// The first heap wave's emote — heaps only ever start from 0.
				ResetPattern: heaps + "|" + failed + "|" + done,
				AlertOverlay: true,
			},
		},
	}
}

// The Earth rings' wave announcements (lua_modules/earth_ring_progress.lua)
// fire at exactly ceil(50%) and ceil(90%) of a wave, and each phase ends on
// its own zone emote, so those lines pin a counter's true count. Every ring
// announces its failure ("The X Ring has reset") and its completion ("The
// trial of the X Ring is complete"); both zero the counters for the next
// attempt. A ring fails 98 minutes after its controller spawns.
func earthRingEnd(ring string) string {
	return "The " + ring + " Ring has reset; you may attempt it again|The trial of the " + ring + " Ring is complete"
}

const earthRingSecs = 5880

// mudRingPreset models the Mud Ring in the Plane of Earth
// (poeartha/encounters/MudRing.lua): 16 blue mudwalkers, each spawning a
// red one; the 16th blue death raises the Sludge Lurker and starts the
// clock. 16 red kills free the Lurker, which splits into 10 mudlets four
// times (counted by wave); then 4 filth gorgers and the final guardian. Blue and red
// mudwalkers share the name "An Earthen Mudwalker", so one counter runs to
// 32.
func mudRingPreset() Preset {
	const (
		group = "Mud Ring"
		zone  = "Plane of Earth"
		start = "The last mudwalker bursts in a spray of wet clay"
	)
	end := earthRingEnd("Mud")
	return Preset{
		Key:  "mudring",
		Name: "Mud Ring",
		Zone: "Plane of Earth",
		Description: "Mudwalkers (16 blue, then 16 red), the Lurker's mudlet waves, the filth " +
			"gorgers and the 98-minute ring clock. Resets when the ring is completed or fails.",
		Counters: []CounterDef{
			{
				Name:          "Mudwalkers",
				PresetCounter: "mudwalkers",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"An Earthen Mudwalker"},
				Zone:          zone,
				Goal:          32,
				Milestones: []Milestone{
					{At: 16, Label: "Sludge Lurker forms"},
					{At: 32, Label: "Sludge Lurker breaks free"},
				},
				WarnBefore: 2,
				Syncs: []SyncRule{
					{Pattern: "Mudwalkers burst beneath your blows", SetTo: 8},
					{Pattern: "One mudwalker remains, dragging its dripping bulk", SetTo: 15},
					{Pattern: start, SetTo: 16},
					{Pattern: "The muck and grime of the Sludge Lurker ripple and shudder", SetTo: 24},
					{Pattern: "The last mudwalker lurches through the mire", SetTo: 31},
					{Pattern: "The final mudwalker bursts in a spray of filth", SetTo: 32},
				},
				ResetPattern: end,
				Clock: &Clock{
					Label:        "Ring time left",
					DurationSecs: earthRingSecs,
					Marks:        []ClockMark{{Pattern: start, AtSecs: 0}},
				},
				AlertOverlay: true,
			},
			{
				// Counted by wave, from the zone-wide emote that ends each one:
				// single mudlet kills are mostly out of log range and the waves
				// have no per-kill announcement to sync from.
				Name:          "Mudlet waves",
				PresetCounter: "mudlets",
				Group:         group,
				Enabled:       true,
				Pattern:       "The final mudlet splatters across the ground",
				Zone:          zone,
				Goal:          4,
				Milestones: []Milestone{
					{At: 4, Label: "Lurker's last form"},
				},
				ResetPattern: end,
				AlertOverlay: true,
			},
			{
				Name:          "Filth gorgers",
				PresetCounter: "gorgers",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"A Filth Gorger"},
				Zone:          zone,
				Goal:          4,
				Milestones: []Milestone{
					{At: 4, Label: "Final guardian rises"},
				},
				Syncs: []SyncRule{
					{Pattern: "Ruptured gorgers spill foul slurry", SetTo: 2},
					{Pattern: "The last filth gorger bursts", SetTo: 4},
				},
				ResetPattern: end,
				AlertOverlay: true,
			},
		},
	}
}

// vineRingPreset models the Vine Ring in the Plane of Earth
// (poeartha/encounters/VineRing.lua): 30 tainted rock beasts (the 3rd kill
// starts the ring and its clock), every 3rd kill knotting a bloodthirsty
// vegerog into the temple; the 30th frees the 10 vegerogs, and the 10th
// vegerog death raises Derugoak Bloodwalker (or a Bloodsoaked Vegerog).
// The "three tainted rock beasts" line is a close-range message, printed
// within 300 units of the temple, so it starts the clock only when heard.
func vineRingPreset() Preset {
	const (
		group = "Vine Ring"
		zone  = "Plane of Earth"
	)
	end := earthRingEnd("Vine")
	beastMilestones := []Milestone{}
	for at := 3; at < 30; at += 3 {
		beastMilestones = append(beastMilestones, Milestone{At: at, Label: fmt.Sprintf("Vegerog %d/10 knots", at/3)})
	}
	beastMilestones = append(beastMilestones, Milestone{At: 30, Label: "Vegerogs attack"})
	return Preset{
		Key:  "vinering",
		Name: "Vine Ring",
		Zone: "Plane of Earth",
		Description: "Tainted rock beasts toward the vegerogs, vegerogs toward Derugoak, and " +
			"the 98-minute ring clock. Resets when the ring is completed or fails.",
		Counters: []CounterDef{
			{
				Name:          "Tainted rock beasts",
				PresetCounter: "rockbeasts",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"A Tainted Rock Beast"},
				Zone:          zone,
				Goal:          30,
				Milestones:    beastMilestones,
				Syncs: []SyncRule{
					{Pattern: "Living vines snake through the shattered rock beasts", SetTo: 15},
					{Pattern: "Only a few tainted rock beasts remain", SetTo: 27},
					{Pattern: "The last tainted rock beast crashes down", SetTo: 30},
				},
				ResetPattern: end,
				Clock: &Clock{
					Label:        "Ring time left",
					DurationSecs: earthRingSecs,
					// Printed at every 3rd kill; only the first (the start) counts.
					Marks: []ClockMark{{Pattern: "Living vines twist through the remains of three tainted rock beasts", AtSecs: 0, IfIdle: true}},
				},
				AlertOverlay: true,
			},
			{
				Name:          "Bloodthirsty vegerogs",
				PresetCounter: "vegerogs",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"A Bloodthirsty Vegerog"},
				Zone:          zone,
				Goal:          10,
				Milestones: []Milestone{
					{At: 10, Label: "Derugoak Bloodwalker rises"},
				},
				WarnBefore: 2,
				Syncs: []SyncRule{
					{Pattern: "Severed vines writhe across the stones", SetTo: 5},
					{Pattern: "The last bloodthirsty creature thrashes", SetTo: 9},
					{Pattern: "The last bloodthirsty creature collapses", SetTo: 10},
				},
				ResetPattern: end,
				AlertOverlay: true,
			},
		},
	}
}

// dustRingPreset models the Dust Ring in the Plane of Earth
// (poeartha/encounters/DustRing.lua): the dusty warder's death starts the
// ring and its clock and raises 37 dust devotees; then the 3 Triumvirate of
// Soil, then the final defender (the Perfected Warder of Earth, or a Dust
// Follower), who summons 3 more Triumvirate of Soil that must die before
// it does. Both Triumvirate waves share the name, so one counter runs to 6.
func dustRingPreset() Preset {
	const (
		group = "Dust Ring"
		zone  = "Plane of Earth"
		start = "An ancient command rolls through the temple as the dusty warder bursts into grit"
	)
	end := earthRingEnd("Dust")
	return Preset{
		Key:  "dustring",
		Name: "Dust Ring",
		Zone: "Plane of Earth",
		Description: "Dust devotees toward the Triumvirate, both Triumvirate waves, and the " +
			"98-minute ring clock. Resets when the ring is completed or fails.",
		Counters: []CounterDef{
			{
				Name:          "Dust devotees",
				PresetCounter: "devotees",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"A Dust Devotee"},
				Zone:          zone,
				Goal:          37,
				Milestones: []Milestone{
					{At: 37, Label: "Triumvirate of Soil advances"},
				},
				WarnBefore: 3,
				Syncs: []SyncRule{
					{Pattern: "The devotees' earthen forms break beneath your blows", SetTo: 19},
					{Pattern: "Only a few dust devotees remain", SetTo: 34},
					{Pattern: "The last dust devotee breaks apart", SetTo: 37},
				},
				ResetPattern: end,
				Clock: &Clock{
					Label:        "Ring time left",
					DurationSecs: earthRingSecs,
					Marks:        []ClockMark{{Pattern: start, AtSecs: 0, Reset: true}},
				},
				AlertOverlay: true,
			},
			{
				Name:          "Triumvirate of Soil",
				PresetCounter: "triumvirate",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"Triumvirate of Soil"},
				Zone:          zone,
				Goal:          6,
				Milestones: []Milestone{
					{At: 3, Label: "Final defender takes form"},
					{At: 6, Label: "Defender loses its strength"},
				},
				Syncs: []SyncRule{
					{Pattern: "Two of the Triumvirate crumble beneath your assault", SetTo: 2},
					{Pattern: "The last of the Triumvirate sinks into loose earth", SetTo: 3},
					{Pattern: "Two of the three earthen guardians break apart", SetTo: 5},
					{Pattern: "The last earthen guardian crumbles into loose earth", SetTo: 6},
				},
				ResetPattern: end + "|" + start,
				AlertOverlay: true,
			},
		},
	}
}

// stonruakPreset models Ston`Ruak in the Plane of Storms
// (postorms/encounters/StonRuak.lua): after 38 Koka`Vor senvar/krovian
// deaths, once none are left up, eight Elders/Chieftains spawn; when they
// are all dead, Ston`Ruak spawns. The server count resets when he spawns.
func stonruakPreset() Preset {
	const group = "Ston`Ruak"
	reset := slainPattern("Ston`Ruak, Ancient of the Trees")
	return Preset{
		Key:  "stonruak",
		Name: "Ston`Ruak",
		Zone: "Plane of Storms",
		Description: "The 38 Koka`Vor guards (then clear the rest) that bring the eight " +
			"Elders and Chieftains, and those eight toward Ston`Ruak.",
		Counters: []CounterDef{
			{
				Name:          "Koka`Vor guards",
				PresetCounter: "guards",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"a Koka`Vor senvar", "a Koka`Vor krovian"},
				Zone:          "Plane of Storms",
				Goal:          38,
				Milestones: []Milestone{
					{At: 38, Label: "Clear the remaining guards to bring the Elders"},
				},
				WarnBefore:   3,
				ResetPattern: reset,
				AlertOverlay: true,
			},
			{
				Name:          "Elders and Chieftains",
				PresetCounter: "elders",
				Group:         group,
				Enabled:       true,
				Mobs:          []string{"a Koka`Vor Elder", "a Koka`Vor Chieftain"},
				Zone:          "Plane of Storms",
				Goal:          8,
				Milestones: []Milestone{
					{At: 8, Label: "Ston`Ruak spawns"},
				},
				ResetPattern: reset,
				AlertOverlay: true,
			},
		},
	}
}

// drornokPreset models Drornok Tok Vo`Lok in the Plane of Storms
// (postorms/encounters/Drornok.lua): more than 31 deaths of the cave's
// static amphans/toads/loktoles, with none of them left up at once, spawn
// Drornok. The server count resets when he spawns.
func drornokPreset() Preset {
	return Preset{
		Key:         "drornok",
		Name:        "Drornok Tok Vo`Lok",
		Zone:        "Plane of Storms",
		Description: "The 32 cave kills that, once the cave is fully clear, spawn Drornok.",
		Counters: []CounterDef{
			{
				Name:          "Cave guards",
				PresetCounter: "guards",
				Group:         "Drornok",
				Enabled:       true,
				Mobs: []string{
					"a typhoon amphan", "a tempest toad", "a hurricane loktole", "a vacillating loktole",
				},
				Zone: "Plane of Storms",
				Goal: 32,
				Milestones: []Milestone{
					{At: 32, Label: "Clear the cave to spawn Drornok"},
				},
				WarnBefore:   3,
				ResetPattern: slainPattern("Drornok Tok Vo`Lok"),
				AlertOverlay: true,
			},
		},
	}
}

// poTimePhase3Preset models Plane of Time phase 3
// (potimeb/encounters/Phase3.lua): eight waves of ten (two named plus
// eight), each spawned when the previous wave is fully dead; after 80 kills
// the Avatar of the Elements and Supernatural Guardian spawn. A wave's named
// spawn as "Shadow of ..." when that god's phase-1 trial was failed. Phase 3
// starts after the dialog that opens with "A bright aura streaks through
// the sky" (EMOTE_STRINGS[19] in potimeb/223077.lua).
func poTimePhase3Preset() Preset {
	waves := []string{
		"Ferocious Warboar and Blackheart",
		"Xeroan and Kraksmaal",
		"Deadly Warboar and Skullsmash",
		"Herlsoakian and Sinrunal",
		"Rianit and Needletusk Warboar",
		"Xerskel and Dersool",
		"Undead Squad Leader and Dark Knight of Terris",
		"Champion of Torment and Dreamwarp",
	}
	var milestones []Milestone
	for i := 1; i < len(waves); i++ {
		milestones = append(milestones, Milestone{At: i * 10, Label: fmt.Sprintf("Wave %d: %s", i+1, waves[i])})
	}
	milestones = append(milestones, Milestone{At: 80, Label: "Avatar of the Elements and Supernatural Guardian"})
	return Preset{
		Key:  "potime3",
		Name: "Plane of Time phase 3",
		Zone: "Plane of Time",
		Description: "Eight waves of ten toward the Avatar of the Elements and Supernatural " +
			"Guardian, with the named of each wave called out.",
		Counters: []CounterDef{
			{
				Name:          "Phase 3 waves",
				PresetCounter: "waves",
				Group:         "Plane of Time",
				Enabled:       true,
				Mobs: []string{
					// Wave named (normal and Shadow forms).
					"A Ferocious Warboar", "Deathbringer Blackheart", "Xeroan Xi`Geruonask", "Kraksmaal Fir`Dethsin",
					"A Deadly Warboar", "Deathbringer Skullsmash", "Herlsoakian", "Sinrunal Gorgedreal",
					"Deathbringer Rianit", "A Needletusk Warboar", "Xerskel Gerodnsal", "Dersool Fal`Giersnaol",
					"Undead Squad Leader", "Dark Knight of Terris", "Champion of Torment", "Dreamwarp",
					"Shadow of the Ferocious Warboar", "Shadow of Blackheart", "Shadow of Xeroan", "Shadow of Kraksmaal",
					"Shadow of the Deadly Warboar", "Shadow of Skullsmash", "Shadow of Herlsoakian", "Shadow of Sinrunal",
					"Shadow of Rianit", "Shadow of a Needletusk Warboar", "Shadow of Xerskel", "Shadow of Dersool",
					"Shadow of the Squad Leader", "Shadow of the Dark Knight", "Shadow of the Champion", "Shadow of Dreamwarp",
					// Wave trash.
					"A Dark Guardian of the Warlord", "A Pig of War", "Champion of War", "a deceiver of zek",
					"Archon of the Plaguebringer", "Footman of the Plaguebringer", "Incantator of the Plaguebringer",
					"Revenant of the Plaguebringer", "A Warlord of Zek", "A Zek Bloodtusk",
					"A Ferocious Cube Formation", "A Ferocious Cube Phantasmist", "An Arcane Cube Formation",
					"Battlemaster of the Faceless", "Vanquisher of the Faceless",
					"A Minion of the Warlord", "A warboar of suffering",
					"Assassin of Hate", "Dark Priest of Innoruuk", "Nightwalker of Hate",
					"A Hobgoblin Servant", "Knight of Nightmare", "Undead Pawn of Terris",
					"Cutthroat of Saryrn", "Dark Knight of Saryrn", "Doombringer of Saryrn",
					"Templar of Saryrn", "Thaumathurgist of Saryrn", "Warbeast of Saryrn",
				},
				Zone:         "Plane of Time",
				Goal:         80,
				Milestones:   milestones,
				WarnBefore:   2,
				ResetPattern: regexp.QuoteMeta("A bright aura streaks through the sky."),
				AlertOverlay: true,
			},
		},
	}
}
