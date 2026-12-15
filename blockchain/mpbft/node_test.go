package mpbft

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

type memoryJournal struct {
	data []byte
	fail bool
}

func (j *memoryJournal) Load() ([]byte, error) { return append([]byte{}, j.data...), nil }
func (j *memoryJournal) Save(b []byte) error {
	if j.fail {
		return errors.New("injected durable write failure")
	}
	j.data = append([]byte{}, b...)
	return nil
}

type delivery struct {
	to uint64
	m  Message
}
type network struct {
	t         *testing.T
	c         Config
	nodes     map[uint64]*Node
	keys      map[uint64]ed25519.PrivateKey
	journals  map[uint64]*memoryJournal
	queue     []delivery
	offline   map[uint64]bool
	filter    func(Message) bool
	delivered int
}

func makeNetwork(t *testing.T, n, groups int) *network {
	t.Helper()
	c, keys := keyedConfig(n, groups)
	net := &network{t: t, c: c, keys: keys, nodes: map[uint64]*Node{}, journals: map[uint64]*memoryJournal{}, offline: map[uint64]bool{}}
	for _, m := range c.Members {
		j := &memoryJournal{}
		node, e := NewNode(NodeOptions{Config: c, ID: m.ID, PrivateKey: keys[m.ID], Journal: j, Sequence: 0, PreviousDigest: "genesis"})
		if e != nil {
			t.Fatal(e)
		}
		net.nodes[m.ID] = node
		net.journals[m.ID] = j
	}
	return net
}
func (n *network) push(out []Outbound, err error) {
	n.t.Helper()
	if err != nil {
		n.t.Fatal(err)
	}
	for _, o := range out {
		for _, id := range o.To {
			raw, _ := json.Marshal(o.Message)
			var copy Message
			json.Unmarshal(raw, &copy)
			n.queue = append(n.queue, delivery{id, copy})
		}
	}
}
func (n *network) drain() {
	n.t.Helper()
	budget := 100000
	for len(n.queue) > 0 && budget > 0 {
		budget--
		d := n.queue[0]
		n.queue = n.queue[1:]
		if n.offline[d.to] || n.offline[d.m.Sender] || (n.filter != nil && !n.filter(d.m)) {
			continue
		}
		n.delivered++
		out, e := n.nodes[d.to].Step(d.m)
		if e != nil {
			n.t.Fatalf("node %d handling %s from %d: %v", d.to, d.m.Kind, d.m.Sender, e)
		}
		n.push(out, nil)
	}
	if budget == 0 {
		n.t.Fatal("consensus emitted unbounded messages")
	}
}
func (n *network) submit(data string) {
	n.t.Helper()
	var first *Node
	for _, node := range n.nodes {
		first = node
		break
	}
	s := first.Snapshot()
	e, _ := Elect(n.c, s.EpochScores, s.Sequence, s.View, s.Checkpoint)
	value, err := n.nodes[e.Primary].BuildValue([]byte(data), nil)
	if err != nil {
		n.t.Fatal(err)
	}
	out, err := n.nodes[e.Primary].Propose(value)
	n.push(out, err)
	n.drain()
}
func (n *network) agreed() string {
	n.t.Helper()
	digest := ""
	for id, node := range n.nodes {
		if n.offline[id] {
			continue
		}
		d := node.PendingDecision()
		if d == nil {
			n.t.Fatalf("node %d has no decision (view=%d)", id, node.Snapshot().View)
		}
		if digest != "" && digest != Digest(d.Value) {
			n.t.Fatal("conflicting decisions")
		}
		digest = Digest(d.Value)
		if err := VerifyCertificate(n.c, d.Certificate); err != nil {
			n.t.Fatal(err)
		}
	}
	return digest
}
func TestGroupedConsensusAndPersistentMultiRoundState(t *testing.T) {
	n := makeNetwork(t, 16, 4)
	for round := 0; round < 12; round++ {
		n.submit(fmt.Sprintf("business-block-%d", round))
		n.agreed()
		for _, node := range n.nodes {
			if e := node.Advance(); e != nil {
				t.Fatal(e)
			}
		}
		var score string
		for _, node := range n.nodes {
			raw, _ := json.Marshal(node.Snapshot().Scores)
			if score != "" && score != string(raw) {
				t.Fatal("different certificate subsets caused reputation divergence")
			}
			score = string(raw)
		}
	}
	if n.delivered < 100 {
		t.Fatal("grouped consensus did not run a real message flow")
	}
}
func TestGlobalRecoveryWithFiveFailuresConcentratedAcrossGroups(t *testing.T) {
	n := makeNetwork(t, 16, 4)
	e, _ := Elect(n.c, InitialScores(n.c), 0, 0, "genesis")
	isolated := 0
	if e.Leaders[isolated] == e.Primary {
		isolated = 1
	}
	for i, g := range e.Groups {
		want := 1
		if i == isolated {
			n.offline[e.Leaders[i]] = true
			want = 1
		}
		for _, id := range g {
			if id == e.Leaders[i] || id == e.Primary {
				continue
			}
			n.offline[id] = true
			want--
			if want == 0 {
				break
			}
		}
		if want != 0 {
			t.Fatal("failed to construct fault distribution")
		}
	}
	n.submit("recovery-required")
	for _, node := range n.nodes {
		if node.PendingDecision() != nil {
			t.Fatal("group majorities bypassed the global threshold")
		}
	}
	for phase := 0; phase < 3; phase++ {
		for id, node := range n.nodes {
			if !n.offline[id] {
				out, err := node.Recover()
				n.push(out, err)
			}
		}
		n.drain()
	}
	n.agreed()
}

