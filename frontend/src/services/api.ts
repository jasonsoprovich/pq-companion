import type { Config } from '../types/config'
import type { BlockedBuffEntry, BlockedBuffsView } from '../types/blockbuff'
import type { Item, ItemSources, ItemQuests, QuestSummary, SearchResult, ItemShoppingRoute, ItemShoppingRouteOptions, ItemDisplayShown, MoldRef } from '../types/item'
import type { NPC, NPCSpawns, NPCLootTable, NPCFaction, NPCSpells, NPCMerchant, PatrolRoute } from '../types/npc'
import type { Mod2Stats } from '../types/item'
import type {
  MapStatus, MapZone, MapZoneDetail, MapGeometry, UserAnnotation,
  GameMapExportStatus, GameMapExportResult, ZoneNPCLocation, ZoneSpawnPoint, ExternalMapStatus, NPCLook,
} from '../types/map'
import type { BuffStatDelta, Spell, SpellCrossRefs, ShoppingRoute, ShoppingRouteOptions } from '../types/spell'
import type { EmoteColumnsPatch, EmoteStatus, SpellEmote, SpellEmoteDiff } from '../types/emote'
import type {
  Zone,
  ZoneConnection,
  ZoneGroundSpawn,
  ZoneForageItem,
  ZoneDropItem,
  ZoneNPCSpawn,
} from '../types/zone'
import type {
  ZealInventoryResponse,
  ZealSpellbookResponse,
  AllInventoriesResponse,
  ZealSpellsetsResponse,
  AllSpellsetsResponse,
  ZealBandolierResponse,
  AllBandoliersResponse,
  BandolierSlotItemsResponse,
  BandolierBagStatus,
  ZealMacrosResponse,
  KeyBind,
  Page10Binds,
  AllMacrosResponse,
  MacroButton,
  TextColorsResponse,
  ZealInstallStatus,
  ZealPipeStatus,
  ZealSettings,
  MacroCommands,
} from '../types/zeal'
import type { KeysResponse, KeysProgressResponse } from '../types/keys'
import type { CharacterRecap, ProgressEvent } from '../types/progress'
import type {
  KeyringMasterResponse,
  KeyringCharactersResponse,
  KeyringCharacterResponse,
} from '../types/keyring'
import type {
  LockoutCharactersResponse,
  LockoutCharacterResponse,
  ZoneLockoutsResponse,
} from '../types/lockouts'
import type {
  PoPResolved, PoPFlagDatasetResponse, PoPSummaryResponse, PoPExport, SeerPreviewResponse, SeerScanResponse,
  PopFlagsPreviewResponse, PopFlagsScanResponse,
} from '../types/popflag'
import type { Backup, BackupFile, BackupsResponse, TrackedFile } from '../types/backup'
import type { LogTailerStatus, LogFileInfo } from '../types/logEvent'
import type {
  RaidThreatState,
  TargetDistance,
  TargetState,
  ThreatState,
} from '../types/overlay'
import type { CombatState, HistoryFacets, HistoryFilter, HistoryListResponse, StoredDeath, StoredFight } from '../types/combat'
import type { TimerState } from '../types/timer'
import type { RespawnState } from '../types/respawn'
import type { Trigger, TriggerFired, TriggerPack, TriggerCategory, CategoryPlacement, TimerGroup, Action, TimerType, TimerAlertThreshold, TriggerSource, PipeCondition, ExtraPattern, ImportPreview, PackUpdateSummary, PackDiff, PackUpdateMode, PackUpdateResult, ActionTemplate, BulkResult, EmoteChange, TriggerEmoteSuggestion, PatternLocation, TestRequest, TestReport, TestLineResult, TestStatus } from '../types/trigger'
import type { RollsState, RollsSettingsPatch, WinnerRule } from '../types/rolls'
import type { EnumsCatalog } from '../types/enums'
import type {
  RecipeSummary,
  RecipeDetail,
  RecipeTradeskillCount,
  TradeskillModifier,
  TradeskillChance,
  TradeskillAA,
  SkillUpEstimate,
} from '../types/recipe'
import type {
  TraderCharacter,
  TraderListing,
  TraderSession,
  TraderSnapshotInfo,
  TraderCaptureResponse,
} from '../types/trader'
import type { SkillsResponse } from '../types/skill'
import type {
  SandboxResult,
  SandboxSchemaResponse,
  SavedQuery,
  SavedQueryListResponse,
  SavedQueryPack,
  SavedQueryImportResponse,
} from '../types/sandbox'

export interface GlobalSearchResult {
  items: Item[]
  spells: Spell[]
  npcs: NPC[]
  zones: Zone[]
}

import { getBackendBaseUrl } from './backendUrl'
import { isPiperVoice } from '../lib/piper'
import { isKokoroVoice } from '../lib/kokoro'
import { mergeConfigEdits } from '../lib/configMerge'

// A GET can fail to even reach the backend during the brief startup window
// before the sidecar is accepting connections — fetch rejects with a TypeError
// ("Failed to fetch") rather than returning a response. Previously the very
// first page's load (e.g. the Items landing route) could lose that race and
// then never retry, leaving the page empty until the user navigated elsewhere.
// Retry only that connection-level failure, on GETs (idempotent). HTTP error
// *responses* and parse errors are surfaced immediately, never retried.
const GET_CONNECT_RETRIES = 5
const GET_RETRY_DELAY_MS = 250

function isConnectionError(err: unknown): boolean {
  return err instanceof TypeError
}

async function get<T>(path: string, signal?: AbortSignal): Promise<T> {
  const baseUrl = await getBackendBaseUrl()
  let lastErr: unknown
  for (let attempt = 0; attempt <= GET_CONNECT_RETRIES; attempt++) {
    try {
      const res = await fetch(`${baseUrl}${path}`, { signal })
      if (!res.ok) {
        const err = await res.json().catch(() => ({ error: res.statusText }))
        throw new Error(err.error ?? res.statusText)
      }
      return res.json() as Promise<T>
    } catch (err) {
      if (!isConnectionError(err)) throw err
      lastErr = err
      if (attempt < GET_CONNECT_RETRIES) {
        await new Promise((r) => setTimeout(r, GET_RETRY_DELAY_MS))
      }
    }
  }
  throw lastErr
}

async function post<T>(path: string, body?: unknown): Promise<T> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error ?? res.statusText)
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}

/** A failed write, with the HTTP status so callers can spot a 409 conflict. */
export class ApiError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

async function put<T>(path: string, body: unknown): Promise<T> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}${path}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new ApiError(err.error ?? res.statusText, res.status)
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}

async function patch<T>(path: string, body: unknown): Promise<T> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}${path}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error ?? res.statusText)
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}

async function del<T = void>(path: string): Promise<T> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}${path}`, { method: 'DELETE' })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error ?? res.statusText)
  }
  // Some endpoints (DELETE /api/app/import) return a small JSON body;
  // others (DELETE /api/backups/{id}) return 204 with no body. Try to parse,
  // fall back to undefined for the void case.
  const text = await res.text()
  if (!text) return undefined as T
  try {
    return JSON.parse(text) as T
  } catch {
    return undefined as T
  }
}

// ── Items ──────────────────────────────────────────────────────────────────────

export interface ItemSearchFilter {
  baneBody?: number
  race?: number
  class?: number
  minLevel?: number
  maxLevel?: number
  slot?: number
  itemType?: number // -1 = any
  hideNoDrop?: boolean // exclude NO DROP items
  minSTR?: number
  minSTA?: number
  minAGI?: number
  minDEX?: number
  minWIS?: number
  minINT?: number
  minCHA?: number
  minHP?: number
  minMana?: number
  minAC?: number
  minMR?: number
  minCR?: number
  minDR?: number
  minFR?: number
  minPR?: number
  // Instrument mod filter: -1 = any, else an items.bardtype code. Results
  // come back sorted by modifier, highest first.
  bardType?: number
}

export function searchItems(
  q: string,
  limit = 50,
  offset = 0,
  filter: ItemSearchFilter = {},
): Promise<SearchResult<Item>> {
  const params = new URLSearchParams({ q, limit: String(limit), offset: String(offset) })
  if (filter.baneBody && filter.baneBody > 0) params.set('bane_body', String(filter.baneBody))
  if (filter.race && filter.race > 0) params.set('race', String(filter.race))
  if (filter.class && filter.class > 0) params.set('class', String(filter.class))
  if (filter.minLevel && filter.minLevel > 0) params.set('min_level', String(filter.minLevel))
  if (filter.maxLevel && filter.maxLevel > 0) params.set('max_level', String(filter.maxLevel))
  if (filter.slot && filter.slot > 0) params.set('slot', String(filter.slot))
  if (filter.itemType !== undefined && filter.itemType >= 0) params.set('item_type', String(filter.itemType))
  if (filter.hideNoDrop) params.set('hide_nodrop', '1')
  if (filter.bardType) params.set('bard_type', String(filter.bardType))
  if (filter.minSTR && filter.minSTR > 0) params.set('min_str', String(filter.minSTR))
  if (filter.minSTA && filter.minSTA > 0) params.set('min_sta', String(filter.minSTA))
  if (filter.minAGI && filter.minAGI > 0) params.set('min_agi', String(filter.minAGI))
  if (filter.minDEX && filter.minDEX > 0) params.set('min_dex', String(filter.minDEX))
  if (filter.minWIS && filter.minWIS > 0) params.set('min_wis', String(filter.minWIS))
  if (filter.minINT && filter.minINT > 0) params.set('min_int', String(filter.minINT))
  if (filter.minCHA && filter.minCHA > 0) params.set('min_cha', String(filter.minCHA))
  if (filter.minHP && filter.minHP > 0) params.set('min_hp', String(filter.minHP))
  if (filter.minMana && filter.minMana > 0) params.set('min_mana', String(filter.minMana))
  if (filter.minAC && filter.minAC > 0) params.set('min_ac', String(filter.minAC))
  if (filter.minMR && filter.minMR > 0) params.set('min_mr', String(filter.minMR))
  if (filter.minCR && filter.minCR > 0) params.set('min_cr', String(filter.minCR))
  if (filter.minDR && filter.minDR > 0) params.set('min_dr', String(filter.minDR))
  if (filter.minFR && filter.minFR > 0) params.set('min_fr', String(filter.minFR))
  if (filter.minPR && filter.minPR > 0) params.set('min_pr', String(filter.minPR))
  return get<SearchResult<Item>>(`/api/items?${params}`)
}

export function getItem(id: number): Promise<Item> {
  return get<Item>(`/api/items/${id}`)
}

// Item Info overlay: the item last opened in game (null before the first
// item window), and the developer tool that fakes one.
export function getLastItemDisplay(): Promise<ItemDisplayShown | null> {
  return get<ItemDisplayShown | null>('/api/item-display/last')
}

// Forgets the current Item Info item; every open view empties out.
export function clearItemDisplay(): Promise<void> {
  return post<void>('/api/item-display/clear')
}

// Shows an item in the Item Info overlay (a chat window item link click).
export function showItemDisplay(itemId: number): Promise<ItemDisplayShown> {
  return post<ItemDisplayShown>('/api/item-display/show', { item_id: itemId })
}

export function simulateItemDisplay(itemId: number): Promise<ItemDisplayShown> {
  return post<ItemDisplayShown>('/api/item-display/simulate', { item_id: itemId })
}

export function getItemSources(id: number): Promise<ItemSources> {
  return get<ItemSources>(`/api/items/${id}/sources`)
}

export function getItemQuests(id: number): Promise<ItemQuests> {
  return get<ItemQuests>(`/api/items/${id}/quests`)
}

export function searchQuests(
  query: string,
  opts: { limit?: number; offset?: number } = {},
): Promise<SearchResult<QuestSummary>> {
  const p = new URLSearchParams()
  if (query) p.set('q', query)
  if (opts.limit != null) p.set('limit', String(opts.limit))
  if (opts.offset != null) p.set('offset', String(opts.offset))
  return get<SearchResult<QuestSummary>>(`/api/quests?${p}`)
}

// ── Tradeskill recipes ──────────────────────────────────────────────────────────

export interface RecipeSearchFilter {
  tradeskill?: number // -1 / undefined = any
  trivialMin?: number
  trivialMax?: number
}

export function searchRecipes(
  q: string,
  limit = 50,
  offset = 0,
  filter: RecipeSearchFilter = {},
): Promise<SearchResult<RecipeSummary>> {
  const params = new URLSearchParams({ q, limit: String(limit), offset: String(offset) })
  if (filter.tradeskill !== undefined && filter.tradeskill >= 0) {
    params.set('tradeskill', String(filter.tradeskill))
  }
  if (filter.trivialMin && filter.trivialMin > 0) params.set('trivial_min', String(filter.trivialMin))
  if (filter.trivialMax && filter.trivialMax > 0) params.set('trivial_max', String(filter.trivialMax))
  return get<SearchResult<RecipeSummary>>(`/api/recipes?${params}`)
}

export function getRecipe(id: number): Promise<RecipeDetail> {
  return get<RecipeDetail>(`/api/recipes/${id}`)
}

export function getRecipeTradeskills(): Promise<RecipeTradeskillCount[]> {
  return get<RecipeTradeskillCount[]>('/api/recipes/tradeskills')
}

// Catalog of items that boost a tradeskill skill (for the success calculator's
// modifier picker), best bonus first, regardless of ownership.
export function getTradeskillModifiers(
  skillId: number,
): Promise<TradeskillModifier[]> {
  return get<{ modifiers: TradeskillModifier[] }>(
    `/api/tradeskills/${skillId}/modifiers`,
  ).then((r) => r.modifiers ?? [])
}

export interface TradeskillChanceParams {
  trivial: number
  skill: number
  mod?: number    // item skill-mod % (max of selected modifiers, not a sum)
  aa?: number     // AA fail-reduction %
  cap?: number    // character's class/level skill cap (max attainable skill)
  nofail?: boolean
}

// Combine success/failure odds for a recipe at a given skill + modifiers.
export function getTradeskillChance(
  p: TradeskillChanceParams,
): Promise<TradeskillChance> {
  const params = new URLSearchParams({
    trivial: String(p.trivial),
    skill: String(p.skill),
  })
  if (p.mod && p.mod > 0) params.set('mod', String(p.mod))
  if (p.aa && p.aa > 0) params.set('aa', String(p.aa))
  if (p.cap && p.cap > 0) params.set('cap', String(p.cap))
  if (p.nofail) params.set('nofail', '1')
  return get<TradeskillChance>(`/api/tradeskills/chance?${params}`)
}

export function getRecipeRaw(id: number): Promise<RawRow> {
  return get<RawRow>(`/api/recipes/${id}/raw`)
}

// Global (not per-character) favorite recipes.
export function listFavoriteRecipes(): Promise<RecipeSummary[]> {
  return get<RecipeSummary[]>('/api/favorite-recipes')
}

export function addFavoriteRecipe(recipeId: number): Promise<void> {
  return post<void>('/api/favorite-recipes', { recipe_id: recipeId })
}

export function removeFavoriteRecipe(recipeId: number): Promise<void> {
  return del(`/api/favorite-recipes/${recipeId}`)
}

// ── Enums catalog ──────────────────────────────────────────────────────────────

export function getEnums(): Promise<EnumsCatalog> {
  return get<EnumsCatalog>('/api/enums')
}

// ── Spells ─────────────────────────────────────────────────────────────────────

// Spells-page filters beyond class/level. Omitted fields mean "any".
export interface SpellSearchExtraFilters {
  beneficial?: boolean
  targetTypes?: number[]
  resistTypes?: number[]
  skill?: number
  effect?: number
}

export function searchSpells(
  q: string,
  limit = 50,
  offset = 0,
  classIndex = -1,
  minLevel = 0,
  maxLevel = 0,
  goodEffectOnly = false,
  extra: SpellSearchExtraFilters = {},
): Promise<SearchResult<Spell>> {
  const params = new URLSearchParams({ q, limit: String(limit), offset: String(offset) })
  if (classIndex >= 0) params.set('class', String(classIndex))
  if (minLevel > 0) params.set('minLevel', String(minLevel))
  if (maxLevel > 0) params.set('maxLevel', String(maxLevel))
  if (goodEffectOnly) params.set('goodEffect', '1')
  if (extra.beneficial !== undefined) params.set('beneficial', extra.beneficial ? '1' : '0')
  if (extra.targetTypes?.length) params.set('targetType', extra.targetTypes.join(','))
  if (extra.resistTypes?.length) params.set('resist', extra.resistTypes.join(','))
  if (extra.skill !== undefined) params.set('skill', String(extra.skill))
  if (extra.effect !== undefined) params.set('effect', String(extra.effect))
  return get<SearchResult<Spell>>(`/api/spells?${params}`)
}

// ── Blocked buffs (#blockbuff editor) ──────────────────────────────────────────

export function getBlockedBuffs(character: string): Promise<BlockedBuffsView> {
  return get<BlockedBuffsView>(`/api/blockbuffs/?character=${encodeURIComponent(character)}`)
}

export function putBlockedBuffs(
  character: string,
  entries: BlockedBuffEntry[],
): Promise<BlockedBuffsView> {
  return put<BlockedBuffsView>('/api/blockbuffs/', { character, entries })
}

export function adoptBlockedBuffs(character: string): Promise<BlockedBuffsView> {
  return post<BlockedBuffsView>('/api/blockbuffs/adopt', { character })
}

export function getSpell(id: number): Promise<Spell> {
  return get<Spell>(`/api/spells/${id}`)
}

export function getSpellCrossRefs(id: number): Promise<SpellCrossRefs> {
  return get<SpellCrossRefs>(`/api/spells/${id}/items`)
}

export interface SpellStatDeltaEntry {
  name: string
  icon: number
  delta: BuffStatDelta
}

// Batch-resolve buff stat deltas for a list of spell IDs. Returns a map
// keyed by stringified spell ID. IDs that don't resolve to a spell are
// silently omitted. Each entry also includes the spell's name and icon so
// the raid-buff / live-buff UIs can render labels without a second fetch.
export function getSpellStatDeltas(ids: number[]): Promise<Record<string, SpellStatDeltaEntry>> {
  return post<Record<string, SpellStatDeltaEntry>>(`/api/spells/stat-deltas`, { ids })
}

// Compute an efficient shopping route covering the given spells: an ordered
// list of zones to visit (fewest-zones greedy set-cover), the spells/vendors
// at each, and any spells no vendor sells. Optionally exclude towns by
// alignment and order the stops from a starting zone. Used by the checklist.
export function getShoppingRoute(
  spellIds: number[],
  opts: ShoppingRouteOptions = {},
): Promise<ShoppingRoute> {
  return post<ShoppingRoute>(`/api/spells/shopping-route`, {
    spell_ids: spellIds,
    exclude_alignments: opts.excludeAlignments ?? [],
    start_zone: opts.startZone ?? '',
    exclude_zones: opts.excludeZones ?? [],
  })
}

export function getItemShoppingRoute(
  itemIds: number[],
  opts: ItemShoppingRouteOptions = {},
): Promise<ItemShoppingRoute> {
  return post<ItemShoppingRoute>(`/api/items/shopping-route`, {
    item_ids: itemIds,
    exclude_alignments: opts.excludeAlignments ?? [],
    start_zone: opts.startZone ?? '',
    exclude_zones: opts.excludeZones ?? [],
  })
}

// ── NPCs ───────────────────────────────────────────────────────────────────────

export function searchNPCs(
  q: string,
  limit = 50,
  offset = 0,
  showPlaceholders = false,
): Promise<SearchResult<NPC>> {
  const params = new URLSearchParams({ q, limit: String(limit), offset: String(offset) })
  if (showPlaceholders) params.set('show_placeholders', '1')
  return get<SearchResult<NPC>>(`/api/npcs?${params}`)
}

export function getNPC(id: number): Promise<NPC> {
  return get<NPC>(`/api/npcs/${id}`)
}

export function getNPCSpawns(id: number): Promise<NPCSpawns> {
  return get<NPCSpawns>(`/api/npcs/${id}/spawns`)
}

export function getNPCLoot(id: number): Promise<NPCLootTable> {
  return get<NPCLootTable>(`/api/npcs/${id}/loot`)
}

// ── Maps ──────────────────────────────────────────────────────────────────────

export function getMapStatus(): Promise<MapStatus> {
  return get<MapStatus>('/api/maps/status')
}

export function getMapZones(): Promise<{ zones: MapZone[] }> {
  return get<{ zones: MapZone[] }>('/api/maps/zones')
}

export function getMapZone(zone: string): Promise<MapZoneDetail> {
  return get<MapZoneDetail>(`/api/maps/zone/${encodeURIComponent(zone)}`)
}

// ZoneMesh3D is a zone's visible geometry from the user's own client files:
// map-space x/y/z and texture u/v per vertex, and triangle indices in runs
// that each use one material.
export interface ZoneMesh3D {
  positions: Float32Array
  uvs: Float32Array
  indices: Uint32Array
  groups: { start: number; count: number; material: number }[]
  materials: ZoneMaterial3D[]
  // models are placed objects drawn once per placement (mapgen.Model3D);
  // character and item meshes have none.
  models: ZoneModel3D[]
}

// ZoneModel3D is one placed object's unplaced geometry and a 3x4 row-major
// map-space matrix per placement (12 floats each in instances). groups
// index the mesh's materials.
export interface ZoneModel3D {
  positions: Float32Array
  uvs: Float32Array
  indices: Uint32Array
  groups: { start: number; count: number; material: number }[]
  instances: Float32Array
}

// ZoneMaterial3D mirrors mapgen.Material3D. kind: 0 solid, 1 masked
// (colour-keyed cutouts), 2 translucent (opacity applies), 3 additive glow.
// texture is a file name for getZoneTextureUrl, or '' for none. object marks
// a placed object's material (trees, buildings, furniture).
export interface ZoneMaterial3D {
  kind: 0 | 1 | 2 | 3
  opacity: number
  texture: string
  object: boolean
}

// getZoneMesh3D fetches the 3D mesh (mapgen.Mesh3D.Encode: "PQM3"; vertex,
// index, group, material and model counts; float32 positions and uvs,
// uint32 indices and groups; the materials, each kind, opacity, flags, a
// spare byte, and a uint16-length texture name, padded to 4 bytes; then
// each model's counts, geometry and instance matrices). Resolves null when
// the client has no s3d for the zone.
export async function getZoneMesh3D(zone: string): Promise<ZoneMesh3D | null> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}/api/maps/zone/${encodeURIComponent(zone)}/mesh`)
  if (res.status === 404) return null
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    throw new Error(body?.error ?? `mesh ${zone}: ${res.statusText}`)
  }
  return parseMesh3D(await res.arrayBuffer(), `mesh ${zone}`)
}

