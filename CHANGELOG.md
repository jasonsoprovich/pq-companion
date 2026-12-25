# Changelog

User-facing release notes for PQ Companion. This file is the single source of
truth for the website changelog page and the Discord `#changelog` channel.
The internal commit history lives in git; only changes users would notice
appear here.

Newest first. To add a new release, prepend a new `## vX.Y.Z — YYYY-MM-DD`
section at the top — the `discord-notify` workflow picks up the topmost
section automatically.

## v1.0.13 — 2026-12-24

NPC spells cast on you no longer show up as your own timers, a new character can be added to all your triggers at once, and the macro editor keeps your edits when a save can't go through.

### Highlights
- **Add a character to many triggers** — Bulk Edit on the Triggers page can now add or remove a character across every trigger you select, so setting up a new character takes one step. Triggers that already fire for everyone are left alone, and a trigger's only character can't be removed, since an empty list means everyone.

### Fixes
- **NPC spells on your timers** — when an NPC cast Bond of Death on you, the Necromancer pack could show it as your DoT on that NPC. It now shows as being on you, and **Only show spells I cast** hides it. That setting used to cover only buffs; it now covers DoTs and debuffs cast on you too, such as an NPC's Pyrocruor.
- **DoT timers cleared early** — an NPC's DoT fading from you no longer ends your own timer for the same spell on a mob.
- **Macro editor saves** — the game rewriting other settings in your character's file no longer blocks a save. If your macros themselves changed on disk, your edits stay on screen with a **Load latest, keep my edits** button, instead of the whole grid being replaced by an error. Refresh asks before discarding unsaved edits, and a failed save shows the reason.

## v1.0.12 — 2026-12-23

Trigger alert text and overlay windows can be placed to the exact pixel, without the drift of a drag, and self-only illusions now last their full hour on your timers.

### Highlights
- **Nudge trigger alert text** — the dashed card for positioning trigger alert text has an arrow just outside each edge, so you can move the text one direction without it shifting on the other axis. Each click moves it 1px (10px with Shift), holding an arrow keeps it moving, and the arrow keys work too. The card shows its exact position. This works for the default position in Overlay settings and for each trigger's own Set Position.
- **Exact window positions in Arrange** — under the map on Overlays → Arrange, the window you last clicked shows its X and Y. Type a position and press Enter, or nudge it with the arrow buttons or the arrow keys (1px, 10px with Shift). Dragging on the scaled-down map moves a window several pixels at a time.

### Fixes
- **Self-only illusions** — self-only player illusions now last at least an hour on the buff timer, matching the server. Bard songs, Minor Illusion and Illusion: Tree are excluded, and Permanent Illusion's longer duration still applies.

## v1.0.11 — 2026-12-22

Collapsed chat windows can peek open to a tab and fold back on their own, title-bar tabs work on unlocked windows, overlays no longer creep wider over a session, and the mouse cursor behaves the same across the app.

### Highlights
- **Peek on tab click** — a new option under a chat window's title-bar Tabs settings: while the window is collapsed to its title bar, clicking a tab opens it to that tab, and it folds back once your cursor has been off the window for a few seconds (4 by default, 1–30). Opening it with the arrow keeps it open, and collapsing it yourself ends the peek.

### Fixes
- **Title-bar tabs on unlocked windows** — with Tabs in the title bar on, clicking a tab on an unlocked chat window started a window drag instead of switching tabs. The tabs and the +N menu now take clicks; the empty part of the strip still drags the window.
- **Overlays creeping wider** — at a fractional Windows display scale, fit height, idle collapse and arrange could grow an overlay by a pixel at a time until it reached the screen edge, and save it that way. Overlays now keep the size you gave them.
- **Consistent cursor** — every button and link shows a hand, disabled ones show the not-allowed cursor, and clickable text no longer shows the text cursor or gets highlighted when you click it.

## v1.0.10 — 2026-12-19

Chat window tabs can sit in the title bar, NPC rampage and enrage lines get their own red category, and the detrimental timer no longer picks up other enchanters' mezzes on same-named mobs.

### Highlights
- **Tabs in the title bar** — a new option in a chat window's Tabs settings puts the tabs on the title bar's row, like a web browser, so the window is one row shorter. The tabs stay up when the rest of the title bar fades, and move back below it in Display-only mode.
- **NPC alerts** — rampage, flurry, enrage and berserker frenzy lines have their own **NPC alerts** kind, red like in game, so a window or tab can show them without the rest of combat. Windows that took Misc, where these lines used to land, get it added automatically.
- **Locked title bar passes clicks** — on a locked click-through chat window, only the title bar's buttons, the tabs and item links take the mouse. The rest of the bar passes clicks to the game.

### Fixes
- **Other enchanters' mezzes on your timers** — with "Cast by me", a mez another enchanter landed near you on a mob with the same name as your target (six Rathe Councilmen, say) could start a timer as if it were yours. One cast of yours now counts for one landing.
- **Tab menu on locked windows** — right-clicking a tab on a locked click-through chat window opened its menu, but the menu couldn't be clicked.
- **Snare and root immunity** — the NPC "Immune to Snare" label now reads "Immune to Snare/Root", since the same flag blocks both.

## v1.0.9 — 2026-12-15

Updated for the December 16 Project Quarm patch: the new Plane of Time catch-up loot and the Air and Earth encounter loot show in loot tables and item sources, Coirnav's raid timers follow his longer 25-minute event, and seven click buffs now time out at one hour. Chat window item links no longer stop working partway through a raid, and they stay clickable in click-through mode.

### Highlights
- **December 16 patch loot** — the Plane of Time Phase 1–3 bosses show their new bonus rolls: class catch-up gear (8% in Phase 1, 12% in Phase 2, 15% in Phase 3), 25% themed gear from earlier planes and 25% Elemental armor molds and patterns on select bosses. Also new: the Xegony event minis' and Rathe Councilmen's 25% gear rolls, Avatar of the Elements' guaranteed Essence, Featherwood Bow Staff at 12% in Air, and Blade of War at about 50% from Rallos Zek the Warlord. Peachy D'Vicci's gift boxes now show as quest rewards.
- **One-hour click buffs** — buffs from Twilight Shroud, Koadic's Robe of Heightened Focus, Fervid Gloves of the Warder, Shawl of Eternal Forces, Shrunken Goblin Skull Earring, Dark Cloak of the Sky and Carved Avian Mask now get a one-hour timer when you carry the item.
- **Clickable links in click-through windows** — a locked chat window in click-through mode keeps its item links clickable; everything else still passes through to the game.
- **Dim on hover** — a new per-window switch fades a click-through chat window while your cursor is over it, so EQ's right-click menus and spell bar show through. A slider sets how far it dims.

### Fixes
- **Coirnav timers** — the Plane of Water event clock is now 25 minutes, with its warnings at 20, 22 and 24 minutes, and final-phase reinforcements every 72 seconds. Coirnav Kill Tracker counters you already installed update themselves unless you changed their timing.
- **Hedge Maze and Keeper of Sorrows optional** — the PoP flag tracker no longer requires them for Terris Thule and Saryrn. They count as bonus steps once done.
- **Item links stopped working mid-raid** — in busy raids, chat window item links could switch off for every channel until you zoned. They now keep working.
- **Your own save line** — the line the game prints when you save ("Yourname saved.") no longer gets highlighted and pinned by the Mentions me rule, and it's filed under System. Gear focus emotes (shimmers, sparkles, feels alive with power) are filed under Spells.

## v1.0.8 — 2026-12-14

/con lines in chat windows are colored by level again, like the game, your own DoTs get their own filter, and Zeal's tag messages no longer clutter raid say. Recasting charm on a pet that's still charmed no longer resets its timer.

### Highlights
- **/con colors in chat windows** — /con lines are colored by level like in game: red, yellow, white, dark blue, light blue or green. The NPC's level comes from your Zeal target, or from the database when that NPC always spawns at one level; otherwise the line keeps the Misc color. A new **/con lines** setting under Appearance can also color the faction word ("ready to attack", "kindly") or the whole faction half by standing, or turn it off.
- **Your DoTs** — your own DoT ticks ("a gnoll has taken 48 damage from your Asphyxiate.") have their own kind next to Combat, and the spell's "has worn off" line goes with them, so a window or tab can show just your DoTs. Windows that already took Combat get it added automatically, so nothing disappears.
- **Zeal tags out of raid say** — Zeal's nameplate tag (`ZEALTAG | …`) and map marker messages leave raid and group say for their own **Zeal tags** kind, which you can hide or give its own tab.

### Fixes
- **Recharm reset the charm timer** — casting charm on a pet that was still charmed fails ("This NPC cannot be charmed."), but the detrimental timers and pet overlay restarted the charm countdown anyway. The running timer now keeps its remaining time.
- **Newer Piper voices failed to load** — voices retrained in November for Piper 1.5+ (amy-medium among them) can't be read by the 2023 standalone piper.exe. Settings now says so plainly and explains the two ways to fix it, instead of showing a raw error.

## v1.0.7 — 2026-12-13

PQ Companion can now keep everything in one folder you can copy to another PC: turn on portable mode in the zip download. Chat Windows can show just your own fights, spells or pet, and triggers, overlays and chat windows react to log lines noticeably faster.

### Highlights
- **Portable mode** — the zip download can keep every setting, trigger, overlay layout, history and backup in a `data` folder next to PQ Companion.exe instead of your user profile, so moving to a new PC is just copying the folder. Turn it on in Settings → Advanced → Portable mode (or put an empty `portable.txt` next to the exe). On the first portable launch it offers to copy your current setup over, leaving the originals untouched. Updating stays the same: extract the new zip over the folder. Nothing changes for the installed version or for zip users who don't turn it on.
- **Installed vs portable help** — a new help article compares the two side by side (updates, shortcuts, where data lives, moving PCs, backups) so you can pick the one that suits you.
- **Whose lines a chat window shows** — windows taking combat, spell or pet-chatter lines can now keep yours, your pet's and everyone else's separately, e.g. your own nukes and DoTs without the whole raid's, or your pet's chatter without everyone else's pets.
- **Faster reactions to the log** — the log is read every 100ms instead of every 250ms, chat window lines go out straight away, and storing chat, loot and kills no longer slows the line pipeline during busy raids on Windows.
- **Item Info shows if you can use it** — like Zeal's item window, the Classes and Races lines turn green when your current character can use the item and red when it can't.

### Fixes
- **Casting chatter in Misc** — other players' interrupts, recovered concentration, cut-off songs, exceptional heals, glowing clickies and the bard piercing-blast emote landed in Misc and flooded windows that showed it. They're now filed under Spells.
- **Trigger alerts lined up on the left** — with no alignment set, a burst of alerts in the middle of the screen lined up on their left edges. They're centered again, as before. Alignments you've set behave as they did.

## v1.0.6 — 2026-12-12

Bard instruments now show their modifier, and the item search can find and rank them by it. Text-to-speech gets a Pronunciations list so voices say EQ names the way you want, and the Plane of Time B Shadow bosses show up on the NPC overlay again.

### Highlights
- **Instrument modifiers on items** — instruments and other bard gear show their modifier, e.g. **Stringed +240% (3.4x)**, on item pages, item hover cards and the Item Info overlay.
- **Find gear by instrument mod** — a new **Instrument Mod** filter on the Items page (any instrument, or Wind, Stringed, Brass, Percussion, Singing, All Instruments) sorts results strongest first and shows each item's mod in the list. All Instruments items such as the bard epic appear under every type.
- **Pronunciations for spoken alerts** — Settings → Audio → Pronunciations rewrites words before any alert is spoken, on every voice including Piper and Kokoro (e.g. "Vex Thal" → "Vecks Thall"). Whole words only, case doesn't matter, and a blank "Spoken as" skips the word. Test a line hears a whole sentence with your list applied, and Edit as text lets you paste or share a list as `text = spoken as` lines.

### Fixes
- **Plane of Time B Shadow bosses showed no NPC info** — when a raid has already killed a boss, the encounter respawns it as a loot-free "Shadow of …" copy, and the NPC overlay showed "No NPC database record". These now show the original boss's stats and abilities, and the Loot view says the Shadow drops nothing.

## v1.0.5 — 2026-12-10

Back and forward now work like a browser: Alt+← / Alt+→ and your mouse's side buttons, and going back returns to the page the way you left it. Logs can also archive and trim themselves once EverQuest is closed, and a new Cure Alerts trigger pack tells you when a cure has fully landed.

### Highlights
- **Browser-style back/forward** — Alt+← and Alt+→ (and the back/forward buttons on a mouse) move through the pages you've visited.
- **Back returns things as you left them** — going back restores the tab you had open on an item, NPC or zone, and the recipes, ingredient drill-downs and Tradeskill Leveling rows you had expanded. The Recipes page keeps its search and filters, and each recipe you open is its own Back step. Tradeskill Leveling keeps your skill range and Maelin toggle.
- **Crafted items open on their recipe** — when only one recipe makes an item (elemental and ornate mold armor, for example), its Tradeskills tab shows that recipe already expanded.
- **Automatic log trimming** — a new option in Settings → Logs archives and trims any character log that passes your "flag log files larger than" size, using your keep setting. It's off by default, only runs while EverQuest is closed, and trims each log at most once a day.
- **Cure Alerts trigger pack** — alerts when the server confirms your target was fully cured ("Your target has been cured." only appears once a cure removes the whole debuff, so partial cures stay quiet), plus out-of-range and no-target alerts for cure spam.

### Fixes
- **Charm Pet Finder picked the wrong charm** — a level 65 enchanter landed on Dictate because the default was chosen before your character loaded. It now picks the right charm for your level, and remembers Hide summoners, Level-safe only and your spell choice between visits.

## v1.0.4 — 2026-12-07

Item links in Chat Windows are now clickable with Zeal and open the item in the Item Info overlay. Chat windows also get an abbreviated mode and a Copy /tell option, and built-in kill counter callouts stay quiet unless you're using the Kill Counters overlay.

### Highlights
- **Clickable item links in chat** — with Zeal running, item links in Chat Windows show as links (loot messages, guild, raid, channels, tells). Clicking one shows the item in the Item Info overlay without pulling focus from the game. The link is exact (the item id comes from Zeal), so items with the same name never get mixed up. Without Zeal, item names stay plain text. Each window has an **Item links** switch to turn them off.
- **Copy item link on click** — an optional per-window setting (off by default): clicking a link also copies the in-game link, ready to paste into chat with Ctrl+V (Zeal). Right-click a linked line for Show item and Copy item link.
- **Copy an item's link from Item Info** — a new header button copies the shown item's in-game link to paste into a tell or chat.
- **Abbreviated chat** — a per-window option shows "Xues: 53 cleric lfg" instead of "Xues tells the guild, '53 cleric lfg'", like Zeal's abbreviated chat. Rules still match the full line.
- **Copy /tell Name** — right-click a chat line to copy "/tell Name " for a quick reply.
- **Raid Readiness class colors** — the class counters use the same class colors as the DPS meter.

