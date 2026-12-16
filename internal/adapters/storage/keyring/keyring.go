// Package keyring keeps API keys in the operating system's secure store
// (Credential Manager, Keychain, Secret Service). It implements ports.SecretStore.
package keyring

import (
	"errors"
	"fmt"

	gokeyring "github.com/zalando/go-keyring"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

const service = "zeusai"

var _ ports.SecretStore = Store{}

// Store is the keyring adapter.
type Store struct{}

// Get returns the secret saved under name, or core.ErrNotFound.
func (Store) Get(name string) (string, error) {
	value, err := gokeyring.Get(service, name)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return "", fmt.Errorf("secret %s: %w", name, core.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("read secret %s: %w", name, err)
	}
	return value, nil
}

// Set saves a secret under name.
func (Store) Set(name, value string) error {
	if err := gokeyring.Set(service, name, value); err != nil {
		return fmt.Errorf("save secret %s: %w", name, err)
	}
	return nil
}
