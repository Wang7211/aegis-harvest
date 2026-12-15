package secure

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
)

func TestSigningEpochCutoff(t *testing.T) {
	old, priv, _ := ed25519.GenerateKey(rand.Reader)
	next, _, _ := ed25519.GenerateKey(rand.Reader)
	sig := B64(ed25519.Sign(priv, []byte("document")))
	identity := SigningIdentity{PublicKey: B64(next), KeySince: "2026-12-01T01:00:00Z", PreviousKeys: []SigningKey{{PublicKey: B64(old), Until: "2026-12-01T00:59:00Z"}}}
	if _, e := SigningKeyAt(identity, "2026-12-01T00:58:00.999Z", "document", sig); e != nil {
		t.Fatal(e)
	}
	for _, at := range []string{"2026-12-01T00:59:00Z", "2026-12-01T01:01:00Z", "invalid"} {
		if _, e := SigningKeyAt(identity, at, "document", sig); e == nil {
			t.Fatalf("accepted retired signing key at %s", at)
		}
	}
}
