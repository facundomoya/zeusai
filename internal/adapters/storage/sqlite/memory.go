package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var _ ports.MemoryStore = (*Store)(nil)

// ProjectID returns the id of the project at path, registering it if new.
func (s *Store) ProjectID(ctx context.Context, path string) (int64, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO projects (path, name, created_at) VALUES (?, ?, ?) ON CONFLICT(path) DO NOTHING`,
		path, filepath.Base(path), formatTime(time.Now()))
	if err != nil {
		return 0, fmt.Errorf("register project: %w", err)
	}
	var id int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM projects WHERE path = ?`, path).Scan(&id); err != nil {
		return 0, fmt.Errorf("read project: %w", err)
	}
	return id, nil
}

// AddEvent saves a task and returns its id.
func (s *Store) AddEvent(ctx context.Context, e core.Event) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO events (project_id, created_at, prompt, task_type, provider, model, outcome, duration_ms,
		 input_tokens, output_tokens, premium_requests, files_changed, attachments)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ProjectID, formatTime(e.CreatedAt), e.Prompt, e.TaskType, e.Provider, e.Model, e.Outcome, e.Duration.Milliseconds(),
		e.Usage.InputTokens, e.Usage.OutputTokens, e.Usage.PremiumRequests, toJSON(e.FilesChanged), toJSON(e.Attachments))
	if err != nil {
		return 0, fmt.Errorf("add event: %w", err)
	}
	return res.LastInsertId()
}

// AddMemory saves a curated memory.
func (s *Store) AddMemory(ctx context.Context, m core.Memory) error {
	var eventID any
	if m.EventID != 0 {
		eventID = m.EventID
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO memories (project_id, created_at, kind, content, event_id) VALUES (?, ?, ?, ?, ?)`,
		m.ProjectID, formatTime(m.CreatedAt), m.Kind, m.Content, eventID)
	if err != nil {
		return fmt.Errorf("add memory: %w", err)
	}
	return nil
}

// Search returns the memories of a project that best match any word of query.
func (s *Store) Search(ctx context.Context, projectID int64, query string, limit int) ([]core.Memory, error) {
	match := ftsQuery(query)
	if match == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.id, m.project_id, m.created_at, m.kind, m.content, m.event_id
		 FROM memories_fts JOIN memories m ON m.id = memories_fts.rowid
		 WHERE memories_fts MATCH ? AND m.project_id = ?
		 ORDER BY rank LIMIT ?`,
		match, projectID, limit)
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}
	defer rows.Close()

	var found []core.Memory
	for rows.Next() {
		var m core.Memory
		var created string
		var eventID sql.NullInt64
		if err := rows.Scan(&m.ID, &m.ProjectID, &created, &m.Kind, &m.Content, &eventID); err != nil {
			return nil, fmt.Errorf("read memory: %w", err)
		}
		if m.CreatedAt, err = parseTime(created); err != nil {
			return nil, fmt.Errorf("read memory time: %w", err)
		}
		m.EventID = eventID.Int64
		found = append(found, m)
	}
	return found, rows.Err()
}

// ftsQuery turns free text into an FTS5 query that matches any of its words.
// Each word is quoted so user input can never break the FTS5 syntax.
func ftsQuery(text string) string {
	words := strings.Fields(text)
	for i, w := range words {
		words[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
	}
	return strings.Join(words, " OR ")
}

func toJSON(list []string) string {
	if list == nil {
		list = []string{}
	}
	data, _ := json.Marshal(list) // a []string always marshals
	return string(data)
}
