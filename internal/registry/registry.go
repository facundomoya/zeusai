package registry

import "zeusai/internal/ports"

type Registry struct {
	providers []ports.Provider
}

func (r *Registry) Register(p ports.Provider) {
	r.providers = append(r.providers, p)
}

func (r *Registry) All() []ports.Provider {
	return r.providers
}
