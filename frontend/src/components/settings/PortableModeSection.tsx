/**
 * PortableModeSection — Settings › Advanced. Portable mode keeps every
 * setting and all data in a "data" folder next to PQ Companion.exe, so the
 * app moves to another PC as one folder (see electron/main/appHome.ts).
 *
 * What it shows depends on the copy:
 * - unzipped copy: a button that turns portable mode on (writes the marker
 *   file and restarts; the next launch offers to copy current settings in)
 * - portable copy: where the data lives, and how to turn it off
 * - installed copy: that portable mode needs the zip, and why
 * Hidden in dev builds and outside Electron.
 */
import React, { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { FolderOpen, HelpCircle, Loader2, Package } from 'lucide-react'
import type { PortableStatus } from '../../types/electron'

const HELP_ROUTE = '/help/installed-vs-portable'

const buttonStyle: React.CSSProperties = {
  backgroundColor: 'var(--color-surface-2)',
  border: '1px solid var(--color-border)',
  color: 'var(--color-foreground)',
}

export default function PortableModeSection(): React.ReactElement | null {
  const navigate = useNavigate()
  const [status, setStatus] = useState<PortableStatus | null>(null)
  const [confirming, setConfirming] = useState(false)
  const [working, setWorking] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    window.electron?.portable?.status().then(setStatus).catch(() => null)
  }, [])

  if (!status || status.mode === 'unsupported') return null

  async function handleEnable() {
    if (!window.electron?.portable) return
    setWorking(true)
    setError(null)
    const res = await window.electron.portable.enable().catch((err: unknown) => ({
      ok: false,
      error: err instanceof Error ? err.message : String(err),
    }))
    // On success the app restarts, so only a failure comes back here.
    if (!res.ok) {
      setError(res.error ?? 'Could not turn on portable mode.')
      setWorking(false)
      setConfirming(false)
    }
  }

  const helpLink = (
    <button
      type="button"
      onClick={() => navigate(HELP_ROUTE)}
      className="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-medium"
      style={buttonStyle}
    >
      <HelpCircle size={13} />
      Installed vs portable
    </button>
  )

  return (
    <section data-setting="portable"
      className="rounded-lg p-4"
      style={{ backgroundColor: 'var(--color-surface)', border: '1px solid var(--color-border)' }}
    >
      <h2
        className="mb-1 flex items-center gap-2 text-sm font-semibold uppercase tracking-wide"
        style={{ color: 'var(--color-muted)' }}
      >
        <Package size={13} />
        Portable mode
      </h2>

      {status.mode === 'portable' && (
        <>
          <p className="mb-3 text-xs" style={{ color: 'var(--color-muted-foreground)' }}>
            On. Every setting, trigger, overlay layout, history and backup is
            kept in <code>{status.dataPath}</code>. Copy the whole PQ Companion
            folder (with the app closed) to back it up or move it to another
            PC. To turn portable mode off, quit and delete{' '}
            <code>portable.txt</code> from <code>{status.appFolder}</code>; the
            app then goes back to the data in your user profile.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => window.electron?.shell?.openConfigFolder().catch(() => null)}
              className="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-medium"
              style={buttonStyle}
            >
              <FolderOpen size={13} />
              Open data folder
            </button>
            {helpLink}
          </div>
        </>
      )}

      {status.mode === 'available' && (
        <>
          <p className="mb-3 text-xs" style={{ color: 'var(--color-muted-foreground)' }}>
            Keep every setting and all data in a <code>data</code> folder next
            to PQ Companion.exe instead of your user profile, so moving to a new
            PC is just copying this folder. PQ Companion restarts and offers to
            copy your current settings over; the originals are left untouched.
          </p>
          {!confirming ? (
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => setConfirming(true)}
                className="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-medium"
                style={buttonStyle}
              >
                <Package size={13} />
                Keep all data in this folder
              </button>
              {helpLink}
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-xs" style={{ color: 'var(--color-foreground)' }}>
                PQ Companion will restart now.
              </span>
              <button
                type="button"
                onClick={() => void handleEnable()}
                disabled={working}
                className="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-semibold disabled:opacity-60"
                style={{ backgroundColor: 'var(--color-primary)', color: 'var(--color-primary-foreground)', border: 'none' }}
              >
                {working && <Loader2 size={12} className="animate-spin" />}
                Restart in portable mode
              </button>
              <button
                type="button"
                onClick={() => setConfirming(false)}
                disabled={working}
                className="rounded px-3 py-1.5 text-xs font-medium disabled:opacity-60"
                style={buttonStyle}
              >
                Cancel
              </button>
            </div>
          )}
          {error && (
            <p className="mt-2 text-xs" style={{ color: '#f87171' }}>
              {error}
            </p>
          )}
        </>
      )}

      {status.mode === 'installed' && (
        <>
          <p className="mb-3 text-xs" style={{ color: 'var(--color-muted-foreground)' }}>
            This is the installed version, which keeps its data in your user
            profile and updates itself. If you'd rather have everything in one
            folder you can copy between PCs, use the zip download instead and
            turn on portable mode there. Each has trade-offs, so compare them
            first.
          </p>
          <div className="flex flex-wrap items-center gap-2">{helpLink}</div>
        </>
      )}
    </section>
  )
}
