package core

import (
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("not found")
	ErrNotSignedIn         = errors.New("not signed in")
	ErrInvalidKey          = errors.New("invalid key")
	ErrLimitReached        = errors.New("usage limit reached")
	ErrUnsupported         = errors.New("unsupported")
	ErrNoProviderAvailable = errors.New("no provider available")
)

type LimitError struct {
	ResetAt time.Time
}

func (e LimitError) Error() string {
	if e.ResetAt.IsZero() {
		return ErrLimitReached.Error()
	}
	return ErrLimitReached.Error() + " until " + e.ResetAt.Local().Format("Jan 2 15:04")
}

func (e LimitError) Is(target error) bool { return target == ErrLimitReached }
