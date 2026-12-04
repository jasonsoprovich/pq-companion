// Command zealdump prints the target fields Zeal publishes on its named pipe.
//
// It exists to verify a Zeal build end to end without needing any PQ Companion
// UI wired up: it dials the same pipe the app uses, decodes with the same
// zealpipe package, and reports what the player message (type 3) actually
// carries for the current target.
//
// It is a developer tool. It is not built into or shipped with the app.
//
//	go run ./cmd/zealdump            # summary line per target change
//	go run ./cmd/zealdump -raw       # every player payload, verbatim
//	go run ./cmd/zealdump -every     # every tick, not just on change
//	go run ./cmd/zealdump -types     # count envelopes per type; sample per type
//	go run ./cmd/zealdump -deaths    # one line per death event (type 7)
//	go run ./cmd/zealdump -items     # one line per item window opened
//	go run ./cmd/zealdump -considers # one line per consider event
//	go run ./cmd/zealdump -roster    # raid/group members' appearance, on change
//	go run ./cmd/zealdump -spells    # one line per spell action (/pipespells)
//	go run ./cmd/zealdump -chat      # chat text (type 0) that may carry item link ids (-raw: all chat)
//	go run ./cmd/zealdump -report    # record everything; Ctrl+C writes a summary file
//	                                 # (incl. item link ids in chat, checked against -db)
//	go run ./cmd/zealdump -file cap  # replay a capture instead of dialing
//
// To keep a capture for later: go run ./cmd/zealdump -raw > capture.txt
//
// Windows only in practice — the named-pipe namespace does not exist
// elsewhere, so on other platforms it exits with "no Zeal pipe found".
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/zealpipe"
)

// targetKeys are the player-message keys that describe the current target.
// Listed in the order we want them printed, not the order Zeal emits them.
var targetKeys = []string{
	"target_id",
	"target_name",
	"target_type",
	"target_level",
	"target_class",
	"target_race",
	"target_loc",
	"target_texture",
	"target_gender",
	"target_size",
	"target_equipment",
}

// spawnTypeNames maps Zeal's EntityTypes enum (Zeal/game_structures.h:132).
var spawnTypeNames = map[int]string{
	0: "player",
	1: "NPC",
	2: "NPC corpse",
	3: "player corpse",
	4: "unknown",
}

func main() {
	raw := flag.Bool("raw", false, "print every player payload verbatim")
	every := flag.Bool("every", false, "print every tick, not just when the target changes")
	types := flag.Bool("types", false, "count envelopes per type; print one sample payload per type (diagnoses which message types a Zeal build actually emits — e.g. raid/type 5)")
	deaths := flag.Bool("deaths", false, "print one line per death event (type 7, proposed Zeal PR) instead of target changes")
	items := flag.Bool("items", false, "print one line per item display event (proposed Zeal PR; type 7 or 8) instead of target changes")
	considers := flag.Bool("considers", false, "print one line per consider event (Zeal PR #282, type 10; 7 or 9 on test builds) instead of target changes")
	roster := flag.Bool("roster", false, "print each raid/group member's appearance when it first appears or changes (proposed Zeal PR), and who is missing it")
	spells := flag.Bool("spells", false, "print one line per spell action (type 9, Zeal #281; 10 on combined test builds), with a per-second rate")
	chatMode := flag.Bool("chat", false, "print chat text (type 0) that looks like it carries an item link id; with -raw, every chat line")
	report := flag.Bool("report", false, "record everything while you play; on Ctrl+C write a test summary with the events behind it to a text file")
	out := flag.String("out", "", "file for -report (default zealdump-report-<date>-<time>.txt in the current folder)")
	dbPath := flag.String("db", "data/quarm.db", "quarm.db for -report's item link name check")
	pipeName := flag.String("pipe", "", "pipe to read (default: first one discovered)")
	fromFile := flag.String("file", "", "read a saved capture instead of dialing a pipe")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var conn io.ReadCloser
	if *fromFile != "" {
		f, err := os.Open(*fromFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "open %s: %v\n", *fromFile, err)
			os.Exit(1)
		}
		conn = f
		fmt.Printf("replaying %s\n\n", *fromFile)
	} else {
		conn = dialPipe(ctx, *pipeName)
	}
	defer conn.Close()

	if *deaths {
		runDeaths(ctx, conn)
		return
	}
	if *items {
		runItems(ctx, conn)
		return
	}
	if *considers {
		runConsiders(ctx, conn)
		return
	}
	if *chatMode {
		runChat(ctx, conn, *raw)
		return
	}
	if *report {
		runReport(ctx, conn, *out, *dbPath)
		return
	}
	if *roster {
		runRoster(ctx, conn)
		return
	}
	if *spells {
		runSpells(ctx, conn)
		return
	}
	run(ctx, conn, *raw, *every, *types)
}

