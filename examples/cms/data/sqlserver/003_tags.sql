-- Tags dos artigos (belongsToMany), com tags.id gerado pelo banco.
-- Roda depois da migração 002. Cria as duas tabelas quando faltam e, se os
-- artigos fictícios existem, grava as mesmas tags e ligações de sqlite/003_tags.sql.
IF OBJECT_ID('dbo.tags', 'U') IS NULL
BEGIN
    EXEC(N'CREATE TABLE dbo.tags (
        id INT IDENTITY(1, 1) NOT NULL CONSTRAINT pk_tags PRIMARY KEY,
        title NVARCHAR(191) NOT NULL CONSTRAINT ux_tags_title UNIQUE
    )');
    EXEC(N'CREATE TABLE dbo.articles_tags (
        article_id INT NOT NULL CONSTRAINT fk_articles_tags_articles REFERENCES dbo.articles(id) ON DELETE CASCADE,
        tag_id INT NOT NULL CONSTRAINT fk_articles_tags_tags REFERENCES dbo.tags(id) ON DELETE CASCADE,
        CONSTRAINT pk_articles_tags PRIMARY KEY (article_id, tag_id)
    )');
    EXEC(N'CREATE INDEX ix_articles_tags_tag_id ON dbo.articles_tags(tag_id)');
    IF EXISTS (SELECT 1 FROM dbo.articles WHERE id = 10) AND EXISTS (SELECT 1 FROM dbo.articles WHERE id = 20)
    BEGIN
        EXEC(N'SET IDENTITY_INSERT dbo.tags ON;
            INSERT INTO dbo.tags (id, title) VALUES (1, N''cakephp''), (2, N''go''), (3, N''feira'');
            SET IDENTITY_INSERT dbo.tags OFF;');
        EXEC(N'INSERT INTO dbo.articles_tags (article_id, tag_id) VALUES (10, 1), (10, 2), (20, 3)');
    END
END;
