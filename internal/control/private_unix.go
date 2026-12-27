//go:build !windows

package control

import (
	"os"
	"syscall"
)

func restrict(f *os.File) error { return f.Chmod(0600) }

func isPrivate(_ *os.File, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0077 == 0
}
