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