// parseMesh3D unpacks a PQM2 mesh (mapgen.Mesh3D.Encode), the format of zone
// and character model meshes alike. The arrays view buf without copying.
function parseMesh3D(buf: ArrayBuffer, label: string): ZoneMesh3D {
  const view = new DataView(buf)
  const magic = String.fromCharCode(...new Uint8Array(buf, 0, 4))
  if (magic !== 'PQM3') throw new Error(`${label}: bad format`)
  const verts = view.getUint32(4, true)
  const count = view.getUint32(8, true)
  const groupCount = view.getUint32(12, true)
  const matCount = view.getUint32(16, true)
  const modelCount = view.getUint32(20, true)
  let p = 24
  // Every block but the materials is a multiple of 4 bytes and the
  // materials are padded, so these views are always aligned.
  const geometry = (v: number, n: number, ng: number) => {
    const positions = new Float32Array(buf, p, v * 3)
    p += v * 12
    const uvs = new Float32Array(buf, p, v * 2)
    p += v * 8
    const indices = new Uint32Array(buf, p, n)
    p += n * 4
    const g = new Uint32Array(buf, p, ng * 3)
    p += ng * 12
    const groups = []
    for (let i = 0; i < ng; i++) {
      groups.push({ start: g[i * 3], count: g[i * 3 + 1], material: g[i * 3 + 2] })
    }
    return { positions, uvs, indices, groups }
  }
  const { positions, uvs, indices, groups } = geometry(verts, count, groupCount)
  const bytes = new Uint8Array(buf)
  const materials: ZoneMaterial3D[] = []
  for (let i = 0; i < matCount; i++) {
    const len = view.getUint16(p + 4, true)
    materials.push({
      kind: bytes[p] as ZoneMaterial3D['kind'],
      opacity: bytes[p + 1] / 255,
      object: (bytes[p + 2] & 1) !== 0,
      texture: String.fromCharCode(...bytes.subarray(p + 6, p + 6 + len)),
    })
    p += 6 + len
  }
  p = (p + 3) & ~3
  const models: ZoneModel3D[] = []
  for (let i = 0; i < modelCount; i++) {
    const mv = view.getUint32(p, true)
    const mi = view.getUint32(p + 4, true)
    const mg = view.getUint32(p + 8, true)
    const inst = view.getUint32(p + 12, true)
    p += 16
    const geo = geometry(mv, mi, mg)
    models.push({ ...geo, instances: new Float32Array(buf, p, inst * 12) })
    p += inst * 48
  }
  return { positions, uvs, indices, groups, materials, models }
}

// getZoneTextureUrl is where one of a zone's client textures is served as a
// PNG. masked keeps the colour key as transparency, for cutout materials.
export async function getZoneTextureUrl(zone: string, name: string, masked: boolean): Promise<string> {
  const baseUrl = await getBackendBaseUrl()
  const q = masked ? '?mask=1' : ''
  return `${baseUrl}/api/maps/zone/${encodeURIComponent(zone)}/texture/${encodeURIComponent(name)}${q}`
}

// CharacterModelRef is a resolved character model: the actor the client
// draws for a race and gender, and the character archive it's read from.
export interface CharacterModelRef {
  code: string
  archive: string
}

// resolveCharacterModel asks which model the client draws for a race and
// gender (npc_types numbering; gender 0 male, 1 female, 2 neutral). zone
// prefers that zone's version of an NPC model; luclin asks for the
// Luclin-era player model. Resolves null when the client has none. The
// first call after launch can take several seconds while the backend
// indexes the client's character archives.
export async function resolveCharacterModel(
  race: number,
  gender: number,
  opts: { zone?: string; luclin?: boolean } = {},
): Promise<CharacterModelRef | null> {
  const q = new URLSearchParams({ race: String(race), gender: String(gender) })
  if (opts.zone) q.set('zone', opts.zone)
  if (opts.luclin) q.set('luclin', '1')
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}/api/models/resolve?${q}`)
  if (res.status === 404) return null
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    throw new Error(body?.error ?? `model ${race}: ${res.statusText}`)
  }
  return res.json()
}

// CharacterMeshOptions are the original player models' mesh swaps: a helm
// (1 leather, 2 chain, 3 plate) and the robed body.
export interface CharacterMeshOptions {
  helm?: number
  robe?: boolean
}

// getCharacterMesh3D fetches a character model posed standing, in the same
// format as a zone mesh. Resolves null when the archive has no such model.
export async function getCharacterMesh3D(
  ref: CharacterModelRef,
  opts: CharacterMeshOptions = {},
): Promise<ZoneMesh3D | null> {
  const baseUrl = await getBackendBaseUrl()
  const q = new URLSearchParams()
  if (opts.helm) q.set('helm', String(opts.helm))
  if (opts.robe) q.set('robe', '1')
  const qs = q.size ? `?${q}` : ''
  const res = await fetch(
    `${baseUrl}/api/models/mesh/${encodeURIComponent(ref.archive)}/${encodeURIComponent(ref.code)}${qs}`,
  )
  if (res.status === 404) return null
  if (!res.ok) throw new Error(`model ${ref.code}: ${res.statusText}`)
  return parseMesh3D(await res.arrayBuffer(), `model ${ref.code}`)
}

// ModelTextureSwap replaces one of a model's textures to dress it.
export interface ModelTextureSwap {
  from: string
  archive: string
  name: string
  slot: number
  fallback?: boolean
}

// WornModel is a model a Luclin character wears (hair, robe, a piece of
// plate): item model `item` in `archive`, hung from bone `point`. slot is
// the material slot whose tint it takes, -1 for hair and beards; tint is
// a hair or beard's own colour (0xRRGGBB).
export interface WornModel {
  item: string
  archive: string
  point: AttachPoint
  slot: number
  tint?: number
}

// ModelLooks is a character's face, hair and eyes, picked by hand (the
// game logs none of them). -1 is "none" for hair and beard, and "the
// default" for the colours; eyes 0 keeps the model's own.
export interface ModelLooks {
  face: number
  hair: number
  hair_color: number
  beard: number
  beard_color: number
  eyes: number
}

export const DEFAULT_LOOKS: ModelLooks = {
  face: 0, hair: 0, hair_color: -1, beard: -1, beard_color: -1, eyes: 0,
}

// ModelLookOptions is what a model's looks can be in this client: faces
// 0..faces-1, the hairstyles and beards it has models for, its race's
// hair colours (0xRRGGBB) and the eye colours, each with its texture in
// lgequip.s3d.
export interface ModelLookOptions {
  faces: number
  hair: number[]
  beards: number[]
  hair_colors: { index: number; rgb: number }[]
  default_hair_color: number
  eyes: { index: number; texture: string }[]
}

export function getModelLooks(ref: CharacterModelRef): Promise<ModelLookOptions> {
  return get<ModelLookOptions>(
    `/api/models/looks/${encodeURIComponent(ref.archive)}/${encodeURIComponent(ref.code)}`,
  )
}

// ModelOutfit is how to dress a model: load it with helm and robe, then
// make the texture swaps and, on a Luclin model, put on the worn models.
// missing lists slots this model has no texture for (they stay as
// loaded).
export interface ModelOutfit {
  helm: number
  robe: boolean
  swaps: ModelTextureSwap[]
  missing: number[]
  wear: WornModel[]
}

// getModelOutfit asks how a player model looks wearing mats, one material
// per slot: head, chest, arms, wrist, hands, legs, feet. monk matters
// because only monks show the monk armor material; looks are the face,
// hair and eyes.
export async function getModelOutfit(
  ref: CharacterModelRef,
  mats: number[],
  monk = false,
  looks: ModelLooks = DEFAULT_LOOKS,
): Promise<ModelOutfit> {
  const qs = new URLSearchParams({
    mats: mats.join(','),
    face: String(looks.face),
    hair: String(looks.hair),
    haircolor: String(looks.hair_color),
    beard: String(looks.beard),
    beardcolor: String(looks.beard_color),
    eyes: String(looks.eyes),
  })
  if (monk) qs.set('monk', '1')
  return get<ModelOutfit>(
    `/api/models/outfit/${encodeURIComponent(ref.archive)}/${encodeURIComponent(ref.code)}?${qs}`,
  )
}

// locateItemModel finds the archive holding an item's model (its idfile,
// "IT63"). Resolves null when the client has none.
export async function locateItemModel(idfile: string): Promise<CharacterModelRef | null> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}/api/models/locate/${encodeURIComponent(idfile)}`)
  if (res.status === 404 || res.status === 400) return null
  if (!res.ok) throw new Error(`item model ${idfile}: ${res.statusText}`)
  return res.json()
}

// AttachPoint is a bone items hang from: the hands and shield arm, and the
// bones of the Luclin worn models.
export type AttachPoint =
  | 'R_POINT' | 'L_POINT' | 'SHIELD_POINT'
  | 'HAIR_POINT' | 'BEARD_POINT' | 'HEAD_POINT' | 'CHEST_POINT' | 'TUNIC_POINT'
  | 'SHOULDR_POINT' | 'SHOULDL_POINT' | 'GAUNTR_POINT' | 'GAUNTL_POINT'
  | 'PELVIS_POINT' | 'LEGL_POINT' | 'LEGR_POINT'

// getAttachedMesh3D fetches an item model placed at one of a model's
// attachment points, in the model's space. Its textures are in item.archive.
export async function getAttachedMesh3D(
  ref: CharacterModelRef,
  point: AttachPoint,
  item: CharacterModelRef,
): Promise<ZoneMesh3D | null> {
  const baseUrl = await getBackendBaseUrl()
  const parts = [ref.archive, ref.code, point, item.archive, item.code].map(encodeURIComponent)
  const res = await fetch(`${baseUrl}/api/models/attach/${parts.join('/')}`)
  if (res.status === 404) return null
  if (!res.ok) throw new Error(`attach ${item.code}: ${res.statusText}`)
  return parseMesh3D(await res.arrayBuffer(), `item ${item.code}`)
}

// ItemAppearance is what an item looks like worn: material picks the armor
// texture, color tints it (0xRRGGBB, 0 for none), id_file is the model of
// a held item.
export interface ItemAppearance {
  id: number
  name: string
  icon: number
  slots: number
  item_type: number
  material: number
  color: number
  id_file: string
}

// NPCModelLook is how an NPC is drawn (db.NPCLook) and the zone whose
// version of its model to prefer ("" for none).
export interface NPCModelLook extends NPCLook {
  zone: string
}

export function getNPCModelLook(id: number): Promise<NPCModelLook> {
  return get<NPCModelLook>(`/api/models/npc/${id}`)
}

// Illusion is a look illusion spells give their target: a race in a
// texture set (an elemental's earth, fire, water or air), and the gender
// it's shown as (-1 for the target's own, on the player races; else 0
// male, 1 female, 2 neutral).
export interface Illusion {
  race: number
  texture: number
  gender: number
  name: string
  spells: string[]
}

export function getIllusions(): Promise<Illusion[]> {
  return get<Illusion[]>('/api/models/illusions')
}

export function getItemAppearances(ids: number[]): Promise<ItemAppearance[]> {
  return get<ItemAppearance[]>(`/api/models/items?ids=${ids.join(',')}`)
}

// searchWearables finds items to try on in a slot (items.slots bits).
export function searchWearables(slots: number, q: string, signal?: AbortSignal): Promise<ItemAppearance[]> {
  const qs = new URLSearchParams({ slots: String(slots), q })
  return get<ItemAppearance[]>(`/api/models/wearables?${qs}`, signal)
}

// CharacterAppearance is the gender (0 male, 1 female), model era and
// looks saved for a character; the game logs none of them.
export interface CharacterAppearance extends ModelLooks {
  name: string
  gender: number
  luclin: boolean
}

// PersonModel is the race, gender and looks to draw a player as; known is
// false when nothing says which race they are. seen marks a look from how
// Zeal last saw them in game, with their model height (size) and what
// they wore (dress: material and 0xRRGGBB tint per armor slot, held items'
// models).
export interface PersonModel extends ModelLooks {
  name: string
  race: number
  gender: number
  known: boolean
  seen: boolean
  size?: number
  dress?: { mats: number[]; tints: number[]; primary?: string; secondary?: string }
}

export function getPeopleModels(names: string[]): Promise<PersonModel[]> {
  return get<PersonModel[]>(`/api/models/people?names=${encodeURIComponent(names.join(','))}`)
}

export function getCharacterAppearance(name: string): Promise<CharacterAppearance> {
  return get<CharacterAppearance>(`/api/models/appearance/${encodeURIComponent(name)}`)
}

export function setCharacterAppearance(a: CharacterAppearance): Promise<CharacterAppearance> {
  return put<CharacterAppearance>(`/api/models/appearance/${encodeURIComponent(a.name)}`, a)
}

// getCharacterTextureUrl is where one of a character archive's textures is
// served as a PNG. masked keeps the colour key as transparency; size is
// the largest side wanted (the backend serves 256 at most).
export async function getCharacterTextureUrl(
  archive: string, name: string, masked: boolean, size = 256,
): Promise<string> {
  const baseUrl = await getBackendBaseUrl()
  const params = new URLSearchParams()
  if (masked) params.set('mask', '1')
  if (size < 256) params.set('size', String(size))
  const q = params.size ? `?${params}` : ''
  return `${baseUrl}/api/models/texture/${encodeURIComponent(archive)}/${encodeURIComponent(name)}${q}`
}

// getMapGeometry fetches packed int16 segments and wraps them without copying.
// The endpoint is immutable and cache-forever, so repeat zone switches are free.
export async function getMapGeometry(zone: string, layer = 0): Promise<MapGeometry> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(
    `${baseUrl}/api/maps/zone/${encodeURIComponent(zone)}/geometry?layer=${layer}`,
  )
  if (!res.ok) throw new Error(`geometry ${zone}: ${res.statusText}`)
  const buf = await res.arrayBuffer()
  return { count: buf.byteLength / 12, coords: new Int16Array(buf) }
}

// getExternalMapStatus reports whether the user has a third-party .txt map pack
// installed in their own EQ folder.
export function getExternalMapStatus(): Promise<ExternalMapStatus> {
  return get<ExternalMapStatus>('/api/maps/external/status')
}

// getExternalMapGeometry fetches one zone from the installed pack.
//
// 15 bytes per segment rather than the built-in endpoint's 12: six int16
// coordinates plus the pack's RGB. The two views share the buffer, so nothing
// is copied.
export async function getExternalMapGeometry(zone: string): Promise<MapGeometry> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}/api/maps/external/zone/${encodeURIComponent(zone)}`)
  if (!res.ok) throw new Error(`external geometry ${zone}: ${res.statusText}`)
  // Whether this pack's map for the zone describes the same place the server
  // does — see mapfiles.CheckAlignment. Absent when there were too few shared
  // landmarks to judge, which is "unknown", not "fine".
  const landmarks = Number(res.headers.get('X-Map-Landmarks') ?? 0)
  const alignment = landmarks
    ? {
        landmarks,
        offset: Number(res.headers.get('X-Map-Offset') ?? 0),
        mismatch: res.headers.get('X-Map-Mismatch') === '1',
      }
    : undefined
  const buf = await res.arrayBuffer()
  const count = Math.floor(buf.byteLength / 15)
  // Split into two flat arrays so the renderer's inner loop indexes straight
  // into them instead of unpacking a struct per segment per frame.
  const coords = new Int16Array(count * 6)
  const colors = new Uint8Array(count * 3)
  const view = new DataView(buf)
  for (let i = 0; i < count; i++) {
    const o = i * 15
    for (let j = 0; j < 6; j++) coords[i * 6 + j] = view.getInt16(o + j * 2, true)
    colors[i * 3] = view.getUint8(o + 12)
    colors[i * 3 + 1] = view.getUint8(o + 13)
    colors[i * 3 + 2] = view.getUint8(o + 14)
  }
  return { count, coords, colors, alignment }
}

// ── User map annotations (phase 4c) ───────────────────────────────────────────
// These live in user.db, not the shipped maps.db, so they survive app updates.

export function listMapAnnotations(zone: string): Promise<{ annotations: UserAnnotation[] }> {
  return get<{ annotations: UserAnnotation[] }>(
    `/api/maps/zone/${encodeURIComponent(zone)}/annotations`,
  )
}

export function createMapAnnotation(
  zone: string,
  body: { x: number; y: number; z: number; category: string; label: string },
): Promise<UserAnnotation> {
  return post<UserAnnotation>(`/api/maps/zone/${encodeURIComponent(zone)}/annotations`, body)
}

export function updateMapAnnotation(
  id: number,
  body: { category: string; label: string },
): Promise<UserAnnotation> {
  return put<UserAnnotation>(`/api/maps/annotations/${id}`, body)
}

export async function deleteMapAnnotation(id: number): Promise<void> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}/api/maps/annotations/${id}`, { method: 'DELETE' })
  if (!res.ok) throw new Error(`delete annotation ${id}: ${res.statusText}`)
}

// getMapAnnotationExport returns every marker in the same shape
// internal/mapgen/annotations.json reads, so a submission needs no conversion.
export function getMapAnnotationExport(): Promise<unknown> {
  return get<unknown>('/api/maps/annotations/export')
}

// ── In-game map export (phase 6) ──────────────────────────────────────────────

export function getGameMapExportStatus(): Promise<GameMapExportStatus> {
  return get<GameMapExportStatus>('/api/maps/game-export/status')
}

export function runGameMapExport(categories: string[]): Promise<GameMapExportResult> {
  return post<GameMapExportResult>('/api/maps/game-export', { categories })
}

export async function removeGameMapExport(): Promise<{ removed: number; kept: number }> {
  const baseUrl = await getBackendBaseUrl()
  const res = await fetch(`${baseUrl}/api/maps/game-export`, { method: 'DELETE' })
  if (!res.ok) throw new Error(`remove map export: ${res.statusText}`)
  return res.json() as Promise<{ removed: number; kept: number }>
}

// getNPCPatrols returns an NPC's waypoint paths. Server data — no static map
// pack has these, because patrol grids are not in the client files.
export function getNPCPatrols(id: number): Promise<{ routes: PatrolRoute[] }> {
  return get<{ routes: PatrolRoute[] }>(`/api/npcs/${id}/patrol`)
}

export function getNPCMerchant(id: number): Promise<NPCMerchant> {
  return get<NPCMerchant>(`/api/npcs/${id}/merchant`)
}

export function getNPCFaction(id: number): Promise<NPCFaction | null> {
  return get<NPCFaction | null>(`/api/npcs/${id}/faction`)
}

export function getNPCSpells(id: number): Promise<NPCSpells | null> {
  return get<NPCSpells | null>(`/api/npcs/${id}/spells`)
}

// ── Zones ──────────────────────────────────────────────────────────────────────

export interface ZoneSearchFilters {
  expansion?: number
}

export function searchZones(
  q: string,
  filters: ZoneSearchFilters = {},
  limit = 50,
  offset = 0,
): Promise<SearchResult<Zone>> {
  const params = new URLSearchParams({ q, limit: String(limit), offset: String(offset) })
  if (filters.expansion !== undefined) {
    params.set('expansion', String(filters.expansion))
  }
  return get<SearchResult<Zone>>(`/api/zones?${params}`)
}

export function getZoneExpansions(): Promise<number[]> {
  return get<number[]>('/api/zones/expansions')
}

export function getZone(id: number): Promise<Zone> {
  return get<Zone>(`/api/zones/${id}`)
}

export function getZoneByShortName(shortName: string): Promise<Zone> {
  return get<Zone>(`/api/zones/short/${encodeURIComponent(shortName)}`)
}

// ── Charm Pet Finder (developer-tab feature) ───────────────────────────────────

// CharmSpellOption is one selectable charm spell for a class. restriction is
// "", "animal", "undead", or "summoned".
export interface CharmSpellOption {
  spell_id: number
  name: string
  req_level: number
  max_charm_level: number
  restriction?: string
}

