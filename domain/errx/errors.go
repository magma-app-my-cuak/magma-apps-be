package errx

import "errors"

var (
	Unauthorized = errors.New("authentication required or credentials invalid")
	Forbidden    = errors.New("access outside the permitted scope")
	NotFound     = errors.New("resource not found")
	Conflict     = errors.New("idempotency key has already been used with different input")
	Unavailable  = errors.New("authentication provider unavailable")
)

type Invalid string

func (e Invalid) Error() string { return string(e) }
