IF OBJECT_ID('dbo.categories', 'U') IS NULL
BEGIN
    CREATE TABLE dbo.categories (
        id INTEGER IDENTITY PRIMARY KEY,
        name NVARCHAR(100) NOT NULL,
        parent_id INTEGER NULL REFERENCES dbo.categories(id),
        lft INTEGER NOT NULL,
        rght INTEGER NOT NULL
    );
    CREATE INDEX ix_categories_parent ON dbo.categories(parent_id);
    CREATE INDEX ix_categories_lft ON dbo.categories(lft);
END;
IF OBJECT_ID('dbo.tree_locks', 'U') IS NULL
BEGIN
    CREATE TABLE dbo.tree_locks (name VARCHAR(100) PRIMARY KEY, token INTEGER NOT NULL);
    INSERT INTO dbo.tree_locks (name, token) VALUES ('categories', 0);
END;