// CharmPet is one charmable NPC. Stats are min..max ranges across the NPC's
// spawn level range (min === max for fixed-level spawns).
export interface CharmPet {
  npc_id: number
  name: string
  class: number
  class_name: string
  body_type: number
  body_type_name: string
  level_min: number
  level_max: number
  hp_min: number
  hp_max: number
  max_hit_min: number
  max_hit_max: number
  attack_delay: number
  dps_min: number
  dps_max: number
  mr: number
  summon: boolean
  gate: boolean
  caster: boolean
  abilities?: string[]
  level_warning: boolean
  land_chance: number
  binary: boolean
}

export interface CharmPetsResponse {
  zone: string
  spell_id: number
  spell_name: string
  max_charm_level: number
  restriction?: string
  count: number
  pets: CharmPet[]
}

export function getCharmSpells(classIndex: number): Promise<CharmSpellOption[]> {
  return get<CharmSpellOption[]>(`/api/charm/spells?class=${classIndex}`)
}

export function getCharmPets(params: {
  zone: string
  classIndex: number
  level: number
  spellID: number
  casterCHA?: number
}): Promise<CharmPetsResponse> {
  const q = new URLSearchParams({
    zone: params.zone,
    class: String(params.classIndex),
    level: String(params.level),
    spell_id: String(params.spellID),
  })
  if (params.casterCHA && params.casterCHA > 0) {
    q.set('caster_cha', String(params.casterCHA))
  }
  return get<CharmPetsResponse>(`/api/charm/pets?${q}`)
}

// ── Raw row (experimental) ─────────────────────────────────────────────────────

export interface RawField {
  name: string
  value: unknown
}

export interface RawRow {
  table: string
  fields: RawField[]
}

export function getItemRaw(id: number): Promise<RawRow> {
  return get<RawRow>(`/api/items/${id}/raw`)
}

export function getSpellRaw(id: number): Promise<RawRow> {
  return get<RawRow>(`/api/spells/${id}/raw`)
}

export function getNPCRaw(id: number): Promise<RawRow> {
  return get<RawRow>(`/api/npcs/${id}/raw`)
}

export function getZoneRaw(id: number): Promise<RawRow> {
  return get<RawRow>(`/api/zones/${id}/raw`)
}

// ── Global Search ──────────────────────────────────────────────────────────────

export function globalSearch(q: string, limit = 5): Promise<GlobalSearchResult> {
  const params = new URLSearchParams({ q, limit: String(limit) })
  return get<GlobalSearchResult>(`/api/search?${params}`)
}

export function getNPCsByZone(
  shortName: string,
  limit = 1000,
  offset = 0,
): Promise<SearchResult<NPC>> {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset) })
  return get<SearchResult<NPC>>(`/api/zones/short/${encodeURIComponent(shortName)}/npcs?${params}`)
}

export function getZoneConnections(shortName: string): Promise<ZoneConnection[]> {
  return get<ZoneConnection[]>(`/api/zones/short/${encodeURIComponent(shortName)}/connections`)
}

export function getZoneGroundSpawns(shortName: string): Promise<ZoneGroundSpawn[]> {
  return get<ZoneGroundSpawn[]>(`/api/zones/short/${encodeURIComponent(shortName)}/ground-spawns`)
}

// getZoneNPCLocations returns every NPC spawn point in a zone, for map search.
export function getZoneSpawnPoints(shortName: string): Promise<ZoneSpawnPoint[]> {
  return get<ZoneSpawnPoint[]>(
    `/api/zones/short/${encodeURIComponent(shortName)}/spawn-points`,
  )
}

export function getZoneNPCLocations(shortName: string): Promise<ZoneNPCLocation[]> {
  return get<ZoneNPCLocation[]>(
    `/api/zones/short/${encodeURIComponent(shortName)}/npc-locations`,
  )
}

export function getZoneForage(shortName: string): Promise<ZoneForageItem[]> {
  return get<ZoneForageItem[]>(`/api/zones/short/${encodeURIComponent(shortName)}/forage`)
}

export function getZoneNPCSpawns(shortName: string): Promise<ZoneNPCSpawn[]> {
  return get<ZoneNPCSpawn[]>(`/api/zones/short/${encodeURIComponent(shortName)}/npc-spawns`)
}

export type ZoneDropsSort = 'item' | 'npc' | 'chance'

export interface ZoneDropsOptions {
  sort?: ZoneDropsSort
  desc?: boolean
  // Substring matched against item name or NPC name.
  q?: string
  // Minimum effective drop rate, in percent.
  minChance?: number
}

export function getZoneDrops(
  shortName: string,
  opts: ZoneDropsOptions = {},
  limit = 100,
  offset = 0,
): Promise<SearchResult<ZoneDropItem>> {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset) })
  if (opts.sort) params.set('sort', opts.sort)
  if (opts.desc) params.set('dir', 'desc')
  if (opts.q?.trim()) params.set('q', opts.q.trim())
  if (opts.minChance && opts.minChance > 0) params.set('min_chance', String(opts.minChance))
  return get<SearchResult<ZoneDropItem>>(
    `/api/zones/short/${encodeURIComponent(shortName)}/drops?${params}`,
  )
}

// ── Quarm client version ──────────────────────────────────────────────────────

export function getQuarmClientStatus(): Promise<import('../types/quarm').QuarmClientStatus> {
  return get<import('../types/quarm').QuarmClientStatus>('/api/quarm/client-status')
}

export function getEqwStatus(): Promise<import('../types/quarm').EqwStatus> {
  return get<import('../types/quarm').EqwStatus>('/api/eqw/status')
}

// ── Piper (local TTS) ─────────────────────────────────────────────────────────

export function getPiperStatus(): Promise<import('../lib/piper').PiperStatus> {
  return get<import('../lib/piper').PiperStatus>('/api/piper/status')
}

/**
 * Synthesize `text` in the configured Piper voice, returning the cached WAV
 * path (generated on a cache miss). Rejects when Piper is disabled,
 * misconfigured, or the spawn fails — callers use that to fall back to Web
 * Speech, so a rejection here is a normal, non-fatal outcome.
 *
 * Pass `force: true` to bypass the cache and always regenerate — used by the
 * Settings "Test voice" button, since the cache key is mode-independent (a
 * phrase generated once is replayable regardless of spawn/warm mode), so a
 * normal cache hit would never actually exercise the currently selected
 * mode's live synthesis path.
 */
export function piperSynthesize(text: string, force = false): Promise<{ path: string }> {
  return post<{ path: string }>('/api/piper/synthesize', { text, force })
}

export function clearPiperCache(): Promise<{ removed: number }> {
  return post<{ removed: number }>('/api/piper/clear-cache')
}

// ── Kokoro (local TTS) ────────────────────────────────────────────────────────

export function getKokoroStatus(): Promise<import('../lib/kokoro').KokoroStatus> {
  return get<import('../lib/kokoro').KokoroStatus>('/api/kokoro/status')
}

/**
 * Synthesize `text` in the configured Kokoro voice, returning the cached WAV
 * path (generated on a cache miss). Rejects when Kokoro is disabled,
 * misconfigured, or the spawn fails — callers use that to fall back to Web
 * Speech, so a rejection here is a normal, non-fatal outcome.
 *
 * Pass `force: true` to bypass the cache and always regenerate — used by the
 * Settings "Test voice" button.
 */
export function kokoroSynthesize(text: string, force = false): Promise<{ path: string }> {
  return post<{ path: string }>('/api/kokoro/synthesize', { text, force })
}

export function clearKokoroCache(): Promise<{ removed: number }> {
  return post<{ removed: number }>('/api/kokoro/clear-cache')
}

// ── Windows voices (routed TTS) ─────────────────────────────────────────────

/**
 * Render `text` in a built-in Windows (Web Speech) voice to a cached WAV so
 * it can be played on the chosen alert output device — Web Speech itself
 * only plays on the Windows default device. Empty voice = Windows default.
 * Rejects (503) off Windows or on any synthesis failure; callers fall back to
 * Web Speech.
 */
export function sapiSynthesize(
  text: string,
  voice: string,
  rate: number,
): Promise<{ path: string }> {
  return post<{ path: string }>('/api/sapi/synthesize', { text, voice, rate })
}

// ── Zeal ───────────────────────────────────────────────────────────────────────

export function detectZeal(path?: string): Promise<ZealInstallStatus> {
  const qs = path ? `?path=${encodeURIComponent(path)}` : ''
  return get<ZealInstallStatus>(`/api/zeal/detect${qs}`)
}

export function getZealSettings(path?: string): Promise<ZealSettings> {
  const qs = path ? `?path=${encodeURIComponent(path)}` : ''
  return get<ZealSettings>(`/api/zeal/settings${qs}`)
}

export function getZealPipeStatus(): Promise<ZealPipeStatus> {
  return get<ZealPipeStatus>('/api/zeal/pipe-status')
}

export function getZealInventory(character?: string): Promise<ZealInventoryResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<ZealInventoryResponse>(`/api/zeal/inventory${qs}`)
}

// Given a set of item ids (typically every item across a player's
// characters' Zeal inventory exports), returns a map of item id -> spell id
// for the ones that are a scroll/tome — spells the player already owns but
// hasn't scribed yet. Keyed by item id so the caller can trace a match back
// to which inventory entry (and therefore which character/slot) it came from.
export function getScrollSpellIdsForItems(itemIds: number[]): Promise<Record<number, number>> {
  if (itemIds.length === 0) return Promise.resolve({})
  return post<{ item_spell_ids: Record<number, number> }>('/api/spells/owned-scrolls', {
    item_ids: itemIds,
  }).then((res) => res.item_spell_ids ?? {})
}

export function getZealSpellbook(character?: string): Promise<ZealSpellbookResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<ZealSpellbookResponse>(`/api/zeal/spells${qs}`)
}

export function getMacroCommands(character: string): Promise<MacroCommands> {
  return get<MacroCommands>(`/api/zeal/macro-commands?character=${encodeURIComponent(character)}`)
}

export function getAllInventories(): Promise<AllInventoriesResponse> {
  // Older servers sent `entries: null` for a character whose export held no
  // non-shared-bank rows, which crashed every consumer that maps over it.
  return get<AllInventoriesResponse>('/api/zeal/all-inventories').then(
    (res) => ({
      ...res,
      characters: (res.characters ?? [])
        .filter((c) => c)
        .map((c) => ({ ...c, entries: c.entries ?? [] })),
      shared_bank: res.shared_bank ?? [],
    }),
  )
}

export function getZealSpellsets(character?: string): Promise<ZealSpellsetsResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<ZealSpellsetsResponse>(`/api/zeal/spellsets${qs}`)
}

export function getAllSpellsets(): Promise<AllSpellsetsResponse> {
  return get<AllSpellsetsResponse>('/api/zeal/spellsets/all')
}

export function updateSpellsets(
  character: string,
  spellsets: { name: string; spell_ids: number[] }[],
): Promise<ZealSpellsetsResponse> {
  return put<ZealSpellsetsResponse>('/api/zeal/spellsets', { character, spellsets })
}

export function parseSpellsetsFile(path: string): Promise<ZealSpellsetsResponse> {
  return post<ZealSpellsetsResponse>('/api/zeal/spellsets/parse-file', { path })
}

export function getZealBandolier(character?: string): Promise<ZealBandolierResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<ZealBandolierResponse>(`/api/zeal/bandolier${qs}`)
}

export function getAllBandoliers(): Promise<AllBandoliersResponse> {
  return get<AllBandoliersResponse>('/api/zeal/bandolier/all')
}

export function updateBandolier(
  character: string,
  sets: { name: string; item_ids: number[] }[],
): Promise<ZealBandolierResponse> {
  return put<ZealBandolierResponse>('/api/zeal/bandolier', { character, sets })
}

export function getBandolierSlotItems(
  character: string,
  slot: number,
  q = '',
  equip?: { class?: number; race?: number; level?: number },
): Promise<BandolierSlotItemsResponse> {
  const params = new URLSearchParams({ character, slot: String(slot) })
  if (q) params.set('q', q)
  // Equip guardrail hints — backend filters the picker to gear this character
  // can actually wear. Each is optional; omit unknown/unset values.
  if (equip?.class !== undefined && equip.class >= 0) params.set('class', String(equip.class))
  if (equip?.race !== undefined && equip.race > 0) params.set('race', String(equip.race))
  if (equip?.level !== undefined && equip.level > 0) params.set('level', String(equip.level))
  return get<BandolierSlotItemsResponse>(`/api/zeal/bandolier/slot-items?${params}`)
}

export function getBandolierBag(character: string): Promise<BandolierBagStatus> {
  return get<BandolierBagStatus>(
    `/api/zeal/bandolier/bag?character=${encodeURIComponent(character)}`,
  )
}

export function updateBandolierBag(
  character: string,
  slot: number,
): Promise<BandolierBagStatus> {
  return put<BandolierBagStatus>('/api/zeal/bandolier/bag', { character, slot })
}

export function parseBandolierFile(path: string): Promise<ZealBandolierResponse> {
  return post<ZealBandolierResponse>('/api/zeal/bandolier/parse-file', { path })
}

export function getZealMacros(character?: string): Promise<ZealMacrosResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<ZealMacrosResponse>(`/api/zeal/macros${qs}`)
}

export function getAllMacros(includeHidden = false): Promise<AllMacrosResponse> {
  const qs = includeHidden ? '?include_hidden=1' : ''
  return get<AllMacrosResponse>(`/api/zeal/macros/all${qs}`)
}

export function updateMacros(
  character: string,
  buttons: MacroButton[],
  baseHash?: string,
): Promise<ZealMacrosResponse> {
  return put<ZealMacrosResponse>('/api/zeal/macros', {
    character,
    buttons,
    base_hash: baseHash ?? '',
  })
}

export function getPage10Keybinds(character: string): Promise<Page10Binds> {
  return get<Page10Binds>(
    `/api/zeal/keybinds/page10?character=${encodeURIComponent(character)}`,
  )
}

export function updatePage10Keybinds(
  character: string,
  social: KeyBind[],
  baseModifiedAt: string,
): Promise<Page10Binds> {
  return put<Page10Binds>('/api/zeal/keybinds/page10', {
    character,
    social,
    base_modified_at: baseModifiedAt,
  })
}

export function parseMacrosFile(path: string): Promise<ZealMacrosResponse> {
  return post<ZealMacrosResponse>('/api/zeal/macros/parse-file', { path })
}

export function getTextColors(): Promise<TextColorsResponse> {
  return get<TextColorsResponse>('/api/zeal/text-colors')
}

// ── Spell Checklist ────────────────────────────────────────────────────────────

export function getSpellsByClass(
  classIndex: number,
  limit = 500,
  offset = 0,
): Promise<SearchResult<Spell>> {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset) })
  return get<SearchResult<Spell>>(`/api/spells/class/${classIndex}?${params}`)
}

// ── Resist calculator ────────────────────────────────────────────────────────

export interface ResistCheckRequest {
  spell_id: number
  caster_level: number
  caster_class: number // 0-based (Warrior=0 … Beastlord=14)
  caster_cha: number
  target_level: number
  target_mr: number
  target_cr: number
  target_fr: number
  target_dr: number
  target_pr: number
  // Raw npc_types.special_abilities string; parsed for charm/mez/fear/etc.
  // immunity flags on the backend.
  target_special_abilities: string
}

export interface ResistCheckResponse {
  spell_id: number
  spell_name: string
  resist_type: number
  resist_type_label: string
  target_resist: number
  binary: boolean
  unresistable: boolean
  // True when the spell can't affect the target at all (immune/wrong target);
  // reason explains why.
  cannot_affect: boolean
  reason?: string
  land_chance: number
  avg_casts_to_land: number
  full_resist: number
  partial: number
  full_damage: number
  expected_effectiveness: number
  partial_min: number
  partial_max: number
  resist_chance: number
}

export function postResistCheck(req: ResistCheckRequest): Promise<ResistCheckResponse> {
  return post<ResistCheckResponse>('/api/resist-check', req)
}

// One resist-lowering effect slot. The magnitude is level-scaled
// (base/max/formula via the spell effect-value formula), so callers compute
// the value at the debuffer's level rather than trusting base.
export interface ResistMod {
  resist: 'mr' | 'cr' | 'fr' | 'dr' | 'pr'
  base: number
  max: number
  formula: number
}

// A detrimental spell that lowers resists.
export interface ResistDebuff {
  id: number
  name: string
  mods: ResistMod[]
  // bard_skill is the song's instrument skill (spells_new.skill: 54=wind,
  // 49=stringed, 12=brass, 70=percussion, 41=singing) when the debuff is a
  // bard song, else 0. Used to apply the bard instrument modifier.
  bard_skill: number
}

export function getResistDebuffs(): Promise<ResistDebuff[]> {
  return get<ResistDebuff[]>('/api/resist-debuffs')
}

// InstrumentMods is a bard's effective instrument modifier per song skill, each
// an effectmod value (10 = 1.0x, capped at 36). A song's magnitude is scaled by
// the matching mod / 10.
export interface InstrumentMods {
  wind: number
  stringed: number
  brass: number
  percussion: number
  singing: number
}

export interface InstrumentModsResponse {
  character: string
  class: number
  is_bard: boolean
  mods: InstrumentMods
}

export function getInstrumentMods(
  charId: number,
): Promise<InstrumentModsResponse> {
  return get<InstrumentModsResponse>(
    `/api/characters/${charId}/instrument-mods`,
  )
}

// ── Bazaar Trader Tracker (developer-tab feature) ────────────────────────────────

export function getTraderCharacters(): Promise<TraderCharacter[]> {
  return get<TraderCharacter[]>('/api/trader/characters')
}

export function getTraderListings(character: string): Promise<TraderListing[]> {
  return get<TraderListing[]>(`/api/trader/${encodeURIComponent(character)}/listings`)
}

export function getTraderSessions(character: string): Promise<TraderSession[]> {
  return get<TraderSession[]>(`/api/trader/${encodeURIComponent(character)}/sessions`)
}

// All tracked characters, most-active first. The backend omits `character`
// from the query for this shape — passing it switches the response to a
// single object (see getProgressRecapFor).
export function getProgressRecapAll(days: number): Promise<CharacterRecap[]> {
  return get<CharacterRecap[]>(`/api/progress/recap?days=${days}`)
}

export function getProgressRecapFor(days: number, character: string): Promise<CharacterRecap> {
  const params = new URLSearchParams({ days: String(days), character })
  return get<CharacterRecap>(`/api/progress/recap?${params.toString()}`)
}

export function getProgressEvents(character: string, days: number): Promise<ProgressEvent[]> {
  const params = new URLSearchParams({ character, days: String(days) })
  return get<ProgressEvent[]>(`/api/progress/events?${params.toString()}`)
}

export function getTraderSnapshots(character: string): Promise<TraderSnapshotInfo[]> {
  return get<TraderSnapshotInfo[]>(`/api/trader/${encodeURIComponent(character)}/snapshots`)
}

export function captureTraderSnapshot(character: string): Promise<TraderCaptureResponse> {
  return post<TraderCaptureResponse>(`/api/trader/${encodeURIComponent(character)}/capture`)
}

// Drops one captured snapshot (by its taken_at unix second) so a stale "before"
// snapshot can be removed and the next diff pairs against a fresh capture.
export function deleteTraderSnapshot(
  character: string,
  takenAt: number,
): Promise<{ deleted: number }> {
  return del<{ deleted: number }>(
    `/api/trader/${encodeURIComponent(character)}/snapshots/${takenAt}`,
  )
}

// ── Keys ───────────────────────────────────────────────────────────────────────

export function getKeys(): Promise<KeysResponse> {
  return get<KeysResponse>('/api/keys')
}

export function getKeysProgress(): Promise<KeysProgressResponse> {
  return get<KeysProgressResponse>('/api/keys/progress')
}

// ── Keyring (per-character /keys snapshots) ───────────────────────────────────

export function getKeyringMaster(): Promise<KeyringMasterResponse> {
  return get<KeyringMasterResponse>('/api/keyring/master')
}

export function getKeyringCharacters(): Promise<KeyringCharactersResponse> {
  return get<KeyringCharactersResponse>('/api/keyring/characters')
}

export function getKeyringForCharacter(name: string): Promise<KeyringCharacterResponse> {
  return get<KeyringCharacterResponse>(`/api/keyring/characters/${encodeURIComponent(name)}`)
}

// ── PoP Flags (per-character planar progression) ──────────────────────────────

export function getPopFlagDataset(): Promise<PoPFlagDatasetResponse> {
  return get<PoPFlagDatasetResponse>('/api/popflags/dataset')
}

export function getPopFlagSummary(): Promise<PoPSummaryResponse> {
  return get<PoPSummaryResponse>('/api/popflags/summary')
}

// exportPopFlags fetches the versioned JSON envelope for importing PoP
// progression into other tools. Omit names for every character.
export function exportPopFlags(names?: string[]): Promise<PoPExport> {
  const q = names && names.length > 0
    ? `?characters=${encodeURIComponent(names.join(','))}`
    : ''
  return get<PoPExport>(`/api/popflags/export${q}`)
}

