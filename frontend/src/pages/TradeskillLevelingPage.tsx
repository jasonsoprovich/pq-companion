import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  AlertTriangle, ChevronDown, ChevronRight, ExternalLink, Hammer, Info, ListChecks, Plus, Route, Sparkles, X,
} from 'lucide-react'
import {
  listCharacters,
  getRecipeTradeskills,
  getCharacterTradeskills,
  getTradeskillLevelingPlan,
  getCustomLevelingRecipes,
  addCustomLevelingRecipe,
  removeCustomLevelingRecipe,
  getRecipe,
  type Character,
} from '../services/api'
import type { RecipeTradeskillCount, RecipeDetail, RecipeSummary } from '../types/recipe'
import type { TradeskillView } from '../types/skill'
import type {
  TradeskillLevelingPlan,
  TradeskillMode,
  LevelingStage,
  SubCombineInfo,
} from '../types/tradeskill'
import { tradeskillLabel } from '../lib/enumsCache'
import { priceLabel } from '../lib/itemHelpers'
import { useActiveCharacter } from '../contexts/ActiveCharacterContext'
import { useWebSocket, type WsMessage } from '../hooks/useWebSocket'
import { WSEvent } from '../lib/wsEvents'
import { RecipeBody } from '../components/RecipeView'
import RecipeSearchModal from '../components/RecipeSearchModal'
import { usePersistentState } from '../hooks/usePersistentState'
import { useCachedState, useEntryState } from '../hooks/useCachedState'

const CHAR_KEY = 'tsLevelCharId'
const SKILL_KEY = 'tsLevelSkill'

// Maelin's Magical Concoction (spell 3999, SPA 504): +75% skill-up rate, the
// only source on Quarm. Shortens the estimated combines.
const MAELIN_SKILLUP_PCT = 75

// Fallback target when we don't know the class/level cap (no Zeal export yet).
const FALLBACK_TARGET = 250

// Common Combine disciplines (0 and the Quarm-only 75) have no trainable skill,
// so there is nothing to level — keep them out of the picker.
function isCommonCombine(ts: number): boolean {
  return ts === 0 || ts === 75
}

// Colour a combine success % by how safe it is. Mirrors the recipe success
// calculator's convention (green = good, amber = caution, red = bad).
function successColor(pct: number): string {
  if (pct >= 95) return '#22c55e'
  if (pct >= 80) return '#84cc16'
  if (pct >= 50) return '#eab308'
  return '#ef4444'
}

