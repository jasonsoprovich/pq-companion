package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jasonsoprovich/pq-companion/backend/internal/character"
	"github.com/jasonsoprovich/pq-companion/backend/internal/config"
	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
)

func TestMacroCommands(t *testing.T) {
	dbPath := filepath.Join("..", "..", "data", "quarm.db")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Skipf("quarm.db not present at %s", dbPath)
	}
	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	store, err := character.OpenStore(filepath.Join(t.TempDir(), "user.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	war, err := store.Create("Warry", 0, 1, 55)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceAAs(war.ID, []character.AAEntry{{AAID: 109, Rank: 1}}); err != nil {
		t.Fatal(err)
	}
	for name, class := range map[string]int{"Beasty": 14, "Mystery": -1} {
		if _, err := store.Create(name, class, 1, 60); err != nil {
			t.Fatal(err)
		}
	}
	eqDir := t.TempDir()
	mgr, err := config.LoadFrom(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := mgr.Get()
	cfg.EQPath = eqDir
	if err := mgr.Update(cfg); err != nil {
		t.Fatal(err)
	}
	h := &zealHandler{cfgMgr: mgr, db: d, charStore: store}
	call := func(name string) (int, macroCommandsResponse, string) {
		rec := httptest.NewRecorder()
		h.macroCommands(rec, httptest.NewRequest(http.MethodGet, "/api/zeal/macro-commands?character="+name, nil))
		var resp macroCommandsResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec.Code, resp, rec.Body.String()
	}

	if code, _, _ := call("..%5Cx"); code != http.StatusBadRequest {
		t.Errorf("bad name: status %d", code)
	}

	// No export yet: AAs and disciplines still work.
	_, resp, body := call("Warry")
	if resp.InventoryAt != nil || !resp.ClassKnown || !strings.Contains(body, `"slots":[]`) {
		t.Errorf("no export: %s", body)
	}
	aas := map[string]macroCommandAA{}
	for _, a := range resp.AAs {
		aas[a.Name] = a
	}
	if a := aas["Rampage"]; a.ID != 109 || !a.Trained {
		t.Errorf("Rampage = %+v", a)
	}
	if a := aas["Warcry"]; a.ID != 111 || a.Trained {
		t.Errorf("Warcry = %+v", a)
	}
	usable := map[string]bool{}
	for _, x := range resp.Disciplines {
		usable[x.Keyword] = x.Usable
	}
	if len(usable) != 11 || !usable["defensive"] || usable["precise"] {
		t.Errorf("level 55 warrior disciplines = %v", usable)
	}

	_, resp, _ = call("Beasty")
	found := false
	for _, a := range resp.AAs {
		found = found || a.ID == 128 // Paragon of Spirit
	}
	if !found || len(resp.Disciplines) != 4 {
		t.Errorf("beastlord: %+v", resp)
	}

	if _, resp, body = call("Mystery"); resp.ClassKnown || !strings.Contains(body, `"aas":[]`) {
		t.Errorf("unknown class: %s", body)
	}

	export := "Location\tName\tID\tCount\tSlots\n" +
		"General1\tBox of Abu-Kar\t11703\t1\t10\n" +
		"General1-Slot1\tRod of Mystical Transvergance\t3426\t0\t0\n" +
		"General1-Slot2\tWand of Tranquility\t26768\t1\t0\n" +
		"General1-Slot3\tFrom the Future\t99999999\t1\t0\n" +
		"General1-Slot4\tFungus Covered Great Stick\t10895\t1\t0\n" +
		"General1-Slot5\tCobalt Breastplate\t4516\t1\t0\n"
	if err := os.WriteFile(filepath.Join(eqDir, "Warry-Inventory.txt"), []byte(export), 0o644); err != nil {
		t.Fatal(err)
	}
	_, resp, body = call("Warry")
	if resp.InventoryAt == nil || resp.WornKnown || len(resp.Slots) != 6 {
		t.Fatalf("with export: %s", body)
	}
	if s := resp.Slots[0]; s.Slot != 22 || s.Capacity != 10 || s.BagSize != 4 || s.Swappable {
		t.Errorf("bag = %+v", s)
	}
	if s := resp.Slots[1]; s.Click == "" || s.ClickBlocked == "" {
		t.Errorf("spent rod = %+v", s)
	}
	if s := resp.Slots[2]; s.Wearable || s.Click == "" || !strings.Contains(s.ClickBlocked, "class") {
		t.Errorf("enchanter wand on a warrior = %+v", s)
	}
	if s := resp.Slots[3]; !s.Swappable || !s.Wearable {
		t.Errorf("unknown item = %+v", s)
	}
	// Any class can click a type 1 item it can't wear.
	if s := resp.Slots[4]; s.Wearable || s.Click == "" || s.ClickBlocked != "" {
		t.Errorf("stick on a warrior = %+v", s)
	}
	// A must-equip clicky sitting in a bag.
	if s := resp.Slots[5]; s.Click == "" || s.ClickBlocked != "only works while worn" {
		t.Errorf("bagged must-equip breastplate = %+v", s)
	}
}
