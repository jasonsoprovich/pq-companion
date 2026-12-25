package trigger

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jasonsoprovich/pq-companion/backend/internal/logparser"
	"github.com/jasonsoprovich/pq-companion/backend/internal/ws"
)

const historyMaxSize = 200

// TimerSink is the minimal interface the trigger engine needs to start and
// stop externally-driven spell timers. It is implemented by
// *spelltimer.Engine; kept abstract here to avoid an import cycle.
//
// displayThresholdSecs is forwarded to the engine so a per-trigger
// threshold (Trigger.DisplayThresholdSecs) can override the global
// buff/detrim defaults the user sets in Settings. 0 means "use the
// category default."
//
// alerts is the per-trigger fading-soon configuration (Trigger.TimerAlerts)
// pre-marshalled to JSON. Sink stores it opaquely on the active timer and
// re-emits it on the WS payload; the frontend parses and acts on it.
//
// spellID is the optional DB spell id this trigger was created from
// (Trigger.SpellID). When > 0, the sink looks up the spell and applies the
// active character's item/AA duration focuses to durationSecs so a
// trigger-driven timer extends to the same length as the spell-landed
// pipeline would produce. 0 = use durationSecs as given.
// stack is a variadic trailing bool (pass none, or exactly one) mirroring
// spelltimer.Engine.StartExternal's own signature — see its doc comment for
// why. Only fire()'s primary-timer call ever passes true, when the firing
// trigger's TimerStack option is set.
type TimerSink interface {
	StartExternal(name, category string, durationSecs, displayThresholdSecs float64, startedAt time.Time, alerts json.RawMessage, spellID int, targetName, barColor string, pinned bool, customGroup string, targetIsCaster bool, stack ...bool)
	StopExternal(name string, spellID int)
}

// RepeatingSink is optionally implemented by a TimerSink that supports
// restart-on-expiry custom timers (Trigger.TimerRepeat). Checked by type
// assertion so test sinks needn't implement it.
type RepeatingSink interface {
	SetExternalRepeat(name, targetName string, maxRepeats int)
}

// PolicySink is optionally implemented by a TimerSink that supports the
// encounter timer options (Trigger.TimerIfIdle /
// Trigger.TimerClearOnContextChange). StartExternalWithPolicy reports false
// when an if-idle start is refused because the timer is still running.
// Checked by type assertion so test sinks needn't implement it.
type PolicySink interface {
	StartExternalWithPolicy(ifIdle, clearOnContext bool, name, category string, durationSecs, displayThresholdSecs float64, startedAt time.Time, alerts json.RawMessage, spellID int, targetName, barColor string, pinned bool, customGroup string, targetIsCaster bool) bool
	ClearContextTimers()
}

// FadeLineSink is optionally implemented by a TimerSink that wants the
// matched line along with a worn-off stop, to tell a spell fading from the
// player apart from one fading from its target. Checked by type assertion so
// test sinks needn't implement it.
type FadeLineSink interface {
	StopExternalOnLine(name string, spellID int, line string)
}

// stopTimer stops a timer whose worn-off pattern matched line.
func (e *Engine) stopTimer(key string, spellID int, line string) {
	if fs, ok := e.sink.(FadeLineSink); ok {
		fs.StopExternalOnLine(key, spellID, line)
		return
	}
	e.sink.StopExternal(key, spellID)
}

// compiledExtra pairs one enabled ExtraPattern's compiled regex with its
// per-pattern timer overrides, so a match knows which row's duration/spell
// to apply.
type compiledExtra struct {
	re   *pattern
	meta ExtraPattern
}

// compiled pairs a Trigger with its pre-compiled patterns for efficient matching.
type compiled struct {
	trigger  *Trigger
	re       *pattern
	wornOff  *pattern // non-nil only when the trigger has a worn-off pattern
	timerKey string   // cached spelltimer key when timer_type != none
	// extras are the precompiled enabled ExtraPatterns. The trigger fires
	// when the primary pattern OR any extra matches; the first matching
	// pattern's capture groups feed the actions and its timer overrides
	// (duration, spell id) replace the trigger-level values.
	extras []compiledExtra
	// excludes are precompiled ExcludePatterns; if any match the same line
	// the primary match is suppressed. Lets a broad pattern (e.g. "incoming
	// tell") filter pet/merchant lines without needing RE2 lookbehind.
	excludes []*pattern
}

// Engine loads triggers from the store and tests every incoming log line
// against them, firing actions and broadcasting events on match.
type Engine struct {
	store      *Store
	hub        *ws.Hub
	sink       TimerSink
	activeChar func() string // returns active character name, "" if unknown
	// currentTarget returns the inferred combat target's display name, "" when
	// no target. Wired to overlay.NPCTracker via SetTargetProvider; nil when
	// target integration is disabled (tests). Feeds the {target} action token.
	currentTarget func() string
	// targetAbilities returns the special ability codes of the NPC named
	// name when it is the current target (nil otherwise). Wired via
	// SetTargetAbilityProvider; feeds target_hp_below's ability filter.
	targetAbilities func(name string) []int
	// activeClassLevel returns the active character's class index and level
	// (ok=false when unknown). Wired via SetClassLevelProvider; feeds the
	// level-scaled discipline reuse in startCooldownTimer.
	activeClassLevel func() (class, level int, ok bool)
	// group is the Zeal-fed group roster that {groupmember} patterns are
	// checked against (see passesGroupGate). Nil (tests, or wiring left
	// out) leaves those patterns matching any player name.
	group *GroupRoster
	// resolveWebhook looks up a Preferences.DiscordWebhooks entry by ID,
	// returning its URL and whether it was found. Wired via
	// SetWebhookResolver to a closure over the config manager (kept as a
	// provider function, not a direct config import, so the trigger package
	// stays decoupled from internal/config — same convention as activeChar/
	// currentTarget). Nil disables discord_webhook actions entirely (tests).
	resolveWebhook func(id string) (url string, ok bool)
	// sendWebhook performs the actual outbound POST. A field (not a package
	// function) so tests can stub network I/O; defaults to
	// postDiscordWebhook in NewEngine.
	sendWebhook func(url, content string)
	// replaying is set while a log replay session drives Handle (see
	// SetReplaying). Replayed fires still render locally but skip Discord
	// webhook posts, so replaying an old raid can't post its callouts to a
	// real channel.
	replaying atomic.Bool
	// contextChar is the active character seen by the previous Handle call;
	// a change clears TimerClearOnContextChange timers (see checkContext).
	contextMu   sync.Mutex
	contextChar string

	mu           sync.RWMutex
	compiled     []compiled // Source=="log" triggers, indexed by regex
	pipeCompiled []*Trigger // Source=="pipe" triggers, evaluated by PipeCondition

	// Pipe edge state. The engine compares each new pipe update against
	// these values so "drops below 20%" and "buff X falls off" don't refire
	// at every ~100 ms pipe tick. Reset to zero values on disconnect (via
	// HandlePipeReset) so a fresh session starts clean.
	pipeMu         sync.Mutex
	prevTargetName string
	// hpBelowFired is, per target_hp_below trigger ID, the targets it has
	// warned about in their current dip below its threshold. A target leaves
	// the set once seen above the threshold again, so each dip warns once,
	// however often the target is re-selected or the pipe ticks.
	hpBelowFired map[string]map[string]bool
	prevBuffSet  map[string]bool

	histMu  sync.Mutex
	history []TriggerFired // ring buffer, newest appended last

	// fc holds the live session's refire-cooldown and boss-cast tracking
	// state. It lives behind a *fireContext (not plain fields) so the
	// Trigger Tester (tester.go) can run matches against its own isolated
	// fireContext without perturbing live cooldowns or boss-cast state — see
	// fireContext's doc comment.
	fc *fireContext
}