// rosterEntry is one raid or group member as the roster mode compares it.
type rosterEntry struct {
	name       string
	inZone     bool // has a spawn id (Zeal omits it, loc and appearance out of zone)
	appearance *zealpipe.Appearance
}

// runRoster prints each raid and group member's appearance the first time
// it's seen and whenever it changes, and flags in-zone members missing it
// (a Zeal build without the PR) or out-of-zone members carrying it (a bug).
func runRoster(ctx context.Context, conn io.Reader) {
	fmt.Println("waiting for raid (type 5) and group (type 6) messages. Ctrl+C to stop.")
	seen := map[string]string{}
	dec := json.NewDecoder(conn)
	for ctx.Err() == nil {
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		var entries []rosterEntry
		var kind string
		switch env.Type {
		case zealpipe.MsgRaid:
			kind = "raid"
			members, err := zealpipe.DecodeRaid(env.Data)
			if err != nil {
				continue
			}
			for _, m := range members {
				entries = append(entries, rosterEntry{m.Name, m.SpawnID != nil, m.Appearance})
			}
		case zealpipe.MsgGroup:
			kind = "group"
			members, err := zealpipe.DecodeGroup(env.Data)
			if err != nil {
				continue
			}
			for _, m := range members {
				entries = append(entries, rosterEntry{m.Name, m.SpawnID != nil, m.Appearance})
			}
		default:
			continue
		}
		for _, e := range entries {
			line := formatRosterEntry(e)
			key := kind + "/" + e.name
			if seen[key] == line {
				continue
			}
			seen[key] = line
			fmt.Printf("%s %-5s %s\n", time.Now().Format("15:04:05"), kind, line)
		}
	}
}

// formatRosterEntry renders one member's appearance (or why it has none).
func formatRosterEntry(e rosterEntry) string {
	a := e.appearance
	switch {
	case !e.inZone && a == nil:
		return e.name + ": out of zone, no appearance (ok)"
	case !e.inZone:
		return e.name + ": OUT OF ZONE BUT HAS APPEARANCE"
	case a == nil:
		return e.name + ": in zone, NO APPEARANCE (Zeal build without the PR?)"
	}
	colors := make([]string, len(a.EquipmentColors))
	for i, c := range a.EquipmentColors {
		colors[i] = fmt.Sprintf("%06x", c&0xFFFFFF)
	}
	return fmt.Sprintf("%s: race=%d gender=%d texture=%d size=%.1f face=%d hair=%d/%d beard=%d/%d equipment=%v colors=%v",
		e.name, a.Race, a.Gender, a.Texture, a.Size, a.Face, a.HairStyle, a.HairColor,
		a.BeardStyle, a.BeardColor, a.Equipment, colors)
}

// chatLink matches what an item link should leave in Zeal's pipe chat text.
// In the game's string a link is 0x12, one digit, a 6-digit item id, the
// name, 0x12; Zeal's pipe drops non-printable bytes, so the markers go and
// the 7 digits stay glued to the name: "...'0013073Bone Chips for sale'".
var chatLink = regexp.MustCompile(`(\d)(\d{6})([A-Z][^']*)`)