### Fixes
- **Kill counter callouts for people not using them** — built-in event counters (the Plane of Earth rings) called out milestones on the Trigger Alerts overlay for everyone in the zone, even with the raid packs off and the Kill Counters overlay closed. They now only call out while the Kill Counters overlay is open. The new Milestone alerts setting on the Kill Tracker page can make them always or never call out instead. Counters you made yourself still alert as you set them.
- **Zeal abbreviated chat in the log** — with Zeal set to write abbreviated chat to the log ("[G] [Xues]: msg"), chat history, chat windows, triggers and the roll tracker missed those lines. They're read correctly now, including one-line /random results.
- **Pinned alerts overlapping** — trigger alerts pinned to the same spot (say, a double backstab) drew on top of each other. They now stack there, newest on top.
- **Pet buff timers dropped** — with Zeal connected and Cast by me on, a pet buff like Burnout lost its timer when you had a mob targeted. Pet buffs now track whoever is targeted.
- **Hard to click overlay buttons with fade on** — the title bar could fade out under a resting cursor, so clicks on its buttons (like the chat window's trash can) went nowhere while the cursor still showed a hand. Buttons stay clickable while the cursor is over them.
- **"Mute the More tab" only when it can matter** — the option now shows only when your tabs leave lines for the More tab, with clearer wording.
- **Item Info clear button** — uses the same trash icon as the other overlays.
- **Black screen on the Overlays tab** — a custom overlay saved with no rules blanked the main window. Fixed, and any page that hits an error now shows the error instead of a black window.

## v1.0.3 — 2026-12-01

Chat Windows get tabs you build yourself, with other log lines split into System, Combat, Spells and Loot. Built-in Plane of Earth kill counters run on their own, gear upgrades show on loot and item pages, and Raid Readiness opens on a raid composition summary.

### Highlights
- **Custom chat tabs** — put several channels in one tab (say, guild, group and tells together in a "Social" tab) and keep Guild in its own tab as well; a line shows in every tab that has its channel. Customize tabs in the window's Appearance settings to rename, recolor and drag them into any order. Lines no tab takes land in a "More" tab, so nothing goes missing.
- **Other log lines, sorted** — instead of one "Other" bucket, pick System (zoning, MOTDs, camping, experience), Combat, Spells, Loot or Misc. Each kind gets its own color (MOTDs and the guild MOTD in yellow, like in game) and can have its own tab, so you can shrink the game's chat window to its input box.
- **Mute any tab** — right-click a tab to turn off its glow and unread count (handy for a combat tab you rarely look at). Muted tabs show a bell-off icon.
- **All chat in tabs preset** — a new starter chat window with Social, Guild, Channels and a muted Combat tab.
- **Built-in kill counters run themselves** — the Plane of Earth ring counters no longer need installing. Each one appears only while its event is under way in your zone, and can be switched off on the Kill Tracker page. Mud, Vine and Dust Ring join Stone Ring, synced from the rings' wave announcements, and every ring resets when it's completed as well as when it fails.
- **Gear upgrade badges everywhere** — the green "▲ +90 Range" pill now marks upgrades on an NPC's Loot tab and in Items search, and item pages say whether an item is an upgrade for your character.
- **Raid Readiness summary** — the overlay now opens on a raid composition view: member count, a count per class, and the classes nobody covers (warrior, cleric, shaman and enchanter in red). The encounter check is one setting away.

### Fixes
- **Locked overlays unreachable** — on Windows, a locked overlay could become permanently click-through once the cursor left its title bar, lock button included. Locked overlays now stay reachable.
- **AE mez on identical adds** — mezzing a pack of same-named mobs showed the timer for a second, then it vanished at the first break. The row now stays until the last one breaks, with a count (x3).
- **Selo's fade fired a cure alert** — "You slow down." is also the Forlorn Deeds landing line, so Selo's wearing off set off the raid cure alert. The alert now needs the boss to have just started casting.
- **DPS meter folding mid-event** — in the last-N-fights view the meter collapsed between waves. It stays open whenever it has fights to show.
- **Kill counter resets** — reset and delete ask with the app's own dialog, and the overlay's reset button asks for a second click.
- **Overlay settings table** — the per-overlay settings no longer run past the drawer's edge.
- **Collapsed windows** — a folded window no longer shows a squeezed scrollbar under its title bar.

## v1.0.2 — 2026-11-28

Timer overlays can shrink to fit their rows, the 3D map gets a centre-on-me button, and the Dressing Room can turn textures upside down again for screenshots.

### Highlights
- **Fit height to rows** — a new per-window option for the Buffs, Detrimental, Filtered Timers and Custom Timers windows. The window shrinks to its rows and grows back as more land, never past the height you gave it. Drag the bottom edge to set a new cap. With Stack from bottom, the window grows upward and keeps its bottom edge, so the newest row stays put.
- **Centre on me in 3D** — after zooming, panning or flying, the reticle above the compass (or C with the map focused) snaps the camera back to you, keeping its angle and distance.
- **Upside-down Dressing Room** — by popular request, an Upright / Upside down toggle flips the model's textures for goofy screenshots. It works with stock and custom texture packs.

### Fixes
- **Upside-down textures** — stock (non-HD) character textures were drawn upside down in the Dressing Room, as were some bitmap zone textures on the 3D map. They're the right way up now (unless you ask otherwise).
- **2D map controls** — the compass and centre button now sit bottom-right, as in 3D.
- **Collapsed title bars** — a window folded by Collapse when idle now fades with the rest under Fade when inactive, instead of leaving an empty bar on screen.
- **Fitted windows stacked from the top** — a short drag of the bottom edge no longer moves the window's top edge.

## v1.0.1 — 2026-11-27

Hotfix for v1.0.0: raid trigger packs install, update and remove again, a failed update check no longer covers the app in error text, and CH Chain lanes no longer pause on landing.

### Fixes
- **Raid packs did nothing** — turning on a Raid: pack, reviewing its updates or removing it failed silently, whether or not you had the older raid triggers. All of these work now.
- **"40 updates" on Raid: Scripted Event Timers** — after upgrading, the renamed Raid Event Timers pack listed every trigger as changed when only the pack's name had. The phantom update is gone, and triggers you customized are untouched.
- **Error text covering the app** — when GitHub was slow to answer the update check, the banner at the bottom filled the window with the raw response, hiding the app and its own close button. It now shows one short line you can retry or dismiss.
- **CH Chain lanes paused on landing** — each block stopped for up to a second at the name badge before sliding on. Blocks now slide under the badge on time; only a possible miss stops there, in red.

## v1.0.0 — 2026-11-26

PQ Companion 1.0. Overlays get a new home: the Overlays hub, with named layouts, stacking, hotkeys, an Arrange view of your monitors, filtered Chat Windows and Custom Overlays you build yourself. All overlays now share one process and use far less memory. Twelve raid trigger packs curated with Xanax <Former Glory> cover every raid from Nagafen to Quarm. The app also adds a built-in help center with guided tours, 3D character models with a dressing room, an HPS meter, raid nights in Raid Replay, and a Gear Upgrades overlay.

### Highlights
- **Overlays hub** — one page for every overlay: a Library of overlay cards, settings for each, and an actions menu. Save named layouts, and have a layout switch in on its own when a linked character logs in. Global hotkeys show or hide all overlays, toggle a single overlay, switch layouts or enter position mode, and Hide All hides overlays without closing them.
- **Stack and arrange overlays** — drag one overlay onto another to stack them as tabs in one window. The Arrange tab shows a to-scale map of your monitors, where you can move, stack and unstack overlays. Overlays can collapse to their title bar when idle. A setup wizard after first launch places a starter set and ends on Arrange.
- **Chat Windows** — filtered chat overlays: pick the channels and lines you want, split them into tabs with unread alerts, give each tell conversation its own tab, color your own lines, and set the font size in pixels.
- **Custom Overlays** — build your own overlay from widgets (fields, tables, feeds, counters and countdowns) driven by log lines, with a simple pattern mode, templates such as a DKP bid tracker, a live preview and test lines. Share an overlay as JSON for others to import.
- **Raid trigger packs, curated with Xanax <Former Glory>** — twelve "Raid:" packs from Classic & Planar through Kunark, Velious, Luclin, the PoP tiers, the elemental planes and Plane of Time. Each has boss breath and spell recast timers that bind to the boss casting them, cure alerts for curable debuffs on you, Death Touch timers, event clocks and phase callouts. /tell <boss> x shows a boss's level, resists, abilities and spells. They sit under a new Raid Packs header with Raid: Scripted Event Timers (formerly Raid Event Timers), which existing installs move to automatically.
- **Help center and guided tours** — every page has a help drawer, Ctrl+K finds pages, settings and help articles, and short tours walk through Triggers, timer settings, CH Chain, Settings and the Overlays hub. A Getting Started checklist tracks first steps. Each tour and pill closes with one click.
- **Easier triggers** — New Trigger opens a template picker, and patterns can be written in plain text ("{name} tells you, '{msg}'") instead of regex. The editor is split into sections, and the Packs tab marks packs with pending updates.
- **Feature health** — one Settings section checks everything the app reads (your EverQuest folder, log file and logging, Zeal and its live data and exports) and links to the fix for anything missing. A Zeal settings checklist shows which Zeal options PQ Companion needs and whether they're on.
- **3D character models** — players and NPCs drawn from your EverQuest client: a dressing room to try on gear, illusions and looks (face, hair, beard, eyes), models on item and NPC pages, and raiders on the 3D Live Map drawn as Zeal sees them, with NPC models standing on their spawn points and your pet shown on the map.
- **HPS in the DPS meter** — a DPS | HPS toggle shows your own healing alongside damage.
- **Raid nights in Raid Replay** — sessions group into raid nights, with a join/leave log and a per-raider summary.
- **Gear Upgrades overlay** — shows the upgrades that drop in your current zone, and can narrow to the current target's loot. The Gear Upgrade Finder also scores the new PoP item stats and rogue backstab, lists wanted-focus items separately, and compares foci by what they cover, not just their percent.
- **PoP armor molds** — item pages, the NPC overlay's loot tab and the Item Info overlay show what a mold makes for each class, and mold-crafted armor names the mold behind it.
- **Zone access** — flag-gated zone pages show the flags and level-based access PoP needs.
- **Faction standing estimates** — the Faction Tracker estimates your standing from cap messages and /con, and can backfill from old logs.
- **Bag value** — each bag shows its combined vendor value and an estimated merchant payout.
- **Rogue backstab popup** and a **{groupmember}** token, which limits Group Member Died to your actual group when Zeal is connected.
- **CH Chain lanes view** — an optional lanes layout for following several healers at once.
- **Sidebar** — regrouped into Live, History, Character, and Progress & Goals. Edit it in place, and right-click a page to favorite or hide it. Green dots point to new features.
- **Wildcards** — * and ? work in every search box.
- **Zeal 1.5.2** — detrimental timers key to the exact mob through Zeal's spell actions, PoP flags read from Zeal's export, and the newest item stats are captured from Zeal's character export.

### Fixes
- **Memory use** — overlay windows now share one process, pause while hidden and close after 30 minutes hidden. The 3D Live Map no longer keeps every zone you've visited in memory.
- **Boss timers on the wrong mob** — boss spell timers now bind to the boss that cast the spell, and see titled bosses with a comma in their name, like "Ralthazor, Champion of Marr".
- **Others' group recourses as timers** — other players' group recourses stay out of your buff timers, and a new "Only show spells I cast" option limits timers to your own casts.
- **Same-named NPCs on the overlay** — the NPC overlay picks the right version of a same-named mob by its spawn point, when Zeal is connected.
- **Setup without logs yet** — the setup wizard accepts an EverQuest folder with no log files yet, no longer asks for a class, and detects /log while you're logged in.
- **Spellbook columns** — Level and Mana line up on spells you haven't learned.
- **Closing an overlay while it opens** — closing an overlay now cancels a pending open instead of letting it reappear.

## v0.33.5 — 2026-11-22

Support for the November 23 server patch: the new PoP item stats show on items and in Character Info, and the PoP flag tracker follows the patch's new rules for Plane of Fire, Bertoxxulous and the Quintessence of Elements. Also fixes key-ring steps that let tiers look finished, a duplicate ROOT BROKE alert, and Instill breaks that also said MEZ BROKE.

### Highlights
- **New PoP item stats** — the patch added Accuracy, Avoidance, Strikethrough, Stun Resist, Combat Effects, Spell Shield, Shielding and Damage Shield to 63 PoP raid and Plane of Time items. They show on item pages, hover cards, the compare table and the Item Info overlay (with a new "PoP item stats" toggle), each with a short note on what it does.
- **PoP item stat totals in Character Info** — your worn gear's PoP stats are added up against their caps, with any over-cap amount shown, like Flowing Thought. Item Avoidance also counts toward how often mobs hit you.
- **Patch updates to the game data** — elemental drum and lute drops on Plane of Earth and Water NPCs, Bo Staff of Transcendence now magic, Shroud of Eternity's Regeneration worn effect, and Plane of Earth traps that see through improved hide.

### Fixes
- **PoP flags under the new rules** — Plane of Fire credit no longer needs the five Sol Ro minis, and Bertoxxulous credit no longer needs Carpryn's Lower Crypt key, matching the server. Carrying the Quintessence of Elements to Maelin, Muon or the Time machine now marks all your earlier planar progression done.
- **Tiers looked finished before the key-ring step** — Tier 3 and the Tower of Solusek Ro card showed complete before the floor-door jump into Plane of Fire. They now stay in progress and name the step left.
- **ROOT BROKE showing twice** — with two Root Broke triggers installed, the alert appeared twice on screen. Identical alerts for the same line now show once.
- **Instill breaks said MEZ BROKE** — Enchanter packs installed before June still counted Instill (a root) as a mez. Existing installs are corrected automatically.
- **Duplicate slow timers on the Detrimental overlay** — triggers that start at the cast line, like Swarming Death, no longer leave a second timer next to the one from the land.
- **Charm timer after a failed cast** — a charm that fails no longer leaves a timer behind.
- **Slow stuck on the pet card** — a pack slow timer, like the Slows pack's shaman slow, now clears from the pet card once /pet health stops listing it.
- **Live Buffs after logging out** — Character Info keeps your last Zeal buff window, marked "last seen in game", instead of switching to a different list.
- **Pack update dot that wouldn't clear** — a pack no longer shows as updated when its only difference is triggers you deleted.
- **Portable copies and updates** — the portable zip now shows "update available" with a Download zip link, instead of "Update failed".
- **Quest text links** — inline quest links, like Grimror's new hail, now show as [stuffs] instead of running words together.

## v0.33.4 — 2026-11-19

Fixes for Live Buffs missing buffs other players cast on you, Enrage Soon warnings that repeated every second on a dead target, discipline cooldowns that vanished as soon as the disc landed, and debuffs from other players that never got a timer. Also fixes several Gear Upgrade Finder scores and same-named raid mobs on the NPC overlay.

### Fixes
- **Live Buffs missed buffs others cast on you** — Character Info's Live Buffs (and its HP total) only listed buffs the log could name. Buffs that share their message with another spell, like Hand of Virtue, Focus of the Seventh and Brell's, were left out when someone else cast them, so a raid-buffed character showed far less HP than in game. With Zeal connected, the list now mirrors your actual buff window.
- **Illusion timers stayed after clicking the illusion off** — when the log can't tell which illusion you got, its timer is just called "Illusion". It now ends when the illusion leaves your buff window, and keeps the right time while it's up (Zeal needed).
- **Enrage Soon repeating on a dead target** — leaving a dead mob targeted fired target-HP triggers like Enrage Soon on every update, hundreds of times a night. Each trigger now warns once as a mob drops below the threshold, doesn't warn again when you re-target the same mob, and never fires at 0%.
- **Discipline cooldowns vanished on land** — a pack's reuse timer (e.g. "Duelist Discipline CD") disappeared the moment the discipline landed, and the discipline's own timer used the wrong length (Duelist showed 30s instead of 12s). Both now behave.
- **Other players' Tash and Ro debuffs had no timer** — with timers set to Anyone, debuffs whose message is shared across a spell line (the Tash line, Ro's line) were skipped. When every rank lasts the same, they're now timed. Lines whose ranks last differently, like Malo, still need your own cast.
- **Charm pet window showed debuffs twice** — a Tash on your charmed pet could show twice when a same-named mob was nearby. The pet window now only shows timers on your actual pet.
- **Same-named NPCs on the overlay** — where the overlay can't tell two versions of a mob apart, it now labels each by what sets them apart, like mezzable vs mez immune (the Rathe Council in Plane of Earth B). After one of Vex Thal's twin blobs dies and is looted, the other now shows only its own loot.
- **Debuff timers left running after a death** — fast casts, tabbing to a same-named mob mid-cast, and spells landing just before a kill could leave a detrimental timer running after its mob died. These now clear.
- **Debuff timers on loose mounts** — a mount that glitches free of its rider no longer gets debuff timers.
- **Invisible mobs missing from the NPC overlay** — mobs drawn invisible, like "a conjured automoton" in the Tower of Solusek Ro, showed "No NPC database record". They now show, while raid bosses' untargetable decoys stay hidden.
- **Gear Upgrade Finder fixes** — items in bags or the bank no longer count as worn, so a haste item in your bank stops real haste upgrades scoring 0. For characters over a stat cap, items that shed over-cap stats are no longer buried. Plane of Time class armor no longer shows with Show PoP gear off, and quest-combine gear (like Rosrak's Sleeves of the Primal) no longer hides with Hide crafted on.
- **Hide All missed Discord Voice** — Hide All now hides the Discord Voice overlay too.

## v0.33.3 — 2026-11-16

Fixes for mez timers that never appeared, a trigger test that could blank the app, kills and charm pets listed in the wrong zone, and alerts that turned your other sounds down on Windows. Also includes PoP flag detection from hail lines and a few overlay and map tweaks.

### Highlights
- **Turn the 3D map north up** — click the compass in the 3D view to point north up again.

### Fixes
- **Mez timers missing in "triggers only" mode** — with timer tracking set to triggers only, Mesmerize, Mesmerization and Dazzle triggers fired their alerts but never showed a timer, for both your own triggers and the Enchanter pack's Mez trigger. These timers wait for the spell to land, and in this mode that land was skipped. They now appear as expected, and Custom-type timers for these spells start right away.
- **Trigger test blanked the whole app** — testing a trigger against a line that matched nothing turned the app window black (triggers and overlays kept running). A no-match test now just says "No match."
- **Kills recorded in the wrong zone** — after switching characters, the Kill Tracker kept stamping kills with the previous character's zone (for example Lower Guk kills listed as Plane of Knowledge) until you next zoned. It now picks up the new character's zone straight away. Zone-limited kill counters get the same fix.
- **Charm Pet Finder listed other zones' mobs** — filtering by zone could include NPCs from a different zone (Western Wastes showed Plane of Tactics' War Boars). Only mobs that actually spawn in the zone are listed now.
- **Alerts turned your other sounds down** — choosing the "Communications" output device for alerts made Windows lower every other app's volume each time an alert played. That choice now plays through your default device.
- **PoP flags missed when a boss death isn't logged** — raid bosses like the Keeper, Saryrn and Mithaniel often die without a "has been slain" line reaching your log. The flag tracker now also detects these flags from the hail that grants them, and from Seer Mal Nae`Shi's "unlock memories" text.
- **Pet overlay charm timer squished** — as more pet buffs landed, the charm bar shrank to a sliver. It now keeps its size and the buff list scrolls.
- **Gear upgrade scores on the NPC overlay pop-out** — the pop-out's loot tab now shows upgrade scores like the in-app NPC panel does.
- **3D map hid hilly caverns** — Top and Chase views cut the zone at a fixed height above you, which hid rising ground in zones like Plane of Torment and Plane of Tranquility. The cut now sits just under the ceiling above you, and there's no cut at all under open sky.
- **Darker overlay dropdowns** — the Rolls and Buffs-by-spell overlays' header dropdowns no longer show as dark blocks on a see-through window.
- **Item Info overlay easier to find** — it's now listed (greyed out, with a "Needs Zeal 1.5.0+" hint) in Manage overlays before Zeal reports an item, instead of being missing.

## v0.33.2 — 2026-11-08

A fix for the DPS meter reading far too low in Raid mode when soloing mobs whose names have no "a" or "an", with the same fix for the threat meters.

### Fixes
- **Raid-mode DPS far too low when soloing** — Mobs whose names have no "a" or "an" (like froglok krup shaman) are written in lowercase mid-sentence but capitalised when a line starts with them ("Froglok krup shaman hits YOU"). The app treated the two spellings as separate fights. The leftover one held only the hits you took and kept running from one pull to the next, so in Raid mode the live meter's fight length stretched across the whole chain and DPS showed a fraction of the real number. Combat History and Personal mode weren't affected. Both spellings now count as one fight.
- **Threat meters split the same mobs** — the Threat Meter and Raid Threat could show such a mob twice, keep its hate showing after it died, miss it as your Zeal target, or lose a taunt's hate jump. They now treat both spellings as one mob too.

## v0.33.1 — 2026-11-06

A fix for deaths going unrecorded on Project Quarm, which kept the new Death Recap and several other death-driven features from working.

### Fixes
- **Most deaths weren't recognised** — Project Quarm writes "You have been slain by X!", but the app only recognised that line ending in a period, so only the rarer "You died." was caught. Every death now counts: Death Recap and the Combat Log death list record it, your buff timers clear (the server strips them when you die), the Threat Meter resets your hate, the NPC overlay drops the target, and Raid Replay marks your death on the timeline.

## v0.33.0 — 2026-11-06

The maps go 3D, with the zone's own textures, objects and doors. The Live Map overlay becomes a full live map with your raid and target on it. Raid Replay plays a raid night back on the zone map. Also new: a Pet overlay, an Item Info overlay, death recaps, per-file history for your EQ settings files, and buff timers synced to Zeal's tick counts. Fixes cover finishing-blow hits in parses, bard song timers, phantom timers and Zek fight readings.