// fireContext bundles the mutable, per-session state that matching consults
// beyond the compiled trigger list itself: refire-cooldown timestamps and
// boss-cast tracking (bosscast.go). The live Engine owns one for the
// lifetime of the process (via NewEngine); a Trigger Tester session
// (tester.go) creates its own so pasted test lines never suppress a live
// trigger's refire cooldown or bind a live signature-spell timer to a
// fabricated caster observation, and vice versa.
type fireContext struct {
	mu        sync.Mutex
	lastFired map[string]time.Time
	repeats   map[string]repeatState
	bossCast  *bossCastTracker
}

// repeatState tracks a trigger's run of matches inside its RepeatResetSecs
// window: how many lines have matched and when the latest one did.
type repeatState struct {
	count int
	last  time.Time
}

func newFireContext() *fireContext {
	return &fireContext{
		lastFired: make(map[string]time.Time),
		repeats:   make(map[string]repeatState),
		bossCast:  newBossCastTracker(),
	}
}

// noteRepeat records a confirmed match of t at ts for the {repeated} token and
// returns the running count. A match more than RepeatResetSecs after the
// previous one starts a new run at 1; triggers with no window always return 1
// and record nothing. Called before the refire cooldown so lockout-suppressed
// matches still count. ts is the log timestamp, like passesRefireCooldown.
func (fc *fireContext) noteRepeat(t *Trigger, ts time.Time) int {
	if t.RepeatResetSecs <= 0 {
		return 1
	}
	window := time.Duration(t.RepeatResetSecs * float64(time.Second))
	fc.mu.Lock()
	defer fc.mu.Unlock()
	st := fc.repeats[t.ID]
	if st.count == 0 || ts.Sub(st.last) > window || ts.Before(st.last) {
		st.count = 0
	}
	st.count++
	st.last = ts
	fc.repeats[t.ID] = st
	return st.count
}

