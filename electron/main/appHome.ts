import { app } from 'electron'
import { existsSync } from 'fs'
import { homedir } from 'os'
import { join, win32 } from 'path'
import { isManagedCopy } from './installCheck'

// Where all of the user's read-write state lives: config.yaml, user.db,
// backups, logs, the small pre-ready JSON flags below, and (in portable mode)
// Electron's own userData too.
//
// Normally ~/.pq-companion. Portable mode puts it at <exe dir>\data instead,
// so the whole app moves to another PC as one folder. It is opt-in: the user
// drops a marker file next to PQ Companion.exe. The release zip never ships
// one, so updating an existing zip install changes nothing.
//
// Everything here is synchronous and avoids app.getPath, because it runs at
// the very top of main, before 'ready', the logger, and the single-instance
// lock.

// Explorer hides extensions, so "New > Text Document" named portable is
// portable.txt; accept that as well as the bare and dotted names.
const MARKER_NAMES = ['portable', 'portable.txt', '.portable']

let cached: { home: string; portable: boolean } | null = null

export function exeDir(): string {
  return win32.dirname(process.execPath)
}

// The classic location, also the source a first portable launch can copy
// existing settings from.
export function profileHome(): string {
  return join(homedir(), '.pq-companion')
}

function resolve(): { home: string; portable: boolean } {
  if (cached) return cached
  // An installer-managed folder is rewritten by every NSIS update, which
  // could take a data\ folder with it, so the marker only counts in an
  // unmanaged (unzipped) copy.
  const portable =
    process.platform === 'win32' &&
    app.isPackaged &&
    MARKER_NAMES.some((n) => existsSync(join(exeDir(), n))) &&
    !isManagedCopy()
  cached = { home: portable ? join(exeDir(), 'data') : profileHome(), portable }
  return cached
}

export function isPortable(): boolean {
  return resolve().portable
}

export function appHome(): string {
  return resolve().home
}
