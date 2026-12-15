package mpbft

import "testing"

func TestEquivocationCollectedAndPenaltyCannotBeReversed(t *testing.T) {
	net := makeNetwork(t, 4, 1)
	first, err := NewVote(net.c, 4, 0, 0, Prepare, Digest([]byte("first")), net.keys[4])
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewVote(net.c, 4, 0, 0, Prepare, Digest([]byte("second")), net.keys[4])
	if err != nil {
		t.Fatal(err)
	}
	net.push(net.nodes[1].onVoteForTest(first))
	net.push(net.nodes[1].onVoteForTest(second))
	if len(net.nodes[1].Snapshot().Evidence) != 1 {
		t.Fatal("authenticated conflicting votes were not recorded")
	}
	a := Equivocation{First: first, Second: second}
	b := Equivocation{First: second, Second: first}
	if evidenceID(a) != evidenceID(b) {
		t.Fatal("reversed evidence creates a second penalty")
	}
	// Duplicated malicious messages cannot crowd all other evidence out.
	for i := 0; i < 100; i++ {
		net.push(net.nodes[1].onVoteForTest(second))
	}
	if len(net.nodes[1].Snapshot().Evidence) != 1 {
		t.Fatal("repeated proof filled evidence queue")
	}
}
func (n *Node) onVoteForTest(v Vote) ([]Outbound, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.actions(n.onVote(v))
}
