-- Senha dos usuários para o login, com hash bcrypt (password_hash do PHP).
-- Os dois autores fictícios recebem a senha de laboratório "vereda-lab".
IF COL_LENGTH('dbo.users', 'password') IS NULL
BEGIN
    EXEC(N'ALTER TABLE dbo.users ADD password NVARCHAR(255) NULL');
    EXEC(N'UPDATE dbo.users SET password = N''$2y$10$ni66qbmP9O7RWLE/Bd6nM.l724nBne2UGVwrQkDZLDZ2Xzo1QS1k6'' WHERE id IN (7, 9)');
END;
