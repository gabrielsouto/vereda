-- Locks nomeados compartilhados pelos processos do CMS (lock.SQL e DatabaseLockEngine).
CREATE TABLE IF NOT EXISTS vereda_locks (
    name VARCHAR(190) NOT NULL PRIMARY KEY,
    token CHAR(32) NOT NULL,
    expires_at BIGINT NOT NULL
);