// repeatCount returns the current run length noteRepeat last recorded for t
// (1 when the trigger has no repeat window).
func (fc *fireContext) repeatCount(t *Trigger) int {
	if t.RepeatResetSecs <= 0 {
		return 1
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	if n := fc.repeats[t.ID].count; n > 0 {
		return n
	}
	return 1
}

// passesRefireCooldown reports whether the trigger is allowed to fire at ts,
// honoring its RefireCooldownSecs anti-spam lockout. When the trigger has a
// cooldown and is allowed, the fire time is recorded so the next match within
// the window is suppressed. Triggers with no cooldown (the default) always pass
// and record nothing. ts is the log line's timestamp (not wall clock) so replay
// and the trigger tester behave deterministically.
func (fc *fireContext) passesRefireCooldown(t *Trigger, ts time.Time) bool {
	if t.RefireCooldownSecs <= 0 {
		return true
	}
	window := time.Duration(t.RefireCooldownSecs * float64(time.Second))
	fc.mu.Lock()
	defer fc.mu.Unlock()
	if last, ok := fc.lastFired[t.ID]; ok {
		if d := ts.Sub(last); d >= 0 && d < window {
			return false
		}
	}
	fc.lastFired[t.ID] = ts
	return true
}

// gateFire decides whether a matched trigger fires at ts. Ordinary triggers
// go through the per-trigger RefireCooldownSecs lockout. Boss-caster
// triggers (see Trigger.bindsBossCaster) instead resolve which boss cast the
// spell and apply their duplicate lockout per caster, returning that caster
// ("" = fall back to the live target) for planFire to bind the timer to.
func (fc *fireContext) gateFire(t *Trigger, ts time.Time, liveTarget string) (caster string, ok bool) {
	if t.bindsBossCaster() {
		return fc.bossCast.bind(t, ts, liveTarget)
	}
	return "", fc.passesRefireCooldown(t, ts)
}

// compiledTriggers returns the triggers behind a compiled set.
func compiledTriggers(cs []compiled) []*Trigger {
	out := make([]*Trigger, len(cs))
	for i := range cs {
		out[i] = cs[i].trigger
	}
	return out
}

// liveTarget returns the inferred combat target's name, "" when unknown or
// when no target provider is wired (tests).
func (e *Engine) liveTarget() string {
	if e.currentTarget == nil {
		return ""
	}
	return e.currentTarget()
}

// NewEngine creates an Engine backed by store. Call Reload before routing
// lines. sink may be nil when timer integration is disabled (e.g. in tests).
// activeChar returns the currently active character name; nil disables
// per-character filtering (used by tests).
func NewEngine(store *Store, hub *ws.Hub, sink TimerSink, activeChar func() string) *Engine {
	return &Engine{
		store: store, hub: hub, sink: sink, activeChar: activeChar,
		sendWebhook: postDiscordWebhook,
		fc:          newFireContext(),
	}
}

// SetTargetProvider wires a current-target lookup (overlay.NPCTracker) into
// the engine so action text can reference {target}/{t}. Call before routing
// lines; nil leaves the token unresolved.
func (e *Engine) SetTargetProvider(fn func() string) {
	e.currentTarget = fn
}

// SetGroupRoster wires the roster {groupmember} patterns are checked
// against. Call before routing lines.
func (e *Engine) SetGroupRoster(r *GroupRoster) {
	e.group = r
}

// passesGroupGate applies the {groupmember} check to a match: when the
// matching pattern captured a groupmember name and the roster knows the
// active character's group, the name must be in it. Without a live roster
// (no Zeal) or during a log replay (the roster is live, the lines aren't)
// the match stands, so the trigger behaves as it does without the token.
func (e *Engine) passesGroupGate(active string, m, names []string) bool {
	if e.group == nil || e.replaying.Load() {
		return true
	}
	for i, n := range names {
		if n != groupMemberToken || i >= len(m) {
			continue
		}
		member, known := e.group.Check(active, m[i])
		return member || !known
	}
	return true
}

// SetClassLevelProvider wires the active character's class/level lookup so
// discipline cooldown timers can use the server's level-scaled reuse instead
// of the trigger's flat CooldownSecs. Nil keeps the flat value.
func (e *Engine) SetClassLevelProvider(fn func() (class, level int, ok bool)) {
	e.activeClassLevel = fn
}

// SetTargetAbilityProvider wires the current target's NPC special abilities
// for target_hp_below's SpecialAbility filter. Without it, triggers using
// that filter never fire.
func (e *Engine) SetTargetAbilityProvider(fn func(name string) []int) {
	e.targetAbilities = fn
}

// SetWebhookResolver wires a Preferences.DiscordWebhooks lookup into the
// engine so discord_webhook actions can resolve their WebhookID to a URL at
// fire time. Call before routing lines; nil leaves discord_webhook actions a
// no-op.
func (e *Engine) SetWebhookResolver(fn func(id string) (string, bool)) {
	e.resolveWebhook = fn
}

// Reload re-reads all enabled triggers from the store and recompiles their
// patterns. Must be called after any CRUD mutation to keep the engine in sync.
func (e *Engine) Reload() {
	triggers, err := e.store.List()
	if err != nil {
		slog.Error("trigger: reload failed", "err", err)
		return
	}

	// Patterns referencing {c}/{char}/{self} expand to the active character
	// name at compile time, so Reload must rerun when the character changes
	// (wired via the tailer's onCharacterChange in main.go).
	character := ""
	if e.activeChar != nil {
		character = e.activeChar()
	}

	var cs []compiled
	var pipeCs []*Trigger
	for _, t := range triggers {
		if !t.Enabled {
			continue
		}
		// Pipe-source triggers don't use a regex pattern. Validate that
		// they have a usable condition and queue them separately.
		if t.Source == SourcePipe {
			if t.PipeCondition == nil || t.PipeCondition.Kind == "" {
				slog.Warn("trigger: pipe trigger missing condition, skipping", "id", t.ID, "name", t.Name)
				continue
			}
			pipeCs = append(pipeCs, t)
			continue
		}
		c, errs := compileOne(t, character)
		for _, e := range errs {
			slog.Warn("trigger: "+e, "id", t.ID, "name", t.Name)
		}
		if c.re == nil {
			continue // primary pattern failed to compile — skip the trigger entirely
		}
		cs = append(cs, c)
	}

	e.fc.bossCast.setKnown(compiledTriggers(cs))

	e.mu.Lock()
	e.compiled = cs
	e.pipeCompiled = pipeCs
	e.mu.Unlock()

	slog.Info("trigger: reloaded", "log_active", len(cs), "pipe_active", len(pipeCs))
}

// compileOne compiles a single log-source trigger's pattern, extra patterns,
// worn-off pattern, and exclude patterns for the given character context
// (see normalizePattern for how {c}/{char}/{self} expand). Returns the
// compiled matcher and a human-readable message per pattern that failed to
// compile — the caller decides how to surface those (Reload logs and skips
// the trigger; the Trigger Tester reports them to the UI so an invalid regex
// shows up before the trigger is even saved).
//
// A failed primary pattern leaves the returned compiled.re nil; the caller
// must check for that before using the result. Extra/worn-off/exclude
// failures are independently skipped (matching Reload's existing behavior)
// and only add to the returned messages.
func compileOne(t *Trigger, character string) (compiled, []string) {
	var errs []string
	re, err := compilePattern(normalizePattern(t.Pattern, character))
	if err != nil {
		errs = append(errs, fmt.Sprintf("invalid pattern: %v", err))
		return compiled{trigger: t}, errs
	}
	c := compiled{trigger: t, re: re}
	for _, ep := range t.ExtraPatterns {
		if !ep.Enabled || ep.Pattern == "" {
			continue
		}
		ex, err := compilePattern(normalizePattern(ep.Pattern, character))
		if err != nil {
			errs = append(errs, fmt.Sprintf("invalid extra pattern %q: %v", ep.Pattern, err))
			continue
		}
		c.extras = append(c.extras, compiledExtra{re: ex, meta: ep})
	}
	if t.WornOffPattern != "" {
		if wornRe, err := compilePattern(normalizePattern(t.WornOffPattern, character)); err == nil {
			c.wornOff = wornRe
		} else {
			errs = append(errs, fmt.Sprintf("invalid worn-off pattern: %v", err))
		}
	}
	if timerCategory(t.TimerType) != "" {
		c.timerKey = timerKeyFor(t)
	}
	for _, p := range t.ExcludePatterns {
		if p == "" {
			continue
		}
		ex, err := compilePattern(normalizePattern(p, character))
		if err != nil {
			errs = append(errs, fmt.Sprintf("invalid exclude pattern %q: %v", p, err))
			continue
		}
		c.excludes = append(c.excludes, ex)
	}
	return c, errs
}

// Handle tests a raw log line message against all enabled triggers.
// timestamp is when the line was logged; message is the text after the EQ
// timestamp prefix (i.e. the bare log message, without brackets).
func (e *Engine) Handle(timestamp time.Time, message string) {
	e.fc.bossCast.observe(timestamp, message)

	e.mu.RLock()
	cs := e.compiled
	e.mu.RUnlock()

	active := ""
	if e.activeChar != nil {
		active = e.activeChar()
	}
	e.checkContext(active, message)

	for _, c := range cs {
		if !triggerAppliesTo(c.trigger, active) {
			continue
		}
		// Any-pattern semantics: try the primary pattern first, then each
		// enabled extra. The first match wins — it supplies the capture
		// groups and (for extras) its per-pattern timer overrides; excludes
		// suppress regardless of which pattern matched.
		m, names := c.re.FindStringSubmatch(message), c.re.SubexpNames()
		var extra *ExtraPattern
		for i := 0; m == nil && i < len(c.extras); i++ {
			m, names = c.extras[i].re.FindStringSubmatch(message), c.extras[i].re.SubexpNames()
			if m != nil {
				extra = &c.extras[i].meta
			}
		}
		if m != nil && !e.passesGroupGate(active, m, names) {
			m = nil
		}
		if m != nil && !matchesAny(c.excludes, message) {
			e.fc.noteRepeat(c.trigger, timestamp)
		}
		if m != nil && !matchesAny(c.excludes, message) {
			if caster, ok := e.fc.gateFire(c.trigger, timestamp, e.liveTarget()); ok {
				plan := e.planFire(e.fc, c, message, timestamp, m, names, extra, "", caster)
				e.applyFire(plan, fireOpts{})
			}
		}
		if c.wornOff != nil && e.sink != nil && c.timerKey != "" {
			if wm := c.wornOff.FindStringSubmatch(message); wm != nil {
				key := resolveTimerKey(c.trigger, c.timerKey, wm, c.wornOff.SubexpNames())
				// When the key came from a worn-off capture (merged
				// triggers), stop by name only: the trigger-level SpellID
				// belongs to the primary spell and would wrongly remove a
				// sibling spell's timer by ID.
				spellID := c.trigger.SpellID
				if key != c.timerKey {
					spellID = 0
				}
				e.stopTimer(key, spellID, message)
			}
		}
	}
}

// checkContext clears TimerClearOnContextChange timers when the encounter
// context they belong to is gone: a zone change, or a different active
// character than the previous line saw. Runs before the line is matched, so
// a zone-in line followed by an event's opening line starts the new timer
// after the old one is cleared.
func (e *Engine) checkContext(active, message string) {
	changed := false
	if strings.HasPrefix(message, "You have entered ") {
		_, changed = logparser.ZoneEntered(message)
	}
	e.contextMu.Lock()
	if active != "" {
		if e.contextChar != "" && !strings.EqualFold(e.contextChar, active) {
			changed = true
		}
		e.contextChar = active
	}
	e.contextMu.Unlock()
	if changed {
		e.clearContextTimers()
	}
}

func (e *Engine) clearContextTimers() {
	if ps, ok := e.sink.(PolicySink); ok {
		ps.ClearContextTimers()
	}
}

// HandlePipeTarget evaluates target_hp_below + target_name pipe triggers
// against a new target snapshot. hp == -1 means "no HP reading available"
// (e.g. no target selected); we skip HP-below evaluation in that case but
// still treat the name change as a transition. character is the Zeal
// envelope's character field, used for the same per-character filtering
// log triggers respect.
func (e *Engine) HandlePipeTarget(name string, hp int, character string, ts time.Time) {
	e.pipeMu.Lock()
	prevName := e.prevTargetName
	e.prevTargetName = name
	e.pipeMu.Unlock()

	e.mu.RLock()
	pipeCs := e.pipeCompiled
	e.mu.RUnlock()
	if len(pipeCs) == 0 {
		return
	}
	active := ""
	if e.activeChar != nil {
		active = e.activeChar()
	}
	var abilities []int // looked up on first use
	for _, t := range pipeCs {
		if !triggerAppliesTo(t, active) {
			continue
		}
		cond := t.PipeCondition
		if cond == nil {
			continue
		}
		switch cond.Kind {
		case PipeKindTargetName:
			if name != "" && name == cond.TargetName && prevName != name {
				e.firePipe(t, fmt.Sprintf("target: %s", name), ts)
			}
		case PipeKindTargetHPBelow:
			// 0% is a dead mob still targeted: nothing left to warn about.
			if hp <= 0 || name == "" {
				continue
			}
			if hp > cond.HPThreshold {
				e.setHPBelowFired(t.ID, name, false)
				continue
			}
			// Below: warn once per dip, including the first reading after
			// selecting an already-low target.
			if e.hpBelowFiredFor(t.ID, name) {
				continue
			}
			if cond.TargetName != "" && !strings.EqualFold(cond.TargetName, name) {
				continue
			}
			if cond.SpecialAbility > 0 {
				if abilities == nil {
					abilities = e.lookupTargetAbilities(name)
				}
				if !slices.Contains(abilities, cond.SpecialAbility) {
					continue
				}
			}
			e.setHPBelowFired(t.ID, name, true)
			e.firePipe(t, fmt.Sprintf("target hp %d%%", hp), ts)
		}
	}
}

func (e *Engine) hpBelowFiredFor(triggerID, target string) bool {
	e.pipeMu.Lock()
	defer e.pipeMu.Unlock()
	return e.hpBelowFired[triggerID][target]
}

func (e *Engine) setHPBelowFired(triggerID, target string, fired bool) {
	e.pipeMu.Lock()
	defer e.pipeMu.Unlock()
	set := e.hpBelowFired[triggerID]
	if !fired {
		delete(set, target)
		return
	}
	if e.hpBelowFired == nil {
		e.hpBelowFired = map[string]map[string]bool{}
	}
	if set == nil || len(set) >= 256 { // bounded over a long raid night
		set = map[string]bool{}
		e.hpBelowFired[triggerID] = set
	}
	set[target] = true
}

// lookupTargetAbilities returns the current target's special ability codes,
// or an empty non-nil slice when unknown so the caller looks it up once.
func (e *Engine) lookupTargetAbilities(name string) []int {
	if e.targetAbilities == nil || name == "" {
		return []int{}
	}
	if codes := e.targetAbilities(name); codes != nil {
		return codes
	}
	return []int{}
}

// HandlePipeBuffSlots evaluates buff_landed + buff_faded triggers against
// the current self-buff slot snapshot from the pipe. names contains the
// spell names in occupied slots (empty slots are simply absent from the
// pipe payload).
func (e *Engine) HandlePipeBuffSlots(names []string, character string, ts time.Time) {
	curr := make(map[string]bool, len(names))
	for _, n := range names {
		if n != "" {
			curr[n] = true
		}
	}
	e.pipeMu.Lock()
	prev := e.prevBuffSet
	e.prevBuffSet = curr
	e.pipeMu.Unlock()

	e.mu.RLock()
	pipeCs := e.pipeCompiled
	e.mu.RUnlock()
	if len(pipeCs) == 0 {
		return
	}
	active := ""
	if e.activeChar != nil {
		active = e.activeChar()
	}
	for _, t := range pipeCs {
		if !triggerAppliesTo(t, active) {
			continue
		}
		cond := t.PipeCondition
		if cond == nil {
			continue
		}
		switch cond.Kind {
		case PipeKindBuffLanded:
			if cond.SpellName == "" {
				continue
			}
			if curr[cond.SpellName] && !prev[cond.SpellName] {
				e.firePipe(t, fmt.Sprintf("buff landed: %s", cond.SpellName), ts)
			}
		case PipeKindBuffFaded:
			if cond.SpellName == "" {
				continue
			}
			if prev[cond.SpellName] && !curr[cond.SpellName] {
				e.firePipe(t, fmt.Sprintf("buff faded: %s", cond.SpellName), ts)
			}
		}
	}
}

// HandlePipeCommand evaluates pipe_command triggers against a /pipe <text>
// envelope. One-shot — no edge state; fires whenever a matching command
// text is seen.
func (e *Engine) HandlePipeCommand(text, character string, ts time.Time) {
	e.mu.RLock()
	pipeCs := e.pipeCompiled
	e.mu.RUnlock()
	if len(pipeCs) == 0 {
		return
	}
	active := ""
	if e.activeChar != nil {
		active = e.activeChar()
	}
	for _, t := range pipeCs {
		if !triggerAppliesTo(t, active) {
			continue
		}
		cond := t.PipeCondition
		if cond == nil || cond.Kind != PipeKindPipeCommand {
			continue
		}
		if cond.Text != "" && cond.Text == text {
			e.firePipe(t, fmt.Sprintf("/pipe %s", text), ts)
		}
	}
}

// HandleStrip evaluates buff_stripped / debuff_stripped triggers against a
// strip reported by the timer engine. kind is "buff" or "debuff"; target is
// the mob a debuff was stripped from. Action text can use {spell}, and for
// debuffs {target} names the mob rather than the current target.
func (e *Engine) HandleStrip(kind, spell, target string, ts time.Time) {
	want := PipeKindBuffStripped
	if kind == "debuff" {
		want = PipeKindDebuffStripped
	}
	e.mu.RLock()
	pipeCs := e.pipeCompiled
	e.mu.RUnlock()
	if len(pipeCs) == 0 {
		return
	}
	active := ""
	if e.activeChar != nil {
		active = e.activeChar()
	}
	extra := map[string]string{"spell": spell}
	line := fmt.Sprintf("%s stripped: %s", kind, spell)
	if want == PipeKindDebuffStripped && target != "" {
		extra["target"], extra["t"] = target, target
		line = fmt.Sprintf("%s stripped: %s off %s", kind, spell, target)
	}
	for _, t := range pipeCs {
		if !triggerAppliesTo(t, active) {
			continue
		}
		cond := t.PipeCondition
		if cond == nil || cond.Kind != want {
			continue
		}
		if cond.SpellName != "" && !strings.EqualFold(cond.SpellName, spell) {
			continue
		}
		e.firePipeWith(t, line, ts, extra)
	}
}

// HandlePipeReset clears edge-detection state. Called when the supervisor
// disconnects so the next session doesn't see spurious "transition" matches
// against stale values from a previous Zeal run.
func (e *Engine) HandlePipeReset() {
	e.pipeMu.Lock()
	e.prevTargetName = ""
	e.hpBelowFired = nil
	e.prevBuffSet = nil
	e.pipeMu.Unlock()
}

// firePipe records a pipe-driven match the same way fire() does for log
// triggers, including timer-sink dispatch when the trigger has a timer
// type. matchedLine is a synthetic human-readable description of the
// trigger condition for the history pane.
func (e *Engine) firePipe(t *Trigger, matchedLine string, firedAt time.Time) {
	e.firePipeWith(t, matchedLine, firedAt, nil)
}

// firePipeWith is firePipe with extra tokens that add to or override the
// built-ins for this one firing.
func (e *Engine) firePipeWith(t *Trigger, matchedLine string, firedAt time.Time, extra map[string]string) {
	// Pipe triggers have no regex captures, but built-in tokens
	// ({c}/{target}) still substitute into action text. Copy-on-write,
	// same as fire().
	builtins := e.builtinTokens("")
	for k, v := range extra {
		builtins[k] = v
	}
	actions := t.Actions
	if len(builtins) > 0 {
		actions = make([]Action, len(t.Actions))
		copy(actions, t.Actions)
		for i := range actions {
			actions[i].Text = substituteCaptures(actions[i].Text, nil, nil, builtins)
		}
	}
	e.dispatchWebhooks(actions)
	event := TriggerFired{
		TriggerID:   t.ID,
		TriggerName: t.Name,
		MatchedLine: matchedLine,
		Actions:     actions,
		FiredAt:     firedAt,
	}
	e.histMu.Lock()
	e.history = append(e.history, event)
	if len(e.history) > historyMaxSize {
		e.history = e.history[len(e.history)-historyMaxSize:]
	}
	e.histMu.Unlock()

	e.hub.Broadcast(ws.Event{Type: WSEventTriggerFired, Data: event})
	slog.Debug("trigger fired (pipe)", "trigger", t.Name, "match", matchedLine)

	if e.sink != nil && t.TimerDurationSecs > 0 && timerCategory(t.TimerType) != "" {
		alertJSON := marshalTimerAlerts(t.TimerAlerts, nil, nil, builtins)
		e.sink.StartExternal(timerKeyFor(t), timerCategory(t.TimerType),
			t.TimerDurationSecs, t.DisplayThresholdSecs, firedAt, alertJSON, t.SpellID, "", t.BarColor, t.Pinned, t.CustomGroupID, false)
	}
	e.startCooldownTimer(t, firedAt)
}

// matchesAny returns true if any of the regexes match s. Used to suppress a
// primary trigger match when one of its ExcludePatterns also matches the
// same line.
func matchesAny(res []*pattern, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// curlyCaptureRe / dollarCaptureRe find capture references in trigger action
// text: {name_or_number} and $number respectively.
var (
	curlyCaptureRe  = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)
	dollarCaptureRe = regexp.MustCompile(`\$(\d+)`)
)

// dotnetNamedGroupRe rewrites .NET-style (?<name>…) named groups — the syntax
// GINA exports use — into Go's (?P<name>…). Lookbehind assertions ((?<= and
// (?<!) don't match the alpha-first capture name so they pass through (RE2
// rejects them either way, but the compile error should name the real issue).
var dotnetNamedGroupRe = regexp.MustCompile(`\(\?<([A-Za-z][A-Za-z0-9_]*)>`)

// patternTokenRe finds brace tokens in a trigger pattern: {C}, {S}/{S1}…,
// {N}/{N1}…, {char}, {self}. Repetition syntax like \d{2} contains no letters
// so it never matches.
var patternTokenRe = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9_]*)\}`)

// normalizePattern expands GINA-style convenience tokens in a trigger pattern
// before regex compilation:
//
//	{c} {char} {self} {C}   the active character's name, quoted literally —
//	                        left untouched (an unmatchable literal) until a
//	                        character is detected; Reload reruns on change
//	{S} {S1}…{S9}           text wildcard → (?P<SN>.+)
//	{N} {N1}…{N9}           number wildcard → (?P<NN>[0-9]+)
//	{groupmember}           one player name → (?P<groupmember>[A-Za-z]+);
//	                        Handle then requires it to be in the active
//	                        character's group when Zeal reports one (see
//	                        passesGroupGate)
//
// and converts .NET (?<name>…) named groups to Go (?P<name>…) syntax so raw
// GINA regexes compile. Unrecognized brace tokens are left as-is (Go treats
// them as literals).
func normalizePattern(pattern, character string) string {
	pattern = dotnetNamedGroupRe.ReplaceAllString(pattern, `(?P<$1>`)
	return patternTokenRe.ReplaceAllStringFunc(pattern, func(tok string) string {
		key := tok[1 : len(tok)-1]
		switch strings.ToLower(key) {
		case "c", "char", "self":
			if character == "" {
				return tok
			}
			return regexp.QuoteMeta(character)
		case groupMemberToken:
			return groupMemberCapture
		}
		up := strings.ToUpper(key)
		if len(up) <= 2 && (up[0] == 'S' || up[0] == 'N') &&
			(len(up) == 1 || (up[1] >= '1' && up[1] <= '9')) {
			if up[0] == 'S' {
				return "(?P<" + up + ">.+)"
			}
			return "(?P<" + up + ">[0-9]+)"
		}
		return tok
	})
}

// substituteCaptures fills regex capture references in template using a matched
// line's submatches (#132) plus engine-provided built-in tokens. Supported:
//
//	{N} / $N        numbered group (0 = the whole matched line)
//	{name}          named group from a (?P<name>...) pattern
//	{S} {S1}…{S9}   GINA-style aliases for groups 1…9 (only when the pattern
//	                doesn't define a named group with that exact name)
//	{c}/{char}/{self}, {target}/{t}   built-ins (case-insensitive) supplied
//	                via builtins — active character and current combat target
//
// A reference that doesn't resolve is left untouched, so literal braces or
// dollar signs in alert text survive unchanged. Explicit capture groups always
// win over built-ins, so a (?P<target>…) group shadows the {target} built-in.
func substituteCaptures(template string, match []string, names []string, builtins map[string]string) string {
	if template == "" || (len(match) == 0 && len(builtins) == 0) {
		return template
	}
	lookup := make(map[string]string, len(match)*2)
	for i, v := range match {
		lookup[strconv.Itoa(i)] = v
		if i < len(names) && names[i] != "" {
			lookup[names[i]] = v
		}
	}
	resolve := func(key string) (string, bool) {
		if v, ok := lookup[key]; ok {
			return v, true
		}
		// GINA-style {S}/{SN} alias → numbered group (bare {S} = group 1).
		if l := len(key); l <= 2 && (key[0] == 'S' || key[0] == 's') {
			n := "1"
			if l == 2 {
				if key[1] < '1' || key[1] > '9' {
					return "", false
				}
				n = key[1:]
			}
			if v, ok := lookup[n]; ok {
				return v, true
			}
			return "", false
		}
		if v, ok := builtins[strings.ToLower(key)]; ok {
			return v, true
		}
		return "", false
	}
	template = curlyCaptureRe.ReplaceAllStringFunc(template, func(tok string) string {
		if v, ok := resolve(tok[1 : len(tok)-1]); ok { // strip { }
			return v
		}
		return tok
	})
	template = dollarCaptureRe.ReplaceAllStringFunc(template, func(tok string) string {
		if v, ok := lookup[tok[1:]]; ok { // strip $
			return v
		}
		return tok
	})
	return template
}

// marshalTimerAlerts resolves capture references ({1}, $1, {name}, {target})
// in each fading-soon threshold's TTSTemplate and overlay-text Text the same
// way substituteCaptures does for action text (#149), then marshals the
// result for the spelltimer sink. {spell} is deliberately left untouched in
// both — the spell name isn't known at fire time and is filled in
// client-side (useTimerAlerts.ts) once the timer carries a resolved
// SpellName. Returns nil when there are no alerts, matching the previous
// zero-value alertJSON behavior.
func marshalTimerAlerts(alerts []TimerAlert, match []string, names []string, builtins map[string]string) json.RawMessage {
	if len(alerts) == 0 {
		return nil
	}
	resolved := make([]TimerAlert, len(alerts))
	copy(resolved, alerts)
	for i := range resolved {
		resolved[i].TTSTemplate = substituteCaptures(resolved[i].TTSTemplate, match, names, builtins)
		resolved[i].Text = substituteCaptures(resolved[i].Text, match, names, builtins)
	}
	buf, err := json.Marshal(resolved)
	if err != nil {
		return nil
	}
	return buf
}

// builtinTokens assembles the implicit substitution values available to every
// action: the active character ({c}/{char}/{self}) and the current combat
// target ({target}/{t}). Empty values are omitted so unresolved tokens stay
// visible in the alert text rather than silently vanishing.
//
// character overrides the live active-character lookup when non-empty — used
// by the Trigger Tester (tester.go) to preview a fire under a character other
// than the one actually logged in. Live callers pass "".
func (e *Engine) builtinTokens(character string) map[string]string {
	b := make(map[string]string, 5)
	if character == "" && e.activeChar != nil {
		character = e.activeChar()
	}
	if character != "" {
		b["c"], b["char"], b["self"] = character, character, character
	}
	if e.currentTarget != nil {
		if t := e.currentTarget(); t != "" {
			b["target"], b["t"] = t, t
		}
	}
	return b
}

// triggerAppliesTo reports whether the trigger should fire for the given
// active character. Empty Characters list = applies to any character (legacy
// safety fallback). Empty active = trigger fires regardless (no character
// detected yet — preserves boot-time behavior).
func triggerAppliesTo(t *Trigger, active string) bool {
	if len(t.Characters) == 0 || active == "" {
		return true
	}
	for _, name := range t.Characters {
		if name == active {
			return true
		}
	}
	return false
}

// GetHistory returns a copy of the recent trigger firing history, newest last.
func (e *Engine) GetHistory() []TriggerFired {
	e.histMu.Lock()
	defer e.histMu.Unlock()
	result := make([]TriggerFired, len(e.history))
	copy(result, e.history)
	return result
}

// ── internal ─────────────────────────────────────────────────────────────────

// firePlan is the fully-resolved outcome of matching one trigger against one
// line, computed by planFire without any side effects (no webhook posts, no
// history append, no WS broadcast, no timer start). applyFire executes a
// plan. Splitting the two lets the Trigger Tester (tester.go) report exactly
// what a fire would do — the rendered action text, the timer it would start,
// which webhook it would post to — without requiring "fire effects" to be
// enabled, and lets it enable them selectively (real timer/overlay/audio,
// but never a real webhook post or history entry — see applyFire's opts).
type firePlan struct {
	trigger     *Trigger
	matchedLine string
	firedAt     time.Time
	actions     []Action // capture-substituted, ready to use as-is
	repeatCount int      // run length inside RepeatResetSecs; 1 = first/no window

	hasTimer      bool
	timerKey      string
	timerCategory string
	timerDuration float64
	timerTarget   string
	timerSpellID  int
	timerAlerts   json.RawMessage
	timerStack    bool
	timerIsSig    bool
}

// planFire resolves a trigger match into a firePlan. match/names are the
// regex submatches and their names from the line that matched, used to
// substitute capture references ({1}, $1, {name}) into the action text
// (#132). extra is the matched ExtraPattern's metadata when an extra (not
// the primary pattern) matched — its non-zero duration/spell-id override the
// trigger's; nil when the primary matched. fc supplies the boss-cast tracker
// used to resolve a signature spell's caster; character overrides the live
// active character (see builtinTokens) for the Trigger Tester's benefit.
func (e *Engine) planFire(fc *fireContext, c compiled, matchedLine string, firedAt time.Time, match []string, names []string, extra *ExtraPattern, character string, caster string) firePlan {
	t := c.trigger

	// Substitute regex captures into the action text on a copy — never mutate
	// the shared trigger. Done for every fire so {1}/{name} in overlay or TTS
	// text resolve to the matched values.
	builtins := e.builtinTokens(character)
	// {repeated}/{count}: matches of this trigger inside its repeat window.
	repeatCount := fc.repeatCount(t)
	rc := strconv.Itoa(repeatCount)
	builtins["repeated"], builtins["count"] = rc, rc
	// When the trigger designates a capture group as its target
	// (TimerTargetCapture), bind {target}/{t} in the action text to that
	// captured value too — not just the grey "on <target>" timer suffix. This
	// lets an alert/TTS message show the entity named on THIS log line (a
	// groupmate's slow victim, a weapon-proc target) that the global
	// combat-target token can't see. Only override when the group actually
	// matched; an unmatched branch (e.g. a self-cast alternation) keeps the
	// global current-target fallback from builtinTokens.
	if t.TimerTargetCapture != "" {
		if tv := resolveTimerTarget(t, match, names); tv != "" {
			builtins["target"], builtins["t"] = tv, tv
		}
	}
	actions := make([]Action, len(t.Actions))
	copy(actions, t.Actions)
	for i := range actions {
		actions[i].Text = substituteCaptures(actions[i].Text, match, names, builtins)
	}

	plan := firePlan{trigger: t, matchedLine: matchedLine, firedAt: firedAt, actions: actions, repeatCount: repeatCount}

	if c.timerKey != "" {
		if durationSecs := resolveTimerDuration(t, extra, match, names); durationSecs > 0 {
			// Prefer the trigger's own capture group; when it has none (a
			// literal boss-name pattern has nothing to capture), fall back to
			// the inferred combat target so the timer still binds to a real
			// mob instead of going out target-less. A target-less detrimental
			// is swept by removeOnKill on ANY kill in the zone/raid (see its
			// doc comment) — without this fallback, an unrelated add or pet
			// dying clears a boss debuff timer that has nothing to do with it.
			//
			// Restricted to detrimental timers only: buff/custom timers with
			// no captured target legitimately mean "self" (a proc or personal
			// cooldown with no name in its log text, e.g. Avatar, Falcon Eye,
			// Cannibalize) and spelltimer's removeOnKill never sweeps a
			// target-less buff/custom timer anyway. Falling back to the combat
			// target here was gluing those self-only timers to whatever mob
			// was last targeted, so they vanished the moment that mob died —
			// reported by suprphrk/HughJeffner 2026-08-07.
			target := resolveTimerTarget(t, match, names)
			// True for a boss-caster trigger (Trigger.BossCasters, see
			// bosscast.go) regardless of how its target below ends up
			// resolved: the row always represents that NPC's own recast
			// cooldown, never a debuff sitting on whatever it's bound to.
			// Drives the NPC Timers tab's "boss cooldown" badge, which needs
			// to read differently from an ordinary "X has this debuff" row
			// even though both key off the same TargetName.
			isSignatureSpell := len(t.BossCasters) > 0
			if target == "" && t.TimerType == TimerTypeDetrimental {
				// Prefer the actual caster (resolved by gateFire from a recent
				// "<boss> begins to cast a spell." line) over the live-target
				// guess: the land text never names the caster, and unlike the
				// current combat target this doesn't break when the player is
				// off-tanking an add or has nothing targeted.
				if isSignatureSpell {
					target = caster
				}
				if target == "" {
					target = builtins["target"]
				}
			}
			// Two bosses' spells can share one land line but recast at
			// different rates; a per-caster duration wins for that caster.
			if isSignatureSpell && target != "" {
				if d := casterDuration(t, target); d > 0 {
					durationSecs = d
				}
			}
			spellID := t.SpellID
			if extra != nil && extra.SpellID > 0 {
				spellID = extra.SpellID
			}
			// TimerStack only ever applies to custom timers — see its doc
			// comment; the API layer already enforces this on write, but the
			// check is repeated here since this is the actual behaviour gate.
			stack := t.TimerStack && t.TimerType == TimerTypeCustom

			plan.hasTimer = true
			plan.timerKey = resolveTimerKey(t, c.timerKey, match, names)
			plan.timerCategory = timerCategory(t.TimerType)
			plan.timerDuration = durationSecs
			plan.timerTarget = target
			plan.timerSpellID = spellID
			plan.timerAlerts = marshalTimerAlerts(t.TimerAlerts, match, names, builtins)
			plan.timerStack = stack
			plan.timerIsSig = isSignatureSpell
		}
	}
	return plan
}

// fireOpts controls which side effects applyFire performs. test is set by
// the Trigger Tester: it still broadcasts the WS event (so the overlay/audio
// can preview a fire) and still starts a real timer via the sink, but skips
// webhook posts, history recording, and the cooldown timer.
type fireOpts struct {
	test bool
}

// applyFire executes a firePlan: dispatches webhooks, records history,
// broadcasts trigger:fired, and starts the timer/cooldown via the sink.
// It reports false when the firing was dropped because a TimerIfIdle timer
// is still running.
func (e *Engine) applyFire(plan firePlan, opts fireOpts) bool {
	t := plan.trigger

	// Encounter timer options start the timer first: an if-idle start the
	// sink refuses (the timer is still running) drops the whole firing, so
	// a repeated opening line doesn't replay its text/TTS either.
	timerStarted := false
	if e.sink != nil && plan.hasTimer && t.usesTimerPolicy() {
		if ps, ok := e.sink.(PolicySink); ok {
			if !ps.StartExternalWithPolicy(t.TimerIfIdle, t.TimerClearOnContextChange, plan.timerKey, plan.timerCategory, plan.timerDuration, t.DisplayThresholdSecs, plan.firedAt, plan.timerAlerts, plan.timerSpellID, plan.timerTarget, t.BarColor, t.Pinned, t.CustomGroupID, plan.timerIsSig) {
				return false
			}
			timerStarted = true
		}
	}

	// Follow-up matches in a repeat run only refresh the on-screen count, so
	// they don't re-post webhooks or add history rows (a 12-mob PBAE would
	// otherwise post 12 times).
	isRepeat := t.RepeatResetSecs > 0 && plan.repeatCount > 1
	if !opts.test && !isRepeat && !e.replaying.Load() {
		e.dispatchWebhooks(plan.actions)
	}

	event := TriggerFired{
		TriggerID:   t.ID,
		TriggerName: t.Name,
		MatchedLine: plan.matchedLine,
		Actions:     plan.actions,
		FiredAt:     plan.firedAt,
		Test:        opts.test,
	}
	if isRepeat {
		event.RepeatCount = plan.repeatCount
	}

	if !opts.test {
		e.histMu.Lock()
		if n := len(e.history); isRepeat && n > 0 && e.history[n-1].TriggerID == t.ID {
			e.history[n-1] = event
		} else {
			e.history = append(e.history, event)
		}
		if len(e.history) > historyMaxSize {
			e.history = e.history[len(e.history)-historyMaxSize:]
		}
		e.histMu.Unlock()
	}

	e.hub.Broadcast(ws.Event{Type: WSEventTriggerFired, Data: event})
	// Verbose diagnostics (enable via Settings → Advanced → Diagnostics): the
	// id + log timestamp let a bug report distinguish "one line matched several
	// triggers" (different ids, same log_ts) from "the same line fired the same
	// trigger more than once" (same id + log_ts = a re-read / duplicate event),
	// which is the root-cause question for the "alert played N times" reports.
	slog.Debug("trigger fired",
		"trigger", t.Name, "id", t.ID, "log_ts", plan.firedAt.Format(time.RFC3339), "line", plan.matchedLine, "test", opts.test)

	if e.sink != nil && plan.hasTimer && !timerStarted {
		e.sink.StartExternal(plan.timerKey, plan.timerCategory, plan.timerDuration, t.DisplayThresholdSecs, plan.firedAt, plan.timerAlerts, plan.timerSpellID, plan.timerTarget, t.BarColor, t.Pinned, t.CustomGroupID, plan.timerIsSig, plan.timerStack)
		if t.TimerRepeat && t.TimerType == TimerTypeCustom && !plan.timerStack {
			if rs, ok := e.sink.(RepeatingSink); ok {
				rs.SetExternalRepeat(plan.timerKey, plan.timerTarget, t.TimerRepeatMax)
			}
		}
	}
	if !opts.test {
		e.startCooldownTimer(t, plan.firedAt)
	}
	return true
}

// SetReplaying marks whether incoming lines come from a log replay session
// rather than the live log. While set, fires skip discord_webhook posts.
// Starting or ending a replay also clears TimerClearOnContextChange timers,
// so an event timer from the live log doesn't carry into the replay or back.
func (e *Engine) SetReplaying(replaying bool) {
	if e.replaying.Swap(replaying) != replaying {
		e.clearContextTimers()
	}
}

// discordWebhookURLRe restricts outbound webhook posts to Discord's own
// incoming-webhook endpoints. Defense in depth: the URL always comes from a
// value the user typed into Settings themselves (never from an imported
// pack — see Action.WebhookID's doc comment), but this still guards against
// a mistyped/malicious URL turning a trigger fire into a request to an
// arbitrary host.
var discordWebhookURLRe = regexp.MustCompile(`^https://(?:discord|discordapp)\.com/api/webhooks/\d+/[\w-]+$`)

func isValidDiscordWebhookURL(url string) bool {
	return discordWebhookURLRe.MatchString(strings.TrimSpace(url))
}

// discordWebhookHTTPClient bounds every webhook POST so a slow or
// unreachable Discord endpoint can never back up log parsing — dispatch
// already runs each post on its own goroutine (see dispatchWebhooks), this
// is the second half of that guarantee.
var discordWebhookHTTPClient = &http.Client{Timeout: 5 * time.Second}

// postDiscordWebhook sends content as a Discord incoming-webhook message.
// Fire-and-forget: errors are logged, never surfaced to the caller — a
// broken webhook must not affect the trigger's other actions (overlay text,
// TTS, etc.) or log parsing.
func postDiscordWebhook(url, content string) {
	if !isValidDiscordWebhookURL(url) {
		slog.Warn("discord webhook action: URL is not a discord.com incoming webhook, skipping")
		return
	}
	if content == "" {
		return
	}
	body, err := json.Marshal(struct {
		Content string `json:"content"`
	}{Content: content})
	if err != nil {
		slog.Warn("discord webhook action: marshal failed", "err", err)
		return
	}
	resp, err := discordWebhookHTTPClient.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		slog.Warn("discord webhook action: post failed", "err", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		slog.Warn("discord webhook action: non-2xx response", "status", resp.StatusCode)
	}
}

// dispatchWebhooks fires any discord_webhook actions in actions (already
// capture-substituted by the caller). Each post runs in its own goroutine so
// a slow/unreachable Discord endpoint never blocks log-line handling, and one
// trigger with several webhook actions doesn't serialize them behind each
// other.
func (e *Engine) dispatchWebhooks(actions []Action) {
	if e.resolveWebhook == nil {
		return
	}
	for _, a := range actions {
		if a.Type != ActionDiscordWebhook || a.WebhookID == "" {
			continue
		}
		url, ok := e.resolveWebhook(a.WebhookID)
		if !ok || url == "" {
			slog.Warn("discord webhook action fired but the referenced webhook no longer exists", "webhook_id", a.WebhookID)
			continue
		}
		content := a.Text
		send := e.sendWebhook
		go send(url, content)
	}
}

// captureTemplate turns a "capture" field value into a substitution template.
// A bare reference ("1", "name") is wrapped in braces as before. A value that
// already contains "{" or "$" is treated as a template and used verbatim, so
// "{2} {3}" or "{S1}: {S2}" builds a multi-group value instead of being
// double-wrapped into "{{2} {3}}" (which left stray outer braces in output).
func captureTemplate(field string) string {
	if strings.ContainsAny(field, "{$") {
		return field
	}
	return "{" + field + "}"
}

// resolveTimerKey returns the spelltimer key for one firing. When the
// trigger sets TimerKeyCapture and that group participated in the match,
// the captured text (typically the spell name) becomes the key so each
// captured value runs its own countdown; otherwise fallback (the cached
// trigger-name key) is used.
func resolveTimerKey(t *Trigger, fallback string, match []string, names []string) string {
	if t.TimerKeyCapture == "" || len(match) == 0 {
		return fallback
	}
	ref := captureTemplate(t.TimerKeyCapture)
	if v := substituteCaptures(ref, match, names, nil); v != ref {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return fallback
}

// resolveTimerTarget returns the target name for one firing — the grey "on
// <target>" suffix the buff/detrimental overlays show. When the trigger sets
// TimerTargetCapture and that group participated in the match, the captured
// text becomes the target; otherwise the target is empty (no suffix). Only
// real capture groups are consulted (no built-ins), so a self-cast branch of
// an alternation that doesn't fill the group yields no target — which is what
// we want, since a buff on yourself shows no "on <name>".
func resolveTimerTarget(t *Trigger, match []string, names []string) string {
	if t.TimerTargetCapture == "" || len(match) == 0 {
		return ""
	}
	ref := captureTemplate(t.TimerTargetCapture)
	if v := substituteCaptures(ref, match, names, nil); v != ref {
		return strings.TrimSpace(v)
	}
	return ""
}

// timerKeyFor returns the spelltimer key for a trigger. Prefers the trigger
// name so user-configured timers are stable across edits of the pattern.
func timerKeyFor(t *Trigger) string {
	if t.Name != "" {
		return t.Name
	}
	return t.ID
}

// cooldownKeyFor returns the spelltimer key used for a trigger's cooldown
// timer — same root as the primary timer with a " CD" suffix so the buff
// overlay shows e.g. "Furious Discipline" and "Furious Discipline CD" side
// by side without colliding.
func cooldownKeyFor(t *Trigger) string {
	return timerKeyFor(t) + " CD"
}

// startCooldownTimer spawns a second timer on the buff overlay tracking the
// trigger's CooldownSecs (recast_time from spells_new). Fires a TTS "ready"
// alert at 1s remaining. No-op when CooldownSecs is 0 or no sink is wired.
// SpellID is intentionally passed as 0 — duration focuses don't apply to
// recast time, so we want the raw CooldownSecs value, not a focused one.
// Discipline spells are the exception: their reuse scales with the caster's
// level server-side, so when the active character's class/level is known the
// computed value replaces CooldownSecs.
func (e *Engine) startCooldownTimer(t *Trigger, firedAt time.Time) {
	if e.sink == nil || t.CooldownSecs <= 0 {
		return
	}
	cooldown := t.CooldownSecs
	if e.activeClassLevel != nil && t.SpellID > 0 {
		if class, level, ok := e.activeClassLevel(); ok {
			if secs, ok := DisciplineReuseSecs(t.SpellID, class, level); ok {
				cooldown = float64(secs)
			}
		}
	}
	// TTS template uses the trigger's own name as a literal (not {spell})
	// because the cooldown timer's spell_name is the suffixed "<Name> CD"
	// key — substituting would say "Furious Discipline CD ready".
	readyAlert := TimerAlert{
		ID:          "cooldown-ready-1s",
		Seconds:     1,
		Type:        TimerAlertTypeTextToSpeech,
		TTSTemplate: t.Name + " ready",
		TTSVolume:   100,
	}
	var alertJSON json.RawMessage
	if buf, err := json.Marshal([]TimerAlert{readyAlert}); err == nil {
		alertJSON = buf
	}
	// CustomGroupID is meaningless here — the cooldown timer always renders on
	// the Buff overlay (hardcoded category "buff"), which has no groups.
	e.sink.StartExternal(cooldownKeyFor(t), "buff", cooldown, 0, firedAt, alertJSON, 0, "", "", t.Pinned, "", false)
}

// timerCategory maps a trigger's TimerType onto a spelltimer category string.
// Kept in string form to avoid depending on the spelltimer package here.
// Empty string = the timer type starts no timer.
func timerCategory(tt TimerType) string {
	switch tt {
	case TimerTypeBuff:
		return "buff"
	case TimerTypeDetrimental:
		return "debuff"
	case TimerTypeCustom:
		return "custom"
	}
	return ""
}

// durationUnitsRe parses "2h30m", "6m40s", "90s", "5m"-style durations.
var durationUnitsRe = regexp.MustCompile(`^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s?)?$`)

// ParseDurationText converts a human duration string captured from a log line
// into seconds. Accepted: plain seconds ("400"), colon notation ("6:40",
// "1:02:03"), and unit notation ("6m40s", "2h", "90s"). Returns 0 when the
// text doesn't parse.
func ParseDurationText(s string) float64 {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if f < 0 {
			return 0
		}
		return f
	}
	if strings.Contains(s, ":") { // MM:SS or HH:MM:SS
		total := 0.0
		for _, p := range strings.Split(s, ":") {
			n, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil || n < 0 {
				return 0
			}
			total = total*60 + n
		}
		return total
	}
	m := durationUnitsRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	atoi := func(v string) float64 {
		if v == "" {
			return 0
		}
		n, _ := strconv.Atoi(v)
		return float64(n)
	}
	return atoi(m[1])*3600 + atoi(m[2])*60 + atoi(m[3])
}

// resolveTimerDuration returns the timer duration for a fire, in priority
// order: the matched extra pattern's per-row override, the text captured by
// TimerDurationCapture when configured and parseable, and finally the
// trigger's fixed TimerDurationSecs.
func resolveTimerDuration(t *Trigger, extra *ExtraPattern, match []string, names []string) float64 {
	if extra != nil && extra.TimerDurationSecs > 0 {
		return extra.TimerDurationSecs
	}
	if t.TimerDurationCapture != "" && len(match) > 0 {
		ref := captureTemplate(t.TimerDurationCapture)
		if v := substituteCaptures(ref, match, names, nil); v != ref {
			if secs := ParseDurationText(v); secs > 0 {
				return secs
			}
		}
	}
	return t.TimerDurationSecs
}

// NewID generates a short random hex identifier suitable for trigger IDs.
func NewID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
