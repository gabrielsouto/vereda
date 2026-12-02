-- O MySQL gera o id dos artigos com AUTO_INCREMENT. O schema.sql declara a
-- chave estrangeira na própria coluna, que o MySQL ignora; aqui ela é criada.
ALTER TABLE articles MODIFY id INT NOT NULL AUTO_INCREMENT;
ALTER TABLE articles ADD CONSTRAINT fk_articles_users FOREIGN KEY (user_id) REFERENCES users(id);