export function getPopFlags(character: string): Promise<PoPResolved> {
  return get<PoPResolved>(`/api/popflags/${encodeURIComponent(character)}`)
}

export function setPopFlag(
  character: string,
  flagID: string,
  done: boolean,
): Promise<PoPResolved> {
  return post<PoPResolved>(
    `/api/popflags/${encodeURIComponent(character)}/${encodeURIComponent(flagID)}`,
    { done },
  )
}

export function previewPopSeer(
  character: string,
  text: string,
): Promise<SeerPreviewResponse> {
  return post<SeerPreviewResponse>(
    `/api/popflags/${encodeURIComponent(character)}/seer/preview`,
    { text },
  )
}

// commitPopSeer applies a reading. override lists flag IDs whose manual setting
// should yield to the reading (resolving a manual-vs-Seer conflict).
export function commitPopSeer(
  character: string,
  text: string,
  override?: string[],
): Promise<PoPResolved> {
  return post<PoPResolved>(
    `/api/popflags/${encodeURIComponent(character)}/seer/commit`,
    override && override.length > 0 ? { text, override } : { text },
  )
}

// scanPopSeer asks the backend to read the character's EQ log for the most
// recent Seer reading. found=false when there's no log / no reading (the modal
// then falls back to manual paste).
export function scanPopSeer(character: string): Promise<SeerScanResponse> {
  return post<SeerScanResponse>(
    `/api/popflags/${encodeURIComponent(character)}/seer/scan`,
    {},
  )
}

// previewPopFlagsCmd/commitPopFlagsCmd/scanPopFlagsCmd mirror the Seer trio
// above, but for the '#popflags' command (EQMacEmu PR #382) instead of the
// Seer Mal Nae`Shi guided meditation. A single report only covers the section
// the player ran, so it MERGES onto the character's stored snapshot rather
// than replacing it — running '#popflags 1' through '#popflags 5' and syncing
// after each progressively fills in the full picture.
export function previewPopFlagsCmd(
  character: string,
  text: string,
): Promise<PopFlagsPreviewResponse> {
  return post<PopFlagsPreviewResponse>(
    `/api/popflags/${encodeURIComponent(character)}/popflags/preview`,
    { text },
  )
}

export function commitPopFlagsCmd(character: string, text: string): Promise<PoPResolved> {
  return post<PoPResolved>(
    `/api/popflags/${encodeURIComponent(character)}/popflags/commit`,
    { text },
  )
}

// scanPopFlagsCmd asks the backend to read the character's EQ log for the most
// recent '#popflags' report block. found=false when there's no log / no
// report (the UI then falls back to manual paste).
export function scanPopFlagsCmd(character: string): Promise<PopFlagsScanResponse> {
  return post<PopFlagsScanResponse>(
    `/api/popflags/${encodeURIComponent(character)}/popflags/scan`,
    {},
  )
}

// ── Lockouts (per-character /sll loot & legacy-item lockouts) ─────────────────

export function getLockoutCharacters(): Promise<LockoutCharactersResponse> {
  return get<LockoutCharactersResponse>('/api/lockouts/characters')
}

export function getLockoutForCharacter(name: string): Promise<LockoutCharacterResponse> {
  return get<LockoutCharacterResponse>(`/api/lockouts/characters/${encodeURIComponent(name)}`)
}

// getZoneLockouts returns every raid-target boss known to spawn in the zone,
// each paired with every character's known lockout status for it. Backs the
// Zones tab's Lockouts sub-tab.
export function getZoneLockouts(shortName: string): Promise<ZoneLockoutsResponse> {
  return get<ZoneLockoutsResponse>(`/api/lockouts/zone/${encodeURIComponent(shortName)}`)
}

// ── Backups ────────────────────────────────────────────────────────────────────

export function listBackups(): Promise<BackupsResponse> {
  return get<BackupsResponse>('/api/backups')
}

export function createBackup(name: string, notes: string, includeLogs = false): Promise<Backup> {
  return post<Backup>('/api/backups', { name, notes, include_logs: includeLogs })
}

export function listBackupFiles(id: string): Promise<{ files: BackupFile[] }> {
  return get<{ files: BackupFile[] }>(`/api/backups/${encodeURIComponent(id)}/files`)
}

/** Every tracked EQ settings file with its saved versions. */
export function getFileHistory(): Promise<{ files: TrackedFile[] }> {
  return get<{ files: TrackedFile[] }>('/api/backups/history')
}

/** Save any changed settings files now. */
export function captureFileHistory(): Promise<{ saved: number }> {
  return post<{ saved: number }>('/api/backups/history/capture')
}

export function getFileVersion(id: number): Promise<{ file_name: string; content: string }> {
  return get<{ file_name: string; content: string }>(`/api/backups/history/${id}`)
}

/** Write a saved version back to the EQ folder (the current file is saved first). */
export function restoreFileVersion(id: number): Promise<void> {
  return post<void>(`/api/backups/history/${id}/restore`)
}

export function deleteBackup(id: string): Promise<void> {
  return del(`/api/backups/${encodeURIComponent(id)}`)
}

/** Restore a snapshot: every file, or only `files` when given. */
export function restoreBackup(id: string, files?: string[]): Promise<void> {
  return post<void>(
    `/api/backups/${encodeURIComponent(id)}/restore`,
    files ? { files } : undefined,
  )
}

export function lockBackup(id: string): Promise<void> {
  return put<void>(`/api/backups/${encodeURIComponent(id)}/lock`, {})
}

export function unlockBackup(id: string): Promise<void> {
  return put<void>(`/api/backups/${encodeURIComponent(id)}/unlock`, {})
}

export function pruneBackups(maxBackups: number): Promise<{ deleted: number }> {
  return post<{ deleted: number }>('/api/backups/prune', { max_backups: maxBackups })
}

// ── Players (/who sightings DB) ────────────────────────────────────────────────

export interface PlayerSearchFilters {
  search?: string
  class?: string
  zone?: string
  guild?: string
  pvp?: boolean
  // Limit to players last seen within this many minutes (0/undefined = any).
  withinMinutes?: number
  limit?: number
  offset?: number
}

export function listPlayers(filters: PlayerSearchFilters = {}): Promise<import('../types/player').PlayerListResponse> {
  const params = new URLSearchParams()
  if (filters.search) params.set('search', filters.search)
  if (filters.class) params.set('class', filters.class)
  if (filters.zone) params.set('zone', filters.zone)
  if (filters.guild) params.set('guild', filters.guild)
  if (filters.pvp) params.set('pvp', '1')
  if (filters.withinMinutes) params.set('within_minutes', String(filters.withinMinutes))
  if (filters.limit) params.set('limit', String(filters.limit))
  if (filters.offset) params.set('offset', String(filters.offset))
  const qs = params.toString()
  return get<import('../types/player').PlayerListResponse>(`/api/players${qs ? '?' + qs : ''}`)
}

export function getPlayer(name: string): Promise<import('../types/player').PlayerSighting> {
  return get<import('../types/player').PlayerSighting>(`/api/players/${encodeURIComponent(name)}`)
}

export function getPlayerHistory(name: string): Promise<import('../types/player').PlayerHistoryResponse> {
  return get<import('../types/player').PlayerHistoryResponse>(`/api/players/${encodeURIComponent(name)}/history`)
}

export function updatePlayerNote(name: string, note: string, pvp: boolean): Promise<{ ok: boolean }> {
  return put<{ ok: boolean }>(`/api/players/${encodeURIComponent(name)}/note`, { note, pvp })
}

// updatePlayerManual saves the user's manual class/level/race override for an
// always-anonymous player. Empty strings / 0 clear the respective field.
export function updatePlayerManual(
  name: string,
  manual: { class: string; level: number; race: string; guild: string },
): Promise<{ ok: boolean }> {
  return put<{ ok: boolean }>(`/api/players/${encodeURIComponent(name)}/manual`, manual)
}

export function deletePlayer(name: string): Promise<{ ok: boolean }> {
  return del<{ ok: boolean }>(`/api/players/${encodeURIComponent(name)}`)
}

export function clearPlayers(): Promise<{ deleted: number }> {
  return post<{ deleted: number }>(`/api/players/clear`)
}

// ── Chat History (multi-channel player chat) ───────────────────────────────────

export interface ChatFilters {
  character?: string
  channel?: string
  search?: string
  from?: number // unix seconds
  to?: number
  sort?: 'asc' | 'desc'
  limit?: number
  offset?: number
}

function chatParams(f: ChatFilters): string {
  const p = new URLSearchParams()
  if (f.character) p.set('character', f.character)
  if (f.channel) p.set('channel', f.channel)
  if (f.search) p.set('search', f.search)
  if (f.from) p.set('from', String(f.from))
  if (f.to) p.set('to', String(f.to))
  if (f.sort) p.set('sort', f.sort)
  if (f.limit) p.set('limit', String(f.limit))
  if (f.offset) p.set('offset', String(f.offset))
  const qs = p.toString()
  return qs ? '?' + qs : ''
}

export function getChatChannels(character?: string): Promise<import('../types/chat').ChatChannelsResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<import('../types/chat').ChatChannelsResponse>(`/api/chat/channels${qs}`)
}

export function listChatConversations(f: ChatFilters = {}): Promise<import('../types/chat').ChatConversationListResponse> {
  return get<import('../types/chat').ChatConversationListResponse>(`/api/chat/conversations${chatParams(f)}`)
}

export function getChatThread(
  peer: string,
  opts: { character?: string; sort?: 'asc' | 'desc' } = {},
): Promise<import('../types/chat').ChatMessageListResponse> {
  return get<import('../types/chat').ChatMessageListResponse>(
    `/api/chat/thread/${encodeURIComponent(peer)}${chatParams(opts)}`,
  )
}

export function getChatFeed(f: ChatFilters = {}): Promise<import('../types/chat').ChatMessageListResponse> {
  return get<import('../types/chat').ChatMessageListResponse>(`/api/chat/feed${chatParams(f)}`)
}

export function deleteChatPeer(peer: string, character?: string): Promise<{ ok: boolean }> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return del<{ ok: boolean }>(`/api/chat/peer/${encodeURIComponent(peer)}${qs}`)
}

export function clearChat(character?: string, channel?: string): Promise<{ deleted: number }> {
  const p = new URLSearchParams()
  if (character) p.set('character', character)
  if (channel) p.set('channel', channel)
  const qs = p.toString()
  return post<{ deleted: number }>(`/api/chat/clear${qs ? '?' + qs : ''}`)
}

// ── Loot Tracker ───────────────────────────────────────────────────────────────

export interface LootFilters {
  character?: string
  search?: string
  player?: string
  zone?: string
  sort?: 'asc' | 'desc'
  limit?: number
  offset?: number
}

export function getLootMeta(character?: string): Promise<import('../types/loot').LootMetaResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<import('../types/loot').LootMetaResponse>(`/api/loot/meta${qs}`)
}

export function listLoot(f: LootFilters = {}): Promise<import('../types/loot').LootListResponse> {
  const p = new URLSearchParams()
  if (f.character) p.set('character', f.character)
  if (f.search) p.set('search', f.search)
  if (f.player) p.set('player', f.player)
  if (f.zone) p.set('zone', f.zone)
  if (f.sort) p.set('sort', f.sort)
  if (f.limit) p.set('limit', String(f.limit))
  if (f.offset) p.set('offset', String(f.offset))
  const qs = p.toString()
  return get<import('../types/loot').LootListResponse>(`/api/loot${qs ? '?' + qs : ''}`)
}

export function clearLoot(character?: string): Promise<{ deleted: number }> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return post<{ deleted: number }>(`/api/loot/clear${qs}`)
}

// ── Kill Tracker (kill log + kill counters) ──────────────────────────────────

export interface KillFilters {
  character?: string
  search?: string
  zone?: string
  scope?: import('../types/kills').KillScope
  sort?: 'asc' | 'desc'
  limit?: number
}

export function getKillMeta(character?: string): Promise<import('../types/kills').KillMetaResponse> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<import('../types/kills').KillMetaResponse>(`/api/kills/meta${qs}`)
}

export function listKills(f: KillFilters = {}): Promise<import('../types/kills').KillListResponse> {
  const p = new URLSearchParams()
  if (f.character) p.set('character', f.character)
  if (f.search) p.set('search', f.search)
  if (f.zone) p.set('zone', f.zone)
  if (f.scope) p.set('scope', f.scope)
  if (f.sort) p.set('sort', f.sort)
  if (f.limit) p.set('limit', String(f.limit))
  const qs = p.toString()
  return get<import('../types/kills').KillListResponse>(`/api/kills${qs ? '?' + qs : ''}`)
}

export function clearKills(character?: string): Promise<{ deleted: number }> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return post<{ deleted: number }>(`/api/kills/clear${qs}`)
}

// Custom overlays: user-built widget windows driven by regex rules. Live
// updates arrive as customoverlays:state broadcasts.
type CustomOverlaysState = import('../types/customOverlay').CustomOverlaysState
type CustomOverlay = import('../types/customOverlay').CustomOverlay
type CustomOverlayDef = import('../types/customOverlay').CustomOverlayDef

export function getCustomOverlays(): Promise<CustomOverlaysState> {
  return get<CustomOverlaysState>('/api/custom-overlays')
}

export function createCustomOverlay(def: CustomOverlayDef): Promise<CustomOverlay> {
  return post<CustomOverlay>('/api/custom-overlays', def)
}

export function updateCustomOverlay(def: CustomOverlayDef): Promise<CustomOverlay> {
  return put<CustomOverlay>(`/api/custom-overlays/${encodeURIComponent(def.id)}`, def)
}

export function deleteCustomOverlay(id: string): Promise<void> {
  return del(`/api/custom-overlays/${encodeURIComponent(id)}`)
}

export function customOverlayAction(
  id: string,
  body: import('../types/customOverlay').CustomOverlayAction,
): Promise<CustomOverlaysState> {
  return post<CustomOverlaysState>(`/api/custom-overlays/${encodeURIComponent(id)}/action`, body)
}

export function testCustomOverlayLines(
  def: CustomOverlayDef,
  lines: string[],
  fromCurrent: boolean,
  character?: string,
): Promise<import('../types/customOverlay').CustomOverlayTestResult> {
  return post('/api/custom-overlays/test', { def, lines, from_current: fromCurrent, character })
}

// Share file for one overlay (no ID or character filter).
export function exportCustomOverlay(
  id: string,
): Promise<import('../types/customOverlay').CustomOverlayShare> {
  return get(`/api/custom-overlays/${encodeURIComponent(id)}/export`)
}

// Reads pasted/loaded share text. preview only validates and returns the
// definition; otherwise the overlay is created.
export function previewCustomOverlayImport(
  text: string,
): Promise<{ def: CustomOverlayDef }> {
  return post('/api/custom-overlays/import', { text, preview: true })
}

export function importCustomOverlay(
  text: string,
): Promise<import('../types/customOverlay').CustomOverlay> {
  return post('/api/custom-overlays/import', { text })
}

export function getCustomOverlayTemplates(): Promise<{
  templates: import('../types/customOverlay').CustomOverlayTemplate[]
}> {
  return get('/api/custom-overlays/templates')
}

// ── Chat Windows ──────────────────────────────────────────────────────────
type ChatWindowDef = import('../types/chatWindow').ChatWindowDef

export function getChatWindows(): Promise<import('../types/chatWindow').ChatWindowsState> {
  return get('/api/chat-windows')
}

export function createChatWindow(def: ChatWindowDef): Promise<ChatWindowDef> {
  return post('/api/chat-windows', def)
}

export function updateChatWindow(def: ChatWindowDef & { id: string }): Promise<ChatWindowDef> {
  return put(`/api/chat-windows/${encodeURIComponent(def.id)}`, def)
}

export function deleteChatWindow(id: string): Promise<void> {
  return del(`/api/chat-windows/${encodeURIComponent(id)}`)
}

export function chatWindowAction(
  id: string,
  body: import('../types/chatWindow').ChatWindowAction,
): Promise<void> {
  return post(`/api/chat-windows/${encodeURIComponent(id)}/action`, body)
}

export function dismissChatPin(id: string, seq: number): Promise<void> {
  return post(`/api/chat-windows/${encodeURIComponent(id)}/pins/${seq}/dismiss`)
}

export function suggestChatRule(
  id: string,
  seq: number,
  mode: 'hide' | 'keep',
): Promise<import('../types/chatWindow').ChatSuggestion> {
  return post(`/api/chat-windows/${encodeURIComponent(id)}/suggest`, { seq, mode })
}

export function testChatWindowLines(
  def: ChatWindowDef,
  lines: string[],
  character?: string,
): Promise<import('../types/chatWindow').ChatTestResult> {
  return post('/api/chat-windows/test', { def, lines, character })
}

// Share file for the given windows, or all of them when ids is empty.
export function exportChatWindows(
  ids: string[] = [],
): Promise<import('../types/chatWindow').ChatWindowShare> {
  const q = ids.map((id) => `id=${encodeURIComponent(id)}`).join('&')
  return get(`/api/chat-windows/export${q ? `?${q}` : ''}`)
}

export function importChatWindows(
  text: string,
  preview = false,
): Promise<{ windows: ChatWindowDef[] }> {
  return post('/api/chat-windows/import', { text, preview })
}

type KillCountersState = import('../types/kills').KillCountersState
type KillCounterDef = import('../types/kills').KillCounterDef

export function getKillCounters(): Promise<KillCountersState> {
  return get<KillCountersState>('/api/kill-counters')
}

// Pet overlay: the active character's charmed/summoned pet (mode "none" when
// there is no pet). Live updates arrive as pet:state broadcasts.
type PetState = import('../types/pet').PetState

export function getPetState(): Promise<PetState> {
  return get<PetState>('/api/overlay/pet')
}

type MeasuredRegen = import('../types/regen').MeasuredRegen

export function getMeasuredRegen(character: string): Promise<MeasuredRegen> {
  return get<MeasuredRegen>(`/api/overlay/regen?character=${encodeURIComponent(character)}`)
}

export function getKillCounterPresets(): Promise<{ presets: import('../types/kills').KillCounterPreset[] }> {
  return get<{ presets: import('../types/kills').KillCounterPreset[] }>('/api/kill-counters/presets')
}

// Turns every row of a built-in event preset on (a partly-on preset).
export function enableKillCounterPresetRows(key: string): Promise<KillCountersState> {
  return post<KillCountersState>(`/api/kill-counters/presets/${encodeURIComponent(key)}/enable-rows`)
}

// Master and per-preset switches for built-in event counters.
export function setKillCounterAuto(
  off: boolean,
  disabledPresets: string[],
  alertMode?: import('../types/kills').KillCounterAlertMode,
): Promise<KillCountersState> {
  return put<KillCountersState>('/api/kill-counters/auto', {
    off, disabled_presets: disabledPresets, alert_mode: alertMode,
  })
}

export function createKillCounter(def: Omit<KillCounterDef, 'id'>): Promise<KillCountersState> {
  return post<KillCountersState>('/api/kill-counters', def)
}

export function updateKillCounter(def: KillCounterDef): Promise<KillCountersState> {
  return put<KillCountersState>(`/api/kill-counters/${encodeURIComponent(def.id)}`, def)
}

export function deleteKillCounter(id: string): Promise<KillCountersState> {
  return del<KillCountersState>(`/api/kill-counters/${encodeURIComponent(id)}`)
}

export function killCounterAction(
  id: string,
  body: import('../types/kills').KillCounterAction,
): Promise<KillCountersState> {
  return post<KillCountersState>(`/api/kill-counters/${encodeURIComponent(id)}/action`, body)
}

// ── Log Backfill (retroactively populate trackers from a character's log) ──────

export interface BackfillSection {
  key: string
  label: string
}

// Rotated-out .bak.zip / .bak.txt logs Archive & Trim left next to the live
// one, per character (only present for characters that have any).
export interface BackfillArchiveInfo {
  count: number
  bytes: number // total uncompressed size
  oldest: string // YYYY-MM-DD, or ''
  legacy_count: number // of count, how many are still uncompressed .bak.txt
}

export interface BackfillInfo {
  sections: BackfillSection[]
  characters: string[]
  archives: Record<string, BackfillArchiveInfo>
  active: string
}

// 'current' scans only the live log; 'all' also replays every archived log.
export type BackfillScope = 'current' | 'all'

export function getBackfillInfo(): Promise<BackfillInfo> {
  return get<BackfillInfo>('/api/backfill')
}

export function runBackfill(
  character: string,
  sections: string[],
  scope: BackfillScope = 'current',
): Promise<{ results: Record<string, number>; character: string }> {
  return post<{ results: Record<string, number>; character: string }>('/api/backfill', {
    character,
    sections,
    scope,
  })
}

// compressLegacyArchives retroactively zips old uncompressed .bak.txt
// archives (from before Archive & Trim moved to .bak.zip) into .bak.zip in
// place. Omit character to sweep every character with a log file.
export function compressLegacyArchives(
  character?: string,
): Promise<{ compressed: number; failed: { path: string; error: string }[] }> {
  return post<{ compressed: number; failed: { path: string; error: string }[] }>(
    '/api/backfill/compress-archives',
    character ? { character } : {},
  )
}

// ── App Backup (export/import full app state) ──────────────────────────────────

