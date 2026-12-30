// Package api provides the HTTP REST API for the PQ Companion backend.
package api

import (
	"net/http"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jasonsoprovich/pq-companion/backend/internal/appbackup"
	"github.com/jasonsoprovich/pq-companion/backend/internal/backfill"
	"github.com/jasonsoprovich/pq-companion/backend/internal/backup"
	"github.com/jasonsoprovich/pq-companion/backend/internal/blockbuff"
	"github.com/jasonsoprovich/pq-companion/backend/internal/changelog"
	"github.com/jasonsoprovich/pq-companion/backend/internal/character"
	"github.com/jasonsoprovich/pq-companion/backend/internal/chat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/combat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/config"
	"github.com/jasonsoprovich/pq-companion/backend/internal/chatwindow"
	"github.com/jasonsoprovich/pq-companion/backend/internal/customoverlay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/db"
	"github.com/jasonsoprovich/pq-companion/backend/internal/emote"
	"github.com/jasonsoprovich/pq-companion/backend/internal/eqw"
	"github.com/jasonsoprovich/pq-companion/backend/internal/factiontracker"
	"github.com/jasonsoprovich/pq-companion/backend/internal/itemdisplay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/keyring"
	"github.com/jasonsoprovich/pq-companion/backend/internal/killtracker"
	"github.com/jasonsoprovich/pq-companion/backend/internal/kokorotts"
	"github.com/jasonsoprovich/pq-companion/backend/internal/lockout"
	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
	"github.com/jasonsoprovich/pq-companion/backend/internal/loot"
	"github.com/jasonsoprovich/pq-companion/backend/internal/maps"
	"github.com/jasonsoprovich/pq-companion/backend/internal/mystats"
	"github.com/jasonsoprovich/pq-companion/backend/internal/overlay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/petoverlay"
	"github.com/jasonsoprovich/pq-companion/backend/internal/pipertts"
	"github.com/jasonsoprovich/pq-companion/backend/internal/players"
	"github.com/jasonsoprovich/pq-companion/backend/internal/popflag"
	"github.com/jasonsoprovich/pq-companion/backend/internal/progress"
	"github.com/jasonsoprovich/pq-companion/backend/internal/quarm"
	"github.com/jasonsoprovich/pq-companion/backend/internal/raidcomp"
	"github.com/jasonsoprovich/pq-companion/backend/internal/raidthreat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/raidtrack"
	"github.com/jasonsoprovich/pq-companion/backend/internal/regen"
	"github.com/jasonsoprovich/pq-companion/backend/internal/respawn"
	"github.com/jasonsoprovich/pq-companion/backend/internal/rolltracker"
	"github.com/jasonsoprovich/pq-companion/backend/internal/sandbox"
	"github.com/jasonsoprovich/pq-companion/backend/internal/sapitts"
	"github.com/jasonsoprovich/pq-companion/backend/internal/savedquery"
	"github.com/jasonsoprovich/pq-companion/backend/internal/skills"
	"github.com/jasonsoprovich/pq-companion/backend/internal/spelltimer"
	"github.com/jasonsoprovich/pq-companion/backend/internal/threat"
	"github.com/jasonsoprovich/pq-companion/backend/internal/trader"
	"github.com/jasonsoprovich/pq-companion/backend/internal/trigger"
	"github.com/jasonsoprovich/pq-companion/backend/internal/wishlistwatch"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
	"github.com/jasonsoprovich/pq-companion/backend/internal/zeal"
	"github.com/jasonsoprovich/pq-companion/backend/internal/zealpipe"
)

