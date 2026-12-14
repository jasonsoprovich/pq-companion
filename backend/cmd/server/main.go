// Command server starts the PQ Companion HTTP API server.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/api"
	"github.com/jasonsoprovich/pq-companion/backend/internal/appbackup"
	"github.com/jasonsoprovich/pq-companion/backend/internal/apphome"
	"github.com/jasonsoprovich/pq-companion/backend/internal/applog"
	"github.com/jasonsoprovich/pq-companion/backend/internal/backfill"
	"github.com/jasonsoprovich/pq-companion/backend/internal/backup"
	"github.com/jasonsoprovich/pq-companion/backend/internal/blockbuff"
	"github.com/jasonsoprovich/pq-companion/backend/internal/buffmod"
	"github.com/jasonsoprovich/pq-companion/backend/internal/changelog"
	"github.com/jasonsoprovich/pq-companion/backend/internal/character"
	"github.com/jasonsoprovich/pq-companion/backend/internal/chat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/chchain"
	"github.com/jasonsoprovich/pq-companion/backend/internal/combat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/config"
	"github.com/jasonsoprovich/pq-companion/backend/internal/chatlink"
	"github.com/jasonsoprovich/pq-companion/backend/internal/chatwindow"
	"github.com/jasonsoprovich/pq-companion/backend/internal/customoverlay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/emote"
	"github.com/jasonsoprovich/pq-companion/backend/internal/factiontracker"
	"github.com/jasonsoprovich/pq-companion/backend/internal/itemdisplay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/keyring"
	"github.com/jasonsoprovich/pq-companion/backend/internal/killtracker"
	"github.com/jasonsoprovich/pq-companion/backend/internal/lockout"
	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
	"github.com/jasonsoprovich/pq-companion/backend/internal/loot"
	"github.com/jasonsoprovich/pq-companion/backend/internal/maps"
	"github.com/jasonsoprovich/pq-companion/backend/internal/mystats"
	"github.com/jasonsoprovich/pq-companion/backend/internal/overlay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/petoverlay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/playerpos"
	"github.com/jasonsoprovich/pq-companion/backend/internal/players"
	"github.com/jasonsoprovich/pq-companion/backend/internal/popflag"
	"github.com/jasonsoprovich/pq-companion/backend/internal/progress"
	"github.com/jasonsoprovich/pq-companion/backend/internal/raidcomp"
	"github.com/jasonsoprovich/pq-companion/backend/internal/raidthreat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/raidtrack"
	"github.com/jasonsoprovich/pq-companion/backend/internal/regen"
	"github.com/jasonsoprovich/pq-companion/backend/internal/respawn"
	"github.com/jasonsoprovich/pq-companion/backend/internal/rolltracker"
	"github.com/jasonsoprovich/pq-companion/backend/internal/sandbox"
	"github.com/jasonsoprovich/pq-companion/backend/internal/savedquery"
	"github.com/jasonsoprovich/pq-companion/backend/internal/selfstate"
	"github.com/jasonsoprovich/pq-companion/backend/internal/skills"
	"github.com/jasonsoprovich/pq-companion/backend/internal/spelltimer"
	"github.com/jasonsoprovich/pq-companion/backend/internal/threat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/trader"
	"github.com/jasonsoprovich/pq-companion/backend/internal/trigger"
	"github.com/jasonsoprovich/pq-companion/backend/internal/tts"
	"github.com/jasonsoprovich/pq-companion/backend/internal/wishlistauto"
	"github.com/jasonsoprovich/pq-companion/backend/internal/wishlistwatch"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
	"github.com/jasonsoprovich/pq-companion/backend/internal/zeal"
	"github.com/jasonsoprovich/pq-companion/backend/internal/zealpipe"
)

// watchParentDeath exits the process when stdin reaches EOF, which happens when
// the Electron parent (which spawns us with piped stdio) dies. It's armed only
// when stdin is a pipe: an interactive `go run` has a tty (char device) and
// /dev/null is also a char device, so neither triggers it — only a supervised
// sidecar does.
func watchParentDeath() {
	fi, err := os.Stdin.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice != 0 {
		return // terminal or /dev/null — not a supervised sidecar
	}
	go func() {
		buf := make([]byte, 256)
		for {
			// The parent never writes to our stdin, so this blocks until the
			// pipe's write end closes (EOF) or errors — i.e. the parent exited.
			if _, err := os.Stdin.Read(buf); err != nil {
				slog.Info("parent process closed stdin; exiting sidecar")
				os.Exit(0)
			}
		}
	}()
}

// noopBackfillHandler satisfies backfill.Handler as a silent no-op, for a
// backfill section that can't proceed for one particular character (e.g. no
// character row exists yet for the Faction Tracker) without failing the
// whole run.
type noopBackfillHandler struct{}

func (noopBackfillHandler) HandleEvent(logparser.LogEvent) {}
func (noopBackfillHandler) HandleLine(time.Time, string)   {}
func (noopBackfillHandler) Finalize()                      {}
func (noopBackfillHandler) Inserted() int                  { return 0 }