export interface AppBackupManifest {
  format_version: number
  app_version: string
  exported_at: string
  files: Array<{ name: string; size_bytes: number; sha256: string }>
  stats: {
    backup_count: number
    total_size_bytes: number
    config_included: boolean
    client_state_included: boolean
    sound_count: number
  }
}

// clientState is the Electron/renderer-collected {local_storage, electron}
// blob from services/clientState.ts — an opaque object as far as this
// wrapper and the Go backend are concerned. Omitted for a browser-preview
// export (no Electron bridge to collect it from).
export function exportAppBackup(
  destinationPath: string,
  clientState?: unknown,
): Promise<{ bundle_path: string; manifest: AppBackupManifest }> {
  return post<{ bundle_path: string; manifest: AppBackupManifest }>('/api/app/export', {
    destination_path: destinationPath,
    client_state: clientState,
  })
}

export function previewAppImport(bundlePath: string): Promise<{ manifest: AppBackupManifest }> {
  return post<{ manifest: AppBackupManifest }>('/api/app/import/preview', { bundle_path: bundlePath })
}

export function stageAppImport(bundlePath: string): Promise<{ manifest: AppBackupManifest; restart_required: boolean }> {
  return post<{ manifest: AppBackupManifest; restart_required: boolean }>('/api/app/import', { bundle_path: bundlePath })
}

export function getAppImportPending(): Promise<{ pending: boolean }> {
  return get<{ pending: boolean }>('/api/app/import/pending')
}

export function cancelAppImport(): Promise<{ ok: boolean }> {
  return del<{ ok: boolean }>('/api/app/import')
}

export type AppResetMode = 'data' | 'factory'

export function resetApp(mode: AppResetMode): Promise<{ mode: AppResetMode; restart_required: boolean }> {
  return post<{ mode: AppResetMode; restart_required: boolean }>('/api/app/reset', { mode })
}

export function getAppResetPending(): Promise<{ pending: boolean; mode: string }> {
  return get<{ pending: boolean; mode: string }>('/api/app/reset/pending')
}

export function cancelAppReset(): Promise<{ ok: boolean }> {
  return del<{ ok: boolean }>('/api/app/reset')
}

// ── Log Parser ─────────────────────────────────────────────────────────────────

export function getLogStatus(): Promise<LogTailerStatus> {
  return get<LogTailerStatus>('/api/log/status')
}

export function getLogFileInfo(): Promise<LogFileInfo> {
  return get<LogFileInfo>('/api/log/info')
}

export function cleanupLog(): Promise<{ backup_path: string }> {
  return post<{ backup_path: string }>('/api/log/cleanup', {})
}

// Zips the app's own diagnostic logs (server.log + electron.log, plus any
// rotated siblings) to destinationPath for easy sharing in a bug report.
export function exportDebugLogs(destinationPath: string): Promise<{ export_path: string }> {
  return post<{ export_path: string }>('/api/log/export-debug', { destination_path: destinationPath })
}

// Toggle whether the live feed also surfaces unrecognised lines (chat, system
// messages) as log:raw events so they can be searched there. The backend holds
// the flag, so it persists across renderer navigation until restart.
export function setLogRawFeed(enabled: boolean): Promise<{ raw_feed: boolean }> {
  return post<{ raw_feed: boolean }>('/api/log/raw-feed', { enabled })
}

// ── Log Browse (out-of-game viewer) ──────────────────────────────────────────

// One line from the log browser: the same shape as a live LogEvent plus the
// byte offset used as the pagination cursor. `type` is widened to string —
// browse surfaces every event type plus the 'log:raw' fallback, not just the
// live-feed subset.
export interface LogBrowseLine {
  type: string
  timestamp: string
  message: string
  data?: unknown
  offset: number
}

export interface LogBrowseResult {
  lines: LogBrowseLine[]
  // Cursor for the next (older) page, or null at the start of the file.
  next_offset: number | null
}

export function browseLog(
  req: {
    file: string
    q?: string
    type?: string
    beforeOffset?: number
    limit?: number
  },
  signal?: AbortSignal,
): Promise<LogBrowseResult> {
  const p = new URLSearchParams({ file: req.file })
  if (req.q) p.set('q', req.q)
  if (req.type) p.set('type', req.type)
  if (req.beforeOffset) p.set('before_offset', String(req.beforeOffset))
  if (req.limit) p.set('limit', String(req.limit))
  return get<LogBrowseResult>(`/api/log/browse?${p.toString()}`, signal)
}

// True when a promise rejected because its fetch was aborted (a superseded
// browse request), so callers can ignore it rather than surface an error.
export function isAbortError(err: unknown): boolean {
  return err instanceof DOMException && err.name === 'AbortError'
}

// ── Log Replay ─────────────────────────────────────────────────────────────────

export interface ReplayFile {
  name: string
  character: string
  size_bytes: number
  modified: string
}

export interface ReplayStatus {
  state: 'idle' | 'playing' | 'paused'
  file?: string
  from?: string
  to?: string
  position?: string
  speed?: number
  lines_emitted: number
}

export function listReplayFiles(): Promise<ReplayFile[]> {
  return get<ReplayFile[]>('/api/replay/files')
}

export function getReplayInfo(file: string): Promise<{ first: string; last: string }> {
  return get<{ first: string; last: string }>(`/api/replay/info?file=${encodeURIComponent(file)}`)
}

export function getReplayStatus(): Promise<ReplayStatus> {
  return get<ReplayStatus>('/api/replay/status')
}

export function startReplay(req: {
  file: string
  from?: string
  to?: string
  speed?: number
}): Promise<ReplayStatus> {
  return post<ReplayStatus>('/api/replay/start', req)
}

export function pauseReplay(): Promise<ReplayStatus> {
  return post<ReplayStatus>('/api/replay/pause')
}

export function resumeReplay(): Promise<ReplayStatus> {
  return post<ReplayStatus>('/api/replay/resume')
}

export function stopReplay(): Promise<ReplayStatus> {
  return post<ReplayStatus>('/api/replay/stop')
}

// ── Overlay ────────────────────────────────────────────────────────────────────

export function getOverlayNPCTarget(): Promise<TargetState> {
  return get<TargetState>('/api/overlay/npc/target')
}

/** A live-shaped target for any NPC id, for the Settings overlay preview. */
export function getOverlayNPCPreview(id: number): Promise<TargetState> {
  return get<TargetState>(`/api/overlay/npc/preview/${id}`)
}

export function getOverlayNPCDistance(): Promise<TargetDistance> {
  return get<TargetDistance>('/api/overlay/npc/distance')
}

export function getCombatState(): Promise<CombatState> {
  return get<CombatState>('/api/overlay/combat')
}

export function resetCombatState(): Promise<void> {
  return post<void>('/api/combat/reset')
}

// endActiveFight finalises the current in-flight parse(s): clears them from the
// live meter and saves them to combat history (same archive path as a
// kill/timeout). The manual "I'm done with this mob" action now that
// zoning/death no longer auto-close fights.
export function endActiveFight(): Promise<void> {
  return post<void>('/api/combat/end')
}

export function getThreatState(): Promise<ThreatState> {
  return get<ThreatState>('/api/overlay/threat')
}

export function resetThreat(): Promise<void> {
  return post<void>('/api/threat/reset')
}

export function removeThreatMob(name: string): Promise<void> {
  return del(`/api/overlay/threat/${encodeURIComponent(name)}`)
}

export function getRaidThreatState(): Promise<RaidThreatState> {
  return get<RaidThreatState>('/api/overlay/raidthreat')
}

export function dismissRaidThreatMob(name: string): Promise<void> {
  return del(`/api/overlay/raidthreat/${encodeURIComponent(name)}`)
}

export function resetRaidThreat(): Promise<void> {
  return del('/api/overlay/raidthreat')
}

// ── Combat history (persisted) ─────────────────────────────────────────────

export function listCombatHistory(filter: HistoryFilter = {}): Promise<HistoryListResponse> {
  const params = new URLSearchParams()
  if (filter.start) params.set('start', filter.start)
  if (filter.end) params.set('end', filter.end)
  if (filter.npc) params.set('npc', filter.npc)
  if (filter.character) params.set('character', filter.character)
  if (filter.zone) params.set('zone', filter.zone)
  if (filter.limit !== undefined) params.set('limit', String(filter.limit))
  if (filter.offset !== undefined) params.set('offset', String(filter.offset))
  const qs = params.toString()
  return get<HistoryListResponse>(`/api/combat/history${qs ? `?${qs}` : ''}`)
}

export function getCombatHistoryFight(id: number): Promise<StoredFight> {
  return get<StoredFight>(`/api/combat/history/${id}`)
}

export function getCombatHistoryFacets(): Promise<HistoryFacets> {
  return get<HistoryFacets>('/api/combat/history/facets')
}

export function deleteCombatHistoryFight(id: number): Promise<void> {
  return del(`/api/combat/history/${id}`)
}

export async function clearCombatHistory(): Promise<{ removed: number }> {
  // del() returns void; use a raw fetch here so we can read the body.
  const baseUrl = await getBackendBaseUrl()
  const r = await fetch(`${baseUrl}/api/combat/history`, { method: 'DELETE' })
  if (!r.ok) throw new Error(`clear history: ${r.status}`)
  return r.json() as Promise<{ removed: number }>
}

export function listDeaths(
  filter: { start?: string; character?: string; limit?: number } = {},
): Promise<{ deaths: StoredDeath[] }> {
  const params = new URLSearchParams()
  if (filter.start) params.set('start', filter.start)
  if (filter.character) params.set('character', filter.character)
  if (filter.limit !== undefined) params.set('limit', String(filter.limit))
  const qs = params.toString()
  return get<{ deaths: StoredDeath[] }>(`/api/combat/deaths${qs ? `?${qs}` : ''}`)
}

export function clearDeaths(): Promise<void> {
  return del('/api/combat/deaths')
}

type RaidNight = import('../types/raidReplay').RaidNight
type RaidNightData = import('../types/raidReplay').RaidNightData

export function listRaidNights(): Promise<RaidNight[]> {
  return get<RaidNight[]>('/api/raidreplay/nights')
}

export function getRaidNight(id: number): Promise<RaidNightData> {
  return get<RaidNightData>(`/api/raidreplay/nights/${id}`)
}

export function deleteRaidNight(id: number): Promise<void> {
  return del(`/api/raidreplay/nights/${id}`)
}

export function getTimerState(): Promise<TimerState> {
  return get<TimerState>('/api/overlay/timers')
}

export function clearTimers(category: 'buff' | 'detrimental' | 'custom' | 'ch_chain' | 'ch_chain_2' | 'all'): Promise<void> {
  return post<void>(`/api/overlay/timers/clear?category=${category}`)
}

/**
 * Remove the detrimental timers on one mob: those pinned to targetId plus
 * same-named ones pinned to no spawn (all same-named ones without an id).
 * For leash/evade resets, which clear a mob's debuffs without a log line.
 */
export function clearTargetTimers(name: string, targetId?: number): Promise<{ removed: number }> {
  return post<{ removed: number }>('/api/overlay/timers/clear-target', {
    name,
    target_id: targetId ?? 0,
  })
}

export function removeTimer(id: string): Promise<void> {
  return del(`/api/overlay/timers/${encodeURIComponent(id)}`)
}

/**
 * Start a manual countdown on the Custom Timers overlay (no trigger needed).
 * Optional `alerts` arms fading-soon sound/TTS cues on the timer (built from
 * the user's global Custom-timer alert preference); omit for a silent timer.
 * `groupId` targets a specific Custom Timers window (TimerGroup.id); omit
 * for the original/default window.
 */
export function startCustomTimer(
  name: string,
  durationSecs: number,
  alerts?: TimerAlertThreshold[],
  color?: string,
  groupId?: string,
): Promise<void> {
  return post<void>('/api/overlay/timers/custom', {
    name,
    duration_secs: durationSecs,
    ...(alerts && alerts.length > 0 ? { alerts } : {}),
    ...(color ? { color } : {}),
    ...(groupId ? { group_id: groupId } : {}),
  })
}

export function getRespawnState(): Promise<RespawnState> {
  return get<RespawnState>('/api/overlay/respawns')
}

export function clearRespawns(): Promise<void> {
  return del('/api/overlay/respawns')
}

export function removeRespawn(id: string): Promise<void> {
  return del(`/api/overlay/respawns/${encodeURIComponent(id)}`)
}

export function setRespawnInstanceMode(enabled: boolean): Promise<RespawnState> {
  return put<RespawnState>('/api/overlay/respawns/instance-mode', { enabled })
}

export function setRespawnPinned(id: string, pinned: boolean): Promise<RespawnState> {
  return put<RespawnState>(`/api/overlay/respawns/${encodeURIComponent(id)}/pin`, { pinned })
}

export function setRespawnPinLabel(id: string, label: string): Promise<RespawnState> {
  return put<RespawnState>(`/api/overlay/respawns/${encodeURIComponent(id)}/label`, { label })
}

export function clearRespawnPins(): Promise<void> {
  return del('/api/overlay/respawns/pins')
}

// ── Config ─────────────────────────────────────────────────────────────────────

export function getConfig(): Promise<Config> {
  return get<Config>('/api/config')
}

export function updateConfig(cfg: Config): Promise<Config> {
  return put<Config>('/api/config', cfg)
}

// Config saves made through saveConfigChanges run one at a time, so a second
// save's fresh read always sees the first one's write.
let configSaveQueue: Promise<unknown> = Promise.resolve()

/**
 * saveConfigChanges persists only the edits that turn base into next, applied
 * onto a fresh copy of the server config (see lib/configMerge). Use it instead
 * of updateConfig whenever next was built from a config fetched earlier — a
 * whole-object PUT would write that copy's stale fields back, reverting
 * changes made since by another window or by the backend.
 */
export function saveConfigChanges(next: Config, base: Config): Promise<Config> {
  const run = configSaveQueue.then(async () => {
    const fresh = await getConfig()
    return updateConfig(mergeConfigEdits(fresh, base, next))
  })
  configSaveQueue = run.catch(() => undefined)
  return run
}

// ── Changelog ──────────────────────────────────────────────────────────────────

export interface ChangelogEntry {
  version: string // without the leading "v", e.g. "0.17.6"
  date: string // YYYY-MM-DD
  body: string // raw markdown between this version's header and the next
}

export function getChangelog(): Promise<{ entries: ChangelogEntry[] }> {
  return get<{ entries: ChangelogEntry[] }>('/api/changelog')
}

export interface DiscoveredCharacter {
  name: string
  mod_time: number
}

export interface EqDiagnostics {
  eq_path: string
  has_logs: boolean
  character_count: number
  log_found: boolean
  log_enabled: boolean
  zeal_installed: boolean
  zeal_version?: string
  zeal_version_ok: boolean
  export_on_camp_found: boolean
  export_on_camp: boolean
}

export interface ValidateEQPathResponse {
  valid: boolean
  error?: string
  // Set on a valid folder with no log files yet (new player / logging off).
  note?: string
  has_logs: boolean
  characters: DiscoveredCharacter[]
  diagnostics?: EqDiagnostics
}

export function validateEQPath(path: string): Promise<ValidateEQPathResponse> {
  return post<ValidateEQPathResponse>('/api/config/validate-eq-path', { path })
}

export interface LogProbe {
  character: string
  path: string
  exists: boolean
  size_bytes: number
  last_write_at: string
  // eqclient.ini Log=TRUE: logging turns on at every login.
  log_enabled: boolean
}

// Stateless check used by the onboarding wizard before config is saved.
export function probeLog(eqPath: string, character: string): Promise<LogProbe> {
  return post<LogProbe>('/api/setup/log-probe', { eq_path: eqPath, character })
}

export function getEqDiagnostics(): Promise<EqDiagnostics> {
  return get<EqDiagnostics>('/api/config/eq-diagnostics')
}

export function setLogging(enabled: boolean): Promise<EqDiagnostics> {
  return post<EqDiagnostics>('/api/config/set-logging', { enabled })
}

export function setExportOnCamp(enabled: boolean): Promise<EqDiagnostics> {
  return post<EqDiagnostics>('/api/config/set-export-on-camp', { enabled })
}

// ── Characters ─────────────────────────────────────────────────────────────────

export interface Character {
  id: number
  name: string
  class: number  // -1=not set, 0-14=EQ class index
  race: number   // -1=not set, EQ race id
  level: number
  base_str: number
  base_sta: number
  base_cha: number
  base_dex: number
  base_int: number
  base_agi: number
  base_wis: number
  // Last zone this character was seen in (long name) and the Unix time of
  // that sighting. Empty / 0 until the app has watched the character zone at
  // least once. When you camp and switch away, this stays at the camp zone.
  last_zone: string
  last_zone_at: number
  // True when the user has hidden this character from the tab strips and the
  // sidebar switcher (mule/alt accounts they don't play). The active character
  // is never filtered out even when hidden. Set hidden state via
  // setCharacterVisibility; only /api/characters?include_hidden=1 returns
  // hidden rows.
  hidden: boolean
}

export interface CharacterAA {
  aa_id: number
  rank: number
  name?: string
}

// AAInfo describes a single AA in the catalog returned from /characters/{id}/aas.
// aa_id is altadv_vars.eqmacid (the EQ client AA index used by the Zeal export).
// type: 1=General, 2=Archetype, 3=Class, 4=PoP Advance, 5=PoP Ability.
export interface AAInfo {
  aa_id: number
  name: string
  cost: number
  cost_inc: number
  max_level: number
  type: number
  description?: string
}

export interface CharacterAAsResponse {
  trained: CharacterAA[]
  available: AAInfo[]
  // Unspent (bankable) AA-point pool, observed live from the Zeal pipe (label
  // 71), with the "You now have N ability points." log line as a fallback.
  // -1 = never observed. unspent_aa_at is the Unix seconds it was last seen;
  // the value silently goes stale when points are spent, so it's shown with an
  // "as of <time>" qualifier.
  unspent_aa: number
  unspent_aa_at: number
}

export interface QuarmyStats {
  base_str: number
  base_sta: number
  base_cha: number
  base_dex: number
  base_int: number
  base_agi: number
  base_wis: number
}

export interface QuarmyInventoryEntry {
  location: string
  name: string
  id: number
  count: number
  slots: number
  icon?: number // joined in by API from items.icon
}

export interface QuarmyData {
  character: string
  exported_at: string
  stats: QuarmyStats
  inventory: QuarmyInventoryEntry[]
  aas: CharacterAA[]
}

/**
 * A character's effective spell and ranged-attack reach from their latest
 * Quarmy export, for the NPC overlay's distance readout. Mirrors
 * buffmod.Ranges.
 */
export interface CharacterRanges {
  character: string
  // has_export is false when there's no Quarmy export yet (values are the
  // defaults then).
  has_export: boolean
  cast_range: number
  cast_focus_percent: number
  cast_focus_item?: string
  cast_focus_name?: string
  // ranged_range is 0 with no ranged weapon in the Range slot.
  ranged_range: number
  ranged_item?: string
  ammo_item?: string
}

export function getCharacterRanges(id: number): Promise<CharacterRanges> {
  return get<CharacterRanges>(`/api/characters/${id}/ranges`)
}

export interface CharactersResponse {
  characters: Character[]
  active: string
  manual: boolean
  // detected is what auto-mode would resolve to right now (most-recently
  // modified eqlog). Populated regardless of manual mode.
  detected: string
}

export interface CharacterRequest {
  name: string
  class: number
  race: number
  level: number
}

export function listCharacters(
  opts: { includeHidden?: boolean } = {},
): Promise<CharactersResponse> {
  const qs = opts.includeHidden ? '?include_hidden=1' : ''
  return get<CharactersResponse>(`/api/characters${qs}`)
}

// Hide or unhide a character from the tab strips / sidebar switcher. Keyed by
// name so a character that only exists as an on-disk _pq.proj.ini (never
// imported) can still be hidden from the Macros ribbon.
export function setCharacterVisibility(
  name: string,
  hidden: boolean,
): Promise<{ name: string; hidden: boolean }> {
  return post<{ name: string; hidden: boolean }>('/api/characters/visibility', {
    name,
    hidden,
  })
}

export function createCharacter(req: CharacterRequest): Promise<Character> {
  return post<Character>('/api/characters', req)
}

export function deleteCharacter(id: number): Promise<void> {
  return del(`/api/characters/${id}`)
}

export function discoverCharacters(): Promise<{ names: string[] }> {
  return get<{ names: string[] }>('/api/characters/discover')
}

// MacroOnlyCharacter is a name with a <Name>_pq.proj.ini on disk (so it has a
// Macros-ribbon tab) but no character record — a mule you made macros for but
// never logged in. Surfaced on the Active Characters page so its ribbon tab
// can still be hidden/shown from the one place that controls hiding.
export interface MacroOnlyCharacter {
  name: string
  hidden: boolean
}

export function getMacroOnlyCharacters(): Promise<MacroOnlyCharacter[]> {
  return get<MacroOnlyCharacter[]>('/api/characters/macro-only')
}

export function getCharacterAAs(id: number): Promise<CharacterAAsResponse> {
  return get<CharacterAAsResponse>(`/api/characters/${id}/aas`)
}

