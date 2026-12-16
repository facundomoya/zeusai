package apiagent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"zeusai/internal/core"
)

type fakeSecrets map[string]string

func (f fakeSecrets) Get(name string) (string, error) {
	if v, ok := f[name]; ok {
		return v, nil
	}
	return "", core.ErrNotFound
}

func (f fakeSecrets) Set(name, value string) error { f[name] = value; return nil }

func TestDetect(t *testing.T) {
	const envVar = "ZEUSAI_TEST_API_KEY"
	tests := []struct {
		name    string
		env     string
		secrets fakeSecrets
		status  int
		wantErr error
	}{
		{"no key anywhere", "", fakeSecrets{}, http.StatusOK, core.ErrNotFound},
		{"valid key from environment", "good", fakeSecrets{}, http.StatusOK, nil},
		{"valid key from secret store", "", fakeSecrets{envVar: "good"}, http.StatusOK, nil},
		{"rejected key", "bad", fakeSecrets{}, http.StatusUnauthorized, core.ErrInvalidKey},
		{"bad key answered with 400", "bad", fakeSecrets{}, http.StatusBadRequest, core.ErrInvalidKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotHeader string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotHeader = r.Header.Get("Authorization")
				w.WriteHeader(tt.status)
			}))
			defer server.Close()
			t.Setenv(envVar, tt.env)

			p := &Provider{
				id: "api-test", envVar: envVar, url: server.URL, secrets: tt.secrets, client: server.Client(),
				headers: func(key string) map[string]string {
					return map[string]string{"Authorization": "Bearer " + key}
				},
			}
			_, err := p.Detect(context.Background())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != core.ErrNotFound && gotHeader == "" {
				t.Error("the key was not sent")
			}
		})
	}
}

func TestDetectUnexpectedStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	t.Setenv("ZEUSAI_TEST_API_KEY", "good")

	p := &Provider{
		id: "api-test", envVar: "ZEUSAI_TEST_API_KEY", url: server.URL, client: server.Client(),
		headers: func(string) map[string]string { return nil },
	}
	_, err := p.Detect(context.Background())
	if err == nil || errors.Is(err, core.ErrInvalidKey) || errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want an unexpected-status error", err)
	}
}

func TestAllUsesSecretStore(t *testing.T) {
	secrets := fakeSecrets{}
	for _, p := range All(secrets) {
		if p.secrets == nil {
			t.Errorf("%s has no secret store", p.ID())
		}
	}
}
