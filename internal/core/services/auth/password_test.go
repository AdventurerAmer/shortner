package auth

import (
	"strings"
	"testing"
)

const password = "This is magic in my bones."

func TestHashPassword(t *testing.T) {
	t.Parallel()

	hash, err := hashPassword(t.Context(), password)
	if err != nil {
		t.Fatalf("expected no error, got %+v", err)
	}

	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Errorf("expected a PHC string with the default params, got %q", hash)
	}

	again, err := hashPassword(t.Context(), password)
	if err != nil {
		t.Fatalf("expected no error, got %+v", err)
	}

	if again == hash {
		t.Errorf("expected a different hash than %q, got %q", hash, again)
	}
}

func TestVerifyPassword(t *testing.T) {
	t.Parallel()

	hash, err := hashPassword(t.Context(), password)
	if err != nil {
		t.Fatalf("expected no error, got %+v", err)
	}

	again, err := hashPassword(t.Context(), password)
	if err != nil {
		t.Fatalf("expected no error, got %+v", err)
	}

	cases := []struct {
		name     string
		password string
		hash     string
		match    bool
	}{
		{"right password", password, hash, true},
		{"right password, other salt", password, again, true},
		{"one letter more", password + "s", hash, false},
		{"other case", strings.ToUpper(password), hash, false},
		{"empty", "", hash, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			match, err := verifyPassword(t.Context(), tc.password, tc.hash)
			if err != nil {
				t.Errorf("expected no error, got %+v", err)
				return
			}
			if match != tc.match {
				t.Errorf("expected %t, got %t", tc.match, match)
			}
		})
	}

	if _, err := verifyPassword(t.Context(), password, "$$$"); err == nil {
		t.Errorf("expected an error, got nil")
	}
}