// One "---- Melee <slot>: <weapon> ----" section from a /mystats snapshot.
export interface MyStatsMeleeBlock {
  slot: string
  weapon: string
  offense: number
  offense_skill: number
  offense_stat: number
  offense_spell_atk: number
  offense_item_atk: number
  offense_class: number
  to_hit: number
  display_atk?: number
  bonus_dmg: number
  base_dmg: number
  dmg_mult_max: number
  dmg_mult_avg: number
  dmg_min: number
  dmg_max: number
  dmg_avg: number
  dps_min: number
  dps_max: number
  dps_avg: number
  haste_pct?: number
  dps_haste_min?: number
  dps_haste_max?: number
  dps_haste_avg?: number
}

// A parsed Zeal `/mystats` block.
export interface MyStatsSnapshot {
  movement_speed_pct: number
  movement_modifier_pct: number
  ac_display: number
  ac_raw_mit: number
  ac_raw_avoid: number
  mitigation: number
  mitigation_cap: number
  mitigation_cap_kind: string // "softcap" | "hardcap"
  avoidance: number
  melee: MyStatsMeleeBlock[]
  // Zeal 1.5.2+ "Item mod2 stats" totals (before server caps); absent on
  // older captures and servers without mod2 stats.
  mod2?: MyStatsMod2
}

export interface MyStatsMod2 {
  shielding: number
  spell_shield: number
  stun_resist: number
  strikethrough: number
  avoidance: number
  accuracy: number
  combat_effects: number
  damage_shield: number
}

export interface StoredStatSnapshot {
  id: number
  character: string
  captured_at: number // unix seconds
  raw: string
  snapshot: MyStatsSnapshot
}

export interface StatSnapshotsResponse {
  character: string
  snapshots: StoredStatSnapshot[]
}

// Zeal `/mystats` captures for a character, newest first. Captured automatically
// from the log — there is no create endpoint.
export function getCharacterStatSnapshots(id: number): Promise<StatSnapshotsResponse> {
  return get<StatSnapshotsResponse>(`/api/characters/${id}/stat-snapshots`)
}

export function deleteCharacterStatSnapshot(id: number, snapID: number): Promise<void> {
  return del(`/api/characters/${id}/stat-snapshots/${snapID}`)
}

// ── Gear Upgrade Finder ───────────────────────────────────────────────────────

// UpgradeWeights mirrors backend internal/upgrade.Weights — a per-stat scoring
// weight on an HP-equivalent scale (e.g. ac: 5 means 1 AC = 5 HP).
export interface UpgradeWeights {
  hp: number
  mana: number
  ac: number
  str: number
  sta: number
  agi: number
  dex: number
  wis: number
  int: number
  cha: number
  mr: number
  fr: number
  cr: number
  dr: number
  pr: number
  atk: number
  haste: number
  mana_regen: number
  dps: number
  // PoP item stats (Project Quarm 2026-11-23); see lib/itemMod2.ts.
  accuracy: number
  avoidance: number
  strikethrough: number
  stun_resist: number
  combat_effects: number
  spell_shield: number
  shielding: number
  damage_shield: number
  // Rogue backstab: per point of backstab base damage.
  backstab: number
}

export interface UpgradeStatDelta {
  stat: string
  cand: number
  current: number
  effective: number
  weight: number
  weighted: number
  capped: boolean
}

export interface UpgradeCurrentItem {
  id: number
  name: string
  icon: number
  stats: Record<string, number>
  focus_effect: number
  focus_name: string
}

export interface UpgradeCandidate {
  id: number
  name: string
  icon: number
  slots: number
  nodrop: number
  req_level: number
  rec_level: number
  focus_effect: number
  focus_name: string
  click_effect: number
  click_name: string
  proc_effect: number
  proc_name: string
  score: number
  deltas: UpgradeStatDelta[]
  priority_focus: boolean
  replaces_secondary: boolean
  secondary_item_name?: string
  // PoP armor mold the item is combined from (the item itself never drops).
  from_mold?: MoldRef
}

export interface UpgradesResponse {
  slot: string
  slot_label: string
  class: number
  level: number
  weights: UpgradeWeights
  current_items: UpgradeCurrentItem[]
  baseline_item_id: number
  candidates: UpgradeCandidate[]
  // Every candidate carrying a wanted priority focus, by stat score, with no
  // limit or score gate (stat losses included). Independent of candidates.
  priority: UpgradeCandidate[]
  considered: number
  has_current_gear: boolean
  caps: UpgradeCaps
}

// UpgradeCapEntry is one cap the scorer applies: the cap, the character's raw
// (uncapped) total, and how much of the cap comes from AAs.
export interface UpgradeCapEntry {
  stat: string
  cap: number
  current: number
  aa?: number
}

export interface UpgradeCaps {
  attrs: UpgradeCapEntry[]
  ft: UpgradeCapEntry
  atk: UpgradeCapEntry
  haste: UpgradeCapEntry
}

export interface UpgradeWeightsResponse {
  weights: UpgradeWeights
  is_custom: boolean
  archetype: string
}

// UpgradeWeaponStyle narrows Primary-slot candidates to a hand preference:
// "dw" (dual wield — 1H only) or "2h" (two-handed only). '' means no filter.
export type UpgradeWeaponStyle = '' | 'dw' | '2h'

export function getCharacterUpgrades(
  id: number,
  opts: {
    slot: string
    showAll?: boolean
    showPoP?: boolean
    hideCrafted?: boolean
    hideNoDrop?: boolean
    focusOnly?: boolean
    weaponStyle?: UpgradeWeaponStyle
    limit?: number
    weights?: UpgradeWeights
  },
): Promise<UpgradesResponse> {
  const p = new URLSearchParams({ slot: opts.slot })
  if (opts.showAll) p.set('show_all', '1')
  if (opts.showPoP) p.set('show_pop', '1')
  // Crafted gear is hidden by default; only send the param to keep it shown.
  if (opts.hideCrafted === false) p.set('hide_crafted', '0')
  // NO DROP gear is shown by default; only send the param to hide it.
  if (opts.hideNoDrop) p.set('hide_nodrop', '1')
  if (opts.focusOnly) p.set('focus_only', '1')
  if (opts.weaponStyle) p.set('weapon_style', opts.weaponStyle)
  if (opts.limit) p.set('limit', String(opts.limit))
  if (opts.weights) p.set('weights', JSON.stringify(opts.weights))
  return get<UpgradesResponse>(`/api/characters/${id}/upgrades?${p.toString()}`)
}

export interface EquippedSlotEntry {
  slot: string
  slot_label: string
  item_ids: number[]
}

export interface EquippedInSlotsResponse {
  has_gear: boolean
  slots: EquippedSlotEntry[]
}

// getEquippedInSlots returns what a character currently has worn in each
// physical slot matching an item's slots bitmask — the baseline the item
// compare view diffs a candidate item against.
export function getEquippedInSlots(charID: number, slotsMask: number): Promise<EquippedInSlotsResponse> {
  return get<EquippedInSlotsResponse>(`/api/characters/${charID}/equipped-in-slots?slots=${slotsMask}`)
}

export function getCharacterUpgradeWeights(id: number): Promise<UpgradeWeightsResponse> {
  return get<UpgradeWeightsResponse>(`/api/characters/${id}/upgrade-weights`)
}

export function setCharacterUpgradeWeights(
  id: number,
  weights: UpgradeWeights,
): Promise<UpgradeWeights> {
  return put<UpgradeWeights>(`/api/characters/${id}/upgrade-weights`, weights)
}

export function resetCharacterUpgradeWeights(id: number): Promise<UpgradeWeights> {
  return del<UpgradeWeights>(`/api/characters/${id}/upgrade-weights`)
}

export interface UpgradeOverviewSlot {
  slot: string
  slot_label: string
  current_items: UpgradeCurrentItem[]
  best: UpgradeCandidate | null
  // The top wanted-focus item for the slot (can be a stat loss); never
  // replaces best.
  priority_best?: UpgradeCandidate
  considered: number
}

export interface UpgradesOverviewResponse {
  class: number
  level: number
  weights: UpgradeWeights
  slots: UpgradeOverviewSlot[]
  has_current_gear: boolean
  caps: UpgradeCaps
}

export function getCharacterUpgradesOverview(
  id: number,
  weights?: UpgradeWeights,
  showPoP?: boolean,
  hideCrafted?: boolean,
  hideNoDrop?: boolean,
  weaponStyle?: UpgradeWeaponStyle,
): Promise<UpgradesOverviewResponse> {
  const p = new URLSearchParams()
  if (weights) p.set('weights', JSON.stringify(weights))
  if (showPoP) p.set('show_pop', '1')
  if (hideCrafted === false) p.set('hide_crafted', '0')
  if (hideNoDrop) p.set('hide_nodrop', '1')
  if (weaponStyle) p.set('weapon_style', weaponStyle)
  const qs = p.toString()
  return get<UpgradesOverviewResponse>(`/api/characters/${id}/upgrades/overview${qs ? `?${qs}` : ''}`)
}

// ZoneItemSource is an NPC that drops an item in the searched zone. npc_id is
// 0 for a zone-wide loot pool (npc_name is then the pool's label).
export interface ZoneItemSource {
  npc_id: number
  npc_name: string
  chance: number
}

export interface ZoneUpgradeCandidate extends UpgradeCandidate {
  sources: ZoneItemSource[]
  // True when sources are the drops of the item's mold (from_mold).
  via_mold?: boolean
}

export interface ZoneUpgradeSlot {
  slot: string
  slot_label: string
  current_items: UpgradeCurrentItem[]
  candidates: ZoneUpgradeCandidate[]
  priority: ZoneUpgradeCandidate[]
  considered: number
}

export interface ZoneUpgradesResponse {
  zone: string
  zone_name: string
  class: number
  level: number
  weights: UpgradeWeights
  slots: ZoneUpgradeSlot[]
  zone_items: number
  has_current_gear: boolean
}

// getCharacterZoneUpgrades returns every upgrade per slot that drops in one
// zone, ranked by score, with the NPCs that drop each.
export function getCharacterZoneUpgrades(
  id: number,
  zone: string,
  opts: {
    weights?: UpgradeWeights
    showPoP?: boolean
    hideCrafted?: boolean
    hideNoDrop?: boolean
    weaponStyle?: UpgradeWeaponStyle
    limit?: number
  },
): Promise<ZoneUpgradesResponse> {
  const p = new URLSearchParams({ zone })
  if (opts.weights) p.set('weights', JSON.stringify(opts.weights))
  if (opts.showPoP) p.set('show_pop', '1')
  if (opts.hideCrafted === false) p.set('hide_crafted', '0')
  if (opts.hideNoDrop) p.set('hide_nodrop', '1')
  if (opts.weaponStyle) p.set('weapon_style', opts.weaponStyle)
  if (opts.limit) p.set('limit', String(opts.limit))
  return get<ZoneUpgradesResponse>(`/api/characters/${id}/upgrades/zone?${p.toString()}`)
}

export interface ItemUpgradeScore {
  score: number
  slot_label: string
}

// ItemPriorityFocus flags an item carrying one of the character's wanted
// foci. score is signed: the item can be a stat loss.
export interface ItemPriorityFocus {
  score: number
  slot_label: string
  focus_name: string
}

export interface ItemUpgradeScoresResponse {
  scores: Record<string, ItemUpgradeScore>
  priority: Record<string, ItemPriorityFocus>
}

// getCharacterItemUpgradeScores scores specific items with the Gear Upgrade
// Finder's saved weights. scores holds only upgrades (score > 0); priority
// holds wanted-focus items whatever their score. Both keyed by item id.
export function getCharacterItemUpgradeScores(
  id: number,
  itemIds: number[],
): Promise<ItemUpgradeScoresResponse> {
  return get<ItemUpgradeScoresResponse>(
    `/api/characters/${id}/upgrades/items?ids=${itemIds.join(',')}`,
  )
}

export interface FocusOption {
  spell_id: number
  name: string
  count: number
  // Focus type (e.g. "affliction_haste"); '' for a one-off focus.
  category: string
  category_label: string
  percent: number
  worn: boolean
}

// getCharacterFocusOptions lists the foci on gear the character can use. With
// showPoP it includes level-65 Planes gear, matching the finder's ceiling.
export function getCharacterFocusOptions(id: number, showPoP?: boolean): Promise<FocusOption[]> {
  const qs = showPoP ? '?show_pop=1' : ''
  return get<FocusOption[]>(`/api/characters/${id}/focus-options${qs}`)
}

export function getCharacterPriorityFocus(id: number): Promise<{ spell_ids: number[] }> {
  return get<{ spell_ids: number[] }>(`/api/characters/${id}/priority-focus`)
}

export function setCharacterPriorityFocus(
  id: number,
  spellIds: number[],
): Promise<{ spell_ids: number[] }> {
  return put<{ spell_ids: number[] }>(`/api/characters/${id}/priority-focus`, { spell_ids: spellIds })
}

// ── Spell modifiers (focus extensions from items + AAs) ───────────────────────

export interface SpellModifierLimits {
  max_level?: number
  min_level?: number
  spell_type: number // -1 unset, 0 detrimental, 1 beneficial, 2 any
  resist_type?: number // 1 magic, 2 fire, 3 cold, 4 poison, 5 disease; absent = any
  min_duration_sec?: number
  min_cast_time_ms?: number
  instant_only?: boolean
  exclude_effects?: number[]
  include_effects?: number[]
  include_spells?: number[]
  exclude_spells?: number[]
}

export interface SpellModifier {
  source: 'item' | 'aa'
  source_item_id?: number
  source_item_name?: string
  source_item_slot?: string
  source_aa_id?: number
  source_aa_name?: string
  source_aa_rank?: number
  focus_spell_id?: number
  focus_spell_name?: string
  // category is the named focus kind (e.g. "affliction_haste"); absent for
  // single-spell foci. Keys the upgrade browser.
  category?: string
  spa: number // focus SPA: 124 damage, 125 heal, 126 resist, 127 cast time,
  // 128 duration, 129 range, 130 hate, 131 reagent, 132 mana cost
  percent: number
  limits: SpellModifierLimits
}

export interface SpellModifierResolution {
  spell_id: number
  spell_name: string
  spell_type: number
  spell_level: number
  caster_level: number
  base_duration_sec: number
  extended_duration_sec: number
  duration_aa_percent: number
  duration_item_percent: number
  duration_percent: number
  cast_time_percent: number
  // May be null over the wire if the backend ever emits a nil slice — always
  // null-coalesce before reading .length / .map (see ResolutionDisplay).
  applied: SpellModifier[] | null
  // True when the Permanent Illusion AA replaced the duration outright
  // (self-cast illusion, ~16h40m); the percent fields are meaningless then.
  permanent_illusion?: boolean
}

export interface SpellModifiersResponse {
  character: string
  contributors: SpellModifier[]
  resolution?: SpellModifierResolution
  // Focus categories the character could use but has nothing worn for.
  missing_categories?: MissingFocusCategory[]
  // Focus categories the character wears now (for planning gear pivots).
  equipped_categories?: EquippedFocusCategory[]
}

export interface MissingFocusCategory {
  id: string
  label: string
  blurb: string
  item_count: number
}

// EquippedFocusCategory is a category the character already wears, with the
// strongest worn percent.
export interface EquippedFocusCategory extends MissingFocusCategory {
  spa: number
  percent: number
}

export interface FocusUpgradeItem {
  item_id: number
  name: string
  icon: number
  slots: number // equip-slot bitmask
  req_level: number
  no_drop: boolean
  focus_spell_id: number
  focus_name: string
  percent: number
  limits: SpellModifierLimits
  // covers_top: the focus still applies to the character's highest spells
  // (focus level caps are hard limits — a "Max Level 60" focus does nothing on
  // a level-61+ spell).
  covers_top: boolean
  equipped: boolean
  is_upgrade: boolean
}

export interface FocusUpgradesResponse {
  category: string
  label: string
  blurb: string
  spa: number
  // rolls: the percent is a random 1..N% per cast rather than a fixed value.
  rolls: boolean
  current: (SpellModifier & { covers_top: boolean })[]
  current_percent: number
  items: FocusUpgradeItem[]
}

export function getCharacterFocusUpgrades(
  id: number,
  category: string,
): Promise<FocusUpgradesResponse> {
  return get<FocusUpgradesResponse>(
    `/api/characters/${id}/focus-upgrades?category=${encodeURIComponent(category)}`,
  )
}

export function getCharacterSpellModifiers(
  id: number,
  spellID?: number,
): Promise<SpellModifiersResponse> {
  const qs = spellID ? `?spell_id=${spellID}` : ''
  return get<SpellModifiersResponse>(`/api/characters/${id}/spell-modifiers${qs}`)
}

// ── Test Resolution what-if loadouts ──────────────────────────────────────────
// Overrides on top of the character's real Quarmy export. gear is keyed by
// physical worn-slot key (ear1, head, finger2, …; 0 = slot left empty); aas by
// eqmacid (0 = untrained). Absent keys keep the actual item / rank.

export interface MockOverrides {
  gear: Record<string, number>
  aas: Record<string, number>
}

export interface MockItemBrief {
  id: number
  name: string
  icon: number
  slots: number
  focus_id?: number
  focus_name?: string
}

export interface MockBaseSlot {
  key: string
  label: string
  mask: number // equip-slot bitmask an item must overlap to fit
  bucket: string // wishlist slot bucket
  item: MockItemBrief | null // actually worn item
}

export interface MockBaseAA {
  id: number
  name: string
  max_rank: number
  rank: number // actually trained rank
}

export interface MockBaseResponse {
  has_quarmy: boolean
  slots: MockBaseSlot[]
  aas: MockBaseAA[]
}

export interface MockResolveResponse {
  actual: SpellModifierResolution
  mock: SpellModifierResolution
  mock_contributors: SpellModifier[]
}

export interface MockLoadout extends MockOverrides {
  id: number
  character_id: number
  name: string
  created_at: number
  updated_at: number
}

export function getMockBase(charID: number): Promise<MockBaseResponse> {
  return get<MockBaseResponse>(`/api/characters/${charID}/spell-modifiers/mock-base`)
}

export function resolveMockSpell(
  charID: number,
  spellID: number,
  overrides: MockOverrides,
): Promise<MockResolveResponse> {
  return post<MockResolveResponse>(
    `/api/characters/${charID}/spell-modifiers/mock-resolve`,
    { spell_id: spellID, ...overrides },
  )
}

export function listMockLoadouts(charID: number): Promise<{ loadouts: MockLoadout[] }> {
  return get<{ loadouts: MockLoadout[] }>(`/api/characters/${charID}/mock-loadouts`)
}

export function createMockLoadout(
  charID: number,
  name: string,
  overrides: MockOverrides,
): Promise<MockLoadout> {
  return post<MockLoadout>(`/api/characters/${charID}/mock-loadouts`, { name, ...overrides })
}

export function updateMockLoadout(
  charID: number,
  loadoutID: number,
  name: string,
  overrides: MockOverrides,
): Promise<MockLoadout> {
  return put<MockLoadout>(
    `/api/characters/${charID}/mock-loadouts/${loadoutID}`,
    { name, ...overrides },
  )
}

export function deleteMockLoadout(charID: number, loadoutID: number): Promise<void> {
  return del(`/api/characters/${charID}/mock-loadouts/${loadoutID}`)
}

export function getCharacterSkills(id: number): Promise<SkillsResponse> {
  return get<SkillsResponse>(`/api/characters/${id}/skills`)
}

export function getCharacterTradeskills(
  id: number,
): Promise<import('../types/skill').TradeskillsResponse> {
  return get<import('../types/skill').TradeskillsResponse>(
    `/api/characters/${id}/tradeskills`,
  )
}

// The character's failure-reduction Mastery AA (rank + percent) for a
// tradeskill, so the recipe success calculator can apply it automatically.
export function getCharacterTradeskillAA(
  id: number,
  tradeskill: number,
): Promise<TradeskillAA> {
  return get<TradeskillAA>(
    `/api/characters/${id}/tradeskill-aa?tradeskill=${tradeskill}`,
  )
}

export interface SkillUpEstimateParams {
  tradeskill: number
  skill: number    // current raw skill
  trivial: number
  mod?: number     // item skill-mod % (helps success -> faster skilling)
  aa?: number      // AA fail-reduction %
  skillupBonus?: number // skill-up RATE % (Maelin's Magical Concoction = 75)
  nofail?: boolean
}

// Estimated combines to raise the character's tradeskill toward a recipe's
// trivial (the other half of the calculator — how long the grind is).
export function getSkillUpEstimate(
  id: number,
  p: SkillUpEstimateParams,
): Promise<SkillUpEstimate> {
  const params = new URLSearchParams({
    tradeskill: String(p.tradeskill),
    skill: String(p.skill),
    trivial: String(p.trivial),
  })
  if (p.mod && p.mod > 0) params.set('mod', String(p.mod))
  if (p.aa && p.aa > 0) params.set('aa', String(p.aa))
  if (p.skillupBonus && p.skillupBonus > 0) params.set('skillup_bonus', String(p.skillupBonus))
  if (p.nofail) params.set('nofail', '1')
  return get<SkillUpEstimate>(`/api/characters/${id}/skillup-estimate?${params}`)
}

export interface TradeskillLevelingParams {
  tradeskill: number
  targetSkill?: number // omit/0 = level to the class cap
  startSkill?: number  // omit = read from the Zeal export
  mode: import('../types/tradeskill').TradeskillMode
  skillMod?: number    // worn item skill-mod %
  skillupBonus?: number // skill-up RATE % (Maelin's = 75)
}