export default function TradeskillLevelingPage(): React.ReactElement {
  const { active } = useActiveCharacter()

  const [chars, setChars] = useState<Character[]>([])
  const [charId, setCharId] = useState<number | null>(null)
  const [disciplines, setDisciplines] = useState<RecipeTradeskillCount[]>([])
  const [tsId, setTsId] = useState<number | null>(null)

  const [charSkills, setCharSkills] = useState<TradeskillView[] | null>(null)
  // Skill window + Maelin survive leaving the page, so opening a recipe or an
  // ingredient and pressing Back returns to the same plan.
  const [start, setStart] = useCachedState<number | ''>('leveling.start', '')
  const [target, setTarget] = useCachedState<number | ''>('leveling.target', '')
  const [mode, setMode] = usePersistentState<TradeskillMode>(
    'pq-tab:tradeskill-leveling', 'recommended', ['recommended', 'custom'],
  )
  const [maelin, setMaelin] = useCachedState('leveling.maelin', false)

  // Custom path: the saved recipes for the selected discipline (global, shared
  // across characters), sorted by trivial server-side. Reloaded whenever the
  // discipline changes or a recipe is added/removed.
  const [customRecipes, setCustomRecipes] = useState<RecipeSummary[]>([])
  const [showAddRecipe, setShowAddRecipe] = useState(false)

  const [plan, setPlan] = useState<TradeskillLevelingPlan | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(false)

  // Characters — default to the active (or last-used) character.
  useEffect(() => {
    listCharacters()
      .then((r) => {
        setChars(r.characters)
        setCharId((prev) => {
          if (prev != null) return prev
          const stored = Number(localStorage.getItem(CHAR_KEY))
          if (stored && r.characters.some((c) => c.id === stored)) return stored
          const act = r.characters.find(
            (c) => c.name.toLowerCase() === active.toLowerCase(),
          )
          return act?.id ?? r.characters[0]?.id ?? null
        })
      })
      .catch(() => setChars([]))
  }, [active])

  // Disciplines that actually have recipes (minus common combines).
  useEffect(() => {
    getRecipeTradeskills()
      .then((list) => {
        const usable = list
          .filter((d) => !isCommonCombine(d.tradeskill))
          .sort((a, b) =>
            tradeskillLabel(a.tradeskill).localeCompare(tradeskillLabel(b.tradeskill)),
          )
        setDisciplines(usable)
        setTsId((prev) => {
          if (prev != null) return prev
          const stored = Number(localStorage.getItem(SKILL_KEY))
          if (usable.some((d) => d.tradeskill === stored)) return stored
          return usable[0]?.tradeskill ?? null
        })
      })
      .catch(() => setDisciplines([]))
  }, [])

  // The selected character's tradeskill values (for current skill + cap).
  const loadSkills = useCallback(() => {
    if (charId == null) return
    getCharacterTradeskills(charId)
      .then((r) => setCharSkills(r.tradeskills ?? []))
      .catch(() => setCharSkills([]))
  }, [charId])

  useEffect(() => {
    setCharSkills(null)
    loadSkills()
  }, [loadSkills])

  // Re-camp / re-export refreshes current skills.
  const onWs = useCallback((msg: WsMessage) => {
    if (msg.type === WSEvent.ZealQuarmy) loadSkills()
  }, [loadSkills])
  useWebSocket(onWs)

  const skillEntry = useMemo(
    () => charSkills?.find((s) => s.skill_id === tsId) ?? null,
    [charSkills, tsId],
  )
  const untrained = !!skillEntry?.untrained
  const exportSkill = skillEntry && !untrained ? skillEntry.value : 0
  const cap = skillEntry?.cap ?? 0

  // Prefill the skill window from the export whenever the character or
  // discipline changes (once the skills have loaded). Manual edits stick until
  // the next change.
  // The last prefill is cached alongside start/target: remounting the page
  // (Back from a recipe) reloads the same skills, and re-prefilling then would
  // wipe the user's manual edits.
  const [prefilledFor, setPrefilledFor] = useCachedState('leveling.prefilledFor', '')
  useEffect(() => {
    if (charSkills == null || tsId == null) return
    const k = `${charId}:${tsId}:${exportSkill}:${cap}`
    if (k === prefilledFor) return
    setPrefilledFor(k)
    setStart(exportSkill)
    setTarget(cap > 0 ? cap : FALLBACK_TARGET)
  }, [charSkills, charId, tsId, exportSkill, cap, prefilledFor, setPrefilledFor, setStart, setTarget])

  function selectChar(id: number) {
    setCharId(id)
    localStorage.setItem(CHAR_KEY, String(id))
  }
  function selectSkill(id: number) {
    setTsId(id)
    localStorage.setItem(SKILL_KEY, String(id))
  }

  // Load the Custom path whenever the discipline changes.
  const loadCustomRecipes = useCallback(() => {
    if (tsId == null) {
      setCustomRecipes([])
      return
    }
    getCustomLevelingRecipes(tsId)
      .then(setCustomRecipes)
      .catch(() => setCustomRecipes([]))
  }, [tsId])
  useEffect(loadCustomRecipes, [loadCustomRecipes])

  function addRecipe(rc: RecipeSummary) {
    if (tsId == null) return
    setShowAddRecipe(false)
    addCustomLevelingRecipe(tsId, rc.id)
      .then(loadCustomRecipes)
      .catch(() => {})
  }
  function removeRecipe(id: number) {
    if (tsId == null) return
    removeCustomLevelingRecipe(tsId, id)
      .then(loadCustomRecipes)
      .catch(() => {})
  }

  // Fetch the plan (debounced) whenever an input changes and is valid.
  const reqId = useRef(0)
  useEffect(() => {
    if (charId == null || tsId == null) {
      setPlan(null)
      return
    }
    const startNum = start === '' ? 0 : start
    const targetNum = target === '' ? 0 : target
    if (targetNum > 0 && targetNum <= startNum) {
      setPlan(null)
      setError(false)
      return
    }
    const mine = ++reqId.current
    setLoading(true)
    setError(false)
    const t = setTimeout(() => {
      getTradeskillLevelingPlan(charId, {
        tradeskill: tsId,
        startSkill: start === '' ? undefined : start,
        targetSkill: targetNum,
        mode,
        skillupBonus: maelin ? MAELIN_SKILLUP_PCT : 0,
      })
        .then((p) => {
          if (mine !== reqId.current) return
          setPlan(p)
          setLoading(false)
        })
        .catch(() => {
          if (mine !== reqId.current) return
          setError(true)
          setLoading(false)
        })
    }, 300)
    return () => clearTimeout(t)
    // customRecipes.length re-triggers a replan right after an add/remove.
  }, [charId, tsId, start, target, mode, maelin, customRecipes.length])

  const label = tsId != null ? tradeskillLabel(tsId) : ''
  const targetInvalid =
    start !== '' && target !== '' && target <= start

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-4 p-4">
      <div className="flex items-center gap-2">
        <Route size={18} style={{ color: 'var(--color-primary)' }} />
        <h1 className="text-lg font-semibold">Tradeskill Leveling</h1>
        <span className="text-xs" style={{ color: 'var(--color-muted)' }}>
          the most efficient path to raise a tradeskill
        </span>
      </div>

      {/* Controls */}
      <div
        className="flex flex-col gap-3 rounded-lg border p-3"
        style={{ borderColor: 'var(--color-border)', backgroundColor: 'var(--color-surface)' }}
      >
        <div className="flex flex-wrap items-end gap-3">
          <Field label="Character">
            <select
              value={charId ?? ''}
              onChange={(e) => selectChar(Number(e.target.value))}
              className="select"
              style={selectStyle}
            >
              {chars.length === 0 && <option value="">No characters</option>}
              {chars.map((c) => (
                <option key={c.id} value={c.id}>{c.name}</option>
              ))}
            </select>
          </Field>

          <Field label="Tradeskill">
            <select
              value={tsId ?? ''}
              onChange={(e) => selectSkill(Number(e.target.value))}
              style={selectStyle}
            >
              {disciplines.length === 0 && <option value="">—</option>}
              {disciplines.map((d) => (
                <option key={d.tradeskill} value={d.tradeskill}>
                  {tradeskillLabel(d.tradeskill)}
                </option>
              ))}
            </select>
          </Field>

          <Field label="From" hint={skillEntry && !untrained ? 'your skill' : undefined}>
            <input
              type="number"
              min={0}
              max={300}
              value={start}
              onChange={(e) => setStart(e.target.value === '' ? '' : Number(e.target.value))}
              style={numStyle}
            />
          </Field>

          <Field label="To" hint={cap > 0 ? `cap ${cap}` : undefined}>
            <input
              type="number"
              min={0}
              max={300}
              value={target}
              onChange={(e) => setTarget(e.target.value === '' ? '' : Number(e.target.value))}
              style={numStyle}
            />
          </Field>
        </div>

        <div className="flex flex-wrap items-center gap-4">
          {/* Mode toggle */}
          <div className="flex overflow-hidden rounded-md border" style={{ borderColor: 'var(--color-border)' }}>
            <ModeButton
              active={mode === 'recommended'}
              onClick={() => setMode('recommended')}
              icon={<Sparkles size={13} />}
              label="Recommended"
            />
            <ModeButton
              active={mode === 'custom'}
              onClick={() => setMode('custom')}
              icon={<ListChecks size={13} />}
              label="Custom"
            />
          </div>

          <label className="flex cursor-pointer items-center gap-1.5 text-xs" style={{ color: 'var(--color-muted)' }}>
            <input type="checkbox" checked={maelin} onChange={(e) => setMaelin(e.target.checked)} />
            Maelin&apos;s (+{MAELIN_SKILLUP_PCT}% skill-ups)
          </label>
        </div>

        <p className="text-[11px]" style={{ color: 'var(--color-muted)' }}>
          {mode === 'recommended'
            ? 'A curated path derived from community tradeskill guides, filtered to what exists on Quarm today.'
            : 'Your own path — add whichever recipes you actually farm; they’re auto-ordered by trivial.'}
        </p>
      </div>

      {/* Custom path editor — always visible in Custom mode, not gated on
          having a plan yet, so you can build a path from empty. */}
      {mode === 'custom' && tsId != null && (
        <div
          className="flex flex-col gap-2 rounded-lg border p-3"
          style={{ borderColor: 'var(--color-border)', backgroundColor: 'var(--color-surface)' }}
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold" style={{ color: 'var(--color-foreground)' }}>
              Your {label} path
            </span>
            <button
              onClick={() => setShowAddRecipe(true)}
              className="inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium"
              style={{ backgroundColor: 'var(--color-primary)', color: 'var(--color-primary-foreground, #fff)' }}
            >
              <Plus size={12} />
              Add recipe
            </button>
          </div>
          {customRecipes.length === 0 ? (
            <p className="text-xs" style={{ color: 'var(--color-muted)' }}>
              No recipes yet — add one to start building your path.
            </p>
          ) : (
            <div className="flex flex-wrap gap-1.5">
              {customRecipes.map((rc) => (
                <span
                  key={rc.id}
                  className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs"
                  style={{ backgroundColor: 'var(--color-surface-2)', color: 'var(--color-foreground)' }}
                >
                  {rc.name}
                  <span style={{ color: 'var(--color-muted)' }}>· {rc.trivial}</span>
                  <button
                    onClick={() => removeRecipe(rc.id)}
                    title="Remove from your path"
                    style={{ color: 'var(--color-muted)' }}
                  >
                    <X size={10} />
                  </button>
                </span>
              ))}
            </div>
          )}
        </div>
      )}
      {tsId != null && (
        <RecipeSearchModal
          open={showAddRecipe}
          title={`Add a ${label} recipe`}
          tradeskill={tsId}
          excludeIds={customRecipes.map((rc) => rc.id)}
          onSelect={addRecipe}
          onClose={() => setShowAddRecipe(false)}
        />
      )}

      {/* Status / edge notes */}
      {untrained && (
        <Note tone="warn">
          This character’s class or race can’t train {label}. The plan below shows how
          you’d level it from 0 if you could.
        </Note>
      )}
      {charSkills != null && charSkills.length === 0 && (
        <Note tone="muted">
          No tradeskill levels for this character yet — update Zeal (1.4.3+) and{' '}
          <span className="whitespace-nowrap">/camp</span> to auto-fill your current
          skill, or set “From” manually.
        </Note>
      )}
      {targetInvalid && (
        <Note tone="warn">“To” must be above “From”.</Note>
      )}

      {/* Results */}
      {loading && !plan && (
        <p className="text-sm" style={{ color: 'var(--color-muted)' }}>Planning…</p>
      )}
      {error && (
        <Note tone="destructive">Couldn’t build a plan. Try again.</Note>
      )}
      {plan && !targetInvalid && (
        <PlanView plan={plan} loading={loading} onAddRecipe={mode === 'custom' ? () => setShowAddRecipe(true) : undefined} />
      )}
    </div>
  )
}

