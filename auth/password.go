// Package auth reúne o que o login precisa fora da camada HTTP, como o
// DefaultPasswordHasher do plugin Authentication do CakePHP.
package auth

import "golang.org/x/crypto/bcrypt"

// HashPassword gera o hash bcrypt da senha, como password_hash(PASSWORD_DEFAULT).
func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

// CheckPassword confere a senha com o hash. Aceita os hashes $2y$ que o PHP
// grava, então os dois frameworks leem as mesmas senhas.
func CheckPassword(hash, password string) bool {
	return hash != "" && bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
