package storage

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Lock a single byte well beyond the supported SQLite file size. The OS
// releases it even on process termination. Locking the actual file covers
// aliases and avoids leaving a stale sentinel to remove after a crash.
func claim(f *os.File) error {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{OffsetHigh: 1 << 28})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrInUse
	}
	return err
}
