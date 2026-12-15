package secure

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"time"
)

type SigningKey struct {
	PublicKey string `json:"publicKey"`
	Since     string `json:"since"`
	Until     string `json:"until"`
}
type SigningIdentity struct {
	PublicKey    string       `json:"publicKey"`
	KeySince     string       `json:"keySince"`
	KeyUntil     string       `json:"keyUntil"`
	PreviousKeys []SigningKey `json:"previousKeys"`
}

func SigningKeyAt(identity SigningIdentity, published, message, signature string) (string, error) {
	valid := func(public, since, until string) bool {
		key, e := Bytes(public)
		sig, err := Bytes(signature)
		if e != nil || err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, []byte(message), sig) {
			return false
		}
		if since == "" && until == "" {
			return true
		}
		at, e := time.Parse(time.RFC3339Nano, published)
		if e != nil {
			return false
		}
		if since != "" {
			start, e := time.Parse(time.RFC3339Nano, since)
			if e != nil || at.Before(start) {
				return false
			}
		}
		if until != "" {
			end, e := time.Parse(time.RFC3339Nano, until)
			if e != nil || !at.Before(end) {
				return false
			}
		}
		return true
	}
	if valid(identity.PublicKey, identity.KeySince, identity.KeyUntil) {
		return identity.PublicKey, nil
	}
	for _, key := range identity.PreviousKeys {
		if valid(key.PublicKey, key.Since, key.Until) {
			return key.PublicKey, nil
		}
	}
	return "", errors.New("no valid owner signing key at initial anchor publication")
}
func WalletDigest(raw json.RawMessage) (string, error) {
	var w struct {
		Version             int `json:"version"`
		Salt, Nonce, Cipher string
	}
	if json.Unmarshal(raw, &w) != nil || w.Version != 1 {
		return "", errors.New("valid encrypted signing backup required")
	}
	salt, e := Bytes(w.Salt)
	if e != nil || len(salt) != 16 {
		return "", errors.New("invalid backup salt")
	}
	nonce, e := Bytes(w.Nonce)
	if e != nil || len(nonce) != 12 {
		return "", errors.New("invalid backup nonce")
	}
	cipher, e := Bytes(w.Cipher)
	if e != nil || len(cipher) < 32 || len(cipher) > 8192 {
		return "", errors.New("invalid encrypted backup")
	}
	b, _ := json.Marshal([]string{"1", w.Salt, w.Nonce, w.Cipher})
	return Digest(b), nil
}
