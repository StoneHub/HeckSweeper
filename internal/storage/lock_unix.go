//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package storage

import (
	"os"
	"syscall"
)

// lockFolder waits until no other game is saving in this folder. The file itself
// cannot carry the lock, since every save swaps in a new one. Where locks do not
// work it carries on without.
func lockFolder(path string) (unlock func()) {
	folder, err := os.Open(path)
	if err != nil {
		return func() {}
	}
	_ = syscall.Flock(int(folder.Fd()), syscall.LOCK_EX)
	return func() { _ = folder.Close() } // which lets go of the lock
}
