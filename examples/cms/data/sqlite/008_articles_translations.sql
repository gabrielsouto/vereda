CREATE TABLE articles_translations (
    id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    locale VARCHAR(16) NOT NULL,
    title VARCHAR(200) NULL,
    PRIMARY KEY (id, locale)
);
