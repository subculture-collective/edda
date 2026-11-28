// Package llmaccess decides which model provider serves each request.
//
// Owner accounts use the providers configured for the server (llm.* config):
// the owner's own subscriptions and keys. Every other account uses only the
// provider it saved itself, and an LLM call without one fails with
// llm.ErrProviderRequired. Saved keys are encrypted at rest.
package llmaccess

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// Keyring encrypts user secrets with AES-256-GCM. New ciphertext always uses
// the current key; previous keys only decrypt, so a key can be rotated by
// making it previous and adding a new current key.
type Keyring struct {
	currentID string
	keys      map[string]cipher.AEAD
}

// NewKeyring builds a keyring from base64 keys of 32 bytes. An empty current
// key returns a nil keyring: users then cannot save providers.
func NewKeyring(current string, previous []string) (*Keyring, error) {
	if current == "" {
		return nil, nil
	}
	k := &Keyring{keys: map[string]cipher.AEAD{}}
	for i, encoded := range append([]string{current}, previous...) {
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(raw) != 32 {
			return nil, errors.New("secret keys must be base64 of 32 bytes")
		}
		block, err := aes.NewCipher(raw)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		id := keyID(raw)
		if i == 0 {
			k.currentID = id
		}
		k.keys[id] = aead
	}
	return k, nil
}

// keyID names a key without revealing it.
func keyID(raw []byte) string {
	sum := sha256.Sum256(append([]byte("edda user secret key\x00"), raw...))
	return hex.EncodeToString(sum[:8])
}

// CurrentID names the key Seal uses.
func (k *Keyring) CurrentID() string { return k.currentID }

// Seal encrypts plaintext with the current key. aad binds the ciphertext to
// its row, so it cannot be moved to another user or provider.
func (k *Keyring) Seal(plaintext, aad []byte) (id string, ciphertext []byte, err error) {
	aead := k.keys[k.currentID]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", nil, err
	}
	return k.currentID, aead.Seal(nonce, nonce, plaintext, aad), nil
}

// Open decrypts ciphertext written by Seal with the key named id.
func (k *Keyring) Open(id string, ciphertext, aad []byte) ([]byte, error) {
	aead, ok := k.keys[id]
	if !ok {
		return nil, fmt.Errorf("secret was encrypted with unknown key %q; add it to server.previoussecretkeys", id)
	}
	if len(ciphertext) < aead.NonceSize() {
		return nil, errors.New("secret ciphertext is truncated")
	}
	nonce, sealed := ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():]
	plaintext, err := aead.Open(nil, nonce, sealed, aad)
	if err != nil {
		return nil, errors.New("secret failed authentication")
	}
	return plaintext, nil
}
