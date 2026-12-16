// Package registry lists every provider adapter so other packages can reach them without knowing them by name.
package registry

import "zeusai/internal/ports"

// Registry holds the providers Zeus knows about, in registration order.
type Registry struct {
	providers []ports.Provider
}

// Register adds a provider.
func (r *Registry) Register(p ports.Provider) {
	r.providers = append(r.providers, p)
}

// All returns every registered provider.
func (r *Registry) All() []ports.Provider {
	return r.providers
}
