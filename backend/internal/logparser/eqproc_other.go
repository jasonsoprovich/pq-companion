//go:build !windows

package logparser

// EQRunning can't tell on non-Windows builds (macOS dev). known=false makes
// callers rely on the log's last write time instead.
func EQRunning() (running, known bool) {
	return false, false
}
