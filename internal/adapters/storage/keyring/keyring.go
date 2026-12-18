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

type Store struct{}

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

func (Store) Set(name, value string) error {
	if err := gokeyring.Set(service, name, value); err != nil {
		return fmt.Errorf("save secret %s: %w", name, err)
	}
	return nil
}
