CREATE TABLE plan_windows (
    provider TEXT NOT NULL,
    name     TEXT NOT NULL,
    used     REAL NOT NULL,
    reset_at TEXT NOT NULL,
    PRIMARY KEY (provider, name)
);
