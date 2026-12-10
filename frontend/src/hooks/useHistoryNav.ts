import { useNavigate, useLocation, useNavigationType } from 'react-router-dom'
import { useCallback, useEffect, useRef, useState } from 'react'

export function useHistoryNav() {
  const navigate = useNavigate()
  const location = useLocation()
  const navType = useNavigationType() // 'POP' | 'PUSH' | 'REPLACE'

  const stackRef = useRef<string[]>([location.pathname + location.search])
  const indexRef = useRef(0)
  // Set to true when we triggered the nav ourselves so the effect skips pushing
  const isNavRef = useRef(false)

  const [canGoBack, setCanGoBack] = useState(false)
  const [canGoForward, setCanGoForward] = useState(false)

  useEffect(() => {
    if (isNavRef.current) {
      isNavRef.current = false
      return
    }
    const key = location.pathname + location.search
    // POP is the initial mount (the stack initializer already seeded this
    // location) — pushing again produced [X, X], so canGoBack was true at boot
    // and the first Back was a no-op that lit Forward. Skip it.
    if (navType === 'POP') return
    // REPLACE (index-route redirects like /combat -> /combat/log) is not a new
    // history step — update the current entry in place instead of pushing, so
    // the stack stays 1:1 with real browser history and doesn't drift.
    if (navType === 'REPLACE') {
      stackRef.current[indexRef.current] = key
      return
    }
    // PUSH: truncate forward history on new navigation, then add.
    stackRef.current = stackRef.current.slice(0, indexRef.current + 1)
    stackRef.current.push(key)
    indexRef.current = stackRef.current.length - 1
    setCanGoBack(indexRef.current > 0)
    setCanGoForward(false)
  }, [location, navType])

  const goBack = useCallback(() => {
    if (indexRef.current > 0) {
      isNavRef.current = true
      indexRef.current--
      setCanGoBack(indexRef.current > 0)
      setCanGoForward(indexRef.current < stackRef.current.length - 1)
      navigate(-1)
    }
  }, [navigate])

  const goForward = useCallback(() => {
    if (indexRef.current < stackRef.current.length - 1) {
      isNavRef.current = true
      indexRef.current++
      setCanGoBack(indexRef.current > 0)
      setCanGoForward(indexRef.current < stackRef.current.length - 1)
      navigate(1)
    }
  }, [navigate])

  // Browser-style shortcuts: Alt+Left / Alt+Right and the mouse's side
  // (back/forward) buttons. Skipped when something else already handled the
  // event — e.g. a keybind-capture field recording Alt+Left as a hotkey.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || !e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
      if (e.key === 'ArrowLeft') {
        e.preventDefault()
        goBack()
      } else if (e.key === 'ArrowRight') {
        e.preventDefault()
        goForward()
      }
    }
    // Mouse buttons 3/4 are the thumb back/forward buttons. Act on mouseup
    // (what browsers do) and swallow the mousedown so nothing else treats it as
    // a click.
    const onMouseDown = (e: MouseEvent) => {
      if (e.button === 3 || e.button === 4) e.preventDefault()
    }
    const onMouseUp = (e: MouseEvent) => {
      if (e.defaultPrevented) return
      if (e.button === 3) {
        e.preventDefault()
        goBack()
      } else if (e.button === 4) {
        e.preventDefault()
        goForward()
      }
    }
    window.addEventListener('keydown', onKey)
    window.addEventListener('mousedown', onMouseDown)
    window.addEventListener('mouseup', onMouseUp)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('mousedown', onMouseDown)
      window.removeEventListener('mouseup', onMouseUp)
    }
  }, [goBack, goForward])

  return { canGoBack, canGoForward, goBack, goForward }
}
