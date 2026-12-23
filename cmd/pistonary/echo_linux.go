package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// hideInput schaltet die Anzeige der Eingabe ab. ok ist falsch, wenn f kein
// Terminal ist; restore stellt den alten Stand wieder her.
func hideInput(f *os.File) (restore func(), ok bool) {
	fd := int(f.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, false
	}
	silent := *old
	silent.Lflag &^= unix.ECHO
	if unix.IoctlSetTermios(fd, unix.TCSETS, &silent) != nil {
		return nil, false
	}
	return func() { _ = unix.IoctlSetTermios(fd, unix.TCSETS, old) }, true
}