// NewRouter builds and returns the chi router wired to all backend components.
// combatHistory may be nil when persistence is disabled (e.g. user.db open
// failed); in that case the history endpoints respond 503.
func NewRouter(database *db.DB, hub *ws.Hub, cfgMgr *config.Manager, zealWatcher *zeal.Watcher, pipeSupervisor *zealpipe.Supervisor, backupMgr *backup.Manager, tailer *logparser.Tailer, replayer *logparser.Replayer, npcTracker *overlay.NPCTracker, combatTracker *combat.Tracker, combatHistory *combat.HistoryStore, threatTracker *threat.Tracker, raidThreatAssembler *raidthreat.Assembler, timerEngine *spelltimer.Engine, respawnEngine *respawn.Engine, triggerStore *trigger.Store, triggerEngine *trigger.Engine, charStore *character.Store, rollTracker *rolltracker.Tracker, appBackupMgr *appbackup.Manager, playerStore *players.Store, chatStore *chat.Store, lootStore *loot.Store, backfillRegistry *backfill.Registry, keyringStore *keyring.Store, keyringMaster []keyring.MasterEntry, lockoutStore *lockout.Store, blockbuffStore *blockbuff.Store, sb *sandbox.Sandbox, savedQueryStore *savedquery.Store, skillsStore *skills.Store, traderStore *trader.Store, traderCapturer *trader.Capturer, popflagStore *popflag.Store, wishlistWatcher *wishlistwatch.Watcher, changelogEntries []changelog.Entry, factionEngine *factiontracker.Engine, emoteService *emote.Service, mapStore *maps.Store, mapAnnotations *maps.AnnotationStore, progressStore *progress.Store, mystatsStore *mystats.Store, raidStore *raidcomp.Store, roster *raidcomp.Roster, killStore *killtracker.Store, killCounters *killtracker.Engine, customOverlays *customoverlay.Engine, chatWindows *chatwindow.Engine, itemDisplay *itemdisplay.Tracker, petTracker *petoverlay.Tracker, regenTracker *regen.Tracker, raidTrackStore *raidtrack.Store, liveZone func() (int, string), actualPort int) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	// Allow requests from the Vite dev server and any local renderer.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			// Response headers are invisible to the renderer unless named here:
			// every request it makes is cross-origin, so by default it can read
			// only the CORS-safelisted set. The map-pack alignment verdict rides
			// on headers because that response body is packed binary with
			// nowhere to put it.
			w.Header().Set("Access-Control-Expose-Headers",
				"X-Map-Landmarks, X-Map-Offset, X-Map-Mismatch")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	})

	items := &itemsHandler{db: database, cfgMgr: cfgMgr}
	spells := &spellsHandler{db: database, cfgMgr: cfgMgr}
	npcs := &npcsHandler{db: database}
	resistCalc := &resistHandler{db: database, cfgMgr: cfgMgr}
	charmH := &charmHandler{db: database, cfgMgr: cfgMgr}
	traderH := &traderHandler{store: traderStore, capturer: traderCapturer, cfgMgr: cfgMgr, db: database}
	progressH := &progressHandler{store: progressStore, charStore: charStore}
	zones := &zonesHandler{db: database}
	recipes := &recipesHandler{db: database}
	tradeskillH := &tradeskillHandler{db: database, store: charStore}
	quests := &questsHandler{db: database}
	favRecipes := &favoriteRecipesHandler{store: charStore, db: database}
	cfg := &configHandler{mgr: cfgMgr, hub: hub, backupMgr: backupMgr, actualPort: actualPort}
	if killCounters != nil {
		cfg.onUpdate = func(c config.Config) {
			killCounters.SetAutoSettings(killtracker.AutoSettings{
				Off:             c.KillCounters.AutoOff,
				DisabledPresets: c.KillCounters.DisabledPresets,
			})
		}
	}
	charactersH := &charactersHandler{store: charStore, mgr: cfgMgr, db: database, watcher: zealWatcher}
	statSnapshotsH := &statSnapshotsHandler{charStore: charStore, store: mystatsStore}
	search := &searchHandler{db: database}
	zealH := &zealHandler{watcher: zealWatcher, cfgMgr: cfgMgr, db: database, pipe: pipeSupervisor, latest: zeal.NewLatestFetcher(), charStore: charStore, backupMgr: backupMgr}
	keysH := &keysHandler{watcher: zealWatcher, keyring: keyringStore}
	backupH := &backupHandler{mgr: backupMgr}
	appBackupH := &appBackupHandler{mgr: appBackupMgr}
	playersH := &playersHandler{store: playerStore}
	chatH := &chatHandler{store: chatStore, mgr: cfgMgr, tailer: tailer}
	lootH := &lootHandler{store: lootStore, mgr: cfgMgr, tailer: tailer, db: database}
	customOverlaysH := &customOverlaysHandler{engine: customOverlays}
	chatWindowsH := &chatWindowsHandler{engine: chatWindows}
	killsH := &killsHandler{store: killStore, counters: killCounters, mgr: cfgMgr, tailer: tailer}
	itemDisplayH := &itemDisplayHandler{tracker: itemDisplay, db: database, tailer: tailer}
	backfillH := &backfillHandler{registry: backfillRegistry, mgr: cfgMgr, tailer: tailer, hub: hub}
	keyringH := &keyringHandler{store: keyringStore, master: keyringMaster}
	lockoutsH := &lockoutsHandler{store: lockoutStore, db: database}
	blockbuffH := &blockbuffHandler{store: blockbuffStore, db: database}
	logH := &logHandler{tailer: tailer, mgr: cfgMgr}
	replayH := &replayHandler{mgr: cfgMgr, replayer: replayer}
	overlayH := &overlayHandler{npcTracker: npcTracker, petTracker: petTracker}
	combatH := &combatHandler{tracker: combatTracker, historyStore: combatHistory}
	regenH := &regenHandler{tracker: regenTracker}
	raidReplayH := &raidReplayHandler{store: raidTrackStore, db: database}
	threatH := &threatHandler{tracker: threatTracker}
	raidThreatH := &raidThreatHandler{assembler: raidThreatAssembler}
	timerH := &timerHandler{engine: timerEngine}
	respawnH := &respawnHandler{engine: respawnEngine}
	triggerH := &triggerHandler{store: triggerStore, engine: triggerEngine, hub: hub, charStore: charStore, tailer: tailer, cfgMgr: cfgMgr}
	// Real-time Trigger Tester playback streams its per-line results and
	// start/end state over the same WS hub every other event uses — see
	// triggerHandler.test in triggers.go for the instant (non-realtime) path.
	triggerH.tester = trigger.NewTester(triggerEngine,
		func(lr trigger.TestLineResult) {
			hub.Broadcast(ws.Event{Type: trigger.WSEventTriggerTestLine, Data: lr})
		},
		func(errs []string) {
			hub.Broadcast(ws.Event{Type: trigger.WSEventTriggerTestStatus, Data: map[string]any{"state": string(trigger.TestPlaybackIdle), "errors": errs}})
		},
	)
	tasksH := &tasksHandler{store: charStore}
	skillsH := &skillsHandler{charStore: charStore, store: skillsStore, db: database}
	spellPassH := &spellPassHandler{store: charStore}
	wishlistH := &wishlistHandler{store: charStore, db: database, hub: hub, watcher: wishlistWatcher}
	rollsH := &rollsHandler{tracker: rollTracker}
	factionsH := &factionsHandler{store: charStore, db: database, engine: factionEngine}
	raw := &rawHandler{db: database}
	enumsH := &enumsHandler{}
	quarmH := &quarmHandler{cfgMgr: cfgMgr, fetcher: quarm.NewManifestFetcher()}
	eqwH := &eqwHandler{cfgMgr: cfgMgr, latest: eqw.NewLatestFetcher()}
	piperH := &piperHandler{cfgMgr: cfgMgr, svc: pipertts.NewService(filepath.Dir(cfgMgr.Path()))}
	sapiH := &sapiHandler{svc: sapitts.NewService(filepath.Dir(cfgMgr.Path()))}
	kokoroH := &kokoroHandler{cfgMgr: cfgMgr, svc: kokorotts.NewService(filepath.Dir(cfgMgr.Path()))}
	sandboxH := &sandboxHandler{sb: sb, cfgMgr: cfgMgr}
	savedQueryH := &savedQueryHandler{store: savedQueryStore, cfgMgr: cfgMgr}
	popflagH := &popflagHandler{store: popflagStore, hub: hub, mgr: cfgMgr, charStore: charStore}
	changelogH := &changelogHandler{entries: changelogEntries}
	emotesH := &emotesHandler{service: emoteService}
	mapsH := &mapsHandler{store: mapStore, annotations: mapAnnotations, cfg: cfgMgr, quarm: database}
	modelsH := newModelsHandler(cfgMgr, database, charStore, playerStore)
	raidsH := &raidsHandler{store: raidStore, roster: roster, pipe: pipeSupervisor, liveZone: liveZone}

	r.Route("/api", func(r chi.Router) {
		r.Use(middleware.SetHeader("Content-Type", "application/json"))
		r.Get("/search", search.global)
		r.Get("/enums", enumsH.get)
		r.Get("/changelog", changelogH.list)
		r.Get("/debug/memory", debugMemory)
		r.Route("/items", func(r chi.Router) {
			r.Get("/", items.search)
			r.Get("/{id}", items.get)
			r.Get("/{id}/sources", items.sources)
			r.Get("/{id}/quests", items.quests)
			r.Post("/shopping-route", items.shoppingRoute)
			r.Get("/{id}/raw", raw.rowFromTable("items", "id"))
		})
		r.Route("/spells", func(r chi.Router) {
			r.Get("/", spells.search)
			r.Post("/stat-deltas", spells.statDeltas)
			r.Post("/shopping-route", spells.shoppingRoute)
			r.Post("/owned-scrolls", spells.ownedScrolls)
			r.Get("/class/{classIndex}", spells.byClass)
			r.Get("/{id}", spells.get)
			r.Get("/{id}/items", spells.crossRefs)
			r.Get("/{id}/raw", raw.rowFromTable("spells_new", "id"))
		})
		// Spell Emote Customizer (Settings > Developer): edits the
		// client-visible chat emote text in spells_en.txt, backed by
		// structured overrides so they survive a server patch replacing
		// the file.
		r.Route("/emotes", func(r chi.Router) {
			r.Get("/status", emotesH.status)
			r.Get("/overrides", emotesH.list)
			r.Get("/diff", emotesH.diff)
			r.Get("/spell/{id}", emotesH.get)
			r.Put("/spell/{id}", emotesH.put)
			r.Delete("/spell/{id}", emotesH.revert)
			r.Post("/restore-defaults", emotesH.restoreDefaults)
			r.Post("/reapply", emotesH.reapply)
			r.Post("/ignore-external-change", emotesH.ignoreExternalChange)
			r.Get("/pending-import", emotesH.pendingImport)
			r.Post("/import-existing", emotesH.importExisting)
		})
		r.Post("/resist-check", resistCalc.check)
		r.Get("/resist-debuffs", resistCalc.debuffs)
		// Charm Pet Finder: lists a zone's charmable NPCs for a charm
		// class/spell, ranked by DPS, with level-cap warnings and land odds.
		r.Route("/charm", func(r chi.Router) {
			r.Get("/spells", charmH.spells)
			r.Get("/pets", charmH.pets)
		})
		// Bazaar Trader Tracker (developer-tab feature). Routes only exist when
		// the snapshot store opened successfully (user.db available).
		if traderStore != nil {
			r.Route("/trader", func(r chi.Router) {
				r.Get("/characters", traderH.characters)
				r.Get("/{char}/listings", traderH.listings)
				r.Get("/{char}/sessions", traderH.sessions)
				r.Get("/{char}/snapshots", traderH.snapshots)
				r.Delete("/{char}/snapshots/{ts}", traderH.deleteSnapshot)
				r.Post("/{char}/capture", traderH.capture)
			})
		}
		// Progression Recap: rolling-window level/AA/spell/skill journal plus
		// coin/totals snapshots. Routes only exist when the store opened
		// successfully (user.db available).
		if progressStore != nil {
			r.Route("/progress", func(r chi.Router) {
				r.Get("/recap", progressH.recap)
				r.Get("/events", progressH.events)
			})
		}
		r.Route("/models", func(r chi.Router) {
			r.Get("/resolve", modelsH.resolve)
			r.Get("/mesh/{archive}/{code}", modelsH.mesh)
			r.Get("/texture/{archive}/{name}", modelsH.texture)
			r.Get("/outfit/{archive}/{code}", modelsH.outfit)
			r.Get("/looks/{archive}/{code}", modelsH.looks)
			r.Get("/locate/{code}", modelsH.locate)
			r.Get("/attach/{archive}/{code}/{point}/{itemArchive}/{item}", modelsH.attach)
			r.Get("/items", modelsH.items)
			r.Get("/wearables", modelsH.wearables)
			r.Get("/people", modelsH.people)
			r.Get("/npc/{id}", modelsH.npc)
			r.Get("/illusions", modelsH.illusions)
			r.Get("/appearance/{name}", modelsH.appearance)
			r.Put("/appearance/{name}", modelsH.setAppearance)
		})
		r.Route("/maps", func(r chi.Router) {
			r.Get("/status", mapsH.status)
			r.Get("/zones", mapsH.list)
			r.Get("/zone/{zone}", mapsH.zone)
			r.Get("/zone/{zone}/geometry", mapsH.geometry)
			r.Get("/zone/{zone}/mesh", mapsH.mesh3D)
			r.Get("/zone/{zone}/texture/{name}", mapsH.texture3D)
			// User-authored markers (phase 4c). Live in user.db, not maps.db.
			r.Get("/annotations/export", mapsH.exportAnnotations)
			r.Get("/zone/{zone}/annotations", mapsH.listAnnotations)
			r.Post("/zone/{zone}/annotations", mapsH.createAnnotation)
			r.Put("/annotations/{id}", mapsH.updateAnnotation)
			r.Delete("/annotations/{id}", mapsH.deleteAnnotation)
			// In-game map export (phase 6): writes Zeal map_files.
			// A third-party .txt map pack the user installed themselves. Read
			// only, never bundled — see internal/mapfiles.
			r.Get("/external/status", mapsH.externalStatus)
			r.Get("/external/zone/{zone}", mapsH.externalGeometry)

			r.Get("/game-export/status", mapsH.gameMapStatus)
			r.Post("/game-export", mapsH.gameMapExport)
			r.Delete("/game-export", mapsH.gameMapRemove)
		})

		r.Route("/npcs", func(r chi.Router) {
			r.Get("/", npcs.search)
			r.Get("/{id}", npcs.get)
			r.Get("/{id}/spawns", npcs.spawns)
			r.Get("/{id}/patrol", npcs.patrols)
			r.Get("/{id}/loot", npcs.loot)
			r.Get("/{id}/merchant", npcs.merchant)
			r.Get("/{id}/faction", npcs.faction)
			r.Get("/{id}/spells", npcs.spells)
			r.Get("/{id}/raw", raw.rowFromTable("npc_types", "id"))
		})
		r.Route("/zones", func(r chi.Router) {
			r.Get("/", zones.search)
			r.Get("/expansions", zones.expansions)
			r.Get("/short/{name}", zones.getByShortName)
			r.Get("/short/{name}/npcs", zones.getNPCsByShortName)
			r.Get("/short/{name}/npc-locations", zones.getNPCLocations)
			r.Get("/short/{name}/npc-spawns", zones.getNPCSpawns)
			r.Get("/short/{name}/spawn-points", zones.getSpawnPoints)
			r.Get("/short/{name}/connections", zones.getConnections)
			r.Get("/short/{name}/ground-spawns", zones.getGroundSpawns)
			r.Get("/short/{name}/forage", zones.getForage)
			r.Get("/short/{name}/drops", zones.getDrops)
			r.Get("/{id}", zones.get)
			r.Get("/{id}/raw", raw.rowFromTable("zone", "id"))
		})
		r.Route("/recipes", func(r chi.Router) {
			r.Get("/", recipes.search)
			r.Get("/tradeskills", recipes.tradeskills)
			r.Get("/{id}", recipes.get)
			r.Get("/{id}/raw", raw.rowFromTable("tradeskill_recipe", "id"))
		})
		r.Route("/quests", func(r chi.Router) {
			r.Get("/", quests.search)
		})
		r.Route("/tradeskills", func(r chi.Router) {
			r.Get("/chance", tradeskillH.chance)
			r.Get("/{skillId}/modifiers", tradeskillH.modifiers)
			r.Get("/{skillId}/custom-recipes", tradeskillH.customRecipes)
			r.Post("/{skillId}/custom-recipes", tradeskillH.addCustomRecipe)
			r.Delete("/{skillId}/custom-recipes/{id}", tradeskillH.deleteCustomRecipe)
		})
		r.Route("/favorite-recipes", func(r chi.Router) {
			r.Get("/", favRecipes.list)
			r.Post("/", favRecipes.add)
			r.Delete("/{id}", favRecipes.del)
		})
		r.Route("/config", func(r chi.Router) {
			r.Get("/", cfg.get)
			r.Put("/", cfg.update)
			r.Post("/validate-eq-path", cfg.validateEQPath)
			r.Get("/eq-diagnostics", cfg.diagnostics)
			r.Post("/set-logging", cfg.setLogging)
			r.Post("/set-export-on-camp", cfg.setExportOnCamp)
			r.Get("/server-info", cfg.serverInfo)
			r.Get("/test-port", cfg.testPort)
		})
		r.Route("/setup", func(r chi.Router) {
			r.Post("/log-probe", cfg.logProbe)
		})
		r.Route("/characters", func(r chi.Router) {
			r.Get("/", charactersH.list)
			r.Post("/", charactersH.create)
			r.Get("/discover", charactersH.discover)
			r.Get("/macro-only", charactersH.macroOnly)
			r.Post("/visibility", charactersH.setVisibility)
			r.Delete("/{id}", charactersH.del)
			r.Get("/{id}/aas", charactersH.aas)
			r.Get("/{id}/tradeskills", charactersH.tradeskills)
			r.Get("/{id}/tradeskill-aa", charactersH.tradeskillAA)
			r.Get("/{id}/skillup-estimate", charactersH.skillupEstimate)
			r.Post("/{id}/tradeskill-plan", charactersH.tradeskillPlan)
			r.Get("/{id}/skills", skillsH.get)
			r.Get("/{id}/stat-snapshots", statSnapshotsH.list)
			r.Delete("/{id}/stat-snapshots/{snapID}", statSnapshotsH.del)
			r.Get("/{id}/spell-modifiers", charactersH.spellModifiers)
			r.Get("/{id}/spell-modifiers/mock-base", charactersH.mockBase)
			r.Post("/{id}/spell-modifiers/mock-resolve", charactersH.mockResolve)
			r.Get("/{id}/mock-loadouts", charactersH.listMockLoadouts)
			r.Post("/{id}/mock-loadouts", charactersH.createMockLoadout)
			r.Put("/{id}/mock-loadouts/{loadoutID}", charactersH.updateMockLoadout)
			r.Delete("/{id}/mock-loadouts/{loadoutID}", charactersH.deleteMockLoadout)
			r.Get("/{id}/ranges", charactersH.ranges)
			r.Get("/{id}/focus-upgrades", charactersH.focusUpgrades)
			r.Get("/{id}/equipped-stats", charactersH.equippedStats)
			r.Get("/{id}/instrument-mods", charactersH.instrumentMods)
			r.Post("/{id}/derived-stats", charactersH.derivedStats)
			r.Get("/{id}/upgrades", charactersH.upgrades)
			r.Get("/{id}/equipped-in-slots", charactersH.equippedInSlots)
			r.Get("/{id}/upgrades/overview", charactersH.upgradesOverview)
			r.Get("/{id}/upgrades/zone", charactersH.upgradesZone)
			r.Get("/{id}/upgrades/items", charactersH.upgradesItems)
			r.Get("/{id}/upgrade-weights", charactersH.upgradeWeights)
			r.Put("/{id}/upgrade-weights", charactersH.updateUpgradeWeights)
			r.Delete("/{id}/upgrade-weights", charactersH.resetUpgradeWeights)
			r.Get("/{id}/focus-options", charactersH.focusOptions)
			r.Get("/{id}/priority-focus", charactersH.priorityFocus)
			r.Put("/{id}/priority-focus", charactersH.updatePriorityFocus)
			r.Get("/{id}/raid-buffs", charactersH.raidBuffs)
			r.Put("/{id}/raid-buffs", charactersH.updateRaidBuffs)
			r.Get("/{id}/tasks", tasksH.list)
			r.Post("/{id}/tasks", tasksH.create)
			r.Put("/{id}/tasks/reorder", tasksH.reorder)
			r.Post("/{id}/tasks/import", tasksH.importTask)
			r.Put("/{id}/tasks/{taskID}", tasksH.update)
			r.Delete("/{id}/tasks/{taskID}", tasksH.del)
			r.Post("/{id}/tasks/{taskID}/subtasks", tasksH.createSubtask)
			r.Put("/{id}/tasks/{taskID}/subtasks/{subtaskID}", tasksH.updateSubtask)
			r.Delete("/{id}/tasks/{taskID}/subtasks/{subtaskID}", tasksH.deleteSubtask)
			r.Get("/{id}/spell-pass", spellPassH.list)
			r.Put("/{id}/spell-pass/{spellID}", spellPassH.add)
			r.Delete("/{id}/spell-pass/{spellID}", spellPassH.remove)
			r.Get("/{id}/wishlist", wishlistH.list)
			r.Post("/{id}/wishlist", wishlistH.add)
			r.Put("/{id}/wishlist/reorder", wishlistH.reorder)
			r.Put("/{id}/wishlist/slot-layout", wishlistH.updateSlotLayout)
			r.Delete("/{id}/wishlist/{entryID}", wishlistH.del)
			r.Patch("/{id}/wishlist/{entryID}", wishlistH.update)
			r.Get("/{id}/faction-wishlist", factionsH.listWishlist)
			r.Post("/{id}/faction-wishlist", factionsH.addWishlist)
			r.Delete("/{id}/faction-wishlist/{factionID}", factionsH.deleteWishlist)
		})
		r.Route("/quarm", func(r chi.Router) {
			r.Get("/client-status", quarmH.clientStatus)
		})
		r.Route("/eqw", func(r chi.Router) {
			r.Get("/status", eqwH.status)
		})
		r.Post("/sapi/synthesize", sapiH.synthesize)
		r.Route("/piper", func(r chi.Router) {
			r.Get("/status", piperH.status)
			r.Post("/synthesize", piperH.synthesize)
			r.Post("/clear-cache", piperH.clearCache)
		})
		r.Route("/kokoro", func(r chi.Router) {
			r.Get("/status", kokoroH.status)
			r.Post("/synthesize", kokoroH.synthesize)
			r.Post("/clear-cache", kokoroH.clearCache)
		})
		r.Route("/zeal", func(r chi.Router) {
			r.Get("/detect", zealH.detect)
			r.Get("/pipe-status", zealH.pipeStatus)
			r.Get("/settings", zealH.settings)
			r.Get("/inventory", zealH.inventory)
			r.Get("/spells", zealH.spellbook)
			r.Get("/all-inventories", zealH.allInventories)
			r.Get("/quarmy", zealH.quarmy)
			r.Get("/spellsets", zealH.spellsets)
			r.Put("/spellsets", zealH.updateSpellsets)
			r.Get("/spellsets/all", zealH.allSpellsets)
			r.Post("/spellsets/parse-file", zealH.parseSpellsetsFile)
			r.Get("/bandolier", zealH.bandolier)
			r.Put("/bandolier", zealH.updateBandolier)
			r.Get("/bandolier/all", zealH.allBandoliers)
			r.Get("/bandolier/slot-items", zealH.bandolierSlotItems)
			r.Get("/bandolier/bag", zealH.bandolierBag)
			r.Put("/bandolier/bag", zealH.updateBandolierBag)
			r.Post("/bandolier/parse-file", zealH.parseBandolierFile)
			r.Get("/macros", zealH.macros)
			r.Put("/macros", zealH.updateMacros)
			r.Get("/macros/all", zealH.allMacros)
			r.Get("/macro-commands", zealH.macroCommands)
			r.Post("/macros/parse-file", zealH.parseMacrosFile)
			r.Get("/keybinds/page10", zealH.page10Keybinds)
			r.Put("/keybinds/page10", zealH.updatePage10Keybinds)
			r.Get("/text-colors", zealH.textColors)
		})
		r.Route("/keys", func(r chi.Router) {
			r.Get("/", keysH.list)
			r.Get("/progress", keysH.progress)
		})
		// Per-character keyring tracker driven by /keys log parsing. Distinct
		// from /api/keys above, which handles the older multi-component
		// quest-key progression view.
		r.Route("/keyring", func(r chi.Router) {
			r.Get("/master", keyringH.listMaster)
			r.Get("/characters", keyringH.listCharacters)
			r.Get("/characters/{name}", keyringH.getCharacter)
		})
		// Planes of Power flagging tracker (developer-tab feature). The dataset
		// route always works; per-character routes need user.db (store != nil).
		r.Route("/popflags", func(r chi.Router) {
			r.Get("/dataset", popflagH.dataset)
			r.Get("/summary", popflagH.summary)
			r.Get("/export", popflagH.export)
			r.Get("/{character}", popflagH.get)
			r.Post("/{character}/seer/preview", popflagH.seerPreview)
			r.Post("/{character}/seer/scan", popflagH.seerScan)
			r.Post("/{character}/seer/commit", popflagH.seerCommit)
			r.Post("/{character}/popflags/preview", popflagH.popflagsPreview)
			r.Post("/{character}/popflags/scan", popflagH.popflagsScan)
			r.Post("/{character}/popflags/commit", popflagH.popflagsCommit)
			r.Post("/{character}/{flagID}", popflagH.setManual)
		})
		// Per-character loot/legacy lockout tracker driven by /sll log parsing.
		r.Route("/lockouts", func(r chi.Router) {
			r.Get("/characters", lockoutsH.listCharacters)
			r.Get("/characters/{name}", lockoutsH.getCharacter)
			r.Get("/zone/{shortName}", lockoutsH.getZoneLockouts)
		})
		// Per-character blocked-buff list (#blockbuff) editor + server sync.
		r.Route("/blockbuffs", func(r chi.Router) {
			r.Get("/", blockbuffH.get)
			r.Put("/", blockbuffH.put)
			r.Post("/adopt", blockbuffH.adopt)
		})
		r.Route("/raids", func(r chi.Router) {
			r.Get("/taxonomy", raidsH.taxonomy)
			r.Get("/roles", raidsH.listRoles)
			r.Post("/roles", raidsH.saveRole)
			r.Delete("/roles", raidsH.deleteRole)
			r.Post("/roles/provision", raidsH.provisionRoles)
			r.Get("/roster", raidsH.getRoster)
			r.Get("/snapshots", raidsH.listSnapshots)
			r.Post("/snapshots", raidsH.createSnapshot)
			r.Get("/snapshots/{id}", raidsH.getSnapshot)
			r.Patch("/snapshots/{id}", raidsH.renameSnapshot)
			r.Delete("/snapshots/{id}", raidsH.deleteSnapshot)
			r.Get("/encounters", raidsH.listEncounters)
			r.Get("/encounters/{id}", raidsH.getEncounter)
			r.Post("/encounters", raidsH.createEncounter)
			r.Put("/encounters/{id}", raidsH.updateEncounter)
			r.Delete("/encounters/{id}", raidsH.deleteEncounter)
			r.Get("/export", raidsH.exportPack)
			r.Get("/encounters/{id}/export", raidsH.exportEncounter)
			r.Post("/import/preview", raidsH.importPreview)
			r.Post("/import/commit", raidsH.importCommit)
			r.Post("/check", raidsH.checkComp)
		})
		r.Route("/backups", func(r chi.Router) {
			r.Get("/", backupH.list)
			r.Post("/", backupH.create)
			r.Post("/prune", backupH.prune)
			r.Get("/history", backupH.history)
			r.Post("/history/capture", backupH.captureHistory)
			r.Get("/history/{vid}", backupH.historyVersion)
			r.Post("/history/{vid}/restore", backupH.restoreVersion)
			r.Get("/{id}", backupH.get)
			r.Get("/{id}/files", backupH.files)
			r.Delete("/{id}", backupH.delete)
			r.Post("/{id}/restore", backupH.restore)
			r.Put("/{id}/lock", backupH.lock)
			r.Put("/{id}/unlock", backupH.unlock)
		})
		r.Route("/players", func(r chi.Router) {
			r.Get("/", playersH.list)
			r.Post("/clear", playersH.clear)
			r.Get("/{name}", playersH.get)
			r.Get("/{name}/history", playersH.history)
			r.Put("/{name}/note", playersH.upsertNote)
			r.Put("/{name}/manual", playersH.upsertManual)
			r.Delete("/{name}", playersH.delete)
		})
		r.Route("/chat", func(r chi.Router) {
			r.Get("/channels", chatH.channels)
			r.Get("/conversations", chatH.conversations)
			r.Get("/feed", chatH.feed)
			r.Get("/thread/{peer}", chatH.thread)
			r.Post("/clear", chatH.clear)
			r.Delete("/peer/{peer}", chatH.deletePeer)
		})
		r.Route("/loot", func(r chi.Router) {
			r.Get("/", lootH.list)
			r.Get("/meta", lootH.meta)
			r.Post("/clear", lootH.clear)
		})
		r.Route("/item-display", func(r chi.Router) {
			r.Get("/last", itemDisplayH.last)
			r.Post("/simulate", itemDisplayH.simulate)
			r.Post("/show", itemDisplayH.show)
			r.Post("/clear", itemDisplayH.clear)
		})
		r.Route("/kills", func(r chi.Router) {
			r.Get("/", killsH.list)
			r.Get("/meta", killsH.meta)
			r.Post("/clear", killsH.clear)
		})
		r.Route("/kill-counters", func(r chi.Router) {
			r.Get("/", killsH.counterState)
			r.Post("/", killsH.createCounter)
			r.Get("/presets", killsH.presets)
			r.Post("/presets/{key}/enable-rows", killsH.enablePresetRows)
			r.Put("/auto", killsH.setAutoSettings)
			r.Put("/{id}", killsH.updateCounter)
			r.Delete("/{id}", killsH.deleteCounter)
			r.Post("/{id}/action", killsH.action)
		})
		r.Route("/custom-overlays", func(r chi.Router) {
			r.Get("/", customOverlaysH.state)
			r.Post("/", customOverlaysH.create)
			r.Post("/test", customOverlaysH.test)
			r.Get("/templates", customOverlaysH.templates)
			r.Post("/import", customOverlaysH.importShare)
			r.Put("/{id}", customOverlaysH.update)
			r.Delete("/{id}", customOverlaysH.remove)
			r.Post("/{id}/action", customOverlaysH.action)
			r.Get("/{id}/export", customOverlaysH.export)
		})
		r.Route("/chat-windows", func(r chi.Router) {
			r.Get("/", chatWindowsH.state)
			r.Post("/", chatWindowsH.create)
			r.Post("/test", chatWindowsH.test)
			r.Post("/simulate-pipe", chatWindowsH.simulatePipe)
			r.Get("/export", chatWindowsH.export)
			r.Post("/import", chatWindowsH.importShare)
			r.Put("/{id}", chatWindowsH.update)
			r.Delete("/{id}", chatWindowsH.remove)
			r.Post("/{id}/action", chatWindowsH.action)
			r.Post("/{id}/suggest", chatWindowsH.suggest)
			r.Post("/{id}/pins/{seq}/dismiss", chatWindowsH.dismiss)
		})
		r.Route("/backfill", func(r chi.Router) {
			r.Get("/", backfillH.info)
			r.Post("/", backfillH.run)
			r.Post("/compress-archives", backfillH.compressArchives)
		})
		r.Route("/app", func(r chi.Router) {
			r.Post("/export", appBackupH.export)
			r.Post("/import/preview", appBackupH.importPreview)
			r.Post("/import", appBackupH.stageImport)
			r.Get("/import/pending", appBackupH.pendingStatus)
			r.Delete("/import", appBackupH.cancelImport)
			r.Post("/reset", appBackupH.stageReset)
			r.Get("/reset/pending", appBackupH.resetPending)
			r.Delete("/reset", appBackupH.cancelReset)
		})
		r.Route("/log", func(r chi.Router) {
			r.Get("/status", logH.status)
			r.Get("/info", logH.info)
			r.Get("/browse", logH.browse)
			r.Post("/cleanup", logH.cleanup)
			r.Post("/raw-feed", logH.rawFeed)
			r.Post("/export-debug", logH.exportDebug)
		})
		r.Route("/raidreplay", func(r chi.Router) {
			r.Get("/sessions", raidReplayH.sessions)
			r.Delete("/sessions", raidReplayH.deleteAll)
			r.Get("/sessions/{id}", raidReplayH.recording)
			r.Delete("/sessions/{id}", raidReplayH.deleteSession)
			r.Get("/nights", raidReplayH.nights)
			r.Get("/nights/{id}", raidReplayH.night)
			r.Delete("/nights/{id}", raidReplayH.deleteNight)
		})
		r.Route("/replay", func(r chi.Router) {
			r.Get("/files", replayH.files)
			r.Get("/info", replayH.info)
			r.Get("/status", replayH.status)
			r.Post("/start", replayH.start)
			r.Post("/pause", replayH.pause)
			r.Post("/resume", replayH.resume)
			r.Post("/stop", replayH.stop)
		})
		r.Route("/overlay", func(r chi.Router) {
			r.Get("/npc/target", overlayH.npcTarget)
			r.Get("/npc/distance", overlayH.npcDistance)
			r.Get("/npc/preview/{id}", overlayH.npcPreview)
			r.Get("/pet", overlayH.petState)
			r.Get("/regen", regenH.state)
			r.Get("/combat", combatH.state)
			r.Get("/threat", threatH.state)
			r.Delete("/threat/{name}", threatH.removeMob)
			r.Get("/raidthreat", raidThreatH.state)
			r.Delete("/raidthreat", raidThreatH.dismissAll)
			r.Delete("/raidthreat/{name}", raidThreatH.dismissMob)
			r.Get("/timers", timerH.state)
			r.Post("/timers/clear", timerH.clear)
			r.Post("/timers/clear-target", timerH.clearTarget)
			r.Post("/timers/custom", timerH.startCustom)
			r.Delete("/timers/{id}", timerH.remove)
			r.Get("/respawns", respawnH.state)
			r.Delete("/respawns", respawnH.clear)
			r.Put("/respawns/instance-mode", respawnH.setInstanceMode)
			r.Delete("/respawns/pins", respawnH.clearPins)
			r.Put("/respawns/{id}/pin", respawnH.setPin)
			r.Put("/respawns/{id}/label", respawnH.setPinLabel)
			r.Delete("/respawns/{id}", respawnH.remove)
		})
		r.Post("/threat/reset", threatH.reset)
		r.Route("/combat", func(r chi.Router) {
			r.Post("/reset", combatH.reset)
			r.Post("/end", combatH.end)
			r.Route("/history", func(r chi.Router) {
				r.Get("/", combatH.historyList)
				r.Delete("/", combatH.historyClear)
				r.Get("/facets", combatH.historyFacets)
				r.Get("/{id}", combatH.historyGet)
				r.Delete("/{id}", combatH.historyDelete)
			})
			r.Get("/deaths", combatH.deathsList)
			r.Delete("/deaths", combatH.deathsClear)
		})
		r.Route("/rolls", func(r chi.Router) {
			r.Get("/", rollsH.state)
			r.Delete("/", rollsH.clear)
			r.Put("/settings", rollsH.updateSettings)
			r.Route("/sessions/{id}", func(r chi.Router) {
				r.Post("/stop", rollsH.stop)
				r.Delete("/", rollsH.remove)
				r.Put("/item-name", rollsH.setItemName)
			})
		})
		r.Route("/factions", func(r chi.Router) {
			r.Get("/", factionsH.search)
			r.Get("/session", factionsH.session)
			r.Post("/session/reset", factionsH.resetSession)
		})
		r.Route("/sandbox", func(r chi.Router) {
			r.Get("/schema", sandboxH.schema)
			r.Post("/query", sandboxH.query)
			r.Route("/saved", func(r chi.Router) {
				r.Get("/", savedQueryH.list)
				r.Post("/", savedQueryH.create)
				r.Get("/export", savedQueryH.exportPack)
				r.Post("/import", savedQueryH.importPack)
				r.Put("/{id}", savedQueryH.update)
				r.Delete("/{id}", savedQueryH.delete)
			})
		})
		r.Route("/triggers", func(r chi.Router) {
			r.Get("/", triggerH.list)
			r.Post("/", triggerH.create)
			r.Delete("/", triggerH.clearAll)
			r.Put("/{id}", triggerH.update)
			r.Delete("/{id}", triggerH.del)
			r.Get("/history", triggerH.history)
			r.Post("/pattern/convert", triggerH.convertPattern)
			r.Post("/import", triggerH.importPack)
			r.Post("/import/preview", triggerH.importPreview)
			r.Post("/import/commit", triggerH.importCommit)
			r.Get("/export", triggerH.exportPack)
			r.Get("/action-templates", triggerH.listActionTemplates)
			r.Post("/action-templates", triggerH.createActionTemplate)
			r.Put("/action-templates/{id}", triggerH.updateActionTemplate)
			r.Delete("/action-templates/{id}", triggerH.deleteActionTemplate)
			r.Post("/bulk-actions", triggerH.bulkEditActions)
			r.Post("/reset-positions", triggerH.resetAllPositions)
			r.Get("/packs", triggerH.listBuiltinPacks)
			// Static /packs/updates is registered before the {name} wildcard
			// so a pack can never shadow it.
			r.Get("/packs/updates", triggerH.listPackUpdates)
			r.Get("/packs/{name}/diff", triggerH.packDiff)
			r.Post("/packs/{name}/update", triggerH.applyPackUpdate)
			r.Post("/packs/{name}", triggerH.installBuiltinPack)
			r.Delete("/packs/{name}", triggerH.removePack)
			r.Get("/categories", triggerH.listCategories)
			r.Post("/categories", triggerH.createCategory)
			// Reorder routes use POST on a static sub-path so a category named
			// "order" can't shadow them (vs. the PUT/{name} rename route).
			r.Post("/categories/order", triggerH.reorderCategories)
			r.Post("/order", triggerH.reorderTriggers)
			r.Put("/categories/{id}", triggerH.renameCategory)
			r.Delete("/categories/{id}", triggerH.deleteCategory)
			r.Get("/categories/{id}/export", triggerH.exportCategory)
			r.Post("/categories/{id}/split", triggerH.splitCategory)
			// Spell Emote Customizer integration: flags triggers linked to an
			// edited spell whose pattern may need updating — suggest/apply/
			// revert only, never an automatic bulk rewrite.
			r.Post("/emote-sync/suggestions", triggerH.emoteSyncSuggestions)
			r.Post("/emote-sync/apply", triggerH.emoteSyncApply)
			r.Post("/emote-sync/revert", triggerH.emoteSyncRevert)
			r.Get("/timer-groups", triggerH.listTimerGroups)
			r.Post("/timer-groups", triggerH.createTimerGroup)
			// Static /timer-groups/order is registered before the {id} wildcard
			// so a group can never shadow it (same reasoning as categories/order).
			r.Post("/timer-groups/order", triggerH.reorderTimerGroups)
			r.Put("/timer-groups/{id}", triggerH.renameTimerGroup)
			r.Delete("/timer-groups/{id}", triggerH.deleteTimerGroup)
			r.Post("/test-overlay", triggerH.testOverlay)
			r.Get("/test-overlay/active", triggerH.testOverlayActive)
			r.Post("/test-overlay/position", triggerH.testOverlayPosition)
			r.Post("/test-overlay/end", triggerH.testOverlayEnd)
			r.Post("/timer-alert-overlay", triggerH.fireTimerAlertOverlay)
			r.Post("/test", triggerH.test)
			r.Post("/test/stop", triggerH.testStop)
			r.Get("/test/status", triggerH.testStatus)
		})
	})

	// WebSocket endpoint — no Content-Type middleware (upgrade handles headers).
	r.Get("/ws", ws.Handler(hub))

	return r
}
