/**
 * copyText — writes text to the system clipboard. Goes through Electron's
 * main process when available, since an overlay without focus can't use
 * navigator.clipboard; falls back to it in a plain browser.
 */
export async function copyText(text: string): Promise<boolean> {
  try {
    const viaMain = window.electron?.clipboard?.writeText
    if (viaMain) await viaMain(text)
    else await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}
