package core

import "errors"

// Common errors shared by every adapter, so the core reacts the same way
// no matter which provider or store produced them.
var (
	ErrNotFound            = errors.New("not found")
	ErrNotSignedIn         = errors.New("not signed in")
	ErrInvalidKey          = errors.New("invalid key")
	ErrLimitReached        = errors.New("usage limit reached")
	ErrUnsupported         = errors.New("unsupported")
	ErrNoProviderAvailable = errors.New("no provider available")
)
