-- Fila de jobs compartilhada pelo console Go (queue.SQL) e pela referência CakePHP (DatabaseQueue).
CREATE TABLE IF NOT EXISTS vereda_jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    queue VARCHAR(64) NOT NULL,
    job VARCHAR(190) NOT NULL,
    payload TEXT NOT NULL,
    state VARCHAR(16) NOT NULL,
    attempts INT NOT NULL,
    max_attempts INT NOT NULL,
    available_at BIGINT NOT NULL,
    reserved_by VARCHAR(100) NULL,
    reserved_until BIGINT NULL,
    last_error TEXT NULL,
    created_at BIGINT NOT NULL,
    finished_at BIGINT NULL
);
CREATE INDEX IF NOT EXISTS vereda_jobs_ready ON vereda_jobs (queue, state, available_at);
