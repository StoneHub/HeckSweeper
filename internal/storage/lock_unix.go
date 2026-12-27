//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package storage

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// lockFolder waits until no other game is saving in this folder. The file itself
// cannot carry the lock, since every save swaps in a new one. The game stands
// still meanwhile, so it gives up after a second. Where locks do not work it
// carries on without.
func lockFolder(path string) (unlock func(), err error) {
	folder, err := os.Open(path)
	if err != nil {
		return func() {}, nil
	}
	unlock = func() { _ = folder.Close() } // which lets go of the lock
	for until := time.Now().Add(time.Second); ; time.Sleep(5 * time.Millisecond) {
		err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return unlock, nil
		}
		if time.Now().After(until) {
			return unlock, fmt.Errorf("%s: another program has it locked", path)
		}
	}
}
