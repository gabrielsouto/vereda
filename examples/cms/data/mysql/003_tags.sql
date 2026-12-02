-- Tags dos artigos (belongsToMany), com as mesmas tags fictícias do SQLite e do
-- SQL Server quando os artigos fictícios existem.
CREATE TABLE tags (
    id INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title NVARCHAR(191) NOT NULL,
    CONSTRAINT ux_tags_title UNIQUE (title)
);
CREATE TABLE articles_tags (
    article_id INT NOT NULL,
    tag_id INT NOT NULL,
    PRIMARY KEY (article_id, tag_id),
    CONSTRAINT fk_articles_tags_articles FOREIGN KEY (article_id) REFERENCES articles(id) ON DELETE CASCADE,
    CONSTRAINT fk_articles_tags_tags FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
);
CREATE INDEX ix_articles_tags_tag_id ON articles_tags(tag_id);
INSERT INTO tags (id, title)
    SELECT 1, 'cakephp' FROM DUAL WHERE EXISTS (SELECT 1 FROM articles WHERE id = 10)
    UNION ALL SELECT 2, 'go' FROM DUAL WHERE EXISTS (SELECT 1 FROM articles WHERE id = 10)
    UNION ALL SELECT 3, 'feira' FROM DUAL WHERE EXISTS (SELECT 1 FROM articles WHERE id = 20);
INSERT INTO articles_tags (article_id, tag_id)
    SELECT article_id, tag_id FROM (SELECT 10 AS article_id, 1 AS tag_id UNION ALL SELECT 10, 2 UNION ALL SELECT 20, 3) AS ligacoes
    WHERE EXISTS (SELECT 1 FROM tags WHERE id = ligacoes.tag_id);
