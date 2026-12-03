ALTER TABLE categories ADD COLUMN tree_key VARCHAR(32) NOT NULL DEFAULT 'main';
CREATE INDEX ix_categories_scope_lft ON categories(tree_key, lft);
CREATE INDEX ix_categories_scope_parent ON categories(tree_key, parent_id);
INSERT INTO tree_locks (name, token) VALUES ('categories:archive', 0);
