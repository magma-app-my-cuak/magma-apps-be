package errx

import "errors"

var (
	Unauthorized            = errors.New("authentication required or credentials invalid")
	Forbidden               = errors.New("access outside the permitted scope")
	NotFound                = errors.New("resource not found")
	Conflict                = errors.New("idempotency key has already been used with different input")
	Unavailable             = errors.New("authentication provider unavailable")
	BroadcastUnavailable    = errors.New("broadcast simulation requires a configured signing secret")
	BroadcastPreviewChanged = errors.New("broadcast preview expired or recipients changed; create a new preview")
	BroadcastTaskArchived   = errors.New("broadcast queue task exhausted retries")
	FCMTokenUnregistered    = errors.New("fcm token unregistered")
)

type Invalid string

func (e Invalid) Error() string { return string(e) }
