package mpbft

import "testing"

func TestRecoveryWithTwoUnavailableGroupLeaders(t *testing.T) {
	net := makeNetwork(t, 16, 4)
	state := net.nodes[1].Snapshot()
	e, err := Elect(net.c, state.EpochScores, state.Sequence, state.View, state.Checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range e.Leaders {
		if id != e.Primary && len(net.offline) < 2 {
			net.offline[id] = true
		}
	}
	for _, m := range net.c.Members {
		if m.ID != e.Primary && len(net.offline) < 5 {
			net.offline[m.ID] = true
		}
	}
	net.submit("two group leaders offline")
	for wave := 0; wave < 5; wave++ {
		for id, node := range net.nodes {
			if !net.offline[id] {
				net.push(node.Recover())
			}
		}
		net.drain()
	}
	for id, node := range net.nodes {
		if !net.offline[id] && node.PendingDecision() == nil {
			t.Fatalf("honest node %d failed to recover with %d unavailable nodes", id, len(net.offline))
		}
	}
}
