IF OBJECT_ID('dbo.articles_translations', 'U') IS NULL
BEGIN
    CREATE TABLE dbo.articles_translations (
        id INTEGER NOT NULL REFERENCES dbo.articles(id) ON DELETE CASCADE,
        locale VARCHAR(16) NOT NULL,
        title NVARCHAR(200) NULL,
        PRIMARY KEY (id, locale)
    );
END;