### Highlights
- **3D maps** — a 2D/3D switch on the Maps page, Live Map, NPC spawn map and Raid Replay. The 3D view draws the zone from your own EQ client files with its textures, trees, buildings, furniture, animated objects and doors. View options cover textured, height or plain style, see-through walls, hiding ceilings, cutting away the levels above you in stacked zones like Bastion of Thunder, and a "Slice from top" height slider. Cameras include Top, Chase and free-fly, plus Fit group.
- **Live raid and target on the map** — with Zeal, the Live Map shows every raider in your zone (coloured by group or class), your group on top, and a dashed line to your target with its aggro ring. Heading-up mode turns the 2D map so the way you face is up, with a compass. Your arrow now moves smoothly instead of stepping.
- **Aggro rings and respawn dots** — new zone map layers. Aggro rings are con-coloured to your level, mark mobs that see invisible, and dash greens that won't attack on sight. Respawn dots show each spawn point as on cooldown, up soon, popped or unknown. Respawn timers and zone kill counters now follow the zone copy you're in (from `dbg.txt`).
- **Live Map overlay** — the map overlay now draws everything the Live Map page does, in 2D or 3D, with a toggle row while it's unlocked (also in Settings → Maps). Layers you turn on in the Live Map show on the overlay too. Map toggles are now kept across restarts.
- **Raid Replay** — Parsing → Raid Replay records raider positions while Zeal sends raid frames, then plays the night back on the zone map. It has a scrubber marked with kills, deaths, CH calls, enrages, rampages, shouts and loot, a groups panel, and your target line. Recording controls and retention are in Settings → Logs.
- **Pet overlay** — now open to everyone (no developer flag). It shows your charmed or summoned pet's stats, buffs and debuffs, charm time left, live pet DPS, and alerts for charm break, low HP and missing buffs. Charm timers now work without the Enchanter pack.
- **Item Info overlay** — open an item's display window in game and the overlay shows that item: key stats and effects, which of your characters hold it, its gear-upgrade score, tradeskill uses, quests, vendors and drops, with sources in your current zone listed first. Its own Settings tab picks what shows on the dashboard and the pop-out, and the pop-out can open by itself when you click an item. It needs Zeal 1.5 (see below) and appears in the Overlays list the first time Zeal reports an item.
- **Death recap** — every death records the 20 seconds before it: hits taken, heals and CHs received, the biggest hit, the killer and the time since the last CH. You can browse recaps by night or see them on an overlay.
- **Backup & Restore page** — the EQ Config Backups tab is now Backup & Restore. Each character's settings files (spellsets, bandolier, hotkeys and macros, UI layout, bazaar, plus eqclient/zeal/quarmclient.ini) keep their last 30 versions. You can preview and restore any version on its own. A restore first saves the current file as a version, so it can be undone.
- **Buff timers synced to Zeal** — your own buff timers snap to Zeal's remaining-tick counts, which fixes durations of buffs cast by others. Fades now line up with your server tick.
- **Smarter NPC overlay** — a live /con border (red for scowls, amber for threatening). Timers are matched to the exact spawn, so two same-named mobs no longer share debuffs. A strip of the target's debuff icons shows with time left, and a Clear button handles leash and evade resets. The card dims with a "Zeal stale" badge when Zeal stops confirming the target. The Filtered Timers "Target debuffs" view is spawn-aware too.
- **Trigger additions** — target HP triggers can filter by mob name or by a special ability the mob has. A new "Enrage Soon" raid alert uses this. New buff-stripped and debuff-stripped conditions can call out dispels. Imported GINA/EQLogParser patterns that use lookarounds or backreferences now run instead of being imported disabled.
- **Measured regen** — Character Info shows the HP and mana regen per tick actually seen in game (needs Zeal) next to the computed values.
- **Upgrade scores on loot** — the NPC overlay's loot list and the Item Info card show the gear-upgrade score for your active character.
- **Open source** — the source code is now MIT-licensed. Game data, map geometry and EverQuest artwork keep their owners' terms.
- **Some features need Zeal 1.5** — the Item Info overlay, telling a magician's four elementals apart on the Pet overlay, telling same-named NPCs apart by their look, and catching deaths your log doesn't show (for kill counts and clearing timers) use pipe data added in the Zeal v1.5.0-alpha0 test build (https://github.com/CoastalRedwood/Zeal/releases/tag/v1.5.0-alpha0). They switch on by themselves when you run that alpha, or the official Zeal 1.5 release once it's out. There's nothing to change in PQ Companion.

### Fixes
- **Finishing blows inflated DPS** — instant-kill specials (finishing blow, slay, assassinate) log about 32,000 damage, and one could double a player's total. They now count as finishing blows in the row tooltip. They're also left out of the threat meter.
- **Other players' ranged hits** — shots, fires and flings from other players now count on the meter.
- **Bard song timers ended a tick early** — song-window buffs fade one tick after their duration, and pack song timers now default to 24 s. Existing timers are rescaled automatically.
- **Phantom Tashanian timer** — casting Howl of Tashan no longer adds a second Tashanian timer.
- **Pet timers and DPS** — a same-named mob dying no longer wipes your charm pet's buffs. Pet DPS shows even when you dealt no damage yourself. The Staff of the Serpent's haste on a pet or groupmate now gets a timer.
- **Zek fights and PoP flags** — the upstairs Rallos Zek fight showed 9,036 HP from an untargetable shell. It now shows the real script-spawned NPC, and the same applies to Jeplak, Foreman Gworknop and Emperor Ssraeshza. Hailing the Vallon, Tallon and Rallos Planar Projections now ticks off their flags. Kill-based Zek flags are dropped, because the kill messages were wrong. Locked flag steps now explain what they need and where to start.
- **CH metronome after a dropout** — when a cleric stops calling, the metronome now follows the compressed chain instead of cueing everyone a beat late (#151).
- **"Illusioned" tags on /con readings** — stale illusion timers no longer tag readings; only live Zeal buff slots do.
- **Triggers** — trigger pack import could hang (#166), and pipe triggers can now be saved without a regex pattern.
- **Wishlist leaked across characters** — switching characters no longer carries over wishlist state (#164).
- **Overlays vanishing** — visible overlays are re-raised on an interval, so another topmost window can't stay stacked over them.
- **Stray log copies became characters** — copied or renamed log files (like a "(1)" duplicate) are no longer listed as characters.
- **Relaunching wiped the app log** — opening the app again while it was running pushed the live session's log out of the debug export.

## v0.32.0 — 2026-11-01

PoP hail flags tick themselves off as you earn them, an optional zone-in reminder of hails you can do now, NPC slow mitigation on the overlay, and new custom timer options for encounter timers. Fixes cover PoP flag readings, pet DPS in multi-fight parses and disappearing overlays.

### Highlights
- **PoP hail flags tick themselves off** — hail steps for Mavuin, Adroha, Elder Poxbourne, Adler and Elder Fuirstel, Fahlia, Giwin, Miak and Grand Librarian Maelin are marked complete as soon as the NPC grants the flag. A later partial #popflags reading won't undo them, and they never override a step you set by hand.
- **Hail reminders on zone-in** — an opt-in reminder (Reminders button on the PoP Flagging page) lists the hails your current character can do now when you enter Tranquility, Justice, Innovation or Knowledge.
- **Slow mitigation on NPCs** — the NPC overlay and NPC page show a Slow Mit chip for the ~720 NPCs that resist part of a slow (Rallos Zek the Warlord, for example, at 75%). It can be hidden from the overlay filters.
- **Encounter-safe custom timers** — custom timers have two new options: keep the first countdown instead of restarting while it's running, and clear the timer on zoning or switching characters. Thanks to alphablueofficial for the original contribution (#163).

### Fixes
- **#popflags tier readings wiped other tiers** — running `#popflags 2` cleared kill-detected Tier 1 flags like Terris Thule. A report now only changes the flags it printed.
- **Miak Tower access step locked** — it required the Grand Librarian flag, which Quarm doesn't check, so it couldn't be ticked off by hand.
- **Pet DPS in "Last N mobs" parses** — merging a pet into its owner divided by fights the owner wasn't in, which lowered their Encounter DPS. The dashboard DPS panel header also now shows which mode (Personal/Raid/Encounter) it's in.
- **Overlays going blank** — Windows could stop drawing overlays it wrongly thought were covered, leaving them invisible until recreated. That tracking is now off, and overlay visibility and display changes are logged to help diagnose any further reports.

## v0.31.1 — 2026-10-28

Game data from the latest Project Quarm database, a Stone Ring kill counter that follows the reworked event, more charm timers for druids and necromancers, and a PoP Flags grid that drops deleted characters.

### Fixes
- **Updated game data** — the database now matches Project Quarm's October 25 update, including the Justice Fruit and Habanero Pepper ground spawns, the Hope Stone drop rate raised to 25%, Priest of Duplicity in the Bazaar, Maelin's Planar Concotion, and the Putrescent Blood drops in Torment. Later fixes to Obsidianwood Sap, elemental essence and Ossein/Obsidian Battle Sword icons are included too.
- **Stone Ring kill counter stopped working** — the reworked Stone Ring event uses new emotes, so the preset's clock, fortification and heap resyncs, and wave reset never fired. The preset now matches the new text (the old text still works), and a failed event resets both counters. Counters you already installed update automatically unless you edited the patterns yourself.
- **Druid and necromancer charm timers** — the druid pack only timed Command of Tunare. It now has an Animal Charm timer covering Befriend Animal, Charm Animals, Beguile Plants, Beguile Animals, Allure of the Wild, Call of Karana and Tunare's Request. The necromancer Undead Charm timer adds Dominate, Beguile and Cajole Undead and Enslave Death.
- **Boltran's Agacerie duration** — the enchanter timer ran 19 minutes because it used the wrong spell. It now uses the 7-minute duration of the spell enchanters actually scribe.
- **Deleted characters stayed in PoP Flags** — a deleted character still showed in the All Characters grid, and clicking it opened another character's flags. The grid now lists only your current characters. Re-adding a character brings back its saved progress.

## v0.31.0 — 2026-10-27

Filter spell search by target type, resist, school and effect, try what-if gear and AA loadouts in Test Resolution, and read raid-sized DPS parses more easily. Kept-expired timers now have adjustable linger times, and several fixes cover the zone drops filter, the Gear Upgrade Finder focus picker, Faction Tracker cons and the Roll Tracker.

### Highlights
- **More spell search filters** — a new "More filters" section in the Spells database search narrows results by beneficial/detrimental, target type (including Any PB AE and Any Targeted AE groups), resist type, spell school, and whether the spell has a given effect in any slot.
- **What-if loadouts in Test Resolution** — on Character Info → Spell Modifiers, swap worn items slot by slot, empty slots, or change the ranks of the AAs that feed focus effects, and see the chosen spell resolve against the mock loadout next to your real gear. Loadouts save per character, and mocked items can be added to your wishlist one at a time or all at once. Your real Character Info is never changed.
- **Equipped focus types** — Spell Modifiers now lists the focus types you're wearing next to the ones you're missing, to help plan gear swaps. Each opens its focus card, which now shows which slot each item goes in and which slot your worn item is in. Lower ranks of a worn focus are hidden behind an "Include lower ranks" toggle.
- **DPS meter scales to the top damage dealer** — in big raid fights the share-of-total bars were nearly empty. Bars now scale to whoever did the most damage, with a header toggle to switch back to share of total (the % column still shows share of total). If your own row is scrolled out of view, a copy with your rank stays pinned under the table. Applies to both the dashboard panel and the pop-out overlay.
- **Linger time for kept-expired timers** — with "Keep expired timers until refreshed" on, expired rows used to stay for a fixed 60 minutes. Set separate Buff and Detrimental linger times, plus per-spell overrides (for example Quiescence 1 minute, raid buffs 30 minutes, or 0 to drop on expiry), so tracking raid-wide buffs with Anyone scope doesn't flood the overlays.

### Fixes
- **Zone drops minimum-chance filter** — the filter ignored loot table odds and let thousands of rare drops through in zones like the Planes of Power, Temple of Veeshan and Ssraeshza Temple. It now filters on the real drop rate.
- **Gear Upgrade Finder priority focus picker** — the picker always said no focus effects were available. It now lists them.
- **Faction Tracker missed dubious and kindly cons** — Project Quarm's "glowers at you dubiously" and "kindly considers you" wording now updates your standing.
- **Roll Tracker buried some rolls** — with Pick · Upgrade · Alt tiers, a roll outside every tier (like a parchment called as 444) showed at the bottom of the list, below every contest, so it looked untracked. Contests and other rolls are now listed together, newest first.
- **Unexplained orange dot on Settings** — the dot means a log file is getting large, but users took it for an update notice. Clicking the button now opens Settings → Logs, the button has a tooltip, and other Settings tabs show a banner explaining it.

## v0.30.0 — 2026-10-22

Customize the NPC overlay from its own Settings tab with a live preview, find upgrades zone by zone in the Gear Upgrade Finder, and get timers for Planes of Power spells in the built-in class packs. PoP Flags also handles today's reworded `#popflags` output.

### Highlights
- **NPC Overlay settings tab with live preview** — all NPC overlay settings now have their own tab, Settings → NPC Overlay, next to a preview of the real overlay for any NPC you search for (Lord Nagafen by default). Changes show in the preview before you save.
- **Customize the NPC overlay** — recolor special-ability tags by category or one at a time, and make key ones like Immune to Charm/Mez stand out with a glow. Drag to reorder the Stats sections and to put the tags you care about first. One display card sets what shows on the dashboard and on the popout, separately, per section or per item, and per character if you want.
- **NPC overlay outline rules** — outline the overlay when the target has (or lacks) chosen abilities or is one of chosen classes, for example can't be mezzed, rampages, summons, or is a caster. Each rule has its own color and optional flash, and labels show which rules matched. Characters can have their own rule list.
- **Cast and ranged range from your gear** — the overlay's distance readout now works out your cast range (including an Extended Range focus) and your ranged range (bow plus arrow) from the active character's latest Quarmy export, instead of using numbers typed in by hand. "Set manually" keeps custom values, and ranges you had already customized stay as they are.
- **NPC overlay remembers its tab** — the dashboard panel and the popout reopen on Stats, Loot or Timers, whichever you left them on.
- **Gear Upgrade Finder: By zone** — a new tab lists every upgrade that drops in one zone, ranked by score, with the NPCs that drop it and their drop rates. It follows your current zone or any zone you pick, and includes script-spawned bosses (like the Plane of Time gods) and zone-wide loot such as Vex Thal's. Group the list by slot, or show one list sorted by score for raid bidding.
- **PoP spells in the built-in class packs** — the class trigger packs now include the Planes of Power upgrades of the spells they track: charms like Command of Druzzil, Call of the Arch Mage and Word of Terris, plus Voice of Quellious, Tranquility, Virtue, Protection of the Nine, Malosinia, Seduction of Saryrn, Requiem of Time and more. The charm, root, snare and mez break alerts cover the PoP spells too.
- **More pages remember their sub-tab** — Developer, Wishlist, the Character Info stat mode and AA category, Tradeskill Leveling, Kill Log, Recap, and the Gear Upgrade Finder's slot and zone now stay put across pages and restarts.
- **Export JSON on each PoP Flags character tab** — previously only on the All tab; each character tab now exports just that character.

### Fixes
- **PoP Flags sync after today's server patch** — the 2026-10-22 patch reworded `#popflags`. The tracker now reads the new "flag: Complete / Pending memory / Missing" lines, the new Mithaniel Marr book, Agnarr/Karana and Miak preflag lines, and the reworded Fuirstel stages. Older logs still sync. A Tier 1-only sync once again ticks the Manaetic Behemoth and Giwin preflags.
- **Removing settings entries didn't stick** — turning off a character's NPC overlay override, deleting a raid threat mod or clearing a detrimental spell override now actually saves.
- **Overlay Text fade alerts showed nothing** — a trigger fade alert switched to Overlay Text with no message now shows the "{spell} expiring soon" text, instead of only speaking it.
- **Overlays vanishing after a minimize** — overlays have no taskbar button to bring them back, so they can no longer be minimized, and one that gets minimized anyway is restored right away. Overlay visibility is also logged to help diagnose overlays that disappear.

## v0.29.1 — 2026-10-21

NPC zones now show wherever you look up an NPC or where an item drops, plus security updates and an overlay fix.

### Highlights
- **NPC zones everywhere** — the NPC page now shows every zone an NPC spawns in right under its name, and NPC search results (including Ctrl+K search) show the zone too. Drop and vendor sources on item pages and in the Gear Upgrade Finder list all of an NPC's zones instead of just one. NPCs spawned by events or scripts, such as the Plane of Time bosses, used to show no zone at all. They now show the zone their NPC id belongs to, marked with * (hover for details).

### Fixes
- **Security updates** — updated the app's underlying components to their latest versions, which include recent security fixes.
- **Overlays buried behind the game after wake** — waking the display, resuming from sleep or unlocking Windows could leave overlays open but hidden behind EverQuest. All overlays now come back on top. The app also logs these power and GPU events, so reports of missing overlays can be diagnosed.

## v0.29.0 — 2026-10-19

Edit your Page 10 social keybinds from the Macros tab, set opacity per overlay, and highlight every spawn point from live-map search. This release also fixes a batch of Wine/Proton issues and adds guards so old copies of the app stop shadowing the current install.

### Highlights
- **Page 10 social keybinds** — the Macros tab shows each Page 10 slot's keybind as a badge, and you can edit its primary and alternate keys there. The binds are read from and saved to eqclient.ini, and per-character keybinds from Zeal are respected. Before saving, the app backs up your config, and it warns you if a key is already used by another bind.
- **Opacity per overlay** — each overlay in Settings → Overlays has its own Opacity setting, so overlays on a second monitor can stay solid while the ones over the game are see-through. The settings table now has column headers and scrolls sideways on narrow windows.
- **Live-map search highlights every spawn point** — an NPC or POI with several spawn points now shows as one result with a ×N count and lights up all of them. "Show all N" highlights every match at once, for example every trap in a zone.
- **Warnings about duplicate installs** — if an older copy in another folder is already running and blocking launch, you get a warning that names its version and location, with a Show in Explorer button. Portable or copied folders now offer updates as a manual download, instead of installing a second copy into the default location.

### Fixes
- **Buffs overwritten by a stacking conflict stayed on the overlay** — when a new buff replaces a conflicting one (e.g. Tranquility over Koadic's Endless Intellect), the old timer is removed and Live Buffs no longer adds up both buffs' stats.
- **WIS/INT stat cap swapped** — the stat-cap raises for WIS and INT were applied to the wrong stats.
- **Inventory page black screen** — a Zeal inventory export with only shared-bank rows no longer crashes the Inventory page.
- **Wine/Proton: Zeal pipe never connected** — the app now finds the pipe through the running eqgame.exe processes, because Wine doesn't support listing pipes. (#161)
- **Wine/Proton: clicks landed below the cursor** — under Wine the main window now uses the native title bar, and display scaling is fixed at 1×. `PQC_NATIVE_FRAME` and `PQC_SCALE_FACTOR` override these.
- **Map pins missing in PoP** — Plane of Earth and Bastion of Thunder traps, and PoP raid bosses, now show on the map.
- **PoK class spell turn-ins missing from item Quests tab** — all twelve class spell vendors are back after Quarm's turn-in rework, along with Venenzi Oberzendi's new necro spells.
- **Game data updates** — Torment constructs and twisted crawlers drop Putrescent Blood, and corpses in Plane of Time B move to the graveyard after 30 minutes.

## v0.28.2 — 2026-10-17

You can now pick which speaker or headset trigger alerts play on, set fade per overlay, and save custom roll groupings. Spell and discipline timers also catch up with PoP's level 65 cap.

### Highlights
- **Alert output device** — Settings → Audio → Alert Output Device sends trigger sounds and spoken alerts to a chosen speaker or headset, separate from the Windows default. Example: alerts in your headset with Discord while the game stays on speakers. Includes a Test button. If the device is unplugged, alerts fall back to the default device.
- **Fade per overlay** — each overlay in Settings → Overlays has its own Fade setting (Default / On / Off), so overlays over the game window can fade while ones on a second monitor stay solid.
- **Saved roll groupings** — name and save custom Roll Tracker groupings. They stay in the Grouping list, so switching to Simple and back no longer wipes them.
- **Spell scrolls link to their spell** — scroll, song, tome and ancient items show a Teaches row linking to the spell, and the spell page links back to its scroll.
- **Spell components** — the spell page lists the reagents a spell consumes, focus items it needs, and the instrument type for bard songs.
- **Other players' caster level** — buff and debuff durations from other players' casts use their level from your /who history when the caster can be identified, instead of assuming 65.

### Fixes
- **Spell durations at levels 61–65** — about 165 spells (charm, tash, malo, slows and more) still lengthen between 60 and 65, but timers always used level 60. Your own casts now use your level.
- **Wrong trigger-pack spell durations** — Calm/Soothe/Wake, Enthrall, Entrapping Roots and Immobilize ran about 3x too long, and several debuffs (Malo, Malosini, Ensnare, Cripple, Plague and others) were off. All now match the server's formulas.
- **Discipline cooldowns ignored level** — cooldowns now shrink with level the way the server's do (Duelist is 24:36 at 65, not 30:00).
- **Divine Intervention timer** — now 10 minutes at level 60 and above, not 6.
- **Game data updates** — Torment's Baraguj entry form now respawns every 30 minutes, the PoK library teleporters are added, and Sorrowsong plus Ralthazor, Edium and Halon of Marr no longer have loot lockouts.

## v0.28.1 — 2026-10-14

A maintenance release: PoP respawn timers catch up with Project Quarm's latest changes, Settings no longer undoes changes made elsewhere, and replaying a log no longer re-records old events or posts to Discord.

### Fixes
- **Stale PoP respawn timers and lockouts** — game data now includes Project Quarm's content updates since the last database dump: PoP trash respawns at 15.5 or 20.5 minutes instead of 19.5–25.5, Bastion of Thunder's six-hour named are now three hours, and Halls of Honor A no longer has loot lockouts.
- **Settings saves reverted changes made elsewhere** — with Settings open, toggling an unrelated option could undo an overlay's zoom or detrimental overrides, another panel's change, or the character override cleared on login. Saves now apply only what you changed.
- **Log replay re-recorded old events** — replaying a log no longer bumps kill counters or the kill log, re-saves loot, chat and player sightings, sets lockouts and PoP flags as new, moves faction tallies, removes wishlist entries, or overwrites your last zone and unspent AA. Triggers, timers, meters and overlays still run during replay.
- **Log replay posted to Discord** — Discord webhook trigger actions no longer fire while replaying a log.
- **One bad log line could stop the app updating** — an error in any single log feature no longer takes down the backend. That feature switches off for the session and everything else keeps working.
- **Archive & Trim overwrote same-day archives** — running it twice in one day now keeps both archives instead of replacing the first.
- **EQ config files could be left truncated** — eqclient.ini, zeal.ini and spells_en.txt are now written safely, so a crash or full disk mid-save can't leave them cut short.
- **Raid Summary boxes collapsed** — the Members and Snapshot history boxes no longer shrink below their content.

## v0.28.0 — 2026-10-13

A new Kill Tracker counts kills toward the milestones that drive scripted Planes of Power raids, with ready-made counters for Bertoxxulous and six other events, and a new trigger pack adds countdown timers for raid events that run on a server clock.

### Highlights
- **Kill Tracker** — Parsing → Kill Tracker. The Kill Log lists every kill your log shows, with the time to the second, the killer and the zone. Sort by any column, filter by zone, time window or named mobs only, or switch to By mob for kill counts and how long ago each mob last died. Backfill fills in kills from your old logs.
- **Kill Counters with event presets** — count kills toward milestones, with an on-screen or spoken alert as each one approaches, and follow them in game with the new Kill Counters overlay (dashboard panel and pop-out). One-click presets are built from Project Quarm's own quest scripts: Bertoxxulous (trash toward each of the eight Adan kings, kings toward the final four and Bertox, and the 123-minute event clock), Coirnav, Fennin Ro, the Plane of Earth Stone Ring, Ston`Ruak, Drornok, and Plane of Time phase 3. Counters correct themselves from the server's own announcements, such as the boss-spawn emotes, so kills your log didn't see don't throw them off. You can also build your own from mob names or any log line.
- **Raid Event Timers trigger pack** — countdown timers for scripted events that run on server timers: Paffa's waves, Coirnav's final-phase reinforcements, the Plane of Time instance clock, Plane of Air boss despawns, the Emperor and his room curse, Doomshade, Ring of Fear, the Great Divide Ring War, Hollowshade invasions and the Grimling war. Install it from the built-in packs on the Triggers page.
- **Repeating trigger timers** — custom timers have a new Repeat option that restarts the timer each time it runs out, until its worn-off line clears it. Useful for waves on a fixed cadence.
- **Filtered Timers overlay** — a second timer window you filter by spell, player or mob (including Me and your current target), alongside the unchanged Buff and Detrimental overlays. The beneficial by-spell view can list group or raid members missing a buff (needs Zeal), and the window can optionally apply display thresholds.
- **Ctrl+scroll resizes pop-out overlays** — hold Ctrl and scroll over any pop-out overlay to resize it in 5% steps. The Settings sliders now range from 50% to 200%.
- **Raid Summary groups and snapshots** — the Members list has a Groups view with one card per raid group, every column sorts, and a Snapshot button saves the roster for attendance history.
- **Zones tab sorting and spawn chance** — the NPCs, Drops, Forage and Ground Spawns tabs sort and filter. The NPCs tab shows each NPC's chance to spawn, and the Drops tab shows the real drop rate, matching the item page. NPCs that can't currently spawn on Quarm are hidden behind a Show inactive toggle.
- **Archive & Trim settings** — keep the last N days or the newest N MB of a log, and set or turn off the large-log warning.
- **Charm Pet Finder: Magician** — adds Call of the Arch Mage, the level 65 charm for summoned creatures.
- **PoP Flags: Manual badge** — rows that no sync can ever check off are marked Manual, so you know to tick them yourself.

### Fixes
- **Mez and debuff timers kept running after they wore off** — "Your X spell has worn off." now clears your timer on the mob.
- **Possibly-dead timers crowded out live ones** — the dimmed timers for mobs that may have died now sort below live timers on the Detrimental overlay.
- **Per-overlay zoom was unreliable** — each pop-out overlay now keeps its own size, and the main window keeps its App Zoom when you change pages.
- **NPC overlay spawn chances disagreed with the Zones tab** — both now use the same spawn chance, which accounts for era.
- **PoP flag steps corrected against Quarm's quest scripts** — the Crypt of Decay, Halls of Honor and Plane of Fire key-ring rows now complete when you zone in, Miak and the Solusek Ro projection set the right Tower steps, and the Torment post-flag is now optional.

## v0.27.0 — 2026-10-08

Same-name NPCs are easier to tell apart in the NPC overlay, and this release adds a Blocked Buffs editor, a {repeated} trigger count, per-item NPC overlay filters and an all-characters PoP flag overview.

### Highlights
- **Same-name NPC versions are labelled** — when a target matches several database rows, each version now shows its spawn chance and what sets it apart: texture, gender, size, or an ability the others lack (summons, enrages, rampages, flurries). A Valiant Spirit in Halls of Honor A is the case that prompted it: the 90% version doesn't summon and the 10% one does, and the two used to read identically. The headline row is labelled too, in the dashboard panel and the pop-out overlay.
- **NPC overlay item filters** — Settings → Overlays has a new NPC Overlay Items card with a checkbox for every item the overlay can show (identity, combat, behavior, resists, attributes, each special ability type). The hidden list applies to the dashboard and the pop-out, and any character can opt into its own list.
- **Blocked Buffs editor** — Characters → Blocked Buffs keeps the list of other players' buffs you want refused with #blockbuff. The server stores that list itself, so the page reads its replies from your log to track what is actually applied and shows the exact commands needed to close the gap.
- **Trigger {repeated} match count** — a new per-trigger "Repeat count window" counts matches that land within N seconds of each other, so a PBAE trigger can show how many mobs it hit. {repeated} and {count} work in action and timer-alert text, and follow-up matches update the existing overlay alert instead of stacking. The EQLogParser importer maps RepeatedResetTime for triggers that use {REPEATED}.
- **PoP Flags: All characters tab** — zone progress for every character on one grid, with a JSON export and a copy-as-text summary for pasting into Discord.
- **Timer row controls appear on hover** — the mute, hide and remove buttons on buff, detrimental and custom timer rows show only when you hover them, leaving more width for the spell name and countdown. Settings → Spell Timers → "Always show row controls" restores the old layout.

### Fixes
- **Giwin preflag never completed from #popflags** — it now completes when your zeks qglobal reaches 1.
- **Tell threads ignored the sort toggle** — expanded conversations always showed oldest first; they now follow the page's sort direction (newest first by default).
- **Pop-out NPC overlay Dist chip** — it is now the same size as the other stat chips.

## v0.26.0 — 2026-10-04

Spell Modifiers now tells you which focus effects you're missing and what you could wear instead, alongside a round of Planes of Power fixes from user reports: bard song instruments, the spell shopping route, stat caps above 255, and more.

### Highlights
- **Spell Modifiers shows missing focus types and upgrades** — a "Missing focus types" list shows the spell focuses your class could wear but you have nothing equipped for (Spell Haste, Affliction Efficiency, Extended Range, and so on). Click one — or the new Upgrades button on any worn focus — to see every item your class and level can use for it, best first, with worn items, true upgrades and items already owned on any character marked. Damage foci are split by resist school (fire, cold, magic, poison, disease), and focus level caps count as hard limits, so a level-65 caster is shown Spell Haste IV over a higher-percent III that stops at level 60.
- **Pass on spells you'll never buy** — an eye icon on a missing spell removes it from the missing count, your selection and the shopping route, so full spellbooks and unusable scrolls like the cleric Imbue spells stop nagging. A new "Passed" filter lists them so you can reverse the decision.
- **Planes of Power stat caps** — Planar Power and Innate Enlightenment now raise the attribute caps in Character Info and Gear Upgrade Finder scoring (for example Wisdom past the old 255), and Flowing Thought shows how far over the cap of 15 you are, like `+5 20/15`.
- **Mute or hide individual detrimental timers** — a bell and an eye button on each Detrimental timer row silence the fading-soon alert for that spell or stop showing it altogether (handy for Tashanian). The full list lives in Settings → Spell Timers → Detrimental timer alerts.
- **Pinned respawns no longer jump to the wrong mob** — handing a pin to the next kill at the same spot was a position guess that misfired on placeholder camps, so it's now off by default (Settings → Spell Timers → "Auto-hand off pinned respawns") and a pin stays on its timer until you unpin it. Pinned rows also get a short click-to-edit label like "named PH".
- **Pages remember their last tab** — PoP Flag Tracker, Character Info, Triggers, Key Tracker, Trader Tracker, Gear Upgrade Finder, Settings, Combat and Raids reopen on the sub-page you were last using instead of the first one.
- **Charm Pet Finder uses your real Charisma** — the field now defaults to your active character's CHA from gear and AAs rather than the bare base stat, stays editable, and has a reset button.

### Fixes
- **Bard songs showed the wrong instrument** — Tuyen's Chant of Flame and the rest of the percussion songs were labelled Wind Instruments because the skill labels were shifted by one. The Resist Calculator's instrument modifier used the same wrong mapping and now applies the right instrument bonus.
- **Spell shopping route ignored your starting city** — choosing Plane of Knowledge still credited its spells to other towns whenever those towns were the only source of some other spell. The route now shops everything the starting city sells first, and credits each spell to the earliest stop that sells it (item routes too).
- **Unobtainable Beastlord spells no longer show as missing** — Summon Warder, Malaria and Bond of the Wild have no scroll in the game data.
- **Raid-target respawns aren't shortened** — spawnpoints the server never reduces in the open world (for example A Dark Master in Umbral) showed an 8:00 timer instead of their real timer. The FAST/NORMAL toggle's wording now matches the server: ordinary guild instances use reduced respawns like the open world, and only the PvP instance uses the raw timer.

## v0.25.1 — 2026-09-30

Fixes from Monday's Vex Thal raid — duplicate buff timers, the second Kaas Thox loot table, Piper TTS in one ear, and trigger timer names — plus nested task lists with import/export.

### Highlights
- **Nested tasks** — steps can now nest three levels deep under a task, with collapse/expand, per-branch progress, and an add-sub-step button. Checking a parent checks everything under it, and a parent completes when all its steps do. Task progress counts individual steps rather than parents.
- **Task import/export** — export any task as a clean template or with your progress to a `.pqtask.json` file, and import one from another player with the new Import button. Handy for sharing epic quest checklists.
- **Second Kaas Thox loot table resolves after the first dies** — Vex Thal's same-name raid bosses die one at a time, so once one is killed (matched from your target, or from the first looted item that only one boss drops) the overlay stops showing its loot table for the other. The first boss of a night, pulled from 250+ units, can still show both tables.

### Fixes
- **Buff timers refresh instead of duplicating** — recasting Visions of Grandeur or Group Resist Magic (yours or another caster's) on the same person now replaces the running timer rather than leaving the old one to expire beside a new one.
- **Piper/Kokoro TTS plays in both ears** — voices are mono, and some headsets played them in the left ear only; generated audio is now true stereo, including already-cached phrases.
- **Trigger timer names accept templates** — `{1} {2}` or `{S1}: {S2}` in "Timer name from capture" (and the target/duration fields) now builds the name instead of printing stray curly brackets. A bare group number still works.
- **Zones expansion dropdown is readable on Windows** — the option list no longer renders light text on a white background.

## v0.25.0 — 2026-09-28

Refreshes the game database ahead of Planes of Power's launch, fixes the Bazaar Trader Tracker over-counting charged items, and closes two `#popflags` gaps found before they could bite anyone.

### Highlights
- **Quarm database refreshed for the latest PoP server patch** — picks up 83 new Planes of Power raid/trial lockout timers (66 hours for most bosses, longer for the elemental gods, shorter for Halls of Honor trials), standardized trash respawns, and several loot table changes across Bastion of Thunder and the Plane of Storms.
- **Zones → Lockouts tab now shows Planes of Power raid bosses** — the new lockout data didn't carry the same flag the tab used to decide "this is a raid boss," so none of the newly-tracked PoP encounters would have shown up; fixed, and it picked up a few pre-existing classic-era gaps (Fennin Ro, Emperor Ssraeshza) along the way.
- **Item sources restored for Bastion of Thunder and Plane of Storms key items** — the server moved these items' drops out of the database and into quest scripts, so the Ring/Symbol of Torden, the gem/sphere key components, and the three Esoteric Medallions now show a "scripted" source instead of appearing to have none.

### Fixes
- **Bazaar Trader Tracker no longer over-counts sold clicky items** — selling one Scepter of the Forlorn with charges left on it was read as several separate sales at several times the real total, because the item's remaining charge count was being read as a quantity. Fixed for both new captures and existing session history.
- Closed two gaps in the `#popflags` progression sync found during a full recheck against the server's command output — a couple of common status lines weren't recognized, which could have split one reading into two.

## v0.24.0 — 2026-09-28

The NPC overlay is ready for Zeal's upcoming target-info update: real level, correct duplicate-named NPCs, and live distance to your target.

### Highlights
- **Duplicate-named NPCs identified correctly (needs the next Zeal release)**: once Zeal ships the target-info change we contributed (CoastalRedwood/Zeal #239), the NPC overlay reads your target's live level, class, race and position from the client instead of guessing from its name. Ssraeshza's Shissar Revenant resolves to the right class. Plane of Fear's Cazic Thule and A Dracoliche resolve to the raid version or the low-HP sibling. Vex Thal's Kaas Thox Xi Aten Ha Ra, Thall Va Xakra and Va Xakra show only their own loot table when the boss is within 250 units of you and near its spawn point, instead of every candidate's. A boss first targeted from farther away resolves as soon as it comes within 250.
- **Real NPC level on the overlay**: shows the spawn's actual level (e.g. 52 instead of 50-54, with the database range on hover). The PBAoE XP estimate uses it too.
- **Distance to target**: a new chip on both NPC overlays shows how far away your target is, green within your cast range, yellow at the edge, red beyond. It reads n/a past 250 units, the limit Zeal reports to. Set your cast range (default 200) and an optional ranged-attack range under Settings → Overlays. Range-extending focus effects and AAs aren't applied automatically, so enter your effective range.
- **Which enemy spells can reach you**: the NPC's Silence, AE, mez, etc. highlights and signature spells get a red marker when you're standing within that spell's reach.

With Zeal 1.4.7 or earlier, the overlay works exactly as before and the distance chip stays hidden.

## v0.23.1 — 2026-09-27

Adds a Trigger Tester tab, pinned/priority respawn timers, and a redesigned PoP Flags Flow chart, alongside a fix for a DPS meter bug that could show near-zero readings in group content.

### Highlights
- **Trigger Tester tab** — paste log lines into a new Tester tab (Triggers page) and Run: a per-line report shows which triggers matched or why not (excluded, on cooldown, wrong character), the rendered alert text, timer info, and Discord webhook previews (previews only — nothing is actually posted). An optional "Fire alerts" checkbox starts the real timer and previews the overlay/audio, and "Real-time" playback paces lines by their own timestamp gaps. The trigger editor also gained an inline "Test against sample line" box so an unsaved draft's pattern, captures, and timer can be validated before Save.
- **Pinned/priority respawn timers** — flag a respawn timer as a camp/farm priority so it sorts first, survives past the normal 60-second pop grace window, and stands out visually — useful for keeping track of a named you're farming amid trash kills. A pin carries over to the mob's next kill at the same spot (matched by Zeal-pipe position, or by name without Zeal) so you don't have to re-pin every cycle. Both the popout window and dashboard card gained a "pinned only" filter and an "unpin all" button.
- **PoP Flags Flow chart replaces the dependency Graph view** — the old auto-laid-out node graph (~60 nodes) is gone in favor of a tiered chart modeled on Grimrose's (SoS) hand-verified PoP flagging flowchart: one band per tier, one card per zone, steps listed top-to-bottom like the Checklist, with arrows showing what a zone unlocks. Alongside the redesign, the PoK/PoTac/PoNb prerequisite chain was corrected against verified sources (the seer script and the community WFH_Magelo bot) — several steps had the wrong gating condition or no qglobal wired at all, which could let `#popflags`/Seer syncs tick things out of order.

### Fixes
- **DPS/HPS meter could read near-zero on real damage in group content** — two independent bugs, both latent since the features that introduced them: a fight with no further real damage could be kept alive indefinitely by heals or misses re-arming its timer, letting a new pull inherit a stale fight's start time; and the "Last 20 mobs" pooled view divided every combatant's damage by the combined span of all 20 fights rather than just the ones they were actually in. Also fixed the DPS/HPS "Me" filter and self-highlight, which compared against a literal "You" the backend no longer sends.
- **Damage shields no longer attribute hate to their wearer** — EQMacEmu routes DS damage with zero hate, but nothing recognized it as DS, so a reflection could be miscounted as a proc or resolve a pending nuke against the wrong mob.
- **A same-named mob's slow timer survives a groupmate's kill** — an earlier fix (v0.23.0) only covered timers your own trigger or client tagged with a spawn id; the default auto-tracking pipeline now tags too, and an untrusted kill no longer removes a same-named timer by name alone — it's flagged "?" instead until confirmed.
- **Combat History's Combined View now covers a full raid night** — it previously combined only the currently loaded page of fights, silently dropping any outside it.
- Corrected several wrong AA descriptions (Ingenuity, Advanced Innate Wisdom, Planar Durability) caused by a string-matching heuristic silently matching the wrong text; the generator now flags ambiguous or duplicate matches so future regenerations catch this automatically.

## v0.23.0 — 2026-09-22

PoP Flags gets a `#popflags`/`#timelockout` auto-sync and an accuracy pass ahead of the October 1st launch, the Planes of Power era becomes permanent, and the Gear Upgrade Finder defaults to showing PoP gear.

### Highlights
- **PoP Flags syncs from the new `#popflags`/`#timelockout` commands** — Project Quarm added a player-facing `#popflags [overview|1-5]` command that reports your Planes of Power progression straight from the server, and a `#timelockout` command for Plane of Time encounter availability. The PoP Flags tracker can now sync from either — scan your log or paste the output, the same way it already worked for the Seer Mal Nae`Shi guided meditation — and the Lockouts tab gets a new Plane of Time section fed by `#timelockout`. Running `#popflags` a section at a time (overview, or `#popflags 1` through `5`) progressively fills in the tracker rather than requiring one command to cover everything. Alongside this, a full accuracy pass against the real Quarm quest scripts fixed several progression-gating bugs (Bastion of Thunder was missing a required flagging step, three zones had the wrong unlock condition), corrected the tier grouping to match the server's own, and dropped a set of stale level-based "skip the flag" badges the server removed entirely. PoP zones also now correctly show their level-46 minimum on the Zones page ahead of the official database update.
- **Planes of Power era is now permanent** — with PoP launching October 1st, the level cap is always 65, PoP spells/AA tabs and the Plane of Knowledge shopping source are always on, and the developer-only era toggle is gone. The resist calculator also switches to PoP-era partial-resist rules.
- **Gear Upgrade Finder defaults to showing PoP gear** — the PoP filter now leads with it on rather than off. The Overview tab's row order also no longer reshuffles on every filter or weight tweak — it only re-ranks on an explicit column click or a character switch.
- **Character Info Recap gets a "Today" preset** — alongside the existing 7/30/90-day windows.

### Fixes
- **Raid Summary's member list scrolls on its own** — it no longer relies on the whole page scrolling, so a full 72-member raid stays reachable regardless of how much space the stats and class-count grid take up above it.
- **Trigger alerts stay on top through hide/show cycles** — on Windows, multi-monitor setups with a fullscreen game could let trigger alerts render behind the EQ client, since the trigger overlay is the only one hidden and re-shown on every alert.
- **A same-named mob's kill no longer wipes another instance's slow timer** — killing one of two identically-named slowed mobs used to clear both timers instead of just the dead one.
- Widened the What's New modal for a less cramped layout.

## v0.22.0 — 2026-09-18

Raid Composition goes public — role taxonomy, encounter checker, and pack import/export — alongside the Planes of Power flag tracker and Faction Tracker, plus one level of trigger category nesting.

### Highlights
- **Raid Composition is public** — a new **Raids** section: a user-editable role taxonomy, a normalized encounter knowledge base, and a live MIN/REC composition checker run against the current Zeal raid roster (or a manually-entered one), plus a Raid Summary dashboard tab showing encounter-agnostic per-class coverage and a Raid Readiness overlay (dashboard panel + popout window) surfacing missing MIN-role classes at a glance. Contributed by Kav (Intervention), ported from his eqmon project. Encounters can now be exported and imported as packs, auto-provisioning any taxonomy roles a pack references that don't exist locally yet. The composition check's encounter is always a manual pick, kept in sync across the check page, dashboard panel, and popout overlay, and the picker orders by proximity to your live zone. Follow-up fixes from a real raid in Kael Drakkel: Zeal's raid roster wire format sends class as a name and level as a string rather than the numbers first assumed, which had silently dropped every roster update — the decoder now tolerates both. Candidate names on a short row are class-eligible members, not actual assignments, so the same person can be counted toward more than one role's need at once; treat the report as a staffing guide, not a final call. No longer gated behind Developer settings — it's a permanent nav item now.
- **PoP Flags and Faction Tracker are public too** — with Planes of Power approaching on Project Quarm, the per-character PoP planar-progression checklist and the session Faction Tracker (faction wishlist + best-effort standing tally from your log) no longer need a Developer-tab flag either. The only two toggles left in Settings → Developer → Flags are the Planes of Power era preview and the experimental raid-wide threat meter.
- **Trigger categories can nest one level deep** — a category can now hold subcategories, shown indented under their parent wherever categories appear (the trigger list, the pack filter, bulk edit). A GINA import's flattened "Parent/Child" category names, or any existing slash-named category, can be split into a real parent/child pair with one click via a new scissors icon. Reparenting a childless custom category between the top level and any other top-level category is done through an explicit Parent picker rather than drag-and-drop (which still handles reordering and moving triggers between categories exactly as before).
- **Same-named slow targets get their own timer again** — slowing two identically-named mobs at once used to show only one countdown on the detrimental overlay, since the log line that starts a custom timer carries no spawn id to tell them apart. With a current Zeal build, your own self-cast slows now disambiguate by the target's live spawn id, so each mob gets its own timer. This only covers your own client casting its own slows — a slow cast by someone else in the raid, or by an NPC, still can't be told apart by name alone.
- **Old .bak.txt archives can be compressed retroactively** — Archive & Trim has zipped new rotated-out logs to .bak.zip for a while now; a new "Old backup logs" card in Settings → Backfill compresses any legacy .bak.txt files left over from before that change, in place, per character.
- **Buff and detrimental timers can show seconds** — a new setting keeps the countdown in minutes:seconds past the 60-second mark instead of switching to whole minutes.

### Fixes
- **Custom timers linked to a spell no longer run long** — a "New Trigger from Spell" custom timer (e.g. a Paragon or Savagery recast timer built to inherit the spell's icon) was having your own AA/item buff-duration extensions applied on top of the trigger editor's configured duration, making the on-screen timer outlast what you set. Duration extension now only applies to real buff timers.
- **NPC overlay and target tracking no longer break with Zeal's spawn-id label option on** — Zeal 1.4.7 added a "/labels showtargetspawnid" toggle that renders target names like "Kaas Thox Xi Aten Ha Ra (1234)". Anyone with it enabled got a blank NPC overlay and broken target attribution across combat and the threat trackers, since all of them keyed off the exact label text. The spawn-id suffix is now stripped before anything reads the name.

## v0.21.2 — 2026-09-12

Overlay Text joins the fading-soon alert types for both triggers and the global spell-timer defaults, timer overlays get bottom-up stacking and a white urgent-text option, and the Wishlist can auto-clear an entry when you loot it yourself.

### Highlights
- **Overlay Text as a fading-soon alert type** — a trigger's "fading soon" threshold alerts previously only offered Play Sound and Text to Speech; Overlay Text is now a third option, with the same style/position controls as a regular trigger action. Settings → Spell Timers' four global fading-soon defaults (Custom timer, Respawn, Detrimental timer, and CH Metronome start/cast cues) gained the same option.
- **Bottom-up stacking and white urgent-text for timer overlays** — two new toggles under Settings → Spell Timers → Timer bar appearance: rows can stack upward from the bottom of the window instead of growing down from the header, and the red urgent-text color that kicks in under 20% time remaining can be turned off in favor of the row's normal color (still bolds) for legibility. The white-text toggle now covers the countdown digits as well as the spell name — an initial pass only caught the name, since the digits' color is driven independently by the same 20%-threshold logic that reddens the depleting fill bar.
- **Wishlist entries can auto-remove themselves on self-loot** — an entry now clears automatically when your own character loots that item, detected off the same anchored self-loot log line the loot tracker uses (a raid drop call or chat mention of the item never triggers it). Since recurring farm targets like tradeskill materials shouldn't vanish after one loot, each entry has a "keep after loot" toggle — off by default for equippable-gear buckets, on by default for the General (non-equippable) bucket.
- **Built-in Slows trigger pack** — covers Beastlord, Shaman, Enchanter, Bard, Ranger, Necromancer, and Rogue slows plus a few NPC-cast ones, converted from a community NAG export and fixed up after in-game testing: per-target timers now actually key off the slowed mob's name instead of colliding into one row, two durations were corrected against the level-60 spell formula (Ranger's Earthcall, Rogue's Paralyzing Poison I), and a "Generic Slow (Vas Ren)" trigger was added for the raid-mob slow line that no single spell ID covers.

### Fixes
- **Gear Upgrade Finder no longer suggests a LORE item you already have equipped in the paired slot** — some LORE items exist as several duplicate-name database rows with identical stats; the finder's worn/lore dedup check compared a live character's raw item id directly against its canonicalized candidate list and missed the match, so a ring or item already worn on one slot (e.g. Finger 2) could still be suggested as an "upgrade" for the other (Finger 1).

## v0.21.1 — 2026-09-09

Log Backfill can now replay your archived logs, not just the live file, and AA gains are counted correctly on the Project Quarm client.

### Highlights
- **Backfill from archived logs** — the Settings → Backfill panel that seeds the Faction Tracker, Roll Tracker, Progression Recap and the rest from your log history now has a "Log files to scan" choice: just the current log (unchanged default), or the current log plus every `.bak.zip` / `.bak.txt` that Archive & Trim has rotated out. The archives replay oldest-first as one continuous log, with a size-and-date estimate shown before you start, so milestones that were already trimmed out of the live file become recoverable.

### Fixes
- **AA point gains are no longer undercounted on Project Quarm** — v0.21.0's unspent-AA display and the Progression Recap's "AA Points" stat both read the game's "You now have N ability point(s)." line, but the Quarm client leaves the "(s)" literal where the parser only accepted "point." or "points." — so every AA ding that left you with more than one unspent point was silently dropped. The parser now accepts Quarm's wording.

## v0.21.0 — 2026-09-08

Zeal 1.4.6 unlocks unspent-AA display, `/mystats` stat snapshots, groupmates on the live map, and a self-populating raid roster — plus Dire Charm in the Charm Pet Finder, NPC swing timers, and a "Camped in …" line for finding where you left each alt.

### Highlights
- **Unspent AA points on the Character Info → AA tab** — the pool of points you have left to spend now shows next to "AA Points Spent". It's picked up automatically while EverQuest is running with Zeal (or from a "You have gained an ability point!" log line), and shown with an "as of" time because the number only goes stale when you spend points — which the game never logs — so it refreshes on your next login.
- **Stat Snapshots — capture and compare your `/mystats`** — a new tab on Character Info that captures Zeal's `/mystats` output from the log (with `/log on`) and lets you put two captures side by side, with a plain-English label on every row and the change between them. Useful for A/B-testing a gear or bandolier swap. The numbers are Zeal's own client-side estimate — its `/mystats` is still marked Beta upstream and doesn't yet model disciplines or double-attack.
- **Dire Charm in the Charm Pet Finder** — available to Druids, Necromancers and Enchanters at level 59, caps at charming level-46 NPCs, with the same animal / undead / any body restriction the class's other charm line uses.
- **Groupmates on the Live Map** — with Zeal running, a faint arrow marks each groupmate who is in your zone. Toggle it in Settings → Maps → "Show groupmates on the map".
- **Raid roster fills the Players tab** — while you're in a raid, Zeal reports the full roster, so every member's name, level and class lands in the Players tab without anyone having to `/who`.
- **NPC swing timer and assist radius** — the NPCs tab's Behavior section and the NPC overlay now show a mob's base Attack Delay (its swing timer, e.g. 1.8s) and Assist Radius alongside the aggro radius. The NPC overlay gets a new "Behavior" section grouping the three, with its own on/off toggle in Settings (on by default). The "copy target stats" raid callout appends the swing timer to the damage line (`DMG: 294-1054 @1.8s`).
- **"Camped in …" — where you left each alt** — the Character Info → Recap tab now shows the zone a character was last seen in, with a relative time. It's stamped on every zone-in and stays put at the camp zone when you switch away. Characters you haven't zoned since opening the app are seeded from the tail of their log file at startup.
- **Hide characters from the tab ribbons** — the Active Characters page has a show/hide control for each character that removes it from the character ribbon on every page (Macros, Spellbook, Bandolier, …) and the sidebar switcher, for mules and alts you never play. It's managed in that one place — the earlier right-click menu on the Macros ribbon has been removed so there's a single control — and a mule that only has a macro file on disk (no log yet) is now listed on that page too so its ribbon tab can be hidden.
- **"Hide NO DROP" toggle in Item Search** — filters out untradeable items, so when you're hunting for gear to hand to a charmed pet or trade to an alt, the NO DROP results drop out of the list.

### Fixes
- **Fade-soon / "0 seconds" alerts fire reliably again** — a timer alert set to speak or play at 0 seconds remaining only fired sporadically, because the timer was removed the instant it expired, a beat before the overlay could report it hitting zero. Expired timers now stay visible for one extra beat at 0:00 so the alert always fires. The workaround of padding the duration by a second and alerting at 1s is no longer needed.
- **Charm timers no longer vanish when a same-named creature dies** — a bard's Solon's Bewitching Bravura (or any charm timer) disappeared whenever another creature sharing the charmed pet's name was killed nearby — a groupmate's kill, an add, or the mob the pet was tanking — because the game log can't tell two same-named creatures apart. Charm timers now ignore those kills and clear only when the charm actually breaks, the timer runs out, or you kill your own targeted pet.
- **Charm timers clear when your charmed pet dies** — EverQuest writes no "your charm has worn off" line when a charmed pet is killed while you control it, so the charm timer used to hang around until it would have run out on its own. With a current Zeal build the app now sees the pet's spawn id vanish and clears the timer right away. On older Zeal builds the timer still runs to its natural expiry.
- **NPC overlay stops second-guessing which same-named database entry to show** — for a mob whose name matches more than one database row (the two Vex Thal bosses, Netherbian Lair's drones, the Shissar Revenants), the overlay's "best guess" for the headline entry could change every time you re-targeted the same mob as you or it moved. With a current Zeal build it now pins that guess to the specific creature for as long as it's alive. This does **not** let the app read a spawn's exact class or level, or pick one of two same-named bosses' loot tables — Zeal's new data identifies a living creature, not which database row it came from, so when a name maps to several rows the overlay still lists them all.
- **Bard mana regen no longer counts buffs** — Bards get mana regen only from worn items (Flowing Thought) and AAs on Quarm, never from buffs like Clarity or KEI. The Character Info → Stats "Mana Regen" row was crediting bards with buff-sourced regen anyway; it now excludes it for bards.
- **Other players' illusions no longer all show as your illusion clicky** — an illusion cast by anyone else logs only "\<name>'s image shimmers." with no race, and ~34 illusion spells share that text. If you carried a single illusion clicky (a Mask of Deception is the common one), every other player's illusion — any race, any class — resolved to *your* clicky's spell in the buff and NPC-target overlays. Other players' illusions now show as one generic "Illusion" timer with the correct 6-minute countdown; your own self-cast illusions still resolve to the specific race.

## v0.20.1 — 2026-08-25

Two overlay fixes: alert text lands where you put it, and a crash that could turn an overlay into a black box.

### Fixes
- **Alert alignment no longer pushes the stack to the screen edge** — v0.20.0's alignment change made unpinned alerts stack hard against the left edge of the screen instead of the centered column they've always used. Alerts stack centered again, and alignment positions each alert against its neighbours rather than against a screen edge.
- **A default overlay position now honors your alignment setting** — with a default position set, the alert stack always grew rightward from that point no matter which alignment you picked, so "Center" looked stuck on left-aligned and per-trigger alignment appeared to do nothing. The stack now anchors on the point the same way pinned alerts and the Settings positioning card always have. Left alignment is unchanged; if you use Center or Right with a default position, your alerts will shift to sit on that point.
- **Overlay windows no longer turn into a black box** — a render error inside an overlay took down its entire window and repainted it solid black until the app was restarted. Overlays now catch the error and show a retry panel with the message instead. The known trigger is fixed as well: targeting an NPC that shares its name with another database row — the lizards in the Lost Temple of Cazic Thule, among others — could crash the NPC overlay when one of the matching rows had no special abilities.

## v0.20.0 — 2026-08-25

Gear Upgrade Finder gets a weapon-style preference for dual wield vs. two-handed builds, spell-timer tracking scope gets more accurate, and the game database is refreshed against the latest Project Quarm dump.

### Highlights
- **Weapon style filter for the Gear Upgrade Finder's Primary slot** — classes that never switch hand styles regardless of stats (a dual-wield rogue won't equip a stat-better 2H) can now filter Primary-slot suggestions to Dual Wield or Two-Handed only, on both the by-slot finder and the Overview sweep.
- **More accurate spell-timer tracking scope** — the buff/detrimental overlays' "Anyone" scope now also covers detrimentals (mez/tash/etc.), gated by the class filter, so a raid enchanter can watch other enchanters' debuffs land the same way they already could for buffs. "Cast by Me" scope is tightened to match the exact target you cast on (when Zeal pipe data is available) instead of just the spell name and a time window, cutting down on other players' casts being misattributed to you.
- **Per-character scoping for buff/detrimental overlays** — timers can now be scoped to only the active character's own casts, in addition to the existing Self/Cast by Me/Anyone options.
- **CH Metronome per-position badge colors** — chain-heal position badges get distinct colors and a smoother exit animation.
- **Game database refreshed** — quarm.db rebuilt from the latest Project Quarm dump, correcting several items' proc effects, level requirements, tradeable (No Drop) flags, and vendor prices.

### Fixes
- 2H weapon detection in the Gear Upgrade Finder now correctly uses the item's weapon type instead of an inverted slot-bitmask check.
- Unpinned overlay alerts now honor per-trigger and default text alignment instead of always centering.
- Timer rows no longer show a remove button when they aren't clickable.
- CH Metronome's Timer Bar Fill opacity slider is respected instead of using a hardcoded value.
- CH Metronome's configured delay no longer distorts anchor-position acceptance.
- Signature-spell raid timers (Fling, Silence, Caustic Mist, etc.) prefer your live target for caster resolution again when it's a valid candidate, ahead of the cast-correlation fallback.

## v0.19.3 — 2026-08-17

A new Zone Lockouts overlay, App Backup now carries your overlay layout and settings across devices, and spell/timer accuracy fixes for raid signature spells and the spellbook.

### Highlights
- **Zone Lockouts overlay** — a dashboard panel and floating popout showing the active character's loot-lockout status for every raid-target boss in the zone they're currently in, at a glance. Requested on Discord as a follow-up to the Zones tab's Lockouts sub-tab.
- **App Backup carries your full setup on transfer** — exporting/importing a `.pqcb` bundle now also moves spell-timer thresholds, sidebar favorites, dashboard layout, popped-out overlay positions, and custom trigger sounds, instead of dropping everything but `user.db` and your EQ config backups on a move to a new device.
- **Signature-spell timers bind to the real caster** — raid alert timers for spells like Fling, Silence, or Caustic Mist (which only log the victim, never the caster) now correlate against the boss's own cast-start line instead of guessing from your current target, so they no longer break when off-tanking an add or with nothing selected. The NPC Timers tab also badges these "Cooldown" rows to tell them apart from ordinary debuffs.
- **Spell Checklist flags owned-but-unscribed scrolls** — cross-references your Zeal inventory export against every character's bags/bank so a scroll you already own (even on an alt) is badged instead of relying on a separate Inventory Tracker check, and hovering the badge now shows exactly where it was found.
- **Manual Fast/Normal toggle for respawn timers** — the Respawns overlay (dashboard card and popped-out window) now has a toggle to switch newly-started timers between Quarm's fast-respawn reduction and the full raw respawn time, for guild/raid-locked instances (e.g. Sebilis, Howling Stones) that run with the reduction disabled server-side but can't be automatically detected.
- Zones overview now shows each zone's minimum entry level, and an item's Drops From table shows a Min Lvl column when a source has a loot-level restriction.

### Fixes
- Potions no longer show up as Rechargeable in the Inventory Tracker (49% of matches were mislabeled); item detail's Charges row now badges the same recharge-eligibility heuristic.

## v0.19.2 — 2026-08-12

Native spell-timer detrimental timers now get their own fading-soon alert, alongside overlay chrome and reliability fixes.

### Highlights
- **Fading-soon alerts for native Detrimental timers** — debuff/DoT/mez/stun timers built directly from log lines (not just trigger-driven ones) can now sound/speak a fading-soon warning, via a new global default in Settings > Overlays.

### Fixes
- Discord Voice overlay window no longer leaks past app quit.
- "Fade When Inactive" no longer reveals Display Only overlay chrome (background/border/title bar) on hover.
- Spell Checklist's Mana column no longer misaligns for 0-mana spells (e.g. bard songs).
- Respawn Overlap list no longer reshuffles every second for mobs that died in the same logged second.
- Pinned buffs stay sorted to the top of the Buff overlay panel instead of falling back to remaining-time ordering.

## v0.19.1 — 2026-08-09

Progression Recap arrives on Character Info, alongside opt-in stacking for custom trigger timers and several overlay/timer reliability fixes.

### Highlights
- **Progression Recap** — a new first tab on Character Info shows rolling 7/30/90-day level, AA, spell, and skill progression, either for the viewed character or ranked most-active-first across all tracked characters. Active Days is now sourced from real login activity instead of milestone days, coin shows a full pp/gp/sp/cp total alongside a signed colored change, and an embedded Loot panel (search/zone/type filters) covers only loot the character actually picked up, not groupmates' loot witnessed while grouped or raiding.
- **Opt-in "stack timers" for custom triggers** — a custom timer can now be set to give each firing its own independent bar instead of overwriting the existing one on a repeat match (e.g. respawn timers for multiple mobs sharing a name).
- **Timer Bar Fill opacity slider** — the Faded/Solid/None presets are joined by a 0–100% slider for exact control, shared across the Buff, Detrimental, Custom, and Respawn overlays.
- **Maps** — a new toggle keeps POI pins (zone lines, succor points) fully visible as elevation changes, instead of fading them along with geometry.

### Fixes
- The target overlay and trigger engine's detrimental-timer fallback now also infer target from the player's own pet landing a hit or an NPC hitting the player, so a Linux/no-ZealPipe target no longer stays pinned to whatever was last conned until the player's own attack lands.
- Self-only buff/custom timers (procs, self-buffs, self-cooldowns with no target text in the log) no longer glue to the current combat target and vanish when an unrelated mob dies.
- Buff timers that share landed-text with sibling spells (e.g. Savage Spirit's family of six) no longer duplicate when a broad trigger-pack rule fires on the same line.
- Trigger-driven and spell-landed timers for the same cast no longer show as duplicate rows when EQ's mid-sentence and sentence-initial casing differ.
- Respawn timer bars now sync their fill opacity with the shared Buff/Detrimental/Custom setting instead of using a hardcoded value.
- The DPS overlay popout gained the End Parse button already present on the dashboard panel.
- Anc: Rytan's Dirge of Death and the LoY-quested Aria of Innocence/Asceticism no longer show up as permanently "missing" on the spell checklist.

## v0.19.0 — 2026-08-04

Live Maps arrives — zone geometry, live player position, and user-installed map pack support — alongside a Discord Voice overlay, per-zone loot lockouts, and reliability fixes.

### Highlights
- **Live Maps** — a brand new Maps feature: rendered zone geometry (walls, floors, depth-tinted contours) parsed directly from EQ client files, a standalone Maps page and per-zone Map tab, live player position via the Zeal pipe, a popout overlay window, user-authored annotations/markers (also written to the in-game `/map`), NPC spawn points with patrol routes and trap markers, and support for rendering a user-installed Brewall-style map pack as a third display mode alongside Outline and Detailed.
- **Discord Voice overlay** (#150) — embed a StreamKit voice-channel overlay via popout window, with multi-link support, adjustable content-area transparency, and full Pop Out All / Close All Popouts integration.
- **Zone Loot Lockouts** — a new sub-tab shows every character's loot-lockout status for a zone at a glance, alongside log-based backfill for the Lockout Tracker.
- **CH Chain possible-miss detection** now also catches interrupted casts, not just missing heal-landed confirmations.
- **Discord webhook trigger action** — triggers can fire an outbound Discord webhook post directly, alongside existing overlay/audio alerts.
- Item and NPC detail panels gained sortable source tables and a vendor inventory section, and split into sub-tabs; spells now show Resist Mod and native hover tooltips for NPC signature/proc spells.
- Log Feed search is now find-in-view (jump-and-highlight) instead of a destructive filter.

### Fixes
- Mapgen now recovers freestanding walls its boundary-edge detection couldn't see (e.g. the Sseru maze), and height-bar/pack-alignment logic across Maps was tightened up.
- Spell Timer overlays no longer dual-fire detrimental timers that share land text across a spell family.
- Settings > Spell Overlays now correctly wires into the real popout timer windows instead of a disconnected preview.
- Trigger timers bind to the current combat target instead of going orphan and getting wiped by an unrelated kill.
- Raid-boss detection in zone lockouts/loot tracking is corrected, with structural-confidence overrides for two zones that needed them.
- Tradeskill recipe display now prefers a race-open container for its label, fixes a race-restriction check that only looked at a recipe's first container, swaps the Fletching 202–268 line for cheaper arrow farming, and excludes non-consumed tools from recipe product results.
- Shopping List vendor coordinates now display in the correct Y, X order to match in-game `/map` convention.
- File-import paths (trigger packs, map packs, etc.) now cap decompression size and body limits.
- Log parser timers now guard against log/system clock skew.
- The Characters nav section's "Spells" item is renamed to "Spellbook" to disambiguate it from Database > Spells.

## v0.18.0 — 2026-07-27

A new developer-mode Spell Emote Customizer arrives alongside trigger category export and a CH Chain possible-miss fix that eliminates false flags in large raids.

### Highlights
- **Spell Emote Customizer** — developer-mode users can now edit client-visible chat emotes in `spells_en.txt` (Settings > Developer > Spell Emotes, or inline on the Spells page) to disambiguate shared emotes like slows' " yawns." or add one to a spell that ships with none (e.g. Divine Aura). Overrides are stored in user.db, survive a server patch republishing `spells_en.txt`, and offer a per-spell field-level diff view.
- **Pre-existing customization detection** — hand-edits to `spells_en.txt` made before ever using the customizer are now detected on first bootstrap and offered for import (per-spell diff, Import All, or Not Now) instead of being silently adopted as the "pristine default" and wiped by the next server patch.
- **Linked trigger flagging on emote edit** — editing a spell's emote now surfaces any trigger whose regex was written against the old text (like the built-in Caustic Mist / Putrefy Flesh trigger) and proposes a diff to apply, never an automatic rewrite.
- **Trigger category export** — a category (e.g. "Raid Triggers") can now be exported as its own shareable trigger pack via a per-category Export button, instead of only export-all-or-nothing.

### Fixes
- CH Chain possible-miss detection now confirms casts by caster identity instead of by target, fixing false-positive flags in multi-cleric raids where every cleric heals the same tank — verified against a real 6-cleric VT log (378 false flags and 200 misattributed confirmations down to 0).
- The Spells page "customized" badge and "Revert to default" now work for any emote that differs from default, not just ones with a formally tracked override (e.g. a pending import awaiting review).
- The Caustic Mist raid alert now also covers Putrefy Flesh, which shares an identical landed-on-other log string.

## v0.17.9 — 2026-07-24

Reliability fixes for CH Metronome, CH Chain, Gear Upgrade Finder, and App Backup import.

### Fixes
- CH Metronome now confirms "CAST SENT" from the player's own cast-begin log line instead of inferring it, so a slow or missed cast is no longer silently marked as sent.
- CH Chain's possible-miss grace-period bump no longer re-triggers a CH Metronome alert it already fired.
- Gear Upgrade Finder excludes an item that isn't actually obtainable, lists an inline source for each suggestion, and now defaults its results to sorting by score.
- App Backup import no longer risks corrupting a restored user.db when a stale `.db-wal`/`.db-shm` file is present from a previous machine — it's moved aside before the swap.

## v0.17.8 — 2026-07-22

Alert mute bells reach every overlay, a hardware-acceleration toggle for the black-screen overlay bug, and a more reliable CH Chain possible-miss detector.

### Highlights
- **Alert mute bells everywhere** — the per-overlay mute toggle first shipped for CH Metronome is now on Buff, Detrimental, Custom Timer, and Respawn overlays too, so any popped-out overlay can silence its own alert sounds independently.
- **Hardware-acceleration toggle** — an opt-in Settings switch works around the Electron black-screen overlay bug some users hit on certain GPU/driver combinations.
- **Monk Mend reuse timer** — Mend now has its own recast countdown alongside the other melee discipline timers.

### Fixes
- CH Chain possible-miss detection now keys off the heal's cast-begin instead of waiting for the heal-landed message, fixing missed/false detections at range and with Druid heals.
- Discipline buff and cooldown timers corrected against TAKP wiki source data across the Warrior, Monk, Rogue, Paladin, Shadowknight, Ranger, and Beastlord trigger packs (quarm.db's own values don't match what the server actually enforces).
- Settings page no longer flickers between "Saving..." and "Saved" on quick successive autosaves.

## v0.17.7 — 2026-07-20

A new Faction Tracker arrives alongside CH Chain possible-miss detection, a second local TTS provider, and a "what's new" changelog popup.

### Highlights
- **Faction Tracker** — per-character tracking of every faction ever killed toward or /con'd, with a persistent 9-segment /con disposition bucket bar, best-effort point estimates from resolved kills and exact quest-turn-in deltas, and log backfill support.
- **CH Chain possible-miss detection** — Cleric Complete Healing casts (and optionally Druid Superior Healing) are now watched for their heal-landed confirmation text; if it never arrives, the CH Chain overlay bar renders red instead of silently expiring.
- **Kokoro TTS** — a second local text-to-speech provider alongside Piper, talking to a self-hosted Kokoro-FastAPI server over HTTP.
- **"What's New" popup** — a one-time popup after an update listing every release since the version last seen, plus a full version history in Settings > Changelog.
- **CH Metronome audio/TTS alerts** — optional sound or spoken cues for countdown start and "cast now," independent of whether either metronome overlay is open.
- **Zone drop pagination** — the Drops tab now pages past the previous 500-item cap instead of silently truncating.

### Fixes
- VT Lucid Shards no longer show up as 1H Slashing weapons in the item browser.
- Noted Grimling Forest as an easier farm for the Acrylia Caverns Lucid Shard (VT key component).
- The respawn timer overlay now skips EQEmu's script-controlled 19-day sentinel value on raid bosses instead of showing a bogus 19-day countdown.
- The CH Metronome now keeps advancing off other slots' callouts when the watched cleric misses a cast, instead of stalling indefinitely.
- The tradeskill trainer's "already trained to the limit" reply no longer falsely fires the Incoming Tell trigger.

## v0.17.6 — 2026-07-19

Fixes for the CH Metronome overlay and the NPC overlay's boss-variant lookup.

### Fixes
- CH Metronome overlay and dashboard panel now share the same learned chain-call-number state, fixing cases where the popped-out overlay would stop flashing reliably (or need to relearn from scratch after every reopen) even though the CH Chain window kept counting normally.
- NPC overlay no longer picks up decoy/placeholder `race=127` rows when looking up boss variants, which could previously outrank the real boss's stats (e.g. Rhag'Mozdezh) in the lookup.

## v0.17.5 — 2026-07-18

Fixes another cause of log tailing silently freezing until restart.

### Fixes
- The log tailer now detects when the active eqlog file is deleted and recreated at the same path (e.g. clearing a corrupted log) and reopens it, instead of silently freezing on the old file until PQ Companion is restarted.

## v0.17.4 — 2026-07-18

Tradeskill leveling gets curated Recommended paths, and a batch of accuracy fixes lands for gear upgrades, NPC immunities, and log tailing.

### Highlights
- **Curated tradeskill paths** — the leveling planner's DB-derived solver is replaced with a hand-curated Recommended path per trade (cross-verified against quarm.db and real drop/fishing/forage tables), plus a persistent, searchable Custom path across all 12 disciplines.
- **Trigger overlay Monitor shortcut** — the overlay text action now deep-links to Settings > Overlays' monitor picker.

### Fixes
- Gear Upgrade Finder now nets out the equipped offhand's stats when scoring a 2H weapon candidate, instead of scoring it as a pure upgrade.
- Ranged-spell immunity ("belly caster") now shows up on overlay badges and the clipboard tag list, matching the NPC info tab.
- Fixed a race where a kill notice's lockout write could stall the log tailer, intermittently freezing Roll Tracker and other live features until restart.
- Archive & Trim now refuses to run while the log is still being actively written to, preventing corruption of the live tail.

## v0.17.3 — 2026-07-16

Lockout Tracker auto-captures from kill notices, log backups get smaller, and the threat meter picks up a batch of combat-parsing accuracy fixes.

### Highlights
- **Lockout auto-capture** — lockouts are now recorded the instant a kill notice lands, instead of waiting for a manual `/sll`; `/sll` still overwrites with authoritative second-precision data on the next snapshot.
- **Smaller log backups** — Archive & Purge now writes a compressed `.bak.zip` instead of a raw text copy, and a new Export Debug Logs button (Settings > Advanced) bundles the app's logs into one file for bug reports.

### Fixes
- The personal threat meter now credits a successful Taunt (it was silently dropped before).
- Two-word attack verbs like "harm touch" no longer mis-parse into a garbled phantom mob name, and Harm Touch's real damage is now credited to threat.
- NPC search no longer filters out real named/scripted mobs with a `#` prefix as placeholders.
- Self-authored raid chat tells are now parsed correctly instead of being silently dropped.

## v0.17.2 — 2026-07-15

Tradeskill leveling gets per-stage detail, the threat meter models more real combat behavior, and copy buttons round out Roll Tracker and Combat History.

### Highlights
- **Tradeskill per-stage detail** — the leveling planner now shows each stage's ingredients, success chance, and success% inline, and Custom mode is now a distinct, resettable view for routing around excluded recipes.
- **Rogue Evade threat modeling** — the personal threat meter now accounts for Evade rescaling your current target's hate when you vanish from combat.
- **Raid threat departure reset** — a raid member's hate zeroes out when they leave the zone (evac, succor, CoTH, portal).
- **Roll Tracker: Copy Pick Order** — copy the full roll ranking, not just the winner, to paste in game.
- **Combat History copy button** — copy a per-fight DPS summary straight from combat history.
- **Recipe holdings display** — the recipe browser shows owned quantity with an expandable breakdown across storage locations.

### Fixes
- Roll Tracker now recognizes tier letters glued directly onto roll numbers.
- Wishlist watch alerts filter out focus/clicky procs and correctly enumerate multi-character wishlists.
- Hate modifiers (Subtlety AA, Visage) no longer shrink aggro-shed spells like Concussion.
- EQ clipboard paste is capped at a unified 400 characters across all copy buttons, matching the game's actual limit.
- Class spell checklist no longer flags innate/AA-only spells as missing from a vendor.

## v0.17.1 — 2026-07-12

Fixes a Pop Out All overlay regression from the previous release.

### Fixes
- Pop Out All now reopens the overlays you last popped out individually, instead of whatever's currently visible on the dashboard.

## v0.17.0 — 2026-07-12

Side-by-side item comparison and fully-featured Custom Timer overlay windows headline this release, alongside wishlist alerts, macro reorganization, and a long list of fixes.

### Highlights
- **Item Compare** — compare items side-by-side, or against a character's currently equipped item, right from the item detail view.
- **Custom Timer Windows** — named custom timer overlays now have full dashboard parity: support for multiple windows, a Timer Groups UI, per-trigger pin to keep timers atop other overlays, and a working close button.
- **Wishlist alerts** — get notified when a wishlisted item shows up in your combat log.
- **Recipe inventory status** — the recipe browser now flags which components you already have versus what's missing.
- **Ring War signature-spell warnings** — recast alerts for raid boss signature spells.
- **Sidebar favorites** — pin frequently used nav items to the top of the sidebar.
- **Macro move/copy** — move or copy macros between pages, with a Replace option alongside Swap on slot conflicts.
- **Pop out all overlays** — one-click toggle in the sidebar to pop out every overlay at once.
- **Overlay text alignment** — left/center/right alignment for pinned overlay text alerts.
- **Stat overage display** — character page shows how far your gear pushes a stat past the level cap.

### Fixes
- Installer no longer wipes the updater cache mid-update.
- NPC overlay now surfaces script-spawned NPC variants that name lookup was missing.
- Item Compare's Add Item button stays reachable as the compare list empties out.
- Spell search now includes NPC-only spells in global search and the All Classes filter.
- Respawn timers retry `#`-prefixed `npc_types` names.
- Log parser no longer breaks when the active eqlog file is deleted or renamed while being tailed.
- Raid signature-spell alerts no longer stack when a boss AE-casts.
- Overlay no longer misguesses a raid boss's variant based on pulled position.
- Group Member Died trigger no longer misfires on 3+ word victim names.
- Wishlist alert config stays hidden until its master toggle is on.
- Roll Tracker recognizes x11-style suffix shorthand in loot calls.
- Log feed replay play/stop buttons no longer get stuck at 10x playback speed.
- Replay dispatch now uses real time so timers don't expire on arrival.
- Target overlay no longer gets yanked off a manually-selected PC by DoT combat lines.
- Fading-soon TTS alerts now correctly resolve capture groups.
- Piper TTS playback now queues so overlapping triggers don't talk over each other.
- Threat now credits hate from a superseded pending cast instead of dropping it.

## v0.16.1 — 2026-07-08

Local neural text-to-speech arrives with Piper support, plus a redesigned
macro editor and cultural-recipe awareness for tradeskills.

### Highlights
- **Piper TTS** — hook up a locally-installed Piper neural voice for trigger
  text-to-speech alerts. PQ Companion detects your Piper install, spawns it
  to synthesize speech (with a warm-process mode to avoid cold-start lag),
  caches generated audio, and falls back to the browser's built-in voice if
  anything goes wrong. Configure it from Settings → General.
- **Macro editor redesign** — the in-game macro grid now matches
  EverQuest's actual 2-column social layout, with drag-to-rearrange slots
  and a one-click reset for page 1 defaults.
- **Cultural recipes** — the recipe browser and Tradeskill Leveling planner
  now flag race-locked cultural recipes so you don't get steered into a
  combine your character can't perform.

### Fixes
- Key Tracker now counts keys on your key ring as keyed, not just
  inventory copies.
- Gear Upgrade Finder remembers your sort order across tab switches, and
  Flowing Thought headroom only counts a worn copy.
- Tradeskill success chance now reports the failure floor at max skill
  instead of your current skill.
- Maelin's Concoction skill-up buff only applies to the failure-path
  skill-up chance, matching its actual effect.

## v0.16.0 — 2026-07-06

A big tradeskill release: plan the cheapest path to max skill, see your
odds on every combine, plus new Bandolier and Macro editors and a deeper
character stats view.

### Highlights
- **Tradeskill Leveling** — a new page that builds a step-by-step plan to
  raise any tradeskill to your target, picking recipes by skill-up band and
  total cost. Choose "fastest" (fewest combines) or "cheapest" (least plat),
  and it factors in the cost of sub-combines you have to craft along the
  way, warning when a step pulls in a different tradeskill.
- **Combine success chances** — the recipe view now shows your success and
  failure percentage for each combine from your skill and crafting-stat
  gear, including the trivial breakpoint where you can no longer fail, plus
  a skill-up chance estimate. Jewelcraft/Alchemy/Poison Mastery AAs and
  Maelin's skill-up buff are applied automatically.
- **Tradeskills tab** — characters now show their trained tradeskill values,
  read from the Zeal 1.4.3 export.
- **Bandolier & Macro editors** — now available to everyone. Edit
  weapon-swap bandolier sets (guarded to gear you actually own and can
  equip) and your in-game social macros directly, including a new
  `/cancelbuff` builder that turns a buff search into ready-made
  cancel-by-name macro lines.
- **Tanking view** — the character Stats tab now splits avoidance vs.
  mitigation, models the mitigation softcap and melee hit chance, and folds
  in Combat Stability and Agility AAs.
- **Clearer stat bars** — base attributes now show their base value plus the
  green AA bonus separately, with a tooltip explaining the source.
- **EQ client check** — Settings now version-checks `eqw.dll` (EQW-TAKP)
  alongside the existing eqgame.dll / Zeal check.

### Fixes
- An empty tradeskill leveling plan no longer black-screens the page.
- Custom trigger alerts now show the captured target in the alert text, not
  just triggers from imported packs.
- The regex editor accepts Go inline-flag patterns (e.g. `(?i)`) instead of
  marking them invalid.
- Buff stat bonuses now scale with your level, so buffed HP and similar
  stats match in-game values more closely.
- Food and drink stats are now applied to your equipped stats.
- Distinct items that share a name stay visible in search and gear upgrades
  instead of collapsing into one.
- Copied target stats no longer include crowd-control immunities.
- The spell-modifiers view returns empty instead of erroring when no Quarmy
  export is present.

## v0.15.5 — 2026-07-04

A fix for custom trigger sounds playing two or three times.

### Fixes
- Custom trigger sound files no longer play multiple times — and cut off
  mid-sound — when a trigger fires. The app's internal audio scheme now
  serves sound files with proper range support, so each alert plays exactly
  once. This only affected people who replaced the built-in text-to-speech
  with their own audio files; text-to-speech alerts were never affected.

## v0.15.4 — 2026-07-03

Start-over controls, plus a fix for a phantom "Everquest" character tab.

### Highlights
- **App reset** — a new "Danger zone" in Settings → EQ Config Backups can wipe
  PQ Companion back to a clean slate. *Reset app data* clears your tracked data
  (characters, chat, loot, triggers, tasks, notes, flags, combat history) but
  keeps your settings and EQ folder path; *Factory reset* also clears settings
  and reopens the first-time setup. Both ask you to type `RESET` to confirm, and
  your old data is set aside for recovery. Your EverQuest game files and logs are
  never touched.
- **Clearer app import** — moving your setup to another device now imports in one
  obvious "Import & restart" step instead of a confusing multi-stage prompt.

### Fixes
- Chat History and Loot Tracker no longer show a phantom "Everquest" character
  tab. It came from the log EverQuest writes at the login/server-select screen;
  that file is now ignored during character discovery.

## v0.15.3 — 2026-07-03

Copy a target's stats to your clipboard, plus spellbook checklist accuracy fixes.

### Highlights
- **Target overlay** — a new button copies the current target's stats to your
  clipboard, formatted to paste straight into EQ chat (capped so it fits the
  in-game input limit).
- **NPC caster summary** — the caster signature now includes recast time, AE
  flag, and resist type for a fuller at-a-glance read of an NPC's spells.

### Fixes
- Spell Checklist no longer flags owned Enchanter enchant-ore spells (Enchant
  Clay/Silver/Electrum, etc.) as missing — it now matches your spellbook by
  name when server spell ids have drifted, and hides the non-scribable "Mass
  Enchant" duplicates that could never be learned.
- Summon Item spell effects now resolve to the actual item name instead of a
  raw id.

## v0.15.2 — 2026-07-02

Lockout unlock times at a glance, plus overlay and trigger-audio fixes.

### Highlights
- **Lockouts** — each active lockout now shows the absolute unlock date and
  time in your local timezone (e.g. `07/04 3:25 PM`) right next to the live
  countdown, so you can see exactly when something frees up without doing the
  math. Hover for the full date/time.

### Fixes
- Idle spell-timer overlays now reliably fade their placeholder text, with a
  self-healing pass that clears overlays that previously stayed stuck.
- Fixed trigger sounds occasionally duplicating by adding a single-owner
  playback gate.

## v0.15.1 — 2026-07-02

A broad stability, performance, and security hardening pass, plus trigger
action templates, bulk editing, and non-destructive pack updates.

### Highlights
- **Trigger action templates & bulk editing** — apply a saved action template
  to many triggers at once, convert TTS alerts to sounds in bulk (including
  timer alerts), and pick exactly which triggers a bulk edit touches.
- **Non-destructive pack updates** — when a built-in trigger pack ships
  changes, a review panel on the Packs tab shows a per-field diff and lets you
  preserve your customizations or reset to the new defaults, install by
  install.
- **Spell quick-view tooltips** — hover any spell-effect link (and the focus
  badges on gear upgrades) for an instant summary without leaving the page.
- **Per-monitor default overlay text** — the Default Overlay Text Position
  setting now includes a monitor selector for multi-display setups.

### Fixes
- Gear upgrade scores and character-info stats no longer count Ammo-slot
  items, and the Ammo slot explains why it isn't scored.
- Add Proc effects now resolve to real spell names, and the Player Size
  wording is corrected.
- The loot list no longer flickers on reload, drops a stray tab-bar
  scrollbar, and caps how many rows it renders.
- Item search clears a stuck "Searching…" state on short queries or reopen,
  and search terms escape all LIKE wildcards so special characters match
  literally.
- Zone NPC lists no longer pull in collision/placeholder NPCs, and NPC
  locations correlate zone and coordinates correctly.
- Combat-log fights get unique keys so history navigation tracks the right
  fight, and deleting a character now removes its child records.
- The overlay-text position picker starts at the global default, and a
  recovery dialog now appears if the backend fails to start.
- Numerous performance and reliability improvements to the combat meter,
  overlays, database pools, config writes, and backup handling.

## v0.15.0 — 2026-07-01

Text-to-speech gains an adjustable voice rate, and Settings is reorganized
around a grouped side navigation.

### Highlights
- **Text-to-Speech Voice Rate** — a new global speed control under Settings ›
  Overlays speeds up (or slows down) every spoken alert, with a Test button
  that previews the rate live before you save.
- **Redesigned Settings** — the crowded top tab bar is replaced by a grouped
  side navigation, and a new Accessibility section gathers high-contrast mode,
  app zoom, and per-overlay font/zoom sliders so each popped-out overlay can be
  sized independently.
- **Clickable links across overlays and the database** — items and spells in
  the NPC overlay, spawn-group members, lockout rows, and spell-modifier
  source/focus spells are now clickable and open directly in the database
  explorer, gated by a new "Clickable Links in Overlays" toggle.
- **DPS parse survives zoning and death** — your parse no longer resets when
  you zone or die; it ends only on a kill, after a configurable inactivity
  timeout, or when you discard it manually. A new discard button clears the
  meter while archiving the fight to Combat History.
- **Roll Tracker tiered grouping** — /random contests can be grouped with
  configurable presets and a custom editor, results render as contest cards,
  loot items are auto-suggested from chat, and you can add a manual item label
  and copy a paste-ready result summary.
- **Spell Modifiers — full focus coverage** — the Spell Modifiers tab now
  surfaces every worn focus effect (spell damage, healing, resists, and more),
  not just the ones Resolve applies.
- **Raid threat estimation on by default** — the Threat Meter's raid-aware
  mode ships enabled, with its settings moved into Settings › Overlays.
- **Fractional trigger timers** — timer durations and refire cooldowns now
  accept fractional-second values.

### Fixes
- Spell Modifiers focus limit numbering is corrected (SPA 139/141/142), and
  haste focuses now honour the minimum-cast-time limit (SPA 143).
- The Roll Tracker buckets rolls by their full Min–Max range instead of the
  maximum alone, so overlapping ranges no longer merge.
- Duplicate trigger alert sounds that fired from the same log line are
  collapsed to a single play.
- Open overlays are snapshotted before shutdown, so "restore overlays on
  launch" works even when quitting from the window's close button.

## v0.14.1 — 2026-06-28

A Planes of Power flagging tracker arrives, and the Threat Meter gains a
raid-aware estimation mode.

### Highlights
- **PoP Flagging Tracker** — a new tool that tracks your Planes of Power
  progression as a step-by-step checklist with an interactive dependency
  graph. Each flag is classified and colour-coded by step type (kill, turn-in,
  zone, etc.), locked steps stay locked until their prerequisites are met, and
  progress can be seeded from a Seer paste-in or detected live from your log as
  kills happen.
- **Threat Meter — Raid mode** — a new Solo/Raid overlay toggle that models
  taunt in raid settings (drops the default solo tank boost), registers
  hate-modifying buffs cast on you by other players, and detects successful
  taunt emotes.

### Fixes
- Charm-pet damage now attributes correctly to its owner on the DPS meter —
  leading-article casing is canonicalized, Zeal's target-pet-owner label is
  honoured, and self-healed druid pets bind properly.
- Threat estimates are more accurate: spell-cast hate now applies on
  land/resist rather than cast-begin, stun-nukes add standard hate, and feign
  death no longer leaves residual hate on raid mobs.
- Mob name casing no longer splits hate tracking across solo and raid mobs.
- PoP flag checklist no longer resets checked flags during an async load race,
  blocks manually completing a locked flag out of order, and handles locked
  flags gracefully without a full-page error.
- Navigation to graph-heavy (xyflow) pages no longer lags — routing is now
  synchronous.

## v0.14.0 — 2026-06-26

Four new tools arrive — Threat Meter, Trader Tracker, Resist Calculator, and
Charm Pet Finder — and triggers gain multi-format import.

### Highlights
- **Threat Meter** — a personal, per-mob hate estimator built from your own
  log lines (damage, spell aggro, hate-modifying buffs, heals, and feign
  resets), with a live rolling-window hate-per-second readout. Surfaced as an
  overlay with a dashboard card and pop-out window.
- **Trader Tracker** — infers your Bazaar sales by diffing your Trader's
  Satchel between inventory exports, so you can see what sold while you were
  away.
- **Resist Calculator** — estimates a spell's land chance against any NPC,
  including a resist-debuff section and a searchable NPC target picker.
- **Charm Pet Finder** — lists charmable NPCs per zone, class, and spell,
  ranked by DPS with land-chance and level-cap warnings.
- **Multi-format trigger import** — a unified Import Triggers wizard that
  detects and previews GINA, EQNag, EQLogParser, and PQ Companion trigger
  packs before committing them into a category.
- **Per-trigger refire cooldown** — an anti-spam lockout, plus a separate
  repeat-audio cooldown, to tame bursts of duplicate alerts.
- **Trigger "Copy to Clipboard" action** — fire a trigger that copies text
  straight to your clipboard.
- **Log Feed** — right-click any line to "Play from this point", an opt-in
  "Raw lines" toggle so live search finds any line, and replay file/date/time
  selections now persist as you navigate.
- **Custom timers & overlays** — per-trigger timer bar colors with a global
  appearance setting, a bar-color picker on quick-add, optional overdue
  reminders for expired timers, NPC overlay target pin/lock, and overlays now
  restore on launch.
- **Items** — item details show weapon damage ratio; character stats now
  include natural (level/race) HP regen.

### Fixes
- The main window now keeps its size and position on a secondary or
  mixed-DPI monitor on Windows.
- Mez/charm/root break triggers no longer play multiple stacked sounds for a
  single break, and trigger sounds no longer cut off mid-play.
- GM-only items (e.g. the Red Glowing Robe) are hidden from item queries and
  gear upgrade suggestions.
- Flowing Thought totals now count flavor-named worn FT effects.
- Log Feed browse search is fast and cancellable on large logs.
- Spell-detail effect ranges and resist magnitudes now scale correctly with
  level and respect the PoP era cap.

## v0.13.7 — 2026-06-21

Respawn timers now start for DoT and swarm-kited kills.

### Fixes
- Respawn timers now start when a mob dies with no melee killing blow — e.g.
  a bard DoT-kiting a swarm. Project Quarm logs these as "<name> died.", which
  the previous build didn't recognise, so those kills started no timer. Both
  "<name> died." and "<name> has died." are now counted as kills.

## v0.13.6 — 2026-06-20

Richer Players tracking, per-overlay positioning, and a batch of combat/loot fixes.

### Highlights
- **Players page — manual identity & guild overrides** — fill in class, level, and
  race for anonymous players yourself, and set a player's guild from a dropdown of
  guilds you've already seen, so your roster stays accurate even when /who hides details.
- **Players page — class-colour accents & "active within" filter** — each row now
  carries a class-coloured accent line, and a new filter narrows the list to players
  seen within a chosen time window.
- **Overlays — "Move" mode** — every overlay gets a dedicated move mode for dragging it
  into position, separate from resizing.
- **Overlays — per-overlay monitor picker & aligned settings** — pick which monitor each
  overlay lives on, with a tidied, aligned settings grid across all overlays.
- **Roll tracker — settings persist** — the winner rule, mode, and timer now carry over
  between sessions instead of resetting each launch.

### Fixes
- DoT and swarm-pet kills now start respawn timers — deaths logged as "X has died."
  are counted as kills.
- The Chat History feed no longer flashes or jumps to the top when new lines arrive.
- Class titles (Phantasmist, Hierophant, …) are coloured correctly on the Players page.
- Loot pools specific to an NPC now rank above shared spell/cash pools.
- The gear browser's No Drop filter and badge no longer read inverted.
- Per-overlay Reset buttons are now labelled instead of an ambiguous crosshair icon.
- Overlay settings panels fit their content, and the gear paper-doll neck row is fixed.

## v0.13.5 — 2026-06-18

Reliable drag-and-drop everywhere, finer-grained gear upgrade targets, and a portable download for Wine/Proton users.

### Highlights
- **Drag-and-drop rebuilt** — reordering wishlist items, triggers, and character tasks now uses a pointer-based engine that works reliably on Windows, where the old drag handles were flaky or didn't work at all.
- **Gear Upgrade Finder — per-slot ear/wrist/finger targets** — each of your two ear, wrist, and finger slots is now scored separately, so an upgrade for one slot no longer hides behind what's already in the other.
- **Gear Upgrade Finder — clearer weights editor** — editing per-class stat weights now offers importance presets and shows save feedback, and proc/click effects are called out with their own badge.
- **CH metronome — Main/Secondary chain switch** — the Complete Heal chain overlay can be flipped between your main and secondary rotation right from the Overlays dashboard.
- **Portable Windows download** — every release now ships a `.zip` alongside the installer, for users who run PQ Companion under Wine/Proton on Linux (where the installer fails) or on locked-down machines. Unzip and run — note auto-update doesn't reach the zip, so re-download to upgrade.

### Fixes
- Only one copy of PQ Companion can run at a time now; launching it again focuses the existing window instead of starting a duplicate.
- Spell checklist now matches Zeal spellbook exports correctly when two spells share a name.
- AoE mez timers track each target separately and clear one break at a time instead of all at once.
- Alert sounds use a single 750ms de-duplication window, so a burst of matching lines no longer replays the same sound repeatedly.
- Tidied the priority-focus picker wording and the gear paper-doll layout after the charm slot's removal.

## v0.13.4 — 2026-06-16

A small fixes release tidying up the volume sliders and the equipment slot list.

### Fixes
- Volume sliders now use the same gold fill everywhere. The per-trigger volume controls previously fell back to each operating system's default color, so they looked different on Windows and Mac and didn't match the Master Volume slider in Settings.
- Removed the Charm equipment slot from the Gear Upgrade Finder and the Character Info gear view. Project Quarm's client has no charm slot, so it was never usable.

## v0.13.3 — 2026-06-16

The Gear Upgrade Finder stops suggesting items you can't actually get, plus inventory stack totals and a round of overlay and trigger refinements.

### Highlights
- **Gear Upgrade Finder — unobtainable gear filtered out** — NO RENT temporaries no longer appear as upgrades, and GM-only items (Sunset Home GM-zone vendor gear, the Scepter of Al`Kabor) are excluded. A new **NO DROP** toggle lets you hide items you'd have to farm yourself.
- **Inventory — stack totals** — searching a stackable item (e.g. Othmir Fur) now shows a per-character total and a grand total across all characters, above the individual stacks.
- **Overlays — Clear All Timers** — a new action in the Manage overlays dropdown wipes every active buff, detrimental, and custom timer at once, handy after switching characters so the old character's buffs stop lingering.
- **Triggers — Pet Spell Worn Off** — pet buffs wearing off now fire their own trigger instead of the player's "Spell Worn Off", so they're easy to tell apart. Existing Spell Breaks installs pick it up automatically.
- **Gear weights — ATK & Mana Regen notes** — both now carry a caveat note (ATK is soft-capped around 250, worn Mana Regen / Flowing Thought is item-capped at 15) and sit alongside the other situational weights.

### Fixes
- Self-targeted buffs that carry an HP cost — such as Ancient: Master of Death — now show in the buff overlay instead of the detrimental overlay.
- Respawn alert text-to-speech now pronounces "respawned" correctly; saved alerts using the old wording are migrated automatically.
- Scrollbars are wider and easier to grab.
- The app title is now properly centered in the title bar instead of sitting slightly to the left.

## v0.13.2 — 2026-06-15

Respawn and custom-timer alerts arrive, alongside a batch of Gear Upgrade Finder refinements.

### Highlights
- **Respawn alerts** — get an audio or text-to-speech heads-up the moment a tracked mob's respawn timer is ready, scoped to the zone you're currently in so you only hear what's relevant.
- **Custom timer alerts** — add a per-timer alert bell right from the Custom Timers quick-add form, with default alert behavior configurable in Settings.
- **Gear Upgrade Finder — hide crafted gear** — a new toggle (on by default) keeps tradeskill-made items out of upgrade suggestions.
- **Gear Upgrade Finder — Planes of Power gear** — turning on "Show PoP gear" now correctly surfaces level-65 Planes drops (e.g. Plane of Time loot) that were previously filtered out.

### Fixes
- Gear Upgrade Finder no longer suggests a LORE item you already wear for a second slot, or recommends unobtainable GM-event items (Soul Devourer, The Prime Healers Bulwark).
- Fixed a black screen when expanding a gear suggestion's sources, and tightened item-name alignment when the column is narrow.
- Spell timers now track clicky buffs whose "lands on you" text collides with another clicky.
- The "Group Member Died" trigger no longer fires when a pet kills an NPC.
- The triggers search/filter bar now stays pinned above the scrolling list.
- CH chain accepts DCH/RAMP heal tokens; the "Ramp" button is renamed "Secondary."
- The last log line is now flushed when the game goes idle, so the final event isn't held back.
- Hid the stray HPS Meter row in Settings → Overlays.

## v0.13.1 — 2026-06-15

A performance release: much faster startup, plus the Minimize to Tray
option now works.

### Highlights
- **Faster startup** — the app launches significantly quicker and no
  longer shows a multi-second black screen while loading; a brief
  loading splash appears instead.
- **Minimize to Tray** — the setting now does what it says: closing the
  window hides PQ Companion to the system tray (with a tray icon to
  restore it or quit) instead of quitting.

### Fixes
- The Items page no longer comes up blank on a fresh launch (it used to
  stay empty until you clicked another tab).
- Database browsing (items, NPCs, drops, vendors) is a little snappier.

## v0.13.0 — 2026-06-15

A large feature release: a new Gear Upgrade Finder, built-in quest
walkthroughs, a reworked trigger/regex system, custom timers, log replay,
and a rebuilt navigation layout.

### Highlights
- **Gear Upgrade Finder** — a new per-character, per-slot upgrade scanner
  that ranks gear with cap-aware stat scoring (it knows when a stat is
  already maxed vs. still scaling), editable per-class weights, an all-slots
  overview, and weapon/ATK/haste scoring. Pairs with a wishlist you can star
  upgrades into.
- **Quests** — self-contained quest walkthroughs are now built into the app:
  a Quests section in the database explorer, a Quests tab on item pages
  (rewards + turn-ins), and full quest-chain to-do lists for multi-step keys.
- **Trigger & regex rework** — triggers now support multiple regex patterns
  each (with per-row toggles), GINA-style `{c}`/`{target}` token
  compatibility, custom categories with drag-and-drop reordering, target-name
  capture into timers and alerts, and per-pattern timer overrides. Seven
  community trigger packs ship built-in, including class CC-break alerts.
- **Custom timers** — create manual countdown timers with their own dedicated
  overlay, including durations pulled from capture groups.
- **Log replay & browse** — replay historical log segments through the live
  pipeline to test triggers and overlays, plus a read-only Browse mode for
  viewing logs out of game.
- **Navigation rebuild** — the sidebar now has collapsible sections with
  character pages nested under each character, and smoother scrolling.
- **Overlay controls** — a global "Position overlays" mode and "Manage
  overlays" menu, a "Display only" click-through HUD lock mode, one-click
  reset to recover off-screen overlays, customizable trigger alert text style
  (color, glow, font, size), and optional fade-out of overlay chrome.
- **Player tracker** — per-player notes and a PVP flag, an audible + on-screen
  warning when a PVP-flagged player appears in `/who`, and automatic tracking
  of tells and group joins.
- **Combat meter** — a Combined (pooled) view, a "Last 20 mobs" rolling-average
  scope, expanded per-pet damage, and spell/melee crit counting.
- **Inventory** — hide empty bags by default, scope the tracker to imported
  characters, flat cross-character search, and an item Characters tab showing
  who holds an item.
- **NPC overlay** — a player info + timers tab when you target another character.
- **Settings** — settings now autosave as you change them (no more
  Save/Discard), plus a new About tab. Donations have moved to Ko-fi.
- **Planes of Power preview** — an optional `pop_enabled` toggle that gates the
  PoP-era level cap and content for testing ahead of the era launch.

### Fixes
- Drag-and-drop (reordering triggers, moving them between categories, and
  reordering the wishlist) now works on Windows — it was silently broken by the
  title-bar/sidebar drag regions.
- Buff-duration modeling corrected: SPA 137/141 focus limits enforced, AA
  duration extensions now apply to off-class clickies, and the Permanent
  Illusion override is honored.
- CH chain now matches your own shout/OOC casts; outdated pinned chain patterns
  are migrated.
- Combat meter now counts spell crits and the player's own melee crits.
- Spell timer overlays (detrimental, buff, CH chain) scroll again when popped out.
- Smaller fixes: spellset edit-state alignment, a log-replayer crash on stop,
  out-of-order quest search results, and a black screen when switching to a
  character with an empty gear slot.

## v0.12.3 — 2026-06-08

Trigger alert overlays now behave reliably on multi-monitor setups, with a
new monitor picker.

### Highlights
- **Overlay monitor** — on multi-monitor setups, a new picker in the Overlays
  tab chooses which monitor trigger alert text (and the positioning card)
  appears on. Single-monitor users see no change.

### Fixes
- Trigger overlay text positioning now works reliably across multiple monitors.
  The previous release stopped the app from freezing, but the draggable card
  could still vanish when dragged toward another screen, or never appear at all
  if the app was started on certain monitors — a side effect of the alert
  overlay stretching across every display, which doesn't map cleanly across
  monitors that use different scaling. The overlay is now confined to a single
  chosen monitor, so the card stays visible and lands where you drop it.

## v0.12.2 — 2026-06-06

Two overlay fixes: a multi-monitor positioning lockout and CH chain ordering.

### Fixes
- Setting a trigger's on-screen text position no longer freezes the app on
  multi-monitor setups. While positioning, the alert overlay spans every monitor
  and captures all mouse input, so if the draggable card appeared on a screen you
  weren't looking at (or behind a fullscreen game) every click was swallowed and
  the app seemed frozen. The card now opens centered on the monitor the main
  window is on, can no longer land in a gap between displays, and pressing Escape
  always cancels positioning no matter which window has focus.
- The CH Chain overlay now lists heals in the order they were cast instead of
  alphabetically. Chains that use letter-based call numbers were being sorted by
  name; bars are now ordered by cast time.

## v0.12.1 — 2026-06-05

A fix for NPC level display: range-spawning NPCs now show their full level range.

### Fixes
- NPCs that spawn within a level range (e.g. a Shissar Revenant at 50–54)
  previously displayed only their lowest possible level, which could
  mislead on level-gated mechanics like charm caps. They now show the
  full range (e.g. "50-54") everywhere a level appears: the NPC overlays
  (dashboard and pop-out), the Database Explorer NPC detail and list, the
  Zones NPC list, and global search.

## v0.12.0 — 2026-06-05

A raid-utility release: Complete Heal chain overlays, a Loot Tracker, a
multi-channel Chat History, and an automatic spell-shopping route planner.

### Highlights
- **CH Chain & Metronome** — track raid Complete Heal chains in real time:
  cast-to-land bars, live measured cadence, and a stall indicator, plus a
  personal metronome overlay. Both are first-class dashboard panels with
  their own Overlays toggles
- **Loot Tracker** — a dedicated page that logs drops as they happen, with
  clickable items (detail popup) and zones (jump to the Zone browser) (#135)
- **Chat History** — the Tell Tracker grew into a full multi-channel chat
  log with per-character tabs and chat-style conversation threads (#136)
- **Shopping route planner** — pick spells on the checklist and the app plans
  an efficient vendor shopping run: a greedy set-cover solver, distance-aware
  sourcing, Druid/Wizard teleports modeled as a Nexus hub, a Plane of
  Knowledge toggle, town exclusion, and alignment/start-zone ordering
- **NPC caster summary** — NPC pages and the NPC overlay now headline an
  NPC's class, key procs, and signature spells, with clickable proc spells;
  the overlay also gains an optional faction section
- **Rechargeable Items** — the inventory tracker adds a Rechargeable Items
  section, and limited-charge clicky items show their remaining charge count
- **Log Backfill** — unified into the Logs tab and now runs in the background
  with a bottom progress bar, plus a 30-day log trim and wizard-driven
  backfill
- **Navigation settings** — a new Settings → Navigation tab lets you hide and
  reorder sidebar tabs
- **Spell checklist** — added a spell-name search filter and per-spell
  selection for shopping runs
- **Gear layouts** — swap gear-display layouts between the Gear tab and the
  Inventory tab

### Fixes
- Ear, Ring, and Wrist slots no longer show empty for Zeal `_pq.proj` exports
  (format-1 equipment slot names are now normalized) (#137)
- Corrected Offense/weapon skill IDs used for the ATK rating
- Opening Chat History no longer black-screens with no chat rows, double-loads
  its spinner, or shifts layout on load
- Fixed a Primal Avatar crash from an empty buff-modifier resolution, and
  hardened the Spell Modifiers panel against bad resolutions
- Ambiguous Shissar/Brood self-lands now resolve to the correct targeted timer
- Duplicate-named bosses headline the strongest matching NPC and collapse the
  rest
- Switching between items/spells/NPCs/zones no longer flickers the detail panel

## v0.11.0 — 2026-06-02

A tradeskills release: a new Recipes browser, accessibility options, richer
character stat breakdowns, and a wave of trigger and overlay fixes.

### Highlights
- **Recipes browser** — new Recipes page in the database section, with full
  tradeskill recipe lookups, named combine-station containers, and a global
  favorite-recipes store; item pages gain a Tradeskills tab listing every
  ingredient
- **Accessibility** — app-wide zoom and a high-contrast text mode in Settings
  for readability (#130)
- **Spell checklist** — a "Where to get it" sources button shows where each
  spell can be acquired
- **Trigger captures** — regex capture groups can now be substituted into
  trigger action text (#132)
- **Character breakdowns** — hover popovers detail the sources of Haste, Spell
  Haste, Damage Shield, ATK rating, and HP/mana regen, replacing the laggy
  native tooltip (#128)
- **Per-overlay lock behaviour** — each overlay's locked-mode behaviour is now
  configurable in the Overlays tab

### Fixes
- Buff durations now use the EQMacEmu formulas, fixing Forlorn Deeds and other
  spells that showed incorrect durations (#131)
- Zeal `/outputfile` exports are recognized in both naming formats (#133)
- Fletching Mastery is no longer offered as an AA to non-ranger classes (#134)
- The trigger overlay no longer steals game focus, Set Position is recoverable
  on multi-monitor setups, and Escape reliably closes modals
- Instant-clicky spell timers no longer collide via item lookup
- Corrected NPC run-speed percentages
- Back navigation preserves search and drill-down state and steps through item
  selections across explorers
- Self spell timers clear correctly on your own death
- Duplicate-name items collapse in spell cross-references

## v0.10.0 — 2026-05-30

A big feature release: a new Lockouts tracker, character stats now computed from real Project Quarm formulas, NPC respawn timers, and multi-monitor overlay support.

### Highlights
- **Lockouts tracker** — new Lockouts page with live `/sll` countdowns, parsing loot and legacy lockouts per character
- **Character stats** — stats are now derived on the backend from real Project Quarm formulas (HP/mana/AC/resists), including AA passive stat bonuses resolved from the game data, instead of frontend approximations
- **NPC respawn timers** — new death/respawn timer overlay, with Quarm's fast-respawn reduction applied to death timers
- **Multi-monitor overlays** — the trigger overlay can span all monitors, and overlay windows can be dragged across monitors
- **Combat tab** — Combat Log and History merged into one sidebar tab with sub-tabs; game-generated pet names are now attributed to their owner in DPS
- **NPC overlay** — same-name NPCs disambiguated by zone and player position; wishlisted drops are highlighted in the loot section
- **Database explorer** — duplicate-name items and spells collapse to a single canonical row with links to the variants
- **Key tracker** — shows the bag/bank location of held key components
- **Window state** — the main window remembers its size, position, and maximized state between launches
- **Overlays** — locked overlays become interactive on hover for scrolling and per-row actions

### Fixes
- Overlay positions are preserved across auto-updates, and popout windows no longer flicker on open
- Fixed duplicate WebSocket connections racing on startup
- Charm spell timers are handled correctly — cleared on charm-break, kept when an unrelated mob dies, and no longer spawn phantom duplicates
- Other players' clickies and NPC self-buffs no longer flood the buff overlay
- Detrimental timers drop correctly when targeting a Zeal corpse
- Character Info resist order now matches the NPC overlay (MR/CR/FR/DR/PR), and the Defense skill uses the correct skill ID for AC
- Debuff trigger patterns broadened and bard song durations corrected across all class packs
- NPC run speed percentage and level-scaled movement spell range fixed; run speed now shows on the popped-out overlay
- Clarified confusing "Scheduled" labels in the config backup list

## v0.9.0 — 2026-05-28

A foundational update: the desktop runtime under the app has been refreshed to the latest stable version, closing out every known security advisory.

### Highlights
- **Runtime upgrade** — PQ Companion now runs on the latest stable version of Electron (the desktop framework). This brings a modern Chromium engine and Node.js runtime under the hood, which gives the app better rendering performance and access to newer web platform features. No outward behavior changes — everything should work exactly the way it did before, just on a more current foundation.
- **Security** — the runtime upgrade resolves 18 published Electron security advisories. As of this release, the app has zero known vulnerabilities across its entire dependency tree.

## v0.8.3 — 2026-05-26

SQL sandbox grows saved queries with import/export, bard song timers stop misbehaving, and item detail tabs hide empty source categories.

### Highlights
- **SQL sandbox** — saved queries with import/export of query packs; horizontal scroll for wide result sets; query persistence and per-tab history; new Quarm-slot example query
- **NPC overlay** — per-surface section visibility, so you can hide individual sections on the live overlay, the NPC detail page, or both
- **Item details** — Drops From / Purchased From / Foraged From / Ground Spawns / Tradeskills tabs hide themselves when an item has no entries in that category, instead of opening to an empty list
- **Installer** — uninstaller clears the auto-updater cache and optionally removes your user data (`~/.pq-companion`) on uninstall

### Fixes
- Bard song timers now use the correct base duration and apply item clicky timing rules consistently
- Log parser recognizes "You begin singing" for bard songs so timers start when the song actually starts
- Removed the stray Katta Castellum entry from the key tracker

## v0.8.2 — 2026-05-25

Developer mode lands with a guarded SQL sandbox, key tracker gets a sweeping quest rewrite, and the NPC overlay grows mana plus color-coded resists.

### Highlights
- **Developer mode** — hidden Settings tab unlocked by Ctrl+Shift+D, with a read-only SQL sandbox (guarded `/api/sandbox` endpoint), 10 curated starter queries, an interactive schema graph, and a curated Mermaid ER diagrams panel
- **Key tracker rewrites** — Howling Stones now uses the full Key to Charasis quest; Arx Seru uses the 4-shard Praesertum quest; Veeshan's Peak uses the full Key of Veeshan quest; Sleeper's Tomb accepts any one Velious talisman; Sebilis swaps Trakanon's Tooth for the Trakanon Idol quest. Hand of Glory (Charasis internal doors) added. Grieg's End and Grimling pens dropped from the tracker
- **Keyring** — tab is first and default; live-refreshes on `/keys` and infers upgraded stages as owned; corrected Lucid Shard zone mappings for the Vex Thal key
- **NPC overlay** — NPC max mana shown beside HP when > 0, resists reordered to MR/CR/FR/DR/PR with EQ-convention colour-coding, multi-field `special_abilities` entries (e.g. Rampage range) now parse correctly
- **NPC detail page** — new **Spells & Procs** section; long cast-spell lists collapse with a show-more toggle; Escape and outside-click dismiss ability popovers and modals
- **Zeal** — soft update notice and an `ExportOnCamp` warning when the setting is disabled
- **Settings** — EQ client version status panel (drops the unused `eqw.dll` row)
- **Backup Manager** — Open folder button in the header
- **Spell timers** — mez timer defers rendering until the spell actually lands; NPC names are normalized on kill match and unmatched kills are logged

### Fixes
- Quarm client-status detection uses `FileVersion` (not MD5) as the primary signal, so patch-day MD5 churn no longer flips users to "unknown"
- Triggers: positioning button is passive while a session is active, and the positioning card is reliably draggable
- Triggers: removed duplicate generic resist/interrupt rules from the Enchanter pack
- Spells: class spell list excludes disciplines and entries above level 60
- Installer pinned to per-user install so it stops defaulting to Program Files
- EQ-config backups directory moved to the user home with a migration from the legacy location
- `quarm.db` DSN now includes `immutable=1` so Program Files installs work without write access

## v0.8.1 — 2026-05-22

Wishlist gets collapsible sections, drag-reorderable cards, and a flat All Items view.

### Highlights
- **Wishlist sections** — each slot is now a card you can collapse via `+`/`−` or by clicking its header; drag the grip on the left to reorder cards. The layout (order + collapse state) persists per character.
- **Expand all / Collapse all** in the Wishlist toolbar — handy after a kill for quickly checking what's still on the list.
- **All Items view** in Wishlist — flat list of everything wishlisted across slots, with free-form cross-slot drag for prioritizing upgrades. Toggle Category / All items from the toolbar.
- One global ordering now backs both views, so reorders in either are reflected in the other.

### Fixes
- Character race displays "Iksar" / "Vah Shir" / "Froglok" instead of `Race 128` and the other post-Kunark race IDs.

## v0.8.0 — 2026-05-22

Wishlist, Keyring tracker, Live Buffs, and a sweeping rewrite of game-data enum labels.

### Highlights
- **Wishlist** — per-character wishlist tab with drag-reorder; star button on Items DB rows adds or removes entries
- **Keyring tracker** — per-character `/keys` snapshot with inventory fallback for keys not yet added to a keyring (Plane of Time, Vex Thal, Grieg's End)
- **Live Buffs** in Character Stats — buffs panel is now driven by the spell timer engine with swappable raid-buff presets per character; confirm-on-edit and remove-buff actions
- **Canonical enum catalog** — item types, NPC classes/races, zone types, slot/race/class bitmasks, bane types, body types, expansions, special abilities, tradeskills, and spell target types all flow through a single Go catalog served by `/api/enums`, with a new `enum-audit` CLI for verification. Many previously-wrong labels are corrected (NPC body types, post-PoP race/class hiding, Quarm-specific SPAs 160 + 500–504, spell target types 0/9/17)
- **Vex Thal zone-wide loot overlay** — zone-wide drops now show on every NPC in the zone, targeted by lootdrop id with pool names
- **Trigger packs** — full discipline coverage across all melee classes; new `dedup_key` field lets shared triggers across packs fire once; pack-grouped UI with collapsibles, pack filter, sort, and shared badge; Global Alerts folded into General Triggers; Gift of Brilliance added to Enchanter pack
- **Zeal version warning** — detects installed Zeal via crash-handler anchor and warns when below the minimum supported version
- **NPC overlay** resolves corpse targets to the underlying NPC and humanizes loot-table headings
- **Inventory** — hide-empty-bags toggle
- **Zones** — bard swarm/warp limits shown on zone overview
- **Items** — modal title links back to the items page
- **Logging** — backend slog mirrors to `~/.pq-companion/logs/server.log`; Electron + sidecar stdio mirrors to `electron.log` (3-session rotation on both)

### Fixes
- Trigger fires deduplicated so a single log line no longer triggers multiple alerts
- Mez TTS pronunciation corrected
- Atol's Spectral Shackles wear-off labeled as snare rather than root
- Spell-modal prefill matches both self and other landed text
- NPC overlay shows "default" instead of "1" when `attack_count = -1`
- Invisible-man placeholder rows hidden from NPC queries
- Tradeskill ID → name mapping corrected on items
- Wishlist: null-guarded source lists and items array; clicking a filled star prompts to remove the entry
- DPS post-fight panel stays visible when broadcasts batch
- v1 worn haste computed from item wornlevel + spell formula
- Zeal shared bank slots capped at 10 on Project Quarm
- Overlays: grid-snap defaults, bottom/right canvas padding, drag autoscroll
- Keys: separate tabs for Key Tracker + Keyring; Grieg's End zone added; intermediate-state check shown in green

## v0.7.2 — 2026-05-18

Character-switch and Zeal-pipe log hygiene.

### Fixes
- Active character now follows in-game camp/login transitions even when a manual character override is set — the main button and Characters tab stay pinned to who you're actually playing
- Spell timer engine deduplicates Zeal-pipe buff-slot divergence logs so a long-running buff (KEI, Aegolism) no longer floods the console with hundreds of identical lines per minute

## v0.7.1 — 2026-05-17

Per-class DPS bar colors with a Settings palette.

### Highlights
- **Per-class bar colors** on the DPS meter and combat history rows — class is resolved server-side from the `/who` tracker (and the active character's stored class for "You"), so pets inherit their owner's color automatically
- **Settings → DPS Class Colors** exposes hex inputs plus color pickers per class with an Unknown fallback, with per-row and global reset to defaults

## v0.7.0 — 2026-05-17

Zeal integration, melee discipline cooldowns, Players page, app backup, Spellsets, and a settings overhaul.

### Highlights
- **Zeal integration** — the app now talks to the Zeal mod over its local pipe for authoritative live data. Unlocks live target HP bar and pet-owner badge in the NPC overlay, better pet damage attribution in the combat meter, confirmed casts in the spell timer engine, and a brand-new pipe-source trigger type (fire on target name, target HP%, buff land/fade, or your in-game `/pipe <text>`).
- **Melee discipline cooldowns** — discipline triggers now spawn a second timer tracking the reuse cooldown with a TTS "ready" alert. Covers every warrior, monk, rogue, paladin, SK, and ranger discipline plus Divine Intervention/Aura, Dictate, Avatar, Voice of Terris, Unholy Aura, Harmshield, Ferocity, Lay on Hands, and Harvest.
- **Players page** — a `/who`-driven database that remembers every player you've seen with class, race, guild, last zone, and level history. Searchable, sortable, filterable. Anonymous sightings preserve previously known info.
- **App Backup & Restore** — export your entire app state (settings, triggers, characters, EQ config backups) into one `.pqcb` bundle, then import on another PC.
- **Spellsets** — new tab to view/rename/add/remove spellsets via Zeal's `_spellsets.ini`, plus import another character's spellsets with ineligible spells blocked at import.
- **Settings reorganized** into 6 category tabs (General, Overlays, Spell Timers, Logs, Backups, Advanced). Renamed "Backup Manager" → "EQ Config Backups" and "Backup & Purge" → "Archive & Trim Log File" so the two backup features stop looking like the same thing.
- **NPC overlay** — loot table toggle with drop rates, tighter layout in the popped-out window, class labels for trainers/bankers/merchants.
- **Raw Data modal** on every item/spell/NPC/zone detail view — see every column from the underlying DB row.

### Fixes
- Combat meter shows charm pet damage when the pet name matches the current target
- VT Lucid Shard correctly attributed to Ssraeshza Temple (was Grieg's End)
- Loot rarity color tiers remapped — gold is now the default
- Log parser recognizes the "looks at you" (dubious faction) con message
- Item type 45 labeled "Hand to Hand"; item-type labels aligned with EQMacEmu enum
- Spell raw-data fields flow column-major to match pqdi.cc layout

## v0.6.4 — 2026-05-13

Backend port discovery and CSP fixes.

### Fixes
- Frontend targets 127.0.0.1 instead of localhost for more reliable backend dial
- CSP allows dynamic backend ports on localhost and 127.0.0.1
- Settings recovers from backend-unreachable errors
- Backend port now discovered via file in dev mode

## v0.6.3 — 2026-05-12

Settings port-edit polish and a build pipeline fix.

### Highlights
- Unsaved-change banner and inline Save for backend port edits in Settings

### Fixes
- Server binds 127.0.0.1 explicitly for reliable conflict detection
- `npm run dist:win` now rebuilds the Go backend as part of the dist pipeline

## v0.6.2 — 2026-05-12

Backend network controls in Settings.

### Highlights
- New **Backend Network** section in Settings — display, test, and reset the backend port
- Backend tries your preferred port and falls back to an OS-assigned one on conflict, then plumbs the actual port to the renderer

## v0.6.1 — 2026-05-12

Spell-modifier accuracy: bard exemption, 50% spell-haste cap, item-clicky gating.

### Highlights
- Bards exempted from spell duration extensions (and locked in for in-class spells too)
- Spell haste capped at 50% and now surfaced on the character stats page
- Item-clicky duration extensions only apply when the spell is actually castable by your class
- Item, spell, and NPC lists paginate with "Show more"
- App detects a missing `quarm.db` on startup and guides you through manual repair

### Fixes
- Item in-game links use the correct Mac-era format for Project Quarm

## v0.6.0 — 2026-05-12

Combat History page, roll tracker, and three DPS metrics.

### Highlights
- **Combat History** — every fight is archived to SQLite with retention pruning. Browse, filter, and group by NPC, character, date presets, or facet dropdowns. Toggle pets, me-only, and DPS-mode on the fly. Session-grouping option detects fight breaks.
- **Roll Tracker** — watches `/random` in the combat log, buckets rolls into per-range sessions (so Cowl 333 / Shard 444 / Heart 666 in overlapping windows stay separate). Per-session Stop/Remove/Clear, optional Timer mode with 5–600s auto-stop, dashboard panel and pop-out overlay.
- **Three DPS metrics** — Personal, Raid, Encounter — switch on the fly across every aggregate display
- Session-break dividers in combat with a 120s gap rule
- DoT ticks and PQ-format crit hits now captured by the combat parser
- Per-combatant bar colors on the DPS meter
- Curated expansion grouping in the zones browser, with graveyard pop-out info
- Overlays: lock toggles click-through, only the header stays clickable

### Fixes
- Orphan detrimental timers clear when the target NPC dies
- Combat parser handles single-word bosses, charmed pets, Eye scouts, and 0-damage rows
- DPS mode toggle now updates every aggregate display

## v0.5.3 — 2026-05-08

Faster zones browser.

### Fixes
- Zone list shows immediately on mount instead of waiting for a 300ms debounce
- NPC name search treats spaces as underscores

## v0.5.2 — 2026-05-08

Master volume slider.

### Highlights
- Master volume slider added to Settings

## v0.5.1 — 2026-05-07

Trigger polish and charm-pet damage fixes.

### Highlights
- Multiple trigger edit forms can be open simultaneously
- Per-trigger **exclude patterns** to filter pet/merchant lines
- Keyed one-time additive default updates for built-in packs — new defaults land cleanly without overwriting your edits

### Fixes
- Charmed pet damage stays attributed to you when you tagged the mob first
- Unpositioned text overlays default to screen center instead of (0,0)
- Global event alerts default to off
- Per-trigger threshold no longer lost when the trigger fires before spell-land
- Per-row remove now works and shows in popped-out timer overlays

## v0.5.0 — 2026-05-07

Active-time DPS, trigger-only timer mode, and overlay quality-of-life.

### Highlights
- Toggle between **fight-duration DPS and active-time DPS** — fairer for DoT classes and downtime-heavy roles
- **Spell Timer tracking mode**: Auto (every recognised spell) or Triggers-only (only spells you've curated)
- **Overlay hover-disable** — hovering anywhere in a locked overlay temporarily disables passthrough so you can interact
- Per-timer **X button** to dismiss individual timers
- Trigger-driven timers now capture the spell icon
- Settings: stay on page after save/discard with an inline notice

### Fixes
- Combat parser recognises passive-form kills ("X has been slain by Y!")
- Logparser handles YOU all-caps and multi-word NPC actor names
- `pq-audio://` scheme now uses `protocol.handle` with explicit MIME types so paths with spaces and special characters work

## v0.4.3 — 2026-05-05

Trigger and spell-timer accuracy fixes.

### Highlights
- **Class filter for spell timers**, with detrimentals exempt from buff scope
- Drag the alert card directly when positioning instead of fiddling with chrome
- Buff timer **sort-mode toggle**
- Dashboard toolbar gets a **Pop Out All / Close All Popouts** toggle

### Fixes
- Spell duration formulas 8, 9, and 10 corrected; halved Pacify; matched generic charm-fade
- Trigger Clear-All now does one DELETE plus one engine reload
- Audio: TTS no longer cancels prior speech; autoplay forced; failures surfaced
- Log feed persists events across tab navigation
- DPS rolls "You" up with character row so charmed-pet damage attributes correctly

## v0.4.2 — 2026-05-05

Spell timer persistence and CC break alerts.

### Highlights
- Spell timers **persist across zone**, scope by caster, and drop on victim death
- **CC break alerts** (overlay + TTS) added across class packs
- Default **fading-soon / expiring** TTS alerts added to every built-in class pack

### Fixes
- user.db busy timeout bumped from 5s to 30s to avoid SQLITE_BUSY
- Icons load correctly in the packaged app via relative paths

## v0.4.1 — 2026-05-04

All 14 class trigger packs.

### Highlights
- Built-in trigger packs for every class: Warrior, Cleric, Paladin, Ranger, Shadowknight, Druid, Monk, Bard, Rogue, Shaman, Necromancer, Wizard, Magician, Beastlord — plus Enchanter expanded with charm/root/pacify and Boltran's
- **Per-character chips** on trigger edit form; pack imports default to matching-class characters only
- **Search + class filter** on the trigger list
- Triggers page renamed **Triggers / Timers**
- Quarmy-driven persona refresh for all characters
- Zone browser switches to a PQDI-based allowlist (181 zones) with expansion filter
- **Clear All** button with confirmation modal on triggers

### Fixes
- NPC special-ability codes corrected to match Project Quarm's EQMacEmu fork
- Spell SPAs 145–220 labeled so disciplines show effect names
- Native form controls render in dark mode
- Class-pack triggers disabled when no matching character exists

## v0.4.0 — 2026-05-03

Overlay dashboard with snap grid, icons everywhere, and a character stats rework.

### Highlights
- **Customizable Overlay Dashboard** with snap-grid drag-and-drop layout that persists across sessions; pop any panel out as its own transparent click-through window
- **Item and spell icons** throughout — database explorer, inventory, spell checklist, timer overlays, modals, NPC loot, cross-refs
- **Character Stats rework**: base HP/Mana, stat caps, side buff list, worn effects, softcap AC, INT/WIS-driven mana
- **AA descriptions** shown for each Alternate Advancement
- **Per-character sub-tabs** across every tracker page
- Persona now **driven by Zeal** — no more manual edit
- Trigger packs: **Test/Position** button for overlay-text alerts; play/test buttons for sound/TTS; native file picker for sound paths
- Per-action position and font size added to the Action model
- Audio: `pq-audio://` scheme for local sound files
- HPS dashboard panel wired in (currently hidden behind dev flag)

### Fixes
- Boss fights no longer fragment into many entries
- Pet/charm damage rolls up under owner
- Enemy title shows on NPC info; stop attributing fights to players

## v0.3.1 — 2026-04-28

Spell Modifiers tab and overlay consolidation.

### Highlights
- **Spell Modifiers tab** on Character Info shows every focus and worn effect modifying your spells
- All overlays consolidated into a single dashboard tab

### Fixes
- NPC-only spell filter; NPC-only spells excluded from All Classes
- Spell SPA labels rebuilt from canonical EQEmu `spdat.h`
- Cross-class trained AAs dropped from character AA list
- Intermediate combine marks complete when final key is owned
- Power toggle replaced with **Clear button** on timer overlays
- Lock toggle added to overlay popout windows
- Duplicate timer creates de-duped; timers cancel when spell fails to hold
- EQ log timestamps parsed as local time, not UTC

## v0.3.0 — 2026-04-26

Character Progression, first-launch wizard, paper-doll inventory, and to-do lists.

### Highlights
- **Character Progression** — full per-character workspace with stat tracking, gear view, and AA tracking
- **First-launch onboarding wizard**
- **Per-character to-do list** with subtasks and reordering
- **AA trained/available split** with in-place item detail modal
- **Paper-doll inventory layout** with collapsible bag/bank cards
- **Advanced item filter modal** — race, class, level, slot, type, stat thresholds
- **Class and level filters** on Spells tab and Spell Checklist
- NPC, DPS, and Spell Timer overlays consolidated under Overlays nav
- Character-related nav items grouped under Characters with sub-tabs
- Active character auto-detected in the nav-bar selector
- Backup Manager moved from nav bar into Settings tab
- Forward/back navigation buttons near global search
- Persisted overlay window size/position across sessions
- Trigger-driven spell timers, GINA import, DB-entry shortcuts
- **Click-through** enabled on overlay windows so game input passes through

### Fixes
- Placeholder NPCs filtered from search by default
- Independent scroll regions for header, nav, and main pane
- Vex Thal intermediate combine detection
- DPS list excludes NPCs attacking group members not the player
- Audio/alert hooks only run in the main window — no more duplicate TTS

## v0.2.2 — 2026-04-19

Multi-character support and a flood of DB-explorer cross-references.

### Highlights
- **Multi-character support** with Characters tab and CRUD; auto-discover characters from EQ logs
- Item pages gain **Drops From, Purchased From, Foraged From, Ground Spawns, and Tradeskills** tabs
- Zone pages gain **connected zones, drops, ground spawns, forage, and NPC** tabs
- Spell detail gains **Taught by** and **Items with this effect**
- NPC detail gains **loot table, spawn tables, respawn timers, faction name, kill hits**
- **Copy In-Game Link** button on item detail
- **Copy DPS/HPS fight summary** to clipboard
- Clickable popups for special abilities and spell effect links
- Item source (drop/merchant) shown on item detail

## v0.2.1 — 2026-04-19

Installer/updater fix.

### Fixes
- Sidecar killed reliably on Windows so the installer and auto-updater can replace files

## v0.2.0 — 2026-04-18

Auto-updater, code signing, key tracker additions, and DPS overhaul.

### Highlights
- **Auto-updater** with silent install to same path and a restart countdown
- **Windows code signing** via electron-builder secrets
- **Ring of the Shissar** and **Scepter of Shadows** tracked in Key Tracker
- **Character switcher** under global search in sidebar
- **Log backup & purge** with 75 MB size warning
- Active character **auto-detected from log file activity**
- Clickable NPC rows in Zones tab that link to NPC detail

### Fixes
- Non-melee spell damage parsed for caster DPS tracking
- Fight duration correction; DPS overlay persists 30s after a fight ends
- Zone name no longer leaks into the NPC overlay target
- Default overlay opacity set to 25%
- Re-select item/spell/NPC/zone from global search when already on that page
- Spell detail popup modal added to Spell Checklist

## v0.1.2 — 2026-04-17

Maintenance release.

## v0.1.1 — 2026-04-15

Maintenance release.

## v0.1.0 — 2026-04-15

Initial release.
