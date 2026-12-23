//go:build !linux && !windows

package main

import "os"

// hideInput: auf anderen Systemen bleibt die Eingabe sichtbar (mit Hinweis).
func hideInput(*os.File) (restore func(), ok bool) { return nil, false }
