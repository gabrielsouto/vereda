CREATE TABLE categories (
    id INTEGER PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    parent_id INTEGER REFERENCES categories(id),
    lft INTEGER NOT NULL,
    rght INTEGER NOT NULL
);
CREATE INDEX ix_categories_parent ON categories(parent_id);
CREATE INDEX ix_categories_lft ON categories(lft);
CREATE TABLE tree_locks (name VARCHAR(100) PRIMARY KEY, token INTEGER NOT NULL);
INSERT INTO tree_locks (name, token) VALUES ('categories', 0);
