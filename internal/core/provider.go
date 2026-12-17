package core

import "time"

type Status string

const (
	StatusReady        Status = "ready"
	StatusLimitReached Status = "limit_reached"
	StatusNotSignedIn  Status = "not_signed_in"
	StatusInvalidKey   Status = "invalid_key"
	StatusNotFound     Status = "not_found"
	StatusDisabled     Status = "disabled"
	StatusError        Status = "error"
)

type Access string

const (
	AccessSubscription Access = "subscription"
	AccessPayPerUse    Access = "pay_per_use"
	AccessFree         Access = "free"
	AccessUnknown      Access = "unknown"
)

type ProviderState struct {
	Provider  string
	Status    Status
	Access    Access
	Plan      string
	Version   string
	ResetAt   time.Time
	CheckedAt time.Time
}
