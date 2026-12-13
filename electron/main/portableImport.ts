import { app, dialog } from 'electron'
import { execFile } from 'child_process'
import { cpSync, existsSync, mkdirSync, readdirSync, renameSync, rmSync, statSync, writeFileSync } from 'fs'
import { join } from 'path'
import { appHome, exeDir, profileHome } from './appHome'

// First launch of a portable copy: offer to copy the user's existing settings
// (~/.pq-companion and the Electron userData under %APPDATA%) into
// <exe dir>\data, so switching to the portable zip doesn't mean setting
// everything up again.
//
// The copy can't go straight into data\: Chromium already has data\electron
// open by then, and an interrupted copy must not look like a finished one. So
// it is staged in <exe dir>\data-import.tmp, ".complete" is written last, and
// the app relaunches. The next launch, holding the single-instance lock and
// before 'ready', moves the staged files into data\ (promoteStagedImport).
// Relaunching also means startup prefs read before 'ready' (hardware
// acceleration) come from the imported profile.
//
// data\.portable-ready marks the first-run question as settled. Every path
// that goes on to start the sidecar writes it first, so the import is never
// offered over a portable profile that has already been used.

const READY = '.portable-ready'
const COMPLETE = '.complete'

// Pending operations and regenerable or per-session files, not settings.
// Replaying a staged import or reset in the new home would be wrong, and logs
// and caches aren't worth the copy time.
const SKIP_HOME = new Set([
  'logs',
  'server-port',
  'import-staging',
  '.import-pending',
  'pending-client-state.json',
  '.reset-pending',
  'tts-cache',
  'piper-warm-scratch',
  'cache',
  '.home',
  READY,
])
const SKIP_SUFFIXES = ['.preimport', '.prereset']

function stagingDir(): string {
  return join(exeDir(), 'data-import.tmp')
}

function legacyUserData(): string {
  return join(app.getPath('appData'), app.getName())
}

function markReady(): void {
  mkdirSync(appHome(), { recursive: true })
  writeFileSync(join(appHome(), READY), '')
}

// Moves src's children into dst, replacing what is there. electron\ is merged
// item by item rather than replaced, because data\electron is the live
// userData folder holding the single-instance lock.
function moveChildren(src: string, dst: string, top: boolean): void {
  mkdirSync(dst, { recursive: true })
  for (const name of readdirSync(src)) {
    if (top && name === COMPLETE) continue
    const from = join(src, name)
    const to = join(dst, name)
    if (top && name === 'electron' && statSync(from).isDirectory()) {
      moveChildren(from, to, false)
      rmSync(from, { recursive: true, force: true })
      continue
    }
    rmSync(to, { recursive: true, force: true })
    renameSync(from, to)
  }
}

// Called synchronously by the single-instance lock holder before 'ready', so
// Chromium hasn't opened Local Storage yet and no other launch is touching the
// staging folder. Throws if a finished stage can't be promoted; the caller
// must then stop rather than start on half-moved data. Idempotent: an
// interrupted promotion keeps .complete and resumes next launch.
export function promoteStagedImport(): void {
  const staging = stagingDir()
  if (!existsSync(staging)) return
  if (!existsSync(join(staging, COMPLETE))) {
    // An interrupted copy. Discard it; the first-run prompt shows again.
    rmSync(staging, { recursive: true, force: true })
    return
  }
  moveChildren(staging, appHome(), true)
  markReady()
  rmSync(staging, { recursive: true, force: true })
}

type RunState = 'clear' | 'running' | 'unknown'

