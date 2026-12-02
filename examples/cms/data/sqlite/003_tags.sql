-- Tags dos artigos (belongsToMany) no SQLite da demonstração.
-- O mesmo esquema e os mesmos dados de sqlserver/003_tags.sql.
CREATE TABLE tags (
    id INTEGER PRIMARY KEY NOT NULL,
    title NVARCHAR(191) NOT NULL UNIQUE
);
CREATE TABLE articles_tags (
    article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (article_id, tag_id)
);
CREATE INDEX ix_articles_tags_tag_id ON articles_tags(tag_id);
INSERT INTO tags (id, title) VALUES (1, 'cakephp'), (2, 'go'), (3, 'feira');
INSERT INTO articles_tags (article_id, tag_id) VALUES (10, 1), (10, 2), (20, 3);
