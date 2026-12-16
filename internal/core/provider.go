package core

import "time"

// Status is whether a provider can be used right now.
type Status string

const (
	StatusReady        Status = "ready"
	StatusLimitReached Status = "limit_reached"
	StatusNotSignedIn  Status = "not_signed_in"
	StatusInvalidKey   Status = "invalid_key"
	StatusNotFound     Status = "not_found"
	StatusDisabled     Status = "disabled"
	StatusError        Status = "error" // the check failed for an unexpected reason
)

// Access is how a provider is paid for.
type Access string

const (
	AccessSubscription Access = "subscription"
	AccessPayPerUse    Access = "pay_per_use"
	AccessFree         Access = "free"
	AccessUnknown      Access = "unknown"
)

// ProviderState is the last known state of a provider.
type ProviderState struct {
	Provider  string
	Status    Status
	Access    Access
	Plan      string
	Version   string
	ResetAt   time.Time // zero unless the limit was reached
	CheckedAt time.Time
}
