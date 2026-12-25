# PQ Companion — Features

## Phase 0 — Database Setup & Exploration ✅
- MySQL 8 Docker environment for EQEmu dump exploration
- Go CLI tool (`dbconvert`): MySQL dump → SQLite converter
  - `--from-dump` mode: parses `.sql` dump files directly, no MySQL required
  - `--from-mysql` mode: reads from a live MySQL connection
  - `--validate` / `--validate-only`: post-conversion data validation (row counts, FK integrity, spot checks)
  - Handles all MySQL→SQLite type mapping, index conversion, and data migration
  - Converts ~1.1 million rows in under 60 seconds
- Validation suite (`internal/converter/validate.go`, closes #55)
  - 14 core-table row-count checks — fails the build when a dump import drops a table
  - 10 referential-integrity checks across the loot, spawn, and NPC spell chains — warns on small orphan counts, escalates to error above 500 orphans per FK
  - Spot checks on classic-EQ records (`Cloth Cap`, `northkarana`, `Complete Healing`, `Minor Healing`) to catch partial imports that still hit row-count minimums
  - Exits non-zero on any error; unit-tested with in-memory SQLite
- `data-release` GitHub Actions workflow (`.github/workflows/data-release.yml`)
  - Manual dispatch (pick a specific dump from `sql/`) or auto-trigger on `sql/**` pushes
  - Converts, validates, uploads `quarm.db` to the `data-latest` prerelease (with `--clobber`), and archives a 30-day workflow artifact as a safety net
  - Both `ci.yml` (Go tests) and `release.yml` (Windows installer) pull `quarm.db` from that release
- Documented schema for all key tables (items, spells, NPCs, zones, loot, spawns) in `SCHEMA.md`
- Full pipeline documentation in `docs/db-pipeline.md` — local workflow, CI flow, bootstrap, idempotency guarantees, schema-diff procedure
- Go database layer (`internal/db`): typed read-only access to quarm.db
  - `Get` and `Search` functions for items, spells, NPCs, and zones
  - Paginated search results with total count
  - `ParseSpecialAbilities`: parses NPC caret-delimited special ability strings
  - All queries use parameterized statements; tested against real quarm.db

## Phase 1 — Go Backend API
- REST API: items, spells, NPCs, zones with search and filtering (`cmd/server`, `internal/api/`)
  - `GET /api/items?q=&limit=&offset=` / `GET /api/items/{id}`
  - `GET /api/spells?q=&limit=&offset=` / `GET /api/spells/{id}`
  - `GET /api/npcs?q=&limit=&offset=` / `GET /api/npcs/{id}`
  - `GET /api/zones?q=&limit=&offset=` / `GET /api/zones/{id}` / `GET /api/zones/short/{name}`
  - chi router, structured logging, 404/400 error responses, max 100 results per page
- WebSocket server for real-time event broadcasting to all connected clients (`internal/ws/`)
  - Hub pattern: register/unregister clients, buffered broadcast channel
  - `ws.Event{Type, Data}` JSON envelope — extensible for all future event types
  - Per-client read/write pumps with ping/pong keepalive (54 s interval, 60 s timeout)
  - Slow-client protection: lagging clients are dropped rather than blocking the broadcast
  - `GET /ws` endpoint integrated into chi router
  - `hub.Broadcast(event)` — call from any goroutine to push to all connected clients
  - `hub.ClientCount()` — current connection count
- YAML configuration system (`internal/config/`)
  - Config file at `~/.pq-companion/config.yaml` — created with defaults on first run
  - Fields: `eq_path` (EQ install dir), `character` (active char name), `server_addr` (listen addr)
  - `preferences`: `overlay_opacity` (0.0–1.0), `minimize_to_tray`, `parse_combat_log`
  - `config.Manager`: thread-safe `Get()` / `Update()` with automatic disk persistence
  - CLI `--addr` flag overrides `server_addr` from config when provided
  - `GET /api/config` — returns current configuration as JSON
  - `PUT /api/config` — replaces configuration and persists to disk

## Phase 2 — Electron + React Frontend

### Task 2.1 — Electron + React Project Setup ✅
- **electron-vite** build tool: unified dev/build pipeline for main, preload, and renderer processes
- **Electron 33** shell in `electron/main/index.ts`
  - `BrowserWindow` with `hiddenInset` title bar (macOS) and custom title bar (Windows)
  - `show: false` + `ready-to-show` to prevent white flash on launch
  - `nativeTheme.themeSource = 'dark'` — forces OS dark mode
  - Dev mode loads Vite dev server at `http://localhost:5173`; prod loads built `out/renderer/index.html`
  - External links opened with `shell.openExternal` (never in Electron itself)
- **Preload script** in `electron/preload/index.ts`
  - `contextBridge.exposeInMainWorld('electron', …)` — secure, typed API surface
  - Exposes: `versions` (node/chrome/electron) and `window` controls (minimize/maximize/close/isMaximized)
- **Go sidecar lifecycle** in main process
  - Production: spawns `resources/bin/pq-companion-server[.exe]` as a child process, pipes stdout/stderr to console
  - Dev: skips sidecar — backend is started separately with `go run ./cmd/server`
  - Sidecar killed gracefully on `before-quit` and `window-all-closed`
- **IPC handlers**: `window:minimize`, `window:maximize`, `window:close`, `window:is-maximized`
- **React 18** renderer in `frontend/src/`
  - Vite + TypeScript + `@vitejs/plugin-react`
  - `ElectronAPI` type declared globally in `frontend/src/types/electron.d.ts`
- **Tailwind CSS v4** via `@tailwindcss/vite` plugin
  - EQ-themed dark color palette defined in `@theme` block: `background`, `surface`, `border`, `primary` (gold), `muted`, semantic colors
  - Custom scrollbar, `user-select: none` base, `.drag-region` / `.no-drag` Electron drag utilities
- **electron-builder** config in `electron-builder.yml`
  - Mac: DMG (x64 + arm64); Windows: NSIS installer (x64)
  - Go sidecar bundled via `extraResources` into `resources/bin/`
  - GitHub Releases publish target (draft mode)
- TypeScript project references: `tsconfig.main.json`, `tsconfig.preload.json`, `tsconfig.renderer.json`

### Task 2.2 — App Layout & Navigation ✅
- **React Router v7** (`HashRouter`) wired up in `App.tsx` with nested routes under a shared `Layout`
- **`Layout` component** (`components/Layout.tsx`): full-height flex column — TitleBar + Sidebar + `<Outlet />`
- **`TitleBar` component** (`components/TitleBar.tsx`):
  - Full-width drag region (`-webkit-app-region: drag`) with EQ gold app name centered
  - macOS: 72px left inset to clear native traffic-light buttons; no custom controls
  - Windows/Linux: custom Minimize / Maximize / Close buttons (lucide-react icons) with hover states; Close highlights red on hover
  - Tracks maximized state via `window.electron.window.isMaximized()` IPC
- **`Sidebar` component** (`components/Sidebar.tsx`):
  - Fixed 192px width, surface background, border-right
  - "Database" section label at top
  - Nav links: Items (`Sword`), Spells (`Sparkles`), NPCs (`Skull`), Zones (`Map`) — all lucide-react icons
  - Active link highlighted in gold; hover state for inactive links
  - Settings link pinned at the bottom, separated by a border
  - All interactive elements marked `.no-drag` so clicks are not eaten by the drag region
- **Placeholder pages** (`pages/`): `ItemsPage`, `SpellsPage`, `NpcsPage`, `ZonesPage`, `SettingsPage` — each shows an icon + label + "coming in task X.X" note
- Root route (`/`) redirects to `/items`
- `lucide-react` added as a dependency

### Task 2.3 — Database Explorer: Items ✅
- **`types/item.ts`** — TypeScript `Item` type mirroring Go backend struct; `SearchResult<T>` generic
- **`services/api.ts`** — typed fetch client: `searchItems(q, limit, offset, baneBody?)`, `getItem(id)`
- **`lib/itemHelpers.ts`** — EverQuest bitmask/label decoders:
  - `slotsLabel` — decodes `slots` bitmask into slot names (Charm, Head, Primary, etc.)
  - `classesLabel` — decodes `classes` bitmask into class names; "All" when all bits set
  - `racesLabel` — decodes `races` bitmask into race names; "All" when all bits set
  - `itemTypeLabel` — maps `item_type` int to weapon/armor/misc label
  - `effectiveItemTypeLabel` — resolves display label using `item_class` first (Container/Book overrides) then `item_type`
  - `isLoreItem` — detects lore (unique) items via EQ's `*`-prefixed lore string convention
  - `sizeLabel`, `weightLabel`, `priceLabel` (copper → pp/gp/sp/cp)
  - `baneBodyLabel` — maps `bane_body` int to body type name (Humanoid, Undead, Dragon, etc.)
  - `BANE_BODY_OPTIONS` — sorted option list for bane body type filter dropdown
- **`pages/ItemsPage.tsx`** — split-pane layout:
  - **Left pane (288px)**: debounced search input, bane body type filter dropdown, result count, scrollable list showing name + item type + req level; selected item highlighted with gold left-border accent
  - **Detail panel (right)**: full item data in labeled sections — Combat (DMG/DLY/Range/AC), Bane Damage (Bane Damage/Bane vs Body/Bane vs Race, shown only when present), Stats (HP/Mana/STR/STA/AGI/DEX/WIS/INT/CHA), Resists (MR/CR/DR/FR/PR), Effects (Click/Proc/Worn/Focus), Restrictions (Req/Rec level, Slots, Classes, Races), Info (Weight, Size, Stack, Bag info, Price, Item ID)
  - Flags rendered as pill badges: MAGIC, LORE, NO DROP, NO RENT
  - Sections only rendered when they have non-zero values
  - Initial load fetches all items (empty query); debounced at 300ms
- **Backend `GET /api/items?bane_body=N`** — optional filter; when N > 0 restricts results to items with `banedmgbody = N`; `bane_amt`, `bane_body`, `bane_race` fields exposed on all item responses
- **Item Sources** (closes #78):
  - **Backend `GET /api/items/{id}/sources`** — returns `{ drops: [...], merchants: [...] }` with NPC `id`, `name`, and `zone_name` for each source; joins `lootdrop_entries → loottable_entries → npc_types` for drops and `merchantlist → npc_types` for merchants; zone resolved via `spawnentry → spawngroup → spawn2 → zone`; capped at 50 results per source type
  - **`types/item.ts`** — added `ItemSourceNPC` and `ItemSources` TypeScript types
  - **`services/api.ts`** — added `getItemSources(id)` fetch wrapper
  - **`pages/ItemsPage.tsx`** — "Item Sources" section in detail panel showing "Dropped by" and "Sold by" sub-groups; each NPC name is a clickable link that navigates to `/npcs?select=<id>`; zone name shown alongside NPC; section only rendered when at least one source exists

### Task 2.4 — Database Explorer: Spells ✅
- **`types/spell.ts`** — TypeScript `Spell` type mirroring Go backend struct (timing, duration, effects, class levels)
- **`services/api.ts`** — added `searchSpells(q, limit, offset)` and `getSpell(id)` typed fetch wrappers
- **`lib/spellHelpers.ts`** — EverQuest spell data decoders:
  - `castableClasses(classLevels)` — returns `{abbr, full, level}` for each class that can cast the spell (255 = cannot cast)
  - `castableClassesShort` — compact list of first 4 castable classes for list row subtitles
  - `resistLabel` — maps resist type int to name (Magic, Fire, Cold, Poison, Disease, Chromatic, etc.)
  - `targetLabel` — maps target type int to description (Self, Single, Targeted AE, PB AE, Caster Group, etc.)
  - `skillLabel` — maps skill ID to school/skill name (Abjuration, Alteration, Conjuration, Divination, Evocation, Discipline, Bard instruments, etc.); corrected ID mapping to match actual spells_new DB values
  - `msLabel` — converts milliseconds to `"2.5s"` / `"Instant"` display strings
  - `durationLabel` / `durationScales` / `ticksToTime` — converts buff_duration ticks + formula to human-readable string (1 tick = 6s); distinguishes fixed vs. level-scaling durations
  - `effectLabel` — maps spell effect IDs to readable names (160+ effects mapped)
  - `effectDescription(id, base, buffduration)` — human-readable effect descriptions: regen effects show "Increase Mana/HP by N per tick (total T)", stat buffs show "+N STR" etc.; zero-value stat slots filtered out
  - `zoneTypeLabel` — maps zone_type int to restriction string (Outdoor, Indoor, Outdoor & Underground, City); empty for unrestricted (0)
- **`pages/SpellsPage.tsx`** — split-pane layout matching Item Explorer:
  - **Left pane (288px)**: debounced search input, result count, scrollable list showing name + castable classes with levels + mana cost; selected spell highlighted with gold left-border accent; blank-name spell IDs filtered out
  - **Detail panel (right)**: spell data in labeled sections — Casting (skill school, mana, cast/recast/recovery time, duration labeled "Max Duration" for scaling spells), Targeting (target type, resist type, range, AoE range, Zone Type when restricted), Classes (full class names with required level), Effects (human-readable descriptions per slot), Messages (cast_on_you, cast_on_other, spell_fades flavor text), Taught by (clickable links to scroll items that teach this spell), Items with this effect (clickable links to click/worn/proc/focus items grouped by effect type), Info (Spell ID)
  - Flags rendered as pill badges: DISCIPLINE, NO DISPELL
  - Sections only rendered when they have relevant data

### Task 2.5 — Database Explorer: NPCs ✅
- **`types/npc.ts`** — TypeScript `NPC` type mirroring Go backend struct (combat, attributes, resists, behavior, special abilities)
- **`services/api.ts`** — added `searchNPCs(q, limit, offset)` and `getNPC(id)` typed fetch wrappers
- **`lib/npcHelpers.ts`** — EverQuest NPC data decoders:
  - `npcDisplayName(npc)` — combines name + last_name, converting EQEmu underscores to spaces
  - `className(classId)` — maps NPC class IDs 1–16 to full class names (Warrior → Berserker)
  - `raceName(raceId)` — maps race IDs to names (Human, Barbarian, Iksar, Skeleton, Dragon, etc.); display now uses `race_name` resolved via SQL JOIN to `races` table, covering all race IDs (e.g. 202 = Grimling) without a hard-coded lookup (fixes #27)
  - `bodyTypeName(bodyType)` — maps body type codes to labels (Humanoid, Undead, Magical, Invulnerable, etc.)
  - `parseSpecialAbilities(raw)` — parses caret-delimited `code,value^…` string into `{code, value, name}` objects; filters out disabled abilities (value = 0)
- **`pages/NpcsPage.tsx`** — split-pane layout matching Item/Spell Explorer:
  - **Left pane (288px)**: debounced search input, result count, scrollable list showing formatted name + level + class; selected NPC highlighted with gold left-border accent
  - **Detail panel (right)**: NPC data in labeled sections — Combat (HP/Mana/Damage range/Attacks/AC), Attributes (STR/STA/DEX/AGI/INT/WIS/CHA, omitted when all zero), Resists (MR/CR/DR/FR/PR, omitted when all zero), Special Abilities (parsed as pill badges), Behavior (Aggro Radius/Run Speed/Size), Info (NPC ID/Loot Table/Merchant/Spells/Faction IDs, Exp%, Spell/Heal Scale), Faction (primary faction name + per-faction kill hits with color-coded +/- values)
  - Flags rendered as pill badges: RAID TARGET, RARE SPAWN
  - Sections only rendered when they have non-zero values

### Task 2.6 — Database Explorer: Zones ✅
- **`types/zone.ts`** — TypeScript `Zone` type mirroring Go backend struct
- **`services/api.ts`** — added `searchZones(q, limit, offset)`, `getZone(id)`, `getNPCsByZone(shortName, limit, offset)`
- **Backend: `GetNPCsByZone`** (`internal/db/queries.go`) — follows spawn chain via UNION subquery: `spawn2→spawnentry→npc_types` (group spawns) UNION direct `spawn2.spawngroupID = npc_types.id` (solo spawns); returns paginated, deduplicated NPC list ordered by name
- **Backend: `GET /api/zones/short/{name}/npcs`** — new endpoint returning zone residents (up to 200 per page)
- **`pages/ZonesPage.tsx`** — split-pane layout matching other explorers:
  - **Left pane (288px)**: debounced search by long name, result count, list showing long name + short name + min level; selected zone highlighted with gold left-border accent
  - **Detail panel (right)**: two sections — Zone Info (Zone ID, min level, safe coordinates, note) and Residents (NPC list loaded on zone selection)
  - **NPC Resident list**: scrollable list showing NPC display name, class, level, and HP; fetched per-zone on demand; shows "Showing X of Y" when truncated; graceful empty-state for zones with no spawn data
- **Issue #30 — Zone attributes** (`outdoor`, `hotzone`, `can_levitate`, `can_bind`, `exp_mod`, `expansion`):
  - **Backend `models.go`** — added six fields to `Zone` struct
  - **Backend `queries.go`** — extended `zoneColumns` and `scanZone` to select `castoutdoor`, `hotzone`, `canlevitate`, `canbind`, `zone_exp_multiplier`, `expansion`
  - **`types/zone.ts`** — added matching fields to the TypeScript `Zone` interface
  - **`pages/ZonesPage.tsx`** — new **Quick Facts** section in the detail panel: Expansion name, XP Modifier %, Outdoor, Hotzone, Levitation, and Binding (with human-readable labels)
- **Issue #31 — Succor Point label** (`pages/ZonesPage.tsx`): renamed "Safe Point" to "Succor Point" and reformatted coordinates to `Y: ..., X: ..., Z: ...` to match EverQuest/YAQDS conventions
- **Issue #32 — Zone level range** (`models.go`, `queries.go`, `types/zone.ts`, `pages/ZonesPage.tsx`): added `npc_level_min`/`npc_level_max` fields derived via correlated subqueries (spawnentry→npc_types per zone); displayed as "Level Range: 1–66" in the Zone Info section and as "Lv 1–66" in the search list subtitle
- **Issue #63 — ZEM/XP modifier NaN% fix** (`queries.go`, `pages/ZonesPage.tsx`): added `COALESCE(z.zone_exp_multiplier, 1.0)` to the SQL query so NULL DB values default to 1.0; added NaN/undefined guard in `expModLabel` (returns `—` for non-finite values); replaced raw `Math.round` in the detail-panel header ZEM badge with `expModLabel`; wrapped the search-list ZEM badge with `isFinite()` check
- **Issue #64 — Hotzone flag field mapping verification** (`queries_test.go`): extended `TestGetZoneByShortName` with explicit assertions on `Hotzone`, `Outdoor`, and `ExpMod` fields to guard against scanZone column misalignment; verified the hotzone integer (0/1) round-trips correctly from SQLite through the Go API to the `zone.hotzone ? 'Yes' : 'No'` display in the detail panel
- **Issue #33 — Zone detail tabs** (connected zones, drops, ground spawns, foraged items, NPC spawns):
  - **Backend models** (`internal/db/models.go`): added `ZoneConnection`, `ZoneGroundSpawn`, `ZoneForageItem`, `ZoneDropItem` structs
  - **Backend queries** (`internal/db/queries.go`): added `GetZoneConnections` (zone_points→zone join, distinct by target zone), `GetZoneGroundSpawns` (ground_spawns by zoneidnumber), `GetZoneForage` (forage table by zoneidnumber), `GetZoneDrops` (aggregate loot from all NPC spawns in zone, capped at 500)
  - **Backend API** (`internal/api/zones.go`): added `getConnections`, `getGroundSpawns`, `getForage`, `getDrops` handlers
  - **Router** (`internal/api/router.go`): registered four new routes under `/api/zones/short/{name}/`
  - **Frontend types** (`types/zone.ts`): added `ZoneConnection`, `ZoneGroundSpawn`, `ZoneForageItem`, `ZoneDropItem` interfaces
  - **Frontend API** (`services/api.ts`): added `getZoneConnections`, `getZoneGroundSpawns`, `getZoneForage`, `getZoneDrops` functions
  - **`pages/ZonesPage.tsx`**: converted detail panel to tabbed layout (Overview, NPCs, Connected Zones, Drops, Ground Spawns, Forage); each tab lazy-loads its data on first view; connected zones and NPC rows are clickable links; drops and items navigate to their detail pages; respawn timers formatted as minutes/seconds

### Task 2.7 — Global Search ✅
- **`GET /api/search?q=&limit=`** — new backend endpoint; runs all four searches (items, spells, NPCs, zones) in parallel via goroutines and returns a single grouped response (`internal/api/search.go`)
- **`GlobalSearch` component** (`components/GlobalSearch.tsx`): full-screen modal overlay triggered by `Cmd+K` / `Ctrl+K` from anywhere in the app
  - Debounced search input (300ms); shows spinner while loading
  - Results grouped by category (Items, Spells, NPCs, Zones) with section headers and type icons
  - Each result shows name + contextual subtitle (item type/level, castable classes, NPC level/class, zone short name)
  - Keyboard navigation: `↑`/`↓` to move, `↵` to open, `Esc` to close; click outside to dismiss
  - Navigates to the correct explorer page (`/items`, `/spells`, `/npcs`, `/zones`) with `?select=ID` query param
- **Sidebar search hint** (`components/Sidebar.tsx`): `⌘K` shortcut pill shown above the nav links for discoverability
- **Pre-select via URL** (`?select=ID`): all four explorer pages read the `select` query param and fetch the record by ID; the `useEffect` depends on `searchParams` so it re-runs whenever the URL param changes — this ensures global search results are correctly selected even when the user is already on the target page (e.g. clicking a spell scroll from the Items page while already browsing items); param is cleared from the URL after selection (closes #5)

## Phase 3 — Zeal Integration & Backup Manager

### Task 3.1 — Zeal Export Reader ✅
- **`internal/zeal/` package** — parses and watches Zeal export files:
  - `ParseInventory(path, character)` — reads tab-delimited `<CharName>_pq.proj-Inventory.txt`; header row skipped; columns: Location, Name, ID, Count, Slots; returns `*Inventory` with `[]InventoryEntry`
  - `ParseSpellbook(path, character)` — reads `<CharName>_pq.proj-Spells.txt`; handles three formats: bare ID, `slot\tID`, or `ID\tName`; deduplicates spell IDs; returns `*Spellbook` with `[]int` spell IDs
  - `InventoryPath(eqPath, character)` / `SpellbookPath(eqPath, character)` — construct Zeal export file paths (`<CharName>_pq.proj-{Inventory,Spells}.txt`)
  - `Watcher` — polls both files every 5 seconds; re-parses on modification time change; caches latest inventory and spellbook in memory; broadcasts `zeal:inventory` and `zeal:spellbook` WebSocket events on update; gracefully skips when `eq_path` or `character` are not yet configured
- **API endpoints**:
  - `GET /api/zeal/inventory` — returns `{"inventory": {...}}` or `{"inventory": null}` if not yet available
  - `GET /api/zeal/spells` — returns `{"spellbook": {...}}` or `{"spellbook": null}`
- **Frontend — Inventory page** (`pages/InventoryPage.tsx`):
  - "Inventory" link added to sidebar under a "Zeal" section with `Package` icon
  - Header bar showing character name, item count, export timestamp, and Refresh button
  - Left pane (288px): equipped items sorted by canonical slot order (Charm → Feet), Bank items, Cursor
  - Right pane: bags (General 1–8) with sub-items indented; shows bag name when available
  - "Not configured" empty state with setup instructions and link to Settings
  - Hover "look up" button on each item navigates to `/items?select=<id>` to pre-select in Item Explorer
- **WebSocket events**: `zeal:inventory` and `zeal:spellbook` broadcast to all connected clients when export files are updated on disk
- **Tests** (`internal/zeal/reader_test.go`): 11 table-driven tests covering inventory parsing, no-header files, empty files, missing files, three spellbook formats, deduplication, path helpers, and ModTime

### Task 3.2 — Spell Checklist UI ✅
- **Backend: `GetSpellsByClass(classIndex, limit, offset)`** (`internal/db/queries.go`) — returns all spells castable by a given class (0-based: 0=Warrior … 14=Beastlord), ordered by that class's required level then spell ID; filters out empty-name spells; parameterized query (column number validated in Go before use)
- **Backend: `GET /api/spells/class/{classIndex}`** (`internal/api/spells.go`) — new endpoint; limit defaults to 500, capped at 1000; validates classIndex is 0–14
- **`services/api.ts`** — added `getSpellsByClass(classIndex, limit, offset)` typed fetch wrapper
- **`pages/SpellChecklistPage.tsx`** — full spell checklist UI:
  - **Class selector**: dropdown for all 15 EQ classes (WAR–BST); selection persisted to `localStorage`; defaults to Enchanter
  - **Filter tabs**: All / Known / Missing — instantly filters the list without re-fetching
  - **Stats bar**: shows `X / Y known` when spellbook is loaded, or `Y spells` when no export is available
  - **Spellbook status banner**: green checkmark + character name + export timestamp when Zeal spellbook is loaded; amber warning with link to Settings when no export is found
  - **Spell list**: flat scrollable list ordered by class level (ascending); each row shows — known indicator (filled circle in gold vs. empty circle in gray), spell name (clickable), level badge, mana cost
  - Clicking any row opens an inline modal popup with full spell details (casting, targeting, classes, effects, messages); modal has an "Explorer" button to navigate to `/spells?select={id}` and a close button; backdrop click also closes the modal
  - Loading and error states with retry button
  - Empty states per filter ("All spells known!", "No known spells", "No spells for this class")
- **Sidebar** (`components/Sidebar.tsx`) — "Spell Checklist" added to the Zeal nav section with `BookOpen` icon
- **`App.tsx`** — `/spell-checklist` route wired up

### Task 3.3 — Inventory Tracker (Multi-Character + Search) ✅
- **`internal/zeal/scanner.go`** — `ScanAllInventories(eqPath)`: globs `*_pq.proj-Inventory.txt`, parses each file, strips SharedBank entries from per-character inventories, and returns the SharedBank from the most-recently-modified export (deduplicated by taking the newest copy only)
- **`internal/zeal/models.go`** — `AllInventoriesResponse{Configured, Characters, SharedBank}` — `Configured` distinguishes "EQ path not set" from "no exports found yet"
- **`internal/zeal/watcher.go`** — `AllInventories()` method: uses `cfgMgr` to get EQ path, calls `ScanAllInventories`, and returns a ready-to-encode response
- **`GET /api/zeal/all-inventories`** — new endpoint; on-demand scan of all exports; returns `{configured, characters[], shared_bank[]}`
- **Frontend — Inventory Tracker page** (`pages/InventoryTrackerPage.tsx`) at `/inventory-tracker`:
  - **Character tabs**: All · one tab per discovered character (shows item count); tab selection persists within the session; selecting a tab that no longer exists after refresh resets to All
  - **Search bar**: debounce-free text filter in the header; filters by item name across the active scope (case-insensitive substring); X button to clear
  - **Sections**: Equipped (sorted by canonical slot order), Bags (grouped by bag number per character; bag name shown in sub-header when available), Bank, Shared Bank (always shown once regardless of selected character)
  - **Character badges**: shown on each item row in "All" mode when more than one character is present
  - **Empty state after search**: "No items matching …" message when all sections are empty after filtering
  - **Not-configured / no-exports states**: separate messages with setup guidance and a "Check Again" refresh button
  - Hover "look up" button on each item row navigates to `/items?select={id}`
- **Sidebar**: "Inventory" entry renamed to "Inventory Tracker" pointing at `/inventory-tracker`; old `/inventory` route kept but removed from sidebar

### Task 3.4 — Key Tracker ✅
- **`internal/keys/keys.go`** — static key definitions (no DB needed). Each `KeyDef` has an ID, name, description, ordered `[]Component{ItemID, ItemName, Notes}`, and an optional `FinalItem *Component` representing the assembled key. Item IDs are canonical; names are for display only. Ships with the following keys: Veeshan's Peak, Sleeper's Tomb, Old Sebilis, Howling Stones (Charasis), Grieg's End, Grimling Forest Shackle Pens, Katta Castellum, Arx Seru, Temple of Ssraeshza (Ring of the Shissar — 4 components, FinalItem `Ring of the Shissar` 19719), and Vex Thal (Scepter of Shadows — 13 components incl. all 10 Lucid Shards, Shadowed Scepter Frame, A Planes Rift, A Glowing Orb of Luclinite; FinalItem `The Scepter of Shadows` 22198).
- **`GET /api/keys`** — returns all key definitions as `{"keys": [...]}`. Each key may include a `final_item` field.
- **`GET /api/keys/progress`** — cross-references all character inventories (via `AllInventories`) against each key's component item IDs. Response: `{configured, keys[{key_id, characters[{character, has_export, components[{item_id, item_name, have, shared_bank}], final_item?{item_id, item_name, have, shared_bank}}]}]}`. `have` is true if the item is in that character's equipped/bag/bank slots. `shared_bank` is true when the only copy is in the Shared Bank (available to all characters, deduplicated). `final_item` is populated only when the key defines an assembled-key item, and a character holding it is treated as fully keyed.
- **`types/keys.ts`** — TypeScript types mirroring all Go response structs (`KeyDef.final_item?`, `CharacterKeyProgress.final_item?`).
- **`services/api.ts`** — `getKeys()` and `getKeysProgress()` typed fetch wrappers.
- **`pages/KeyTrackerPage.tsx`** — Key Tracker page at `/key-tracker`:
  - **Header bar**: Key Tracker title and Refresh button.
  - **Filter tabs**: All / In Progress / Complete — filters the key card list by aggregate progress across all characters. Holding the `final_item` short-circuits the per-component count and counts as "complete".
  - **Key cards**: expandable accordion cards; collapsed state shows key name and a progress bar (`X / Y components` aggregated across all characters). Complete keys render with a green border.
  - **Component table** (expanded): when the key defines a `final_item`, an "Assembled Key" header row is rendered above the component rows with distinct styling and a green badge. Component rows show a green checkmark (character has the item), `SB` gold badge (only in shared bank), faded checkmark (covered transitively by the assembled key in this character's inventory), or empty circle (missing). Component notes shown as muted subtitle text.
  - Empty states for each filter tab; not-configured state with link to Settings; no-exports state per key.
- **Sidebar**: "Key Tracker" added to the Zeal nav section with `KeyRound` icon.

### Task 3.5 — Config Backup Manager (Backend) ✅
- **`internal/backup/` package** — backup creation, storage, and restoration:
  - `models.go` — `Backup{ID, Name, Notes, CreatedAt, SizeBytes, FileCount}`; `ErrNotFound` sentinel
  - `store.go` — `Store`: opens/creates `~/.pq-companion/user.db` (first feature to use user.db); `CREATE TABLE IF NOT EXISTS backups` migration; `Insert`, `List` (newest-first), `Get`, `Delete`
  - `manager.go` — `Manager`: `NewManager` (uses `~/.pq-companion/`) and `NewManagerAt` (custom base dir for tests); `Create(name, notes)` — globs all `*.ini` files in `eq_path`, creates a deflate zip in `~/.pq-companion/backups/<id>.zip`, inserts DB record; `Delete(id)` — removes zip + record; `Restore(id)` — extracts zip back to `eq_path` with path-traversal guard; `List`/`Get` — thin wrappers over Store
  - Backup IDs are 8-byte cryptographic random hex strings
  - Errors: `eq_path` not configured, no `*.ini` files found, not-found sentinel wraps correctly through handler layer
- **API endpoints** (`internal/api/backup.go`):
  - `GET /api/backups` — list all backups newest-first
  - `POST /api/backups` — create backup; body `{"name":"…","notes":"…"}`; returns 201 + Backup JSON
  - `GET /api/backups/{id}` — get single backup
  - `DELETE /api/backups/{id}` — delete backup (zip + record); returns 204
  - `POST /api/backups/{id}/restore` — restore backup to EQ directory
- **CORS** updated to allow `POST` and `DELETE` methods (previously `GET, PUT` only)
- **Tests** (`internal/backup/backup_test.go`): 10 table-driven tests covering store open/migrate idempotency, CRUD, newest-first ordering, manager create/list, create with no eq_path, create with no ini files, delete, delete-not-found, restore, restore-not-found

### Task 3.6 — Config Backup Manager (UI) ✅
- **`types/backup.ts`** — `Backup{id, name, notes, created_at, size_bytes, file_count}` and `BackupsResponse`
- **`services/api.ts`** — added `post<T>` and `del` fetch helpers; `listBackups`, `createBackup(name, notes)`, `deleteBackup(id)`, `restoreBackup(id)`
- **`pages/BackupManagerPage.tsx`** — full backup manager UI at `/backup-manager`:
  - **Header bar**: "Config Backup Manager" title (HardDrive icon), Refresh button, "New Backup" toggle button (gold when creating)
  - **Info banner**: explains what gets backed up (`*.ini` files) and where backups are stored
  - **Create form** (inline, toggled): name input (required, auto-focused), notes input (optional), Create Backup / Cancel buttons; loading state with spinner; error display
  - **Backup cards**: archive icon, name, truncated notes, formatted date/time, file count badge, size (B/KB/MB), Restore + Delete action buttons
  - **Inline delete confirmation**: "Delete this backup permanently?" with Delete/Cancel — avoids accidental deletion
  - **Inline restore confirmation**: "Overwrite current EQ config files with this backup?" with Restore/Cancel
  - **Restored feedback**: card border turns green + "Restored" checkmark for 3 seconds after successful restore
  - **Empty state**: archive icon + "No backups yet" + "Create your first backup" button + Settings link
  - **Error states**: per-card error display for failed delete/restore operations; full-page error with Retry for load failure
- **Sidebar**: "Backup Manager" added to the Zeal nav section with `HardDrive` icon
- **`App.tsx`**: `/backup-manager` route wired up

## Phase 4 — Log Parsing & NPC Info Overlay

### Task 4.1 — Log File Tailer ✅
- **`internal/logparser/` package** — real-time EQ log file tailer and event parser:
  - `models.go` — typed `LogEvent` struct with `EventType` constants: `log:zone`, `log:combat_hit`, `log:combat_miss`, `log:spell_cast`, `log:spell_interrupt`, `log:spell_resist`, `log:spell_fade`, `log:spell_fade_from`, `log:death`; per-type data structs (`ZoneData`, `CombatHitData`, `CombatMissData`, `SpellCastData`, `SpellInterruptData`, `SpellResistData`, `SpellFadeData`, `SpellFadeFromData`, `DeathData`)
  - `parser.go` — `ParseLine(line string) (LogEvent, bool)` regex-based classifier:
    - Timestamp: `[Mon Jan _2 15:04:05 2006]` layout; handles space-padded single-digit days (ctime format)
    - Zone change: `"You have entered <ZoneName>."`
    - Spell begin casting: `"You begin casting <SpellName>."`
    - Spell interrupted: generic `"Your spell is interrupted."` and named `"Your <SpellName> spell is interrupted."`
    - Spell resist: `"Your target resisted the <SpellName> spell."`
    - Spell fade: `"Your <SpellName> spell has worn off."`
    - Spell fade from target: `"<SpellName> effect fades from <Name>."` → `EventSpellFadeFrom` with `SpellName` and `TargetName`
    - Combat hit (player→NPC): `"You <verb> <target> for <N> points of damage."` — extracts actor, verb, target, damage
    - Combat hit (NPC→player): `"<Actor> <verb>s you for <N> points of damage."` — extracts actor, conjugated verb, damage
    - Combat miss (player→NPC): `"You try to <verb> <target>, but miss!"`
    - Combat miss (NPC→player): `"<Actor> tries to <verb> you, but misses!"`
    - Player defense (dodge/parry/riposte/block): `"You <type> <actor>'s attack!"`
    - Death: `"You have been slain by <SlainBy>."`
    - Unrecognised lines return `(zero, false)` — not emitted
  - `tailer.go` — `Tailer` struct; polls the log file every 250ms:
    - File path: `<EQ_DIR>/Logs/eqlog_<CharName>_pq.proj.txt`
    - Seeks to end of file on first open (no historical replay)
    - Reads newly-appended bytes via `ReadAt` from tracked offset; handles partial lines across polls with a remainder buffer
    - Reacts to config changes: when `eq_path` or `character` changes, closes old handle and re-aims at the new path
    - Respects `preferences.parse_combat_log` config flag (stops polling when disabled)
    - Max 1 MiB read per tick to prevent blocking on large catch-up
    - Handles file truncation (re-seeks to 0) and missing file (skips silently until it appears)
    - Events dispatched to a caller-supplied `handler func(LogEvent)` outside the mutex
    - `Status()` returns `{enabled, file_path, file_exists, tailing, offset}` snapshot
  - `parser_test.go` — 28 table-driven tests covering all event types, both timestamp padding styles, unrecognised messages, and edge cases
- **`GET /api/log/status`** — returns the current tailer state: enabled, file path, file_exists, tailing, current offset
- **`cmd/server/main.go`** — tailer created and started at boot; handler logs events at debug level (Task 4.2 will wire it to `hub.Broadcast`)

### Task 4.2 — Event Broadcasting via WebSocket ✅
- **Backend wiring** (`cmd/server/main.go`) — tailer handler now calls `hub.Broadcast(ws.Event{Type: string(ev.Type), Data: ev})` for every parsed log event; all connected WebSocket clients receive log events in real time
- **`hooks/useWebSocket.ts`** — singleton WebSocket hook shared across all consumers:
  - One connection per app lifetime; auto-reconnects every 2 s on drop
  - `useWebSocket(onMessage?)` — returns `WsReadyState` ('connecting' | 'open' | 'closed'); callback is stable via ref (no need to memoize at call site)
  - Module-level `messageHandlers` / `stateHandlers` sets; connect/reconnect only while consumers are mounted
- **`types/logEvent.ts`** — TypeScript types mirroring Go structs: `LogEvent`, `LogEventType` (all event types including `log:heal`), all per-event `Data` types (`ZoneData`, `CombatHitData`, `CombatMissData`, `SpellCastData`, `SpellInterruptData`, `SpellResistData`, `SpellFadeData`, `DeathData`, `HealData`), `LogTailerStatus`
- **`services/api.ts`** — added `getLogStatus()` fetching `GET /api/log/status`
- **`pages/LogFeedPage.tsx`** — live log event feed at `/log-feed`:
  - **Header**: title, event counter (`X / 200`), WebSocket connection pill (green/orange/gray), Clear button
  - **Status bar**: tailer state inline — disabled warning with Settings link, file-not-found warning with path, or green "Tailing" with file path
  - **Event feed**: newest events at top; each row shows hh:mm:ss timestamp, color-coded type badge (blue=Zone, red=Hit, gray=Miss, purple=Cast, orange=Interrupt/Resist, teal=Fade, dark-red=Death, green=Heal), raw EQ log message in monospace; capped at 200 events
  - **Empty state**: activity icon + "Waiting for log events…" with setup instructions
- **Sidebar** — new "Parsing" section with "Log Feed" (`Activity` icon) at `/log-feed`
- **`App.tsx`** — `/log-feed` route wired up

### Task 4.3 — NPC Info Overlay (Backend) ✅

**Target Inference**
- New `overlay.NPCTracker` (`backend/internal/overlay/npc.go`) consumes parsed log events to infer the player's current combat target
- Target is set when a `log:combat_hit` or `log:combat_miss` event where `Actor == "You"` is received — the `Target` field becomes the current target
- Target is also set immediately on a `log:considered` event (EQ `/con` output) so the overlay updates before combat begins
- Target is cleared on zone change (`log:zone`), player death (`log:death`), or when a `log:kill` event names the currently-tracked target as the slain mob
- Duplicate target updates (same name) are skipped to avoid redundant DB lookups
- Zone-name guard: if a proposed target name exactly matches the current zone name it is rejected, preventing false-positive target updates from any misidentified zone-entry line (closes #71)
- Nil-DB guard added to `lookupNPC` so the tracker is usable without a live database (NPC data returns nil gracefully)

**`/con` Target Detection**
- New `EventConsidered` (`log:considered`) event type added to the log parser
- New `ConsideredData` struct carries the target name extracted from the disposition message
- Regex `reConsider` matches all classic EQ consider phrases: "scowls at you", "glares at you", "looks your way", "looks upon you", "judges you", "regards you", "warmly/kindly regards you", "considers you"
- Multi-word NPC names (e.g. "a grimling cadaverist") are correctly captured via non-greedy group before the disposition phrase
- Parser guard: after `reConsider` matches, names starting with "You" are rejected (NPC names never start with "You"; this prevents any player-action line from being misclassified as a consider event)
- Six behavioural unit tests added (`internal/overlay/npc_test.go`) covering: zone clear, zone-name guard, consider sets target, kill clears matching target, kill preserves unrelated target, death clears target

**NPC Database Lookup**
- When the target name changes, the tracker converts the log display name (spaces) to the EQ database format (underscores) and calls the new `db.GetNPCByName` query
- `GetNPCByName` performs a case-insensitive exact match against `npc_types.name` with `LIMIT 1`
- Retrieved NPC data includes all resist stats (MR, CR, DR, FR, PR), level, HP, special abilities string
- `db.ParseSpecialAbilities` is called to produce a structured `[]SpecialAbility` slice from the raw caret-delimited field

**WebSocket Broadcasting**
- On every target change (or loss), the tracker broadcasts a `overlay:npc_target` event via the shared WebSocket hub
- Payload is `overlay.TargetState`: `has_target`, `target_name`, `npc_data` (full NPC record), `special_abilities` (parsed), `current_zone`, `last_updated`
- When no target is active, `has_target: false` is broadcast with null NPC data

**REST Endpoint**
- `GET /api/overlay/npc/target` — returns the current `TargetState` snapshot for clients that poll instead of subscribing to WebSocket
- Handler in `backend/internal/api/overlay.go`; route wired in `router.go` under `/api/overlay/npc/target`

**Wiring**
- `main.go` creates the `NPCTracker` before the log tailer; the tailer's event handler calls both `hub.Broadcast` and `npcTracker.Handle` so no events are dropped

### Task 4.4 — NPC Info Overlay (Frontend) ✅

**Types & API**
- **`types/overlay.ts`** — `TargetState` interface mirroring the Go backend payload: `has_target`, `target_name`, `npc_data` (full NPC), `special_abilities` (`SpecialAbility[]` with `code`, `value`, `name`), `current_zone`, `last_updated`
- **`services/api.ts`** — added `getOverlayNPCTarget()` fetching `GET /api/overlay/npc/target` for initial-load polling

**`pages/NPCOverlayPage.tsx`** — live NPC info panel at `/npc-overlay`:
- **Header**: title with `Crosshair` icon, WebSocket connection pill
- **Status bar**: same tailer status as Log Feed — disabled warning, file-not-found, or green "Tailing"
- **No-target state**: centered crosshair icon with current zone name and instructions; shown when `has_target: false`
- **Loading state**: simple "Loading…" text while the initial REST fetch is in flight
- **NPC card** (when `has_target: true`):
  - Target name (large, bold) + current zone name + last-updated timestamp
  - RAID TARGET and RARE SPAWN flag badges (purple / amber)
  - **Identity row**: Level (gold), Class, Race, Body Type — each in a `Stat` tile
  - **Combat row**: HP (green), AC, Min DMG (red), Max DMG (red), Attack Count
  - **Resists row**: Magic, Cold, Disease, Fire, Poison
  - **Attributes row**: STR, STA, DEX, AGI, INT, WIS, CHA
  - **Special Abilities**: pill badges color-coded by severity — red for offensive (Summon, Enrage, Rampage, Flurry, Triple Attack, Immune to Melee/Magic), orange for immunities (Uncharmable, Unmezzable, Unfearable, Immune to Slow), gray for others
  - When target name is known but no DB record found: informational "no database record" notice
- **Real-time updates**: subscribes to `overlay:npc_target` WebSocket events; state updates instantly on every target change or loss without any polling
- **Initial load**: fetches current `TargetState` via REST on mount so the panel is populated even if no log event has fired since page load
- **Sidebar** — "NPC Overlay" (`Crosshair` icon) added to the Parsing nav section
- **`App.tsx`** — `/npc-overlay` route wired up

### Task 4.5 — NPC Info Overlay Window (Pop-Out) ✅

- **`electron/main/index.ts`** — `createNPCOverlay()` function creates a 360×480 transparent, frameless, always-on-top `BrowserWindow` loading `/#/npc-overlay-window`; IPC handlers `overlay:npc:open`, `overlay:npc:close`, `overlay:npc:toggle` wired up
- **`electron/preload/index.ts`** — `openNPC`, `closeNPC`, `toggleNPC` methods added to `window.electron.overlay`
- **`frontend/src/types/electron.d.ts`** — NPC overlay methods added to `ElectronAPI.overlay` type
- **`frontend/src/pages/NPCOverlayWindowPage.tsx`** — standalone overlay window page: drag-region header with `Crosshair` icon and close button, scrollable NPC content (identity, combat, resists, attributes, special abilities), no-target state; subscribes to `overlay:npc_target` WebSocket messages for real-time updates
- **`frontend/src/App.tsx`** — `/npc-overlay-window` route wired up outside the main `Layout`
- **`frontend/src/pages/NPCOverlayPage.tsx`** — "Pop out" button (`ExternalLink` icon) added to header; calls `window.electron.overlay.toggleNPC()`; only rendered inside Electron

## Phase 5 — Combat Tracking & DPS Meter

### Task 5.1 — Combat Parser ✅
- **`internal/combat/` package** — stateful combat tracker that consumes `logparser.LogEvent` values and maintains per-entity damage statistics grouped into fights:
  - `models.go` — typed structs:
    - `EntityStats` — per-combatant stats: `Name`, `TotalDamage`, `HitCount`, `MaxHit`, `DPS`
    - `FightState` — live snapshot of the active fight: `StartTime`, `Duration`, `Combatants` (outgoing damage dealers sorted by damage desc), `TotalDamage` (all outgoing), `TotalDPS`, `YouDamage`, `YouDPS`
    - `FightSummary` — immutable record of a completed fight: adds `EndTime`; same fields otherwise
    - `CombatState` — full broadcast payload: `InCombat`, `CurrentFight`, `RecentFights` (last 20), `SessionDamage` (player personal), `SessionDPS`, `LastUpdated`
    - `WSEventCombat = "overlay:combat"` — WebSocket event type constant
  - `tracker.go` — `Tracker` struct:
    - `NewTracker(hub *ws.Hub) *Tracker`
    - `Handle(ev logparser.LogEvent)` — processes `EventCombatHit` (records hit, starts/continues fight, arms inactivity timer), `EventKill` (ends fight at kill timestamp), `EventZone` and `EventDeath` (immediately ends active fight)
    - `GetState() CombatState` — thread-safe point-in-time snapshot
    - Fight boundary detection: `EventKill` ends fight immediately at log-event timestamp (accurate duration); inactivity timer fires after **6 seconds** with no new hits as fallback; uses monotonic `fightID` counter to guard stale `time.AfterFunc` callbacks
    - Per-entity tracking: `internalFight` maintains separate `outgoing` map (actors hitting non-"You" targets) and `incoming` map (actors hitting "You"); `Combatants` only reflects outgoing damage dealers
    - `TotalDamage` / `TotalDPS` = sum of all outgoing damage (all players); `YouDamage` / `YouDPS` = player personal only
    - Session aggregates: `SessionDamage` = player personal outgoing summed across completed fights; `SessionDPS` = SessionDamage / total fight time
    - Completed fights stored in a ring buffer capped at 20 entries, newest first
  - `tracker_test.go` — 9 unit tests covering: no fight initially, fight starts on first hit, hits accumulate, incoming damage excluded from Combatants, zone change ends fight, kill event ends fight at kill timestamp, session aggregates, sort order, third-party player damage tracking
- **`internal/api/combat.go`** — `combatHandler` wired to `GET /api/overlay/combat`; returns current `CombatState` as JSON
- **`internal/api/router.go`** — `NewRouter` signature extended with `*combat.Tracker`; `/api/overlay/combat` route added under `/api/overlay`
- **`cmd/server/main.go`** — `combat.NewTracker(hub)` instantiated; `combatTracker.Handle(ev)` called in the log-tailer event handler alongside the existing `npcTracker.Handle(ev)`

### Task 5.2 — DPS Overlay ✅
- **Log parser extended** (`internal/logparser/parser.go`) — added `reThirdPartyHit` regex to capture other players dealing damage: `"Playername verb target for N points of damage."` — checked after player/NPC-specific patterns to prevent false matches; guards skip if actor is `"You"` or target contains `"you"` (already handled by prior patterns); also skips if actor is a bare English article (`"a"`, `"an"`, `"the"`) to prevent multi-word NPC names (e.g. `"a fire elemental"`) from injecting a spurious `"a"` entry into the DPS table (fixes #42); added `EventKill` (`log:kill`) with `KillData{Killer, Target}` — parsed from `"You have slain X!"` and `"Playername has slain X!"` log lines (closes #40)
- **`types/combat.ts`** — TypeScript types mirroring Go structs: `EntityStats`, `FightState`, `FightSummary`, `CombatState` with all new `YouDamage`/`YouDPS` fields
- **`services/api.ts`** — added `getCombatState()` → `GET /api/overlay/combat`
- **`components/OverlayWindow.tsx`** — reusable draggable/resizable floating panel component:
  - Drag via title bar (grip icon; stops propagation on controls inside header)
  - 8-direction resize via edge and corner handles (N, S, E, W, NE, NW, SE, SW)
  - `useEffect` attaches `mousemove`/`mouseup` to `document` only during drag/resize to avoid global listener overhead
  - `minWidth`/`minHeight` props clamping; default 260×180
  - Semi-transparent themed background with `box-shadow`
  - Used by DPS overlay; designed as the base for all future overlays
- **`pages/DPSOverlayPage.tsx`** — in-app DPS overlay view (route `/dps-overlay`):
  - Floating `OverlayWindow` panel with drag/resize; hint text on background
  - **Filter toggle button** — `All` (shows every outgoing damage dealer) / `Me` (shows only `"You"`)
  - **Pop Out button** (⤢ icon) — invokes `window.electron.overlay.toggleDPS()` to open/close the standalone overlay window; only shown when running in Electron
  - Connection pill (live WS status), log-tailer status bar, combat status strip with fight duration (ticks every second via `setInterval`) and live DPS (recomputed from wall-clock start time so display updates continuously between log events)
  - Combatants table: per-row damage bar (width = % of total), name (player highlighted), % share, total damage, DPS; column headers; empty state
  - Session footer: fight count, total damage, session DPS
  - Subscribes to `overlay:combat` WebSocket events; initial state fetched via REST on mount
- **`pages/DPSOverlayWindowPage.tsx`** — compact overlay for the standalone Electron window (route `/dps-overlay-window`):
  - Transparent dark background (`rgba(10,10,12,0.88)`), 8px border-radius, no Electron frame
  - Drag via `-webkit-app-region: drag` CSS on title bar; controls use `no-drag` class
  - Filter toggle (All/Me) and × close button (calls `overlay.closeDPS()`)
  - Same combatant row layout as the in-app view; session footer
- **Electron main process** (`electron/main/index.ts`) — `createDPSOverlay()` creates a transparent, frameless, always-on-top `BrowserWindow` (420×460, min 260×180, `resizable: true`); loads `/#/dps-overlay-window`; `setAlwaysOnTop('screen-saver')` + `setVisibleOnAllWorkspaces(visibleOnFullScreen: true)` to float over fullscreen apps; IPC handlers: `overlay:dps:open`, `overlay:dps:close`, `overlay:dps:toggle`
- **Electron preload** (`electron/preload/index.ts`) — exposes `window.electron.overlay.{openDPS, closeDPS, toggleDPS}` to renderer via `contextBridge`
- **`types/electron.d.ts`** — added `overlay` field to `ElectronAPI` interface
- **`components/Sidebar.tsx`** — added `DPS Overlay` nav entry (Swords icon) in the Parsing section
- **`App.tsx`** — added `/dps-overlay` route (in Layout) and `/dps-overlay-window` route (outside Layout for standalone window)

### Task 5.3 — Combat Log History ✅
- **`pages/CombatLogPage.tsx`** — full-page fight history view (route `/combat-log`):
  - Lists all completed fights from `CombatState.recent_fights` (up to 20), newest first, numbered sequentially from session start
  - Each row: chevron toggle, fight #, start time and duration, total outgoing damage, total DPS (all players), personal DPS ("me") — color-coded orange/indigo to match DPS overlay
  - Collapsible combatant breakdown per fight: 5-column table (Name, %, Damage, DPS, Max Hit); player row highlighted in primary color; damage % relative to fight total
  - Subscribes to `overlay:combat` WebSocket events for live updates — new fight rows appear automatically when fights complete
  - Initial state fetched via `GET /api/overlay/combat` on mount
  - Log-tailer status bar (same pattern as DPS overlay) — warns when log parsing is disabled or log file not found
  - Empty state with icon + hint text when no fights completed yet
  - Session footer: fight count, total personal damage, session-average personal DPS
- **`components/Sidebar.tsx`** — added `Combat Log` nav entry (`ScrollText` icon) after DPS Overlay in the Parsing section
- **`App.tsx`** — added `/combat-log` route

### Issue #47 — Combat Log Filtering ✅
- **`internal/combat/tracker.go`** — added `Reset()` method: stops the inactivity timer, clears active fight, resets all aggregates and death records, then broadcasts the empty state
- **`internal/api/combat.go`** — added `reset` handler for `POST /api/combat/reset` (returns 204 No Content)
- **`internal/api/router.go`** — registered `POST /api/combat/reset` under `/api/combat/reset`
- **`services/api.ts`** — added `resetCombatState()` typed API call
- **`pages/CombatLogPage.tsx`** — added filter bar with:
  - Combatant name search (text input) — filters fights to those containing a matching combatant
  - Time range selector (All / Last 30m / Last 1h / Last 2h) — hides fights outside the window
  - "Me only" toggle — shows only fights where the player dealt damage (`you_damage > 0`)
  - Export CSV button — downloads visible fights with per-combatant breakdown
  - Clear button — calls `POST /api/combat/reset` to wipe all fight history and session totals
  - Filter badge in header ("N / M fights") when any filter is active
  - Contextual empty-state message distinguishing no fights vs. no matching fights

### Issue #48 — Death Tracker (Combat Log tab) ✅
- **`internal/logparser/parser.go`** — added `reDiedSimple` regex (`^You died\.$`) emitting `EventDeath` with empty `SlainBy` (complements the existing `reDeath` "slain by" pattern)
- **`internal/combat/models.go`** — added `DeathRecord` struct (`Timestamp`, `Zone`, `SlainBy`); added `Deaths []DeathRecord` and `DeathCount int` to `CombatState`
- **`internal/combat/tracker.go`** — added `currentZone string` and `deaths []DeathRecord` to `Tracker`; separated `EventZone` and `EventDeath` handling in `Handle()`: zone events update `currentZone` before ending the fight; death events append a `DeathRecord` (with timestamp, current zone, and optional killer) then end the fight; `snapshot()` copies deaths slice into state
- **`types/combat.ts`** — added `DeathRecord` interface; added `deaths` and `death_count` to `CombatState`
- **`pages/CombatLogPage.tsx`** — added `DeathLogSection` component: collapsible panel at the bottom of the Combat Log page, showing session death count with Skull icon and an expandable per-death table (time, zone, killer or "unknown cause"); shown in both normal and empty-fight states when deaths > 0

### Task 5.4 — HPS Meter ✅
- **Heal log parsing** (`internal/logparser/`):
  - `models.go` — added `EventHeal` event type constant (`log:heal`) and `HealData` struct (`Actor`, `Target`, `Amount`)
  - `parser.go` — three new regex patterns:
    - `reYouHeal` — `"You healed <target> for <N> hit points."` (player casts heal; `yourself` normalised to `You`)
    - `reHealedYou` — `"<actor> healed you for <N> hit points."` (someone heals the player)
    - `reThirdPartyHeal` — `"<actor> healed <target> for <N> hit points."` (third-party; checked last to avoid false-matching prior patterns)
- **Combat tracker extended** (`internal/combat/`):
  - `models.go` — added `HealerStats` struct (`Name`, `TotalHeal`, `HealCount`, `MaxHeal`, `HPS`); extended `FightState` and `FightSummary` with `Healers`, `TotalHeal`, `TotalHPS`, `YouHeal`, `YouHPS`; extended `CombatState` with `SessionHeal` and `SessionHPS`
  - `tracker.go` — `internalHealer` struct mirrors `internalEntity`; `internalFight.healers` map added; `Handle()` dispatches `EventHeal` to new `recordHeal()` method; `recordHeal()` only tracks heals during an active fight; `archiveFight()` and `snapshot()` compute healer stats and session HPS via `buildHealerStats()`; session heal total accumulated alongside damage
- **`types/combat.ts`** — added `HealerStats` interface; extended `FightState`, `FightSummary`, `CombatState` with all new heal fields
- **`pages/DPSOverlayPage.tsx`** — renamed conceptually to "DPS / HPS meter" (route unchanged at `/dps-overlay`):
  - **Tab bar** — DPS (orange, Swords icon) and HPS (green, HeartPulse icon) tabs; switching tabs changes the displayed data, the combat strip rate label, and the session footer values
  - **HPS panel** — `HPSRow` and `HPSPanel` components mirror DPS equivalents; green color accent; bar width proportional to healer's share of total healing
  - **Pop-out button** — per-tab: DPS tab shows `toggleDPS()`, HPS tab shows `toggleHPS()`; invokes the respective Electron IPC to open/close the standalone window
  - Session bar shows fight count + total healed + session HPS when HPS tab is active
- **`pages/HPSOverlayWindowPage.tsx`** — standalone always-on-top HPS overlay window (route `/hps-overlay-window`):
  - Same layout as `DPSOverlayWindowPage`: transparent dark background, drag-region title bar, All/Me filter toggle, × close button (calls `overlay.closeHPS()`)
  - Green color accent (`#4ade80`) throughout; title shows live current HPS in header
  - Session footer: fight count, total healed, session HPS
- **Electron main** (`electron/main/index.ts`) — `createHPSOverlay()` creates 420×460 transparent frameless always-on-top window; IPC handlers `overlay:hps:open`, `overlay:hps:close`, `overlay:hps:toggle`
- **Electron preload** (`electron/preload/index.ts`) — exposes `window.electron.overlay.{openHPS, closeHPS, toggleHPS}`
- **`types/electron.d.ts`** — added `openHPS`, `closeHPS`, `toggleHPS` to `ElectronAPI.overlay`
- **`App.tsx`** — added `/hps-overlay-window` standalone route

### Task 5.5 — Overlay Toggle Switches ✅
- **Config extended** (`internal/config/config.go`):
  - `Preferences` — added `OverlayDPSEnabled bool` (`yaml:"overlay_dps_enabled"`) and `OverlayHPSEnabled bool` (`yaml:"overlay_hps_enabled"`)
  - Defaults: `overlay_dps_enabled: true`, `overlay_hps_enabled: false`
- **`types/config.ts`** — added `overlay_dps_enabled` and `overlay_hps_enabled` to `Preferences` interface
- **`pages/SettingsPage.tsx`** — new **Overlays** settings section with two toggle switches:
  - **DPS Overlay** — enables/disables the floating DPS meter window
  - **HPS Overlay** — enables/disables the floating HPS meter window
  - Each switch persists through the existing config save flow (`PUT /api/config`); green accent used for HPS toggle thumb to distinguish it from the primary-color DPS toggle

## Phase 6 — Windows Build & Distribution

### Task 6.1 — Windows Build Pipeline ✅
- **`.github/workflows/release.yml`** — release workflow triggered on `v*` tags (and `workflow_dispatch`):
  - `build-windows` job on `windows-latest`: downloads `quarm.db` from `data-latest` release, cross-compiles Go backend with `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`, runs `electron-vite build` + `electron-builder --win --publish never`, uploads NSIS `.exe` as a workflow artifact
  - `build-macos` job on `macos-latest`: same flow for `darwin/arm64`, produces a DMG artifact
  - `release` job (needs both builders): downloads artifacts, creates a draft GitHub Release with NSIS installer + DMG attached
- **`.github/workflows/ci.yml`** — CI workflow triggered on push/PR to `main`:
  - `test-backend`: runs `go test ./...` against the real SQLite backend
  - `typecheck-frontend`: runs `npm run typecheck` (all three tsconfig targets)
- **`electron-builder.yml`** — restructured `extraResources` into platform-specific sections; added `backend/data/quarm.db → bin/data/quarm.db` to both `mac` and `win` sections so the sidecar can locate the database at `resources/bin/data/quarm.db` at runtime; removed shared top-level `extraResources` block that would fail when the opposite-platform binary was absent
- **`package.json`** — added `build:backend`, `build:backend:win`, and `build:backend:mac` scripts for building the Go sidecar locally before packaging

**Data release prerequisite** — `quarm.db` is gitignored (84 MB). Before the first release build, upload it once:
```
gh release create data-latest backend/data/quarm.db \
  --prerelease --title "Game Database" \
  --notes "EQ game data — regenerate with backend/cmd/dbconvert"
```
Subsequent release builds download it automatically from that release.

### Task 6.2 — Auto-Updater ✅
- **`electron/main/index.ts`** — `setupAutoUpdater()` wires `electron-updater` into the main process:
  - Skipped in dev mode (`!app.isPackaged`)
  - `autoDownload: false` — download only triggers when user clicks Update; `autoInstallOnAppQuit: true` as fallback
  - Checks for updates 5 s after launch (gives sidecar + window time to initialise)
  - Events forwarded to the renderer via `mainWindow.webContents.send`:
    - `updater:available` → `{ version }` — new version detected, awaiting user action
    - `updater:progress` → `{ percent, transferred, total }` — download progress
    - `updater:downloaded` → `{ version }` — ready to install
    - `updater:error` → error message string
  - IPC handlers: `updater:check` (manual recheck), `updater:download` (trigger download), `updater:quit-and-install` (silent install with `isSilent=true, isForceRunAfter=true` — no UAC/path dialog, restarts to the same directory automatically)
- **`electron/preload/index.ts`** — `updater` namespace exposed via `contextBridge`:
  - `check()`, `download()`, `quitAndInstall()` — invoke IPC handlers
  - `onAvailable(cb)`, `onProgress(cb)`, `onDownloaded(cb)`, `onError(cb)` — subscribe to update events; each returns an unsubscribe function for `useEffect` cleanup
- **`frontend/src/types/electron.d.ts`** — `updater` added to `ElectronAPI` interface; includes `download()`
- **`frontend/src/components/UpdateNotification.tsx`** — bottom-of-app banner with six states:
  - `available` — "Update vX.Y.Z available" + **Update** button (user-initiated download)
  - `downloading` — gold progress bar with percentage (no user action needed)
  - `downloaded` — "Restarting in Ns" countdown (5 s) then auto-calls `quitAndInstall(true, true)` for silent install; **Restart now** button skips countdown
  - `installing` — "Installing — restarting…" with spinner (briefly shown before app exits)
  - `error` — error message + **Retry** button (re-triggers `check()`), dismissible
- **`frontend/src/components/Layout.tsx`** — `<UpdateNotification />` added below `<GlobalSearch />`
- **`.github/workflows/release.yml`** — updated for auto-updater:
  - Both `build-windows` and `build-macos` jobs changed to `--publish always`; `GH_TOKEN` is passed so `electron-builder` uploads the installer + update manifest (`latest.yml` / `latest-mac.yml`) directly to the GitHub release
  - `release` job simplified: promotes the draft release (`gh release edit --draft=false`) after both builds succeed
  - `latest.yml` and `latest-mac.yml` are now part of every release; `electron-updater` reads these to detect new versions

### Task 6.3 — Windows Code Signing ✅
- **`electron-builder.yml`** — added `signingHashAlgorithms: ['sha256']` to the `win` section; added comments documenting the two required secrets (`WIN_CSC_LINK`, `WIN_CSC_KEY_PASSWORD`) and graceful unsigned fallback
- **`.github/workflows/release.yml`** — `WIN_CSC_LINK` and `WIN_CSC_KEY_PASSWORD` secrets are now forwarded to the `electron-builder` packaging step; when both secrets are present, the installer and its NSIS stub are SHA-256 signed, suppressing Windows SmartScreen warnings; when absent the build succeeds unsigned (no CI failure)
- Electron Forge migration evaluated and rejected — `electron-builder` already supports Windows signing natively via env vars; no toolchain change needed
- To activate signing: export your PFX as base64 (`openssl base64 -in cert.pfx | tr -d '\n'`) and add `WIN_CSC_LINK` + `WIN_CSC_KEY_PASSWORD` as GitHub repository secrets under Settings → Secrets → Actions

## Phase 7 — Spell Timer Engine

### Task 7.1 — Spell Timer Engine (Backend)

**`backend/internal/spelltimer/`** — new package

- **`models.go`** — data types:
  - `Category` string type with constants: `buff`, `debuff`, `mez`, `dot`, `stun`
  - `ActiveTimer` — one live spell timer: `ID` (spell name key), `SpellName`, `SpellID`, `Category`, `CastAt`, `StartsAt` (cast_at + cast_time_ms), `ExpiresAt`, `DurationSeconds`, `RemainingSeconds`
  - `TimerState` — full broadcast payload: `Timers []ActiveTimer` sorted by remaining time ascending, `LastUpdated`
  - Constants: `WSEventTimers = "overlay:timers"`, `eqTickSeconds = 6.0`, `defaultCasterLevel = 60`

- **`duration.go`** — EQ spell duration formula engine:
  - `CalcDurationTicks(formula, base, level int) int` — implements EQEmu's `CalcBuffDuration_formula` for the 13 known formula codes (0–11, 50, 3600) used in classic-era EQ; returns tick count (multiply by 6 for seconds); formula 0 and 3600 return 0 (instant/no timer)

- **`engine.go`** — the timer engine:
  - `Engine` struct: `hub *ws.Hub`, `db *db.DB`, `mu sync.Mutex`, `timers map[string]*ActiveTimer` (keyed by spell name — one timer per spell, recasting refreshes)
  - `NewEngine(hub, db) *Engine`
  - `Start(ctx) ` — background goroutine that ticks every second: prunes expired timers (silently) and broadcasts current `TimerState`
  - `Handle(ev LogEvent)` — routes log events:
    - `EventSpellCast` → DB lookup by spell name, `CalcDurationTicks`, compute `StartsAt = CastAt + CastTime_ms`, `ExpiresAt = StartsAt + duration`; upserts timer and broadcasts
    - `EventSpellInterrupt` → removes timer by spell name if named interrupt (e.g. "Your Mesmerization spell is interrupted.")
    - `EventSpellResist` → removes timer (spell was resisted, never landed)
    - `EventSpellFade` → removes timer (personal fade: "Your X spell has worn off.")
    - `EventSpellFadeFrom` → removes timer by spell name (target fade: "X effect fades from Name.")
    - `EventZone`, `EventDeath` → clears all timers and broadcasts
  - `GetState() TimerState` — point-in-time snapshot for REST API
  - `categorize(*db.Spell) Category` — classifies spell: effect 18 → mez; effect 23 → stun; effect 0 with negative base value → dot; target type 3/6/10/41 → buff; otherwise → debuff

**`backend/internal/db/queries.go`**
- Added `GetSpellByExactName(name string) (*Spell, error)` — case-insensitive exact match on `spells_new.name`, returns nil when not found (no error)

**`backend/internal/api/timers.go`** — new handler
- `timerHandler{engine *spelltimer.Engine}` — `state` handles `GET /api/overlay/timers`

**`backend/internal/api/router.go`**
- `NewRouter` signature extended with `timerEngine *spelltimer.Engine`
- Route added: `GET /api/overlay/timers`

**`backend/cmd/server/main.go`**
- `spelltimer.NewEngine(hub, database)` created after hub, before tailer
- `go timerEngine.Start(ctx)` launched
- `timerEngine.Handle(ev)` added to the log event dispatch function

**`backend/internal/spelltimer/duration_test.go`** — 13 table-driven test cases covering all formula branches, cap behaviour, and the level-0 guard

WebSocket event `overlay:timers` is broadcast on every timer change (cast, resist, fade, zone, death) and once per second from the background ticker.

### Task 7.2 — Timer Overlay (Frontend) / Task 7.3 — Buff & Detrimental Windows

Two separate overlay windows are provided from the start — one for beneficial spells, one for detrimental spells — rather than a single combined window.

**`frontend/src/types/timer.ts`** — TypeScript types mirroring Go models
- `TimerCategory` string union: `'buff' | 'debuff' | 'mez' | 'dot' | 'stun'`
- `ActiveTimer` — mirrors Go `ActiveTimer` struct with all fields
- `TimerState` — mirrors Go `TimerState` struct

**`frontend/src/services/api.ts`**
- Added `getTimerState()` — `GET /api/overlay/timers`

**`frontend/src/pages/SpellTimerPage.tsx`** — in-app page with two floating draggable/resizable `OverlayWindow` panels:
- **Buffs panel** — shows `buff` category timers; default position top-left (24, 24); pop-out button opens standalone buff overlay window
- **Detrimental panel** — shows `debuff`, `dot`, `mez`, `stun` timers; default position top-right (344, 24); pop-out button opens standalone detrimental overlay window
- Each row: spell name, remaining time countdown, depleting progress bar; bar color shifts green → orange → red as time runs low (< 50% / < 20%)
- Detrimental rows have a color-coded left accent line and category badge (DoT, Mez, Stun, Debuff)
- Empty state: icon + "No active buffs" / "No active detrimentals"
- Shared log-status status bar on the buff panel

**`frontend/src/pages/BuffTimerWindowPage.tsx`** — standalone transparent always-on-top buff overlay
- Route: `/buff-timer-window`; Electron window: 280×380, transparent, frameless, alwaysOnTop
- Shows `buff` category timers sorted by remaining time ascending
- Drag handle header with timer count; close button

**`frontend/src/pages/DetrimTimerWindowPage.tsx`** — standalone transparent always-on-top detrimental overlay
- Route: `/detrim-timer-window`; Electron window: 300×320, transparent, frameless, alwaysOnTop
- Shows `debuff`, `dot`, `mez`, `stun` timers sorted by remaining time ascending
- Color-coded left accent lines and category badges per row

**`electron/main/index.ts`**
- `createBuffTimerOverlay()` — 280×380 transparent frameless always-on-top window; route `#/buff-timer-window`
- `createDetrimTimerOverlay()` — 300×320 transparent frameless always-on-top window; route `#/detrim-timer-window`
- IPC handlers: `overlay:bufftimer:open/close/toggle`, `overlay:detrimtimer:open/close/toggle`

**`electron/preload/index.ts`**
- Exposed new methods: `openBuffTimer`, `closeBuffTimer`, `toggleBuffTimer`, `openDetrimTimer`, `closeDetrimTimer`, `toggleDetrimTimer`

**`frontend/src/types/electron.d.ts`**
- Added six new overlay methods to `ElectronAPI.overlay`

**`frontend/src/App.tsx`**
- Routes added: `/buff-timer-window`, `/detrim-timer-window`, `/spell-timers`

**`frontend/src/components/Sidebar.tsx`**
- Added "Spell Timers" nav item (Timer icon) between DPS Overlay and Combat Log under Parsing section

## Phase 8 — Custom Trigger System

### Task 8.1 — Trigger System (Backend) ✅

**`backend/internal/trigger/models.go`**
- `Trigger` struct: ID, Name, Enabled, Pattern (regex), Actions (JSON), PackName, CreatedAt
- `Action` struct: Type (`overlay_text`), Text, DurationSecs, Color
- `TriggerFired` struct: TriggerID, TriggerName, MatchedLine, Actions, FiredAt — used as WebSocket payload and history entry
- `TriggerPack` struct for import/export
- `WSEventTriggerFired = "trigger:fired"` WebSocket event constant

**`backend/internal/trigger/store.go`**
- SQLite persistence in `~/.pq-companion/user.db` (separate connection from backup store, WAL-safe)
- `triggers` table: id, name, enabled, pattern, actions (JSON), pack_name, created_at
- Full CRUD: `Insert`, `Get`, `List`, `Update`, `Delete`, `DeleteByPack`
- Schema migration via `migrate()` using `CREATE TABLE IF NOT EXISTS`

**`backend/internal/trigger/engine.go`**
- `Engine` compiles trigger patterns on `Reload()` and matches every incoming raw log line
- `Handle(timestamp, message)` tests all enabled triggers; fires `trigger:fired` WebSocket event on match
- In-memory ring buffer history (last 200 entries); `GetHistory()` returns a copy
- Invalid regex patterns are skipped with a warning log; engine remains operational
- `NewID()` exported for use by API handlers

**`backend/internal/trigger/packs.go`**
- **Enchanter Pack**: Mez Worn Off, Mez Resisted, Charm Broke, Spell Interrupted — all with colored overlay text
- **Group Awareness Pack**: Incoming Tell, You Died, Group Member Died
- `AllPacks()` returns all built-in packs; `InstallPack(store, pack)` replaces existing triggers for a pack and assigns fresh IDs

**`backend/internal/logparser/parser.go`**
- Added `ParseRawLine(line string) (time.Time, string, bool)` — extracts timestamp and message from any valid EQ log line without classifying the event type, used by the trigger engine to match against all log lines

**`backend/internal/logparser/tailer.go`**
- `NewTailer` now accepts an optional `lineHandler func(time.Time, string)` parameter
- `parseChunk` returns `([]LogEvent, []rawLine)` — raw lines (valid EQ timestamp, any content) are fed to the trigger engine before classified events are dispatched
- `rawLine` struct carries the parsed timestamp and message text

**`backend/internal/api/triggers.go`**
- `GET /api/triggers` — list all triggers
- `POST /api/triggers` — create a trigger (name + pattern required)
- `PUT /api/triggers/{id}` — update an existing trigger
- `DELETE /api/triggers/{id}` — delete a trigger
- `GET /api/triggers/history` — recent firing history (in-memory, last 200)
- `POST /api/triggers/import` — import a JSON trigger pack (replaces existing for same pack_name)
- `GET /api/triggers/export` — export all triggers as a JSON pack
- `GET /api/triggers/packs` — list available built-in packs
- `POST /api/triggers/packs/{name}` — install a built-in pack by name
- All mutations call `engine.Reload()` to keep the engine in sync

**`backend/internal/api/router.go`**
- Added `/api/triggers` route group wired to `triggerHandler`
- `NewRouter` signature extended with `triggerStore` and `triggerEngine` parameters

**`backend/cmd/server/main.go`**
- Opens `trigger.Store` against `~/.pq-companion/user.db`
- Creates `trigger.Engine`, calls `Reload()` at startup
- Passes `triggerEngine.Handle` as the raw line handler to `logparser.NewTailer`

**Tests** (`backend/internal/trigger/engine_test.go`) — 7 table-driven tests:
- Engine fires on matching line, suppresses non-matching lines
- Disabled triggers never fire
- `Reload()` picks up enable/disable changes mid-session
- History ring buffer caps at 200 entries
- Store CRUD round-trip with action JSON serialisation
- `ErrNotFound` on get/update/delete of missing ID
- `InstallPack` replaces rather than duplicates on re-install

### Task 8.2 — Trigger Manager UI ✅

**`frontend/src/types/trigger.ts`**
- `Trigger`, `Action`, `TriggerFired`, `TriggerPack` TypeScript types mirroring Go structs

**`frontend/src/services/api.ts`**
- `listTriggers`, `createTrigger`, `updateTrigger`, `deleteTrigger` — CRUD
- `getTriggerHistory` — recent firing events
- `getBuiltinPacks`, `installBuiltinPack` — built-in pack management
- `importTriggerPack`, `exportTriggerPack` — import/export

**`frontend/src/pages/TriggersPage.tsx`** — three-tab interface:

*Triggers tab:*
- Lists all triggers with inline enable/disable toggle (PUT on change, no reload)
- Expand button shows action details (text, color swatch, duration)
- Edit (Pencil) opens inline `TriggerForm` replacing the row
- Delete (Trash) shows inline confirmation before calling API
- "New Trigger" button shows `TriggerForm` at top of list

*TriggerForm:*
- Name field, regex pattern field with live client-side validation (shows error for invalid regex)
- Enabled toggle in header
- Action list: each action has text input, numeric duration input, color picker; add/remove actions
- Create calls POST; edit calls PUT; both call `engine.Reload()` on backend

*History tab:*
- Loads initial history from `GET /api/triggers/history` (newest first)
- Subscribes to `trigger:fired` WebSocket events and prepends new entries live
- Each entry shows trigger name, action overlay text badges (colored), matched log line, timestamp

*Packs tab:*
- Import/Export section: Export All (downloads JSON), Import Pack (file picker, JSON upload)
- Built-in Packs section: shows all available packs with description, trigger count, and Install button
- Install replaces existing pack triggers; shows "Installed" confirmation with checkmark for 3 s

**`frontend/src/components/Sidebar.tsx`**
- Added "Triggers" nav item (Zap icon) to the Parsing section

**`frontend/src/App.tsx`**
- Added `/triggers` route mapped to `TriggersPage`

### Task 8.3 — Trigger Overlay ✅

**`frontend/src/pages/TriggerOverlayWindowPage.tsx`**
- Transparent, always-on-top, frameless overlay window for trigger alert display
- Subscribes to `trigger:fired` WebSocket events; only shows alerts with an `overlay_text` action
- Each alert auto-dismisses after its configured `duration_secs`; fades out in the last 500 ms
- Up to 8 alerts visible simultaneously, newest on top (older alerts pushed down)
- Alert card: large bold text in the action's configured color with matching glow shadow; truncated matched log line shown below in muted monospace
- Garbage collection timer (250 ms) prunes expired+faded entries from state
- Drag handle at top allows repositioning; close button sends `overlay:trigger:close` IPC
- Background: nearly transparent when empty (alert window doesn't block the game UI), semi-opaque when alerts are present

**`electron/main/index.ts`**
- Added `triggerOverlayWindow` variable and `createTriggerOverlay()` function
- Window: 340×360 px, transparent, frameless, always-on-top (`screen-saver` level), `skipTaskbar`, `visibleOnAllWorkspaces`
- IPC handlers: `overlay:trigger:open`, `overlay:trigger:close`, `overlay:trigger:toggle`

**`electron/preload/index.ts`**
- Added `openTrigger`, `closeTrigger`, `toggleTrigger` to the `overlay` bridge

**`frontend/src/types/electron.d.ts`**
- Added `openTrigger`, `closeTrigger`, `toggleTrigger` to `ElectronAPI.overlay`

**`frontend/src/pages/TriggersPage.tsx`**
- Added "Overlay" button (MonitorPlay icon) in the page header that calls `window.electron?.overlay?.toggleTrigger()` — present on all tabs

### Task 8.4 — Settings Tab Redesign ✅

**`frontend/src/pages/SettingsPage.tsx`**
- Added **App** section at the top: displays current app version (read via `app:version` IPC from Electron `app.getVersion()`) and a **Check for Updates** button
- Update button drives a state machine: `idle → checking → up-to-date / available → downloading → downloaded` — shows inline feedback and an "Install & Restart" button when a download is ready
- Removed **Overlays** section (DPS/HPS toggle switches) — overlay state now lives on each overlay's own controls, removing redundancy and confusion
- Kept: EverQuest Installation, Character, Preferences sections unchanged

### Issue #62 — Overlay Transparency Control ✅

**`frontend/src/hooks/useOverlayOpacity.ts`** (new)
- Custom hook that reads `preferences.overlay_opacity` from `GET /api/config` on mount and re-polls every 3 s so overlay windows pick up changes without requiring a restart

**`frontend/src/pages/SettingsPage.tsx`**
- Added **Overlays** section between Preferences and Save/Discard buttons
- `<input type="range">` slider (10–100%) controls `preferences.overlay_opacity`; live percentage readout updates beside the slider label
- Preview swatch (`rgba(10,10,12,{opacity})`) shows the resulting overlay background colour in real-time as the slider moves
- Value is persisted via the existing Save flow

**Overlay window pages** (DPS, HPS, BuffTimer, DetrimTimer, NPC, Trigger)
- Each calls `useOverlayOpacity()` and uses the returned value as the alpha channel of the root container's `backgroundColor` (`rgba(10,10,12,{opacity})`)
- `TriggerOverlayWindowPage`: drag-handle alpha and `AlertCard` background alpha scale proportionally with the configured opacity

**`electron/main/index.ts`**
- Added `ipcMain.handle('app:version', () => app.getVersion())` IPC handler

**`electron/preload/index.ts`**
- Exposed `app.getVersion` bridge to renderer

**`frontend/src/types/electron.d.ts`**
- Added `app: { getVersion: () => Promise<string> }` to `ElectronAPI`

### Issue #72 — Auto-detect active character from log file activity ✅

**`backend/internal/logparser/tailer.go`**
- Added `onCharacterChange func(string)` field to `Tailer` — called when the auto-detected active character changes
- Added `detectedCharacter string` field to track the last auto-detected character name (empty when character is set manually in config)
- Updated `NewTailer` to accept an `onCharacterChange` callback parameter
- In `tick()`, when `config.Character` is blank, the resolved character is compared against `detectedCharacter`; if it changed the callback fires and `detectedCharacter` is updated; when a manual character override is set `detectedCharacter` is cleared

**`backend/cmd/server/main.go`**
- Passes an `onCharacterChange` callback to `NewTailer` that logs the detection and broadcasts a `config:character_detected` WebSocket event with `{character: "<name>"}` payload

**`frontend/src/pages/SettingsPage.tsx`**
- Subscribes to `config:character_detected` WebSocket events via `useWebSocket`
- When the character field is blank and a character is detected, shows a muted banner below the input: "Auto-detected: **Firiona**" with a **Use This** button that copies the name into the character field
- Banner dismisses automatically when the character field is manually filled

### Issue #49 — Copy DPS Summary to Clipboard ✅

**`frontend/src/pages/CombatLogPage.tsx`**
- Added `Clipboard` / `ClipboardCheck` icon imports from lucide-react
- Added `buildFightText(fight)` — formats a fight into EQ-chat-safe lines: header `[PQ Companion] Fight: <target> (<duration>)` followed by `<name>: X.X DPS (N total)` per combatant
- Added `buildSessionText(fights, sessionDPS)` — formats a one-liner session summary with fight count and session average DPS
- `FightRow`: converted summary row from `<button>` to `<div>` with `onClick`; added a 7th grid column (24px) for a per-row clipboard icon button; button flips to `ClipboardCheck` (green) for 1.5 s after a successful copy
- `TableHeader`: added matching 7th column header (blank) to keep grid alignment
- `FilterBar`: added `onCopySession` / `sessionCopied` props; added "Copy" button (clipboard icon + label) to the right-side action group; flips to `ClipboardCheck` green for 1.5 s after copy

**`frontend/src/pages/DPSOverlayPage.tsx`**
- Added `buildFightText(fight)` helper (same format as above, operates on `FightState`)
- Added `CopyFightButton` component — clipboard icon button; disabled and faded when no active fight; toggles to green `ClipboardCheck` for 1.5 s on copy
- `CopyFightButton` placed in the DPS Meter `headerRight` between the All/Me toggle and the pop-out button; copies `combat.current_fight` data

**`frontend/src/pages/DPSOverlayWindowPage.tsx`**
- Added `buildFightText(fight)` helper for the floating overlay context
- Added `copied` state; clipboard icon button in the no-drag controls zone (between All/Me toggle and close ×); disabled and dimmed when no fight is active; green for 1.5 s on copy

### Issue #70 — Spell/Caster DPS Not Tracked ✅

**`backend/internal/logparser/parser.go`**
- Added `reTargetHitNonMelee` regex — matches `"<target> was hit by non-melee for <N> points of damage."` (the passive form EQ logs when the player's own spell damages a target); emits `EventCombatHit` with `Actor: "You"`, `Skill: "spell"`, and the target/damage extracted from the match
- Added `reNonMeleeHit` regex — matches `"<Actor> hit <Target> for <N> points of non-melee damage."` (the active form used for other players' and NPCs' spell damage, including multi-word actor names like `"A Shissar Arch Arcanist"`); emits `EventCombatHit` with `Skill: "spell"`
- Both patterns inserted in `classifyMessage` before `reNPCHitYou` and `reThirdPartyHit` so they take priority over melee patterns; non-melee hits now flow through the existing combat tracker logic and appear in DPS totals
- **`parser_test.go`** — 5 new table-driven test cases: passive player spell hit (single-word target), passive player spell hit (multi-word target), third-party caster hit, multi-word NPC spell hit (A Shissar Arch Arcanist), and NPC self-damage via spell

## Phase 9 — Audio Alerts

### Task 9.1 — Audio Engine

Extends the trigger system with two new action types — `play_sound` and `text_to_speech` — and wires up a frontend audio engine that fires them whenever a trigger matches a log line.

**`backend/internal/trigger/models.go`**
- Added `ActionPlaySound ActionType = "play_sound"` — plays a local audio file
- Added `ActionTextToSpeech ActionType = "text_to_speech"` — speaks text via TTS
- Added fields to `Action`: `SoundPath string`, `Volume float64` (0.0–1.0), `Voice string` (TTS voice name)

**`frontend/src/types/trigger.ts`**
- Extended `ActionType` union: `'overlay_text' | 'play_sound' | 'text_to_speech'`
- Added `sound_path`, `volume`, `voice` fields to `Action`

**`frontend/src/services/audio.ts`** _(new)_
- `playSound(filePath, volume)` — plays a local file via the HTML5 `Audio` constructor with `file://` URL normalisation (Windows back-slash safe); silently ignores playback errors
- `speakText(text, voice, volume)` — speaks via `window.speechSynthesis`; cancels any queued utterances before speaking to prevent pile-up; matches voice by name against `getVoices()`
- `getAvailableVoices()` — returns sorted list of available TTS voice names for the UI

**`frontend/src/hooks/useAudioEngine.ts`** _(new)_
- Subscribes to the singleton WebSocket connection
- On every `trigger:fired` event, iterates the fired actions and dispatches `play_sound` actions to `playSound()` and `text_to_speech` actions to `speakText()`
- Designed to be mounted once at the App level so audio fires regardless of active page

**`frontend/src/App.tsx`**
- Calls `useAudioEngine()` at the top of the App component — one mount, always active

**`frontend/src/pages/TriggersPage.tsx`**
- `ActionEditor` now renders a type dropdown (`overlay_text` / `play_sound` / `text_to_speech`)
- `play_sound`: sound file path input + volume slider (0–100%)
- `text_to_speech`: text input + voice dropdown (populated from `getAvailableVoices()`, fallback to free-text input) + volume slider
- All new action types default their fields (empty path/text, 0 volume = 100%, empty voice = system default)

### Task 9.2 — Timer Audio Alerts

Adds configurable audio alerts that fire whenever an active spell timer's remaining time crosses a user-defined threshold. Alerts are fully independent of the trigger system — they operate directly on `overlay:timers` WebSocket events.

**`frontend/src/types/timerAlerts.ts`** _(new)_
- `TimerAlertType` — `'play_sound' | 'text_to_speech'`
- `TimerAlertThreshold` — one configured alert: `id`, `seconds` (fire when remaining ≤ this), `type`, `sound_path`, `volume`, `tts_template` (supports `{spell}` placeholder), `voice`, `tts_volume`
- `TimerAlertConfig` — top-level config: `enabled` flag + `thresholds[]`

**`frontend/src/services/timerAlertStore.ts`** _(new)_
- `loadTimerAlertConfig()` — reads from `localStorage` key `pq-timer-alerts`; returns a built-in default (30s TTS alert) on first run
- `saveTimerAlertConfig(cfg)` — serialises config to `localStorage`; silently ignores quota errors

**`frontend/src/hooks/useTimerAlerts.ts`** _(new)_
- Subscribes to `overlay:timers` WebSocket events
- Tracks `prevRemaining: Map<timerId, number>` across renders via `useRef`
- Each update: for each timer × threshold pair, if `prev > threshold.seconds && remaining ≤ threshold.seconds` → fire `playSound()` or `speakText()` with `{spell}` interpolated
- Cleans up stale timer entries when they expire or are removed
- Reads config fresh on every tick (picks up changes instantly without requiring a remount)

**`frontend/src/components/TimerAlertsPanel.tsx`** _(new)_
- Slide-in panel (right side of SpellTimerPage, 380 px wide) for managing alert thresholds
- Global enable/disable toggle
- Per-threshold row: seconds input, type selector (`text_to_speech` / `play_sound`), and type-specific fields:
  - TTS: message template input, voice dropdown (populated from `speechSynthesis.getVoices()`), volume %
  - Sound: file path input, volume %
- Add / remove threshold buttons; changes save to localStorage immediately on every edit

**`frontend/src/pages/SpellTimerPage.tsx`**
- Added Bell icon button in the Buffs panel header that toggles `TimerAlertsPanel` open/closed; icon tinted with `--color-primary` when panel is open
- `TimerAlertsPanel` is rendered inside the page container so it overlays the timer panels without affecting the overlay window positions

**`frontend/src/App.tsx`**
- Calls `useTimerAlerts()` alongside `useAudioEngine()` at the App root — fires alerts regardless of active page

### Task 9.3 — Event Notifications

Audio alerts (TTS or sound file) for important game events parsed from the EQ log. Fires independently of the trigger system — these are always-on, low-config alerts for high-signal events.

**Supported events:**
- `log:death` — player death; supports `{slain_by}` placeholder
- `log:zone` — zone change; supports `{zone}` placeholder
- `log:spell_resist` — spell resisted by target; supports `{spell}` placeholder
- `log:spell_interrupt` — spell cast interrupted; supports `{spell}` placeholder

Combat hit/miss events are intentionally excluded — too frequent to be useful as audio alerts.

**`frontend/src/types/eventAlerts.ts`** _(new)_
- `AlertableEventType` — union of the four supported log event types
- `EventAlertRule` — per-event config: `enabled`, `type` (play_sound | text_to_speech), `sound_path`, `volume`, `tts_template`, `voice`, `tts_volume`
- `EventAlertConfig` — global `enabled` flag + array of `EventAlertRule`

**`frontend/src/services/eventAlertStore.ts`** _(new)_
- `loadEventAlertConfig()` / `saveEventAlertConfig()` — localStorage persistence under `pq-event-alerts`
- Ships with four default rules (all TTS, all enabled): death → "You have died", zone → "Entering {zone}", resist → "{spell} resisted", interrupt → "Spell interrupted"

**`frontend/src/hooks/useEventAlerts.ts`** _(new)_
- Subscribes to WebSocket messages via `useWebSocket`
- Filters to the four alertable event types; reads config fresh from localStorage on each event
- Builds per-event template variables from the typed payload (`ZoneData`, `DeathData`, etc.)
- Calls `playSound()` or `speakText()` with substituted text and normalised volume (0–100 → 0.0–1.0)

**`frontend/src/components/EventAlertsPanel.tsx`** _(new)_
- Slide-in panel (same style as `TimerAlertsPanel`): 380 px wide, anchored right, z-index 10
- Global enable/disable toggle at the top
- One `RuleRow` per supported event type, always displayed in fixed order (death, zone, resist, interrupt)
- Each row: event label + description, enabled toggle, alert type selector, TTS or sound-file fields, placeholder hint
- Missing rules (e.g. after first load with no stored config) are synthesised as disabled placeholders and merged into config on first edit
- Changes persist to localStorage immediately on every input

**`frontend/src/pages/LogFeedPage.tsx`**
- Added "Alerts" button (Bell icon) in the header toolbar; tinted primary when panel is open
- Renders `EventAlertsPanel` as an absolute-positioned overlay inside the page container when open

**`frontend/src/App.tsx`**
- Calls `useEventAlerts()` at the App root alongside `useAudioEngine()` and `useTimerAlerts()`

## Phase 10 — Character Tools

### Task 10.1 — Character Todo List
_Planned_

Simple per-character todo list for tracking arbitrary in-game goals. Keeps it minimal by design; complexity added only based on user feedback.

Design notes:
- Each todo item: ID, character name, text (free-form string), checked bool, created_at timestamp
- Items stored in user.db (`todo_items` table)
- Backend: `GET /api/todos/{character}`, `POST /api/todos/{character}`, `PATCH /api/todos/{character}/{id}` (toggle checked), `DELETE /api/todos/{character}/{id}`
- Frontend: character selector (populated from known Zeal export characters), text input + Add button, list of items with checkboxes, delete button per item, optional "hide completed" toggle
- No categories, priorities, or due dates for v1 — just text + checkbox

## v0.1.1 — File Location Fixes

- **Log file path**: Removed `Logs/` subdirectory — EQ log files are in the root of the TAKPv22 game folder (`<eq_path>/eqlog_<CharName>_pq.proj.txt`)
- **Auto log selection**: When character name is left blank in settings, the backend automatically selects the most recently modified `eqlog_*_pq.proj.txt` file in the EQ folder — no need to configure a character name during normal play. An explicit character name in settings overrides auto-selection (useful for testing/debugging).
- **Zeal export paths**: Updated inventory and spellbook file name formats from `<CharName>_pq.proj-Inventory.txt` / `<CharName>_pq.proj-Spells.txt` to `<CharName>-Inventory.txt` / `<CharName>-Spellbook.txt`, and removed the `Logs/` subdirectory reference
- **Backup location**: Backups now saved to `<eq_path>/backups/` (inside the game folder) instead of `~/.pq-companion/backups/`
- **Version bump**: 0.1.0-beta.1 → 0.1.1

## v0.6.0 — Combat History, Roll Tracker, Combat Polish

### Combat tracking
- DoT-tick and PQ-format crit hits captured by the combat parser
- Per-NPC fight tracking — each engaged NPC is its own fight record rather than one rolling encounter
- Three DPS metrics surfaced side-by-side: **Personal** (you), **Raid** (group/raid total), and **Encounter** (everything including NPCs)
- Per-combatant bar colors in the DPS overlay
- Session-break dividers in the combat strip (120-second gap rule)
- Fixes: single-word boss names (e.g. `Dracoliche`), charmed-pet attribution, Eye-of-Zomm scout naming, 0-damage rows preserved, DPS-mode toggle now updates every aggregate display

### Combat history (persistent)
- SQLite-backed history store for archived fights (`internal/combat`), pruned by retention window
- REST endpoints under `/api/combat/history` for paginated browsing and per-fight detail
- Full-page Combat History view with facet dropdowns (zone, killed-by, target), date presets, themed confirm modal
- Event-based session grouping with a per-page toggle
- FilterBar additions: pets, me-only, and DPS-mode toggles

### Roll tracker (new)
- `/random` parser feeds a roll session store with per-session IDs and remove-from-session support
- Dedicated page under **Parsing** with a session table and dashboard panel on the main view
- Timer-mode auto-stop — start a countdown and the session locks when the timer expires
- Pop-out overlay window with centered empty state

### Spell timers
- Detrimental timers for a target NPC are cleared automatically when that NPC dies (no more orphan debuff bars)

### Zones
- Curated expansion grouping in the zone list
- Graveyard pop-out information surfaced inline on zone detail

### Overlays & UI polish
- Overlay toggles flip the window to click-through; only the header stays clickable for dragging/close
- Buff, detrimental, and roll pop-out windows now center their empty states
- Unified `Trash2` clear icon across overlay windows
- Character switcher: Auto-mode behavior clarified in the picker

### Internals
- WebSocket event-type strings centralized as frontend constants
- Migration definitions tightened; dead helpers and debug logs removed in two cleanup passes

## v0.6.1 — Backend Port Resilience

- Backend server tries the preferred port first and falls back to an OS-assigned port if it's taken (`internal/server`), so the app survives a stale sidecar or unrelated process on 8080
- Sidecar lifecycle plumbs the chosen port from the Go process to the Electron main process and on to the renderer — no hardcoded port in the React client
- Settings gains a **Backend Network** section: shows the live port, a "Test connection" action, and a reset control

## v0.6.2 — Build & Settings Polish

- `dist:win` now rebuilds the Go backend as part of the Windows packaging pipeline so installers can never ship a stale sidecar binary
- Server binds explicitly to `127.0.0.1` (instead of `0.0.0.0`) so port-conflict detection is reliable on Windows
- Settings unsaved-change banner with inline Save for port edits — no more silent reverts when the user navigates away mid-edit

## v0.6.3 — Dev-Mode Robustness

- Dev mode writes the backend port to a small handshake file so the Vite-served renderer can discover it on first paint (no race against the WebSocket handshake)
- Frontend targets `127.0.0.1` explicitly instead of `localhost` to dodge IPv6/IPv4 resolution drift on Windows
- Settings page recovers gracefully from a backend-unreachable error instead of locking the UI

## v0.6.4 — Buff Math, Item Links, Search Pagination

### Character & buff math
- **Bard exemption**: bards skip AA + item duration extensions on songs (matches Quarm/EQMacEmu behavior). Unit-tested with both in-class and off-class spells
- **Spell haste cap**: SPA 127 effective value clamped to 50% even when raw items+AAs sum higher; surfaced on the character stats page
- **Clicky duration gating**: item click effects only get AA/item duration boosts when the wielder can actually cast the spell on-class (`ClassLevels[class] < 255`); off-class clickies use base duration

### Item & search UX
- Item detail pages generate Mac-era `itemlink:` URLs (Project Quarm format) instead of modern EQ ones
- Item, spell, and NPC search lists paginate with a "Show more" button instead of dumping unbounded results
- Bard trigger pack ships with a Shroud of Stealth clicky trigger out of the box

### Startup
- App detects a missing or unreadable `quarm.db` at launch and walks the user through manual repair (download from `data-latest`) instead of failing silently
- CSP allows dynamic backend ports on both `localhost` and `127.0.0.1` so the renderer can talk to whichever fallback port the sidecar landed on

## v0.7.0 — ZealPipes Integration, Players Page, Spellsets, App Backup

This is the largest release since v0.6.0 — it pulls in real-time Zeal data over Windows named pipes, adds three brand-new top-level features (Players, Spellsets, App Backup), and substantially polishes the database explorer and NPC overlay.

### ZealPipes integration (live IPC with Zeal)
Real-time data from Zeal over Windows named pipes — replaces the file-export-only model where it can, without removing the file-based fallback.

- **Schema & envelope decoder** (`internal/zealpipe`): typed envelope decoder with stream-decoding via `json.Decoder` (Zeal writes have no inter-envelope delimiter), correct handling of the double-encoded `data` field, and Windows `winio` dialer using `GENERIC_READ` only
- **Discovery & supervisor**: pipe-namespace auto-discovery, supervisor loop with reconnect, `/api/zeal/status` endpoint surfacing live runtime state
- **Detection & onboarding**: `/api/zeal/detect` detects Zeal install; setup wizard shows live detection; first-connect toast guides users into the flow
- **Settings**: dedicated **Zeal integration** section with live pipe status (WebSocket-driven, updates without reload)
- **Stage A — target labels**: forward Zeal target labels to the NPC overlay
- **Stage B — overlay polish**: live target HP bar driven by pipe; pet-owner badge on NPC overlay
- **Stage C — combat attribution**: pipe-driven target and pet attribution for the combat parser (no more guessing pet owners from name conventions)
- **Stage D — spell observability**: pipe-driven cast and buff events for the spell timer engine, including divergence logging when pipe and log disagree
- **Stage E — pipe-source triggers**: triggers can fire on pipe events, not just log lines; editor UI exposes pipe sources
- **Stage F — first-connect polish**: toast notifications, setup-wizard wiring, settings live status

### Players (new)
A `/who`-driven sightings database. Every `/who` you run captures who you saw, when, where, and at what level — and the dataset is searchable across all your characters.

- `/who` and `/guildstat` parsers feed a `players` table in user.db
- Capture: name, level, class (with title alias mapping), guild, race, zone (from `/who` summary), first-seen / last-seen timestamps
- Players page with search, sortable column headers (level, last seen, etc.), guild filter, class title alias filter, "Clear filters" reset
- Selected-player info panel pins on scroll; level history tracked over time
- Themed Clear-All confirmation dialog

### Spellsets (new)
Parse and edit Zeal `_spellsets.ini` exports.

- Backend parser exposes spellsets via API; off-class spell resolution
- Spellsets tab with a read-only viewer, then writer with save/cancel
- Fluid card grid (280px cards), vertically stacked gem slots, inline rename
- Add and remove spellset cards
- Import another character's spellsets from their `.ini` file
- Import blocks ineligible spells (wrong class, too high a level, or not in this character's spellbook)

### App Backup & Restore (new)
- Export the entire app state (settings, triggers, custom trigger packs, etc.) as a single bundle file; restore on another machine or after a reinstall
- Always-visible **App Backup & Restore** section in Settings (separate from the EQ `.ini` config backup manager)
- IPC wiring between renderer and main for export/import file dialogs

### Database explorer
- **Raw Data modal** on item, spell, NPC, and zone detail views — exposes every column for power users; flow fields render column-major to match the pqdi.cc layout
- Item-type labels realigned to the EQMacEmu enum (Quarm's item-type numbering diverges from modern EQEmu starting at 34); type 45 correctly labeled "Hand to Hand"
- Class labels for trainer GMs, bankers, and merchants in NPC detail
- VT Lucid Shard correctly assigned to Ssraeshza Temple (was Grieg's End)

### NPC info overlay
- Loot table toggle with drop rates baked in
- Tightened padding and layout in the popped-out window
- `Atk` field renamed to `Atk/Rd` with a sensible default (1) when unknown
- Dubious-faction con message ("looks at you") now parsed

### Combat & triggers
- Charm pet damage now attributed to the player when the pet name matches the current target (fixes missing damage on enchanter charm pets)
- Cooldown timers for disciplines and long-recast spells in the trigger system

### Settings refactor
- Settings reorganized into 6 category tabs with clearer backup naming
- Confirmation modals trimmed across overlays and spellsets where they were redundant

## v0.7.1 — DPS Bar Theming

- Per-class bar colors in the DPS overlay (sourced from the Settings palette) — at-a-glance class identification across your group/raid

## v0.7.2 — Spell Timer & Log Parser Stability

- **Logparser camp/login follow**: the parser now follows the in-game character across `/camp` → character-select → re-login without losing state, so spell timers and combat tracking survive a swap
- **Spell timer dedup**: zealpipe-divergence log lines are deduped across pulses — no more log-spam when the pipe and log disagree on a long buff

## v0.8.0 — Wishlist, Keyring Tracker, Live Buffs, Canonical Enum Catalog

- **Wishlist** — per-character wishlist tab with drag-reorder; star button on Items DB rows toggles entries on the active character's list
- **Keyring tracker** — per-character `/keys` snapshot ingested from the log; inventory fallback covers keys not yet added to the in-game keyring (Plane of Time, Vex Thal, Grieg's End)
- **Live Buffs in Character Stats** — buffs panel is now driven by the spell timer engine with swappable raid-buff presets per character; confirm-on-edit and remove-buff actions; v1 worn haste recomputed from item wornlevel + spell formula
- **Canonical enum catalog** — every game-data label (item types, NPC classes/races, zones, slot/race/class bitmasks, bane types, body types, expansions, special abilities, tradeskills, spell target types) now lives in a single Go catalog served via `/api/enums`. Frontend consumes the same source, eliminating drift. Includes an `enum-audit` CLI for label verification. Corrected: NPC body types, post-PoP race/class hiding, Quarm-specific SPAs 160 + 500–504, spell target types 0/9/17
- **Vex Thal zone-wide loot overlay** — zone-wide drops show on every NPC in the zone, targeted by lootdrop id with pool names
- **Trigger packs** — full discipline coverage across all melee classes; `dedup_key` field for cross-pack shared triggers; pack-grouped UI with collapsibles, filter, sort, and shared badge; Global Alerts folded into General Triggers; Gift of Brilliance added to Enchanter pack
- **Zeal version warning** when installed Zeal is below the minimum supported version (detected via crash-handler anchor)
- **NPC overlay** resolves corpse targets to the underlying NPC and humanizes loot-table headings
- **Inventory** hide-empty-bags toggle
- **Zones** show bard swarm/warp limits on the zone overview
- **Logging** mirrors backend slog to `~/.pq-companion/logs/server.log` and Electron + sidecar stdio to `electron.log` (3-session rotation)

## v0.8.1 — Wishlist UX Overhaul

- **Wishlist sections are collapsible cards** — toggle via the `+`/`−` button or by clicking the header; the layout (card order + collapse state) persists per character
- **Drag-reorder slot cards** — grip on the left of each card header reorders the section list
- **Expand all / Collapse all** toolbar control
- **All Items view** — flat list of every wishlisted item across slots with free-form cross-slot drag; toggle Category / All items from the toolbar. A single global ordering backs both views so reorders in one are reflected in the other
- Character race displays "Iksar" / "Vah Shir" / "Froglok" instead of `Race 128` and other post-Kunark race IDs

## v0.8.2 — Developer Mode, Key Tracker Rewrites, NPC Overlay Polish

- **Developer mode** — hidden Settings tab unlocked by `Ctrl+Shift+D`. Includes a guarded read-only SQL sandbox (`/api/sandbox`) with 10 curated starter queries, an interactive schema graph, and a curated Mermaid ER diagrams panel. Full-width layout with sub-tabs and results below the query editor
- **Key tracker quest rewrites** — Howling Stones uses the full Key to Charasis quest; Arx Seru uses the 4-shard Praesertum quest; Veeshan's Peak uses the full Key of Veeshan quest; Sleeper's Tomb accepts any one Velious talisman; Sebilis swaps Trakanon's Tooth for the Trakanon Idol quest. Hand of Glory (Charasis internal doors) added. Grieg's End and Grimling pens dropped from the tracker
- **Keyring** tab is first and default; live-refreshes on `/keys` and infers upgraded stages as owned. Corrected Lucid Shard zone mappings for the Vex Thal key
- **NPC overlay** — max mana shown beside HP when > 0; resists reordered to MR/CR/FR/DR/PR with EQ-convention colour-coding; multi-field `special_abilities` entries (e.g. Rampage range) now parse correctly
- **NPC detail page** — new Spells & Procs section with collapsible long cast-spell lists; Escape and outside-click dismiss ability popovers and modals
- **Zeal** — soft update notice and an `ExportOnCamp` warning when the setting is disabled
- **Settings** — EQ client version status panel (drops the unused `eqw.dll` row)
- **Backup Manager** — Open folder button in the header
- **Spell timers** — mez timer defers rendering until the spell actually lands; NPC names normalized on kill match; unmatched kills logged
- **Quarm client-status** uses `FileVersion` (not MD5) as the primary signal, so patch-day MD5 churn no longer flips users to "unknown"
- **Triggers** — positioning button passive while a session is active; positioning card reliably draggable; removed duplicate generic resist/interrupt rules from the Enchanter pack
- **Spells** — class spell list excludes disciplines and entries above level 60
- **Installer** pinned to per-user install so it stops defaulting to Program Files
- **EQ-config backups** directory moved to the user home with a migration from the legacy location
- `quarm.db` DSN now includes `immutable=1` so Program Files installs work without write access

## v0.10.0 — Lockouts Tracker, Real Stat Formulas, Respawn Timers, Multi-Monitor Overlays

- **Lockouts tracker** — new Lockouts page with live `/sll` countdowns; a `/sll` loot & legacy lockout parser feeds a per-character store exposed via the lockout API
- **Character stats from real formulas** — the `eqstat` package ports Project Quarm's player HP/mana/AC/resist formulas to Go; stats are derived on the backend from per-layer totals (with AA passive stat bonuses resolved from `aa_effects`) and the frontend renders the backend-derived stat blocks instead of approximating
- **NPC respawn timers** — new NPC death/respawn timer overlay; Quarm's fast-respawn reduction is applied to death timers
- **Multi-monitor overlays** — the trigger overlay can span all monitors, and overlay windows can be dragged across monitors via synthetic drag
- **Main window state** — persists size, position, and maximized state between launches
- **Combat tab merge** — Combat Log and History combined into one sidebar tab with sub-tabs; game-generated pet names are attributed to their owner, with pet bindings preserved on clear and multi-mob live encounters merged
- **NPC overlay disambiguation** — same-name NPCs are disambiguated by zone and player position using a captured Zeal player snapshot (`GetNPCVariantsByNameInZone`); the panel renders the variant set for ambiguous targets, and the popped-out window handles `#`-prefixed same-name rows and their special abilities
- **Wishlist on the NPC overlay** — wishlisted drops are highlighted in the loot section; a `wishlist:changed` WS event broadcasts on add/remove
- **Explorer canonical rows** — duplicate-name items and spells collapse to a single canonical row with links to the variants on the detail pages
- **Key tracker** — shows the bag/bank location of held key components
- **Locked overlays interactive on hover** (#127) — locked overlays go fully interactive on hover for scrolling and per-row actions
- Charm spell timers cleared on charm-break, kept when an unrelated mob dies, and no longer spawn phantom duplicates; detrimental timers drop on a Zeal corpse target
- Other players' clickies and NPC self-buffs no longer flood the buff overlay; combined-name pack triggers dedup against spell-landed by `SpellID`
- Character Info resist order matched to the NPC overlay (MR/CR/FR/DR/PR); Defense skill uses the correct `skill_id` for AC
- Debuff `cast_on_other` patterns broadened and bard song durations corrected across all class packs; installed packs migrated to the broadened patterns
- Overlay positions preserved across auto-updates (#126); popout windows defer show until ready-to-show to remove flicker (#125); duplicate WebSocket connections no longer race on mount (#124)
- NPC run speed % and level-scaled movement spell range fixed; run speed now shows on the popped-out overlay
- Clarified confusing "Scheduled" labels in the config backup list

## v0.11.0 — Recipes Browser, Accessibility, Stat Breakdowns

- **Recipes browser** — new Recipes page in the database section backed by tradeskill recipe queries and API; combine-station containers are named instead of labelled "(combine container)", and item detail pages gain a Tradeskills tab listing every ingredient of the recipes an item is used in
- **Favorite recipes** — a global favorite-recipes store and API to pin frequently-used combines
- **Accessibility** — app-wide zoom and a high-contrast text mode in Settings for readability, with the high-contrast preview no longer reverting before save (#130)
- **Spell acquisition sources** — a "Where to get it" button on the spell checklist surfaces where each spell can be obtained, consolidated into a single spell-acquisition view
- **Trigger capture substitution** — regex capture groups can be substituted into trigger action text (#132)
- **Character stat breakdowns** — hover popovers detail the sources of Haste, Spell Haste, Damage Shield, ATK rating, and HP/mana regen (#128), replacing the laggy native-title tooltip
- **Per-overlay lock behaviour** — each overlay's locked-mode behaviour is configurable in the Overlays tab, wired through the lock hook and persisted in config
- Buff durations ported to the EQMacEmu `CalcBuffDuration` formulas, fixing Forlorn Deeds and other spells that showed incorrect durations (#131)
- Zeal `/outputfile` exports recognized in both naming formats (#133)
- Fletching Mastery no longer offered as an AA to non-ranger classes (#134)
- Trigger overlay no longer steals game focus; Set Position is recoverable on multi-monitor setups, with corrected Escape semantics and teardown; Escape bound as a universal modal-close fallback
- Instant-clicky spell timers resolve land collisions via item lookup; self timers clear on your own death
- NPC run-speed percentage corrected to the NPC-scale player base
- Back navigation preserves search and drill-down state and steps through item selections across explorers
- Duplicate-name items collapse in spell cross-references

## v0.12.0 — CH Chain Overlays, Loot & Chat Trackers, Shopping Routes

- **CH Chain & Metronome** — a Complete Heal chain matcher and `ch_chain` timer category (backend) feed a CH Chain overlay window with cast-to-land bars, live measured cadence, and a stall indicator, plus a personal CH metronome overlay; both are first-class dashboard panels with their own Overlays toggles, and the default CH-chain pattern was broadened per user feedback
- **Loot Tracker** (#135) — a dedicated Loot Tracker page logs drops as they happen, with clickable items (detail popup) and zones (jump to the Zone browser)
- **Chat History** (#136) — the Tell Tracker for direct player-to-player tells grew into a full multi-channel Chat History with per-character tabs, chat-style conversation threads, tighter tell bubbles, and a live backfill progress meter
- **Shopping route planner** — pick spells on the checklist and the app plans an efficient vendor shopping run: a pure greedy set-cover solver, a batched `GetSpellVendorOptions` query, a `POST /api/spells/shopping-route` endpoint, distance-aware sourcing, Druid/Wizard teleports modeled as a Nexus hub, a Plane of Knowledge toggle, town exclusion, and alignment/start-zone ordering; route panel controls let you exclude spells, filter towns, and set the start zone
- **NPC caster summary** — NPC pages and the NPC overlay headline an NPC's class, key procs/highlights, and signature spells (collapsing the full list), with clickable proc/signature spells; the overlay also gains an optional Faction section with a config toggle and migration
- **Rechargeable Items** — the inventory tracker adds a Rechargeable Items section, and limited-charge clicky items show their remaining charge count
- **Log Backfill** — unified into the Logs tab and now runs in the background with a bottom progress bar, plus a 30-day log trim and wizard-driven backfill; the Logs tab adds log/Zeal status toggles, wizard diagnostics, and missing-log notices
- **Navigation settings** — a new Settings → Navigation tab hides and reorders sidebar tabs
- **Spell checklist** — added a spell-name search filter and per-spell selection for shopping runs
- **Gear layouts** — swap gear-display layouts between the Gear tab and the Inventory tab
- **Pop Out All** respects dashboard visibility toggles, only opening dashboard-visible overlays
- Skill Tracker (per-character skills tab, caps + specialize lock, Log Backfill support) is present but gated behind a `DEV_SKILLS` flag — no reliable snapshot source yet
- Ear, Ring, and Wrist slots no longer show empty for Zeal `_pq.proj` exports — format-1 equipment slot names are normalized (#137)
- Corrected Offense/weapon `skill_id`s used for the ATK rating
- Chat History no longer black-screens with no chat rows, double-loads its spinner, or shifts layout on load
- Fixed a Primal Avatar crash from an empty buff-modifier resolution and hardened the Spell Modifiers panel against bad resolutions
- Ambiguous Shissar/Brood self-lands resolve to the correct targeted timer
- Duplicate-named bosses headline the strongest matching NPC and collapse the rest
- Switching between items/spells/NPCs/zones no longer flickers the detail panel

## v0.13.0 — Gear Upgrade Finder, Quests, Trigger Rework, Custom Timers, Log Replay

- **Gear Upgrade Finder** — a per-character, per-slot upgrade scanner backed by
  a cap-aware scoring engine (255-stat-cap aware; HP/mana/AC scored uncapped),
  editable per-class weights with persistence, an all-slots overview endpoint
  showing the best pick per slot, worn ATK and cap-aware haste scoring, weapon
  DPS (ratio) scoring so melee offhands rank correctly, per-character priority
  focus effects (score bonus + badge), and a slot-scoped wishlist with stars on
  suggestions; Planes of Power gear is hidden unless `pop_enabled` is on, and
  item era is derived from quest scripts to fix gear-finder era leaks
- **Quests** — self-contained quest walkthroughs built into the app: a Quests
  section in the database explorer, a Quests tab on item detail (rewards +
  turn-ins) backed by `GET /api/items/{id}/quests`, and full quest-chain to-do
  lists for multi-step keys
- **Trigger & regex rework** — multiple regex patterns per trigger with per-row
  toggles, built-in `{c}`/`{target}` tokens with GINA-style pattern
  compatibility, custom categories with drag-and-drop reordering and pack-origin
  tagging, target-name capture into trigger-driven timers, per-pattern timer
  overrides + capture-keyed timers, assist-call triggers that also fire on kill
  calls, and seven built-in community trigger packs with shared class CC-break
  alerts
- **Custom timers** — manual countdown timers with a dedicated overlay and
  durations pulled from capture groups
- **Log replay & browse** — replay historical log segments through the live
  pipeline to test triggers/overlays, plus a read-only Browse mode for viewing
  logs out of game
- **Navigation rebuild** — collapsible sidebar sections with character pages
  nested under each character, and smoother sidebar scrolling
- **Overlay controls** — a global Position-overlays edit mode and a Manage
  overlays menu on the dashboard, a "Display only" click-through HUD lock mode,
  one-click reset to recover an off-screen/locked overlay, customizable trigger
  alert text style (color, glow, font, size) with a live preview card and
  one-click Reset Style, optional fade-out of overlay chrome with a configurable
  delay, and per-overlay pop-out buttons in the Settings lock-behaviour card
- **Player tracker** — per-player notes and a PVP flag, a sound + on-screen
  warning when a PVP-flagged player appears in `/who`, automatic tracking of
  tells and group joins, a global toggle to disable the PVP warning, and Show
  More pagination instead of a silent 500 cap
- **Combat meter** — a Combined (pooled) view across fights, a "Last 20 mobs"
  rolling-average scope, a clearer Per Fight / All Fights switch, expanded
  per-pet damage, and spell/melee crit counting
- **Inventory** — hide empty bags by default (persisted), scope the tracker to
  imported characters with an opt-in toggle, flat cross-character search
  results, and an item Characters tab showing which characters hold an item
- **NPC overlay** — a player info + timers tab when you target another character
- **Settings** — settings now autosave on change (Save/Discard buttons removed),
  a new About tab linking Discord/Ko-fi/GitHub/website, and donations moved from
  Buy Me a Coffee to Ko-fi
- **Planes of Power preview** — a backend era package and `pop_enabled`
  preference gating the level cap and content, with frontend era gating and a
  PoP preview toggle
- Native HTML5 drag-and-drop (trigger reorder/category moves, wishlist
  reordering) now works on Windows — it was silently broken by the title-bar /
  sidebar `-webkit-app-region: drag` regions
- Buff-duration modeling corrected: SPA 137/141 focus limits enforced, AA
  duration extensions applied to off-class clickies, focus SPA 134/139 limits
  use the caster's class level, and the Permanent Illusion override is honored
- CH chain matches your own shout/OOC casts, and upgrade configs pinned to an
  outdated default pattern are migrated
- Spell timer overlays (detrimental, buff, CH chain) scroll again when popped out
- Smaller fixes: spellset edit-state alignment and an unresolvable-ID re-fetch
  loop, a log-replayer crash on stop, out-of-order quest search results, and a
  black screen when switching to a character with an empty gear slot

## v0.14.0 — Threat Meter, Trader Tracker, Resist Calculator, Charm Pet Finder, Multi-Format Trigger Import

- **Threat Meter** — a personal, per-mob hate estimator built entirely from
  your own log lines: observed damage, spell instant-hate (SPA 92), standard
  hate, hate-modifying buffs (SPA 114/130), heal and miss hate, and feign-death
  resets, with a live rolling-window hate-per-second readout measured on a
  receive clock. Surfaced as a dashboard card and a pop-out overlay window
- **Trader Tracker** — infers your Bazaar sales by diffing your Trader's Satchel
  between inventory exports, captured automatically by a background poller or
  from manual `/output` exports, so you can see what sold while you were away
- **Resist Calculator** — estimates a spell's land chance against any NPC by
  porting EQMacEmu's resist check and enumerating the full roll distribution,
  with a resist-debuff section (level-scaled magnitudes), immunity and
  charm/mez/fear level-cap gating, and a searchable NPC target picker
- **Charm Pet Finder** — lists charmable NPCs per zone, class, and spell, ranked
  by DPS with land-chance odds (reusing the resist engine) and level-cap
  warnings, gating charm spells by Quarm class level
- **Multi-format trigger import** — a unified Import Triggers wizard that
  detects, previews, and commits GINA, EQNag, EQLogParser (`.tgf`), and PQ
  Companion trigger packs into a chosen category
- **Trigger anti-spam** — per-trigger refire cooldown (lockout) and a separate
  repeat-audio cooldown to tame bursts of duplicate alerts, plus a "Copy to
  Clipboard" trigger action
- **Log Feed** — right-click a line to "Play from this point", an opt-in "Raw
  lines" toggle so live search finds any line, a visible play button, and
  replay file/date/time selections that persist across navigation
- **Custom timers & overlays** — per-trigger timer bar color with a global timer
  appearance setting and a quick-add color picker, optional "keep expired
  timers" overdue reminders, NPC overlay target pin/lock during target swaps,
  overlays that restore on launch, and a fading-soon alert seeded when creating
  a trigger from a spell
- **Items & character** — weapon damage ratio on item detail, and natural
  (level/race) HP regen added to character stats
- Spell-detail effect ranges and resist magnitudes now level-scale correctly
  and respect the PoP era cap
- Fixes: main window keeps its size/position on a secondary or mixed-DPI monitor
  (Windows); mez/charm/root break triggers no longer stack multiple sounds for
  one break and trigger sounds no longer cut off mid-play; GM-only items (e.g.
  the Red Glowing Robe) are hidden from item queries and gear suggestions;
  Flowing Thought counts flavor-named worn FT effects; Log Feed browse search is
  fast and cancellable on large logs

## Unreleased — Stability, Performance & Hardening Pass

A full-app code-review pass focused on correctness, raid-time performance, and
hardening — no new features, but a broad sweep of reliability fixes.

- **Reliability** — settings are now saved atomically, so a crash or power loss
  mid-save can no longer corrupt `config.yaml` and leave the app unable to
  start; concurrent settings writes no longer revert or silently wipe each
  other's values; if the background service fails to launch (usually antivirus
  quarantine), you now get a clear recovery dialog explaining how to fix it
  instead of a blank window; a failed backup *import* now restores your original
  data instead of appearing to lose it; and deleting a character now removes all
  of its associated data (AAs, tasks, wishlist, etc.) instead of leaving orphans
- **Fewer duplicate alerts** — fixed a WebSocket reconnect edge case that could
  duplicate the live connection, which doubled meter/log updates and could fire
  trigger alerts twice (a likely contributor to "audio alerts multiply" reports)
- **Raid-time performance** — the DPS/HPS meter now coalesces its live updates to
  once a second instead of re-sending the whole state on every hit during AoE
  spam; unclassified log lines are matched far faster; per-line database writes
  no longer stall behind slow searches; and the CH metronome, roll tracker, NPC
  overlay, and DPS pop-out no longer re-render when idle
- **Database explorer accuracy** — a zone's NPC list no longer includes unrelated
  mobs from other zones; item and spell "found in" links now point at the right
  zone (e.g. Sea King → Erudin, not Erud's Crossing); and name lookups are
  index-backed (takes effect with the next game-database update)
- **UI fixes** — search boxes across Items, Spells, NPCs, Zones, Recipes,
  Players, Loot, Chat, and global search no longer flash stale results when a
  slower earlier request lands late; Combat History pagination is race-free; the
  "Searching…" state can no longer get stuck; Combat Log rows keep the right
  expanded state when two mobs are pulled in the same second; and the
  database-explorer Back/Forward buttons track correctly
- **Security hardening** — the internal audio file handler is confined to audio
  files only, all app windows now run sandboxed with locked-down navigation and
  external-link handling, the Zeal file writers reject path-traversal in
  character names, and the background service now shuts down if the app is
  force-killed instead of lingering
- **Fewer misleading errors** — API endpoints now distinguish "not found" from a
  real database error (so a locked database no longer reads as "no upgrades" or
  "no AAs"), and error messages containing Windows paths are always valid JSON

## v0.16.0 — Tradeskill Leveling Planner, Combine Success Calculator, Bandolier & Macro Editors, Tanking View

- **Tradeskill Leveling** — a new page that computes a staged plan to raise any
  tradeskill from your current skill to a target, choosing recipes by skill-up
  band and total cost, with recursive sub-combine costing that accounts for
  intermediate items you must craft and warns when a step crosses into another
  tradeskill. As of v0.17.4, paths are a hand-curated Recommended path per
  trade (derived from community guides, cross-verified recipe-by-recipe
  against quarm.db and era-checked against real fishing/forage/loot-table
  data) covering all 12 disciplines, plus a persistent, searchable
  build-your-own Custom path — replacing the original DB-derived DP solver's
  "fastest"/"cheapest" modes, which skewed toward recipes the database alone
  could see and missed farmed materials tried-and-true guides account for
- **Combine success calculator** — the Recipes page now shows per-recipe success
  and failure percentages from your skill and crafting-stat gear (ported from
  EQMacEmu), including the trivial breakpoint where combines can no longer fail
  and a skill-up chance estimate. Jewelcraft, Alchemy, and Poison Mastery AAs
  and Maelin Starpyre's skill-up buff are applied automatically, with a
  gear-modifier picker and modifier-slot tooltips
- **Tradeskills tab** — characters now display their trained tradeskill values
  from the Zeal 1.4.3 quarmy export, classifying class- and race-locked
  untrained skills
- **Bandolier & Macro editors** — now public. Edit your Zeal weapon-swap
  bandolier sets (guarded to gear you own and can equip, gated by class, race,
  and level, with item hover cards and a per-character preferred storage bag)
  and your in-game social macros (a surgical `[Socials]` editor that preserves
  the rest of the file), including a new `/cancelbuff` builder that turns a
  buff-name search into cancel-by-name macro lines. Macros can be imported from
  another character
- **Tanking view** — the character Stats tab now splits avoidance vs.
  mitigation, models the mitigation softcap and melee hit chance, and folds in
  Combat Stability and Combat Agility AAs
- **Stat bars** — base attributes now show their base value plus the green AA
  bonus separately, with a tooltip explaining the source, and food/drink stats
  are applied to equipped totals
- **EQ client check** — Settings version-checks `eqw.dll` (EQW-TAKP) alongside
  the eqgame.dll / Zeal checks
- Fixes: an empty tradeskill leveling plan no longer black-screens the page;
  custom trigger alerts show the captured target, not just pack triggers; the
  regex editor accepts Go inline-flag patterns like `(?i)`; buff stat bonuses
  scale with level so buffed HP matches in-game values; distinct same-named
  items stay visible in search and gear upgrades; copied target stats drop
  crowd-control immunities; and the spell-modifiers view returns empty instead
  of erroring when no Quarmy export is present

## v0.16.1 — Piper TTS, Macro Editor Redesign, Cultural Recipe Awareness

- **Piper TTS** — trigger text-to-speech alerts can now use a
  locally-installed Piper neural voice instead of the browser's built-in
  speech synthesis. PQ Companion detects your Piper executable and voice
  model, spawns it to synthesize speech (with an optional warm-process mode
  to avoid cold-start lag on every alert), caches generated audio by
  content hash, and falls back to the browser voice if anything goes
  wrong. Piper is a user-installed external tool (like Zeal/EQW) — nothing
  is bundled. Configure it from Settings → General
- **Macro editor redesign** — the in-game macro grid now mirrors
  EverQuest's actual 2-column social layout, with drag-to-rearrange slots
  and a one-click reset back to the page 1 defaults
- **Cultural recipe awareness** — the recipe browser and Tradeskill
  Leveling planner now flag race-locked cultural recipes so a plan never
  steers you into a combine your character's race can't perform
- Fixes: Key Tracker counts keys on your key ring (not just inventory
  copies) as keyed; Gear Upgrade Finder remembers your sort order across
  tab switches and Flowing Thought AC headroom only counts a worn copy;
  the combine success calculator reports the failure floor at max skill
  instead of current skill; and Maelin Starpyre's skill-up buff only
  boosts the failure-path skill-up chance, matching its actual effect

## v0.17.0 — Item Compare, Custom Timer Windows, Wishlist Alerts

- **Item Compare** — compare items side-by-side from the item detail view,
  including a mode that compares a candidate item against whatever a
  character currently has equipped in that slot
- **Custom Timer Windows** — named custom timer overlays reached full
  dashboard parity: multiple simultaneous windows, a Timer Groups UI to
  organize triggers by window, per-trigger pin to keep a timer atop other
  overlays, and a working close (X) button on each window
- **Wishlist alerts** — a synthetic trigger fires when a wishlisted item
  appears in the combat log, with alert config hidden until the feature's
  master toggle is enabled
- **Recipe inventory status** — the recipe browser flags which components
  of a combine you already have versus what's still missing
- **Ring War signature-spell warnings** — the Raid Alerts trigger pack adds
  recast warnings for raid boss signature spells
- **Sidebar favorites** — pin frequently used nav items to the top of the
  sidebar
- **Macro move/copy** — move or copy macros between pages via an explicit
  picker (replacing cross-page drag), with a Replace option alongside Swap
  when the target slot is occupied
- **Pop out all overlays** — one-click sidebar toggle to pop out every
  dashboard-visible overlay at once
- **Overlay text alignment** — left/center/right anchor option for pinned
  overlay text alerts
- **Stat overage display** — the character stat panel shows how far gear
  pushes a stat past the level cap instead of silently capping the number
- Fixes: the installer no longer wipes the updater cache mid-update; the
  NPC overlay surfaces script-spawned NPC variants that name lookup was
  missing; NPC-only spells now appear in global search and the All Classes
  filter; respawn timers retry `#`-prefixed `npc_types` names; the log
  parser tolerates the active eqlog file being deleted or renamed while
  tailed; raid signature-spell alerts no longer stack on AE casts; the NPC
  overlay no longer guesses a raid boss's variant by pulled position;
  Group Member Died no longer misfires on 3+ word victim names; Roll
  Tracker recognizes x11-style suffix shorthand; log feed replay play/stop
  buttons no longer stick at 10x speed; replay dispatch uses real time so
  timers don't expire on arrival; the target overlay no longer gets yanked
  off a manually-selected PC by DoT combat lines; fading-soon TTS alerts
  correctly resolve capture groups; Piper TTS playback queues so
  overlapping triggers don't talk over each other; and threat credits hate
  from a superseded pending cast instead of dropping it

## v0.17.2 — Tradeskill Per-Stage Detail, Threat Meter Refinements, Copy Buttons

- **Tradeskill per-stage detail** — the Tradeskill Leveling plan now shows
  each stage's ingredients, success chance, and success% inline, and
  Custom mode is now a distinct, resettable view (rather than mutating the
  default plan) for routing around excluded recipes
- **Rogue Evade threat modeling** — the personal threat meter rescales the
  current target's hate when Hide is used mid-combat, matching Evade's
  actual effect
- **Raid threat departure reset** — a raid member's hate zeroes out when
  ambient portal text shows them leaving the zone (evac, succor, CoTH,
  circle)
- **Roll Tracker: Copy Pick Order** — copy the full roll ranking, not just
  the winner, to paste in game
- **Combat History copy button** — copy a per-fight DPS summary directly
  from combat history
- **Recipe holdings display** — the recipe browser shows owned quantity
  with an expandable breakdown across storage locations
- Fixes: Roll Tracker recognizes tier letters glued directly onto roll
  numbers; wishlist watch alerts filter out focus/clicky procs and
  correctly enumerate multi-character wishlists; hate modifiers (Subtlety
  AA, Visage) no longer shrink aggro-shed spells like Concussion; EQ
  clipboard paste is capped at a unified 400 characters across all copy
  buttons, matching the game's actual limit; and the class spell
  checklist no longer flags innate/AA-only spells as missing from a
  vendor

## v0.17.3 — Lockout Auto-Capture, Compressed Log Backups

- **Lockout auto-capture** — lockouts are now recorded the instant a kill
  notice lands, instead of waiting for a manual `/sll`; `/sll` remains
  authoritative and overwrites auto-captured rows with second-precision
  data on the next full snapshot
- **Smaller log backups** — Archive & Purge now writes a compressed
  `.bak.zip` instead of a raw text copy, and a new Export Debug Logs
  button (Settings > Advanced) bundles the app's logs into one file for
  bug reports
- Fixes: the personal threat meter now credits a successful Taunt; two-word
  attack verbs like "harm touch" no longer mis-parse into a garbled
  phantom mob name, and Harm Touch's real damage is credited to threat;
  NPC search no longer filters out real named/scripted mobs with a `#`
  prefix as placeholders; and self-authored raid chat tells are parsed
  correctly instead of being silently dropped

## v0.17.4 — Curated Tradeskill Paths, Accuracy Fixes

- **Curated tradeskill paths** — the leveling planner's DB-derived solver
  is replaced with a hand-curated Recommended path per trade
  (cross-verified against quarm.db and real drop/fishing/forage tables),
  plus a persistent, searchable Custom path across all 12 disciplines
- **Trigger overlay Monitor shortcut** — the overlay text action now
  deep-links to Settings > Overlays' monitor picker
- Fixes: Gear Upgrade Finder nets out the equipped offhand's stats when
  scoring a 2H weapon candidate instead of scoring it as a pure upgrade;
  ranged-spell immunity ("belly caster") now shows up on overlay badges
  and the clipboard tag list; fixed a race where a kill notice's lockout
  write could stall the log tailer, intermittently freezing Roll Tracker
  and other live features until restart; and Archive & Trim now refuses
  to run while the log is still being actively written to

## v0.17.5 — Log Tailer Reopen Fix

- Fixes: the log tailer now detects when the active eqlog file is deleted
  and recreated at the same path (e.g. clearing a corrupted log) and
  reopens it, instead of silently freezing on the old file until PQ
  Companion is restarted

## v0.17.6 — CH Metronome Shared State, NPC Overlay Boss-Variant Fix

- Fixes: the CH Metronome overlay and dashboard panel now share the same
  learned chain-call-number state, fixing cases where the popped-out
  overlay would stop flashing reliably (or need to relearn from scratch
  after every reopen) even though the CH Chain window kept counting
  normally; the NPC overlay no longer picks up decoy/placeholder
  `race=127` rows when looking up boss variants, which could previously
  outrank the real boss's stats (e.g. Rhag'Mozdezh) in the lookup

## v0.17.7 — Faction Tracker, CH Chain Possible-Miss Detection, Kokoro TTS

- **Faction Tracker** — per-character tracking of every faction ever
  killed toward or `/con`'d, the same "record everything encountered"
  approach as the Lockout and Player trackers. EQ never logs a faction's
  absolute value, so this is always an estimate: a running better/worse
  tally with a best-effort point estimate when a change correlates to a
  resolved kill (`npc_faction_entries`) or an exact quest-turn-in delta
  (parsed from quest script dialogue), plus a 9-segment `/con`
  disposition bucket bar per faction (flagged suspect when the reading
  was taken while illusioned). Progress persists in user.db across
  restarts and character switches. Pinning a faction (search + star) is
  purely a display favorite — unpinning never deletes tracked history,
  and searching surfaces any faction's known data whether pinned or not,
  even for a non-active character. Log Backfill support scans existing
  `/con` history to seed a baseline. Promoted out of Developer > Flags to
  a permanent nav item in v0.22.0.
- **CH Chain possible-miss detection** — each chain callout's captured
  target is watched for Complete Healing's heal-landed bystander text
  (and optionally Superior Healing's for Druid DCH slots); if it never
  arrives before the cast window elapses, the CH Chain overlay bar
  renders red instead of silently expiring, surfacing fizzles,
  interrupts, and skipped casts.
- **Kokoro TTS** — a second local text-to-speech provider alongside
  Piper. Kokoro talks to a self-hosted Kokoro-FastAPI server over HTTP
  (e.g. `docker run`) instead of a spawned executable — enable it, enter
  the service URL, and the voice dropdown populates live.
- **"What's New" popup** — a one-time popup after an update listing
  every release since the version last seen, with a "don't show this
  again" checkbox. Settings gains a Changelog tab with the full version
  history.
- **CH Metronome audio/TTS alerts** — optional sound or spoken cues for
  countdown start and "cast now," reusing the existing sound/TTS picker;
  fires regardless of whether either metronome overlay is open.
- **Zone drop pagination** — the Drops tab now pages past the previous
  500-item hard cap instead of silently truncating.

## v0.18.0 — Spell Emote Customizer, Trigger Category Export, CH Chain Fix

- **Spell Emote Customizer** — developer-mode users can edit the
  client-visible chat emotes in `spells_en.txt` from Settings >
  Developer > Spell Emotes, or inline on the Spells page. Lets you
  disambiguate emotes several spells share verbatim (e.g. slows' "
  yawns.") or add one to a spell that ships with none (e.g. Divine
  Aura). Overrides are stored structurally in user.db rather than as a
  raw file diff, so they survive a server patch republishing
  `spells_en.txt` — a watcher detects the external change and offers to
  re-apply customizations on top of the new file. Backed by pristine
  default and edited backups with a per-spell field-level diff view.
  Hand-edits made to `spells_en.txt` before ever using the customizer
  are detected on first bootstrap and offered for import (per-spell
  diff, Import All, or Not Now) instead of being silently baked in as
  the "pristine default" and wiped by the next patch. Editing an emote
  also surfaces any trigger whose regex pattern was written against the
  old text — like the built-in Caustic Mist / Putrefy Flesh trigger —
  and proposes a diff to apply, never an automatic bulk rewrite.
- **Trigger category export** — export a single custom category (e.g.
  "Raid Triggers") as its own shareable trigger pack via a per-category
  Export button, instead of only export-all-or-nothing.
- **CH Chain accuracy fix** — possible-miss detection now confirms
  casts by caster identity instead of by target, fixing false-positive
  flags in multi-cleric raids where every cleric heals the same tank.

## v0.19.0 — Live Maps, Discord Voice Overlay, Zone Loot Lockouts

- **Live Maps** — a rendered zone-geometry map system built from a Go
  port of the .s3d/WLD client-file reader (`cmd/mapgen`), writing
  walls, floors, and depth-tinted contours to `maps.db`. A standalone
  Maps page and a Map tab on every zone share one panel, with Outline
  and Detailed display modes, live player position via the Zeal pipe, a
  popout overlay window, and user-authored annotations/markers that
  also write back to the in-game `/map`. NPC spawn points render with
  patrol routes and trap markers, and a user-installed Brewall-style
  map pack can be rendered as a third mode alongside the built-in ones.
- **Discord Voice overlay** (#150) — a popout overlay embedding
  Discord's own hosted StreamKit Overlay page (Discord declined the
  local RPC approach originally requested), showing a live
  voice-channel roster with a speaking highlight. Supports multiple
  named links, adjustable content-area transparency, and full Pop Out
  All / Close All Popouts integration.
- **Zone Loot Lockouts** — a per-zone sub-tab showing every character's
  loot-lockout status at a glance, alongside log-based backfill support
  for the existing Lockout Tracker.
- **CH Chain possible-miss detection** now also catches interrupted
  casts, not just missing heal-landed confirmations.
- **Discord webhook trigger action** — triggers can fire an outbound
  Discord webhook post directly.

## v0.19.1 — Progression Recap, Custom Timer Stacking

- **Progression Recap** — a new first tab on Character Info showing
  rolling 7/30/90-day level, AA, spell, and skill progression, either
  for the viewed character or ranked most-active-first across all
  tracked characters. Backed by a new event journal fed from the live
  log and log backfill, plus a periodic snapshot of coin/totals from
  Quarmy exports (data the log itself can't reconstruct). Active Days
  is now sourced from real login activity instead of milestone days,
  and an embedded Loot panel scopes results to loot the character
  actually picked up.
- **Custom timer stacking** — an opt-in per-trigger setting gives each
  firing of a custom timer its own independent bar instead of
  overwriting the existing one on a repeat match, for cases like
  respawn timers on multiple same-named mobs.
- Timer Bar Fill gains a 0–100% opacity slider alongside the existing
  Faded/Solid/None presets, shared across all timer overlay types.
- Maps: a toggle keeps POI pins (zone lines, succor points) visible at
  full opacity through the depth/z-height fade.

## v0.19.2 — Native Detrimental Timer Alerts

- **Fading-soon alerts for native Detrimental timers** — debuff/DoT/mez/
  stun timers built directly from log lines (not just trigger-driven
  ones) can now sound/speak a fading-soon warning, via a new
  `Preferences.detrim_timer_alert` global default mirroring the
  existing custom_timer_alert/respawn_alert pattern. Configurable in
  Settings > Overlays.

## v0.19.3 — Zone Lockouts Overlay, App Backup Portability, Signature-Spell Caster Binding

- **Zone Lockouts overlay** — a dashboard panel and floating popout
  showing the active character's loot-lockout status for every
  raid-target boss in the current zone, following the existing overlay
  pattern (respawn timers). Zone comes from the live-map Zeal pipe
  feed; lockout data reuses the existing per-zone lockouts endpoint and
  WebSocket event, so no backend changes were needed.
- **App Backup transfers overlay layout and sounds** — the `.pqcb`
  bundle format bumps to v2 (v1 bundles still import cleanly) and now
  also carries spell-timer thresholds, sidebar favorites, dashboard
  layout, popped-out overlay positions, `config.yaml` (merged, with
  machine-local paths re-validated against disk), and any custom
  trigger sound files, instead of dropping everything but `user.db`
  and the EQ config backup zips on a move to a new device.
- **Signature-spell timers bind to the real caster** — a new cast-start
  correlator watches raid bosses' "begins to cast" lines and matches
  them by timing to the land-text trigger fire, so timers for spells
  like Fling/Silence/Caustic Mist (which only log the victim) bind to
  the actual caster instead of the player's live target. Falls back to
  the old target-guess when no matching cast-start line was observed.
  The NPC Timers tab badges these caster-bound rows "Cooldown" to
  distinguish them from ordinary debuffs.
- **Manual Fast/Normal respawn-timer toggle** — the Respawns overlay
  (dashboard card and popped-out window) can force newly-started
  timers to skip Quarm's fast-respawn reduction. As of the Oct 2026
  server patch that matches only the Guild-1 PvP instance (open world
  and ordinary guild instances both use the reduction), which can't be
  automatically detected (see `LIMITATIONS.md` §4.1–4.2).
- **Spell Checklist flags owned-but-unscribed scrolls** —
  cross-references the viewed character's Zeal inventory export (all
  characters' bags and bank) against `items.scrolleffect`; hovering the
  badge lists every character and slot the scroll was found in.
- Zones overview shows each zone's minimum entry level; an item's Drops
  From table shows a Min Lvl column when a source has a
  `lootdrop_entries.min_looter_level` restriction.
- Potions no longer show up as Rechargeable in the Inventory Tracker
  (itemtype 21 excluded from the maxcharges/clickeffect heuristic — 238
  of 481 matches were mislabeled); the same heuristic now badges the
  item detail Charges row.

## v0.20.0 — Weapon-Style Filter, Spell-Timer Scope Accuracy, Game Data Refresh

- **Weapon style filter (Gear Upgrade Finder)** — a Primary-slot "Weapon
  style: All / Dual wield / Two-handed" selector filters candidates by
  `isTwoHander` before scoring, for classes that never switch hand
  styles regardless of stats. Applies to both the by-slot finder and
  the Overview sweep. Fixed alongside: `isTwoHander` was checking
  whether `items.slots` set both the Primary and Secondary bits, which
  live data showed was backwards — real 2H weapons carry only the
  Primary bit; ordinary 1H and Monk Hand-to-Hand items carry both.
  Switched to `items.itemtype` (EQMacEmu's actual 1H/2H classification).
- **Anyone scope now covers detrimentals** — previously detrimentals
  (debuff/dot/mez/stun) always used cast_by_me semantics regardless of
  the chosen tracking scope. `scope=anyone` now lifts the caster
  restriction for detrimentals too, relying on the (renamed,
  dual-purpose) class filter to keep the overlay from filling with
  every class's debuffs.
- **cast_by_me tightened to exact target match** — previously compared
  only spell name + a 30s window. Single-target spells now also
  require the landed target to match the Zeal pipe's cast-time target
  when one was recorded, cutting down on other players' casts of the
  same spell being misattributed to the local player. Group/AE spells
  and pipe-less setups keep the name+window heuristic.
- **Per-character scoping for buff/detrimental overlays** — timers can
  be scoped to only the active character's own casts.
- **CH Metronome** — per-position badge colors, smoother exit
  animation, Timer Bar Fill opacity slider now respected, and a fix
  for configured delay distorting anchor-position acceptance.
- **Signature-spell caster resolution** now prefers the player's live
  target over the cast-correlation fallback when the live target is
  itself a valid, recently-observed candidate.
- **Game database refreshed** to the 2026-08-23 Project Quarm dump
  (from 2026-03-20). Schema unchanged; content delta is narrow — 80
  items table rows corrected (nodrop/wornlevel/proc/casttime/price
  fixes, 1 new item), 2 new tradeskill_recipe_entries, 1 loottable
  rebalance, 1 spawn2 point enabled. Verified via full row-level diff
  and the backend test suite against the new db.

## v0.21.0 — Zeal 1.4.6 Adoption: Unspent AA, Stat Snapshots, Group Map, Raid Roster

Adopts Zeal v1.4.6 (PR #229): the named pipe now carries spawn ids on the
player / target / pet snapshot and on every raid- and group-roster member.
The decode layer takes all of it (`zealpipe.Player.{SpawnID,TargetID,PetID}`,
`DecodeRaid` / `DecodeGroup`); every consumer degrades to the prior
name-based path when a field is nil, so older Zeal is unaffected.

- **Unspent AA points** on Character Info → AA. Read from the pipe's
  `CurrentAAPoints` label (71), with the "You now have N ability points."
  log line (`EventAAGain`) as a stale fallback. Persisted per character
  (`characters.unspent_aa` / `unspent_aa_at`, additive migration, -1 =
  never seen); `SetUnspentAA` only writes a newer-or-equal timestamp so a
  stale source can't clobber a live one. Shown with an "as of" time since
  spending is never logged.
- **Stat Snapshots** (`internal/mystats`) — a line-stream parser for Zeal's
  multi-section `/mystats` block (Misc / Defensive / per-weapon Melee),
  best-effort with the raw block stored for re-parse. Consumer buffers the
  block from its `---- Misc stats ----` marker, closes it on the next
  non-matching line / new block / >5s gap, stores one row per capture in
  `character_stat_snapshots` (raw text + parsed JSON, byte-identical
  back-to-back de-duped). `GET/DELETE /api/characters/{id}/stat-snapshots`;
  capture is automatic from the log (live + replay). Character Info tab
  diffs two captures field-by-field with plain-English labels. Closes #154.
- **Dire Charm in the Charm Pet Finder** — the AA (`altadv_vars` skill_id
  145, level 59, Luclin, Dru/Nec/Enc) casts a per-class effect spell that
  *is* in quarm.db: 2759 "Undead Pact" (undead), 2760 "Servant of Nature"
  (animal), 2761 "Dominating Gaze" (any), all charm-cap 46. Body gate falls
  out of `RestrictionForTargetType`; `researchLevels` generalised to
  `grantedLevels` to pin their level. `charm.DisplayName` shows all three
  as "Dire Charm".
- **Groupmates on the Live Map** — `MsgGroup` in-zone member positions
  (`loc` present) → `playerpos.Tracker.UpdateGroup` → `player:group_positions`
  (rate-limited like the self arrow), drawn as faint sky-blue arrows with a
  name label below the player's own. New `map_show_group` preference
  (default on, no `omitempty` so an explicit off survives the YAML
  round-trip), toggled in Settings → Maps.
- **Raid roster → Players tab** — `MsgRaid` carries name/level/class/group
  for every member regardless of zone (roster fields predate PR #229; the
  app had been dropping the whole message type). Each member upserts a
  player sighting (deduped to "on change"), which also feeds `combat`'s
  class resolver for raid-threat attribution. `LIMITATIONS.md` §5.1
  rewritten.
- **Disk-only macro mules on the Active Characters page** — `GET
  /api/characters/macro-only` returns names with a `_pq.proj.ini` on disk
  but no character record and no log file, each hide-toggleable. The Macros
  ribbon's own right-click hide menu and "Hidden" toggle are removed —
  ribbon hiding is now managed only from the Active Characters page, like
  every other character strip.
- **NPC swing timer & assist radius** — `attack_delay` and `assistradius`
  plumbed onto `db.NPC`; shown on the NPC page's Behavior section and a new
  "Behavior" NPC-overlay section (own Settings toggle, defaults on for new
  configs and a one-time on-migration for existing ones). Appended to the
  copy-target-stats raid callout (`DMG: … @1.8s`).
- **"Camped in …" on the Character Info → Recap tab** — `characters.last_zone`
  / `last_zone_at`, stamped on every zone-in (and on replay/backfill), plus
  a startup pass that seeds each stored character from a bounded backward
  scan of its log tail (`logparser.LastZoneInLog`). Moved here from the
  Characters list page.
- **"Hide NO DROP" filter** in Item Search (`hide_nodrop=1` → `AND nodrop
  != 0`), with an active-filter chip.

### Fixes

- **Charm timers clear on pet death (Zeal 1.4.6)** — `pet_id` absent for 3
  consecutive `MsgPlayer` frames (debounced) or changed to a new value
  clears charm timers via `removeCharmTimers` — the "pet killed under your
  control" signal EQ never writes. `ResetPipePetID` on disconnect drops the
  id without clearing. `combat.SetPipePetID` is store-only (a
  revoke-on-change opened a one-pulse unbound window on every re-summon).
- **NPC overlay same-name resolution is sticky (Zeal 1.4.6)** — `target_id`
  keys a per-zone `variantCache` in `overlay/npc.go`; `SetPipeTargetID`
  applies a memoised resolution on a hit, resolves once and caches on a
  miss, and `setTarget` reads it so the common re-pull doesn't re-run the
  position/strength disambiguation. Flushed on every zone change and
  disconnect (spawn ids recycle on a zone reset). It's a spawn id, not
  `npc_types.id` — it can't bind a spawn to a DB row, so a multi-row name
  still lists every candidate.
- **Bard mana regen excludes buffs** — `deriveBlock` gates buff-loop
  mana-regen accumulation on `class != bard` (0-indexed 7); worn-item / AA
  mana regen and buff-sourced HP regen unchanged.
- **Other players' illusions** no longer resolve to the local player's
  illusion clicky — `resolveLandedSpellName`'s clicky fallback is gated to
  self-lands (`Kind != SpellLandedKindOther`), and a combined-name
  "Illusion" ambiguous-land group (every candidate carries SPA 58,
  `db.IllusionSpellIDs`) collapses to one generic 360-tick timer instead of
  mislabelling it.
- **Fade-soon timer alerts fire reliably at 0 seconds remaining** — the
  client fires a threshold alert when it sees a timer's remaining time
  cross the threshold on an `overlay:timers` broadcast, but the engine
  pruned an expired timer in the same tick it broadcast, so no frame
  ever showed it at 0 and a 0-second threshold fired only on timing
  jitter. A just-expired non-CH-chain timer now lingers for one
  broadcast at `remaining_seconds == 0` (mirroring the respawn engine's
  existing grace) so the crossing is always seen; overlays render one
  final 0 frame before the row clears. The +1s-duration / alert-at-1s
  workaround is no longer needed.
- **Charm spell timers survive a same-named creature's death** — a charm
  timer is bound to the pet's name (e.g. "a sarnak conscript"), and
  `removeOnKill`'s name match deleted it whenever anything normalizing
  to that name died in the zone or group, since EQ kill lines carry no
  spawn id. Charm timers are now exempt from the name match on a
  log-driven kill (matching their existing exemption from the orphan
  sweep) and clear only via the charm-break line, their own expiry, or
  the Zeal corpse-target signal (you killed your own targeted pet). EQ
  emits no charm-break line when a charmed pet is killed, so a timer
  whose pet dies to the mob it was fighting now lingers to expiry
  rather than clearing early — a deliberate trade against it vanishing
  while the pet is still alive.

## v0.21.1 — Backfill From Archived Logs

- **Log Backfill can replay rotated archives** — the Settings → Backfill
  panel gains a "Log files to scan" choice: the current log only (default,
  unchanged) or the current log plus every `.bak.zip` / legacy `.bak.txt`
  that Archive & Trim has rotated out. `logparser.DiscoverArchives` globs
  and date-sorts them; `OpenArchive` streams the `.txt` entry straight out
  of a `.bak.zip`. `backfill.Registry.RunMulti` fans all the paths through
  one shared handler set, oldest first, so it behaves like a single
  concatenated log, and the ~30-day archive/live overlap de-dups on each
  handler's natural key so a re-run stays safe. A path that won't open is
  logged and skipped with its byte budget still credited. `POST
  /api/backfill` takes `{scope}`; the panel shows a size/date estimate and
  hides the radio when the selection has no archives. Closes #155.

### Fixes

- **AA point gains parsed on the Quarm client** — eqstr 446 is "You now
  have %1 ability point%2."; TAKP resolves `%2` to ""/"s" but the Quarm
  client leaves it literal as "(s)". `reAAGain` only accepted "point." /
  "points.", so every AA ding that left an unspent pool greater than 1 was
  dropped — the Progression Recap's "AA Points" stat and the unspent-AA log
  seed (v0.21.0) only caught the rare ding back to exactly 1. The regex now
  accepts the "(s)" ending.

## v0.21.2 — Overlay Text Alerts, Timer Bar Appearance, Wishlist Auto-Remove, Slows Pack

- **Overlay Text as a fading-soon alert type** — a trigger's fading-soon
  threshold alerts were audio-only (`TimerAlert` was deliberately scoped
  that way); it now carries the same text/duration/color/position/font/
  glow/align fields `Action` already has for `overlay_text`, and
  `marshalTimerAlerts` resolves capture references in `Text` the same way
  it does for `TTSTemplate`. A new `POST /api/triggers/timer-alert-overlay`
  broadcasts the same `trigger:fired` + `Action` shape a regular fire uses,
  so `TriggerOverlayWindowPage` needed no changes — dedup, stacking,
  per-alert style, and pinned position all come for free. Settings →
  Spell Timers' four global fading-soon defaults (Custom timer, Respawn,
  Detrimental timer, CH Metronome start/cast) got the same fields on
  `config.TimerAlertPref`, reusing the existing `OverlayPosition` type.
  `withTimerAlertDefaults`' type guard only accepted `'play_sound' |
  'text_to_speech'`, which would have silently reverted a saved
  `overlay_text` pref on next load — fixed alongside the new fields.
- **Bottom-up stacking and white urgent-text toggles** — two new
  frontend-only display prefs under Settings → Spell Timers → Timer bar
  appearance, resolved through `useTimerAppearance()`, both off by
  default: `timer_bar_stack_from_bottom` (column-reverse across Buff/
  Detrimental/Custom/Respawn/CH Chain overlay windows; header stays
  anchored at top) and `timer_bar_urgent_text_white` (suppresses the red
  spell-name/countdown color under 20% time remaining while still
  bolding it). The countdown digit's own color comes from `barColor()`
  independently of the urgent-text override (it also drives the
  depleting fill bar and pin icon), so the white toggle needed a
  dedicated `timeColor` resolution to actually cover the digits — an
  initial pass only caught the spell name.
- **Wishlist entries auto-remove on self-loot** — `wishlistauto.Remover`
  watches the active character's own anchored self-loot log line (the
  loot package's existing regex, not a loose name mention) and deletes
  matching entries. A per-entry `character_wishlist.keep_after_loot` flag
  (`AddWishlistEntry`, `SetWishlistKeepAfterLoot`,
  `RemoveLootedWishlistEntries`, `PATCH
  /api/characters/{id}/wishlist/{entryID}`) opts recurring farm targets
  out — defaults false for equippable-gear buckets, true for the General
  (non-equippable) bucket, toggleable per-row via a Repeat-icon on
  `WishlistPage`, which now subscribes to `wishlist:changed` so a
  server-triggered removal refreshes the open list live.
- **Built-in Slows trigger pack** — `SlowsPack()` converts a community
  NAG→PQC export (BST, SHM, ENC, BRD, RNG, NEC, ROG slows plus a few
  NPC-cast ones) into a general pack, fixed up after in-game testing:
  none of the imported patterns actually defined the `(?P<target>...)`
  group `timer_target_capture="target"` pointed at, so every firing
  collided into one timer row regardless of target — fixed by wrapping
  the "landed on other" branch's mob name in a real named group. Ranger's
  Earthcall (150s → 192s) and Rogue's Paralyzing Poison I (102s → 42s)
  are corrected against the level-60 `spells_new` formula, the Shaman
  25% slow's self-cast branch had a stray leading space breaking the
  match, the Necromancer pattern is tightened from an unanchored `.*` to
  the two known "Shackle of ___" ranks, and a "Generic Slow (Vas Ren)"
  trigger covers the raid-mob slow line three near-identical spells
  share with no single `spell_id` bound to it. Two same-named mobs
  slowed at once still collide on one timer row — needs a spawn id EQ's
  log doesn't carry (LIMITATIONS.md §1.3).

### Fixes

- **Gear Upgrade Finder no longer suggests a worn LORE item as its own
  upgrade** — `quarm.db` carries some LORE items as several duplicate-name
  rows with identical stats (e.g. "Dull Pearl Necklace" ids 13347-13350);
  the candidate query always collapses these to one canonical row
  (`variants.go`), but a live character's Quarmy export reports whichever
  raw id the server assigned, which can be a non-canonical sibling. The
  worn/lore dedup checks compared that raw id directly against candidate
  ids and missed the match, so a LORE ring/item already equipped in a
  paired slot (e.g. Finger 2) kept surfacing as an "upgrade" for the other
  slot (Finger 1). New `db.CanonicalItemID` (nil-receiver safe) keys both
  the `wornHere` (same-Location) and `wornLore` (any-slot LORE) sets in
  the same canonical id space the candidate list already uses.

## v0.33.0 — 3D Maps, Raid Replay, Pet Overlay, Death Recap

- **3D maps** — 2D/3D switch on Maps, Live Map, NPC spawn map and Raid
  Replay; zone `.wld` read from the client s3d at request time, with
  textures, placed and skeletal objects, era-filtered doors, see-through
  walls, ceiling hiding, cut-away above the followed marker, Slice from
  top, and Top / Chase / free-fly cameras. Toggles persist across restarts.
- **Live map** — `player:raid_positions` and `player:target` feeds (Zeal);
  Group/Raid toggles, target line + aggro ring, Fit group, Heading up with
  compass, eased player arrow. The map overlay now mirrors the full page.
- **Aggro rings & respawn dots** — con-coloured rings with see-invis eyes
  and dashed passive greens; respawn-state dots. Respawn timers and zone
  kill counters are keyed to the zone copy from `dbg.txt`.
- **Raid Replay** — 1 s raid frames recorded to user.db (gzipped minute
  chunks, retention in Settings → Logs); scrubber with kills, deaths, CH
  marks, enrage/rampage/flurry, shouts and loot; groups panel; target line.
- **Pet overlay** — released from the `pet_overlay_enabled` dev flag;
  native charm timer armed from the cast line.
- **Death recap** — 20 s pre-death window saved to `combat_deaths`, per-night
  history and overlay.
- **Backup & Restore** — per-file last-30 version history for character
  and shared `.ini` files, gzipped into user.db; selective restore saves
  the current file first.
- **Timers** — own buff timers synced to Zeal's remaining ticks and placed
  on the server tick (gauge 24); spawn-aware NPC overlay timers and
  Filtered Timers "Target debuffs" with debuff strip and Clear.
- **NPC overlay** — live `/con` border (pipe consider or log fallback);
  dims with a Zeal-stale badge when the target feed goes quiet; gear-upgrade
  scores on loot and Item Info.
- **Triggers** — target HP filters (name, special ability) + Enrage Soon
  alert; buff/debuff-stripped conditions; regexp2 fallback for lookaround
  and backreference patterns.
- **Measured regen** — per-tick HP/mana regen observed via Zeal on
  Character Info.
- Source licensed under MIT (with NOTICE scoping game data and assets).
- Fixes: finishing-blow hits (≥32000) excluded from damage and threat;
  third-party ranged hits parsed; song-window buffs +1 tick (24 s pack
  default); Howl of Tashan twin absorb; pet buffs survive namesake kills;
  script-spawned Zek phases; Planar Projection hail grants; CH metronome
  dropout compression (#151); trigger import deadlock (#166); wishlist
  character leak (#164); periodic overlay re-raise; stray log copies
  ignored; second launch no longer rotates the live log.

## v0.32.0 — PoP Hail Grants, Slow Mitigation, Encounter Timer Options

- **PoP hail grants** — NPC grant line + "You have received a
  character flag!" (zone-gated) auto-ticks 14 always-up hail steps;
  folded into the qglobal snapshot as a floor, never overrides manual.
- **Hail reminder** — opt-in `PoPHailReminder` zone-in alert (synthetic
  trigger:fired) listing hails available now in PoTranq/PoJ/PoI/PoK.
- **Slow mitigation** — `npc_types.slow_mitigation` as a Slow Mit chip on
  the NPC overlay (filterable) and a Combat row on the NPC page.
- **Encounter timer options** — custom timers: keep first countdown
  (if-idle start via PolicySink) and clear on zone/character change
  (from #163). `logparser.ZoneEntered` ignores the levitation line.
- Fixes: #popflags retraction scoped to printed qglobals; Miak Tower
  Maelin prereq dropped; per-entity encounter time in pet rollups; DPS
  panel header shows mode; Chromium native occlusion disabled for
  overlays, plus visibility/compositor logging.

## v0.31.0 — Spell Search Filters, What-If Loadouts, Leader-Relative DPS

- **Spell search filters** — collapsible "More filters" on the Spells
  search: beneficial/detrimental, target type (Any PB AE / Any Targeted AE
  groups), resist type, school, and has-effect (SPA in any slot).
  `SpellSearchFilters` + `SearchSpellsFiltered`; `SearchSpells` delegates.
- **What-if loadouts** — Test Resolution resolves a spell against per-slot
  gear overrides and AA rank overrides; `buffmod.Compute` split so
  `FromEquipment` builds contributors from any worn-item/AA set. Saved
  per character in `character_mock_loadouts`; mocked items can be starred
  onto the wishlist.
- **Equipped focus types** — chip strip beside Missing focus types; focus
  cards show equip slots and the worn slot, with a persisted "Include
  lower ranks" toggle.
- **DPS bars scale to the leader** — persisted header toggle back to share
  of total; own row pinned with its rank when scrolled out of view. Panel
  and overlay share `DPSTable`.
- **Kept-expired timer linger** — separate Buff / Detrimental linger times
  plus per-spell overrides (0 = drop on expiry), replacing the fixed 60 min.
- Fixes: zone drops min-chance and the priority focus picker both had
  `HAVING` aliases resolving to real columns; Quarm dubious/kindly /con
  wording; ungrouped rolls interleave with tiered contests by time; the
  Settings large-log dot deep-links to Logs and explains itself.

## v0.30.0 — NPC Overlay Customization, Upgrades By Zone, PoP Class Packs

- **NPC Overlay settings tab** — all NPC overlay settings move to Settings →
  NPC Overlay with a sticky live preview (`GET /api/overlay/npc/preview/{id}`
  builds a live-shaped target without touching the tracker); a preview
  context feeds unsaved settings and a chosen character to the display hooks.
- **Tag colors and layout** — `npc_overlay_tag_style` (category/per-tag
  color, emphasis ring), `npc_overlay_section_order` /
  `npc_overlay_tag_order` drag ordering; badge logic shared in
  `lib/npcTagStyle`. Reverse Slow (50) counts as a CC immunity.
- **Display card** — Sections and Items merge into one card with Dashboard /
  Popout checkboxes per section and item, stored in the hidden-items lists
  (`dashboard:` / `popout:` prefixes, `section.<id>` keys); one-time
  migration preserves existing toggles.
- **Outline rules** — any/all/none ability-tag and class conditions, color,
  flash and match labels; first match draws the frame. Per-character sets in
  `npc_overlay_outline_rule_sets`.
- **Gear-derived ranges** — `GET /api/characters/{id}/ranges`: cast range
  200 + best Extended Range focus (SPA 129), ranged range from the Range slot
  (+ arrow for bows); "Set manually" keeps the old inputs, and existing
  custom ranges migrate to manual.
- **Gear Upgrade Finder: By zone** — per-zone upgrades with dropping NPCs
  and rates, following `current_zone` or a picked zone; covers script-spawned
  bosses (id/1000) and zone-wide loot pools. Shared `upgradeSweep` helper.
- **PoP spells in class packs** — PoP upgrades for every class pack's
  tracked lines plus shared charm/root/snare/mez break patterns; durations
  at the level-60 formula (test-enforced).
- **`#popflags` after EQMacEmu PR #487** — new "X flag: Complete|Pending
  memory|Missing" lines, Mithaniel Marr book, Agnarr/Karana/Miak preflags,
  reworded Fuirstel; Complete/Missing clear stale cl_* memory; old wording
  still parsed. Per-character JSON export.
- Fixes: `config.DecodeOver` replaces sent maps so a config save can remove
  map entries; empty Overlay Text fade alerts fall back to the placeholder;
  overlays drop the minimize box and restore if minimized, with visibility
  logging; more sub-tabs persist via `usePersistentState`.

## v0.29.1 — NPC Zones, Security Updates

- **NPC zones** — `db.NPCZones` returns every spawn2 zone per NPC, falling
  back to id / 1000 → zone.zoneidnumber (marked `inferred`) for spawn2-less
  script/event NPCs. Filled on NPC search/detail and item drop/vendor
  sources (`zones` list; `zone_name` = first). Shared `NPCZoneLinks`
  renders zone links with "+N more" and `*` for inferred zones.
- **Overlay topmost on wake** — every overlay reasserts always-on-top after
  display wake, resume or unlock; power and GPU child-process events logged.
- **Dependency security updates** — Electron 42.11.18, Go toolchain
  1.26.10, electron-updater 6.8.9.

## v0.29.0 — Page 10 Keybinds, Per-Overlay Opacity, Map Search Highlights

- **Page 10 social keybinds** — Macros Page 10 shows each slot's SocialPage10
  bind; edits primary/alternate in eqclient.ini [KeyMaps] or
  [KeyMaps_<Name>] (Zeal PerCharKeybinds). Two-modifier combos refused,
  config backup first, 409 on external change, clashes flagged.
- **Per-overlay opacity** — `overlay_opacities` (0–1, negative = follow
  global) with an Opacity dropdown per overlay; Overlay Windows table gets
  column headers, a lock-mode dropdown, and horizontal scroll.
- **Live-map search** — results grouped by name with ×N and highlight-all;
  "Show all N" highlights every match. mapgen pins PoP traps and
  loot_lockout raid bosses; `-pois-only` refreshes POIs without a client.
- **Install guards** — unmanaged (no NSIS uninstaller) copies report updates
  as manual downloads and warn if a registered install exists elsewhere;
  a lock-holding older copy in another folder is named with Show in Explorer.
- **Wine/Proton** — native frame (`PQC_NATIVE_FRAME`), device scale factor 1
  (`PQC_SCALE_FACTOR`), Zeal pipe discovery via eqgame.exe PIDs.

## v0.28.2 — Alert Output Device, Per-Overlay Fade, Saved Roll Groupings

- **Alert output device** — `audio_output_device_id` / `_label`; sound
  files and Piper/Kokoro are routed via `setSinkId`. Web Speech can't pick a
  device, so with one chosen the Windows voices are rendered to a cached
  WAV by `internal/sapitts` (persistent hidden PowerShell worker: WinRT
  OneCore voices, System.Speech fallback). Any failure falls back to Web
  Speech on the default device; an unplugged device falls back to the
  default and is re-routed on `devicechange`.
- **Per-overlay fade** — `overlay_fade_modes` (on/off, `''` = follow the
  global toggle) with a Fade dropdown per overlay in Settings → Overlays.
- **Saved roll groupings** — `roll_tracker_saved_profiles`, listed under
  the presets in the Grouping dropdown with Save / Save as / delete.
- **Spells and items** — scrolls show a Teaches link (`scroll_effect`);
  spells link back to their scroll and list components, reagents and bard
  instrument type.
- **Caster level** — own casts use the active character's level, others'
  come from /who history (fallback 65); pack durations corrected and
  test-enforced; discipline cooldowns scale −54s/level; Divine
  Intervention is 10 min.

## v0.28.0 — Kill Tracker, Event Presets, Raid Event Timers

- **Kill Tracker** (`internal/killtracker`, Parsing → Kill Tracker) — the
  Kill Log stores every `EventKill` in `user.db` (`kill_events`: target,
  killer, zone, ts, `is_npc`, `named`). A per-second `seq` keeps same-second
  AE kills apart while live capture and the new "Kill Log" backfill section
  dedup against each other. `is_npc` resolves the target against
  `npc_types` (any placeholder decoration), which keeps player deaths, mounts
  and Eye of X out of the default view; `named` is a proper-name heuristic.
  The page has sortable columns, zone/scope/time-window filters, and a By mob
  view.
- **Kill Counters** — `kill_counters` rows hold a definition (mob names
  and/or a line regex, optional zone, goal, milestones, heads-up count,
  resync lines, reset line, event clock with backdated marks and stop lines)
  plus live count and clock. Milestone alerts go out as synthetic
  `trigger:fired` events. Clock marks support `if_idle` and `reset` for
  start lines a server repeats mid-event. Shown in a Kill Counters overlay
  (dashboard panel and pop-out).
- **Event presets** — Bertoxxulous, Coirnav, Fennin Ro, Stone Ring,
  Ston`Ruak, Drornok and Plane of Time phase 3, built from Project Quarm's
  `SecretsOTheP/quests`, which differs from upstream EQMacEmu for several
  encounters (Bertox's spawn emote and per-king fall line, Coirnav/Fennin's
  rewritten announcements; Neffiken/Gurebk/Jeplak lost their guard-count
  gates).
- **Repeating trigger timers** — `timer_repeat` / `timer_repeat_max` on
  custom timers; expiry restarts the timer anchored to the previous expiry
  (no drift), fade-soon alerts re-fire each cycle, 200-cycle safety cap.
- **Raid Event Timers pack** — built-in custom-timer triggers for Paffa,
  Coirnav's reinforcements, the Plane of Time instance clock, Plane of Air
  boss despawns, Emperor Ssraeshza and his room curse, Doomshade, Ring of
  Fear, the Great Divide Ring War (each wave hidden until its last three
  minutes), Hollowshade invasions and the Grimling war.
- **Filtered Timers overlay** — a second timer window filtered by spell,
  player or mob (including Me and the current target), with an optional
  missing-buff list from the Zeal roster and opt-in display thresholds.
- **Overlay zoom** — pop-out overlays zoom per window via CSS zoom, Ctrl+scroll
  steps it by 5%, and the Settings sliders range 50–200%.
- **Raid Summary** — Groups/List toggle with per-group cards, sortable
  columns, and saved roster snapshots (`raid_roster_snapshots`).
- **Zones tabs** — NPCs/Drops/Forage/Ground sort and filter; NPC spawn
  chance is the era-aware normalized share (shared with the NPC overlay),
  Drops show the effective rate, and inactive NPCs hide behind "Show
  inactive".
- **Archive & Trim** keeps the last N days or newest N MB, with a
  configurable large-log threshold; the Charm Pet Finder adds the Magician's
  Call of the Arch Mage.
- **Timers and PoP flags** — "Your X spell has worn off." clears the mob's
  detrimental; possibly-dead rows sort below live ones; key-ring rows
  complete on zone-in; Tower/Torment steps corrected against quest scripts;
  rows no sync can reach show a Manual badge.

## v0.27.0 — Variant Labels, Blocked Buffs, Trigger Repeat Count

- **Same-name NPC variants are labelled** — `overlay.TargetVariant` carries
  `spawn_chance` (the highest `spawnentry.chance` in the current zone) and a
  `distinguish` list (texture, gender, size, and key abilities the sibling
  rows lack: summon, enrage, rampage, area rampage, flurry), built in
  `overlay/variant_hints.go` from `db.GetVariantTraits`. Shown on the
  dashboard panel, the pop-out overlay and its variant ribbon, including the
  headline row. Pending a Zeal release that reports `target_texture`,
  `target_gender` and `target_size`, the overlay also narrows candidates by
  appearance (`narrowByAppearance`); each step is skipped if it would leave
  no candidate.
- **NPC overlay item filters** — Settings → Overlays → NPC Overlay Items: a
  checkbox per overlay item in collapsible groups, one global hidden list for
  both surfaces, and optional per-character overrides.
- **Blocked Buffs editor** — Characters → Blocked Buffs tracks the buffs to
  refuse via `#blockbuff` / `#blockbuffif` / `#allowbuff`, reads the server's
  replies from the log to know what is applied, and prints the commands that
  close the gap.
- **Trigger `{repeated}` / `{count}`** — per-trigger "Repeat count window";
  follow-up matches update the existing overlay alert in place and skip
  sound/TTS/clipboard, webhooks and extra history rows. EQLogParser's
  `RepeatedResetTime` is mapped on import.
- **PoP Flags: All characters tab** — progress grid for every character,
  `GET /api/popflags/summary`, `GET /api/popflags/export` (versioned JSON
  envelope) and a copy-as-text summary. The Giwin preflag now completes from
  the `zeks` qglobal.
- **Timer row controls on hover** — mute/hide/remove appear on hover;
  Settings → Spell Timers → "Always show row controls" restores them.
- Tell threads follow the page's sort direction; the pop-out NPC overlay Dist
  chip matches the other stat chips.

## v0.26.0 — Focus Upgrades, Spell Pass, PoP Stat Caps

- **Spell Modifiers: missing focus types and upgrade browser** — every
  worn focus is classified into a named category (Spell Haste,
  Affliction/Enhancement/Summoning/Reanimation Haste, Mana Preservation
  and the Efficiency lines, Extended Enhancement/Affliction, Extended
  Range, Reagent Conservation, Improved Healing/Damage, Spell Aggro
  Reduction), with damage foci split by resist school (SPA 135). The
  panel lists categories the class could use with nothing worn; each
  category and each contributor's Upgrades button opens the items the
  class and level can wear for it (`GET /api/characters/{id}/focus-upgrades`),
  marking worn items, true upgrades, and items owned on any character.
  Focus max-level caps are treated as hard limits against the
  character's top spell level (65), and `missing_categories` is added to
  `/spell-modifiers`. Categories live in `buffmod/categories.go`.
- **Spell Checklist "Pass"** — per-character `character_spell_pass`
  table with `GET/PUT/DELETE /api/characters/{id}/spell-pass`; passed
  spells leave the missing list, selection and shopping route and sit
  under a reversible "Passed" filter.
- **PoP stat caps and Flowing Thought overage** — `SE_RaiseStatCap`
  (262) AAs (Planar Power, Innate Enlightenment) raise per-stat caps
  (`stat_caps` on derived stats, used by the stat bars and gear-upgrade
  scoring); worn FT keeps its pre-cap total (`ft_raw`) and shows
  `+N raw/15`.
- **Per-spell Detrimental timer overrides** — `detrim_spell_overrides`
  (mute or hide by spell name), set from bell/eye buttons on timer rows
  or the Settings list; hidden spells are never created by the spell
  timer engine.
- **Opt-in pin handoff and pin labels** — `respawn_pin_handoff`
  preference (default off) and `PUT /api/overlay/respawns/{id}/label`.
- **Last-used sub-tab memory** — `usePersistentState` plus a sidebar
  resolver for the route-based Combat and Raids sections.
- **Charm Pet Finder CHA** — defaults to the character's Equipped-layer
  CHA with a reset button.
- Fixes: bard song instrument skill mapping (12 Brass, 41 Singing, 49
  Stringed, 54 Wind, 70 Percussion) including the instrument-mod
  constants; shopping routes honor the starting city and consolidate
  credits; unobtainable Beastlord spells excluded from the checklist;
  raid-target spawnpoints are no longer fast-respawn reduced.

## Unreleased — Raid Composition

- **Raid Composition** — a new **Raids** section: a user-editable role
  taxonomy, a normalized encounter knowledge base, and a live MIN/REC
  composition checker run against the current Zeal raid roster (or a
  manually-entered one), plus a Raid Summary dashboard tab showing
  encounter-agnostic per-class coverage and a Raid Readiness overlay
  (dashboard panel + popout window) surfacing missing MIN-role classes at
  a glance. Contributed by Kav (Intervention), ported from his eqmon
  project, with follow-up fixes from a live raid in Kael Drakkel: Zeal's
  raid roster wire format sends class as a name and level as a string
  rather than the numbers first assumed, which had silently dropped every
  roster update — the decoder is now tolerant of both. The composition
  check's encounter is always a manual pick (multiple encounters can
  share a zone, so auto-detection couldn't pick one unambiguously) kept
  in sync across the check page, dashboard panel, and popout overlay, and
  the picker orders by proximity to your live zone. Encounters can be
  exported and imported as JSON packs, auto-provisioning any taxonomy
  roles a pack references that don't exist locally yet. The knowledge
  base ships with a single seeded encounter (Avatar of War) — add your
  own via the Raid Editor. Candidate names on a short row are
  class-eligible members, not actual assignments, so the same person can
  be counted toward more than one role's need at once; treat the report
  as a staffing guide, not a final call. Promoted out of Developer >
  Flags to a permanent **Raids** nav item in v0.22.0.

## Unreleased — Planes of Power Flag Tracker

- **PoP Flags** — a per-character checklist page for the Planes of Power
  planar-progression flags (Tiers 1–4 and Plane of Time), with
  prerequisite locking and any-of grouping for quest paths where multiple
  routes satisfy the same milestone (e.g. the six Plane of Justice
  trials). Flags live server-side as qglobals that aren't exposed by the
  game DB or Zeal, so progress is detected rather than read directly:
  manual toggles, the Seer Mal Nae`Shi "guided meditation" (scan the log
  or paste it), live-log kill events for flags a single encounter
  confirms on its own, and, as of v0.23.0, Project Quarm's own
  `#popflags`/`#timelockout` commands — sync a section (the overview, or
  any tier) and it merges into the tracker rather than replacing it, so
  running each tier's command progressively fills in the full picture.
  Manual toggles always take precedence over anything auto-detected.
  Promoted out of Developer > Flags to a permanent nav item in v0.22.0.
  As of v0.23.1, the page's second view is a tiered Flow chart (replacing
  an auto-laid-out dependency graph): one band per tier, one card per
  zone in Grimrose's (SoS) verified reading order, steps listed
  top-to-bottom like the Checklist, with arrows showing what a zone
  unlocks. The same pass corrected the PoK/PoTac/PoNb prerequisite chain
  against the seer script and the community WFH_Magelo bot, fixing
  several steps that had the wrong gating condition or no qglobal wired
  at all.

## Unreleased — Trigger Tester

- **Trigger Tester** — a Tester tab on the Triggers page (after Triggers
  / History / Packs): paste log lines, pick a character, and Run. A
  per-line report shows which triggers matched or why not (excluded, on
  cooldown, wrong character), the rendered alert text, timer info, and
  Discord webhook previews — previews only, nothing is ever posted. An
  optional "Fire alerts" checkbox additionally starts the real timer and
  previews the overlay/audio, and a "Real-time" mode paces playback by
  the pasted lines' own log timestamps over the existing WebSocket hub
  instead of returning the whole report at once. The trigger editor also
  gained an inline "Test against sample line" box, right after the
  exclude/extra patterns, so an unsaved draft's pattern, captures, and
  timer can be validated before Save. Test runs never touch real trigger
  history, refire cooldowns, or webhook delivery.

## Unreleased — Pinned/Priority Respawn Timers

- **Pinned/priority respawn timers** — flag a respawn timer as a
  camp/farm priority so it sorts first, survives past the normal 60-
  second pop grace window, and stands out with distinct styling —
  addressing the "which respawn is my camp mob" problem when farming a
  named amid trash kills. A pin carries over to the mob's next kill at
  the same spot: matched by Zeal-pipe position (~200 units) regardless
  of name when connected, falling back to same-name matching otherwise,
  so you don't have to re-pin every cycle. Both the popout window and
  the dashboard card gained a "pinned only" filter (persisted
  per-viewer, synced across windows) and an "unpin all" button shown
  only while something is pinned. Available via `#pipe` commands too
  (`respawn pin` / `respawn unpin` / `respawn clearpins`) for Zeal
  users. Note: pins and timers don't survive an app restart, and
  handoff is anchored to the player's position rather than the mob's,
  so a pin can mis-handoff if you're not near the camp when it pops —
  see LIMITATIONS.md. As of v0.26.0 handoff is opt-in (Settings →
  Spell Timers → "Auto-hand off pinned respawns") and pinned rows take a
  short click-to-edit label.

## Unreleased — Zeal Target Descriptors (NPC overlay)

- **Duplicate-named NPC resolution from live target data** — consumes the
  target descriptors added to Zeal's named pipe by CoastalRedwood/Zeal
  #239 (`target_name`/`type`/`level`/`class`/`race`, plus `target_loc`
  only while the target is within 250 units — Project Quarm policy).
  Same-name `npc_types` candidates are first narrowed to rows whose
  race/class match and whose level range covers the live level (falling
  back to the full set if none match), then by which row's spawn point the
  *target itself* is nearest — now also for raid bosses, at a looser
  200-unit tie tolerance so a boss dragged to the midpoint stays honestly
  ambiguous. Resolves Shissar Revenant (class), Plane of Fear's Cazic
  Thule / A Dracoliche / Dread / Fright / Terror (level), and Vex Thal's
  Kaas Thox / Thall Va Xakra / Va Xakra (position). The resolution sticks
  to the spawn id; an ambiguous one upgrades as soon as the target comes
  within 250 units and never reverts.
- **Live NPC level** on both NPC overlay surfaces (DB range on hover),
  also feeding the PBAoE XP estimate.
- **Distance-to-target chip** — fed by a throttled
  `overlay:npc_target_distance` WebSocket event (+ `GET
  /api/overlay/npc/distance`), coloured green/yellow/red against a
  configurable cast range (default 200) with an optional ranged-attack
  range (Settings → Overlays); reads n/a beyond 250 units. New
  "Distance" NPC overlay section toggle.
- **Enemy spell reach markers** — caster-summary highlights and signature
  spells carry a `reach` (PB AE radius, else cast range); a red marker
  shows when the player is within it.
- Everything is gated on whether the pipe fields are present, not the Zeal
  version: on Zeal 1.4.7 and earlier the overlay behaves exactly as before
  and the distance chip is hidden. See LIMITATIONS.md §3.1–3.6 for what
  remains ambiguous and the accuracy caveats.

## Unreleased — Item Info overlay (Zeal item display)

- **Item Info overlay** — dashboard panel + popout window showing the full
  item tabs (Overview, sources, Tradeskills, Quests, Characters) for the
  item last opened in game, fed by the item message from the pending Zeal
  named-pipe-item-display branch (matched by payload shape, type 7 or 8).
  `internal/itemdisplay` broadcasts `item:display` and serves
  `GET /api/item-display/last`. Shares `ItemDetailView` with the item
  modal; popout links open in the main window via `useAppNavigate`.
- Hidden from the dashboard and Settings until the backend sees a real
  Zeal item event (`zeal_item_display_seen`), or in Developer Mode, where
  `POST /api/item-display/simulate` drives a simulate-item-click picker
  without setting the flag. Ships dark in v0.31.0 so nothing appears until
  a Zeal release carries the event.

## v0.33.5 — PoP item stats (Nov 23 patch)

- **PoP item stats** — the patch added Accuracy, Avoidance, Strikethrough,
  Stun Resist, Combat Effects, Spell Shield, Shielding and Damage Shield to
  63 PoP raid and Plane of Time items. `db.Item` reads the eight columns
  (embedded `Mod2Stats`, with the server's per-character caps), shown on
  the item page, hover card, compare table and Item Info overlay (new "PoP
  item stats" layout toggle, on by default), each with a short hint.
- **Character Info totals** — the equipment block sums worn gear's PoP stats,
  capped per stat like the server (Accuracy 150, Avoidance 100, Combat
  Effects 100, Damage Shield 30, percent stats 35), and shows over-cap
  waste like Flowing Thought. Item Avoidance feeds the tanking hit-chance
  calculation; displayed AC is unchanged, as in game.
- **PoP flag rules** — Plane of Fire credit no longer needs the Sol Ro minis
  and Bertoxxulous credit no longer needs the Lower Crypt key. Carrying the
  Quintessence of Elements to Maelin, Muon or the Time machine marks all
  earlier planar progression done.

## v1.0.0 — Overlays hub, raid packs, help center, character models

- **Overlays hub** — a Library of overlay cards with per-overlay settings
  drawers, named layouts (each with its own dashboard) that can switch in
  when a linked character logs in, a sidebar quick switcher, and global
  hotkeys to show/hide all overlays, toggle one overlay, switch layouts or
  enter position mode. Hide All hides without closing.
- **Stacks and Arrange** — drag one overlay onto another to stack them as
  tabs in one window (unstack menu, activity dots, idle collapse). The
  Arrange tab draws a to-scale map of your monitors to move, stack and
  unstack overlays. Overlays can collapse to their title bar when idle. A
  setup wizard after first launch places a starter set and ends on Arrange.
- **Chat Windows** — filtered chat overlays with rules per channel and
  line, a tabs layout with unread alerts, a tab per tell conversation, your
  own lines in their own color, and pixel font sizes.
- **Custom Overlays** — user-built overlays from fields, table, feed,
  counter and countdown widgets driven by line-matching rules (regex or
  simple mode), with templates (DKP bid tracker), a live preview, multi-line
  test lines and JSON sharing.
- **Overlay memory** — overlays share one renderer process, hidden overlays
  pause and close after 30 minutes hidden, timer bars animate with
  transforms, and the 3D map reads textures on demand, draws repeated
  objects instanced, caps its mesh cache and frees zone textures on zone
  change. Settings > Advanced can record a performance timeline to
  `logs/perf-*.log`.
- **Raid trigger packs** — twelve "Raid:" packs curated with Xanax <Former
  Glory> (Classic & Planar, Kunark, Velious, Luclin, PoP Tiers 1–3, Fire,
  Air, Water, Earth, Time): boss recast timers that bind to the casting
  boss through per-caster binding, cure alerts, Death Touch timers, event
  clocks and phase callouts, and `/tell <boss> x` Who cards. They list
  under a Raid Packs header with Raid: Scripted Event Timers (renamed from
  Raid Event Timers; existing installs migrate automatically).
- **Triggers** — New Trigger opens a template picker; a plain-text pattern
  mode (`{name} tells you, '{msg}'`) converts to and from regex; a
  sectioned editor; nav and Packs tab dots for pending pack updates; a
  Rogue backstab damage popup; and a `{groupmember}` token that gates Group
  Member Died on the Zeal group roster.
- **Help and onboarding** — a built-in help center (the same `docs/help`
  articles as the website), a per-page help drawer, Ctrl+K search across
  pages, settings and help, guided tours (Triggers, timer settings, CH
  Chain, Settings, Overlays hub), a Getting Started checklist, and a
  logging step that detects `/log` on a live character. Tours and pills
  dismiss with one click.
- **Feature health** — one Settings section for everything the app reads
  (EverQuest folder, log file and logging, Zeal live data and exports) with
  fix links, plus a Zeal settings checklist backed by zeal.ini and pipe
  proof.
- **Character models** — player and NPC models loaded from the client: a
  dressing room (gear, illusions, face/hair/beard/eye looks, Luclin worn
  models), models on item and NPC pages, raiders on the 3D map drawn as
  Zeal sees them, NPC models on their spawn points, and your pet on the
  live maps with its distance.
- **Combat and raids** — a DPS | HPS toggle in the DPS meter (your own
  heals), and raid nights in Raid Replay with a join/leave log and a
  per-raider summary.
- **Gear** — a Gear Upgrades overlay for the current zone (can narrow to
  the target's drops); the finder scores PoP item stats and rogue
  backstab, lists wanted-focus items separately with caps, and compares
  foci by coverage. PoP armor molds show what they make per class on item
  pages, the NPC overlay and the Item Info overlay.
- **Data pages** — flag-gated zone pages show flag and level-based PoP
  access; the Faction Tracker estimates standing from cap lines and `/con`
  (with log backfill); bags show combined vendor value and an estimated
  merchant payout; `*` and `?` wildcards work in every search box.
- **CH Chain lanes view**, a regrouped and editable sidebar (Live, History,
  Character, Progress & Goals; right-click to favorite or hide), and green
  dots for new features.
- **Zeal 1.5.2** — detrimental timers key to spawns through Zeal spell
  actions, PoP flags read from Zeal's export, and `/mystats` captures the
  item mod2 stats section.

## v1.0.2 — Fit height to rows, 3D centre-on-me

- **Fit height to rows** — Buffs, Detrimental, Filtered Timers and
  Custom Timers popouts can shrink to their rows and grow back up to
  the saved height; with Stack from bottom they keep their bottom edge.
- **3D Live Map centre-on-me** — a reticle above the compass (and C)
  snaps the orbit point back to you; the 2D compass and reticle moved
  bottom-right to match.
- **Dressing Room texture flip** — an Upright / Upside down toggle,
  remembered across restarts.

## v1.0.13 — Bulk character edit, NPC spell timers, macro saves

- **Triggers: bulk add or remove a character** — Bulk Edit changes the
  character list of every selected trigger. Triggers that fire for
  everyone are skipped, as is removing a trigger's only character.
- **Fixes** — an NPC's DoT on you no longer shows as yours on that NPC,
  and its fade no longer ends your own timer; "Only show spells I cast"
  covers detrimentals on you; the macro editor only refuses a save when
  the macros themselves changed, and keeps your edits when it does.

## v1.0.12 — Exact placement for alert text and windows, illusion timers

- **Triggers: nudge alert text** — the positioning card has arrows on
  each edge and takes the arrow keys: 1px a step, 10px with Shift, hold
  to repeat; it shows its x, y. Used by the default position and each
  trigger's Set Position.
- **Overlays: exact positions in Arrange** — the picked window's X/Y
  fields (applied on Enter or blur) and nudge arrows under the map;
  arrow keys work on a focused box.
- **Fixes** — self-only player illusions last at least an hour on the
  buff timer (bard songs, Minor Illusion and Illusion: Tree excluded).

## v1.0.11 — Peek on tab click, overlay size drift, cursors

- **Chat Windows: peek on tab click** — with tabs in the title bar, a
  collapsed window opens to the clicked tab and folds back after the
  cursor has been off it for 1–30 s (4 by default).
- **Fixes** — title-bar tabs take clicks on unlocked windows; overlays
  keep the size you gave them instead of growing a pixel at a time at
  fractional display scales; consistent hand and not-allowed cursors.

## v1.0.10 — Tabs in the title bar, NPC alerts, mez timer fix

- **Chat Windows: tabs in the title bar** — opt-in, browser style; the
  tabs stay up when the bar fades and drop below it in Display-only or
  a stack.
- **Chat Windows: NPC alerts kind** — rampage, flurry, enrage and
  frenzy lines, red by default; a one-time upgrade adds it wherever
  Misc was picked (saved windows, v1–v2 share files).
- **Chat Windows: locked bar passes clicks** — locked click-through,
  only the title bar's buttons, tabs, item links and menus are hot.
- **Fixes** — one single-target cast claims one landing, so another
  enchanter's mez on a same-named mob no longer counts as yours; the
  tab menu works on locked windows; special ability 16 reads Immune to
  Snare/Root.

## v1.0.9 — Dec 16 patch data, click-through chat links

- **Dec 16 Quarm patch data** — Time P1–P3 catch-up, themed and
  Elemental armor rolls; Xegony mini / Rathe Councilmen gear rolls;
  Avatar essence; Air bow staff 12%; Blade of War ~50%; Peachy
  D'Vicci gift boxes as quest rewards.
- **One-hour click buffs** — seven items' clicks get a flat 3600s
  timer when the item is carried.
- **Chat Windows: click-through links + dim on hover** — item links
  stay clickable in click-through mode; optional per-window dim
  (5–90%) while the cursor is over a click-through window.
- **Fixes** — Coirnav 25-min clock / 72s reinforcements (installed
  Kill Tracker counters upgrade); Hedge and Keeper are bonus flag
  steps; item links no longer switch off mid-raid.

## v1.0.8 — /con colors, Your DoTs, Zeal tags, recharm fix

- **Chat Windows: /con colors** — by level like the game (Zeal target level,
  else the quarm.db level when every spawn of the name is one level);
  per-window /con lines style: by level, + faction word, faction then
  level, or off.
- **Chat Windows: Your DoTs kind** — your own DoT ticks plus that spell's
  worn-off line; a one-time upgrade adds it wherever Combat was picked
  (saved windows, v1 share files).
- **Chat Windows: Zeal tags kind** — ZEALTAG / ZT / ZEAL_MAP messages leave
  raid and group say.
- **Fixes** — a failed recharm ("This NPC cannot be charmed.") keeps the
  running charm timer; Piper flags retrained voices the 2023 exe can't load.

## v1.0.7 — Portable mode, whose-lines chat filters, faster log reads

- **Portable mode** — a `portable`/`portable.txt` marker next to the exe (or
  Settings → Advanced → Portable mode, zip copies only) keeps all state in
  `<exe dir>\data`, Electron userData included. First launch offers to copy
  the existing profile in (staged, promoted on relaunch). Sound paths under a
  moved home are relocated at startup. The shipped zip has no marker, and the
  marker is ignored in installer copies.
- **Installed vs portable** help article with a trade-off table.
- **Chat Windows: whose lines** — combat, spell and pet-chatter sources can
  keep yours, your pet's and others' separately.
- **Faster log pipeline** — 100ms log polling, immediate chat window flushes,
  `synchronous=NORMAL` on WAL user databases.
- **Item Info usability colors** — Classes/Races lines green or red for the
  current character.
- **Fixes** — other players' casting chatter filed under Spells, not Misc;
  unaligned centre-stack trigger alerts are centred again.

## v1.0.6 — Instrument mods, TTS pronunciations, PoTime B Shadows

- **Instrument modifiers** — items expose `bard_type`/`bard_value`; item
  pages, hover cards and the Item Info overlay show e.g. "Stringed +240%
  (3.4x)".
- **Items search: Instrument Mod filter** — any instrument or one type
  (Wind/Stringed/Brass/Percussion/Singing/All); results sort by modifier,
  highest first. All Instruments items appear under every type.
- **TTS Pronunciations** — global phonetic transforms (Settings → Audio)
  applied to every spoken alert on every voice engine: whole-word,
  case-insensitive, longest-first, single pass. Stored in config.yaml;
  test-a-line preview and a `text = spoken as` text view for sharing.
- **Plane of Time B Shadow copies** — "Shadow of …" bosses (script-renamed,
  loot-cleared respawns) resolve to their original npc type on the NPC
  overlay, and the Loot view says they drop nothing.

## v1.0.5 — Browser-style back/forward, auto log trim, Cure Alerts

- **Back/forward** — Alt+← / Alt+→ and the mouse side buttons step
  through visited pages. UI state is kept per history entry, so Back
  restores the open Item/NPC/Zone tab, expanded recipe rows and
  ingredient drill-downs, and Tradeskill Leveling's expanded stages,
  skill range and Maelin toggle.
- **Recipes page** — each opened recipe is its own history entry;
  search and filters persist across visits.
- **Item Tradeskills tab** opens the recipe expanded when only one
  recipe produces the item (mold-crafted armor).
- **Automatic Archive & Trim** — optional (off by default): any
  character log past the large-log threshold is archived and trimmed
  to the keep setting, only while eqgame.exe isn't running, at most
  once a day per log.
- **Cure Alerts pack** — alerts on the server's "Your target has been
  cured." (full cures only), plus out-of-range / no-target alerts.
- **Charm Pet Finder** picks the right charm for the character's level
  and remembers its toggles and spell choice.

## v1.0.4 — Clickable chat item links, abbreviated chat, quiet kill counters

- **Chat Windows: item links** — with Zeal, item links in chat are exact
  (ids from Zeal's pipe chat, paired with the log line) and clickable:
  a click shows the item in the Item Info overlay without taking focus.
  Per window: an Item links switch, and Copy item link on click. A
  linked line's menu adds Show / Copy link.
- **Item Info: copy link** — a header button copies the item's in-game
  link to paste with Ctrl+V (Zeal).
- **Chat Windows: abbreviated chat and Copy /tell** — "Name: message"
  display, and right-click to copy "/tell Name ".
- **Kill counter callouts** — built-in counters only call out while the
  Kill Counters overlay is open (Milestone alerts setting: overlay open,
  always, off).
- **Zeal abbreviated chat in the log** is read like normal chat.
- **Raid Readiness** class counters use the DPS meter class colors.

## v1.0.3 — Custom chat tabs, sorted other lines, self-running kill counters

- **Chat Windows: custom tabs** — tabs hold any mix of channels, named
  channels and kinds of other line (a line shows in every tab that has
  it), in any order, with their own name and color; a More tab collects
  lines no tab takes. Every tab can be muted (right-click in the window or
  the bell in the editor). "All chat in tabs" starter preset.
- **Chat Windows: other line kinds** — System, Combat, Spells, Loot and
  Misc, each a source, a rule filter and a color (System in MOTD yellow,
  guild MOTD included). Chat and other lines keep separate scrollback.
- **Built-in kill counters** — event presets track themselves per zone,
  shown only while their event is under way; Mud, Vine and Dust Ring join
  Stone Ring, and rings reset on completion.
- **Gear upgrade badges** on NPC loot, Items search and item pages.
- **Raid Readiness raid summary** — class counts and uncovered classes by
  default; the encounter check is a setting.

## Phase 11 — Project Website
_Planned_

A public-facing site for the project — feature overview, download links, screenshots, and documentation. Deferred until the app is stable and feature-complete enough to be worth promoting.

## Future Plans

The following features are tracked but not scheduled for a specific phase. They will be prioritized based on demand and feasibility once the core app is mature.

### Hosted Web API

A cloud-hosted version of the backend API so external tools and the project website can query EQ game data without requiring the desktop app. Lowest priority — only relevant once the app has an established user base and the data model is stable.
