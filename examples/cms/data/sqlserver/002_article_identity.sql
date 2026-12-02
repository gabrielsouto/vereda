-- Converte articles.id em IDENTITY para o banco gerar a chave dos artigos novos.
-- O SQL Server não altera uma coluna existente para IDENTITY: a tabela é recriada,
-- as linhas são copiadas com IDENTITY_INSERT e os índices voltam com os mesmos nomes.
-- Depois da cópia, o próximo id é o maior id copiado + 1. Não faz nada se já for IDENTITY.
IF COLUMNPROPERTY(OBJECT_ID('dbo.articles'), 'id', 'IsIdentity') = 0
BEGIN
    EXEC(N'CREATE TABLE dbo.articles_identity (
        id INT IDENTITY(1, 1) NOT NULL CONSTRAINT pk_articles PRIMARY KEY,
        title NVARCHAR(200) NOT NULL,
        slug NVARCHAR(191) NOT NULL,
        user_id INT NOT NULL
    )');
    EXEC(N'SET IDENTITY_INSERT dbo.articles_identity ON;
        INSERT INTO dbo.articles_identity (id, title, slug, user_id)
        SELECT id, title, slug, user_id FROM dbo.articles;
        SET IDENTITY_INSERT dbo.articles_identity OFF;');
    EXEC(N'DROP TABLE dbo.articles');
    EXEC sp_rename N'dbo.articles_identity', N'articles';
    EXEC(N'ALTER TABLE dbo.articles ADD CONSTRAINT fk_articles_users FOREIGN KEY (user_id) REFERENCES dbo.users(id)');
    EXEC(N'CREATE INDEX ix_articles_user_id ON dbo.articles(user_id)');
    EXEC(N'CREATE UNIQUE INDEX ux_articles_slug ON dbo.articles(slug)');
END;
