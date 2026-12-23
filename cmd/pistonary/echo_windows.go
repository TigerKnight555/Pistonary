package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// hideInput schaltet die Anzeige der Eingabe ab. ok ist falsch, wenn f keine
// Konsole ist (auch Git Bash); restore stellt den alten Stand wieder her.
func hideInput(f *os.File) (restore func(), ok bool) {
	h := windows.Handle(f.Fd())
	var old uint32
	if windows.GetConsoleMode(h, &old) != nil || windows.SetConsoleMode(h, old&^windows.ENABLE_ECHO_INPUT) != nil {
		return nil, false
	}
	return func() { _ = windows.SetConsoleMode(h, old) }, true
}