func main() {
	addr := flag.String("addr", "", "HTTP listen address (overrides config server_addr)")
	dbPath := flag.String("db", defaultDBPath(), "path to quarm.db")
	flag.Parse()

	logPath, logCloser, logErr := applog.Init(runtimeAppVersion())
	if logCloser != nil {
		defer logCloser.Close()
	}
	if logErr != nil {
		slog.Warn("file logging unavailable; stderr only", "err", logErr)
	} else {
		slog.Info("file logging enabled", "path", logPath)
	}

	// Exit if the Electron parent dies. It spawns us with piped stdio, so a
	// crash / Task Manager kill of the main process closes our stdin's write
	// end and our read returns EOF. Without this the sidecar lingers, holding
	// user.db and a lock on the installed exe that wedges the next NSIS update.
	watchParentDeath()

	// Apply any pending app reset or app-state import BEFORE config is loaded
	// and user.db is opened. A "data" reset wipes user.db + backups but keeps
	// config.yaml; a "factory" reset also moves config.yaml aside so
	// config.Load below recreates defaults and the app reopens to onboarding.
	// An import now includes config.yaml itself (merged over whatever's
	// local), so it must also precede config.Load — otherwise the Manager
	// loaded here would hold pre-import values and the first Update() call
	// would silently overwrite the just-imported file. Set-aside files get a
	// .prereset/.preimport suffix for recovery.
	if appHome, hErr := apphome.Dir(); hErr == nil {
		userDBPath := filepath.Join(appHome, "user.db")
		backupsDir := filepath.Join(appHome, "backups")
		configPath := filepath.Join(appHome, "config.yaml")

		rm := appbackup.New(userDBPath, backupsDir, appHome, configPath, runtimeAppVersion())
		if mode, rErr := rm.ApplyPendingReset(); rErr != nil {
			slog.Error("apply pending app reset", "err", rErr)
		} else if mode != "" {
			slog.Info("applied pending app reset; moved data aside", "mode", mode)
		}

		// Move any backups from the legacy <exe_dir>/backups location before
		// the import swap runs, so a pending import sees the up-to-date set.
		backup.MigrateLegacyDir(backupsDir)
		appBackup := appbackup.New(userDBPath, backupsDir, appHome, configPath, runtimeAppVersion())
		applied, err := appBackup.ApplyPendingImport()
		if err != nil {
			slog.Error("apply pending app import", "err", err)
		} else if applied {
			slog.Info("applied pending app-state import; swapped user.db, backups dir, and config.yaml")
		}

		// A portable home may have moved since the last launch (folder
		// renamed, new PC, or seeded by the first-run import): point custom
		// sound paths that lived under the old home at the new one. After
		// the pending reset/import above, before config.Load below.
		if apphome.Portable() {
			if err := appbackup.RelocateHome(appHome, userDBPath, configPath); err != nil {
				slog.Error("relocate portable home", "err", err)
			}
		}
	}

	cfgMgr, err := config.Load()
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}
	slog.Info("config loaded", "path", cfgMgr.Path())
	// Honor the saved verbose-logging preference for the rest of this session;
	// the Settings toggle re-applies it live via the config update handler.
	applog.SetDebug(cfgMgr.Get().Preferences.DebugLogging)

	// CLI flag overrides config file address when explicitly provided.
	listenAddr := cfgMgr.Get().ServerAddr
	if *addr != "" {
		listenAddr = *addr
	}

	if st, statErr := os.Stat(*dbPath); statErr != nil {
		slog.Error("quarm.db stat failed",
			"path", *dbPath,
			"err", statErr,
		)
	} else {
		slog.Info("quarm.db located",
			"path", *dbPath,
			"size_bytes", st.Size(),
			"mode", st.Mode().String(),
			"mod_time", st.ModTime().Format(time.RFC3339),
		)
	}

	database, err := db.Open(*dbPath)
	if err != nil {
		slog.Error("open database",
			"err", err,
			"path", *dbPath,
			"hint", "If error is 'unable to open database file' the file exists "+
				"but the process cannot open it. Common causes: AV ACL on the "+
				"file, OneDrive Files-on-Demand placeholder, stale -journal/-wal "+
				"sibling, or install on a read-only / unusual filesystem.",
		)
		os.Exit(1)
	}
	defer database.Close()

	// Note: the PoP item gate is no longer built at startup. It now loads from
	// a precomputed set embedded at build time (db/pop_gated.json, regenerated
	// by cmd/pop-index), so the gear-upgrade finder reads it instantly on first
	// use. Building it live was a multi-second loot/spawn join pass that, when
	// run here, delayed BACKEND_PORT and showed as a black launch screen.

	hub := ws.NewHub()
	go hub.Run()

	// zealWatcher is initialized after charStore is opened; see below.

	backupMgr, err := backup.NewManager(cfgMgr)
	if err != nil {
		slog.Error("open backup manager", "err", err)
		os.Exit(1)
	}
	defer backupMgr.Close()
	go backupMgr.StartWatcher(context.Background())
	go backupMgr.StartScheduler(context.Background())
	go backupMgr.StartFileHistory(context.Background())

	// Trigger store: uses the same user.db as the backup manager but opens its
	// own connection (WAL mode handles concurrent access safely).
	home, err := apphome.Dir()
	if err != nil {
		slog.Error("get app home dir", "err", err)
		os.Exit(1)
	}
	triggerStore, err := trigger.OpenStore(filepath.Join(home, "user.db"))
	if err != nil {
		slog.Error("open trigger store", "err", err)
		os.Exit(1)
	}
	defer triggerStore.Close()

	charStore, err := character.OpenStore(filepath.Join(home, "user.db"))
	if err != nil {
		slog.Error("open character store", "err", err)
		os.Exit(1)
	}
	defer charStore.Close()

	// Player tracker: persists every /who row to user.db so the user can
	// build a history of players they've encountered. Non-fatal — failing
	// here only disables the Players page; the rest of the app runs fine.
	playerStore, err := players.OpenStore(filepath.Join(home, "user.db"))
	var playersConsumer *players.Consumer
	if err != nil {
		slog.Warn("open player tracker (disabled)", "err", err)
	} else {
		defer playerStore.Close()
		playersConsumer = players.NewConsumer(playerStore)
	}

	// Chat history: persists player chat across tells + guild/raid/group/ooc/
	// auction/shout and named channels so the user can browse history. Non-fatal
	// — failing here only disables the Chat History page.
	chatStore, err := chat.OpenStore(filepath.Join(home, "user.db"))
	var chatConsumer *chat.Consumer
	if err != nil {
		slog.Warn("open chat history (disabled)", "err", err)
		chatStore = nil
	} else {
		defer chatStore.Close()
	}

	// Loot tracker: persists "has looted" lines into a searchable feed.
	// Non-fatal — failing here only disables the Loot Tracker page.
	lootStore, err := loot.OpenStore(filepath.Join(home, "user.db"))
	var lootConsumer *loot.Consumer
	if err != nil {
		slog.Warn("open loot tracker (disabled)", "err", err)
		lootStore = nil
	} else {
		defer lootStore.Close()
	}

	// Kill tracker: persists every kill the log shows (Kill Log) and stores
	// the user's kill counters. Non-fatal — failing here disables the Kill
	// Log and leaves counters in memory only.
	killStore, err := killtracker.OpenStore(filepath.Join(home, "user.db"))
	var killLogger *killtracker.Logger
	if err != nil {
		slog.Warn("open kill tracker (disabled)", "err", err)
		killStore = nil
	} else {
		defer killStore.Close()
	}
	// A kill target that resolves to no npc_types row (under any placeholder
	// decoration) is a player death, kept out of the default Kill Log view.
	killClassify := func(name string) bool {
		for _, alt := range db.NPCNameVariantCandidates(strings.ReplaceAll(name, " ", "_")) {
			if _, ok := database.GetNPCIDByName(alt); ok {
				return true
			}
		}
		return false
	}

	// Skill tracker: persists each character's skill values from "You have
	// become better at X! (N)" lines. Non-fatal — failing here only disables
	// the character Skills tab.
	skillsStore, err := skills.OpenStore(filepath.Join(home, "user.db"))
	var skillsConsumer *skills.Consumer
	if err != nil {
		slog.Warn("open skill tracker (disabled)", "err", err)
		skillsStore = nil
	} else {
		defer skillsStore.Close()
	}

	// Progression tracker: persists a timestamped journal of level/AA/spell/
	// skill milestones (backfillable from the log) plus periodic coin/totals
	// snapshots from Zeal exports (not backfillable). Non-fatal — failing
	// here only disables the Character Info Recap tab.
	progressStore, err := progress.OpenStore(filepath.Join(home, "user.db"))
	var progressConsumer *progress.Consumer
	if err != nil {
		slog.Warn("open progression tracker (disabled)", "err", err)
		progressStore = nil
	} else {
		defer progressStore.Close()
	}

	// Stat snapshots: parses Zeal's /mystats output blocks out of the log and
	// stores each as a comparable snapshot. Non-fatal — failing here only
	// disables the Character Info stat-snapshot view.
	mystatsStore, err := mystats.OpenStore(filepath.Join(home, "user.db"))
	var mystatsConsumer *mystats.Consumer
	if err != nil {
		slog.Warn("open stat snapshots (disabled)", "err", err)
		mystatsStore = nil
	} else {
		defer mystatsStore.Close()
	}

	// Keyring tracker: persists per-character /keys snapshots. Master list
	// is loaded from quarm.db keyring_data once at startup (read-only data).
	// Non-fatal — failing here only disables the Keyring section in the Key
	// Tracker page.
	keyringStore, err := keyring.OpenStore(filepath.Join(home, "user.db"))
	var (
		keyringConsumer *keyring.Consumer
		keyringMaster   []keyring.MasterEntry
	)
	if err != nil {
		slog.Warn("open keyring tracker (disabled)", "err", err)
	} else {
		defer keyringStore.Close()
		keyringMaster, err = keyring.LoadMaster(database.DB)
		if err != nil {
			slog.Warn("load keyring master list (tracker disabled)", "err", err)
			keyringStore.Close()
			keyringStore = nil
		} else {
			slog.Info("keyring master list loaded", "count", len(keyringMaster))
		}
	}

	// Changelog: parsed once at startup for the "what's new" popup and the
	// Settings > Changelog tab. Non-fatal — a missing/unreadable file just
	// means those surfaces show nothing.
	changelogEntries, err := changelog.Load(defaultChangelogPath())
	if err != nil {
		slog.Warn("load changelog (feature disabled)", "err", err)
	} else {
		slog.Info("changelog loaded", "entries", len(changelogEntries))
	}

	// PoP flagging tracker: persists per-character planar-progression state.
	// Non-fatal — failing here only disables the PoP Flags page.
	popflagStore, err := popflag.OpenStore(filepath.Join(home, "user.db"))
	if err != nil {
		slog.Warn("open pop flag tracker (disabled)", "err", err)
		popflagStore = nil
	} else {
		defer popflagStore.Close()
	}

	// Lockout tracker: persists per-character /sll loot & legacy-item lockout
	// snapshots. Non-fatal — failing here only disables the Lockouts page.
	// User-authored map markers (phase 4c). In user.db, not maps.db: maps.db is a
	// shipped read-only artifact replaced by every app update, so markers written
	// there would be destroyed on the next release.
	mapAnnotations, err := maps.OpenAnnotationStore(filepath.Join(home, "user.db"))
	if err != nil {
		slog.Error("open map annotation store", "err", err)
		os.Exit(1)
	}
	defer mapAnnotations.Close()

	blockbuffStore, err := blockbuff.OpenStore(filepath.Join(home, "user.db"))
	var blockbuffConsumer *blockbuff.Consumer
	if err != nil {
		slog.Warn("open blocked buffs store (disabled)", "err", err)
		blockbuffStore = nil
	} else {
		defer blockbuffStore.Close()
	}

	lockoutStore, err := lockout.OpenStore(filepath.Join(home, "user.db"))
	var lockoutConsumer *lockout.Consumer
	var popflagConsumer *popflag.Consumer
	if err != nil {
		slog.Warn("open lockout tracker (disabled)", "err", err)
		lockoutStore = nil
	} else {
		defer lockoutStore.Close()
	}

	// Raid knowledge base + composition checker store. The store seeds itself
	// with the starter taxonomy + encounters (aow) on first open — same
	// non-fatal pattern as lockouts: a failure here only disables the raid
	// features. Zone ids are resolved from quarm.db at seed time.
	raidStore, err := raidcomp.OpenStore(
		filepath.Join(home, "user.db"),
		func(longName string) int {
			if id, ok := database.ZoneIDByLongName(longName); ok {
				return id
			}
			return 0
		},
	)
	if err != nil {
		slog.Warn("open raid composition store (disabled)", "err", err)
		raidStore = nil
	} else {
		defer raidStore.Close()
	}

	// Build the spell-landed detection index from the read-only spells_new
	// table. Failure here is non-fatal — without the index, ParseLine simply
	// won't emit EventSpellLanded events and the engine falls back to the
	// (less accurate) cast-begin path.
	if msgs, err := database.LoadCastMessages(); err != nil {
		slog.Warn("load cast messages (spell-landed detection disabled)", "err", err)
	} else {
		idxMsgs := make([]logparser.CastMessage, 0, len(msgs))
		for _, m := range msgs {
			idxMsgs = append(idxMsgs, logparser.CastMessage{
				SpellID:     m.SpellID,
				SpellName:   m.SpellName,
				CastOnYou:   m.CastOnYou,
				CastOnOther: m.CastOnOther,
			})
		}
		logparser.SetCastIndex(logparser.NewCastIndex(idxMsgs))
		slog.Info("spell-landed index loaded", "entries", len(idxMsgs))
	}

	// Spell Emote Customizer (Settings > Developer): lets developer-mode
	// users edit the client-visible chat emote text in spells_en.txt.
	// Non-fatal — failing here only disables the emote editor panel.
	emoteStore, err := emote.OpenStore(filepath.Join(home, "user.db"))
	var emoteService *emote.Service
	if err != nil {
		slog.Warn("open spell emote store (editor disabled)", "err", err)
	} else {
		defer emoteStore.Close()
		emoteService = emote.NewService(emoteStore, cfgMgr, filepath.Join(home, "spell-emotes"), database)
		emoteWatcher := emote.NewWatcher(cfgMgr, hub, emoteService)
		go emoteWatcher.Start(context.Background())
	}

	zealWatcher := zeal.NewWatcher(cfgMgr, hub, charStore)
	// Sync every stored character's persona/stats/AAs from their Quarmy export
	// at startup. The polling loop only refreshes the active character, so
	// without this initial sweep the Characters page reads stale levels for
	// anyone not currently logged in.
	go zealWatcher.RefreshAllPersonas()
	go zealWatcher.Start(context.Background())

	// Zeal settings checklist (Settings › Zeal): proof that each Zeal feature
	// is working, persisted per Zeal build in config.yaml. The saved map is
	// replaced, never mutated, since Get() hands out the same map to readers.
	zealCaps := zeal.NewCapTracker(
		func() map[string]string { return cfgMgr.Get().Preferences.ZealCapsSeen },
		func(id zeal.CapID, identity string) {
			if err := cfgMgr.Modify(func(c *config.Config) {
				next := make(map[string]string, len(c.Preferences.ZealCapsSeen)+1)
				for k, v := range c.Preferences.ZealCapsSeen {
					next[k] = v
				}
				next[string(id)] = identity
				c.Preferences.ZealCapsSeen = next
			}); err != nil {
				slog.Warn("zeal: persist checklist proof", "err", err)
				return
			}
			hub.Broadcast(ws.Event{Type: "config:updated", Data: cfgMgr.Get()})
		},
		func() { hub.Broadcast(ws.Event{Type: "zeal:settings"}) },
	)
	zealWatcher.SetCapTracker(zealCaps)
	go zealCaps.WatchINI(context.Background(), func() string { return cfgMgr.Get().EQPath }, 2*time.Second)

	// Seed each stored character's last-seen zone from the tail of their log
	// file so the Recap tab shows "Camped in …" straight away, without waiting
	// for a live zone-in. Only fills a gap or a newer sighting — a value the
	// live parser already recorded (equal or fresher timestamp) is left alone.
	go func() {
		eqPath := cfgMgr.Get().EQPath
		if eqPath == "" {
			return
		}
		chars, err := charStore.List()
		if err != nil {
			slog.Warn("seed last zones: list characters", "err", err)
			return
		}
		for _, c := range chars {
			zone, ts, ok := logparser.LastZoneInLog(eqPath, c.Name)
			if !ok || ts.Unix() <= c.LastZoneAt {
				continue
			}
			if err := charStore.UpdateLastZone(c.Name, zone, ts.Unix()); err != nil {
				slog.Warn("seed last zone", "character", c.Name, "err", err)
				continue
			}
			slog.Info("seeded last zone from log tail", "character", c.Name, "zone", zone)
			hub.Broadcast(ws.Event{Type: "character:zone", Data: map[string]any{
				"name":         c.Name,
				"last_zone":    zone,
				"last_zone_at": ts.Unix(),
			}})
		}
	}()

	// NPC overlay tracker: watches log events to infer the current combat target
	// and broadcasts overlay:npc_target WebSocket events with full NPC data.
	npcTracker := overlay.NewNPCTracker(hub, database)

	// Forward declaration so the tailer pointer can be referenced inside the
	// closures passed to the combat tracker and timer engine. The tailer is
	// created below after both are wired up.
	var tailer *logparser.Tailer

	// Combat tracker: watches log events to group hits into fights, track
	// per-entity damage, and broadcast overlay:combat WebSocket events. The
	// player-name closure lets it relabel "You" rows with the active
	// character name so they merge with pet rows on the frontend rollup.
	combatTracker := combat.NewTracker(hub, func() string {
		if tailer != nil {
			if name := tailer.ActiveCharacter(); name != "" {
				return name
			}
		}
		return cfgMgr.Get().Character
	})
	// Fight inactivity timeout: read live from config so a settings change
	// applies to the next armed timer. This is the main way a parse ends now
	// that zoning/death don't force-clear fights. 0 falls back to the tracker's
	// built-in default; the config layer already backfills it to 60.
	combatTracker.SetFightTimeoutFn(func() time.Duration {
		secs := cfgMgr.Get().Combat.FightTimeoutSeconds
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	})

	// Threat meter: estimates the active character's own per-mob hate from its
	// own combat log lines, reusing the same mob keys as the combat tracker.
	// Damage hate is observed directly; spell instant-hate comes from the game
	// DB. Always running so the overlay has data the moment it's opened.
	activeCharName := func() string {
		if tailer != nil {
			if name := tailer.ActiveCharacter(); name != "" {
				return name
			}
		}
		return cfgMgr.Get().Character
	}
	// Static hate modifier: the auto-detected Spell Casting Subtlety AA (the only
	// hate AA in Quarm) plus the user's manual gear modifier. Memoised — it only
	// changes when the character or their AAs change.
	staticHatemod := &staticHatemodProvider{
		activeName: activeCharName,
		manualPct:  func() int { return cfgMgr.Get().Preferences.ThreatHatemodPct },
		getChar:    charStore.GetByName,
		listAAs:    charStore.ListAAs,
		aaBonuses:  database.AAStatBonuses,
	}
	threatTracker := threat.NewTracker(hub, threat.NewCalculator(database, database), staticHatemod.value)
	// Melee swing hate is a flat per-swing value (equipped weapon damage +
	// primary-hand bonus), not the white damage rolled — so the meter needs the
	// active character's equipped primary weapon, level, and class. Resolved from
	// the Zeal inventory export + character row, memoised, with a graceful
	// fall-back to observed damage when any of those are unknown.
	meleeHate := &meleeSwingHateProvider{
		activeName: activeCharName,
		inventory:  zealWatcher.Inventory,
		getItem:    database.GetItem,
		getChar:    charStore.GetByName,
	}
	threatTracker.SetMeleeSwingHateFn(meleeHate.value)
	// Backstab hate is its flat base damage (skill/weapon-derived), not the large
	// rolled backstab number — so it needs the same primary-weapon lookup, gated
	// to a piercer.
	threatTracker.SetBackstabHateFn(meleeHate.backstab)
	// selfNameFn resolves the active character's display name so a taunt
	// emote (or, for the raid assembler below, a departure spell) naming the
	// player can be recognised as "us". Shared by both the personal meter and
	// the raid-wide assembler so they agree on who "You" is.
	selfNameFn := func() string {
		if tailer != nil {
			if name := tailer.ActiveCharacter(); name != "" {
				return name
			}
		}
		return cfgMgr.Get().Character
	}
	threatTracker.SetSelfNameFn(selfNameFn)
	// A successful Taunt sets hate to topHate+10 server-side, but this meter
	// only ever sees the active character's own outgoing damage — it has no
	// way to know what "the top" is on its own. Estimate it from the combat
	// tracker's raid-wide observed damage (the same data source the raid
	// threat assembler uses), which is always being collected for the DPS
	// meter regardless of whether the raid threat feature is enabled.
	threatTracker.SetTopHateFn(func(mob string) int64 {
		var top int64
		mobs := combatTracker.RaidThreatDamage()
		// The fight key may differ from the threat key in first-letter case
		// for an article-less NPC (see logparser.MatchNPCNameCase).
		mob = logparser.MatchNPCNameCase(mob, func(n string) bool {
			for _, md := range mobs {
				if md.Mob == n {
					return true
				}
			}
			return false
		})
		for _, md := range mobs {
			if md.Mob != mob {
				continue
			}
			for _, atk := range md.Attackers {
				if atk.Name == "You" {
					continue
				}
				if atk.Damage > top {
					top = atk.Damage
				}
			}
			break
		}
		return top
	})
	// Drive the live (rolling-window) hate rate: rebroadcast once a second while
	// any mob is tracked so the per-second meter decays on screen between log
	// events instead of freezing at its last value.
	go threatTracker.RunLiveTicker(context.Background(), time.Second)

	// Coalesce combat-meter broadcasts: per-hit/heal updates mark the state
	// dirty and this ticker flushes them at most once a second, instead of
	// re-marshaling the whole combat state (merged fight + archived fights +
	// deaths) on every damage line during raid AoE spam. Fight-start/end and
	// death transitions still broadcast immediately.
	go combatTracker.RunLiveTicker(context.Background(), time.Second)

	// Raid-estimate threat: an experimental per-mob, per-player ESTIMATED hate
	// view assembled from the combat tracker's observed damage (×class/player
	// hate mods) plus this character's high-fidelity personal hate. Dev-gated;
	// reads its config live. Rebroadcasts once a second while combat is active.
	raidThreatAssembler := raidthreat.NewAssembler(hub, combatTracker, threatTracker,
		func() bool { return cfgMgr.Get().Preferences.RaidThreatEnabled },
		func() map[string]int { return cfgMgr.Get().Preferences.RaidThreatClassMods },
		func() map[string]int { return cfgMgr.Get().Preferences.RaidThreatPlayerMods },
		selfNameFn, // so a taunt emote naming the player maps to "You"
	)
	go raidThreatAssembler.RunTicker(context.Background(), time.Second)

	// Combat history store: persists every archived fight to user.db so the
	// in-memory ring buffer is no longer the only record. Failure here is
	// non-fatal — the tracker still works in memory-only mode without it.
	historyStore, err := combat.OpenHistoryStore(filepath.Join(home, "user.db"))
	if err != nil {
		slog.Warn("open combat history (persistence disabled)", "err", err)
	} else {
		defer historyStore.Close()
		combatTracker.SetHistoryStore(historyStore)
		// Prune anything older than the configured retention window on
		// startup, then once per hour while the server runs. Running on a
		// goroutine so a slow / contended user.db can't delay startup.
		go pruneCombatHistory(context.Background(), historyStore, cfgMgr)
	}

	// Class resolvers stamp the canonical base class onto every EntityStats
	// row so the DPS meter can render each combatant's bar in the user's
	// per-class colour. selfClassFn covers the active character; the
	// resolver falls back to the /who tracker for other players.
	// classByNameCache memoizes per-name base-class lookups. stampClasses
	// re-resolves every combatant on each combat broadcast, and each miss is a
	// user.db read taken under the tracker lock — heavy during a raid with many
	// distinct combatants. A player's base class is stable within a session, so
	// a short TTL eliminates the per-frame reads while staying self-healing if an
	// early /who reported an odd class. Guarded by its own mutex since the
	// closure must be safe regardless of who calls it.
	type classCacheEntry struct {
		cls string
		exp time.Time
	}
	var classCacheMu sync.Mutex
	classByNameCache := map[string]classCacheEntry{}
	const classCacheTTL = 30 * time.Second

	combatTracker.SetClassResolvers(
		func() string {
			cfg := cfgMgr.Get()
			var charName string
			if tailer != nil {
				charName = tailer.ActiveCharacter()
			}
			if charName == "" {
				charName = cfg.Character
			}
			if charName == "" {
				return ""
			}
			if c, ok, err := charStore.GetByName(charName); err == nil && ok {
				return players.ClassNameByIndex(c.Class)
			}
			return ""
		},
		func(name string) string {
			if playerStore == nil || name == "" {
				return ""
			}
			classCacheMu.Lock()
			if e, ok := classByNameCache[name]; ok && time.Now().Before(e.exp) {
				classCacheMu.Unlock()
				return e.cls
			}
			classCacheMu.Unlock()
			s, err := playerStore.Get(name)
			if err != nil || s == nil {
				return ""
			}
			// EffectiveClass prefers the /who-discovered class but falls back
			// to the user's manual override for always-anonymous players, so
			// DPS bars colour correctly for hidden guildmates.
			cls := players.BaseClassOf(s.EffectiveClass)
			classCacheMu.Lock()
			classByNameCache[name] = classCacheEntry{cls: cls, exp: time.Now().Add(classCacheTTL)}
			classCacheMu.Unlock()
			return cls
		},
	)

	// Spell timer engine: watches cast/resist/fade events, maintains countdown
	// timers per active spell, and broadcasts overlay:timers WebSocket events.
	// The CharacterContext closure feeds buffmod the active char + EQ path so
	// AA/item duration focuses extend the displayed timer.
	timerEngine := spelltimer.NewEngine(hub, database, func() (string, string, int) {
		cfg := cfgMgr.Get()
		var charName string
		if tailer != nil {
			charName = tailer.ActiveCharacter()
		} else {
			charName = cfg.Character
		}
		class := -1
		if charName != "" {
			if c, ok, err := charStore.GetByName(charName); err == nil && ok {
				class = c.Class
			}
		}
		return cfg.EQPath, charName, class
	}, func() string {
		return cfgMgr.Get().SpellTimer.TrackingScope
	}, func() (bool, int) {
		// Class filter resolves the active character's class index from the
		// character store on every cast; an unset / unknown class returns -1
		// so the engine treats the filter as inactive even when enabled.
		cfg := cfgMgr.Get()
		if !cfg.SpellTimer.ClassFilter {
			return false, -1
		}
		var charName string
		if tailer != nil {
			charName = tailer.ActiveCharacter()
		} else {
			charName = cfg.Character
		}
		if charName == "" {
			return true, -1
		}
		c, ok, err := charStore.GetByName(charName)
		if err != nil || !ok {
			return true, -1
		}
		return true, c.Class
	}, func() string {
		return cfgMgr.Get().SpellTimer.TrackingMode
	}, func() []int {
		// Owned item IDs for the active character, from the latest Zeal
		// inventory export — lets the engine break ties between clickies that
		// share land text by picking the one the player actually carries.
		inv := zealWatcher.Inventory()
		if inv == nil {
			return nil
		}
		var charName string
		if tailer != nil {
			charName = tailer.ActiveCharacter()
		}
		if charName != "" && inv.Character != "" &&
			!strings.EqualFold(inv.Character, charName) {
			return nil // stale export for a different character
		}
		ids := make([]int, 0, len(inv.Entries))
		for _, entry := range inv.Entries {
			if entry.ID > 0 {
				ids = append(ids, entry.ID)
			}
		}
		return ids
	}, func() bool {
		return cfgMgr.Get().SpellTimer.KeepExpiredTimers
	}, func() bool {
		s := cfgMgr.Get().CHChain
		return s.Enabled && s.PossibleMissEnabled
	})
	// Measured HP/mana regen per tick, from Zeal's HP/mana labels and the
	// gauge 24 tick phase. Shown on Character Info.
	regenTracker := regen.NewTracker(hub, timerEngine.NextServerTick, spelltimer.ServerTickPeriod)

	timerEngine.SetExpiredKeepProvider(func(spellName string, detrimental bool) time.Duration {
		return cfgMgr.Get().SpellTimer.ExpiredKeep(spellName, detrimental)
	})
	// Duration formulas scale with caster level (still meaningful 60→65);
	// level comes from the Zeal quarmy export stored on the character.
	timerEngine.SetLevelProvider(func() int {
		var charName string
		if tailer != nil {
			charName = tailer.ActiveCharacter()
		} else {
			charName = cfgMgr.Get().Character
		}
		if charName == "" {
			return 0
		}
		c, ok, err := charStore.GetByName(charName)
		if err != nil || !ok {
			return 0
		}
		return c.Level
	})
	// Other players' casts are attributed via "begins to cast a spell." lines
	// (timerEngine.HandleLine); their level comes from /who history so
	// level-scaled durations use the real caster level. Cached briefly: a
	// raid fires many lands per second against the same few casters.
	type playerInfoEntry struct {
		class, level int
		ok           bool
		exp          time.Time
	}
	var playerInfoMu sync.Mutex
	playerInfoCache := map[string]playerInfoEntry{}
	timerEngine.SetPlayerInfoProvider(func(name string) (int, int, bool) {
		if playerStore == nil || name == "" {
			return 0, 0, false
		}
		key := strings.ToLower(name)
		playerInfoMu.Lock()
		if e, ok := playerInfoCache[key]; ok && time.Now().Before(e.exp) {
			playerInfoMu.Unlock()
			return e.class, e.level, e.ok
		}
		playerInfoMu.Unlock()
		entry := playerInfoEntry{exp: time.Now().Add(30 * time.Second)}
		if s, err := playerStore.Get(name); err == nil && s != nil {
			entry.class = players.ClassIndexOf(s.EffectiveClass)
			entry.level = s.EffectiveLevel
			entry.ok = entry.class >= 0 && entry.level > 0
		}
		playerInfoMu.Lock()
		playerInfoCache[key] = entry
		playerInfoMu.Unlock()
		return entry.class, entry.level, entry.ok
	})
	timerEngine.SetOnlyMyCastsProvider(func() bool {
		return cfgMgr.Get().SpellTimer.OnlyMyCasts
	})
	timerEngine.SetHiddenDetrimProvider(func(spellName string) bool {
		return cfgMgr.Get().Preferences.DetrimSpellOverride(spellName) == config.DetrimOverrideHide
	})
	go timerEngine.Start(context.Background())

	// CH-chain matcher: watches raid chat for chain-call lines and creates
	// ch_chain countdown timers in the engine. Reads its regex/cadence/enabled
	// state live from config so Settings changes take effect without a restart.
	chChainMatcher := chchain.New(timerEngine, func() config.CHChainSettings {
		return cfgMgr.Get().CHChain
	})

	// CH-chain cast watcher: confirms a chain timer's caster actually began
	// casting shortly after their callout, so the overlay doesn't flag it a
	// possible miss. See internal/chchain/cast_watcher.go for why this
	// watches the generic "begins to cast" line rather than the heal landing.
	chChainCastWatcher := chchain.NewCastWatcher(chChainMatcher, func() config.CHChainSettings {
		return cfgMgr.Get().CHChain
	})

	// CH-chain interrupt watcher: un-confirms an already-confirmed chain
	// timer if that caster's cast is then observed being interrupted before
	// it would have landed, so it's correctly flagged a possible miss
	// instead of quietly expiring as if the heal landed. Off by default via
	// CHChainSettings.InterruptDetectionEnabled — see
	// internal/chchain/interrupt_watcher.go.
	chChainInterruptWatcher := chchain.NewInterruptWatcher(chChainMatcher, func() config.CHChainSettings {
		return cfgMgr.Get().CHChain
	})

	// CH Metronome self-cast watcher: broadcasts a confirmation event when the
	// local player begins casting a recognized CH-chain heal, so the metronome
	// can show a confirmed "cast sent" state instead of just assuming it once
	// its countdown elapses. See internal/chchain/self_cast_watcher.go.
	chMetronomeSelfCastWatcher := chchain.NewSelfCastWatcher(hub, func() config.CHChainSettings {
		return cfgMgr.Get().CHChain
	})

	// Respawn (death) timer engine: starts a countdown when a mob is killed,
	// using the spawn data's respawn time for the player's current zone.
	respawnEngine := respawn.NewEngine(hub, database)
	respawnEngine.SetPinHandoffSource(func() bool { return cfgMgr.Get().Preferences.RespawnPinHandoff })
	go respawnEngine.Start(context.Background())

	// dbg.txt names the zone server of each zone-in, which tells copies of a
	// zone apart; respawn timers and zone kill counters are kept per copy.
	// The kill counters are built later, so they're reached through
	// zoneCopyKills once set.
	var zoneCopyKills atomic.Pointer[killtracker.Engine]
	zoneCopyLong := func(short string) string {
		if z, err := database.GetZoneByShortName(short); err == nil && z != nil {
			return z.LongName
		}
		return ""
	}
	zoneCopyReader := logparser.NewZoneCopyReader(cfgMgr, func(c logparser.ZoneCopy) {
		slog.Info("respawn: zone copy", "zone", c.Zone, "server", c.Token)
		respawnEngine.SetZoneCopy(c.Zone, c.Token)
		if k := zoneCopyKills.Load(); k != nil {
			k.SetZoneCopy(zoneCopyLong(c.Zone), c.Token)
		}
	})
	go zoneCopyReader.Start(context.Background())

	// Invalidate the engine's modifier cache whenever the Quarmy export is
	// refreshed (new inventory or AAs). Without this, equipping/unequipping a
	// focus item wouldn't take effect until the app restarts.
	zealWatcher.SetQuarmyCallback(func(_ string) {
		timerEngine.RefreshModifiers()
	})

	// One-time backfill: existing triggers (created before per-character
	// support) get every known character checked, so the user can prune from
	// there. Skipped on fresh installs with no characters yet.
	if chars, err := charStore.List(); err == nil {
		names := make([]string, 0, len(chars))
		for _, c := range chars {
			if c.Name != "" {
				names = append(names, c.Name)
			}
		}
		if err := triggerStore.BackfillCharactersIfNeeded(names); err != nil {
			slog.Warn("trigger character backfill failed", "err", err)
		}
	}

	// One-time rename of the legacy "Group Awareness" pack to "General
	// Triggers", plus insertion of Spell Resist / Spell Interrupt triggers
	// for users who already had the pack installed. Must run before
	// ApplyDefaultUpdates so the renamed pack name matches the DefaultUpdate
	// entry that targets "General Triggers".
	if err := triggerStore.MigrateGroupAwarenessToGeneralTriggers(); err != nil {
		slog.Warn("trigger general-triggers migration failed", "err", err)
	}
	if err := triggerStore.MigrateMezBrokeTTSPronunciation(); err != nil {
		slog.Warn("trigger mez-broke tts migration failed", "err", err)
	}
	if err := triggerStore.MigrateMezBrokeDropNonMezzes(); err != nil {
		slog.Warn("trigger mez-broke pattern migration failed", "err", err)
	}
	if err := triggerStore.MigrateRemoveDuplicateClassPackTriggers(); err != nil {
		slog.Warn("trigger class-pack dupe removal failed", "err", err)
	}
	// In-place fix for packs imported before the debuff-pattern broadening and
	// the Bard 54s→18s song-duration correction. Only rewrites the pattern /
	// duration columns of un-customized rows; never touches user actions/alerts.
	if err := triggerStore.MigrateBroadenDebuffPatternsAndBardDurations(); err != nil {
		slog.Warn("trigger debuff-pattern/bard-duration migration failed", "err", err)
	}
	// In-place upgrade for buff triggers imported before target capture: wraps
	// the cast-on-other branch's name in a capture group and sets the target
	// field so group buffs show the "on <target>" overlay suffix. Only patches
	// un-customized built-in rows.
	if err := triggerStore.MigrateAddBuffTargetCapture(); err != nil {
		slog.Warn("trigger buff-target-capture migration failed", "err", err)
	}
	// In-place broadening of the Raid Alerts assist-call trigger to also match
	// "kill" calls and dash-arrow decorations. Only rewrites the pattern of the
	// un-customized built-in row.
	if err := triggerStore.MigrateBroadenAssistCallPattern(); err != nil {
		slog.Warn("trigger assist-call broaden migration failed", "err", err)
	}
	// Imported triggers that were disabled because RE2 rejected their
	// lookaround/backreference patterns now run on the regexp2 fallback.
	if n, err := triggerStore.MigrateEnableBacktrackingPatterns(); err != nil {
		slog.Warn("trigger backtracking-pattern migration failed", "err", err)
	} else if n > 0 {
		slog.Info("trigger: re-enabled imported triggers with lookaround patterns", "count", n)
	}

	// One-time additive default updates for built-in packs. Each is keyed
	// and runs at most once, making only additive edits to installed pack
	// triggers (appending exclude patterns, filling in a missing cooldown)
	// — preserves user customizations while still letting hotfixes (e.g.
	// new "Incoming Tell" excludes, the monk Feign Death reuse timer) reach
	// existing installs without a destructive reinstall.
	if mutated, err := trigger.ApplyDefaultUpdates(triggerStore, trigger.DefaultUpdates()); err != nil {
		slog.Warn("trigger default updates failed", "err", err)
	} else if mutated > 0 {
		slog.Info("trigger default updates applied", "mutated_triggers", mutated)
	}

	activeChar := func() string {
		if tailer != nil {
			return tailer.ActiveCharacter()
		}
		return cfgMgr.Get().Character
	}
	// logZoneOf returns the zone a character is in now, from the newest
	// zone-in line in their log ("" when unknown).
	logZoneOf := func(character string) string {
		eqPath := cfgMgr.Get().EQPath
		if eqPath == "" || character == "" {
			return ""
		}
		zone, _, ok := logparser.LastZoneInLog(eqPath, character)
		if !ok {
			return ""
		}
		return zone
	}
	// Pet overlay: the active character's charmed/summoned pet. Its npc_types
	// row comes from the NPC overlay's spawn-id cache (target_id == pet_id
	// while charming); the spell-name sets recognise `/pet health` replies.
	petCfg := petoverlay.Config{
		Resolver: npcTracker,
		Broadcast: func(st petoverlay.State) {
			hub.Broadcast(ws.Event{Type: petoverlay.WSEventPetState, Data: st})
		},
		ActiveChar: activeChar,
		CharmTimer: timerEngine.ActiveCharm,
		PetTimers:  timerEngine.SpellsOnTarget,
		Settings: func() config.PetOverlaySettings {
			return cfgMgr.Get().Preferences.PetOverlay
		},
		// Pet alerts (charm expiring, low HP, buff missing) are synthetic
		// trigger fires, like the wishlist watcher's.
		FireAlert: func(f trigger.TriggerFired) {
			hub.Broadcast(ws.Event{Type: trigger.WSEventTriggerFired, Data: f})
		},
		ZoneShort: func(long string) string {
			short, err := database.GetZoneShortNameByLongName(long)
			if err != nil {
				return ""
			}
			return short
		},
	}
	if spells, err := database.SpellMetaByName(); err != nil {
		slog.Warn("load spell names (pet health parsing disabled)", "err", err)
	} else {
		petCfg.LookupSpell = func(name string) (petoverlay.SpellInfo, bool) {
			m, ok := spells[name]
			return petoverlay.SpellInfo{ID: m.ID, Icon: m.Icon, Beneficial: m.Beneficial, Charm: m.Charm, LandText: m.LandText}, ok
		}
		// `/pet health` replies prune timers the pet no longer carries.
		petCfg.Reconcile = timerEngine.ReconcileTargetEffects
		if lands, err := database.SpellLandTexts(); err != nil {
			slog.Warn("load spell land texts (pet health can't judge trigger timers)", "err", err)
		} else {
			petCfg.LandTextByID = func(id int) string { return lands[id] }
		}
	}
	// Summoned pets: each summoning spell's pet row, and the rows for
	// matching a targeted pet's live attributes.
	if bySpell, rows, err := database.PetSummons(); err != nil {
		slog.Warn("load pet summons (summoned pet stats disabled)", "err", err)
	} else {
		petCfg.Summons = petoverlay.PetSummons{BySpell: bySpell, Rows: rows}
	}
	petTracker := petoverlay.New(petCfg)
	go petTracker.Start(context.Background())
	// A same-named mob's death mustn't clear the live pet's buff timers.
	timerEngine.SetPetNameProvider(func() string {
		if st := petTracker.GetState(); st.Mode == petoverlay.ModePet {
			return st.Name
		}
		return ""
	})

	triggerEngine := trigger.NewEngine(triggerStore, hub, timerEngine, activeChar)
	// {groupmember} patterns check names against the Zeal group roster,
	// fed from the pipe supervisor below.
	groupRoster := trigger.NewGroupRoster()
	triggerEngine.SetGroupRoster(groupRoster)
	// {target}/{t} tokens in action text resolve to the NPC overlay's
	// inferred combat target.
	triggerEngine.SetTargetProvider(func() string {
		return npcTracker.GetState().TargetName
	})
	// Discipline cooldowns scale with the caster's level server-side; class
	// and level come from the Zeal quarmy export stored on the character.
	triggerEngine.SetClassLevelProvider(func() (int, int, bool) {
		name := activeChar()
		if name == "" {
			return 0, 0, false
		}
		c, ok, err := charStore.GetByName(name)
		if err != nil || !ok || c.Class < 0 || c.Level <= 0 {
			return 0, 0, false
		}
		return c.Class, c.Level, true
	})
	// discord_webhook actions store only a Preferences.DiscordWebhooks id —
	// resolve it to the actual URL at fire time via the live config, so
	// editing/deleting a saved webhook in Settings takes effect immediately.
	// target_hp_below's special-ability filter ("Enrage soon"): the NPC
	// overlay has already resolved the current target's npc_types row. With
	// several candidate rows, an ability any of them has counts, so a warning
	// isn't missed on a mob we couldn't narrow down.
	triggerEngine.SetTargetAbilityProvider(func(name string) []int {
		st := npcTracker.GetState()
		if !st.HasTarget || !strings.EqualFold(st.TargetName, name) {
			return nil
		}
		codes := []int{}
		add := func(abs []db.SpecialAbility) {
			for _, a := range abs {
				if a.Value != 0 {
					codes = append(codes, a.Code)
				}
			}
		}
		add(st.SpecialAbilities)
		for _, v := range st.Variants {
			add(v.SpecialAbilities)
		}
		return codes
	})
	triggerEngine.SetWebhookResolver(func(id string) (string, bool) {
		for _, wh := range cfgMgr.Get().Preferences.DiscordWebhooks {
			if wh.ID == id {
				return wh.URL, true
			}
		}
		return "", false
	})
	triggerEngine.Reload()
	// Dispel callouts: the timer engine spots own buffs/debuffs ending
	// early and the buff_stripped / debuff_stripped triggers voice them.
	timerEngine.SetStripHandler(func(ev spelltimer.StripEvent) {
		triggerEngine.HandleStrip(string(ev.Kind), ev.Spell, ev.Target, ev.At)
	})

	// Wishlist watcher: alerts when an item on any character's wishlist
	// appears in the active character's log. Not a trigger — see
	// internal/wishlistwatch for why — but it broadcasts a synthetic
	// trigger:fired event so the existing overlay/TTS/sound pipeline renders
	// it, the same approach the PVP warning below uses.
	wishlistWatcher := wishlistwatch.NewWatcher(
		hub, cfgMgr, activeChar,
		func() ([]wishlistwatch.CharacterInfo, error) {
			chars, err := charStore.List()
			if err != nil {
				return nil, err
			}
			out := make([]wishlistwatch.CharacterInfo, len(chars))
			for i, c := range chars {
				out[i] = wishlistwatch.CharacterInfo{ID: c.ID, Name: c.Name}
			}
			return out, nil
		},
		func(characterID int) ([]wishlistwatch.WishlistEntry, error) {
			entries, err := charStore.ListWishlist(characterID)
			if err != nil {
				return nil, err
			}
			out := make([]wishlistwatch.WishlistEntry, len(entries))
			for i, e := range entries {
				out[i] = wishlistwatch.WishlistEntry{CharacterID: e.CharacterID, ItemID: e.ItemID}
			}
			return out, nil
		},
		func(itemID int) (wishlistwatch.ItemInfo, bool) {
			it, err := database.GetItem(itemID)
			if err != nil || it == nil {
				return wishlistwatch.ItemInfo{}, false
			}
			return wishlistwatch.ItemInfo{Name: it.Name}, true
		},
	)
	wishlistWatcher.Rebuild()

	// Wishlist auto-remover: clears an entry the moment its own character
	// loots the item (see internal/wishlistauto for why this needs its own,
	// stricter line match instead of reusing the watcher above). Entries
	// flagged KeepAfterLoot — recurring farm targets — are left alone.
	wishlistRemover := wishlistauto.NewRemover(
		activeChar,
		func() ([]wishlistauto.CharacterInfo, error) {
			chars, err := charStore.List()
			if err != nil {
				return nil, err
			}
			out := make([]wishlistauto.CharacterInfo, len(chars))
			for i, c := range chars {
				out[i] = wishlistauto.CharacterInfo{ID: c.ID, Name: c.Name}
			}
			return out, nil
		},
		func(characterID int) ([]wishlistauto.WishlistEntry, error) {
			entries, err := charStore.ListWishlist(characterID)
			if err != nil {
				return nil, err
			}
			out := make([]wishlistauto.WishlistEntry, 0, len(entries))
			for _, e := range entries {
				it, err := database.GetItem(e.ItemID)
				if err != nil || it == nil {
					continue
				}
				out = append(out, wishlistauto.WishlistEntry{
					EntryID:       e.ID,
					ItemID:        e.ItemID,
					ItemName:      it.Name,
					KeepAfterLoot: e.KeepAfterLoot,
				})
			}
			return out, nil
		},
		func(characterID, entryID int) error {
			return charStore.DeleteWishlistEntry(characterID, entryID)
		},
	)
	wishlistRemover.SetOnRemoved(func(rm wishlistauto.Removed) {
		slog.Info("wishlistauto: removed looted item from wishlist",
			"character", rm.CharacterName, "item", rm.Entry.ItemName)
		hub.Broadcast(ws.Event{
			Type: "wishlist:changed",
			Data: map[string]int{"character_id": rm.CharacterID},
		})
		wishlistWatcher.Rebuild()
	})

	// Faction Tracker: a per-character tally of "Your faction standing with X
	// got better/worse" lines for EVERY faction the character has killed
	// toward or /con'd — not just pinned ones, the same "record everything
	// encountered" approach as the Lockout and Player trackers — with a
	// best-effort point estimate for changes that correlate to a resolved
	// kill (quarm.db npc_faction_entries), persisted in user.db across
	// restarts and character switches. Plus a /con bucket reading per
	// faction (see logparser.FactionBucket), flagged suspect while the
	// player is illusioned. Pinning (the faction wishlist) is purely a
	// display favorite resolved by the API/frontend — it never gates what
	// the engine records. EQ never exposes a faction's absolute value, so
	// none of this is ever a claim about real standing — see
	// internal/factiontracker. Dev-gated.
	// Shared resolvers — used by both the live engine below and the
	// Faction Tracker's log-backfill handler (registered further down),
	// so the two never drift on how a kill/consider/quest-dialogue line
	// resolves to a faction.
	factionKillResolver := func(mobName string) ([]factiontracker.NPCFactionHit, bool) {
		id, ok := database.GetNPCIDByName(mobName)
		if !ok {
			return nil, false
		}
		nf, err := database.GetNPCFaction(id)
		if err != nil || nf == nil || len(nf.Hits) == 0 {
			return nil, false
		}
		hits := make([]factiontracker.NPCFactionHit, len(nf.Hits))
		for i, h := range nf.Hits {
			hits[i] = factiontracker.NPCFactionHit{FactionID: h.FactionID, FactionName: h.FactionName, Value: h.Value}
		}
		return hits, true
	}
	factionPrimaryResolver := func(npcName string) (int, string, bool) {
		id, ok := database.GetNPCIDByName(npcName)
		if !ok {
			return 0, "", false
		}
		nf, err := database.GetNPCFaction(id)
		if err != nil || nf == nil || nf.PrimaryFactionName == "" {
			return 0, "", false
		}
		return nf.PrimaryFactionID, nf.PrimaryFactionName, true
	}
	// Quest turn-in faction changes get an exact numeric delta (not a
	// kill-correlated estimate) by matching the NPC's spoken log line
	// against the quest script's own dialogue text — see
	// db.ResolveQuestFactionDialogue and quest_sources.json.
	factionDialogueResolver := func(npcName, text string) ([]factiontracker.NPCFactionHit, bool) {
		deltas, ok := db.ResolveQuestFactionDialogue(npcName, text)
		if !ok || len(deltas) == 0 {
			return nil, false
		}
		hits := make([]factiontracker.NPCFactionHit, 0, len(deltas))
		for _, d := range deltas {
			f, err := database.GetFactionByID(d.FactionID)
			if err != nil || f == nil {
				continue
			}
			hits = append(hits, factiontracker.NPCFactionHit{FactionID: f.ID, FactionName: f.Name, Value: d.Delta})
		}
		return hits, len(hits) > 0
	}

	factionEngine := factiontracker.NewEngine(hub, factionKillResolver)
	factionEngine.SetPrimaryFactionResolver(factionPrimaryResolver)
	factionEngine.SetFactionIDResolver(database.GetFactionIDByName)
	factionEngine.SetQuestDialogueResolver(factionDialogueResolver)
	// A /con reading is unreliable while the player is illusioned — check
	// the player's own running buff timers for SPA 58 (Illusion), the same
	// check buffmod already uses for the Permanent Illusion AA override.
	// Timers on anyone else (an illusion cast on a groupmate) or expired
	// ones lingering as reminders don't count. Only the faction tracker uses
	// this, as a fallback for when the pipe's buff slots aren't available.
	timerIllusioned := func() bool {
		self := activeChar()
		for _, t := range timerEngine.GetState().Timers {
			if t.Category != spelltimer.CategoryBuff || t.SpellID == 0 || t.Expired {
				continue
			}
			if t.TargetName != "You" && (self == "" || !strings.EqualFold(t.TargetName, self)) {
				continue
			}
			sp, err := database.GetSpell(t.SpellID)
			if err != nil || sp == nil {
				continue
			}
			if buffmod.HasIllusionEffect(sp.EffectIDs[:]) {
				return true
			}
		}
		return false
	}
	factionEngine.SetIllusionProvider(timerIllusioned)
	// The player's con-affecting state: invisibility, hide, illusion, faction
	// buffs, feign death, engagement — everything the server folds into a
	// /con answer (see internal/selfstate). Buffs come from the pipe's buff
	// slots; the log covers the rest. A change drops the NPC overlay's /con
	// reading, since it no longer says what the NPC would do now. The overlay
	// tag only trusts those live buff slots, never the spell timers, which
	// can outlive the buff they track.
	selfState := selfstate.New(func(name string) ([]int, bool) {
		sp, err := database.GetSpellByExactName(name)
		if err != nil || sp == nil {
			return nil, false
		}
		return sp.EffectIDs[:], true
	})
	selfState.OnChange(npcTracker.InvalidateConsider)
	npcTracker.SetConsiderStateProvider(func() string {
		return selfState.State().Reason()
	})
	const npcClassMerchant = 41 // npc_types.class
	// pipePetID is the player's pet spawn id from Zeal (0 = none / unknown).
	var pipePetID atomic.Int64
	// Faction tracker: only clean /con readings count. A reading taken while
	// the player's state overrides the answer, or of an NPC fighting them, is
	// suspect; a merchant reading dubious may be the server's merchant clamp.
	factionEngine.SetConsiderSuspectProvider(func(c factiontracker.ConsiderContext) bool {
		if selfState.State().Reason() != "" || selfState.EngagedWith(c.NPCName, c.SpawnID) {
			return true
		}
		if c.Bucket == logparser.BucketDubious {
			if id, ok := database.GetNPCIDByName(c.NPCName); ok {
				if n, err := database.GetNPC(id); err == nil && n != nil && n.Class == npcClassMerchant {
					return true
				}
			}
		}
		return false
	})
	// Pets con amiable to their owner and indifferent to everyone else, so
	// their readings say nothing about faction: the player's own pet by spawn
	// id, or a target Zeal reports a pet owner for.
	factionEngine.SetConsiderPetProvider(func(c factiontracker.ConsiderContext) bool {
		if c.SpawnID > 0 && int64(c.SpawnID) == pipePetID.Load() {
			return true
		}
		st := npcTracker.GetState()
		if st.PetOwner == "" || !strings.EqualFold(st.TargetName, c.NPCName) {
			return false
		}
		return c.SpawnID == 0 || (st.TargetID != nil && *st.TargetID == c.SpawnID)
	})
	// Standing estimate: each faction's caps plus the character's race/class/
	// deity modifier (see factiontracker.ComputeInfo). Race/class come from
	// the character row (class stored 0-based), deity from the Zeal export.
	factionInfoResolver := func(characterID, factionID int) (factiontracker.FactionInfo, bool) {
		fd, err := database.GetFactionStandingData(factionID)
		if err != nil || fd == nil {
			return factiontracker.FactionInfo{}, false
		}
		race, class, deity := 0, 0, 0
		if c, ok, err := charStore.Get(characterID); err == nil && ok {
			if c.Race > 0 {
				race = c.Race
			}
			if c.Class >= 0 {
				class = c.Class + 1
			}
			deity, _ = charStore.GetDeity(characterID)
		}
		return factiontracker.ComputeInfo(fd.Base, fd.MinCap, fd.MaxCap, fd.Mods, race, class, deity), true
	}
	factionEngine.SetFactionInfoResolver(factionInfoResolver)
	factionEngine.SetPersistFunc(func(characterID int, tally factiontracker.Tally) {
		row := api.FactionRowFromTally(characterID, tally)
		if err := charStore.UpsertFactionTally(row); err != nil {
			slog.Warn("persist faction tally", "err", err)
		}
	})
	factionEngine.SetClearPersistedFunc(func(characterID int) {
		if err := charStore.ClearFactionTallies(characterID); err != nil {
			slog.Warn("clear faction tallies", "err", err)
		}
	})
	reloadFactionTracking := func() {
		charName := activeChar()
		if charName == "" {
			factionEngine.SetCharacter(0, nil)
			return
		}
		c, ok, err := charStore.GetByName(charName)
		if err != nil || !ok {
			factionEngine.SetCharacter(0, nil)
			return
		}
		tallyRows, err := charStore.ListFactionTallies(c.ID)
		if err != nil {
			slog.Warn("load faction tallies", "err", err)
			return
		}
		tallies := make([]factiontracker.Tally, len(tallyRows))
		for i, row := range tallyRows {
			tallies[i] = api.FactionTallyFromRow(row)
		}
		factionEngine.SetCharacter(c.ID, tallies)
	}
	reloadFactionTracking()

	if keyringStore != nil {
		keyringConsumer = keyring.NewConsumer(keyringStore, keyringMaster, activeChar)
		keyringConsumer.SetOnSnapshot(func(character string) {
			hub.Broadcast(ws.Event{
				Type: "keyring.snapshot",
				Data: map[string]any{"character": character},
			})
		})
	}

	if lockoutStore != nil {
		lockoutConsumer = lockout.NewConsumer(lockoutStore, activeChar)
		lockoutConsumer.SetOnSnapshot(func(character string) {
			hub.Broadcast(ws.Event{
				Type: "lockouts.snapshot",
				Data: map[string]any{"character": character},
			})
		})
	}

	// Spell-name lookup the blocked-buff parser uses to trust bare "#blockbuff"
	// list rows ("Spirit of Wolf (278)") — only a line whose printed name
	// matches the spell table counts.
	blockbuffNames := func(id int) string {
		if s, err := database.GetSpell(id); err == nil && s != nil {
			return s.Name
		}
		return ""
	}
	if blockbuffStore != nil {
		blockbuffConsumer = blockbuff.NewConsumer(blockbuffStore, blockbuffNames, activeChar)
		blockbuffConsumer.SetOnChange(func(character string) {
			hub.Broadcast(ws.Event{
				Type: "blockbuffs:updated",
				Data: map[string]any{"character": character},
			})
		})
	}

	if popflagStore != nil {
		popflagConsumer = popflag.NewConsumer(popflagStore, activeChar)
		popflagConsumer.SetOnSnapshot(func(character string) {
			hub.Broadcast(ws.Event{
				Type: "popflag.snapshot",
				Data: map[string]any{"character": character},
			})
		})
		popflagConsumer.SetOnHailReminder(popflag.NewReminder(hub, cfgMgr).Fire)
		// Zeal's PoPFlags export (/outputfile popflags, or on camp), for
		// every character, including ones camped while the app was closed.
		// The only source when Zeal's "hide popflags" keeps the replies out
		// of the log. Newer evidence wins: see Store.ApplyPopFlagsFile.
		zealWatcher.SetPopFlagsFileCallback(func(path string) error {
			f, err := popflag.ReadPopFlagsFile(path, time.Now())
			var pathErr *fs.PathError
			if errors.Is(err, popflag.ErrPopFlagsFileSettling) || errors.As(err, &pathErr) {
				return err // try again on the next poll
			}
			if err != nil {
				// Not an export this version understands (e.g. one from an
				// early Zeal test build). Skip it until the file changes
				// rather than re-reading it every poll.
				slog.Info("popflag: Zeal export not recognised", "path", path, "err", err)
				return nil
			}
			applied, err := popflagStore.ApplyPopFlagsFile(f)
			if err != nil {
				return err
			}
			if applied {
				slog.Info("popflag: Zeal export applied", "character", f.Character, "sections", len(f.Reports))
				hub.Broadcast(ws.Event{
					Type: "popflag.snapshot",
					Data: map[string]any{"character": f.Character},
				})
			}
			return nil
		})
	}

	if chatStore != nil {
		chatConsumer = chat.NewConsumer(chatStore, activeChar)
		chatConsumer.SetOnInsert(func(m chat.Message) {
			hub.Broadcast(ws.Event{Type: "chat:new", Data: m})
			// Direct tells double as player-tracker interactions, so people
			// the user actually talks to show up in the tracker even if they
			// never appear in a /who.
			if playersConsumer != nil && m.Channel == chat.ChannelTell {
				playersConsumer.RecordTell(m.Peer, time.Unix(m.TS, 0))
			}
		})
	}

	// PVP warning: when a PVP-flagged player shows up in a live /who, fire a
	// synthetic trigger:fired event so the existing trigger overlay + audio
	// engine handle the visual and TTS warning — no trigger pack or regex
	// upkeep, the consumer matches flagged names exactly.
	if playersConsumer != nil {
		playersConsumer.SetOnPVPSighting(func(name, zone, source string) {
			// Checked at fire time (not wiring time) so the Players page
			// toggle takes effect without a restart.
			if cfgMgr.Get().Preferences.PVPWarningDisabled {
				return
			}
			where := "in /who"
			if source == "group" {
				where = "joined your group"
			}
			text := fmt.Sprintf("PVP: %s %s", name, where)
			if zone != "" && source == "who" {
				text += " — " + zone
			}
			hub.Broadcast(ws.Event{Type: trigger.WSEventTriggerFired, Data: trigger.TriggerFired{
				TriggerID:   "system:pvp-warning",
				TriggerName: "PVP Warning",
				MatchedLine: text,
				Actions: []trigger.Action{
					{Type: trigger.ActionOverlayText, Text: "⚔ " + text, DurationSecs: 8, Color: "#ef4444"},
					{Type: trigger.ActionTextToSpeech, Text: fmt.Sprintf("P V P warning: %s", name)},
				},
				FiredAt: time.Now(),
			}})
			slog.Info("pvp warning fired", "name", name, "zone", zone, "source", source)
		})
	}

	if lootStore != nil {
		lootConsumer = loot.NewConsumer(lootStore, activeChar)
		lootConsumer.SetOnInsert(func(e loot.Entry) {
			hub.Broadcast(ws.Event{Type: "loot:new", Data: e})
		})
	}

	if killStore != nil {
		killLogger = killtracker.NewLogger(killStore, killClassify, activeChar)
		killLogger.SetZoneLookup(logZoneOf)
		killLogger.SetOnInsert(func(e killtracker.Entry) {
			hub.Broadcast(ws.Event{Type: "kills:new", Data: e})
		})
	}

	if skillsStore != nil {
		skillsConsumer = skills.NewConsumer(skillsStore, activeChar)
		skillsConsumer.SetOnUpdate(func(u skills.Update) {
			hub.Broadcast(ws.Event{Type: "skills:update", Data: u})
		})
	}

	if progressStore != nil {
		progressConsumer = progress.NewConsumer(progressStore, activeChar)
		progressConsumer.SetOnUpdate(func(ev progress.Event) {
			hub.Broadcast(ws.Event{Type: "progress:event", Data: ev})
		})
	}

	if mystatsStore != nil {
		mystatsConsumer = mystats.NewConsumer(mystatsStore, activeChar)
		mystatsConsumer.SetOnUpdate(func(u mystats.Update) {
			hub.Broadcast(ws.Event{Type: "character:stat_snapshot", Data: u})
		})
	}

	// Backfill registry: powers Settings → Log Backfill. Each tracker that can
	// be retroactively populated from a character's log registers a dedup-safe,
	// timestamp-aware handler here. Upcoming trackers (loot, tradeskills) plug
	// in the same way.
	backfillRegistry := backfill.NewRegistry()
	if chatStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:        "chat",
			Label:      "Chat History",
			NewHandler: func(character string) backfill.Handler { return chat.NewBackfillHandler(chatStore, character) },
		})
	}
	if playerStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:        "players",
			Label:      "Player Tracker",
			NewHandler: func(string) backfill.Handler { return players.NewBackfillConsumer(playerStore) },
		})
	}
	if lootStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:        "loot",
			Label:      "Loot Tracker",
			NewHandler: func(character string) backfill.Handler { return loot.NewBackfillHandler(lootStore, character) },
		})
	}
	if killStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:   "kills",
			Label: "Kill Log",
			NewHandler: func(character string) backfill.Handler {
				return killtracker.NewBackfillHandler(killStore, killClassify, character)
			},
		})
	}
	if skillsStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:        "skills",
			Label:      "Skill Tracker",
			NewHandler: func(character string) backfill.Handler { return skills.NewBackfillHandler(skillsStore, character) },
		})
	}
	if progressStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:        "progress",
			Label:      "Progression Recap",
			NewHandler: func(character string) backfill.Handler { return progress.NewBackfillHandler(progressStore, character) },
		})
	}
	if blockbuffStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:   "blockbuffs",
			Label: "Blocked Buffs",
			NewHandler: func(character string) backfill.Handler {
				return blockbuff.NewBackfillHandler(blockbuffStore, blockbuffNames, character)
			},
		})
	}
	if lockoutStore != nil {
		backfillRegistry.Register(backfill.Section{
			Key:        "lockouts",
			Label:      "Lockout Tracker",
			NewHandler: func(character string) backfill.Handler { return lockout.NewBackfillHandler(lockoutStore, character) },
		})
	}
	if charStore != nil {
		// Unlike the other trackers above (keyed by log-owning character
		// name), the Faction Tracker's storage is keyed by charStore's
		// internal character id — resolve it once per backfill run. If the
		// character has never been seen by charStore (no character row
		// yet), skip faction backfill for them entirely rather than erroring.
		// Replays the log through a scratch faction engine to recover each
		// faction's latest /con and its standing estimate (cap line or /con
		// anchor, walked through the changes after it). Better/worse/
		// estimated-net counts stay live-only.
		backfillRegistry.Register(backfill.Section{
			Key:   "factions",
			Label: "Faction Tracker",
			NewHandler: func(charName string) backfill.Handler {
				c, ok, err := charStore.GetByName(charName)
				if err != nil || !ok {
					return noopBackfillHandler{}
				}
				characterID := c.ID
				return factiontracker.NewBackfillHandler(factiontracker.BackfillConfig{
					CharacterID:     characterID,
					ResolveKill:     factionKillResolver,
					ResolvePrimary:  factionPrimaryResolver,
					ResolveID:       database.GetFactionIDByName,
					ResolveDialogue: factionDialogueResolver,
					ResolveInfo:     factionInfoResolver,
					MergeConsider: func(factionID int, factionName, bucket string, consideredAt time.Time) (bool, error) {
						return charStore.MergeBackfillConsiderReading(characterID, factionID, factionName, bucket, consideredAt.Unix())
					},
					MergeRange: func(t factiontracker.Tally) (bool, error) {
						var at int64
						if t.RangeAt != nil {
							at = t.RangeAt.Unix()
						}
						return charStore.MergeBackfillRange(characterID, t.FactionID, t.FactionName,
							t.RangeLo, t.RangeHi, t.RangeSource, at, t.MaxStep)
					},
					// The live engine holds its tallies in memory and writes
					// whole rows back, so reload it or it would overwrite
					// what backfill just stored (and the page wouldn't show it).
					OnDone: func() {
						if strings.EqualFold(activeChar(), charName) {
							reloadFactionTracking()
						}
					},
				})
			},
		})
	}

	// Chat history retention: purge messages older than the configured window
	// (default 30 days; 0 = keep forever) on startup and once a day, keeping the
	// single table lean so queries stay fast.
	if chatStore != nil {
		go func() {
			purge := func() {
				days := cfgMgr.Get().ChatRetentionDays
				if days <= 0 {
					return // keep forever
				}
				cutoff := time.Now().AddDate(0, 0, -days)
				if n, err := chatStore.Purge(cutoff); err != nil {
					slog.Warn("chat retention purge failed", "err", err)
				} else if n > 0 {
					slog.Info("chat retention purge", "deleted", n, "older_than_days", days)
				}
			}
			purge()
			ticker := time.NewTicker(24 * time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				purge()
			}
		}()
	}

	// Log auto-trim: when enabled, archive & trim any character log that has
	// passed the large-log threshold, but only while EverQuest is closed.
	// Checked every 15 minutes so a log is handled soon after the user camps
	// out; the first check waits a couple of minutes to stay off the startup
	// path. Settings are re-read each tick.
	go func() {
		check := func() {
			cfg := cfgMgr.Get()
			if !cfg.LogTrim.Auto {
				return
			}
			policy := logparser.AutoTrimPolicy{
				Opts:         logparser.TrimOptionsFor(cfg.LogTrim),
				TriggerBytes: cfg.LogTrim.WarnBytes(),
			}
			results, err := logparser.RunAutoTrim(cfg.EQPath, policy, time.Now())
			for _, r := range results {
				if r.Error == "" {
					slog.Info("log auto-trim", "file", r.File, "archive", r.ArchivePath,
						"bytes_before", r.BytesBefore, "bytes_after", r.BytesAfter)
				}
			}
			if err != nil {
				slog.Warn("log auto-trim failed", "err", err)
			}
		}
		time.Sleep(2 * time.Minute)
		check()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			check()
		}
	}()

	// Local-TTS cache retention: reclaim generated WAVs (from every local-TTS
	// provider — Piper, Kokoro — sharing the one tts-cache dir) that have gone
	// unused for a while (touched on every cache hit, so anything still in
	// active use never ages out — see internal/tts/cache.go). Same
	// run-once-then-daily shape as the chat purge above; independent of
	// whether any provider is currently enabled, since disabling one shouldn't
	// strand its old cache files forever.
	go func() {
		sweep := func() {
			if n, err := tts.SweepOldCache(filepath.Dir(cfgMgr.Path())); err != nil {
				slog.Warn("local tts cache sweep failed", "err", err)
			} else if n > 0 {
				slog.Info("local tts cache sweep", "deleted", n)
			}
		}
		sweep()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			sweep()
		}
	}()

	// Zeal IPC supervisor: discovers the eqgame.exe Zeal pipe and forwards
	// live state into every downstream consumer that benefits from real-time,
	// authoritative game data instead of log inference.
	//   Stage A: target name -> npcTracker
	//   Stage B: target HP%, pet owner -> npcTracker
	//   Stage C: target + player pet name -> combatTracker
	//   Stage D: casting name + buff slots -> timerEngine (observability)
	//   Stage E: target + buff transitions + /pipe -> triggerEngine
	// Live player position for the map renderer. Rate-limited inside the tracker;
	// see internal/playerpos for why a heartbeat is load-bearing.
	posTracker := playerpos.New(func(s playerpos.State) {
		hub.Broadcast(ws.Event{Type: "player:position", Data: s})
	})
	posTracker.SetGroupBroadcast(func(gs playerpos.GroupState) {
		hub.Broadcast(ws.Event{Type: "player:group_positions", Data: gs})
	})
	posTracker.SetRaidBroadcast(func(rs playerpos.RaidState) {
		hub.Broadcast(ws.Event{Type: "player:raid_positions", Data: rs})
	})
	posTracker.SetTargetBroadcast(func(ts playerpos.TargetState) {
		hub.Broadcast(ws.Event{Type: "player:target", Data: ts})
	})

	// Serialized state for the pipe callback (readLoop calls onEvent from one
	// goroutine, so plain vars are safe here). pipeZoneShort is the local
	// player's current short zone name, stamped by MsgPlayer and read by
	// MsgRaid to zone-stamp raid-roster sightings. lastRaidSeen dedupes those
	// upserts to "on change" — key name -> "level:class".
	var pipeZoneShort string
	var pipeZoneID int
	lastRaidSeen := map[string]string{}

	// Fingerprint of the last raid.roster broadcast — see the MsgRaid case.
	// atomic: written by the pipe reader goroutine AND the disband watcher
	// below. "" means "nothing broadcast yet" (or the roster aged out).
	var lastRaidRosterFP atomic.Value // string
	lastRaidRosterFP.Store("")
	raidFPLoad := func() string {
		if v, ok := lastRaidRosterFP.Load().(string); ok {
			return v
		}
		return ""
	}

	// raidFingerprint summarizes a raid roster + zone into a change-detection
	// key. Member order follows the wire (Zeal's raid list order), which is
	// stable tick-to-tick; only genuine roster/zone changes produce a new key.
	raidFingerprint := func(zoneID int, members []raidcomp.Member) string {
		var sb strings.Builder
		fmt.Fprintf(&sb, "z%d;", zoneID)
		for _, m := range members {
			fmt.Fprintf(&sb, "%s/%d/%d/%s/%s;", m.Name, m.Level, m.Class, m.Group, m.Rank)
		}
		return sb.String()
	}

	// Live pipe zone, published atomically so API handlers can read the
	// CURRENT zone at request time. The raid roster snapshot stamps the zone
	// when a MsgRaid arrives, but Zeal only re-emits the roster on raid
	// membership changes (periodic re-sends aside) — zoning while raiding
	// would otherwise leave the snapshot on a stale (or zero, if the raid
	// arrived before the first player tick) zone and encounter detection
	// would lag by up to one roster re-send.
	type liveZone struct {
		id    int
		short string
	}
	var curPipeZone atomic.Value // liveZone
	// The live NPC target, for coloring /con lines in chat windows.
	type conTarget struct {
		name  string
		level int
		at    time.Time
	}
	var pipeConTarget atomic.Value // conTarget
	liveZoneFn := func() (int, string) {
		if z, ok := curPipeZone.Load().(liveZone); ok {
			return z.id, z.short
		}
		return 0, ""
	}

	// Live raid roster keeper: latest MsgRaid snapshot, consumed by the raid
	// composition checker. Separate from the players-store upserts below, which
	// feed the Players tab.
	rosterKeeper := raidcomp.NewRoster()

	// Item Info overlay: the item the player last opened an item window for.
	itemDisplayTracker := itemdisplay.NewTracker(hub, cfgMgr)

	// Kill counters: user-defined counts (with the built-in Bertoxxulous
	// preset) driven by kills and raw lines; live state persists in user.db.
	// Built ahead of the pipe supervisor, which feeds it Zeal death events.
	// Raid replay: samples Zeal raid frames into user.db while in a raid.
	// Non-fatal — failing here only disables recording.
	var raidRecorder *raidtrack.Recorder
	raidTrackStore, err := raidtrack.OpenStore(filepath.Join(home, "user.db"))
	if err != nil {
		slog.Warn("open raid replay store (disabled)", "err", err)
		raidTrackStore = nil
	} else {
		defer raidTrackStore.Close()
		raidRecorder = raidtrack.NewRecorder(raidTrackStore, func() config.RaidReplaySettings {
			return cfgMgr.Get().RaidReplay
		})
		raidRecorder.SetLogCharacter(activeChar)
		go raidRecorder.Start(context.Background())
		go func() {
			prune := func() {
				days := cfgMgr.Get().RaidReplay.RetentionDays
				if days <= 0 {
					return // keep forever
				}
				if n, err := raidTrackStore.PruneOlderThan(time.Now().AddDate(0, 0, -days)); err != nil {
					slog.Warn("raid replay retention prune failed", "err", err)
				} else if n > 0 {
					slog.Info("raid replay retention prune", "sessions", n, "older_than_days", days)
				}
			}
			// Off the startup path: the first sweep waits a minute.
			time.Sleep(time.Minute)
			prune()
			ticker := time.NewTicker(24 * time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				prune()
			}
		}()
	}

	killCounters := killtracker.NewEngine(killStore, hub)
	killCounters.SetAutoSettings(killCounterAutoSettings(cfgMgr.Get()))
	// Built-in event counters are armed automatically: one row per preset
	// counter, created on first run and adopted from older installs.
	_ = killCounters.ReconcilePresets()
	go killCounters.Run(context.Background())
	// Custom overlays: user-built widget windows driven by regex rules over
	// log lines. Non-fatal — failing to open the store keeps them in memory.
	var customOverlayStore *customoverlay.Store
	if st, err := customoverlay.OpenStore(filepath.Join(home, "user.db")); err != nil {
		slog.Warn("open custom overlays store (in-memory only)", "err", err)
	} else {
		customOverlayStore = st
		defer customOverlayStore.Close()
	}
	customOverlays := customoverlay.NewEngine(customOverlayStore, hub, activeChar)
	// Chat windows: filtered chat/log overlay windows. Definitions live in
	// user.db; contents are refilled from chat history.
	var chatWindowStore *chatwindow.Store
	if st, err := chatwindow.OpenStore(filepath.Join(home, "user.db")); err != nil {
		slog.Warn("open chat windows store (in-memory only)", "err", err)
	} else {
		chatWindowStore = st
		defer chatWindowStore.Close()
	}
	var chatHistory chatwindow.History
	if chatStore != nil {
		chatHistory = chatStore
	}
	chatWindows := chatwindow.NewEngine(chatWindowStore, hub, chatHistory, activeChar)
	// Tells your pet's combat and chatter from everyone else's pets.
	chatWindows.SetPetName(petTracker.PetName)
	// /con lines are colored by level, like the game: the NPC's level comes
	// from Zeal when it's the live target, else from quarm.db when every
	// spawn of that name is one level.
	chatWindows.SetConLevels(func(npc string) (int, int, bool) {
		name := activeChar()
		if name == "" {
			return 0, 0, false
		}
		c, ok, err := charStore.GetByName(name)
		if err != nil || !ok || c.Level <= 0 {
			return 0, 0, false
		}
		if t, ok := pipeConTarget.Load().(conTarget); ok && t.level > 0 &&
			time.Since(t.at) < 10*time.Second && strings.EqualFold(t.name, npc) {
			return c.Level, t.level, true
		}
		lvl, ok := database.NPCFixedLevel(npc)
		return c.Level, lvl, ok
	})
	chatWindows.SetNameSource(func(name string) bool {
		if snap, ok := rosterKeeper.Get(); ok {
			for _, m := range snap.Members {
				if strings.EqualFold(m.Name, name) {
					return true
				}
			}
		}
		if playerStore == nil {
			return false
		}
		p, err := playerStore.Get(name)
		return err == nil && p != nil
	})
	// Item links need the database for names, and reveal Item Info.
	chatWindows.SetItemNames(chatlink.CachedNames(func(id int) (string, bool) {
		it, err := database.GetItem(id)
		if err != nil || it == nil {
			return "", false
		}
		return it.Name, true
	}, 512))
	chatWindows.OnLink(itemDisplayTracker.MarkChatLinksSeen)
	go chatWindows.Start(context.Background())
	zoneCopyKills.Store(killCounters)
	if c := zoneCopyReader.Current(); c.Token != "" {
		killCounters.SetZoneCopy(zoneCopyLong(c.Zone), c.Token)
	}

	pipeSupervisor := zealpipe.NewSupervisor(func(env zealpipe.Envelope) {
		// Any frame proves the pipe is live, which is how the roster tells a
		// solo character (no group frames) from one without Zeal.
		groupRoster.ObservePipe(env.Character)
		// Proposed Zeal consider and item display messages. Their type
		// numbers aren't fixed (consider 7 alone or 9 on the combined build,
		// item display 7 or 8), so they're matched by payload shape ahead of
		// the type switch — a death payload never matches either, so MsgDeath
		// still reaches its case below.
		if p, ok := zealpipe.DecodeProposed(env); ok {
			switch {
			case p.Consider != nil:
				// The server's /con answer for one NPC: the overlay's live
				// KOS border, and a faction tracker reading.
				zealCaps.Saw(zeal.CapPipeConsider)
				c := p.Consider
				npcTracker.SetPipeConsider(c.SpawnID, c.Name, c.Faction)
				factionEngine.HandlePipeConsider(c.SpawnID, c.Name, c.Faction, time.Now())
			case p.Item != nil:
				itemDisplayTracker.Handle(p.Item.ItemID, p.Item.Name, env.Character)
			case p.Spell != nil:
				// One spell action packet, with the caster's and target's
				// spawn ids: ties log spell lands to spawns (spell_actions.go).
				a := p.Spell
				zealCaps.Saw(zeal.CapPipeSpells)
				timerEngine.HandlePipeSpellAction(a.SpellID, a.SourceID, a.TargetID, a.TargetName, a.Success)
			}
			return
		}
		switch env.Type {
		case zealpipe.MsgLog:
			// Raw chat, with item links' ids still in it: chat windows
			// pair it with the log line to make the links clickable.
			var m struct {
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(env.Data), &m) == nil && m.Text != "" {
				chatWindows.AddPipeChat(env.Character, m.Text)
			}
		case zealpipe.MsgCmd:
			// In-game /pipe <text> command — feed to the trigger engine.
			cmd, err := zealpipe.DecodePipeCmd(env.Data)
			if err != nil {
				slog.Debug("zealpipe: decode cmd failed", "err", err)
				return
			}
			if cmd.Text == "" {
				return
			}
			triggerEngine.HandlePipeCommand(cmd.Text, env.Character, time.Now())
			respawnEngine.HandlePipeCommand(cmd.Text)
			return
		case zealpipe.MsgPlayer:
			// Per-tick player snapshot. Feed zone + position into the NPC
			// tracker so it can disambiguate same-name NPC targets by
			// proximity to known spawn points. Doesn't trigger any
			// broadcast on its own — used at next target acquire.
			p, err := zealpipe.DecodePlayer(env.Data)
			if err != nil {
				slog.Debug("zealpipe: decode player failed", "err", err)
				return
			}
			if p.TargetSpawnLoc != nil {
				zealCaps.Saw(zeal.CapTargetSpawnLoc)
			}
			// GameX/GameY, not the raw fields: Zeal's location is (y, x, z).
			// This one feeds spawn-point proximity, which compares against
			// spawn2.x/y, so a transposed reading silently picked the wrong
			// same-name NPC variant rather than failing visibly.
			npcTracker.SetPipePlayerSnapshot(
				p.Zone, p.Location.GameX(), p.Location.GameY(), p.Location.Z)
			respawnEngine.SetPipeZone(p.Zone)
			respawnEngine.SetPipePlayerPos(p.Location.GameX(), p.Location.GameY())
			// Maps need the short name, and heading, which the trackers above
			// discard. An unresolved zone yields "" and the tracker declines to
			// broadcast rather than place the arrow on whatever map is open.
			zoneShort, zoneLong := "", ""
			if p.Zone > 0 {
				if z, err := database.GetZoneByZoneIDNumber(p.Zone); err == nil && z != nil {
					zoneShort, zoneLong = z.ShortName, z.LongName
				}
			}
			petTracker.SetZone(zoneShort, zoneLong)
			pipeZoneShort = zoneShort
			pipeZoneID = p.Zone
			curPipeZone.Store(liveZone{id: p.Zone, short: zoneShort})
			// The pet goes with the player's frame: only with both its id
			// and position, so a pet whose position stopped coming is
			// dropped from the map rather than frozen on it.
			var petPos *playerpos.PetInput
			if p.PetID != nil && p.PetLoc != nil {
				petPos = &playerpos.PetInput{
					ID: *p.PetID, GameX: p.PetLoc.GameX(), GameY: p.PetLoc.GameY(), GameZ: p.PetLoc.Z,
				}
				if p.PetHeading != nil {
					petPos.Heading = *p.PetHeading
				}
			}
			posTracker.UpdateWithPet(
				zoneShort, p.Location.GameX(), p.Location.GameY(), p.Location.Z, p.Heading, petPos)
			// Zeal v1.4.6+ pet spawn id: a stable, collision-proof identity for
			// the player's pet. nil = older Zeal or no pet — consumers fall
			// back to the pet-name label. pet_id going absent after being set
			// is the authoritative "pet died / charm broke" signal EQ never
			// writes to the log.
			timerEngine.SetPipePetID(p.PetID)
			combatTracker.SetPipePetID(p.PetID)
			if p.PetID != nil {
				pipePetID.Store(int64(*p.PetID))
			} else {
				pipePetID.Store(0)
			}
			selfState.SetPipeAutoAttack(p.AutoAttack, p.TargetID)
			// target_id: keys the NPC overlay's resolved variant to a stable
			// spawn id so re-targeting the same same-named mob is sticky
			// instead of re-rolling the position/strength disambiguation.
			// Target descriptors (Zeal PR #239; nil on releases without it)
			// narrow same-name rows by live level/class/race/position and
			// feed the overlay's live level/class and distance readout.
			dist, distOK := p.DistanceToTarget()
			npcTracker.SetPipeTargetSnapshot(p.TargetID, p.TargetDescriptors(), dist, distOK)
			// The live target's position places its kill on a spawn point
			// for the map's respawn dots.
			if td := p.TargetDescriptors(); td != nil && td.LocKnown && td.Type == zealpipe.TargetTypeNPC {
				respawnEngine.SetPipeTargetLoc(zealpipe.CleanTargetName(td.Name), td.GameX, td.GameY)
			}
			// The live map marks the target where Zeal places it.
			if td := p.TargetDescriptors(); td != nil {
				posTracker.UpdateTarget(pipeZoneShort, zealpipe.CleanTargetName(td.Name), td.Type,
					td.GameX, td.GameY, td.Z, td.LocKnown)
			} else {
				posTracker.UpdateTarget(pipeZoneShort, "", 0, 0, 0, 0, false)
			}
			// Raid replay draws a line from the observer to their target.
			if td := p.TargetDescriptors(); raidRecorder != nil && td != nil && td.LocKnown {
				raidRecorder.SetTargetLoc(zealpipe.CleanTargetName(td.Name), td.GameX, td.GameY, td.Z)
			}
			// After the NPC tracker so a pet the player just targeted (or
			// charmed) has its resolution cached under target_id == pet_id.
			petTracker.SetPipePetID(p.PetID)
			petTracker.SetPipeTargetSnapshot(p.TargetID, p.TargetDescriptors())
			if td := p.TargetDescriptors(); td != nil && td.Type == zealpipe.TargetTypeNPC {
				pipeConTarget.Store(conTarget{
					name: zealpipe.CleanTargetName(td.Name), level: td.Level, at: time.Now()})
			} else {
				pipeConTarget.Store(conTarget{})
			}
			// Also feed the spell-timer engine: it snapshots this alongside
			// the active character's own spell casts so a trigger-driven
			// detrimental (e.g. the Slows pack) landing on a mob can be keyed
			// by spawn id instead of colliding with another same-named mob —
			// see spelltimer.Engine.keyTargetTokenLocked.
			timerEngine.SetPipeTargetID(p.TargetID)
			timerEngine.SetSelfSpawnID(p.SpawnID)
			return
		case zealpipe.MsgDeath:
			// A death anywhere in the zone, by spawn id. The log's "has been
			// slain" lines miss most raid kills, which left spawn-id-tagged
			// detrimental timers (only cleared by exact id) running on dead
			// mobs. Proposed Zeal PR — never arrives on released builds.
			d, err := zealpipe.DecodeDeath(env.Data)
			if err != nil {
				slog.Debug("zealpipe: decode death failed", "err", err)
				return
			}
			timerEngine.HandlePipeDeath(d.SpawnID, d.Name)
			// Kill counters switch to pipe deaths on the first one, so raid
			// kills the log never printed still count.
			killCounters.HandlePipeDeath(time.Now(), d.Name)
			return
		case zealpipe.MsgGroup:
			// Groupmates' live map positions. Only members Zeal resolved in the
			// player's own zone carry loc — that's exactly the set we can place
			// on the open map, so absence of loc is the "different zone" gate.
			members, err := zealpipe.DecodeGroup(env.Data)
			if err != nil {
				slog.Debug("zealpipe: decode group failed", "err", err)
				return
			}
			pts := make([]playerpos.GroupMemberInput, 0, len(members))
			looks := make(map[string]*zealpipe.Appearance, len(members))
			names := make([]string, 0, len(members))
			for _, m := range members {
				names = append(names, m.Name)
				if m.Name != "" && m.Appearance != nil {
					looks[m.Name] = m.Appearance
					zealCaps.Saw(zeal.CapRosterAppearance)
				}
				if m.HPCur != nil {
					zealCaps.Saw(zeal.CapPipeVerbose)
				}
				if m.Name == "" || m.Loc == nil || m.Name == env.Character {
					continue
				}
				h := 0.0
				if m.Heading != nil {
					h = *m.Heading
				}
				pts = append(pts, playerpos.GroupMemberInput{
					Name:    m.Name,
					GameX:   m.Loc.GameX(),
					GameY:   m.Loc.GameY(),
					GameZ:   m.Loc.Z,
					Heading: h,
				})
			}
			groupRoster.ObserveGroup(env.Character, names)
			posTracker.UpdateGroup(pipeZoneShort, pts)
			recordLooks(playerStore, looks)
			return
		case zealpipe.MsgRaid:
			// Raid roster: names / levels / classes / group numbers for every
			// raid member (up to 72), regardless of zone. Feed them into the
			// player-sightings store so the Players tab populates from a raid
			// without anyone /who-ing, and combat's class resolver (which reads
			// that store) can attribute raid-threat hate by class. Deduped to
			// "on change" so a static roster doesn't churn sightings_count.
			members, err := zealpipe.DecodeRaid(env.Data)
			if err != nil {
				slog.Debug("zealpipe: decode raid failed", "err", err)
				return
			}
			raidMembers := make([]raidcomp.Member, 0, len(members))
			looks := make(map[string]*zealpipe.Appearance, len(members))
			for _, m := range members {
				if m.Name != "" && m.Appearance != nil {
					looks[m.Name] = m.Appearance
					zealCaps.Saw(zeal.CapRosterAppearance)
				}
				if m.HPCur != nil {
					zealCaps.Saw(zeal.CapPipeVerbose)
				}
				code, _ := raidcomp.CodeForZealID(int(m.Class))
				raidMembers = append(raidMembers, raidcomp.Member{
					Name: m.Name, Level: int(m.Level), Class: int(m.Class), Code: code,
					Group: m.Group, Rank: m.Rank,
				})
			}
			rosterKeeper.Set(pipeZoneID, pipeZoneShort, raidMembers)
			recordLooks(playerStore, looks)
			posTracker.UpdateRaid(pipeZoneShort, raidPositions(members, env.Character))
			if raidRecorder != nil {
				raidRecorder.SetRaid(env.Character, pipeZoneShort, raidTrackMembers(members))
			}
			// Trigger for the Raid Readiness overlay: like lockouts.snapshot /
			// keyring.snapshot, this carries no payload — the client re-fetches
			// the roster + re-runs the comp check rather than trusting a
			// WS-carried snapshot to stay in sync with the taxonomy/encounter
			// edits it also depends on.
			// Change-deduped: Zeal emits MsgRaid every main-loop tick (~10/sec
			// verified live 2026-09-14), and each tick re-stamps UpdatedAt, so
			// broadcasting every envelope would make every connected client
			// re-fetch + re-check ten times a second. Broadcast only when the
			// roster fingerprint (members + zone) actually changes.
			if fp := raidFingerprint(pipeZoneID, raidMembers); fp != raidFPLoad() {
				lastRaidRosterFP.Store(fp)
				hub.Broadcast(ws.Event{Type: "raid.roster", Data: map[string]any{"zone_id": pipeZoneID}})
			}
			if playerStore == nil {
				return
			}
			now := time.Now()
			selfName := activeChar()
			for _, m := range members {
				if m.Name == "" || m.Name == env.Character || m.Name == selfName {
					continue
				}
				class := ""
				if c := int(m.Class); c >= 1 && c <= 15 {
					class = players.ClassNameByIndex(c - 1) // Zeal class ids are 1-indexed
				}
				fp := fmt.Sprintf("%d:%s", int(m.Level), class)
				if lastRaidSeen[m.Name] == fp {
					continue
				}
				lastRaidSeen[m.Name] = fp
				if err := playerStore.Upsert(players.SightingInput{
					Name:       m.Name,
					Level:      int(m.Level),
					Class:      class,
					Zone:       pipeZoneShort,
					ObservedAt: now,
				}); err != nil {
					slog.Debug("zealpipe: raid roster upsert failed", "player", m.Name, "err", err)
				}
			}
			return
		case zealpipe.MsgGauge:
			// Only the server tick gauge is used: its phase places self-buff
			// fades on the exact tick (see spelltimer/server_tick.go).
			gauges, err := zealpipe.DecodeGauges(env.Data)
			if err != nil {
				slog.Debug("zealpipe: decode gauges failed", "err", err)
				return
			}
			for _, g := range gauges {
				if g.Type == zealpipe.GaugeServerTick {
					timerEngine.SetPipeServerTick(env.Character, g.Value, g.Text)
				}
			}
			return
		case zealpipe.MsgLabel:
			// Fall through to the label aggregator below.
		default:
			return
		}
		labels, err := zealpipe.DecodeLabels(env.Data)
		if err != nil {
			slog.Debug("zealpipe: decode labels failed", "err", err)
			return
		}
		// Aggregate per-envelope state. Zeal omits labels with empty values
		// (Zeal/named_pipe.cpp:280), so absence of a label means the slot is
		// empty — we still need to push that as a snapshot so consumers
		// learn the prior value is gone.
		var castingName, targetName, targetPetOwner string
		targetHP := -1
		curHP, maxHP, curMana, maxMana := -1, -1, 0, 0
		var buffSlots []string
		var pipeBuffs []spelltimer.PipeBuff
		for _, l := range labels {
			switch l.Type {
			case zealpipe.LabelTargetName:
				// Strip Zeal 1.4.7's optional " (<spawnid>)" decoration before
				// anything keys off the name — see zealpipe.CleanTargetName.
				name := zealpipe.CleanTargetName(l.Value)
				targetName = name
				if name == "" {
					npcTracker.ClearPipeTarget()
				} else {
					npcTracker.SetPipeTarget(name)
				}
				combatTracker.SetPipeTarget(name)
				threatTracker.SetPipeTarget(name)
				raidThreatAssembler.SetPipeTarget(name)
				raidThreatAssembler.Broadcast()
			case zealpipe.LabelTargetHPPerc:
				if n, err := strconv.Atoi(strings.TrimSpace(l.Value)); err == nil {
					targetHP = n
					npcTracker.SetPipeHPPercent(n)
				}
			case zealpipe.LabelTargetPetOwner:
				npcTracker.SetPipePetOwner(l.Value)
				targetPetOwner = l.Value
			case zealpipe.LabelPlayerPetName:
				combatTracker.SetPipePetName(l.Value)
				petTracker.SetPipePetName(l.Value)
			case zealpipe.LabelPlayerPetHPPerc:
				petTracker.SetPipePetHPPercent(l.Value)
			case zealpipe.LabelCurrentAAPoints:
				// Unspent AA-point pool (label 71). Persist it against the
				// active character so the Character Info -> AA tab can show
				// "Unspent: N" even offline, refreshed on the next login.
				// The only live source — no file export carries it.
				if n, err := strconv.Atoi(strings.TrimSpace(l.Value)); err == nil && n >= 0 {
					if err := charStore.SetUnspentAA(env.Character, n, time.Now().Unix()); err != nil {
						slog.Debug("zealpipe: persist unspent AA failed", "err", err)
					}
				}
			case zealpipe.LabelCastingName:
				castingName = l.Value
			case zealpipe.LabelCurrentHP, zealpipe.LabelMaxHP, zealpipe.LabelMana, zealpipe.LabelMaxMana:
				n, err := strconv.Atoi(strings.TrimSpace(l.Value))
				if err != nil {
					break
				}
				switch l.Type {
				case zealpipe.LabelCurrentHP:
					curHP = n
				case zealpipe.LabelMaxHP:
					maxHP = n
				case zealpipe.LabelMana:
					curMana = n
				default:
					maxMana = n
				}
			default:
				// Buff slots: 45-59 (Buff0-14) and 135-140 (Buff15-20).
				id := int(l.Type)
				if (id >= int(zealpipe.LabelBuff0) && id <= int(zealpipe.LabelBuff14)) ||
					(id >= int(zealpipe.LabelBuff15) && id <= int(zealpipe.LabelBuff20)) {
					buffSlots = append(buffSlots, l.Value)
					ticks, _ := l.BuffTicks()
					pipeBuffs = append(pipeBuffs, spelltimer.PipeBuff{Name: l.Value, Ticks: ticks})
				}
			}
		}
		// When the current target is a pet, Zeal reports its owner. Bind it for
		// DPS attribution (the NPC overlay already consumes the same label) so
		// targeting your own charm pet to heal/buff it is enough to roll its
		// damage up to you. Done after the loop so it doesn't depend on label
		// order within the envelope.
		if targetName != "" && targetPetOwner != "" {
			combatTracker.SetPipeTargetPetOwner(targetName, targetPetOwner)
		}
		timerEngine.SetPipeCasting(castingName)
		timerEngine.SetPipeBuffSlots(env.Character, pipeBuffs)
		selfState.SetPipeBuffs(buffSlots)
		if curHP >= 0 && maxHP > 0 {
			regenTracker.SetVitals(env.Character, curHP, maxHP, curMana, maxMana)
		}
		// Corpse-target death signal: drops detrimental timers when a boss
		// dies while still selected, even if the slain-line is out of log
		// range (raid casters far from the target). See HandlePipeTarget.
		timerEngine.HandlePipeTarget(targetName)
		if raidRecorder != nil {
			raidRecorder.SetTargetName(targetName)
		}
		triggerEngine.HandlePipeTarget(targetName, targetHP, env.Character, time.Now())
		triggerEngine.HandlePipeBuffSlots(buffSlots, env.Character, time.Now())
	})
	pipeSupervisor.OnConnect(func(pipeName string, pid uint32) {
		zealCaps.Connected(pid)
		chatWindows.ResyncLinks()
		// Frontend listens for this and shows a one-shot "Zeal connected"
		// notification. Re-fires on every reconnect — the toast component
		// dedupes if it's been shown recently.
		npcTracker.SetPipeConnected(true)
		petTracker.SetPipeConnected(true)
		hub.Broadcast(ws.Event{Type: "zeal:connected", Data: map[string]any{
			"pipe_name": pipeName,
			"pid":       pid,
		}})
	})
	pipeSupervisor.OnDisconnect(func() {
		zealCaps.Disconnected()
		// Drop pipe-only state from all consumers so stale values don't
		// linger after Zeal goes away. Log-driven paths continue to work via
		// the normal Handle() flow.
		npcTracker.SetPipeConnected(false)
		npcTracker.ResetPipeFields()
		selfState.ResetPipe()
		factionEngine.ResetPipe()
		pipePetID.Store(0)
		petTracker.SetPipeConnected(false)
		combatTracker.ResetPipeState()
		respawnEngine.ResetPipeZone()
		posTracker.Reset()
		posTracker.ResetGroup()
		posTracker.ResetRaid()
		posTracker.ResetTarget()
		lastRaidSeen = map[string]string{}
		rosterKeeper.Clear()
		hub.Broadcast(ws.Event{Type: "raid.roster", Data: map[string]any{}})
		hub.Broadcast(ws.Event{Type: "player:position", Data: nil})
		timerEngine.SetPipeCasting("")
		timerEngine.SetPipeBuffSlots("", nil)
		timerEngine.ResetPipePetID()
		timerEngine.SetPipeTargetID(nil)
		timerEngine.SetSelfSpawnID(nil)
		timerEngine.ResetPipeTargetTracking()
		triggerEngine.HandlePipeReset()
		killCounters.HandlePipeReset()
		hub.Broadcast(ws.Event{Type: "zeal:disconnected", Data: map[string]any{}})
	})
	go pipeSupervisor.Start(context.Background())

	// Roll tracker: groups /random results into per-range sessions and
	// broadcasts overlay:rolls WebSocket events. Sessions are stateless
	// across restarts, but the winner-rule / mode / timer preferences are
	// seeded from config and persisted back whenever the user changes them
	// (e.g. a guild that always rolls lowest-wins).
	rollTracker := rolltracker.New(hub)
	{
		p := cfgMgr.Get().Preferences
		var profile rolltracker.RollProfile
		if p.RollTrackerProfile != "" {
			if err := json.Unmarshal([]byte(p.RollTrackerProfile), &profile); err != nil {
				slog.Warn("parse roll tracker profile, ignoring", "err", err)
				profile = rolltracker.RollProfile{}
			}
		}
		rollTracker.Configure(
			rolltracker.WinnerRule(p.RollTrackerWinnerRule),
			rolltracker.Mode(p.RollTrackerMode),
			p.RollTrackerAutoStopSeconds,
			profile,
		)
		rollTracker.SetOnChange(func(rule rolltracker.WinnerRule, mode rolltracker.Mode, secs int, profile rolltracker.RollProfile) {
			err := cfgMgr.Modify(func(c *config.Config) {
				c.Preferences.RollTrackerWinnerRule = string(rule)
				c.Preferences.RollTrackerMode = string(mode)
				c.Preferences.RollTrackerAutoStopSeconds = secs
				// Persist the profile as a JSON blob; simple-mode profiles are
				// stored empty so the config stays clean.
				if profile.Mode == rolltracker.ProfileTiered {
					if b, err := json.Marshal(profile); err == nil {
						c.Preferences.RollTrackerProfile = string(b)
					}
				} else {
					c.Preferences.RollTrackerProfile = ""
				}
			})
			if err != nil {
				slog.Warn("persist roll tracker settings", "err", err)
				return
			}
			// Let open windows (Settings in particular) pick up the change, so
			// their next save doesn't write the old values back.
			hub.Broadcast(ws.Event{Type: "config:updated", Data: cfgMgr.Get()})
		})
		// Best-effort loot-item auto-suggest: resolve a raid/chat line like
		// "Robe of the Lost Circle 333" to the canonical item name so the
		// matching roll session is labeled automatically. Best-effort and
		// always user-overridable.
		rollTracker.SetItemMatcher(database.MatchItemNameInText)
	}

	// Central dispatch callbacks, shared by the live tailer and the log
	// replayer so a replayed line drives the same in-memory consumers as a
	// live one (durable ones excepted, below). Each consumer runs under guard, keyed by consumer (its
	// Handle and HandleLine share state), so one that panics on an odd line
	// is logged and disabled instead of crashing the sidecar.
	guard := newConsumerGuard()
	// durable wraps consumers that write to user.db. They skip replayed lines:
	// the replayer stamps each line with the current time, so replaying an old
	// raid would otherwise record its kills, loot, lockouts, faction hits and
	// PoP flags again as if they had just happened.
	var replaying atomic.Bool
	durable := func(name string, fn func()) {
		if replaying.Load() {
			return
		}
		guard.run(name, fn)
	}
	if raidRecorder != nil {
		// CH chain calls become marks on the raid replay timeline.
		chChainMatcher.SetCallObserver(func(ts time.Time, caster, target string) {
			if !replaying.Load() {
				raidRecorder.HandleCHCall(ts, caster, target)
			}
		})
	}
	if historyStore != nil {
		combatTracker.SetDeathSink(func(d combat.DeathRecord) {
			durable("deathHistory", func() {
				if _, err := historyStore.SaveDeath(d); err != nil {
					slog.Warn("save death to history", "err", err)
				}
			})
		})
	}
	dispatchEvent := func(ev logparser.LogEvent) {
		hub.Broadcast(ws.Event{Type: string(ev.Type), Data: ev})
		guard.run("selfState", func() { selfState.Handle(ev) })
		guard.run("npcTracker", func() { npcTracker.Handle(ev) })
		guard.run("combatTracker", func() { combatTracker.Handle(ev) })
		guard.run("petTracker", func() { petTracker.Handle(ev) })
		guard.run("threatTracker", func() { threatTracker.Handle(ev) })
		guard.run("raidThreatAssembler", func() { raidThreatAssembler.Handle(ev) })
		guard.run("timerEngine", func() { timerEngine.Handle(ev) })
		guard.run("regenTracker", func() { regenTracker.Handle(ev) })
		guard.run("respawnEngine", func() { respawnEngine.Handle(ev) })
		guard.run("rollTracker", func() { rollTracker.Handle(ev) })
		durable("factionEngine", func() { factionEngine.Handle(ev) })
		durable("killCounters", func() { killCounters.Handle(ev) })
		if raidRecorder != nil {
			durable("raidRecorder", func() { raidRecorder.Handle(ev) })
		}
		if killLogger != nil {
			durable("killLogger", func() { killLogger.HandleEvent(ev) })
		}
		if playersConsumer != nil {
			durable("playersConsumer", func() { playersConsumer.Handle(ev) })
		}
		if chatConsumer != nil {
			durable("chatConsumer", func() { chatConsumer.HandleEvent(ev) })
		}
		if lootConsumer != nil {
			durable("lootConsumer", func() { lootConsumer.HandleEvent(ev) })
		}
		if skillsConsumer != nil {
			durable("skillsConsumer", func() { skillsConsumer.Handle(ev) })
		}
		if progressConsumer != nil {
			durable("progressConsumer", func() { progressConsumer.Handle(ev) })
		}
		// Last-seen zone: stamp the active character's row with the zone name on
		// every zone-in. When the player camps and switches away, the stored
		// value stays put at the camp zone — that's what the Characters page
		// shows as "Camped in …". Existing characters are backfilled by the
		// startup log-tail sweep, not by replay (which durable skips).
		if ev.Type == logparser.EventZone {
			// Item link pairing starts over in each zone.
			chatWindows.ResyncLinks()
		}
		durable("charStore", func() {
			if ev.Type == logparser.EventZone {
				if zd, ok := ev.Data.(logparser.ZoneData); ok {
					if name := activeChar(); name != "" && zd.ZoneName != "" {
						at := ev.Timestamp.Unix()
						if err := charStore.UpdateLastZone(name, zd.ZoneName, at); err != nil {
							slog.Warn("update character last zone", "character", name, "zone", zd.ZoneName, "err", err)
						} else {
							hub.Broadcast(ws.Event{Type: "character:zone", Data: map[string]any{
								"name":         name,
								"last_zone":    zd.ZoneName,
								"last_zone_at": at,
							}})
						}
					}
				}
			}
		})

		// Unspent-AA fallback seed: "You have gained an ability point!  You now
		// have <N> ability points." reports the unspent pool at that instant.
		// Persist it as the staleness-flagged fallback for the AA tab when the
		// live Zeal pipe (label 71) has never populated a fresher value.
		// SetUnspentAA only writes when this timestamp is >= the stored one, so
		// a log backfill of old dings can't overwrite a current pipe reading.
		durable("charStore", func() {
			if ev.Type == logparser.EventAAGain {
				if ad, ok := ev.Data.(logparser.AAGainData); ok {
					if name := activeChar(); name != "" {
						if err := charStore.SetUnspentAA(name, ad.Points, ev.Timestamp.Unix()); err != nil {
							slog.Debug("seed unspent AA from log", "character", name, "err", err)
						}
					}
				}
			}
		})

		// PoP flag auto-detection: boss kills (and zone-ins) optimistically set
		// 'auto'-sourced flags for the active character.
		durable("popflagConsumer", func() {
			if popflagConsumer != nil {
				switch ev.Type {
				case logparser.EventKill:
					if kd, ok := ev.Data.(logparser.KillData); ok {
						popflagConsumer.HandleEvent("kill", kd.Target)
					}
				case logparser.EventZone:
					if zd, ok := ev.Data.(logparser.ZoneData); ok {
						popflagConsumer.HandleEvent("zone", zd.ZoneName)
					}
				}
			}
		})
	}
	dispatchLine := func(ts time.Time, msg string) {
		// Opt-in raw passthrough: when enabled, surface lines that match no
		// known event pattern to the live feed as log:raw so they're visible
		// and searchable there. Classified lines already arrive via
		// dispatchEvent, so only broadcast the ones ParseLine would drop.
		if tailer != nil && tailer.RawFeed() {
			if _, ok := logparser.ClassifyMessage(msg); !ok {
				hub.Broadcast(ws.Event{Type: string(logparser.EventRaw), Data: logparser.LogEvent{
					Type:      logparser.EventRaw,
					Timestamp: ts,
					Message:   msg,
				}})
			}
		}
		guard.run("triggerEngine", func() { triggerEngine.Handle(ts, msg) })
		guard.run("wishlistWatcher", func() { wishlistWatcher.HandleLine(msg) })
		durable("wishlistRemover", func() { wishlistRemover.HandleLine(msg) })
		guard.run("timerEngineCastStarts", func() { timerEngine.HandleLine(ts, msg) })
		guard.run("chChainMatcher", func() { chChainMatcher.HandleLine(ts, msg) })
		guard.run("chChainCastWatcher", func() { chChainCastWatcher.HandleLine(ts, msg) })
		guard.run("chChainInterruptWatcher", func() { chChainInterruptWatcher.HandleLine(ts, msg) })
		guard.run("chMetronomeSelfCastWatcher", func() { chMetronomeSelfCastWatcher.HandleLine(ts, msg) })
		guard.run("rollTracker", func() { rollTracker.HandleLine(ts, msg) })
		durable("killCounters", func() { killCounters.HandleLine(ts, msg) })
		guard.run("customOverlays", func() { customOverlays.HandleLine(ts, msg) })
		guard.run("chatWindows", func() { chatWindows.HandleLine(ts, msg) })
		if raidRecorder != nil {
			durable("raidRecorderLines", func() { raidRecorder.HandleLine(ts, msg) })
		}
		if keyringConsumer != nil {
			durable("keyringConsumer", func() { keyringConsumer.HandleLine(ts, msg) })
		}
		if lockoutConsumer != nil {
			durable("lockoutConsumer", func() { lockoutConsumer.HandleLine(ts, msg) })
		}
		if blockbuffConsumer != nil {
			durable("blockbuffConsumer", func() { blockbuffConsumer.HandleLine(ts, msg) })
		}
		if popflagConsumer != nil {
			durable("popflagConsumer", func() { popflagConsumer.HandleLine(ts, msg) })
		}
		if chatConsumer != nil {
			durable("chatConsumer", func() { chatConsumer.HandleLine(ts, msg) })
		}
		if lootConsumer != nil {
			durable("lootConsumer", func() { lootConsumer.HandleLine(ts, msg) })
		}
		// Loot lines identify which same-name raid-boss row just died
		// (Kaas Thox pair) — see overlay/variant_elimination.go.
		guard.run("npcTracker", func() { npcTracker.HandleLootLine(ts, msg) })
		guard.run("selfState", func() { selfState.HandleLine(msg) })
		guard.run("petTracker", func() { petTracker.HandleLine(ts, msg) })
		if playersConsumer != nil {
			durable("playersConsumer", func() { playersConsumer.HandleLine(ts, msg) })
		}
		if progressConsumer != nil {
			durable("progressConsumer", func() { progressConsumer.HandleLine(ts, msg) })
		}
		if mystatsConsumer != nil {
			durable("mystatsConsumer", func() { mystatsConsumer.HandleLine(ts, msg) })
		}
	}

	// Log tailer: reads new lines from the EQ log file and broadcasts parsed
	// events to all connected WebSocket clients. Also feeds overlay trackers
	// and the trigger engine.
	tailer = logparser.NewTailer(cfgMgr, dispatchEvent, dispatchLine, func(character string) {
		slog.Info("logparser: auto-detected active character", "character", character)
		// If the player switched to a character that doesn't match the
		// configured manual override, drop the override so the new in-game
		// character becomes the active selection across the app. Without
		// this, the dropdown and character pages would keep showing the
		// previously-pinned character after a camp/login cycle.
		cfg := cfgMgr.Get()
		if cfg.Character != "" && !strings.EqualFold(cfg.Character, character) {
			err := cfgMgr.Modify(func(c *config.Config) {
				// Re-check under the lock: another writer may have already
				// changed Character since the Get() above.
				if c.Character != "" && !strings.EqualFold(c.Character, character) {
					c.Character = ""
					c.CharacterClass = -1
				}
			})
			if err != nil {
				slog.Warn("logparser: could not clear manual character override", "err", err)
			} else {
				hub.Broadcast(ws.Event{Type: "config:updated", Data: cfgMgr.Get()})
			}
		}
		hub.Broadcast(ws.Event{Type: "config:character_detected", Data: map[string]string{"character": character}})
		// Active character changed — drop cached buffmod contributors so the
		// next cast recomputes against the new character's inventory + AAs.
		timerEngine.RefreshModifiers()
		// The previous character's pet isn't this one's.
		petTracker.Reset()
		// The new log is tailed from EOF, so its login zone-in line is never
		// dispatched: take the zone from the log tail instead of carrying the
		// previous character's. (The kill logger seeds itself the same way.)
		killCounters.SetZone(logZoneOf(character))
		// Recompile trigger patterns: {c}/{char}/{self} tokens expand to the
		// active character name at compile time.
		triggerEngine.Reload()
		// Chat windows pick up the new character's chat history.
		go chatWindows.CharacterChanged(character)
		// Faction Tracker follows the active character: reload its wishlist
		// and load its persisted tallies, so a camp/login cycle switches to
		// that character's own faction history instead of carrying over the
		// previous character's tracked-faction set.
		reloadFactionTracking()
	})
	// Spell action correlation: each batch's spell lands are matched with the
	// pipe's spell actions before triggers see the raw lines, and every
	// consumer of a line reads the same answer by its sequence number.
	tailer.SetBatchHooks(
		func(evs []logparser.LogEvent) { guard.run("timerEngine", func() { timerEngine.PrimeLands(evs) }) },
		timerEngine.SetLineSeq,
		timerEngine.EndBatch,
	)
	go tailer.Start(context.Background())
	// Fill chat windows from chat history for the character at startup (in
	// manual mode the tailer doesn't report its first detection).
	go chatWindows.CharacterChanged(activeChar())

	// Log replayer: streams a historical log segment through the same
	// dispatch callbacks at log-timestamp pace, so triggers, timers, and the
	// combat meter behave as if the session were live — for testing and
	// debugging trigger setups against real gameplay. Live tailing pauses
	// for the duration of a session; replay-driven state (timers, current
	// fight) is cleared when the session ends so ghosts don't linger.
	replayer := logparser.NewReplayer(dispatchEvent, dispatchLine, func(active bool) {
		tailer.SetPaused(active)
		triggerEngine.SetReplaying(active)
		customOverlays.SetReplaying(active)
		chatWindows.SetReplaying(active)
		replaying.Store(active)
		if !active {
			timerEngine.ClearAll()
			combatTracker.Reset()
		}
		// A replayed `/pet health` or charm line would otherwise leave a ghost
		// pet behind (or carry the live one into the replay).
		petTracker.Reset()
	}, func(st logparser.ReplayStatus) {
		hub.Broadcast(ws.Event{Type: "replay:status", Data: st})
	})

	// Always bind to 127.0.0.1 explicitly — the API is consumed by the
	// local renderer only, so there's no reason to listen on every
	// interface, and a single-stack loopback bind is the only reliable
	// way to detect a port conflict with another local app across
	// macOS / Linux / Windows (Go's default :port = dual-stack IPv6 with
	// v6only=false, which can silently coexist with an IPv4-only listener
	// on the same port).
	_, portStr, splitErr := net.SplitHostPort(listenAddr)
	if splitErr != nil {
		portStr = strings.TrimPrefix(listenAddr, ":")
	}
	bindAddr := "127.0.0.1:" + portStr
	// If the preferred port is busy (e.g. Calibre on 8080), fall back to
	// an OS-assigned free port on loopback so the app still launches.
	// The chosen port is written to stdout as a single `BACKEND_PORT=N`
	// line so the Electron main process can read it back and tell the
	// renderer where to send API requests.
	listener, err := net.Listen("tcp", bindAddr)
	if err != nil {
		slog.Warn("preferred port unavailable, falling back to auto-assigned localhost port",
			"preferred", bindAddr, "err", err)
		listener, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			slog.Error("could not bind any TCP port", "err", err)
			os.Exit(1)
		}
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	fmt.Fprintf(os.Stdout, "BACKEND_PORT=%d\n", actualPort)

	// Also write the port to ~/.pq-companion/server-port so consumers that
	// aren't this process's parent — chiefly `npm run dev`, where Electron
	// did not spawn the backend and has no stdout to parse — can discover
	// the actual bound port. Best-effort: a failure here doesn't impact
	// the production sidecar flow, which uses BACKEND_PORT=N over stdout.
	if home, err := apphome.Dir(); err == nil {
		portFile := filepath.Join(home, "server-port")
		if err := os.WriteFile(portFile, []byte(strconv.Itoa(actualPort)), 0o644); err != nil {
			slog.Warn("could not write port discovery file", "path", portFile, "err", err)
		}
	}

	// Live app-backup manager for export / import endpoints.
	appBackupMgr := appbackup.New(
		filepath.Join(home, "user.db"),
		filepath.Join(home, "backups"),
		home,
		filepath.Join(home, "config.yaml"),
		runtimeAppVersion(),
	)

	// SQL sandbox: opens its own read-only connection pool to quarm.db so a
	// runaway user query can't starve the main read pool. Failure here is
	// non-fatal — the Developer tab's SQL panel will just 503.
	sb, err := sandbox.Open(*dbPath)
	if err != nil {
		slog.Warn("open sql sandbox (developer SQL panel disabled)", "err", err)
		sb = nil
	} else {
		defer sb.Close()
	}

	// Saved-query store: persists user-authored SQL queries in user.db so
	// they survive app updates and can be exported as JSON packs. Non-fatal
	// — failure here just disables the Saved dropdown in the SQL panel.
	savedQueryStore, err := savedquery.OpenStore(filepath.Join(home, "user.db"))
	if err != nil {
		slog.Warn("open saved query store (Saved dropdown disabled)", "err", err)
		savedQueryStore = nil
	} else {
		defer savedQueryStore.Close()
	}

	// Bazaar Trader Tracker store + auto-capturer (developer-tab feature):
	// records trader inventory snapshots and infers bazaar sales by diffing
	// them. Non-fatal — failure here just disables the Trader Tracker page.
	// The capturer scans on its own goroutine so it never blocks startup.
	traderStore, err := trader.OpenStore(filepath.Join(home, "user.db"))
	var traderCapturer *trader.Capturer
	if err != nil {
		slog.Warn("open trader tracker (disabled)", "err", err)
		traderStore = nil
	} else {
		defer traderStore.Close()
		traderCapturer = trader.NewCapturer(cfgMgr, traderStore, hub)
		go traderCapturer.Start(context.Background())
	}

	// Progression Recap coin/totals snapshots: a lazy poller, independent of
	// the live Zeal watcher, so a parked non-active character's totals still
	// get captured. Its own goroutine so it never blocks startup, and its
	// first scan is deliberately delayed (see recorderInitialDelay).
	if progressStore != nil && charStore != nil {
		progressRecorder := progress.NewRecorder(cfgMgr, progressStore, charStore)
		go progressRecorder.Start(context.Background())
	}

	// Zone maps are optional: a build without maps.db still runs, with map
	// features reporting unavailable rather than failing at startup.
	mapStore, err := maps.Open(maps.DefaultPath())
	if err != nil {
		slog.Warn("maps.db failed to open; map features disabled", "err", err)
		mapStore = nil
	} else if mapStore.Available() {
		slog.Info("maps.db located", "path", maps.DefaultPath())
	} else {
		slog.Info("maps.db not present; map features disabled")
	}
	defer mapStore.Close()

	router := api.NewRouter(database, hub, cfgMgr, zealWatcher, pipeSupervisor, backupMgr, tailer, replayer, npcTracker, combatTracker, historyStore, threatTracker, raidThreatAssembler, timerEngine, respawnEngine, triggerStore, triggerEngine, charStore, rollTracker, appBackupMgr, playerStore, chatStore, lootStore, backfillRegistry, keyringStore, keyringMaster, lockoutStore, blockbuffStore, sb, savedQueryStore, skillsStore, traderStore, traderCapturer, popflagStore, wishlistWatcher, changelogEntries, factionEngine, emoteService, mapStore, mapAnnotations, progressStore, mystatsStore, raidStore, rosterKeeper, killStore, killCounters, customOverlays, chatWindows, itemDisplayTracker, petTracker, regenTracker, raidTrackStore, liveZoneFn, actualPort)

	// Raid disband watcher. Zeal emits MsgRaid only while is_in_raid(); on
	// disband the envelopes just STOP — there is no "raid over" message on the
	// pipe. The roster keeper ages the snapshot out after rosterStaleAfter
	// (API truth), but nothing else would tell connected clients: no envelope
	// fires after disband, so the per-envelope fingerprint dedupe never
	// triggers again. This low-frequency watcher notices the fresh→stale
	// transition and pushes one raid.roster event (plus resets the broadcast
	// fingerprint so the next real roster change re-broadcasts immediately).
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for range t.C {
			if rosterKeeper.StaleChange() {
				lastRaidRosterFP.Store("")
				hub.Broadcast(ws.Event{Type: "raid.roster", Data: map[string]any{}})
			}
		}
	}()

	slog.Info("server starting", "addr", listener.Addr().String(), "db", *dbPath)
	if err := http.Serve(listener, router); err != nil {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}

