CREATE TABLE articles_translations (
    id INTEGER NOT NULL,
    locale VARCHAR(16) NOT NULL,
    title VARCHAR(200) NULL,
    PRIMARY KEY (id, locale),
    FOREIGN KEY (id) REFERENCES articles(id) ON DELETE CASCADE
);