// Build a leveling plan for a character + tradeskill: an ordered list of
// "grind recipe X from skill A to B" stages, sourced from either the curated
// Recommended path or the player's saved Custom path (see TradeskillMode).
// Costs come back in copper.
export function getTradeskillLevelingPlan(
  id: number,
  p: TradeskillLevelingParams,
): Promise<import('../types/tradeskill').TradeskillLevelingPlan> {
  const body: Record<string, unknown> = {
    tradeskill: p.tradeskill,
    target_skill: p.targetSkill ?? 0,
    mode: p.mode,
    skill_mod: p.skillMod ?? 0,
    skillup_bonus: p.skillupBonus ?? 0,
  }
  if (p.startSkill !== undefined) body.start_skill = p.startSkill
  return post<import('../types/tradeskill').TradeskillLevelingPlan>(
    `/api/characters/${id}/tradeskill-plan`,
    body,
  )
}

// Custom tradeskill leveling path: a global (not per-character) set of
// recipes the player added via "Add recipe", one saved list per discipline.
// Returned sorted by trivial (the order Custom-mode builds a plan in).
export function getCustomLevelingRecipes(tradeskill: number): Promise<RecipeSummary[]> {
  return get<RecipeSummary[]>(`/api/tradeskills/${tradeskill}/custom-recipes`)
}

export function addCustomLevelingRecipe(tradeskill: number, recipeId: number): Promise<void> {
  return post<void>(`/api/tradeskills/${tradeskill}/custom-recipes`, { recipe_id: recipeId })
}

export function removeCustomLevelingRecipe(tradeskill: number, recipeId: number): Promise<void> {
  return del(`/api/tradeskills/${tradeskill}/custom-recipes/${recipeId}`)
}

export function getZealQuarmy(character?: string): Promise<{ quarmy: QuarmyData | null }> {
  const qs = character ? `?character=${encodeURIComponent(character)}` : ''
  return get<{ quarmy: QuarmyData | null }>(`/api/zeal/quarmy${qs}`)
}

// SourceSplit attributes a stat total to its contributing sources. The parts
// sum to the matching StatBlock field. `base` is the innate level/race
// contribution (currently only natural HP regen); zero for every other stat.
export interface SourceSplit {
  base: number; item: number; aa: number; buff: number
}

// StatBreakdown carries the per-source split for the stats the Stats panel
// exposes a hover breakdown on (issue #128). FT has no AA/buff source on Quarm;
// haste/dmg_shield have no AA source. For the capped stats (haste, spell_haste)
// the parts are raw source contributions and can sum above the capped total.
export interface StatBreakdown {
  mana_regen: SourceSplit
  regen: SourceSplit
  ft: SourceSplit
  attack: SourceSplit
  haste: SourceSplit
  spell_haste: SourceSplit
  dmg_shield: SourceSplit
}

export interface StatBlock {
  hp: number; mana: number; ac: number
  // avoidance + mitigation are the two halves behind the displayed AC (the
  // chance-to-be-hit half and the damage-per-hit half); they combine into `ac`.
  avoidance: number; mitigation: number
  // avoid_combat is avoidance with Combat Agility folded in — the value the melee
  // hit roll (and hit_chance_pct) uses; avoidance is the client-displayed value.
  avoid_combat: number
  // Tanking softcap view: effective_mit is the mitigation left after the class
  // softcap's diminishing returns; softcap is that cap (class base + shield AC);
  // over_cap_pct is the % of each point past the cap that still counts;
  // hit_chance_pct is a level-npc_level NPC's chance to land a melee hit.
  effective_mit: number; softcap: number; over_cap_pct: number
  hit_chance_pct: number; npc_level: number
  str: number; sta: number; agi: number; dex: number
  wis: number; int: number; cha: number
  // ..._raw is the uncapped base+item+AA+buff total behind str/sta/.../cha
  // above (before the stat-cap clamp) — how far over cap gear pushes a stat.
  str_raw: number; sta_raw: number; agi_raw: number; dex_raw: number
  wis_raw: number; int_raw: number; cha_raw: number
  pr: number; mr: number; dr: number; fr: number; cr: number
  attack: number; haste: number; spell_haste: number; regen: number
  mana_regen: number; ft: number; dmg_shield: number
  // ft_raw is the uncapped worn Flowing Thought total (ft is capped at 15).
  ft_raw?: number
  // mod2 is the worn gear's PoP item stat totals after the per-stat caps;
  // mod2_raw is the uncapped sum. Optional for older backends.
  mod2?: Mod2Stats
  mod2_raw?: Mod2Stats
  // atk_rating is the EQ inventory-window Attack rating (offense + to-hit),
  // distinct from `attack` (the raw worn/AA/buff +ATK bonus that feeds it).
  atk_rating: number
  breakdown: StatBreakdown
}

export interface EquippedStats {
  character: string
  level: number
  class: number
  base: StatBlock
  equipment: StatBlock
}

export function getCharacterEquippedStats(id: number): Promise<EquippedStats> {
  return get<EquippedStats>(`/api/characters/${id}/equipped-stats`)
}

// DerivedStats carries one fully-derived StatBlock per display layer. Vitals
// (HP/mana/AC/resists) are computed by the backend from each layer's total
// attributes using Project Quarm's real formulas — the frontend just renders
// the block matching the active mode. preset_buff_ids/live_buff_ids are sent so
// the backend can fold those buffs into the +Buffs / Live layers.
export interface DerivedStats {
  character: string
  level: number
  class: number
  base: StatBlock
  equipped: StatBlock
  buffed: StatBlock
  live: StatBlock
  // stat_cap is the level's attribute cap (255, +5/level past 60) — the same
  // across all four layers today.
  stat_cap: number
  // stat_caps is the per-attribute cap including AA cap raises (Planar Power,
  // Innate Enlightenment) — prefer it over stat_cap.
  stat_caps?: StatCaps
}

export interface StatCaps {
  str: number; sta: number; agi: number; dex: number
  wis: number; int: number; cha: number
}

export function getCharacterDerivedStats(
  id: number,
  presetBuffIDs: number[],
  liveBuffIDs: number[],
): Promise<DerivedStats> {
  return post<DerivedStats>(`/api/characters/${id}/derived-stats`, {
    preset_buff_ids: presetBuffIDs,
    live_buff_ids: liveBuffIDs,
  })
}

// ── Character Raid-Buff Preset ────────────────────────────────────────────────

// MAX_RAID_BUFF_SLOTS mirrors backend character.MaxRaidBuffSlots — EQ's 13
// simultaneous beneficial-buff cap.
export const MAX_RAID_BUFF_SLOTS = 13

// An empty list means the character hasn't customized their preset; the UI
// substitutes the default preset in that case.
export function getCharacterRaidBuffs(id: number): Promise<{ spell_ids: number[] }> {
  return get<{ spell_ids: number[] }>(`/api/characters/${id}/raid-buffs`)
}

export function setCharacterRaidBuffs(id: number, spellIDs: number[]): Promise<{ spell_ids: number[] }> {
  return put<{ spell_ids: number[] }>(`/api/characters/${id}/raid-buffs`, { spell_ids: spellIDs })
}

// ── Character Tasks ────────────────────────────────────────────────────────────

// How many levels of subtasks may nest under a task (mirrors
// character.MaxSubtaskDepth in the backend).
export const MAX_SUBTASK_DEPTH = 3

export interface Subtask {
  id: number
  task_id: number
  parent_id: number | null
  name: string
  completed: boolean
  position: number
  children: Subtask[]
}

export interface CharacterTask {
  id: number
  character_id: number
  name: string
  description: string
  position: number
  completed: boolean
  created_at: number
  subtasks: Subtask[]
}

export interface TaskRequest {
  name: string
  description: string
  completed: boolean
}

export interface SubtaskRequest {
  name: string
  completed: boolean
  // Nest under another subtask of the same task; omit for a direct child.
  parent_id?: number | null
}

// A task file as written by Export and read by Import. Leaves carry their own
// completed flag; a step with children is complete when all of them are.
export interface TaskFileStep {
  name: string
  completed?: boolean
  steps?: TaskFileStep[]
}

export interface TaskFile {
  format: 'pq-companion-task'
  version: 1
  task: {
    name: string
    description: string
    completed?: boolean
    steps: TaskFileStep[]
  }
}

export function listCharacterTasks(charID: number): Promise<{ tasks: CharacterTask[] }> {
  return get<{ tasks: CharacterTask[] }>(`/api/characters/${charID}/tasks`)
}

export function createCharacterTask(charID: number, req: TaskRequest): Promise<CharacterTask> {
  return post<CharacterTask>(`/api/characters/${charID}/tasks`, req)
}

export function updateCharacterTask(charID: number, taskID: number, req: TaskRequest): Promise<void> {
  return put<void>(`/api/characters/${charID}/tasks/${taskID}`, req)
}

export function deleteCharacterTask(charID: number, taskID: number): Promise<void> {
  return del(`/api/characters/${charID}/tasks/${taskID}`)
}

export function reorderCharacterTasks(charID: number, orderedIDs: number[]): Promise<void> {
  return put<void>(`/api/characters/${charID}/tasks/reorder`, { ordered_ids: orderedIDs })
}

export function createCharacterSubtask(charID: number, taskID: number, req: SubtaskRequest): Promise<Subtask> {
  return post<Subtask>(`/api/characters/${charID}/tasks/${taskID}/subtasks`, req)
}

export function updateCharacterSubtask(charID: number, taskID: number, subtaskID: number, req: SubtaskRequest): Promise<void> {
  return put<void>(`/api/characters/${charID}/tasks/${taskID}/subtasks/${subtaskID}`, req)
}

export function importCharacterTask(charID: number, file: TaskFile): Promise<CharacterTask> {
  return post<CharacterTask>(`/api/characters/${charID}/tasks/import`, file)
}

export function deleteCharacterSubtask(charID: number, taskID: number, subtaskID: number): Promise<void> {
  return del(`/api/characters/${charID}/tasks/${taskID}/subtasks/${subtaskID}`)
}

// ── Character Wishlist ─────────────────────────────────────────────────────────

import type {
  WishlistListResponse,
  WishlistEntry,
  WishlistSlotLayout,
} from '../types/wishlist'

export function listWishlist(charID: number): Promise<WishlistListResponse> {
  return get<WishlistListResponse>(`/api/characters/${charID}/wishlist`)
}

export function addWishlistEntries(
  charID: number,
  itemID: number,
  slots: string[],
): Promise<{ entries: WishlistEntry[] }> {
  return post<{ entries: WishlistEntry[] }>(`/api/characters/${charID}/wishlist`, {
    item_id: itemID,
    slots,
  })
}

// ── Spell checklist "pass" ─────────────────────────────────────────────────
// Spells a character has chosen to skip, so they stop counting as missing.

export function getSpellPasses(charID: number): Promise<{ spell_ids: number[] }> {
  return get(`/api/characters/${charID}/spell-pass`)
}

export function addSpellPass(charID: number, spellID: number): Promise<void> {
  return put(`/api/characters/${charID}/spell-pass/${spellID}`, {})
}

export function removeSpellPass(charID: number, spellID: number): Promise<void> {
  return del(`/api/characters/${charID}/spell-pass/${spellID}`)
}

export function deleteWishlistEntry(charID: number, entryID: number): Promise<void> {
  return del(`/api/characters/${charID}/wishlist/${entryID}`)
}

// updateWishlistKeepAfterLoot toggles whether looting this item should leave
// it on the wishlist (a recurring farm target) instead of auto-removing it.
export function updateWishlistKeepAfterLoot(
  charID: number,
  entryID: number,
  keepAfterLoot: boolean,
): Promise<void> {
  return patch<void>(`/api/characters/${charID}/wishlist/${entryID}`, {
    keep_after_loot: keepAfterLoot,
  })
}

// Sends the character's full ordered entry-id list. Backend rejects the call
// if it doesn't match the character's current set of entries exactly — the
// frontend rebuilds the full order from its local state for every reorder.
export function reorderWishlist(charID: number, orderedIDs: number[]): Promise<void> {
  return put<void>(`/api/characters/${charID}/wishlist/reorder`, {
    ordered_ids: orderedIDs,
  })
}

export function updateWishlistSlotLayout(
  charID: number,
  layout: WishlistSlotLayout[],
): Promise<void> {
  return put<void>(`/api/characters/${charID}/wishlist/slot-layout`, { layout })
}

// ── Faction Tracker ─────────────────────────────────────────────────────────

import type {
  Faction,
  FactionSearchResult,
  FactionWishlistEntry,
  FactionSessionState,
} from '../types/faction'

// searchFactions looks up factions by name. Passing characterID embeds that
// character's persisted tally (better/worse/bucket) on each matching result
// that has one, so the picker can show "already have data" before the user
// pins a faction — works for any character, not just the active one.
export function searchFactions(
  query: string,
  characterID?: number,
): Promise<{ factions: FactionSearchResult[] }> {
  const params = new URLSearchParams()
  if (query.trim()) params.set('q', query.trim())
  if (characterID) params.set('character_id', String(characterID))
  const qs = params.toString()
  return get<{ factions: FactionSearchResult[] }>(`/api/factions${qs ? `?${qs}` : ''}`)
}

export function listFactionWishlist(
  charID: number,
): Promise<{ entries: FactionWishlistEntry[] }> {
  return get<{ entries: FactionWishlistEntry[] }>(`/api/characters/${charID}/faction-wishlist`)
}

export function addFactionWishlistEntry(
  charID: number,
  factionID: number,
): Promise<FactionWishlistEntry> {
  return post<FactionWishlistEntry>(`/api/characters/${charID}/faction-wishlist`, {
    faction_id: factionID,
  })
}

export function deleteFactionWishlistEntry(charID: number, factionID: number): Promise<void> {
  return del(`/api/characters/${charID}/faction-wishlist/${factionID}`)
}

// getFactionSession returns the live tracker state for the active character
// with no argument, or a specific character's persisted history (read-only,
// won't update again until that character becomes active) when characterID
// is given.
export function getFactionSession(characterID?: number): Promise<FactionSessionState> {
  const qs = characterID ? `?character_id=${characterID}` : ''
  return get<FactionSessionState>(`/api/factions/session${qs}`)
}

export function resetFactionSession(): Promise<FactionSessionState> {
  return post<FactionSessionState>('/api/factions/session/reset')
}

// ── Triggers ───────────────────────────────────────────────────────────────────

export function listTriggers(): Promise<Trigger[]> {
  return get<Trigger[]>('/api/triggers')
}

export interface CreateTriggerRequest {
  name: string
  enabled: boolean
  pattern: string
  actions: Action[]
  timer_type?: TimerType
  timer_duration_secs?: number
  /** Capture group supplying a dynamic timer duration ("" = fixed). */
  timer_duration_capture?: string
  /** Capture group naming the timer (one countdown per captured value). */
  timer_key_capture?: string
  /** Capture group naming the timer's target (the "on <target>" suffix). */
  timer_target_capture?: string
  /**
   * When timer_type is 'custom', stacks each firing as its own timer row
   * instead of restarting/overwriting the existing same-name row. Backend
   * coerces this to false unless timer_type is 'custom'.
   */
  timer_stack?: boolean
  /**
   * When timer_type is 'custom' (and not stacked), restarts the timer each
   * time it expires until the worn-off pattern clears it — for scripted
   * events with a fixed wave cadence. timer_repeat_max caps the cycles
   * (0 = the engine's safety cap).
   */
  timer_repeat?: boolean
  timer_repeat_max?: number
  /** See Trigger.timer_if_idle. Omitted on update keeps the saved value. */
  timer_if_idle?: boolean
  timer_clear_on_context_change?: boolean
  worn_off_pattern?: string
  spell_id?: number
  /**
   * Anti-spam lockout: after firing, suppress this trigger from firing again
   * for this many seconds. 0/omitted = fire on every match (default).
   */
  refire_cooldown_secs?: number
  repeat_reset_secs?: number
  display_threshold_secs?: number
  /** Optional per-trigger timer-bar color ("" = automatic overlay color). */
  bar_color?: string
  /**
   * Keeps this trigger's timer(s) pinned to the top of their overlay,
   * ahead of the normal ascending-remaining-time sort. Backend replaces
   * the stored value on every full update — omitting it resets to false.
   */
  pinned?: boolean
  /**
   * Which Custom Timers window this trigger's timer appears in, when
   * timer_type is 'custom'. Empty = the original/default window. Backend
   * replaces the stored value on every full update, same as pinned.
   */
  custom_group_id?: string
  characters?: string[]
  timer_alerts?: TimerAlertThreshold[]
  exclude_patterns?: string[]
  /**
   * Additional patterns matched alongside `pattern` (any-match semantics).
   * NOTE: the backend replaces the stored list with this value on update —
   * full-update call sites must pass the trigger's current list through.
   */
  extra_patterns?: ExtraPattern[]
  /** Match source. Omitted = 'log' (backwards-compatible). */
  source?: TriggerSource
  /** Typed match definition for pipe-source triggers. */
  pipe_condition?: PipeCondition
  /**
   * Category, by name — root-level only, kept for older callers. Omit to
   * leave the existing category untouched on update; send '' for
   * Uncategorized. Backend treats absent as no-change.
   */
  pack_name?: string
  /**
   * Category, by id. Omit to leave the existing category untouched on
   * update; send '' for Uncategorized. Takes precedence over pack_name when
   * both are present — it's the only way to target a subcategory, since a
   * bare pack_name always resolves at the top level.
   */
  category_id?: string
}

/**
 * Warm a local-TTS provider's WAV cache for a saved trigger's static
 * (token-free) TTS text, so the first fire of that callout is instant instead
 * of paying the one-time cold-spawn model-load lag. Best-effort and
 * fire-and-forget: failures (provider disabled/misconfigured) are swallowed —
 * the lazy fire-time synthesis + Web Speech fallback still cover correctness.
 * Token-bearing text ("{spell}") is skipped since its resolved value isn't
 * known until fire time. Shared by Piper and Kokoro (each with its own
 * voice-matcher and synthesize call).
 */
function prewarmLocalTtsVoices(
  trigger: Trigger,
  isVoice: (voice: string | undefined) => boolean,
  synthesize: (text: string) => Promise<{ path: string }>,
): void {
  const phrases = new Set<string>()
  const consider = (voice: string | undefined, text: string | undefined): void => {
    if (isVoice(voice) && text && !text.includes('{')) phrases.add(text)
  }
  for (const a of trigger.actions ?? []) {
    if (a.type === 'text_to_speech') consider(a.voice, a.text)
  }
  for (const t of trigger.timer_alerts ?? []) {
    if (t.type === 'text_to_speech') consider(t.voice, t.tts_template)
  }
  for (const text of phrases) {
    synthesize(text).catch(() => {})
  }
}

function prewarmTriggerVoices(trigger: Trigger): void {
  prewarmLocalTtsVoices(trigger, isPiperVoice, piperSynthesize)
  prewarmLocalTtsVoices(trigger, isKokoroVoice, kokoroSynthesize)
}

export interface PatternConvertResult {
  ok: boolean
  result?: string
  error?: string
}

// Plain-text ↔ regex trigger patterns. The grammar lives in Go
// (internal/trigger/plainpattern.go); to: 'regex' converts plain text,
// to: 'plain' converts a regex back only when it round-trips exactly.
export function convertTriggerPattern(to: 'regex' | 'plain', text: string): Promise<PatternConvertResult> {
  return post<PatternConvertResult>('/api/triggers/pattern/convert', { to, text })
}

export function createTrigger(req: CreateTriggerRequest): Promise<Trigger> {
  return post<Trigger>('/api/triggers', req).then((t) => {
    prewarmTriggerVoices(t)
    return t
  })
}

export function updateTrigger(id: string, req: CreateTriggerRequest): Promise<Trigger> {
  return put<Trigger>(`/api/triggers/${encodeURIComponent(id)}`, req).then((t) => {
    prewarmTriggerVoices(t)
    return t
  })
}

export function deleteTrigger(id: string): Promise<void> {
  return del(`/api/triggers/${encodeURIComponent(id)}`)
}

export function clearAllTriggers(): Promise<void> {
  return del('/api/triggers')
}

export function getTriggerHistory(): Promise<TriggerFired[]> {
  return get<TriggerFired[]>('/api/triggers/history')
}

// ── Trigger Tester ───────────────────────────────────────────────────────────

/**
 * Runs pasted log lines through the trigger engine. With req.realtime unset
 * (the default), this resolves with the full TestReport. With
 * req.realtime=true, the backend instead starts a paced playback session and
 * resolves once it has started (202) — subscribe to WSEvent.TriggerTestLine /
 * TriggerTestStatus for the streamed results.
 */
export function runTriggerTest(req: TestRequest): Promise<TestReport> {
  return post<TestReport>('/api/triggers/test', req).then((r) =>
    r ? { ...r, lines: (r.lines ?? []).map(normalizeTestLine) } : r,
  )
}

/** Go encodes an empty slice as null; the tester UI reads .length on
 *  matches, and a null there blanked the whole window. */
export function normalizeTestLine(l: TestLineResult): TestLineResult {
  return { ...l, matches: l.matches ?? [] }
}

