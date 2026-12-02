-- Atualiza os bancos do laboratório criados antes do finder por slug.
IF OBJECT_ID('dbo.articles', 'U') IS NOT NULL AND COL_LENGTH('dbo.articles', 'slug') IS NULL
BEGIN
    ALTER TABLE dbo.articles ADD slug NVARCHAR(191) NULL;
    -- O próximo lote é compilado depois da criação da coluna.
    EXEC(N'UPDATE dbo.articles SET slug = CASE id
        WHEN 10 THEN ''primeira-pauta''
        WHEN 20 THEN ''mapa-da-feira''
        WHEN 30 THEN ''notas-de-campo''
        ELSE CONCAT(''artigo-'', id) END');
    EXEC(N'ALTER TABLE dbo.articles ALTER COLUMN slug NVARCHAR(191) NOT NULL');
    EXEC(N'CREATE UNIQUE INDEX ux_articles_slug ON dbo.articles(slug)');
END;
