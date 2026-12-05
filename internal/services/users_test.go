package services

import (
	"bytes"
	"testing"
)

func TestValidUsername(t *testing.T) {
	for _, name := range []string{"bob", "alice_42", "abcdefghijklmnopqrstuvwxyz012345"} {
		if !validUsername.MatchString(name) {
			t.Errorf("%q should be valid", name)
		}
	}
	for _, name := range []string{"", "ab", "Alice", "bob smith", "bob-smith", "abcdefghijklmnopqrstuvwxyz0123456"} {
		if validUsername.MatchString(name) {
			t.Errorf("%q should be invalid", name)
		}
	}
}

func TestAPIKeys(t *testing.T) {
	a, b := newAPIKey(), newAPIKey()
	if len(a) != 64 || a == b {
		t.Fatalf("API keys must be 64 hex characters and random: %q, %q", a, b)
	}
	if !bytes.Equal(hashAPIKey(a), hashAPIKey(a)) || bytes.Equal(hashAPIKey(a), hashAPIKey(b)) {
		t.Fatal("the hash must be stable and differ between keys")
	}
}
