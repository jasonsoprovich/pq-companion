package chatwindow

import "slices"

// addDoTKind upgrades a definition saved before DoT ticks had their own
// kind (they were combat lines then): wherever it picked combat, it now
// picks your DoTs too, so the window keeps showing what it showed. Reports
// whether anything changed.
func addDoTKind(def *WindowDef) bool {
	changed := false
	src := &def.Sources
	if len(src.OtherKinds) > 0 && slices.Contains(src.OtherKinds, KindCombat) &&
		!slices.Contains(src.OtherKinds, KindDoTs) {
		src.OtherKinds = append(src.OtherKinds, KindDoTs)
		changed = true
	}
	combat, dots := OtherKey(KindCombat), OtherKey(KindDoTs)
	for i := range def.Appearance.Tabs {
		t := &def.Appearance.Tabs[i]
		at := slices.Index(t.Sources, combat)
		if at >= 0 && !slices.Contains(t.Sources, dots) {
			t.Sources = slices.Insert(t.Sources, at+1, dots)
			changed = true
		}
	}
	colors := def.Appearance.ChannelColors
	if c, ok := colors[combat]; ok {
		if _, has := colors[dots]; !has {
			colors[dots] = c
			changed = true
		}
	}
	return changed
}

// addAlertKind upgrades a definition saved before NPC alerts (rampage,
// flurry, enrage, frenzy) had their own kind (they were misc lines then):
// wherever it picked misc, it now picks the alerts too. Their color isn't
// copied from misc, so they show in the alerts red. Reports whether
// anything changed.
func addAlertKind(def *WindowDef) bool {
	changed := false
	src := &def.Sources
	if len(src.OtherKinds) > 0 && slices.Contains(src.OtherKinds, KindMisc) &&
		!slices.Contains(src.OtherKinds, KindAlerts) {
		src.OtherKinds = append(src.OtherKinds, KindAlerts)
		changed = true
	}
	misc, alerts := OtherKey(KindMisc), OtherKey(KindAlerts)
	for i := range def.Appearance.Tabs {
		t := &def.Appearance.Tabs[i]
		at := slices.Index(t.Sources, misc)
		if at >= 0 && !slices.Contains(t.Sources, alerts) {
			t.Sources = slices.Insert(t.Sources, at, alerts)
			changed = true
		}
	}
	return changed
}