func TestConsensusWithRealGlobalAndGroupThresholdSignatures(t *testing.T) {
	n := makeNetwork(t, 4, 1)
	c := n.c
	c.Partitions = [][]uint64{{1, 2, 3, 4}}
	global, globalShares, err := GenerateThreshold([]uint64{1, 2, 3, 4}, 3, "test/global/epoch-1")
	if err != nil {
		t.Fatal(err)
	}
	group, groupShares, err := GenerateThreshold([]uint64{1, 2, 3, 4}, 3, "test/group-0/epoch-1")
	if err != nil {
		t.Fatal(err)
	}
	c.GlobalThreshold = &global
	c.GroupThresholds = []ThresholdPublic{group}
	n.c = c
	for _, m := range c.Members {
		j := &memoryJournal{}
		node, err := NewNode(NodeOptions{Config: c, ID: m.ID, PrivateKey: n.keys[m.ID], GlobalSecret: globalShares[m.ID], GroupSecret: groupShares[m.ID], Journal: j, Sequence: 0, PreviousDigest: "genesis"})
		if err != nil {
			t.Fatal(err)
		}
		n.nodes[m.ID] = node
		n.journals[m.ID] = j
	}
	n.submit("threshold-backed-Fabric-proposal")
	n.agreed()
	for _, node := range n.nodes {
		decision := node.PendingDecision()
		if len(decision.Certificate.Aggregate) != 48 {
			t.Fatal("missing cryptographic threshold certificate")
		}
	}
}
func TestViewChangePreservesHighestPreparedValue(t *testing.T) {
	n := makeNetwork(t, 4, 1)
	n.filter = func(m Message) bool {
		return !(m.Kind == "vote" && m.Vote != nil && m.Vote.Phase == Commit) && !(m.Kind == "bundle" && m.Bundle != nil && m.Bundle.Votes[0].Phase == Commit) && m.Kind != "decide"
	}
	n.submit("locked-business-block")
	var digest string
	for _, node := range n.nodes {
		s := node.Snapshot()
		if s.Prepared == nil {
			t.Fatal("missing prepared certificate")
		}
		digest = s.Prepared.Digest
		if node.PendingDecision() != nil {
			t.Fatal("commit filter failed")
		}
	}
	n.filter = nil
	for _, node := range n.nodes {
		out, err := node.ChangeView()
		n.push(out, err)
	}
	n.drain()
	if n.agreed() != digest {
		t.Fatal("view change replaced a prepared value")
	}
}
func TestRestartCannotEquivocateAndJournalFailureStopsVoting(t *testing.T) {
	n := makeNetwork(t, 4, 1)
	e, _ := Elect(n.c, InitialScores(n.c), 0, 0, "genesis")
	primary := n.nodes[e.Primary]
	a, _ := primary.BuildValue([]byte("a"), nil)
	out, err := primary.Propose(a)
	if err != nil || len(out) == 0 {
		t.Fatal(err)
	}
	restarted, err := NewNode(NodeOptions{Config: n.c, ID: e.Primary, PrivateKey: n.keys[e.Primary], Journal: n.journals[e.Primary], Sequence: 0, PreviousDigest: "genesis"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := restarted.BuildValue([]byte("b"), nil)
	if out, err = restarted.Propose(b); err == nil || len(out) != 0 {
		t.Fatal("primary signed conflicting proposals after restart")
	}
	journal := &memoryJournal{}
	node, err := NewNode(NodeOptions{Config: n.c, ID: e.Primary, PrivateKey: n.keys[e.Primary], Journal: journal, Sequence: 0, PreviousDigest: "genesis"})
	if err != nil {
		t.Fatal(err)
	}
	journal.fail = true
	if out, err = node.Propose(a); err == nil || len(out) != 0 {
		t.Fatal("proposal escaped before durable promise")
	}
	if out, err = node.Recover(); err == nil || len(out) != 0 {
		t.Fatal("node continued after journal failure")
	}
}
func TestUnauthenticatedPacketsAndMinorityCannotCommit(t *testing.T) {
	n := makeNetwork(t, 4, 1)
	node := n.nodes[1]
	m := Message{Kind: "decide", ConfigHash: n.c.Hash(), Sender: 2}
	if _, err := node.Step(m); err == nil {
		t.Fatal("forged message accepted")
	}
	for _, id := range []uint64{2, 3, 4} {
		n.offline[id] = true
	}
	value, _ := node.BuildValue([]byte("minority"), nil)
	// An authenticated minority must not create a certificate, regardless of who
	// happens to be elected primary in this deterministic snapshot.
	for _, member := range n.c.Members {
		v, _ := NewVote(n.c, member.ID, 0, 0, Commit, Digest(value), n.keys[member.ID])
		if member.ID == 1 {
			if _, err := NewCertificate(n.c, []Vote{v}); err == nil {
				t.Fatal("minority certificate accepted")
			}
		}
	}
}
