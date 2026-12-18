package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var _ ports.UsageStore = (*Store)(nil)

func (s *Store) Record(ctx context.Context, u core.UsageRecord) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO usage (created_at, provider, model, outcome, duration_ms) VALUES (?, ?, ?, ?, ?)`,
		formatTime(u.CreatedAt), u.Provider, u.Model, u.Outcome, u.Duration.Milliseconds())
	if err != nil {
		return fmt.Errorf("record usage: %w", err)
	}
	return nil
}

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

func (s *Store) Totals(ctx context.Context, since time.Time) ([]core.UsageTotal, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT provider, COUNT(*), SUM(input_tokens), SUM(output_tokens), SUM(premium_requests)
		 FROM events WHERE created_at >= ? GROUP BY provider ORDER BY provider`, formatTime(since))
	if err != nil {
		return nil, fmt.Errorf("read usage totals: %w", err)
	}
	defer rows.Close()
	var totals []core.UsageTotal
	for rows.Next() {
		var t core.UsageTotal
		if err := rows.Scan(&t.Provider, &t.Tasks, &t.InputTokens, &t.OutputTokens, &t.PremiumRequests); err != nil {
			return nil, fmt.Errorf("read usage totals: %w", err)
		}
		totals = append(totals, t)
	}
	return totals, rows.Err()
}

func (s *Store) SetWindows(ctx context.Context, provider string, windows []core.PlanWindow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save plan windows: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM plan_windows WHERE provider = ?`, provider); err != nil {
		return fmt.Errorf("save plan windows: %w", err)
	}
	for _, w := range windows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO plan_windows (provider, name, used, reset_at) VALUES (?, ?, ?, ?)`,
			provider, w.Name, w.Used, formatTime(w.ResetAt)); err != nil {
			return fmt.Errorf("save plan windows: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Store) Windows(ctx context.Context) ([]core.PlanWindow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT provider, name, used, reset_at FROM plan_windows ORDER BY provider, name`)
	if err != nil {
		return nil, fmt.Errorf("read plan windows: %w", err)
	}
	defer rows.Close()
	var windows []core.PlanWindow
	for rows.Next() {
		var w core.PlanWindow
		var resetAt string
		if err := rows.Scan(&w.Provider, &w.Name, &w.Used, &resetAt); err != nil {
			return nil, fmt.Errorf("read plan windows: %w", err)
		}
		if w.ResetAt, err = parseTime(resetAt); err != nil {
			return nil, fmt.Errorf("read plan windows: %w", err)
		}
		windows = append(windows, w)
	}
	return windows, rows.Err()
}
