package security

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	if err := VerifyPassword(hash, "correct horse battery staple"); err != nil {
		t.Fatalf("VerifyPassword rejected a valid password: %v", err)
	}

	if err := VerifyPassword(hash, "wrong password"); err == nil {
		t.Fatal("VerifyPassword accepted an invalid password")
	}
}
