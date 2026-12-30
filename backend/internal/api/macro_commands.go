package api

import (
	"net/http"
	"sort"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/db/enums"
	"github.com/jasonsoprovich/pq-companion/backend/internal/trigger"
	"github.com/jasonsoprovich/pq-companion/backend/internal/zeal"
)

// macroCommandSlot is one inventory slot a macro can address, numbered the
// way Zeal's /useitem and /swap expect. ItemID is 0 when the slot is empty.
type macroCommandSlot struct {
	Label  string `json:"label"`
	Bag    int    `json:"bag"`
	Slot   int    `json:"slot"`
	ItemID int    `json:"item_id"`
	Name   string `json:"name"`
	Icon   int    `json:"icon"`
	Count  int    `json:"count"`
	// Click names the click effect; ClickBlocked says why /useitem would
	// refuse it right where it is ("" = it wouldn't).
	Click        string `json:"click"`
	ClickBlocked string `json:"click_blocked"`
	// Capacity and BagSize describe a bag: how many slots it has, and the
	// largest item size it accepts.
	Capacity int `json:"capacity"`
	BagSize  int `json:"bag_size"`
	// Swappable, Wearable, WornMask and Size decide where /swap can put it.
	Swappable bool `json:"swappable"`
	Wearable  bool `json:"wearable"` // class and race allow it (true if unknown)
	WornMask  int  `json:"worn_mask"`
	Size      int  `json:"size"`
}

type macroCommandAA struct {
	ID      int    `json:"id"` // argument to /alt activate
	Name    string `json:"name"`
	Trained bool   `json:"trained"`
}

type macroCommandDiscipline struct {
	trigger.ClassDiscipline
	Usable bool `json:"usable"`
}

type macroCommandsResponse struct {
	InventoryAt *time.Time `json:"inventory_at"` // null = no export found
	// WornKnown is false when the export's worn rows weren't recognized, so
	// a missing worn slot means "unknown", not "empty".
	WornKnown   bool                     `json:"worn_known"`
	ClassKnown  bool                     `json:"class_known"`
	Slots       []macroCommandSlot       `json:"slots"`
	AAs         []macroCommandAA         `json:"aas"`
	Disciplines []macroCommandDiscipline `json:"disciplines"`
}

// GET /api/zeal/macro-commands?character=Name
// Everything the macro command builder offers for a character: inventory
// slots from the last export, activated AAs, and disciplines.
func (h *zealHandler) macroCommands(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("character")
	if !isSafeCharacterName(name) {
		writeError(w, http.StatusBadRequest, "invalid character name")
		return
	}
	resp := macroCommandsResponse{
		Slots:       []macroCommandSlot{},
		AAs:         []macroCommandAA{},
		Disciplines: []macroCommandDiscipline{},
	}

	char, found, err := h.charStore.GetByName(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load character")
		return
	}
	// Stored class is 0-based; -1 means PQC hasn't learned it.
	resp.ClassKnown = found && char.Class >= 0 && char.Class <= 14

	classBit, raceBit := 0, 0
	if resp.ClassKnown {
		classBit = 1 << char.Class
		raceBit = enums.RaceBitForCharRace(char.Race)

		trained := map[int]bool{}
		aas, err := h.charStore.ListAAs(char.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load trained AAs")
			return
		}
		for _, a := range aas {
			trained[a.AAID] = true
		}
		// The AA table's class mask is 1-based.
		available, err := h.db.ListAvailableAAs(char.Class + 1)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load AA catalog")
			return
		}
		for _, a := range available {
			if a.Activated {
				resp.AAs = append(resp.AAs, macroCommandAA{ID: a.AAID, Name: a.Name, Trained: trained[a.AAID]})
			}
		}
		sort.Slice(resp.AAs, func(i, j int) bool { return resp.AAs[i].Name < resp.AAs[j].Name })

		for _, d := range trigger.DisciplinesForClass(char.Class) {
			resp.Disciplines = append(resp.Disciplines, macroCommandDiscipline{d, char.Level >= d.Level})
		}
	}

	if eqPath := h.cfgMgr.Get().EQPath; eqPath != "" {
		if path := zeal.FindInventoryFile(eqPath, name); path != "" {
			inv, err := zeal.ParseInventory(path, name)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to read inventory export")
				return
			}
			slots, wornKnown := zeal.MacroSlots(inv.Entries)
			if resp.Slots, err = h.macroCommandSlots(slots, classBit, raceBit); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to look up items")
				return
			}
			resp.InventoryAt, resp.WornKnown = &inv.ExportedAt, wornKnown
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *zealHandler) macroCommandSlots(slots []zeal.MacroSlot, classBit, raceBit int) ([]macroCommandSlot, error) {
	ids := []int{}
	for _, s := range slots {
		if s.Entry.ID > 0 {
			ids = append(ids, s.Entry.ID)
		}
	}
	items, err := h.db.ItemMacroInfo(ids)
	if err != nil {
		return nil, err
	}
	out := make([]macroCommandSlot, 0, len(slots))
	for _, s := range slots {
		row := macroCommandSlot{Label: s.Label, Bag: s.Bag, Slot: s.Slot}
		if s.Entry.ID > 0 {
			info, ok := items[s.Entry.ID]
			if !ok {
				// Newer than the bundled DB: don't warn about what we can't check.
				info = db.ItemMacroInfo{Swappable: true, Slots: -1, Classes: -1, Races: -1}
			}
			row.ItemID, row.Name, row.Icon = s.Entry.ID, s.Entry.Name, info.Icon
			row.Count, row.Capacity, row.BagSize = s.Entry.Count, s.Entry.Slots, info.BagSize
			row.Click = info.Click
			worn := s.Bag == 0 && s.Slot <= 20
			switch {
			case info.Click == "":
			case s.Entry.RawCount == 0:
				row.ClickBlocked = "has no charges left"
			case info.ClassOnly && classBit != 0 && info.Classes&classBit == 0:
				row.ClickBlocked = "can’t be clicked by this class"
			case info.WornOnly && !worn:
				row.ClickBlocked = "only works while worn"
			}
			row.Swappable, row.WornMask, row.Size = info.Swappable, info.Slots, info.Size
			row.Wearable = (classBit == 0 || info.Classes&classBit != 0) &&
				(raceBit == 0 || info.Races&raceBit != 0)
		}
		out = append(out, row)
	}
	return out, nil
}
