-- Senha dos usuários para o login, com hash bcrypt (password_hash do PHP).
-- Os dois autores fictícios recebem a senha de laboratório "vereda-lab".
ALTER TABLE users ADD COLUMN password VARCHAR(255) NULL;
UPDATE users SET password = '$2y$10$ni66qbmP9O7RWLE/Bd6nM.l724nBne2UGVwrQkDZLDZ2Xzo1QS1k6' WHERE id IN (7, 9);