// ── Plan view ──────────────────────────────────────────────────────────────────

function PlanView({ plan, loading, onAddRecipe }: {
  plan: TradeskillLevelingPlan
  loading: boolean
  onAddRecipe?: () => void
}): React.ReactElement {
  const label = plan.skill_name || tradeskillLabel(plan.tradeskill)
  const partial = plan.reached_skill < plan.target_skill
  // A plan with no steps may arrive with stages null (e.g. nothing curated/
  // saved yet), so normalize before reading it.
  const stages = plan.stages ?? []
  const warnings = plan.warnings ?? []

  return (
    <div className="flex flex-col gap-3" style={{ opacity: loading ? 0.6 : 1 }}>
      {/* Summary */}
      <div
        className="flex flex-wrap items-center gap-x-5 gap-y-1 rounded-lg border p-3"
        style={{ borderColor: 'var(--color-border)', backgroundColor: 'var(--color-surface)' }}
      >
        <Stat
          value={`${plan.start_skill} → ${plan.reached_skill}`}
          label={partial ? `of ${plan.target_skill} target` : `${label} skill`}
        />
        <Stat value={plan.total_combines.toLocaleString()} label="combines" />
        <Stat
          value={plan.total_cost > 0 ? priceLabel(Math.round(plan.total_cost)) : '—'}
          label={plan.cost_complete ? 'vendor cost' : 'known vendor cost'}
        />
        <div className="ml-auto text-right text-[11px]" style={{ color: 'var(--color-muted)' }}>
          <div>{plan.mode === 'recommended' ? 'Recommended path' : 'Your custom path'}</div>
          {plan.trade_stat > 0 && (
            <div>
              {plan.stat_name} {plan.trade_stat}
              {plan.stat_source === 'base+gear' ? ' (base + gear)' : ' (base)'}
            </div>
          )}
        </div>
      </div>

      {/* Warnings */}
      {warnings.map((w, i) => (
        <Note key={i} tone="warn">{sentenceCase(w)}</Note>
      ))}
      {!plan.cost_complete && (
        <Note tone="muted">
          Cost is partial — some stages use farmed or dropped components that have no
          vendor price. The total is a lower bound.
        </Note>
      )}
      {plan.aa_reduce_pct > 0 && (
        <p className="text-[11px]" style={{ color: '#22c55e' }}>
          Your {label} mastery AA is applied (−{plan.aa_reduce_pct}% failure).
        </p>
      )}

      {/* Stages */}
      {stages.length === 0 ? (
        warnings.length === 0 ? (
          <Note tone="muted">No leveling steps for these settings.</Note>
        ) : plan.mode === 'recommended' && onAddRecipe ? (
          <div
            className="flex flex-col items-start gap-2 rounded-lg border p-3 text-xs"
            style={{ borderColor: 'var(--color-border)', backgroundColor: 'var(--color-surface)', color: 'var(--color-muted)' }}
          >
            <span>No Recommended path has been curated for {label} yet.</span>
            <button
              onClick={onAddRecipe}
              className="inline-flex items-center gap-1 rounded px-2 py-1 font-medium"
              style={{ backgroundColor: 'var(--color-primary)', color: 'var(--color-primary-foreground, #fff)' }}
            >
              <Plus size={12} />
              Switch to Custom and add a recipe
            </button>
          </div>
        ) : null
      ) : (
        <div
          className="overflow-hidden rounded-lg border"
          style={{ borderColor: 'var(--color-border)' }}
        >
          <table className="w-full text-sm">
            <thead>
              <tr
                className="text-left text-[11px] uppercase tracking-wider"
                style={{ color: 'var(--color-muted)', backgroundColor: 'var(--color-surface-2)' }}
              >
                <th className="px-3 py-2" />
                <th className="px-3 py-2 font-semibold">Skill</th>
                <th className="px-3 py-2 font-semibold">Make</th>
                <th className="px-3 py-2 text-right font-semibold">Trivial</th>
                <th className="px-3 py-2 text-right font-semibold" title="Combine success chance at the start of this stage — rises as skill climbs toward trivial">
                  Chance
                </th>
                <th className="px-3 py-2 text-right font-semibold">Combines</th>
                <th className="px-3 py-2 text-right font-semibold">Cost</th>
              </tr>
            </thead>
            <tbody>
              {stages.map((s, i) => (
                <StageRow
                  key={`${s.recipe_id}-${i}`}
                  stage={s}
                  subCombines={plan.sub_combines}
                  last={i === stages.length - 1}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function StageRow({ stage, subCombines, last }: {
  stage: LevelingStage
  subCombines?: Record<string, SubCombineInfo>
  last: boolean
}): React.ReactElement {
  // Remembered per history entry so Back returns with the same stages open.
  const [expanded, setExpanded] = useEntryState(
    `leveling-stage:${stage.recipe_id}:${stage.from_skill}`,
    false,
  )
  const [detail, setDetail] = useState<RecipeDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [detailError, setDetailError] = useState(false)

  useEffect(() => {
    if (!expanded || detail || detailLoading || detailError) return
    setDetailLoading(true)
    getRecipe(stage.recipe_id)
      .then((r) => setDetail(r))
      .catch(() => setDetailError(true))
      .finally(() => setDetailLoading(false))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [expanded, stage.recipe_id])

  function toggle() {
    if (!expanded) setDetailError(false) // re-expanding retries a failed load
    setExpanded(!expanded)
  }

  const rowBorder = { borderBottom: last && !expanded ? 'none' : '1px solid var(--color-border)' }

  return (
    <>
      <tr style={rowBorder}>
        <td className="py-2 pl-3">
          <button
            onClick={toggle}
            className="flex items-center justify-center"
            title={expanded ? 'Hide ingredients' : 'Show ingredients, success chance, and what you have'}
          >
            {expanded ? (
              <ChevronDown size={13} style={{ color: 'var(--color-muted)' }} />
            ) : (
              <ChevronRight size={13} style={{ color: 'var(--color-muted)' }} />
            )}
          </button>
        </td>
        <td className="px-3 py-2 font-mono text-xs tabular-nums" style={{ color: 'var(--color-muted)' }}>
          {stage.from_skill}<span className="mx-0.5">→</span>{stage.to_skill}
        </td>
        <td className="px-3 py-2">
          <Link
            to={`/recipes?select=${stage.recipe_id}`}
            className="inline-flex items-center gap-1 hover:underline"
            style={{ color: 'var(--color-primary)' }}
          >
            {stage.recipe}
            <ExternalLink size={11} className="opacity-60" />
          </Link>
          {(stage.notes?.length ?? 0) > 0 && (
            <div className="mt-0.5 flex flex-wrap gap-1">
              {stage.notes!.map((n, i) => (
                <span
                  key={i}
                  className="rounded px-1.5 py-0.5 text-[10px]"
                  style={{ backgroundColor: 'var(--color-surface-2)', color: 'var(--color-muted)' }}
                >
                  {n}
                </span>
              ))}
            </div>
          )}
          <SubCombineChips ids={stage.sub_combine_recipe_ids} lookup={subCombines} />
        </td>
        <td className="px-3 py-2 text-right font-mono text-xs tabular-nums" style={{ color: 'var(--color-muted)' }}>
          {stage.trivial}
        </td>
        <td
          className="px-3 py-2 text-right font-mono text-xs tabular-nums"
          style={{ color: successColor(stage.success_chance_pct) }}
          title="Combine success at the start of this stage — rises as skill climbs toward trivial"
        >
          {Math.round(stage.success_chance_pct)}%
        </td>
        <td className="px-3 py-2 text-right font-mono text-xs tabular-nums">
          {stage.combines.toLocaleString()}
        </td>
        <td className="px-3 py-2 text-right text-xs tabular-nums" style={{ color: 'var(--color-muted)' }}>
          {stage.cost_known ? priceLabel(Math.round(stage.cost)) : 'farmed'}
        </td>
      </tr>
      {expanded && (
        <tr style={{ borderBottom: last ? 'none' : '1px solid var(--color-border)' }}>
          <td colSpan={7} className="px-3 pb-2" style={{ backgroundColor: 'var(--color-surface-2)' }}>
            {detailLoading && (
              <p className="py-1 text-xs" style={{ color: 'var(--color-muted)' }}>Loading ingredients…</p>
            )}
            {detailError && (
              <p className="py-1 text-xs" style={{ color: 'var(--color-destructive)' }}>
                Couldn’t load this recipe’s ingredients.
              </p>
            )}
            {detail && <RecipeBody recipe={detail} />}
          </td>
        </tr>
      )}
    </>
  )
}

// SubCombineChips lists a stage's crafted intermediates ("must make it yourself"),
// each linking to its recipe. Cross-tradeskill ones are highlighted amber since
// they need a different, skill-gated discipline.
function SubCombineChips({ ids, lookup }: {
  ids?: number[]
  lookup?: Record<string, SubCombineInfo>
}): React.ReactElement | null {
  if (!ids?.length || !lookup) return null
  const items = ids.map((id) => lookup[String(id)]).filter(Boolean) as SubCombineInfo[]
  if (items.length === 0) return null
  return (
    <div className="mt-0.5 flex flex-wrap gap-1">
      {items.map((sc) => (
        <Link
          key={sc.recipe_id}
          to={`/recipes?select=${sc.recipe_id}`}
          className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] hover:underline"
          style={
            sc.cross_tradeskill
              ? { backgroundColor: 'rgba(234,179,8,0.15)', color: '#eab308' }
              : { backgroundColor: 'var(--color-surface-2)', color: 'var(--color-muted)' }
          }
          title={
            sc.cross_tradeskill
              ? `Also needs ${sc.tradeskill_name} — craft "${sc.name}" (trivial ${sc.trivial}) first`
              : `Craft "${sc.name}" (trivial ${sc.trivial}) first`
          }
        >
          <Hammer size={9} />
          {sc.tradeskill_name} {sc.trivial} · {sc.name}
        </Link>
      ))}
    </div>
  )
}

// ── Small building blocks ──────────────────────────────────────────────────────

const selectStyle: React.CSSProperties = {
  backgroundColor: 'var(--color-surface-2)',
  color: 'var(--color-foreground)',
  border: '1px solid var(--color-border)',
  borderRadius: 6,
  padding: '5px 8px',
  fontSize: 13,
  outline: 'none',
}
const numStyle: React.CSSProperties = { ...selectStyle, width: 76 }

function Field({ label, hint, children }: {
  label: string
  hint?: string
  children: React.ReactNode
}): React.ReactElement {
  return (
    <label className="flex flex-col gap-1">
      <span className="text-[10px] font-semibold uppercase tracking-wider" style={{ color: 'var(--color-muted)' }}>
        {label}
        {hint && <span className="ml-1 font-normal normal-case tracking-normal">· {hint}</span>}
      </span>
      {children}
    </label>
  )
}

function ModeButton({ active, onClick, icon, label }: {
  active: boolean
  onClick: () => void
  icon: React.ReactNode
  label: string
}): React.ReactElement {
  return (
    <button
      onClick={onClick}
      className="flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium"
      style={{
        backgroundColor: active ? 'var(--color-primary)' : 'var(--color-surface-2)',
        color: active ? 'var(--color-primary-foreground, #fff)' : 'var(--color-muted)',
      }}
    >
      {icon}
      {label}
    </button>
  )
}

function Stat({ value, label }: { value: string; label: string }): React.ReactElement {
  return (
    <div className="flex flex-col">
      <span className="text-lg font-bold tabular-nums" style={{ color: 'var(--color-foreground)' }}>
        {value}
      </span>
      <span className="text-[11px]" style={{ color: 'var(--color-muted)' }}>{label}</span>
    </div>
  )
}

function Note({ tone, children }: {
  tone: 'warn' | 'muted' | 'destructive'
  children: React.ReactNode
}): React.ReactElement {
  const color =
    tone === 'warn' ? '#eab308' : tone === 'destructive' ? 'var(--color-destructive)' : 'var(--color-muted)'
  const Icon = tone === 'muted' ? Info : AlertTriangle
  return (
    <div className="flex items-start gap-2 text-xs" style={{ color }}>
      {/* h-4 matches the text-xs line height so the icon centers on the first
          line (and stays there when the text wraps). */}
      <span className="flex h-4 shrink-0 items-center">
        <Icon size={13} />
      </span>
      <span>{children}</span>
    </div>
  )
}

// sentenceCase upper-cases the first letter so warnings read uniformly,
// regardless of whether the solver or the API produced them.
function sentenceCase(s: string): string {
  return s ? s.charAt(0).toUpperCase() + s.slice(1) : s
}