// Fail-closed check that nothing is using the source profile: any PQ
// Companion or backend process outside this folder, or a process whose path
// can't be read, counts as running, and a failed query is 'unknown'.
function checkNothingRunning(): Promise<RunState> {
  const names = ["PQ Companion.exe", 'pq-companion-server.exe']
  const filter = names.map((n) => `Name='${n}'`).join(' OR ')
  const script =
    `Get-CimInstance Win32_Process -Filter "${filter}" | ` +
    'ForEach-Object { "P|" + $_.ExecutablePath }; "DONE"'
  const own = exeDir().replace(/\//g, '\\').replace(/\\+$/, '').toLowerCase() + '\\'
  return new Promise((resolve) => {
    execFile(
      'powershell.exe',
      ['-NoProfile', '-NonInteractive', '-Command', script],
      { timeout: 8000, windowsHide: true },
      (err, stdout) => {
        const lines = String(stdout ?? '').split(/\r?\n/).map((l) => l.trim())
        if (err || !lines.includes('DONE')) {
          resolve('unknown')
          return
        }
        for (const line of lines) {
          if (!line.startsWith('P|')) continue
          const path = line.slice(2).trim().toLowerCase()
          if (!path || !path.startsWith(own)) {
            resolve('running')
            return
          }
        }
        resolve('clear')
      },
    )
  })
}

function stageImport(): void {
  const staging = stagingDir()
  rmSync(staging, { recursive: true, force: true })
  mkdirSync(staging, { recursive: true })

  const src = profileHome()
  for (const name of readdirSync(src)) {
    if (SKIP_HOME.has(name) || SKIP_SUFFIXES.some((s) => name.endsWith(s))) continue
    cpSync(join(src, name), join(staging, name), { recursive: true })
  }

  // Overlay positions, hotkeys, layouts, window state (top-level JSON files)
  // and the renderer's localStorage.
  const ud = legacyUserData()
  const electronDir = join(staging, 'electron')
  mkdirSync(electronDir, { recursive: true })
  if (existsSync(ud)) {
    for (const name of readdirSync(ud)) {
      if (!name.toLowerCase().endsWith('.json')) continue
      const from = join(ud, name)
      if (statSync(from).isFile()) cpSync(from, join(electronDir, name))
    }
    const ls = join(ud, 'Local Storage')
    if (existsSync(ls)) cpSync(ls, join(electronDir, 'Local Storage'), { recursive: true })
  }

  // Seed the relocation marker so sound paths under the old home get pointed
  // at data\ on the first portable start (appbackup.RelocateHome).
  writeFileSync(join(staging, '.home'), src)
  writeFileSync(join(staging, COMPLETE), '')
}

// Runs after 'ready', before the sidecar or any window. Returns true when the
// app is exiting (relaunch after a copy, or the user chose Quit).
export async function firstPortableSetup(): Promise<boolean> {
  const home = appHome()
  if (existsSync(join(home, READY))) return false

  const src = profileHome()
  const hasSource = existsSync(join(src, 'config.yaml')) || existsSync(join(src, 'user.db'))
  if (!hasSource) {
    markReady()
    return false
  }

  const { response } = await dialog.showMessageBox({
    type: 'question',
    title: 'PQ Companion',
    message: 'Copy your existing settings into this portable folder?',
    detail:
      `This copy of PQ Companion is in portable mode and keeps everything in:\n${home}\n\n` +
      `Your current settings, triggers, overlays, history and backups (in ${src}) ` +
      'can be copied here. The originals are left untouched.',
    buttons: ['Copy Settings', 'Start Fresh'],
    defaultId: 0,
    cancelId: 1,
    noLink: true,
  })
  if (response === 1) {
    markReady()
    return false
  }

  for (;;) {
    const state = await checkNothingRunning()
    if (state === 'clear') break
    const { response: r } = await dialog.showMessageBox({
      type: 'warning',
      title: 'PQ Companion',
      message:
        state === 'running'
          ? 'Close every other copy of PQ Companion first'
          : "Couldn't confirm PQ Companion is closed",
      detail:
        'Settings are copied while no other copy of PQ Companion is running, ' +
        'so nothing changes halfway through. Close it (check the system tray too) and choose Retry.',
      buttons: ['Retry', 'Start Fresh', 'Quit'],
      defaultId: 0,
      cancelId: 2,
      noLink: true,
    })
    if (r === 1) {
      markReady()
      return false
    }
    if (r === 2) {
      app.exit(0)
      return true
    }
  }

  try {
    stageImport()
  } catch (err) {
    console.error('[portable] settings copy failed:', err)
    rmSync(stagingDir(), { recursive: true, force: true })
    const { response: r } = await dialog.showMessageBox({
      type: 'error',
      title: 'PQ Companion',
      message: "Couldn't copy your settings",
      detail: `${(err as Error).message}\n\nYou can start fresh, or quit and try again next launch.`,
      buttons: ['Start Fresh', 'Quit'],
      defaultId: 1,
      cancelId: 1,
      noLink: true,
    })
    if (r === 0) {
      markReady()
      return false
    }
    app.exit(0)
    return true
  }

  console.log('[portable] settings staged; relaunching to move them into place')
  app.relaunch()
  app.exit(0)
  return true
}
