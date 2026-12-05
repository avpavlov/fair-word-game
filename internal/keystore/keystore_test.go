package keystore

import (
	"bytes"
	"testing"
)

func testKeystore(t *testing.T, fill byte) *Keystore {
	t.Helper()
	ks, err := New(bytes.Repeat([]byte{fill}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return ks
}

func TestNewRejectsWrongKeyLength(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Fatal("a 16-byte master key must be rejected")
	}
}

func TestSealKeyOpenKey(t *testing.T) {
	ks := testKeystore(t, 7)
	key, address, err := NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	sealed := ks.SealKey(key)

	opened, err := ks.OpenKey(sealed, address)
	if err != nil || !opened.Equal(key) {
		t.Fatalf("opening with the key's address must give the key back: %v", err)
	}
	if bytes.Equal(ks.SealKey(key), sealed) {
		t.Fatal("sealing twice must give different ciphertexts (random nonce)")
	}

	_, otherAddress, _ := NewAccount()
	if _, err := ks.OpenKey(sealed, otherAddress); err == nil {
		t.Fatal("a key sealed for one address must not open for another")
	}
	if _, err := testKeystore(t, 8).OpenKey(sealed, address); err == nil {
		t.Fatal("a different master key must not decrypt")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := ks.OpenKey(sealed, address); err == nil {
		t.Fatal("tampered data must not decrypt")
	}
}
