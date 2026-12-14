package validator

import "errors"

// ErrInvalid collapses every signature failure class; callers cannot tell which failed.
var ErrInvalid = errors.New("paddle: invalid signature")

// Bounded-read failure classes; transport maps them to 413 and 400.
var (
	ErrBodyTooLarge  = errors.New("ingress: body exceeds the bound")
	ErrBodyMalformed = errors.New("ingress: body unreadable")
)
