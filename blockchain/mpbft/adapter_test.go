package mpbft

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"fmt"
	"testing"
)

func TestFabricCommitBindingAndCertifiedRecovery(t *testing.T) {
	net := makeNetwork(t, 4, 1)
	sign := func(id uint64, value []byte) []byte { return []byte(fmt.Sprintf("fabric/%d/%s", id, Digest(value))) }
	verify := func(v Vote, value []byte) error {
		if !bytes.Equal(v.FabricSignature, sign(v.Sender, value)) {
			return errors.New("invalid Fabric identity signature")
		}
		return nil
	}
	for id, node := range net.nodes {
		id := id
		node.options.FabricSign = func(_ uint64, value []byte) ([]byte, error) { return sign(id, value), nil }
		node.options.VerifyFabric = verify
	}
	net.submit("a Fabric block payload")
	decision := net.nodes[1].PendingDecision()
	if decision == nil {
		t.Fatal("no decision")
	}
	recovered, err := NewNode(NodeOptions{Config: net.c, ID: 1, PrivateKey: net.keys[1], Journal: &memoryJournal{}, Sequence: 0, PreviousDigest: "genesis", VerifyFabric: verify})
	if err != nil {
		t.Fatal(err)
	}
	if err = recovered.InstallDecision(*decision); err != nil {
		t.Fatal(err)
	}
	if err = recovered.Advance(); err != nil {
		t.Fatal(err)
	}
	if recovered.Snapshot().Sequence != 1 {
		t.Fatal("certified recovery did not advance")
	}
	bad := *decision
	bad.Certificate = decision.Certificate
	bad.Certificate.Votes = append([]Vote{}, decision.Certificate.Votes...)
	v := bad.Certificate.Votes[0]
	v.FabricSignature = []byte("forged")
	v.Signature = ed25519.Sign(net.keys[v.Sender], v.signingBytes())
	bad.Certificate.Votes[0] = v
	// The consensus identity signature remains valid. The Fabric binding must
	// still reject this certificate before it reaches a peer block policy.
	other, err := NewNode(NodeOptions{Config: net.c, ID: 2, PrivateKey: net.keys[2], Journal: &memoryJournal{}, Sequence: 0, PreviousDigest: "genesis", VerifyFabric: verify})
	if err != nil {
		t.Fatal(err)
	}
	if err = other.InstallDecision(bad); err == nil {
		t.Fatal("accepted a QC with a forged Fabric signature")
	}
	if other.PendingDecision() != nil {
		t.Fatal("invalid QC changed durable decision")
	}
}

func TestTransactionDimensionUsesCertifiedOpportunities(t *testing.T) {
	r := Reputation{ID: 1, Score: 100}
	r.Apply(Observation{Committed: true, Transactions: 8, Opportunities: 10})
	if r.Dimensions().Transactions != 80 {
		t.Fatal(r.Dimensions())
	}
	r.Apply(Observation{Prepared: true, Opportunities: 10})
	if r.Dimensions().Transactions != 40 || r.Dimensions().History != 50 || r.Dimensions().Participation != 100 {
		t.Fatal(r.Dimensions())
	}
}
