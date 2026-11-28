// Package apperr enthält fachliche Fehler, die httpx auf HTTP-Status abbildet.
package apperr

import "errors"

var (
	ErrNotFound  = errors.New("nicht gefunden")
	ErrForbidden = errors.New("keine Berechtigung")
)

// ValidationError ist ein Eingabefehler, dessen Text dem Benutzer gezeigt wird.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func Invalid(msg string) error { return ValidationError{Msg: msg} }
