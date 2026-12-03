-- Locks nomeados compartilhados pelos processos do CMS (lock.SQL e DatabaseLockEngine).
IF OBJECT_ID('dbo.vereda_locks', 'U') IS NULL
    CREATE TABLE dbo.vereda_locks (
        name NVARCHAR(190) NOT NULL PRIMARY KEY,
        token CHAR(32) NOT NULL,
        expires_at BIGINT NOT NULL
    );
