package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordUsesArgon2idPHCFormat(t *testing.T) {
	hash, err := hashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=1,p=4$") {
		t.Fatalf("hash = %q, want argon2id PHC string with the configured parameters", hash)
	}
}

func TestHashPasswordIsSalted(t *testing.T) {
	a, _ := hashPassword("same-password")
	b, _ := hashPassword("same-password")
	if a == b {
		t.Fatal("two hashes of the same password are equal, want different salts")
	}
}

func TestVerifyPassword(t *testing.T) {
	hash, err := hashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := verifyPassword("correct-horse", hash); err != nil || !ok {
		t.Fatalf("verify correct password = %v, %v; want true, nil", ok, err)
	}
	if ok, err := verifyPassword("wrong-horse", hash); err != nil || ok {
		t.Fatalf("verify wrong password = %v, %v; want false, nil", ok, err)
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, hash := range []string{"", "plain", "$argon2i$v=19$m=65536,t=1,p=4$a$b", "$argon2id$v=19$m=x$a$b",
		"$argon2id$v=19$m=65536,t=0,p=4$YWFhYWFhYWFhYWFhYWFhYQ$YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI",
		"$argon2id$v=19$m=65536,t=1,p=0$YWFhYWFhYWFhYWFhYWFhYQ$YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI",
		"$argon2id$v=19$m=4194304,t=1,p=4$YWFhYWFhYWFhYWFhYWFhYQ$YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI",
	} {
		if _, err := verifyPassword("x", hash); err == nil {
			t.Fatalf("verifyPassword(%q) error = nil, want error", hash)
		}
	}
}