// runChat prints chat text from the pipe (type 0, {"type":color,"text":…})
// that looks like it carries an item link id, to check that ids survive
// before PQC builds clickable item links on them. raw prints every line.
func runChat(ctx context.Context, conn io.Reader, raw bool) {
	fmt.Println("waiting for chat (type 0). Link an item in /say, a tell or guild chat. Ctrl+C to stop.")
	total, hits := 0, 0
	dec := json.NewDecoder(conn)
	for ctx.Err() == nil {
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		if env.Type != zealpipe.MsgLog {
			continue
		}
		var m struct {
			Type int    `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(env.Data), &m); err != nil {
			fmt.Printf("undecodable type 0 payload: %q\n", env.Data)
			continue
		}
		total++
		found := chatLink.FindAllStringSubmatch(m.Text, -1)
		if len(found) == 0 && !raw {
			continue
		}
		fmt.Printf("%s color=%d %q\n", time.Now().Format("15:04:05"), m.Type, m.Text)
		for _, f := range found {
			hits++
			fmt.Printf("    LINK? flag=%s item_id=%s then %q\n", f[1], strings.TrimLeft(f[2], "0"), f[3])
		}
	}
	fmt.Printf("\n%d chat lines, %d possible links\n", total, hits)
}

// runSpells prints one line per spell action and, every 10 seconds, how many
// arrived per second, so a tester can judge the volume of /pipespells all.
func runSpells(ctx context.Context, conn io.Reader) {
	fmt.Println("waiting for spell actions (/pipespells all or detrimental). Ctrl+C to stop.")
	n, window := 0, 0
	windowStart := time.Now()
	dec := json.NewDecoder(conn)
	for ctx.Err() == nil {
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		if env.Type < zealpipe.MsgDeath {
			continue
		}
		p, ok := zealpipe.DecodeProposed(env)
		if !ok || p.Spell == nil {
			continue
		}
		a := p.Spell
		n++
		window++
		res := "attempt"
		if a.Success {
			res = "SUCCESS"
		}
		fmt.Printf("%s #%d type=%d spell=%d %s(%d) -> %s(%d) %s\n", time.Now().Format("15:04:05"), n, env.Type,
			a.SpellID, nameOr(a.SourceName), a.SourceID, nameOr(a.TargetName), a.TargetID, res)
		if d := time.Since(windowStart); d >= 10*time.Second {
			fmt.Printf("---- %.1f spell actions/sec over the last %.0fs ----\n", float64(window)/d.Seconds(), d.Seconds())
			window, windowStart = 0, time.Now()
		}
	}
	fmt.Printf("\n%d spell actions\n", n)
}

func nameOr(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// runDeaths prints one line per death event with a running total, so a
// tester can compare the count against the "has been slain" lines in the
// EQ log for the same stretch of play.
func runDeaths(ctx context.Context, conn io.Reader) {
	fmt.Println("waiting for death events (type 7). Ctrl+C to stop.")
	n := 0
	dec := json.NewDecoder(conn)
	for ctx.Err() == nil {
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		if env.Type != zealpipe.MsgDeath {
			continue
		}
		n++
		fmt.Printf("%s #%d %s\n", time.Now().Format("15:04:05"), n, formatDeath(env.Data))
	}
	fmt.Printf("\n%d death events\n", n)
}

// runItems prints one line per item display event. The message type isn't
// settled (7 alone, 8 alongside the death PR), so any envelope whose payload
// decodes as an item counts, and the type it arrived under is shown.
func runItems(ctx context.Context, conn io.Reader) {
	fmt.Println("waiting for item display events. Click an item link or inspect an item. Ctrl+C to stop.")
	n := 0
	dec := json.NewDecoder(conn)
	for ctx.Err() == nil {
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		if env.Type != 7 && env.Type != 8 {
			continue
		}
		it, err := zealpipe.DecodeItemDisplay(env.Data)
		if err != nil {
			continue
		}
		n++
		fmt.Printf("%s #%d type=%d item_id=%d name=%s\n", time.Now().Format("15:04:05"), n, env.Type, it.ItemID, it.Name)
	}
	fmt.Printf("\n%d item display events\n", n)
}

// runConsiders prints one line per consider event. Test builds sent it under
// other type numbers than PR #282's 10, so any envelope from type 7 up whose payload is
// shaped like a consider counts, and the type it arrived under is shown.
func runConsiders(ctx context.Context, conn io.Reader) {
	fmt.Println("waiting for consider events. Con an NPC (or click one with /leftclickcon on). Ctrl+C to stop.")
	n := 0
	dec := json.NewDecoder(conn)
	for ctx.Err() == nil {
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		line, ok := formatConsider(env)
		if !ok {
			continue
		}
		n++
		fmt.Printf("%s #%d %s\n", time.Now().Format("15:04:05"), n, line)
	}
	fmt.Printf("\n%d consider events\n", n)
}

// formatConsider renders one consider envelope as a single line, or ok=false
// when the envelope isn't a consider. A consider-shaped payload with a
// faction outside 1..9 is still shown, flagged, since that's what a tester
// needs to see.
func formatConsider(env zealpipe.Envelope) (string, bool) {
	if env.Type < zealpipe.MsgDeath {
		return "", false
	}
	c, err := zealpipe.DecodeConsider(env.Data)
	if errors.Is(err, zealpipe.ErrNotConsider) {
		return "", false
	}
	if err != nil {
		return fmt.Sprintf("type=%d UNUSABLE %v: %s", env.Type, err, env.Data), true
	}
	return fmt.Sprintf("type=%d spawn_id=%d name=%s faction=%d (%s)",
		env.Type, c.SpawnID, c.Name, c.Faction, zealpipe.ConsiderStanding(c.Faction)), true
}

// formatDeath renders one death payload as a single line.
func formatDeath(payload string) string {
	d, err := zealpipe.DecodeDeath(payload)
	if err != nil {
		return "undecodable: " + payload
	}
	name := d.Name
	if name == "" {
		name = "(unknown spawn)"
	}
	typ := "?"
	if d.Type != nil {
		typ = spawnTypeNames[*d.Type]
	}
	lvl := "?"
	if d.Level != nil {
		lvl = fmt.Sprint(*d.Level)
	}
	killer := "no killer"
	if d.KillerID != 0 {
		killer = fmt.Sprintf("killer=%d %s", d.KillerID, d.KillerName)
	}
	return fmt.Sprintf("id=%d name=%s type=%s level=%s %s", d.SpawnID, name, typ, lvl, killer)
}

// dialPipe discovers and opens a live Zeal pipe, exiting with a diagnostic if
// there isn't exactly one obvious candidate.
func dialPipe(ctx context.Context, pipeName string) io.ReadCloser {
	name := pipeName
	if name == "" {
		refs, err := zealpipe.Discover()
		if err != nil {
			fmt.Fprintf(os.Stderr, "discover failed: %v\n", err)
			os.Exit(1)
		}
		if len(refs) == 0 {
			fmt.Fprintln(os.Stderr, "no Zeal pipe found — is EQ running with Zeal loaded and sound enabled?")
			os.Exit(1)
		}

		if len(refs) > 1 {
			fmt.Fprintf(os.Stderr, "note: %d pipes found, using the first (PID %d)\n", len(refs), refs[0].PID)
		}
		name = refs[0].Name
	}

	conn, err := zealpipe.Dial(ctx, name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dial %s: %v\n", name, err)
		os.Exit(1)
	}
	fmt.Printf("connected to %s — target an NPC in game. Ctrl+C to stop.\n\n", name)
	return conn
}

// run stream-decodes envelopes until EOF, error or cancellation, printing a
// line per player message and a coverage checklist at the end. With types,
// it instead counts every envelope by type and prints one verbatim sample
// payload per type — the "which types does this Zeal build actually emit"
// diagnostic. Prints a running summary line each time a count updates.
func run(ctx context.Context, conn io.Reader, raw, every, types bool) {
	if types {
		runTypes(ctx, conn)
		return
	}
	seen := newCoverage()
	last := ""
	dec := json.NewDecoder(conn)
	for {
		if ctx.Err() != nil {
			break
		}
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		if env.Type != zealpipe.MsgPlayer {
			continue
		}
		if raw {
			fmt.Println(env.Data)
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(env.Data), &payload); err != nil {
			fmt.Fprintf(os.Stderr, "decode player payload: %v\n", err)
			continue
		}
		seen.observe(payload)
		line := formatPlayer(payload)
		if every || line != last {
			fmt.Println(line)
			last = line
		}
	}
	fmt.Print("\n" + seen.report())
}

// formatPlayer renders one player payload as a single reviewable line. Kept
// free of I/O so it can be tested against captured fixtures.
func formatPlayer(p map[string]any) string {
	if _, ok := p["target_id"]; !ok {
		return "no target"
	}
	var parts []string
	for _, k := range targetKeys {
		v, ok := p[k]
		if !ok {
			continue
		}
		switch k {
		case "target_type":
			n, isNum := toInt(v)
			if isNum {
				if label, known := spawnTypeNames[n]; known {
					parts = append(parts, fmt.Sprintf("type=%d (%s)", n, label))
					continue
				}
			}
			parts = append(parts, fmt.Sprintf("type=%v", v))
		case "target_loc":
			parts = append(parts, "loc="+formatLoc(v))
			if d, ok := distance(p["location"], v); ok {
				// Rounded to 5 so walking around doesn't print a line per tick.
				parts = append(parts, fmt.Sprintf("dist≈%.0f", math.Round(d/5)*5))
			}
		default:
			parts = append(parts, strings.TrimPrefix(k, "target_")+"="+fmt.Sprintf("%v", compact(v)))
		}
	}
	if _, hasLoc := p["target_loc"]; !hasLoc && hasDescriptors(p) {
		// Expected, not a fault: Zeal withholds the position of a target 250+
		// units away (Project Quarm server policy).
		parts = append(parts, "loc=withheld (target 250+ away)")
	}
	missing := missingKeys(p)
	if len(missing) > 0 {
		parts = append(parts, "MISSING["+strings.Join(missing, ",")+"]")
	}
	return strings.Join(parts, " ")
}

// runTypes counts envelopes per pipe type and prints a running tally plus one
// verbatim sample payload per type. Built to answer "is Zeal emitting type 5
// (raid) at all?" on a live client without flooding the console.
func runTypes(ctx context.Context, conn io.Reader) {
	counts := map[zealpipe.PipeMessageType]int{}
	samples := map[zealpipe.PipeMessageType]string{}
	dec := json.NewDecoder(conn)
	for {
		if ctx.Err() != nil {
			break
		}
		var env zealpipe.Envelope
		if err := dec.Decode(&env); err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "\nread ended: %v\n", err)
			}
			break
		}
		counts[env.Type]++
		if _, ok := samples[env.Type]; !ok {
			s := env.Data
			if len(s) > 400 {
				s = s[:400] + " …"
			}
			samples[env.Type] = s
			fmt.Printf("FIRST %v (type %d) char=%s: %s\n", env.Type, env.Type, env.Character, s)
		}
		if counts[env.Type]%100 == 0 {
			fmt.Printf("… %v count=%d\n", env.Type, counts[env.Type])
		}
	}
	fmt.Println("\n=== envelope type totals ===")
	for t := zealpipe.MsgLog; t <= 20; t++ {
		if c, ok := counts[t]; ok {
			fmt.Printf("type %d (%v): %d\n", t, t, c)
		}
	}
	if len(counts) == 0 {
		fmt.Println("(no envelopes decoded)")
	}
}

// formatLoc renders Zeal's {x,y,z} object. Zeal's x/y are transposed relative
// to the game's /loc order — see zealpipe.Location — so both readings are
// printed to save the reader converting in their head.
func formatLoc(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Sprintf("%v", v)
	}
	x, _ := toFloat(m["x"])
	y, _ := toFloat(m["y"])
	z, _ := toFloat(m["z"])
	return fmt.Sprintf("(%.1f,%.1f,%.1f) [game /loc %.1f,%.1f]", x, y, z, y, x)
}

// hasDescriptors reports whether a payload carries the target-descriptor
// change (keyed on target_level, which is always sent alongside a target).
func hasDescriptors(p map[string]any) bool {
	_, ok := p["target_level"]
	return ok
}

// distance is the 3D distance between two Zeal {x,y,z} objects. Both share
// Zeal's axis order, so no transposition is needed.
func distance(a, b any) (float64, bool) {
	am, ok1 := a.(map[string]any)
	bm, ok2 := b.(map[string]any)
	if !ok1 || !ok2 {
		return 0, false
	}
	var sum float64
	for _, k := range []string{"x", "y", "z"} {
		av, _ := toFloat(am[k])
		bv, _ := toFloat(bm[k])
		sum += (av - bv) * (av - bv)
	}
	return math.Sqrt(sum), true
}

// appearanceKeys are the optional appearance fields (a later Zeal addition).
// They print when present but their absence is not a fault: v1.4.8 and
// earlier don't send them.
var appearanceKeys = map[string]bool{
	"target_texture": true, "target_gender": true, "target_size": true, "target_equipment": true,
}

// missingKeys lists target descriptors absent from a payload that does have a
// target_id — i.e. the Zeal build predates the target-descriptor change.
// target_loc alone being absent is not a fault on a build that has the
// change: it's withheld for targets 250+ units away.
func missingKeys(p map[string]any) []string {
	var missing []string
	for _, k := range targetKeys {
		if k == "target_id" || (k == "target_loc" && hasDescriptors(p)) || appearanceKeys[k] {
			continue
		}
		if _, ok := p[k]; !ok {
			missing = append(missing, strings.TrimPrefix(k, "target_"))
		}
	}
	return missing
}

func compact(v any) any {
	if f, ok := v.(float64); ok && f == float64(int64(f)) {
		return int64(f)
	}
	return v
}

func toInt(v any) (int, bool) {
	f, ok := toFloat(v)
	return int(f), ok
}

func toFloat(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

// coverage tracks which of the manual test conditions have actually been hit,
// so the operator gets a checklist at exit instead of having to remember.
type coverage struct {
	noTarget    bool
	locWithheld bool
	spawnTypes  map[int]bool
	keys        map[string]bool
	names       map[string]bool
}

func newCoverage() *coverage {
	return &coverage{
		spawnTypes: map[int]bool{},
		keys:       map[string]bool{},
		names:      map[string]bool{},
	}
}

func (c *coverage) observe(p map[string]any) {
	if _, ok := p["target_id"]; !ok {
		c.noTarget = true
		return
	}
	for _, k := range targetKeys {
		if _, ok := p[k]; ok {
			c.keys[k] = true
		}
	}
	if n, ok := toInt(p["target_type"]); ok {
		c.spawnTypes[n] = true
	}
	if _, hasLoc := p["target_loc"]; !hasLoc && hasDescriptors(p) {
		c.locWithheld = true
	}
	if s, ok := p["target_name"].(string); ok && s != "" {
		c.names[s] = true
	}
}

func (c *coverage) report() string {
	var b strings.Builder
	b.WriteString("---- coverage ----\n")
	b.WriteString(check(c.noTarget) + " saw a tick with no target (no target_* keys)\n")
	for _, k := range targetKeys {
		b.WriteString(check(c.keys[k]) + " saw " + k + "\n")
	}
	b.WriteString(check(c.locWithheld) + " saw target_loc withheld (target 250+ units away)\n")
	for _, t := range []int{0, 1, 2, 3} {
		b.WriteString(check(c.spawnTypes[t]) + fmt.Sprintf(" saw target_type=%d (%s)\n", t, spawnTypeNames[t]))
	}
	if len(c.names) > 0 {
		names := make([]string, 0, len(c.names))
		for n := range c.names {
			names = append(names, n)
		}
		sort.Strings(names)
		b.WriteString("\ndistinct target names seen: " + strings.Join(names, ", ") + "\n")
	}
	return b.String()
}

func check(ok bool) string {
	if ok {
		return "[x]"
	}
	return "[ ]"
}
