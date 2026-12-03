IF COL_LENGTH('dbo.users', 'editorial_total') IS NULL
BEGIN
    ALTER TABLE dbo.users ADD editorial_total INTEGER NOT NULL CONSTRAINT df_users_editorial_total DEFAULT 0,
        editorial_open INTEGER NOT NULL CONSTRAINT df_users_editorial_open DEFAULT 0,
        editorial_priority INTEGER NOT NULL CONSTRAINT df_users_editorial_priority DEFAULT 0;
END;
IF OBJECT_ID('dbo.editorial_notes', 'U') IS NULL
BEGIN
    CREATE TABLE dbo.editorial_notes (
        id INTEGER IDENTITY PRIMARY KEY,
        user_id INTEGER NOT NULL REFERENCES dbo.users(id),
        subject NVARCHAR(160) NOT NULL,
        state VARCHAR(6) NOT NULL CHECK (state IN ('open', 'closed')),
        priority BIT NOT NULL,
        recorded_at DATETIME2(0) NOT NULL,
        revised_at DATETIME2(0) NOT NULL,
        reviewed_at DATETIME2(0) NULL
    );
    CREATE INDEX ix_editorial_notes_user ON dbo.editorial_notes(user_id, state, priority);
END;
