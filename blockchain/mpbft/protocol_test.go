package mpbft

import (
	"crypto/ed25519"
	"crypto/rand"
	"reflect"
	"slices"
	"testing"
)

func testConfig(n, groups int) Config {
	c := Config{Channel: "test", Epoch: 1, Groups: groups, GroupElectionInterval: 5, PrimaryElectionInterval: 10}
	for i := 1; i <= n; i++ {
		p, _, _ := ed25519.GenerateKey(rand.Reader)
		c.Members = append(c.Members, Member{ID: uint64(i), Organization: "org", PublicKey: p})
	}
	return c
}

func TestCanonicalElectionIntervalsAndRecovery(t *testing.T) {
	c := testConfig(16, 4)
	scores := InitialScores(c)
	a, _ := Elect(c, scores, 10, 0, "checkpoint")
	slices.Reverse(scores)
	b, _ := Elect(c, scores, 10, 0, "checkpoint")
	if !reflect.DeepEqual(a, b) {
		t.Fatal("score iteration order changed the election")
	}
	mid, _ := Elect(c, scores, 15, 0, "checkpoint")
	if mid.Primary != a.Primary {
		t.Fatal("primary rotated before ten rounds")
	}
	seen := map[uint64]bool{}
	for v := uint64(0); v < 16; v++ {
		e, _ := Elect(c, scores, 10, v, "checkpoint")
		seen[e.Primary] = true
	}
	if len(seen) != 16 {
		t.Fatal("emergency election can starve an honest candidate", seen)
	}
}
func TestQuorumHonestIntersection(t *testing.T) {
	for n := 4; n <= 100; n++ {
		f := (n - 1) / 3
		q, e := Quorum(n, f)
		if e != nil || 2*q-n <= f || q > n-f {
			t.Fatalf("unsafe quorum n=%d f=%d q=%d", n, f, q)
		}
	}
	if _, e := Quorum(3, 1); e == nil {
		t.Fatal("unsafe size accepted")
	}
	q, _ := Quorum(5, 1)
	if q != 4 {
		t.Fatal("simple majority accepted for five members")
	}
}
func TestPaperReputationStreakAndNeutralBehavior(t *testing.T) {
	r := Reputation{ID: 1, Score: 100}
	for i := 0; i < 3; i++ {
		r.Apply(Observation{Committed: true, Prepared: true, Transactions: 10})
	}
	if r.Score != 106 {
		t.Fatal(r)
	}
	r.Apply(Observation{})
	if r.Score != 106 || r.Faults != 0 {
		t.Fatal("absence treated as Byzantine behavior")
	}
	r.Apply(Observation{ProvenFault: true})
	r.Apply(Observation{ProvenFault: true})
	if r.Score != 103 || r.Faults != 2 {
		t.Fatal(r)
	}
}
func TestElectionAgreementAndBalancedGrouping(t *testing.T) {
	c := testConfig(16, 4)
	scores := InitialScores(c)
	a, e := Elect(c, scores, 10, 0, "checkpoint")
	if e != nil {
		t.Fatal(e)
	}
	b, _ := Elect(c, scores, 10, 0, "checkpoint")
	if !reflect.DeepEqual(a, b) {
		t.Fatal("election diverged")
	}
	seen := map[uint64]bool{}
	for i, g := range a.Groups {
		if len(g) != 4 {
			t.Fatal("unbalanced groups")
		}
		leaderFound := false
		for _, id := range g {
			if seen[id] {
				t.Fatal("duplicate grouping")
			}
			seen[id] = true
			leaderFound = leaderFound || a.Leaders[i] == id
		}
		if !leaderFound {
			t.Fatal("leader outside group")
		}
	}
	found := false
	for _, id := range a.Leaders {
		found = found || id == a.Primary
	}
	if !found {
		t.Fatal("primary outside leaders")
	}
	scores[0].Score = 1000
	changed, _ := Elect(c, scores, 10, 0, "checkpoint")
	if changed.Seed == a.Seed {
		t.Fatal("snapshot not bound to election")
	}
}
func TestWeightedElectionDistributionAndZeroFallback(t *testing.T) {
	ids := []uint64{1, 2}
	scores := map[uint64]Reputation{1: {ID: 1, Score: 100}, 2: {ID: 2, Score: 900}}
	r := &randomStream{seed: []byte("fixed-test")}
	counts := map[uint64]int{}
	for i := 0; i < 10000; i++ {
		counts[choose(ids, scores, r)]++
	}
	if counts[2] < 8600 || counts[2] > 9400 {
		t.Fatal(counts)
	}
	scores[1] = Reputation{}
	scores[2] = Reputation{}
	for i := 0; i < 100; i++ {
		v := choose(ids, scores, r)
		if v != 1 && v != 2 {
			t.Fatal("invalid fallback")
		}
	}
}
