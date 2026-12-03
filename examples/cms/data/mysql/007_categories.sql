CREATE TABLE categories (
    id INTEGER AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    parent_id INTEGER NULL REFERENCES categories(id),
    lft INTEGER NOT NULL,
    rght INTEGER NOT NULL,
    INDEX ix_categories_parent (parent_id),
    INDEX ix_categories_lft (lft),
    FOREIGN KEY (parent_id) REFERENCES categories(id)
);
CREATE TABLE tree_locks (name VARCHAR(100) PRIMARY KEY, token INTEGER NOT NULL);
INSERT INTO tree_locks (name, token) VALUES ('categories', 0);
