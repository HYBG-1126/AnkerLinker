package anker

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"fmt"
)

// AESGCMEncrypt seals plain with AES-128-GCM and returns the ciphertext with
// its 16-byte tag appended, the layout the device expects.
func AESGCMEncrypt(plain, key, nonce, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, nonce, plain, aad), nil
}

// AESGCMDecrypt opens cipherWithTag, the ciphertext with its tag appended.
func AESGCMDecrypt(cipherWithTag, key, nonce, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, cipherWithTag, aad)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// ECDHKeyPair is the client's P-256 ephemeral key pair.
type ECDHKeyPair struct {
	priv *ecdh.PrivateKey
}

// NewECDHKeyPair generates a fresh P-256 key pair.
func NewECDHKeyPair() (*ECDHKeyPair, error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &ECDHKeyPair{priv: priv}, nil
}

// PublicCoordinates returns the 64-byte X||Y coordinates, without the
// 0x04 uncompressed-point prefix.
func (k *ECDHKeyPair) PublicCoordinates() []byte {
	encoded := k.priv.PublicKey().Bytes() // 0x04 || X || Y
	if len(encoded) != 65 {
		return nil
	}
	out := make([]byte, 64)
	copy(out, encoded[1:])
	return out
}

// SharedSecret derives the 32-byte ECDH secret with the peer's 64-byte
// X||Y coordinates.
func (k *ECDHKeyPair) SharedSecret(peerCoordinates []byte) ([]byte, error) {
	if len(peerCoordinates) != 64 {
		return nil, fmt.Errorf("anker: peer key is %d bytes, want 64", len(peerCoordinates))
	}
	encoded := make([]byte, 65)
	encoded[0] = 0x04
	copy(encoded[1:], peerCoordinates)
	peer, err := ecdh.P256().NewPublicKey(encoded)
	if err != nil {
		return nil, fmt.Errorf("anker: parse peer key: %w", err)
	}
	return k.priv.ECDH(peer)
}
