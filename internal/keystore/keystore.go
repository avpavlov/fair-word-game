// Package keystore generates Ethereum accounts and encrypts secrets before they
// are stored in the database.
//
// It uses AES-256-GCM with one master key from the environment, so the database
// only ever holds ciphertext. In production the master key would come from a
// secrets manager, or signing would move to a KMS/HSM.
package keystore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/rand"
	"errors"
	"fmt"

	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type Keystore struct {
	aead cipher.AEAD
}

// New creates a keystore from a 32-byte master key.
func New(masterKey []byte) (*Keystore, error) {
	if len(masterKey) != 32 {
		return nil, fmt.Errorf("master key must be 32 bytes, got %d", len(masterKey))
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Keystore{aead: aead}, nil
}

// seal encrypts plaintext. The result is nonce || ciphertext.
//
// label is authenticated but not encrypted: open must be given the same label.
// We pass what the secret belongs to, so a ciphertext copied onto another
// database row fails to decrypt instead of silently working.
func (k *Keystore) seal(plaintext []byte, label string) []byte {
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return k.aead.Seal(nonce, nonce, plaintext, []byte(label))
}

// NewAccount generates a new Ethereum account: a random private key, and the
// address derived from it.
func NewAccount() (*ecdsa.PrivateKey, ethcommon.Address, error) {
	key, err := crypto.GenerateKey()
	if err != nil {
		return nil, ethcommon.Address{}, err
	}
	return key, crypto.PubkeyToAddress(key.PublicKey), nil
}

// SealKey encrypts a private key, bound to its address.
func (k *Keystore) SealKey(key *ecdsa.PrivateKey) []byte {
	return k.seal(crypto.FromECDSA(key), crypto.PubkeyToAddress(key.PublicKey).Hex())
}

// open decrypts what seal produced.
func (k *Keystore) open(sealed []byte, label string) ([]byte, error) {
	n := k.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("sealed data too short")
	}
	plaintext, err := k.aead.Open(nil, sealed[:n], sealed[n:], []byte(label))
	if err != nil {
		return nil, errors.New("cannot decrypt: wrong master key or tampered data")
	}
	return plaintext, nil
}

// OpenKey decrypts a private key sealed for address. The key stays in memory only.
func (k *Keystore) OpenKey(sealed []byte, address ethcommon.Address) (*ecdsa.PrivateKey, error) {
	raw, err := k.open(sealed, address.Hex())
	if err != nil {
		return nil, err
	}
	return crypto.ToECDSA(raw)
}

// SealSaltedWord encrypts a word together with its salt: the random bytes hashed
// with a word, so its hash can't be found by hashing every word. label says what
// they belong to, as for seal.
func (k *Keystore) SealSaltedWord(salt [32]byte, word string, label string) []byte {
	return k.seal(append(salt[:], word...), label)
}

// OpenSaltedWord decrypts what SealSaltedWord produced, under the same label.
func (k *Keystore) OpenSaltedWord(sealed []byte, label string) (salt [32]byte, word string, err error) {
	plaintext, err := k.open(sealed, label)
	if err != nil {
		return salt, "", err
	}
	if len(plaintext) < len(salt) {
		return salt, "", errors.New("sealed data too short")
	}
	copy(salt[:], plaintext)
	return salt, string(plaintext[len(salt):]), nil
}
