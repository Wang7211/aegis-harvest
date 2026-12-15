package explorer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func TestMerkleProofBranchesAndTampering(t *testing.T) {
	fields := make([]string, 16)
	for i := range fields {
		fields[i] = "value"
	}
	fields[12] = "BID-1"
	raw, _ := json.Marshal(fields)
	h := sha256.Sum256(append([]byte("leaf:"), raw...))
	leaf := hex.EncodeToString(h[:])
	sibling := strings.Repeat("a", 64)
	for _, left := range []bool{false, true} {
		joined := leaf + sibling
		if left {
			joined = sibling + leaf
		}
		expected := sha256.Sum256([]byte("node:" + joined))
		proof := Verification{Fields: fields, Proof: []Proof{{Hash: sibling, Left: left}}}
		root, e := proofRoot(proof)
		if e != nil || root != hex.EncodeToString(expected[:]) {
			t.Fatal("proof direction mismatch")
		}
		proof.Fields = append([]string{}, fields...)
		proof.Fields[0] = "tampered"
		changed, _ := proofRoot(proof)
		if changed == root {
			t.Fatal("tampering accepted")
		}
	}
	for _, v := range []Verification{{Fields: fields[:15]}, {Fields: fields, Proof: []Proof{{Hash: "bad"}}}, {Fields: fields, Proof: make([]Proof, 17)}} {
		if _, e := proofRoot(v); e == nil {
			t.Fatal("malformed proof accepted")
		}
	}
}
