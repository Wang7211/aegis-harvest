package secure

import (
	"bytes"
	"testing"
)

func TestMultiAuthorityBlindRevocation(t *testing.T) {
	a, _ := NewSecret()
	b, _ := NewSecret()
	next, _ := NewSecret()
	pa, _ := PublicKey("enterprise:A:v1", a)
	pb, _ := PublicKey("scope:R:v1", b)
	v, e := Encrypt([]byte("private inspection report"), []byte("object-1"), "enterprise:A:v1 AND scope:R:v1", []Public{pa, pb})
	if e != nil {
		t.Fatal(e)
	}
	ka, _ := Issue("alice", "enterprise:A:v1", a)
	kb, _ := Issue("alice", "scope:R:v1", b)
	other, _ := Issue("bob", "scope:R:v1", b)
	p, e := Decrypt(v, []byte("object-1"), []Key{ka, kb})
	if e != nil || !bytes.Equal(p, []byte("private inspection report")) {
		t.Fatal(e)
	}
	if _, e = Decrypt(v, []byte("object-1"), []Key{ka}); e == nil {
		t.Fatal("single authority bypass")
	}
	if _, e = Decrypt(v, []byte("object-1"), []Key{ka, other}); e == nil {
		t.Fatal("mixed GIDs accepted")
	}
	forged := other
	forged.GID = ka.GID
	if _, e = Decrypt(v, []byte("object-1"), []Key{ka, forged}); e == nil {
		t.Fatal("forged GID label bypassed algebraic binding")
	}
	tampered := v
	buf, _ := Bytes(v.Cipher)
	buf[0] ^= 1
	tampered.Cipher = B64(buf)
	if _, e = Decrypt(tampered, []byte("object-1"), []Key{ka, kb}); e == nil {
		t.Fatal("corrupted GCM ciphertext accepted")
	}
	if _, e = Decrypt(v, []byte("different object"), []Key{ka, kb}); e == nil {
		t.Fatal("AAD mismatch accepted")
	}
	token, e := MakeUpdate("scope:R:v1", "scope:R:v2", b, next, v.Header.Components["scope:R:v1"])
	if e != nil {
		t.Fatal(e)
	}
	old := v
	v.Header, e = UpdateHeader(v.Header, token)
	if e != nil {
		t.Fatal(e)
	}
	if v.Cipher != old.Cipher || v.Nonce != old.Nonce {
		t.Fatal("data changed")
	}
	if _, e = Decrypt(v, []byte("object-1"), []Key{ka, kb}); e == nil {
		t.Fatal("old fragment accepted")
	}
	renamed := kb
	renamed.Attribute = "scope:R:v2"
	if _, e = Decrypt(v, []byte("object-1"), []Key{ka, renamed}); e == nil {
		t.Fatal("old key with forged version label accepted")
	}
	newKey, _ := Issue("alice", "scope:R:v2", next)
	if _, e = Decrypt(v, []byte("object-1"), []Key{ka, newKey}); e != nil {
		t.Fatal(e)
	}
	// Revocation cannot recall a previously obtained capsule and its keys.
	if _, e = Decrypt(old, []byte("object-1"), []Key{ka, kb}); e != nil {
		t.Fatal("historical object unexpectedly lost")
	}
	another, _ := Encrypt([]byte("other report"), []byte("object-2"), "enterprise:A:v1 AND scope:R:v1", []Public{pa, pb})
	if _, e = UpdateHeader(another.Header, token); e == nil {
		t.Fatal("cross-object token accepted")
	}
}