/** Aborts an active real-time Trigger Tester session. No-op when idle. */
export function stopTriggerTest(): Promise<void> {
  return post('/api/triggers/test/stop')
}

/** Current real-time Trigger Tester session state. */
export function getTriggerTestStatus(): Promise<TestStatus> {
  return get<TestStatus>('/api/triggers/test/status')
}

export function getBuiltinPacks(): Promise<TriggerPack[]> {
  return get<TriggerPack[]>('/api/triggers/packs')
}

export function installBuiltinPack(packName: string): Promise<{ status: string; pack_name: string }> {
  return post<{ status: string; pack_name: string }>(`/api/triggers/packs/${encodeURIComponent(packName)}`)
}

export function removeTriggerPack(packName: string): Promise<void> {
  return del(`/api/triggers/packs/${encodeURIComponent(packName)}`)
}

/** Pending-update summaries for every installed built-in pack. */
export function getPackUpdates(): Promise<PackUpdateSummary[]> {
  return get<PackUpdateSummary[]>('/api/triggers/packs/updates')
}

/** Full changelist between an installed pack and the current build. */
export function getPackDiff(packName: string): Promise<PackDiff> {
  return get<PackDiff>(`/api/triggers/packs/${encodeURIComponent(packName)}/diff`)
}

/**
 * Apply pending pack updates. keys selects triggers by pack_key; empty =
 * everything pending except locally-deleted triggers (opt-in only).
 */
export function applyPackUpdate(
  packName: string,
  mode: PackUpdateMode,
  keys: string[],
): Promise<PackUpdateResult> {
  return post<PackUpdateResult>(
    `/api/triggers/packs/${encodeURIComponent(packName)}/update`,
    { mode, keys },
  )
}

// ── Spell Emote Customizer ⇄ trigger pattern sync ───────────────────────────
// Flags triggers linked to an edited spell whose pattern may be stale.
// Suggest/apply/revert only — never an automatic bulk rewrite.

export function getTriggerEmoteSuggestions(
  spellId: number,
  changes: EmoteChange[],
): Promise<TriggerEmoteSuggestion[]> {
  return post<TriggerEmoteSuggestion[]>('/api/triggers/emote-sync/suggestions', {
    spell_id: spellId,
    changes,
  })
}

export function applyTriggerPatternUpdate(
  triggerId: string,
  location: PatternLocation,
  extraIndex: number,
  oldText: string,
  newText: string,
): Promise<{ audit_id: string }> {
  return post<{ audit_id: string }>('/api/triggers/emote-sync/apply', {
    trigger_id: triggerId,
    location,
    extra_index: extraIndex,
    old: oldText,
    new: newText,
  })
}

export function revertTriggerPatternUpdate(auditId: string): Promise<void> {
  return post<void>('/api/triggers/emote-sync/revert', { audit_id: auditId })
}

// ── Action templates + bulk edits ────────────────────────────────────────────

export function listActionTemplates(): Promise<ActionTemplate[]> {
  return get<ActionTemplate[]>('/api/triggers/action-templates')
}

export function createActionTemplate(
  name: string,
  actions: Action[],
  isDefault: boolean,
): Promise<ActionTemplate> {
  return post<ActionTemplate>('/api/triggers/action-templates', {
    name,
    actions,
    is_default: isDefault,
  })
}

export function updateActionTemplate(t: ActionTemplate): Promise<ActionTemplate> {
  return put<ActionTemplate>(
    `/api/triggers/action-templates/${encodeURIComponent(t.id)}`,
    { name: t.name, actions: t.actions, is_default: t.is_default },
  )
}

export function deleteActionTemplate(id: string): Promise<void> {
  return del(`/api/triggers/action-templates/${encodeURIComponent(id)}`)
}

/** Replace the actions of many triggers with a template's actions. */
export function bulkApplyActions(triggerIds: string[], actions: Action[]): Promise<BulkResult> {
  return post<BulkResult>('/api/triggers/bulk-actions', {
    trigger_ids: triggerIds,
    operation: 'apply_template',
    actions,
  })
}

/**
 * Convert text_to_speech actions (and optionally TTS timer alerts) on many
 * triggers to a sound file. volume is 0–1.
 */
export function bulkConvertTTSToSound(
  triggerIds: string[],
  soundPath: string,
  volume: number,
  includeTimerAlerts: boolean,
): Promise<BulkResult> {
  return post<BulkResult>('/api/triggers/bulk-actions', {
    trigger_ids: triggerIds,
    operation: 'tts_to_sound',
    sound_path: soundPath,
    volume,
    include_timer_alerts: includeTimerAlerts,
  })
}

/** Add a character to (or remove it from) many triggers' character lists. */
export function bulkEditCharacter(
  triggerIds: string[],
  character: string,
  add: boolean,
): Promise<BulkResult> {
  return post<BulkResult>('/api/triggers/bulk-actions', {
    trigger_ids: triggerIds,
    operation: add ? 'add_character' : 'remove_character',
    character,
  })
}

/**
 * Clear the pinned position on every trigger's overlay_text actions, so
 * they all fall back to the global default set on the Settings page.
 */
export function resetAllTriggerPositions(): Promise<BulkResult> {
  return post<BulkResult>('/api/triggers/reset-positions', {})
}

export function importTriggerPack(pack: TriggerPack): Promise<{ status: string; pack_name: string }> {
  return post<{ status: string; pack_name: string }>('/api/triggers/import', pack)
}

// ── Trigger categories ───────────────────────────────────────────────────────

export function listTriggerCategories(): Promise<TriggerCategory[]> {
  return get<TriggerCategory[]>('/api/triggers/categories')
}

export function createTriggerCategory(name: string, parentId = ''): Promise<TriggerCategory> {
  return post<TriggerCategory>('/api/triggers/categories', { name, parent_id: parentId })
}

export function renameTriggerCategory(id: string, newName: string): Promise<void> {
  return put<void>(`/api/triggers/categories/${encodeURIComponent(id)}`, { new_name: newName })
}

// deleteTriggerCategory removes a category. deleteTriggers=true deletes its
// (and any children's) triggers outright; false (default) moves just this
// category's triggers to Uncategorized. Either way, any children are
// promoted to top-level rather than deleted.
export function deleteTriggerCategory(id: string, deleteTriggers = false): Promise<void> {
  const mode = deleteTriggers ? 'delete' : 'orphan'
  return del(`/api/triggers/categories/${encodeURIComponent(id)}?triggers=${mode}`)
}

// reorderTriggerCategories persists new positions and/or parents for a set of
// categories in one call — a plain reorder (parent unchanged) and a reparent
// (drag a category onto another) are both just entries in items.
export function reorderTriggerCategories(items: CategoryPlacement[]): Promise<void> {
  return post<void>('/api/triggers/categories/order', { items })
}

// ── Timer groups ─────────────────────────────────────────────────────────────

export function listTimerGroups(): Promise<TimerGroup[]> {
  return get<TimerGroup[]>('/api/triggers/timer-groups')
}

export function createTimerGroup(name: string): Promise<TimerGroup> {
  return post<TimerGroup>('/api/triggers/timer-groups', { name })
}

export function renameTimerGroup(id: string, newName: string): Promise<void> {
  return put<void>(`/api/triggers/timer-groups/${encodeURIComponent(id)}`, { new_name: newName })
}

// deleteTimerGroup removes a timer group. Its triggers fall back to the
// default Custom Timers window (custom_group_id='') — never deleted.
export function deleteTimerGroup(id: string): Promise<void> {
  return del(`/api/triggers/timer-groups/${encodeURIComponent(id)}`)
}

// reorderTimerGroups persists the display order of Custom Timers windows.
export function reorderTimerGroups(order: string[]): Promise<void> {
  return post<void>('/api/triggers/timer-groups/order', { order })
}

// reorderTriggers persists the manual order of the given trigger IDs (their
// position in the array becomes their sort_order).
export function reorderTriggers(ids: string[]): Promise<void> {
  return post<void>('/api/triggers/order', { ids })
}

export function exportTriggerPack(): Promise<TriggerPack> {
  return get<TriggerPack>('/api/triggers/export')
}

// exportTriggerCategory exports one category — including any subcategory's
// triggers, if it has children — as a JSON trigger pack, suitable for sharing
// and re-importing via the standard Import wizard.
export function exportTriggerCategory(id: string): Promise<TriggerPack> {
  return get<TriggerPack>(`/api/triggers/categories/${encodeURIComponent(id)}/export`)
}

// splitTriggerCategory splits a top-level category's slash-containing name
// (left over from a GINA import, or from before nested categories existed)
// into a real parent/child pair: a top-level category named by the part
// before the first "/" (created if it doesn't already exist, reused
// otherwise) and this category, renamed to the part after the "/" and
// reparented under it.
export function splitTriggerCategory(id: string): Promise<TriggerCategory> {
  return post<TriggerCategory>(`/api/triggers/categories/${encodeURIComponent(id)}/split`)
}

export interface TriggerTestOverlayRequest {
  test_id: string
  text: string
  color: string
  duration_secs: number
  font_size?: number
  // Resolved glow/font so the positioning card doubles as a live style
  // preview. Re-posting the same test_id restyles the card in place.
  glow_color?: string
  font_family?: string
  align?: string
  position?: { x: number; y: number } | null
}

export function fireTriggerTestOverlay(req: TriggerTestOverlayRequest): Promise<void> {
  return post<void>('/api/triggers/test-overlay', req)
}

export function postTriggerTestPosition(testId: string, position: { x: number; y: number }): Promise<void> {
  return post<void>('/api/triggers/test-overlay/position', { test_id: testId, position })
}

// endTriggerTestSession ends a positioning session. `cancelled` is relayed to
// the trigger editor so it can revert to the pre-session position on cancel
// (Escape) versus keeping the dragged position on confirm (Done).
export function endTriggerTestSession(testId: string, cancelled = false): Promise<void> {
  return post<void>('/api/triggers/test-overlay/end', { test_id: testId, cancelled })
}

export interface ActiveTriggerTest {
  test_id: string
  text: string
  color: string
  duration_secs: number
  font_size?: number
  glow_color?: string
  font_family?: string
  align?: string
  position?: { x: number; y: number } | null
}

export function getActiveTriggerTest(): Promise<ActiveTriggerTest | null> {
  return get<ActiveTriggerTest | null>('/api/triggers/test-overlay/active')
}

export interface TimerAlertOverlayRequest {
  /** Scopes the trigger overlay window's dedup key to this active timer
   *  instance rather than the underlying trigger — two instances of the same
   *  mez trigger on two different mobs must not suppress each other. */
  timer_id: string
  text: string
  color: string
  duration_secs: number
  font_size?: number
  glow_color?: string
  font_family?: string
  align?: string
  position?: { x: number; y: number } | null
}

// fireTimerAlertOverlay pops an overlay_text "fading soon" threshold's alert
// in the trigger overlay window. useTimerAlerts detects the remaining-seconds
// crossing client-side (same as it already does for play_sound/text_to_speech
// thresholds); this just relays the resolved text into the same trigger:fired
// broadcast + rendering path a regular overlay_text Action uses.
export function fireTimerAlertOverlay(req: TimerAlertOverlayRequest): Promise<void> {
  return post<void>('/api/triggers/timer-alert-overlay', req)
}

// ── Backend server info / port testing ───────────────────────────────────────

export interface ServerInfo {
  actual_port: number
  preferred_addr: string
}

export function getServerInfo(): Promise<ServerInfo> {
  return get<ServerInfo>('/api/config/server-info')
}

export interface TestPortResult {
  available: boolean
  error?: string
  in_use_by?: string
}

export function testPortAvailability(port: number): Promise<TestPortResult> {
  return get<TestPortResult>(`/api/config/test-port?port=${port}`)
}

// previewTriggerImport uploads a trigger file (PQ Companion JSON, GINA .gtp/
// .xml, EQNag backup .zip/.json, or EQLogParser .tgf), lets the backend detect
// its format and parse it, and returns the normalized preview for review.
// Nothing is persisted until commitTriggerImport. The raw file bytes are sent
// as-is (.gtp / .zip are binary archives, so the file is read as an
// ArrayBuffer rather than text).
export async function previewTriggerImport(file: File): Promise<ImportPreview> {
  const baseUrl = await getBackendBaseUrl()
  const url = `${baseUrl}/api/triggers/import/preview?filename=${encodeURIComponent(file.name)}`
  const buf = await file.arrayBuffer()
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/octet-stream' },
    body: buf,
  })
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error ?? res.statusText)
  }
  return res.json()
}

// commitTriggerImport installs the chosen subset of previewed triggers into a
// category (created if it doesn't exist; triggers are appended, not replaced).
export function commitTriggerImport(
  category: string,
  triggers: Trigger[],
): Promise<{ status: string; category: string; imported: number }> {
  return post('/api/triggers/import/commit', { category, triggers })
}

// ── Roll Tracker ───────────────────────────────────────────────────────────────

export function getRolls(): Promise<RollsState> {
  return get<RollsState>('/api/rolls')
}

export function stopRollSession(id: number): Promise<RollsState> {
  return post<RollsState>(`/api/rolls/sessions/${id}/stop`)
}

export async function removeRollSession(id: number): Promise<void> {
  await del(`/api/rolls/sessions/${id}`)
}

export function clearRolls(): Promise<void> {
  return del('/api/rolls')
}

export function setRollItemName(id: number, itemName: string): Promise<RollsState> {
  return put<RollsState>(`/api/rolls/sessions/${id}/item-name`, { item_name: itemName })
}

export function setRollWinnerRule(rule: WinnerRule): Promise<RollsState> {
  return put<RollsState>('/api/rolls/settings', { winner_rule: rule })
}

export function updateRollsSettings(patch: RollsSettingsPatch): Promise<RollsState> {
  return put<RollsState>('/api/rolls/settings', patch)
}

// ── Developer SQL sandbox ──────────────────────────────────────────────────────

export function getSandboxSchema(): Promise<SandboxSchemaResponse> {
  return get<SandboxSchemaResponse>('/api/sandbox/schema')
}

export function runSandboxQuery(sql: string): Promise<SandboxResult> {
  return post<SandboxResult>('/api/sandbox/query', { sql })
}

// Saved-query CRUD + pack import/export. Backed by user.db so entries
// survive app updates (unlike the read-only quarm.db the sandbox queries
// against).

export interface SavedQueryInput {
  name: string
  description?: string
  sql: string
}

export function listSavedQueries(): Promise<SavedQueryListResponse> {
  return get<SavedQueryListResponse>('/api/sandbox/saved')
}

export function createSavedQuery(input: SavedQueryInput): Promise<SavedQuery> {
  return post<SavedQuery>('/api/sandbox/saved', input)
}

export function updateSavedQuery(id: string, input: SavedQueryInput): Promise<SavedQuery> {
  return put<SavedQuery>(`/api/sandbox/saved/${encodeURIComponent(id)}`, input)
}

export function deleteSavedQuery(id: string): Promise<void> {
  return del<void>(`/api/sandbox/saved/${encodeURIComponent(id)}`)
}

export function exportSavedQueryPack(): Promise<SavedQueryPack> {
  return get<SavedQueryPack>('/api/sandbox/saved/export')
}

export function importSavedQueryPack(pack: SavedQueryPack): Promise<SavedQueryImportResponse> {
  return post<SavedQueryImportResponse>('/api/sandbox/saved/import', pack)
}

// ── Spell Emote Customizer (Settings > Developer) ───────────────────────────

export function getEmoteStatus(): Promise<EmoteStatus> {
  return get<EmoteStatus>('/api/emotes/status')
}

export function getEmoteOverrides(): Promise<SpellEmote[]> {
  return get<SpellEmote[]>('/api/emotes/overrides')
}

export function getEmoteDiff(): Promise<SpellEmoteDiff[]> {
  return get<SpellEmoteDiff[]>('/api/emotes/diff')
}

export function getSpellEmote(id: number): Promise<SpellEmote> {
  return get<SpellEmote>(`/api/emotes/spell/${id}`)
}

export function putSpellEmote(id: number, patch: EmoteColumnsPatch): Promise<SpellEmote> {
  return put<SpellEmote>(`/api/emotes/spell/${id}`, patch)
}

export function revertSpellEmote(id: number): Promise<SpellEmote> {
  return del<SpellEmote>(`/api/emotes/spell/${id}`)
}

export function restoreEmoteDefaults(): Promise<void> {
  return post<void>('/api/emotes/restore-defaults')
}

export function reapplyEmotes(): Promise<void> {
  return post<void>('/api/emotes/reapply')
}

export function ignoreEmoteExternalChange(): Promise<void> {
  return post<void>('/api/emotes/ignore-external-change')
}

// Spells whose emotes were already hand-edited into spells_en.txt before
// this feature was ever used, still awaiting an import decision.
export function getEmotePendingImport(): Promise<SpellEmoteDiff[]> {
  return get<SpellEmoteDiff[]>('/api/emotes/pending-import')
}

// Adopts pending-import entries as tracked overrides. spellIds selects which
// ones; omit/empty to import everything pending.
export function importExistingEmotes(spellIds?: number[]): Promise<{ imported: number }> {
  return post<{ imported: number }>('/api/emotes/import-existing', spellIds ? { spell_ids: spellIds } : undefined)
}

// ── Raid knowledge base + composition checker ──────────────────────────────
import type {
  RaidTaxonomy,
  RaidRosterSnapshot,
  RaidRosterHistoryEntry,
  RaidEncounter,
  RaidRole,
  CheckReport,
  CheckRequest,
  RaidPack,
  RaidImportPreview,
  RaidImportCommitRequest,
  RaidImportCommitResult,
  RaidRoleProvisionResult,
} from '../types/raid'

export function getRaidTaxonomy(): Promise<RaidTaxonomy> {
  return get<RaidTaxonomy>('/api/raids/taxonomy')
}

export function getRaidRoles(): Promise<{ roles: RaidRole[] }> {
  return get<{ roles: RaidRole[] }>('/api/raids/roles')
}

export function saveRaidRole(role: RaidRole): Promise<{ saved: boolean }> {
  return post<{ saved: boolean }>('/api/raids/roles', role)
}

export function deleteRaidRole(role: string, sub?: string): Promise<void> {
  const q = new URLSearchParams({ role })
  if (sub) q.set('sub', sub)
  return del<void>(`/api/raids/roles?${q.toString()}`)
}

export function getRaidRoster(): Promise<RaidRosterSnapshot> {
  return get<RaidRosterSnapshot>('/api/raids/roster')
}

export function getRaidRosterSnapshots(): Promise<{ snapshots: RaidRosterHistoryEntry[] }> {
  return get<{ snapshots: RaidRosterHistoryEntry[] }>('/api/raids/snapshots')
}

export function getRaidRosterSnapshot(id: number): Promise<RaidRosterHistoryEntry> {
  return get<RaidRosterHistoryEntry>(`/api/raids/snapshots/${id}`)
}

/** Saves the current live raid roster server-side (409 if not in a raid). */
export function createRaidRosterSnapshot(label: string): Promise<RaidRosterHistoryEntry> {
  return post<RaidRosterHistoryEntry>('/api/raids/snapshots', { label })
}

export function renameRaidRosterSnapshot(id: number, label: string): Promise<void> {
  return patch<void>(`/api/raids/snapshots/${id}`, { label })
}

export function deleteRaidRosterSnapshot(id: number): Promise<void> {
  return del<void>(`/api/raids/snapshots/${id}`)
}

export function getRaidEncounters(): Promise<{ encounters: RaidEncounter[] }> {
  return get<{ encounters: RaidEncounter[] }>('/api/raids/encounters')
}

export function getRaidEncounter(id: string): Promise<RaidEncounter> {
  return get<RaidEncounter>(`/api/raids/encounters/${encodeURIComponent(id)}`)
}

export function createRaidEncounter(enc: RaidEncounter): Promise<RaidEncounter> {
  return post<RaidEncounter>('/api/raids/encounters', enc)
}

export function updateRaidEncounter(id: string, enc: RaidEncounter): Promise<RaidEncounter> {
  return put<RaidEncounter>(`/api/raids/encounters/${encodeURIComponent(id)}`, enc)
}

export function deleteRaidEncounter(id: string): Promise<void> {
  return del<void>(`/api/raids/encounters/${encodeURIComponent(id)}`)
}

export function checkRaidComp(req: CheckRequest): Promise<CheckReport> {
  return post<CheckReport>('/api/raids/check', req)
}

export function exportRaidPack(): Promise<RaidPack> {
  return get<RaidPack>('/api/raids/export')
}

export function exportRaidEncounter(id: string): Promise<RaidPack> {
  return get<RaidPack>(`/api/raids/encounters/${encodeURIComponent(id)}/export`)
}

export function previewRaidImport(pack: RaidPack): Promise<RaidImportPreview> {
  return post<RaidImportPreview>('/api/raids/import/preview', pack)
}

export function commitRaidImport(req: RaidImportCommitRequest): Promise<RaidImportCommitResult> {
  return post<RaidImportCommitResult>('/api/raids/import/commit', req)
}

export function provisionRaidRoles(paths: string[]): Promise<RaidRoleProvisionResult> {
  return post<RaidRoleProvisionResult>('/api/raids/roles/provision', { paths })
}
