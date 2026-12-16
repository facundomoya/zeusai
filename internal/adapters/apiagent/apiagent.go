// Package apiagent talks directly to official provider APIs for users who only have an API key.
package apiagent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var _ ports.Provider = (*Provider)(nil)

// Provider is one official API reached with an API key.
type Provider struct {
	id, name string
	envVar   string // also the key name in the secret store
	access   core.Access
	url      string // endpoint that lists models: validates a key without spending tokens
	headers  func(key string) map[string]string
	secrets  ports.SecretStore
	client   *http.Client
}

// All returns the supported APIs. Keys are read from the environment first,
// then from the secret store.
func All(secrets ports.SecretStore) []*Provider {
	bearer := func(key string) map[string]string {
		return map[string]string{"Authorization": "Bearer " + key}
	}
	providers := []*Provider{
		{id: "api-anthropic", name: "Anthropic API", envVar: "ANTHROPIC_API_KEY", access: core.AccessPayPerUse,
			url: "https://api.anthropic.com/v1/models",
			headers: func(key string) map[string]string {
				return map[string]string{"x-api-key": key, "anthropic-version": "2023-06-01"}
			}},
		{id: "api-openai", name: "OpenAI API", envVar: "OPENAI_API_KEY", access: core.AccessPayPerUse,
			url: "https://api.openai.com/v1/models", headers: bearer},
		{id: "api-gemini", name: "Gemini API", envVar: "GEMINI_API_KEY", access: core.AccessUnknown,
			url: "https://generativelanguage.googleapis.com/v1beta/models",
			headers: func(key string) map[string]string {
				return map[string]string{"x-goog-api-key": key}
			}},
		{id: "api-openrouter", name: "OpenRouter API", envVar: "OPENROUTER_API_KEY", access: core.AccessUnknown,
			url: "https://openrouter.ai/api/v1/key", headers: bearer},
	}
	for _, p := range providers {
		p.secrets = secrets
	}
	return providers
}

// ID returns the provider key.
func (p *Provider) ID() string { return p.id }

// Name returns the name shown to the user.
func (p *Provider) Name() string { return p.name }

// Hint tells the user how to provide a key.
func (p *Provider) Hint() string { return "Set the " + p.envVar + " environment variable" }

// DefaultAccess is how this API is usually paid for.
func (p *Provider) DefaultAccess() core.Access { return p.access }

// Detect finds the API key and checks it against the provider.
func (p *Provider) Detect(ctx context.Context) (string, error) {
	key, err := p.key()
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return "", fmt.Errorf("%s: %w", p.id, err)
	}
	for name, value := range p.headers(key) {
		req.Header.Set(name, value)
	}
	client := p.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s: %w", p.id, err)
	}
	resp.Body.Close()

	switch {
	case resp.StatusCode < 300:
		return "", nil
	case resp.StatusCode == http.StatusBadRequest, // Gemini answers 400 to a bad key
		resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode == http.StatusForbidden:
		return "", fmt.Errorf("%s: %w", p.id, core.ErrInvalidKey)
	default:
		return "", fmt.Errorf("%s: unexpected status %d", p.id, resp.StatusCode)
	}
}

func (p *Provider) key() (string, error) {
	if key := os.Getenv(p.envVar); key != "" {
		return key, nil
	}
	if p.secrets == nil {
		return "", fmt.Errorf("%s: %w", p.envVar, core.ErrNotFound)
	}
	key, err := p.secrets.Get(p.envVar)
	if errors.Is(err, core.ErrNotFound) {
		return "", fmt.Errorf("%s: %w", p.envVar, core.ErrNotFound)
	}
	return key, err
}
