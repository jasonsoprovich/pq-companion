//go:build windows

package logparser

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// EQRunning reports whether any eqgame.exe process is running. known is false
// when the process list couldn't be read, so callers fall back to a quieter
// signal (the log's last write time) instead of assuming either answer.
func EQRunning() (running, known bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, false
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "eqgame.exe") {
			return true, true
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return false, false
	}
	return false, true
}
