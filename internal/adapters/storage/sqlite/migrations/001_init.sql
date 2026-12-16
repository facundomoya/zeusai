CREATE TABLE projects (
    id         INTEGER PRIMARY KEY,
    path       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE events (
    id            INTEGER PRIMARY KEY,
    project_id    INTEGER NOT NULL REFERENCES projects(id),
    created_at    TEXT NOT NULL,
    prompt        TEXT NOT NULL,
    task_type     TEXT NOT NULL,
    provider      TEXT NOT NULL,
    model         TEXT NOT NULL,
    outcome       TEXT NOT NULL,
    duration_ms   INTEGER NOT NULL,
    files_changed TEXT NOT NULL,
    attachments   TEXT NOT NULL
);

CREATE TABLE memories (
    id         INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id),
    created_at TEXT NOT NULL,
    kind       TEXT NOT NULL,
    content    TEXT NOT NULL,
    event_id   INTEGER REFERENCES events(id)
);

CREATE VIRTUAL TABLE memories_fts USING fts5(content, content='memories', content_rowid='id');

CREATE TRIGGER memories_ai AFTER INSERT ON memories BEGIN
    INSERT INTO memories_fts(rowid, content) VALUES (new.id, new.content);
END;

CREATE TRIGGER memories_ad AFTER DELETE ON memories BEGIN
    INSERT INTO memories_fts(memories_fts, rowid, content) VALUES ('delete', old.id, old.content);
END;

CREATE TRIGGER memories_au AFTER UPDATE ON memories BEGIN
    INSERT INTO memories_fts(memories_fts, rowid, content) VALUES ('delete', old.id, old.content);
    INSERT INTO memories_fts(rowid, content) VALUES (new.id, new.content);
END;

CREATE TABLE usage (
    id          INTEGER PRIMARY KEY,
    created_at  TEXT NOT NULL,
    provider    TEXT NOT NULL,
    model       TEXT NOT NULL,
    outcome     TEXT NOT NULL,
    duration_ms INTEGER NOT NULL
);

CREATE TABLE provider_state (
    provider   TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    access     TEXT NOT NULL,
    plan       TEXT NOT NULL,
    version    TEXT NOT NULL,
    reset_at   TEXT NOT NULL,
    checked_at TEXT NOT NULL
);
