-- Fila de jobs compartilhada pelo console Go (queue.SQL) e pela referência CakePHP (DatabaseQueue).
IF OBJECT_ID('dbo.vereda_jobs', 'U') IS NULL
    CREATE TABLE dbo.vereda_jobs (
        id BIGINT IDENTITY(1,1) PRIMARY KEY,
        queue VARCHAR(64) NOT NULL,
        job VARCHAR(190) NOT NULL,
        payload NVARCHAR(MAX) NOT NULL,
        state VARCHAR(16) NOT NULL,
        attempts INT NOT NULL,
        max_attempts INT NOT NULL,
        available_at BIGINT NOT NULL,
        reserved_by VARCHAR(100) NULL,
        reserved_until BIGINT NULL,
        last_error NVARCHAR(MAX) NULL,
        created_at BIGINT NOT NULL,
        finished_at BIGINT NULL
    );
GO
IF NOT EXISTS (SELECT 1 FROM sys.indexes WHERE name = 'vereda_jobs_ready')
    CREATE INDEX vereda_jobs_ready ON dbo.vereda_jobs (queue, state, available_at);
