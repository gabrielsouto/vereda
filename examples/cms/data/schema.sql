CREATE TABLE users (
    id INTEGER PRIMARY KEY NOT NULL,
    email VARCHAR(254) NOT NULL UNIQUE
);
CREATE TABLE articles (
    id INTEGER PRIMARY KEY NOT NULL,
    title NVARCHAR(200) NOT NULL,
    slug NVARCHAR(191) NOT NULL,
    user_id INTEGER NOT NULL REFERENCES users(id)
);
CREATE INDEX ix_articles_user_id ON articles(user_id);
CREATE UNIQUE INDEX ux_articles_slug ON articles(slug);
