package mpbft

import (
	"bytes"
	"testing"
)

func TestThresholdBLSRealPairingInterpolationAndTampering(t *testing.T) {
	p, secrets, e := GenerateThreshold([]uint64{1, 2, 3, 4}, 3, "test/channel/epoch-1/group-0")
	if e != nil {
		t.Fatal(e)
	}
	msg := []byte("commit|sequence=7|view=2|digest=1234")
	partials := []PartialSignature{}
	for _, id := range p.Members {
		sig, e := p.Sign(id, secrets[id], msg)
		if e != nil {
			t.Fatal(e)
		}
		if e = p.VerifyPartial(sig, msg); e != nil {
			t.Fatal(e)
		}
		partials = append(partials, sig)
	}
	first, e := p.Combine(partials[:3], msg)
	if e != nil {
		t.Fatal(e)
	}
	second, e := p.Combine(partials[1:], msg)
	if e != nil || !bytes.Equal(first, second) {
		t.Fatal("threshold subsets did not produce the same signature", e)
	}
	if len(first) != 48 {
		t.Fatal("BLS12-381 signature is not compact")
	}
	if p.Verify(first, []byte("other block")) == nil {
		t.Fatal("changed message accepted")
	}
	if _, e = p.Combine(partials[:2], msg); e == nil {
		t.Fatal("below threshold accepted")
	}
	if _, e = p.Combine([]PartialSignature{partials[0], partials[0], partials[1]}, msg); e == nil {
		t.Fatal("duplicate shares accepted")
	}
	bad := append([]byte{}, partials[0].Signature...)
	bad[10] ^= 1
	if p.VerifyPartial(PartialSignature{1, bad}, msg) == nil {
		t.Fatal("bad share accepted")
	}
	other := p
	other.Context = "other/channel/epoch-1"
	if other.Verify(first, msg) == nil {
		t.Fatal("cross-context replay accepted")
	}
	p.Shares[1] = append([]byte{}, p.Shares[2]...)
	if p.Validate() == nil {
		t.Fatal("uncommitted public share substitution accepted")
	}
}
