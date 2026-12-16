package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var _ ports.UsageStore = (*Store)(nil)

// Record saves one provider call.
func (s *Store) Record(ctx context.Context, u core.UsageRecord) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO usage (created_at, provider, model, outcome, duration_ms) VALUES (?, ?, ?, ?, ?)`,
		formatTime(u.CreatedAt), u.Provider, u.Model, u.Outcome, u.Duration.Milliseconds())
	if err != nil {
		return fmt.Errorf("record usage: %w", err)
	}
	return nil
}

// State returns the last known state of a provider, or core.ErrNotFound.
func (s *Store) State(ctx context.Context, provider string) (core.ProviderState, error) {
	st := core.ProviderState{Provider: provider}
	var resetAt, checkedAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT status, access, plan, version, reset_at, checked_at FROM provider_state WHERE provider = ?`,
		provider).Scan(&st.Status, &st.Access, &st.Plan, &st.Version, &resetAt, &checkedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return st, fmt.Errorf("provider %s: %w", provider, core.ErrNotFound)
	}
	if err != nil {
		return st, fmt.Errorf("read provider state: %w", err)
	}
	if st.ResetAt, err = parseTime(resetAt); err != nil {
		return st, fmt.Errorf("read reset time: %w", err)
	}
	if st.CheckedAt, err = parseTime(checkedAt); err != nil {
		return st, fmt.Errorf("read check time: %w", err)
	}
	return st, nil
}

// SetState saves the state of a provider, replacing the previous one.
func (s *Store) SetState(ctx context.Context, st core.ProviderState) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO provider_state (provider, status, access, plan, version, reset_at, checked_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(provider) DO UPDATE SET
		   status = excluded.status, access = excluded.access, plan = excluded.plan,
		   version = excluded.version, reset_at = excluded.reset_at, checked_at = excluded.checked_at`,
		st.Provider, st.Status, st.Access, st.Plan, st.Version, formatTime(st.ResetAt), formatTime(st.CheckedAt))
	if err != nil {
		return fmt.Errorf("save provider state: %w", err)
	}
	return nil
}
