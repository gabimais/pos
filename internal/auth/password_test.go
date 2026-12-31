package auth

import "testing"

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("senha-com-mais-de-12")
	if err != nil {
		t.Fatalf("HashPassword() erro: %v", err)
	}
	if hash == "senha-com-mais-de-12" {
		t.Fatal("senha não pode ser armazenada em texto puro")
	}
	ok, err := VerifyPassword("senha-com-mais-de-12", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword() válido = %v, erro = %v", ok, err)
	}
	ok, err = VerifyPassword("senha-incorreta", hash)
	if err != nil || ok {
		t.Fatalf("VerifyPassword() inválido = %v, erro = %v", ok, err)
	}
}
