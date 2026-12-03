IF COL_LENGTH('dbo.categories', 'tree_key') IS NULL
BEGIN
    ALTER TABLE dbo.categories ADD tree_key VARCHAR(32) NOT NULL CONSTRAINT df_categories_tree_key DEFAULT 'main';
    EXEC('CREATE INDEX ix_categories_scope_lft ON dbo.categories(tree_key, lft)');
    EXEC('CREATE INDEX ix_categories_scope_parent ON dbo.categories(tree_key, parent_id)');
END;
IF NOT EXISTS (SELECT 1 FROM dbo.tree_locks WHERE name = 'categories:archive')
    INSERT INTO dbo.tree_locks (name, token) VALUES ('categories:archive', 0);
