// TypeScript types mirroring backend/internal/spelltimer/models.go

import type { TimerAlertThreshold } from './trigger'

export type TimerCategory =
  | 'buff'
  | 'debuff'
  | 'mez'
  | 'dot'
  | 'stun'
  | 'ch_chain'
  | 'ch_chain_2'
  | 'custom'

export interface ActiveTimer {
  id: string
  spell_name: string
  spell_id: number
  icon?: number
  /**
   * Recipient of the spell. The active player's character name for
   * self-cast buffs and "Your X spell has worn off." entries; the captured
   * name for buffs / debuffs cast on others; empty for trigger-driven
   * timers that don't carry a target.
   */
  target_name: string
  /**
   * Spawn id the timer is pinned to: your own single-target casts, and any
   * detrimental on a named mob you had targeted. Absent = tied to the name
   * only, which can't tell same-named spawns apart.
   */
  target_id?: number
  category: TimerCategory
  /**
   * The character that was active when this timer was created (whichever
   * character's log was being tailed at cast/trigger time). Absent for
   * timers created before this field existed, or when no character context
   * was available. Used by the "hide other characters' timers" setting to
   * filter the view without touching the timer itself.
   */
  caster_character?: string
  cast_at: string
  starts_at: string
  expires_at: string
  duration_seconds: number
  remaining_seconds: number
  /**
   * Per-timer override for the user-configured global display threshold.
   * > 0 means "only show me when remaining time is at or below this
   * value"; 0 (the typical case) means "let the frontend resolve against
   * the global default for my category". Set on a per-trigger basis;
   * spell-landed-driven timers always emit 0.
   */
  display_threshold_secs: number
  /**
   * Per-trigger fading-soon notifications, copied from the source trigger
   * when the timer started. Only set on trigger-driven timers; absent (or
   * empty) for spell-cast-driven timers, which never fire fading alerts.
   */
  timer_alerts?: TimerAlertThreshold[]
  /**
   * True when this row has passed its expiry while the user's "keep expired
   * timers" option is on. The timer lingers as an overdue reminder until the
   * spell is recast or the row is dismissed; remaining_seconds goes negative
   * (the seconds it has been overdue). Absent/false in the default
   * drop-on-expiry mode.
   */
  expired?: boolean
  /**
   * Optional per-trigger CSS color for this timer's overlay bar. Empty/absent
   * means the overlay uses its automatic category/remaining-based color. Set
   * only on trigger-driven (and manual custom) timers that carry a color.
   */
  bar_color?: string
  /**
   * True when this timer's source trigger is pinned — it sorts ahead of
   * unpinned timers regardless of remaining time. Absent/false = normal
   * ascending-remaining-time sort.
   */
  pinned?: boolean
  /**
   * True when target_name is the NPC that CAST this effect, not the one it
   * landed on — e.g. a raid boss's own signature-spell recast timer (Fling,
   * Caustic Mist), bound to the boss via cast-start correlation rather than
   * to whichever raid member it actually hit. Every other timer's
   * target_name is the recipient (the mob with a debuff on it, the player
   * with a buff). Drives the NPC Timers tab's "boss cooldown" badge so it
   * reads differently from an ordinary "this NPC has a debuff on it" row
   * even though both key off the same target_name.
   */
  target_is_caster?: boolean
  /**
   * Which Custom Timers window this timer renders in (a TimerGroup.id).
   * Only meaningful when category is 'custom'. Absent/empty = the
   * original/default Custom Timers window.
   */
  custom_group?: string
  /**
   * Only meaningful for category 'ch_chain' / 'ch_chain_2': true when this
   * chain callout's caster was never observed starting a cast ("begins to
   * cast a spell" bystander line, or "You begin casting …" for your own)
   * before the 10s cast window elapsed — a likely fizzle, interrupt, or
   * skipped cast. The timer gets a short grace extension when this flips
   * true so the CH Chain overlay has time to render it red before the row
   * disappears. Absent for every other category.
   */
  possible_miss?: boolean
  /**
   * Only meaningful for category 'ch_chain' / 'ch_chain_2': the caster's
   * self-reported remaining mana percentage, parsed from the callout's
   * trailing free-text note (e.g. "94% remaining", "90% mana"). Absent when
   * that particular callout didn't include one.
   */
  caster_mana_pct?: number
  /**
   * True when a same-named mob died somewhere and the engine couldn't prove
   * whether THIS specific instance was the one that died — a kill credited
   * to someone other than the active character, with no corroborating
   * corpse-target signal. The engine never guesses and removes the timer on
   * evidence this thin; instead it leaves the row up and flags it so the
   * overlay can dim it and mark it "?". Clears the moment the player
   * retargets this exact instance and it's confirmed still alive, or the
   * timer is removed outright once exact evidence identifies it as the one
   * that died. Only ever set on a spawn-id-disambiguated timer.
   */
  maybe_dead?: boolean
  /** True for a Charm-effect (SPA 22) timer — the Pet overlay pins it. */
  is_charm?: boolean
  /**
   * Same-named mobs this row stands for when one cast (an AE mez) landed on
   * several with no spawn ids to tell apart. Absent or 1 = a single mob.
   */
  instances?: number
}

export interface TimerState {
  timers: ActiveTimer[]
  last_updated: string
  // The active character's buff window from the Zeal pipe, as spell ids in
  // slot order. Absent without a pipe snapshot; fall back to timers.
  self_buff_spell_ids?: number[]
  // True when self_buff_spell_ids is the last window seen before Zeal
  // disconnected (camped / logged out), kept until the next pipe update.
  self_buffs_stale?: boolean
}
