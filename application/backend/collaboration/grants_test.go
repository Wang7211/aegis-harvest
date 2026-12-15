package collaboration

import (
	"testing"
	"time"
)

func TestGrantScopeExpiryAndRevokedMembershipProjection(t *testing.T) {
	st := NewState()
	d := &Document{ID: "doc", Owner: "owner", Grants: map[string]bool{"reader": true}}
	st.Shares["verify"] = &Share{User: "reader", DocumentID: d.ID, Status: "approved", Scope: "verify", ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}
	if accessScope(st, d, "reader") != "verify" {
		t.Fatal("verification scope missing")
	}
	if !accessExpiry(st, d, "reader").Before(time.Now()) {
		t.Fatal("verification-only identity received read ticket lifetime")
	}
	expiry := time.Now().Add(30 * time.Second).UTC().Truncate(time.Second)
	st.Shares["read"] = &Share{User: "reader", DocumentID: d.ID, Status: "approved", Scope: "read", ExpiresAt: expiry.Format(time.RFC3339)}
	if accessScope(st, d, "reader") != "read" || !accessExpiry(st, d, "reader").Equal(expiry) {
		t.Fatal("read lifetime not bounded by grant")
	}
	st.Shares["read"].ExpiresAt = time.Now().Add(-time.Second).UTC().Format(time.RFC3339)
	if accessScope(st, d, "reader") != "verify" {
		t.Fatal("expired read scope still allowed decrypt")
	}
	d.Grants["reader"] = false
	if accessScope(st, d, "reader") != "" {
		t.Fatal("revoked projection regained grant")
	}
}
