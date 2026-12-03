IF COL_LENGTH('dbo.users', 'article_count') IS NULL
BEGIN
    ALTER TABLE dbo.users ADD article_count INTEGER NOT NULL CONSTRAINT df_users_article_count DEFAULT 0;
    EXEC('UPDATE dbo.users SET article_count = (SELECT COUNT(*) FROM dbo.articles WHERE articles.user_id = users.id)');
END;
