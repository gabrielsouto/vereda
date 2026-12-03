ALTER TABLE users ADD COLUMN article_count INTEGER NOT NULL DEFAULT 0;
UPDATE users SET article_count = (SELECT COUNT(*) FROM articles WHERE articles.user_id = users.id);
