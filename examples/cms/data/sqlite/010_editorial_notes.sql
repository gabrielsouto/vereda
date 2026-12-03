ALTER TABLE users ADD COLUMN editorial_total INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN editorial_open INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN editorial_priority INTEGER NOT NULL DEFAULT 0;
CREATE TABLE editorial_notes (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    subject VARCHAR(160) NOT NULL,
    state VARCHAR(6) NOT NULL CHECK (state IN ('open', 'closed')),
    priority BOOLEAN NOT NULL,
    recorded_at DATETIME NOT NULL,
    revised_at DATETIME NOT NULL,
    reviewed_at DATETIME NULL
);
CREATE INDEX ix_editorial_notes_user ON editorial_notes(user_id, state, priority);