// pruneCombatHistory runs an immediate retention sweep, then loops once an
// hour to keep the combat_fights table within the configured window. The
// retention setting is read on each tick so config changes take effect
// without restarting. Logs failures via slog but never aborts — a flapping
// disk shouldn't take down the server.
func pruneCombatHistory(ctx context.Context, store *combat.HistoryStore, cfgMgr *config.Manager) {
	prune := func() {
		days := cfgMgr.Get().Combat.RetentionDays
		if days <= 0 {
			return
		}
		cutoff := time.Now().AddDate(0, 0, -days)
		removed, err := store.PruneOlderThan(cutoff)
		if err != nil {
			slog.Warn("prune combat history", "err", err)
			return
		}
		if removed > 0 {
			slog.Info("pruned combat history", "removed", removed, "older_than_days", days)
		}
	}
	prune()
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			prune()
		}
	}
}

// runtimeAppVersion returns the app version Electron passed via the
// PQ_APP_VERSION env var when spawning the sidecar. Falls back to "dev"
// when running standalone (typical during `go run ./cmd/server`).
func runtimeAppVersion() string {
	if v := os.Getenv("PQ_APP_VERSION"); v != "" {
		return v
	}
	return "dev"
}

// defaultDBPath returns the path to quarm.db relative to the executable's
// directory, falling back to the repo-relative development path.
func defaultDBPath() string {
	exe, err := os.Executable()
	if err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "data", "quarm.db")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	// Development fallback: run from backend/ directory.
	return filepath.Join("data", "quarm.db")
}

// defaultChangelogPath returns the path to CHANGELOG.md relative to the
// executable's directory (see the `bin/CHANGELOG.md` extraResources mapping
// in electron-builder.yml), falling back to the repo-relative development
// path (CHANGELOG.md lives at the repo root, one level up from backend/).
func defaultChangelogPath() string {
	exe, err := os.Executable()
	if err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "CHANGELOG.md")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return filepath.Join("..", "CHANGELOG.md")
}

// killCounterAutoSettings maps the config's built-in event switches onto the
// kill counter engine.
func killCounterAutoSettings(c config.Config) killtracker.AutoSettings {
	return killtracker.AutoSettings{
		Off:             c.KillCounters.AutoOff,
		DisabledPresets: c.KillCounters.DisabledPresets,
		AlertMode:       c.KillCounters.AlertMode,
	}
}
