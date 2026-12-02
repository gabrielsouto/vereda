package auth

import "testing"

func TestPassword(t *testing.T) {
	// Hash gravado pelo password_hash() do PHP 8.2 nas migrações 004 (senha de laboratório).
	const php = "$2y$10$ni66qbmP9O7RWLE/Bd6nM.l724nBne2UGVwrQkDZLDZ2Xzo1QS1k6"
	if !CheckPassword(php, "vereda-lab") || CheckPassword(php, "outra") || CheckPassword("", "") {
		t.Fatal("conferência inesperada do hash do PHP")
	}
	h, err := HashPassword("nova senha")
	if err != nil || !CheckPassword(h, "nova senha") {
		t.Fatalf("hash gerado em Go: %q %v", h, err)
	}
}
