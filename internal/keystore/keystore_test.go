package keystore

import (
	"bytes"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

func testKeystore(t *testing.T, fill byte) *Keystore {
	t.Helper()
	ks, err := New(bytes.Repeat([]byte{fill}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return ks
}

// decrypt opens what seal produced, straight through the cipher.
func decrypt(ks *Keystore, sealed []byte, label string) ([]byte, error) {
	n := ks.aead.NonceSize()
	return ks.aead.Open(nil, sealed[:n], sealed[n:], []byte(label))
}

func TestNewRejectsWrongKeyLength(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Fatal("a 16-byte master key must be rejected")
	}
}

func TestSealKey(t *testing.T) {
	ks := testKeystore(t, 7)
	key, address, err := NewAccount()
	if err != nil {
		t.Fatal(err)
	}
	sealed := ks.SealKey(key)

	raw, err := decrypt(ks, sealed, address.Hex())
	if err != nil || !bytes.Equal(raw, crypto.FromECDSA(key)) {
		t.Fatalf("decrypting with the key's address must give the key back: %v", err)
	}
	if bytes.Equal(ks.SealKey(key), sealed) {
		t.Fatal("sealing twice must give different ciphertexts (random nonce)")
	}

	_, otherAddress, _ := NewAccount()
	if _, err := decrypt(ks, sealed, otherAddress.Hex()); err == nil {
		t.Fatal("a key sealed for one address must not open for another")
	}
	if _, err := decrypt(testKeystore(t, 8), sealed, address.Hex()); err == nil {
		t.Fatal("a different master key must not decrypt")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := decrypt(ks, sealed, address.Hex()); err == nil {
		t.Fatal("tampered data must not decrypt")
	}
}
