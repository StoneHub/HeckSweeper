//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package storage

// lockFolder does nothing here, so two games that save in the same instant can
// lose one score.
func lockFolder(string) (unlock func(), err error) { return func() {}, nil }
