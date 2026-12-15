package mpbft

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
)

const MaxValueBytes = 4 << 20

var ErrFutureSequence = errors.New("future sequence requires state transfer")

type Value struct {
	Data                 []byte         `json:"data"`
	Previous             *Certificate   `json:"previous,omitempty"`
	PreviousPrepare      *Certificate   `json:"previousPrepare,omitempty"`
	PreviousTransactions uint64         `json:"previousTransactions,omitempty"`
	Faults               []Equivocation `json:"faults,omitempty"`
}

// One offense per signer/sequence/view/phase; reversing the two signed votes
// must not multiply the penalty for the same equivocation.
func evidenceID(p Equivocation) string {
	v := p.First
	return fmt.Sprintf("%s/%d/%d/%s/%d", v.ConfigHash, v.Sequence, v.View, v.Phase, v.Sender)
}

type ViewChangeRecord struct {
	ConfigHash    string       `json:"configHash"`
	Sequence      uint64       `json:"sequence"`
	View          uint64       `json:"view"`
	Sender        uint64       `json:"sender"`
	Prepared      *Certificate `json:"prepared,omitempty"`
	PreparedValue []byte       `json:"preparedValue,omitempty"`
	Signature     []byte       `json:"signature"`
}

func (v ViewChangeRecord) bytes() []byte {
	v.Signature = nil
	b, _ := json.Marshal(v)
	return append([]byte("MPPBFT/VIEWCHANGE/v1\x00"), b...)
}

type Message struct {
	Kind        string             `json:"kind"`
	ConfigHash  string             `json:"configHash"`
	Sequence    uint64             `json:"sequence"`
	View        uint64             `json:"view"`
	Sender      uint64             `json:"sender"`
	Digest      string             `json:"digest,omitempty"`
	Value       []byte             `json:"value,omitempty"`
	Vote        *Vote              `json:"vote,omitempty"`
	Bundle      *GroupBundle       `json:"bundle,omitempty"`
	Certificate *Certificate       `json:"certificate,omitempty"`
	Proposal    *Message           `json:"proposal,omitempty"`
	ViewChange  *ViewChangeRecord  `json:"viewChange,omitempty"`
	NewView     []ViewChangeRecord `json:"newView,omitempty"`
	Signature   []byte             `json:"signature"`
}

func (m Message) bytes() []byte {
	m.Signature = nil
	b, _ := json.Marshal(m)
	return append([]byte("MPPBFT/MESSAGE/v1\x00"), b...)
}

type Outbound struct {
	To      []uint64
	Message Message
}
type Decision struct {
	Sequence    uint64      `json:"sequence"`
	Value       []byte      `json:"value"`
	Certificate Certificate `json:"certificate"`
}
type State struct {
	ConfigHash           string                      `json:"configHash"`
	ID                   uint64                      `json:"id"`
	Sequence             uint64                      `json:"sequence"`
	View                 uint64                      `json:"view"`
	PreviousDigest       string                      `json:"previousDigest"`
	LastCommit           *Certificate                `json:"lastCommit,omitempty"`
	LastPrepare          *Certificate                `json:"lastPrepare,omitempty"`
	LastTransactionCount uint64                      `json:"lastTransactionCount"`
	Scores               []Reputation                `json:"scores"`
	EpochScores          []Reputation                `json:"epochScores"`
	Checkpoint           string                      `json:"checkpoint"`
	Value                []byte                      `json:"value,omitempty"`
	Prepared             *Certificate                `json:"prepared,omitempty"`
	PreparedValue        []byte                      `json:"preparedValue,omitempty"`
	PreparePromises      map[uint64]Vote             `json:"preparePromises"`
	CommitPromises       map[uint64]Vote             `json:"commitPromises"`
	Changes              map[uint64]ViewChangeRecord `json:"changes"`
	ProposalPromises     map[uint64]Message          `json:"proposalPromises"`
	Punished             map[string]bool             `json:"punished"`
	Evidence             []Equivocation              `json:"evidence,omitempty"`
	Decision             *Decision                   `json:"decision,omitempty"`
}
type NodeOptions struct {
	Config         Config
	ID             uint64
	PrivateKey     ed25519.PrivateKey
	GlobalSecret   []byte
	GroupSecret    []byte
	Journal        Journal
	Sequence       uint64
	PreviousDigest string
	ValidateData   func(uint64, []byte) error
	FabricSign     func(uint64, []byte) ([]byte, error)
	// VerifyFabric binds a commit voter's Fabric identity to the exact value.
	// Native adapters must supply this when FabricSign is enabled.
	VerifyFabric      func(Vote, []byte) error
	CountTransactions func([]byte) uint64
}

// Node serializes its public methods. Network I/O is performed by the adapter
// after the returned actions have been durably recorded, never under this lock.
type Node struct {
	mu            sync.Mutex
	options       NodeOptions
	state         State
	prepares      map[uint64]map[string]map[uint64]Vote
	commits       map[uint64]map[string]map[uint64]Vote
	changes       map[uint64]map[uint64]ViewChangeRecord
	echoes        map[uint64]map[string]map[uint64]bool
	proposals     map[uint64]Message
	emitted       map[string]bool
	out           []Outbound
	failed        error
	verifiedCerts map[string]bool
}

func NewNode(o NodeOptions) (*Node, error) {
	if err := o.Config.Validate(); err != nil {
		return nil, err
	}
	m, ok := o.Config.Member(o.ID)
	if !ok || len(o.PrivateKey) != ed25519.PrivateKeySize || !ed25519.PublicKey(m.PublicKey).Equal(o.PrivateKey.Public()) || o.Journal == nil {
		return nil, errors.New("invalid node identity/journal")
	}
	if o.Config.GlobalThreshold != nil {
		if err := o.Config.ValidateCrypto(); err != nil {
			return nil, err
		}
	}
	n := &Node{options: o, state: State{ConfigHash: o.Config.Hash(), ID: o.ID, Sequence: o.Sequence, PreviousDigest: o.PreviousDigest, Scores: InitialScores(o.Config), EpochScores: InitialScores(o.Config), Checkpoint: o.PreviousDigest, PreparePromises: map[uint64]Vote{}, CommitPromises: map[uint64]Vote{}, Changes: map[uint64]ViewChangeRecord{}, Punished: map[string]bool{}}, prepares: map[uint64]map[string]map[uint64]Vote{}, commits: map[uint64]map[string]map[uint64]Vote{}, changes: map[uint64]map[uint64]ViewChangeRecord{}, echoes: map[uint64]map[string]map[uint64]bool{}, proposals: map[uint64]Message{}, emitted: map[string]bool{}}
	raw, err := o.Journal.Load()
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &n.state); err != nil {
			return nil, err
		}
		if n.state.ConfigHash != o.Config.Hash() || n.state.ID != o.ID || n.state.Sequence != o.Sequence {
			return nil, errors.New("journal/ledger/configuration mismatch; explicit recovery required")
		}
	}
	if err = n.persist(); err != nil {
		return nil, err
	}
	return n, nil
}
func (n *Node) persist() error {
	if n.failed != nil {
		return n.failed
	}
	raw, e := json.Marshal(n.state)
	if e == nil {
		e = n.options.Journal.Save(raw)
	}
	if e != nil {
		n.failed = e
	}
	return e
}
func (n *Node) election(view uint64) (Election, error) {
	return Elect(n.options.Config, n.state.EpochScores, n.state.Sequence, view, n.state.Checkpoint)
}
func (n *Node) memberIDs() []uint64 {
	out := []uint64{}
	for _, m := range n.options.Config.Members {
		out = append(out, m.ID)
	}
	return out
}
func groupOf(e Election, id uint64) int {
	for i, g := range e.Groups {
		for _, v := range g {
			if v == id {
				return i
			}
		}
	}
	return -1
}
func (n *Node) emit(kind string, to []uint64, m Message) {
	m.Kind = kind
	m.ConfigHash = n.state.ConfigHash
	m.Sequence = n.state.Sequence
	m.View = n.state.View
	m.Sender = n.options.ID
	m.Signature = ed25519.Sign(n.options.PrivateKey, m.bytes())
	n.out = append(n.out, Outbound{append([]uint64{}, to...), m})
}
func (n *Node) actions(err error) ([]Outbound, error) {
	if err != nil || n.failed != nil {
		n.out = nil
		if n.failed != nil {
			return nil, n.failed
		}
		return nil, err
	}
	out := n.out
	n.out = nil
	return out, nil
}
func (n *Node) verifyMessage(m Message) error {
	member, ok := n.options.Config.Member(m.Sender)
	if !ok || m.ConfigHash != n.state.ConfigHash || !ed25519.Verify(member.PublicKey, m.bytes(), m.Signature) {
		return errors.New("message authentication failed")
	}
	return nil
}

func (n *Node) verifyCertificate(c Certificate) error {
	raw, _ := json.Marshal(c)
	key := Digest(raw)
	if n.verifiedCerts[key] {
		return nil
	}
	if err := VerifyCertificate(n.options.Config, c); err != nil {
		return err
	}
	if n.verifiedCerts == nil {
		n.verifiedCerts = map[string]bool{}
	}
	if len(n.verifiedCerts) < 128 {
		n.verifiedCerts[key] = true
	}
	return nil
}
func (n *Node) validateValue(raw []byte) error {
	if len(raw) == 0 || len(raw) > MaxValueBytes {
		return errors.New("proposal size limit")
	}
	var v Value
	if e := json.Unmarshal(raw, &v); e != nil {
		return e
	}
	if len(v.Data) == 0 || len(v.Faults) > 64 {
		return errors.New("invalid proposal data/evidence")
	}
	if n.state.Sequence > n.options.Config.FirstSequence {
		if v.Previous == nil || v.Previous.Sequence+1 != n.state.Sequence || v.Previous.Digest != n.state.PreviousDigest || v.Previous.Phase != Commit {
			return errors.New("previous commit proof mismatch")
		}
		if e := n.verifyCertificate(*v.Previous); e != nil {
			return e
		}
		if v.PreviousTransactions != n.state.LastTransactionCount {
			return errors.New("previous transaction count mismatch")
		}
		if v.PreviousPrepare != nil {
			p := v.PreviousPrepare
			if p.Phase != Prepare || p.Sequence != v.Previous.Sequence || p.Digest != v.Previous.Digest || p.View > v.Previous.View {
				return errors.New("previous prepare proof mismatch")
			}
			if err := n.verifyCertificate(*p); err != nil {
				return err
			}
		}
	} else if v.Previous != nil {
		return errors.New("unexpected initial previous certificate")
	} else if v.PreviousPrepare != nil || v.PreviousTransactions != 0 {
		return errors.New("unexpected initial observations")
	}
	for _, evidence := range v.Faults {
		if evidence.First.Sequence >= n.state.Sequence {
			return errors.New("uncommitted fault evidence")
		}
		if e := evidence.Verify(n.options.Config); e != nil {
			return e
		}
	}
	if n.options.ValidateData != nil {
		return n.options.ValidateData(n.state.Sequence, v.Data)
	}
	return nil
}
func (n *Node) BuildValue(data []byte, faults []Equivocation) ([]byte, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, p := range n.state.Evidence {
		if p.First.Sequence < n.state.Sequence && !n.state.Punished[evidenceID(p)] && len(faults) < 64 {
			faults = append(faults, p)
		}
	}
	return json.Marshal(Value{Data: data, Previous: n.state.LastCommit, PreviousPrepare: n.state.LastPrepare, PreviousTransactions: n.state.LastTransactionCount, Faults: faults})
}
func (n *Node) Propose(value []byte) ([]Outbound, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.out = nil
	proof := []ViewChangeRecord{}
	for _, v := range n.changes[n.state.View] {
		proof = append(proof, v)
	}
	sort.Slice(proof, func(i, j int) bool { return proof[i].Sender < proof[j].Sender })
	var highest *ViewChangeRecord
	for i := range proof {
		if proof[i].Prepared != nil && (highest == nil || proof[i].Prepared.View > highest.Prepared.View) {
			highest = &proof[i]
		}
	}
	if highest != nil {
		value = highest.PreparedValue
	}
	return n.actions(n.propose(value, proof))
}
func (n *Node) propose(value []byte, proof []ViewChangeRecord) error {
	election, e := n.election(n.state.View)
	if e != nil {
		return e
	}
	if election.Primary != n.options.ID {
		return errors.New("not the elected primary")
	}
	if n.state.Decision != nil {
		return errors.New("decision awaits ledger commit")
	}
	if e = n.validateValue(value); e != nil {
		return e
	}
	if n.state.View > 0 {
		if e = n.validateNewView(n.state.View, proof, value); e != nil {
			return e
		}
	}
	if old, ok := n.state.ProposalPromises[n.state.View]; ok {
		if old.Digest != Digest(value) {
			return errors.New("refusing conflicting primary proposal")
		}
		n.out = append(n.out, Outbound{election.Leaders, old})
		return nil
	}
	n.emit("g_preprepare", election.Leaders, Message{Digest: Digest(value), Value: value, NewView: proof})
	if n.state.ProposalPromises == nil {
		n.state.ProposalPromises = map[uint64]Message{}
	}
	p := n.out[len(n.out)-1].Message
	n.state.ProposalPromises[n.state.View] = p
	n.proposals[n.state.View] = p
	n.state.Value = append([]byte{}, value...)
	return n.persist()
}
func (n *Node) Step(m Message) ([]Outbound, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.out = nil
	if n.failed != nil {
		return nil, n.failed
	}
	if e := n.verifyMessage(m); e != nil {
		return nil, e
	}
	if m.Sequence > n.state.Sequence {
		return nil, ErrFutureSequence
	}
	if m.Sequence < n.state.Sequence {
		return nil, nil
	}
	if m.View > n.state.View+128 {
		return nil, errors.New("view exceeds recovery window")
	}
	if n.state.Decision != nil {
		return nil, nil
	}
	var err error
	switch m.Kind {
	case "recover_proposal":
		if m.Proposal == nil || m.Proposal.Sequence != m.Sequence || m.Proposal.View != m.View {
			err = errors.New("recovery proposal does not match round")
			break
		}
		if err = n.verifyMessage(*m.Proposal); err != nil {
			break
		}
		if err = n.onProposal(*m.Proposal); err != nil {
			break
		}
		// Recovery bypasses stalled group relays, including at an honest group
		// leader. Final preparation/commitment still requires the global quorum.
		err = n.acceptProposal(*m.Proposal)
	case "g_preprepare", "new_view":
		err = n.onProposal(m)
	case "g_prepare":
		err = n.onEcho(m)
	case "preprepare":
		if m.Proposal == nil {
			err = errors.New("missing primary proof")
			break
		}
		if err = n.verifyMessage(*m.Proposal); err != nil {
			break
		}
		e, _ := n.election(m.View)
		g := groupOf(e, n.options.ID)
		if g < 0 || e.Leaders[g] != m.Sender {
			err = errors.New("wrong group relay")
			break
		}
		err = n.acceptProposal(*m.Proposal)
	case "vote":
		if m.Vote == nil {
			err = errors.New("missing vote")
		} else {
			err = n.onVote(*m.Vote)
		}
	case "bundle":
		if m.View != n.state.View {
			break
		}
		if m.Bundle == nil {
			err = errors.New("missing group certificate")
			break
		}
		e, _ := n.election(m.View)
		if err = VerifyGroupBundle(n.options.Config, e, *m.Bundle, true); err != nil {
			break
		}
		for _, v := range m.Bundle.Votes {
			if err = n.onVote(v); err != nil {
				break
			}
		}
	case "prepared":
		if m.Certificate == nil {
			err = errors.New("missing prepare certificate")
		} else {
			err = n.onPrepared(*m.Certificate, m.Value)
		}
	case "decide":
		if m.Certificate == nil {
			err = errors.New("missing commit certificate")
		} else {
			err = n.onDecision(*m.Certificate, m.Value)
		}
	case "view_change":
		if m.ViewChange == nil {
			err = errors.New("missing view change")
		} else {
			err = n.onViewChange(*m.ViewChange)
		}
	default:
		err = errors.New("unknown consensus message")
	}
	return n.actions(err)
}
func (n *Node) onProposal(m Message) error {
	if m.Kind != "g_preprepare" && m.Kind != "new_view" {
		return errors.New("not a primary proposal")
	}
	if m.View < n.state.View {
		return nil
	}
	e, err := n.election(m.View)
	if err != nil {
		return err
	}
	if e.Primary != m.Sender || m.Digest != Digest(m.Value) {
		return errors.New("invalid primary proposal")
	}
	if err = n.validateValue(m.Value); err != nil {
		return err
	}
	if m.View > 0 {
		if err = n.validateNewView(m.View, m.NewView, m.Value); err != nil {
			return err
		}
	}
	if m.View > n.state.View {
		n.state.View = m.View
		if err = n.persist(); err != nil {
			return err
		}
	}
	if old, ok := n.proposals[m.View]; ok && old.Digest != m.Digest {
		return errors.New("primary equivocated")
	}
	n.proposals[m.View] = m
	group := groupOf(e, n.options.ID)
	if group >= 0 && e.Leaders[group] == n.options.ID {
		key := fmt.Sprintf("echo/%d", m.View)
		if !n.emitted[key] {
			n.emitted[key] = true
			n.emit("g_prepare", e.Leaders, Message{Digest: m.Digest})
		}
		return n.relayIfReady(m.View, m.Digest)
	}
	// Direct delivery is also the authenticated fallback when a group relay stalls.
	return n.acceptProposal(m)
}
func (n *Node) onEcho(m Message) error {
	if m.View != n.state.View {
		return nil
	}
	e, err := n.election(m.View)
	if err != nil {
		return err
	}
	leader := false
	for _, id := range e.Leaders {
		leader = leader || id == m.Sender
	}
	if !leader {
		return errors.New("group echo is not from elected leader")
	}
	if n.echoes[m.View] == nil {
		n.echoes[m.View] = map[string]map[uint64]bool{}
	}
	if n.echoes[m.View][m.Digest] == nil {
		n.echoes[m.View][m.Digest] = map[uint64]bool{}
	}
	n.echoes[m.View][m.Digest][m.Sender] = true
	return n.relayIfReady(m.View, m.Digest)
}
func (n *Node) relayIfReady(view uint64, digest string) error {
	e, _ := n.election(view)
	q, _ := Quorum(len(e.Leaders), (len(e.Leaders)-1)/3)
	if len(n.echoes[view][digest]) < q {
		return nil
	}
	p, ok := n.proposals[view]
	if !ok || p.Digest != digest {
		return nil
	}
	g := groupOf(e, n.options.ID)
	if g < 0 || e.Leaders[g] != n.options.ID {
		return nil
	}
	key := fmt.Sprintf("relay/%d/%s", view, digest)
	if !n.emitted[key] {
		n.emitted[key] = true
		n.emit("preprepare", e.Groups[g], Message{Proposal: &p})
	}
	return nil
}
func (n *Node) acceptProposal(m Message) error {
	if m.Kind != "g_preprepare" && m.Kind != "new_view" {
		return errors.New("not a primary proposal")
	}
	if m.Sequence != n.state.Sequence || m.View < n.state.View {
		return nil
	}
	e, err := n.election(m.View)
	if err != nil {
		return err
	}
	if m.Sender != e.Primary || m.Digest != Digest(m.Value) {
		return errors.New("relay proposal mismatch")
	}
	if err = n.validateValue(m.Value); err != nil {
		return err
	}
	if m.View > 0 {
		if err = n.validateNewView(m.View, m.NewView, m.Value); err != nil {
			return err
		}
	}
	if old, ok := n.state.PreparePromises[m.View]; ok {
		if old.Digest != m.Digest {
			return errors.New("refusing conflicting prepare")
		}
		return nil
	}
	n.state.View = m.View
	n.state.Value = append([]byte{}, m.Value...)
	n.proposals[m.View] = m
	vote, err := n.signVote(Prepare, m.Digest)
	if err != nil {
		return err
	}
	n.state.PreparePromises[m.View] = vote
	if err = n.persist(); err != nil {
		return err
	}
	n.sendVote(vote)
	return nil
}
func (n *Node) signVote(phase Phase, digest string) (Vote, error) {
	var fabric []byte
	var err error
	if phase == Commit && n.options.FabricSign != nil {
		fabric, err = n.options.FabricSign(n.state.Sequence, n.state.Value)
		if err != nil {
			return Vote{}, err
		}
	}
	c := n.options.Config
	if c.GlobalThreshold != nil {
		return NewThresholdVote(c, n.options.ID, n.state.Sequence, n.state.View, phase, digest, n.options.PrivateKey, n.options.GlobalSecret, n.options.GroupSecret, fabric)
	}
	v, err := NewVote(c, n.options.ID, n.state.Sequence, n.state.View, phase, digest, n.options.PrivateKey)
	if err == nil && len(fabric) > 0 {
		v.FabricSignature = fabric
		v.Signature = ed25519.Sign(n.options.PrivateKey, v.signingBytes())
	}
	return v, err
}
func (n *Node) sendVote(v Vote) {
	e, _ := n.election(v.View)
	g := groupOf(e, n.options.ID)
	n.emit("vote", e.Groups[g], Message{Vote: &v})
}
func (n *Node) onVote(v Vote) error {
	if v.Sequence != n.state.Sequence || v.View != n.state.View {
		return nil
	}
	book := n.prepares
	if v.Phase == Commit {
		book = n.commits
	}
	if _, ok := book[v.View][v.Digest][v.Sender]; ok {
		return nil
	}
	if err := VerifyVote(n.options.Config, v); err != nil {
		return err
	}
	if v.Phase == Commit && n.options.VerifyFabric != nil {
		if Digest(n.state.Value) != v.Digest {
			return errors.New("commit vote arrived before its value")
		}
		if err := n.options.VerifyFabric(v, n.state.Value); err != nil {
			return err
		}
	}
	if book[v.View] == nil {
		book[v.View] = map[string]map[uint64]Vote{}
	}
	for digest, votes := range book[v.View] {
		if first, ok := votes[v.Sender]; ok && digest != v.Digest && len(n.state.Evidence) < 64 {
			proof := Equivocation{First: first, Second: v}
			known := false
			for _, p := range n.state.Evidence {
				if evidenceID(p) == evidenceID(proof) {
					known = true
					break
				}
			}
			if known {
				continue
			}
			if err := proof.Verify(n.options.Config); err == nil {
				n.state.Evidence = append(n.state.Evidence, proof)
				if err = n.persist(); err != nil {
					return err
				}
			}
		}
	}
	if book[v.View][v.Digest] == nil {
		book[v.View][v.Digest] = map[uint64]Vote{}
	}
	book[v.View][v.Digest][v.Sender] = v
	e, _ := n.election(v.View)
	own := groupOf(e, n.options.ID)
	if own >= 0 && e.Leaders[own] == n.options.ID {
		local := []Vote{}
		for _, id := range e.Groups[own] {
			if vote, ok := book[v.View][v.Digest][id]; ok {
				local = append(local, vote)
			}
		}
		q, _ := Quorum(len(e.Groups[own]), (len(e.Groups[own])-1)/3)
		key := fmt.Sprintf("bundle/%s/%d/%s", v.Phase, v.View, v.Digest)
		if len(local) >= q && !n.emitted[key] {
			bundle, err := NewGroupBundle(n.options.Config, e, own, local)
			if err != nil {
				return err
			}
			n.emitted[key] = true
			n.emit("bundle", e.Leaders, Message{Bundle: &bundle})
		}
	}
	if len(book[v.View][v.Digest]) < n.options.Config.Required() {
		return nil
	}
	if len(n.state.Value) == 0 || Digest(n.state.Value) != v.Digest {
		return nil
	}
	if n.emitted[fmt.Sprintf("%s/%d/%s", map[Phase]string{Prepare: "prepared", Commit: "decide"}[v.Phase], v.View, v.Digest)] {
		return nil
	}
	votes := []Vote{}
	for _, vote := range book[v.View][v.Digest] {
		votes = append(votes, vote)
	}
	cert, err := NewCertificate(n.options.Config, votes)
	if err != nil {
		return err
	}
	if v.Phase == Prepare {
		key := fmt.Sprintf("prepared/%d/%s", v.View, v.Digest)
		if !n.emitted[key] {
			n.emitted[key] = true
			n.emit("prepared", n.memberIDs(), Message{Certificate: &cert, Value: n.state.Value})
		}
		return n.onPrepared(cert, n.state.Value)
	}
	key := fmt.Sprintf("decide/%d/%s", v.View, v.Digest)
	if !n.emitted[key] {
		n.emitted[key] = true
		n.emit("decide", n.memberIDs(), Message{Certificate: &cert, Value: n.state.Value})
	}
	return n.onDecision(cert, n.state.Value)
}
func (n *Node) onPrepared(cert Certificate, value []byte) error {
	if cert.Sequence != n.state.Sequence || cert.View != n.state.View {
		return nil
	}
	if cert.Phase != Prepare || cert.Digest != Digest(value) {
		return errors.New("prepare certificate/value mismatch")
	}
	if old, ok := n.state.CommitPromises[cert.View]; ok && old.Digest == cert.Digest {
		return nil
	}
	if err := n.verifyCertificate(cert); err != nil {
		return err
	}
	if err := n.validateValue(value); err != nil {
		return err
	}
	if old, ok := n.state.CommitPromises[cert.View]; ok {
		if old.Digest != cert.Digest {
			return errors.New("refusing conflicting commit")
		}
		return nil
	}
	// A global prepared certificate authorizes commitment, including after a lost
	// group-local proposal. No local/group majority alone can reach this branch.
	n.state.Value = append([]byte{}, value...)
	n.state.Prepared = &cert
	n.state.PreparedValue = append([]byte{}, value...)
	vote, err := n.signVote(Commit, cert.Digest)
	if err != nil {
		return err
	}
	n.state.CommitPromises[cert.View] = vote
	if err = n.persist(); err != nil {
		return err
	}
	n.sendVote(vote)
	return nil
}
func (n *Node) onDecision(cert Certificate, value []byte) error {
	if cert.Sequence != n.state.Sequence || cert.View > n.state.View+128 {
		return errors.New("decision sequence/view mismatch")
	}
	if cert.Phase != Commit || cert.Digest != Digest(value) {
		return errors.New("commit certificate/value mismatch")
	}
	if err := n.verifyCertificate(cert); err != nil {
		return err
	}
	if err := n.validateValue(value); err != nil {
		return err
	}
	if n.options.VerifyFabric != nil {
		for _, v := range cert.Votes {
			if err := n.options.VerifyFabric(v, value); err != nil {
				return err
			}
		}
	}
	n.state.Decision = &Decision{n.state.Sequence, append([]byte{}, value...), cert}
	return n.persist()
}

func (n *Node) verifyChange(v ViewChangeRecord) error {
	m, ok := n.options.Config.Member(v.Sender)
	if !ok || v.ConfigHash != n.state.ConfigHash || v.Sequence != n.state.Sequence || v.View == 0 || !ed25519.Verify(m.PublicKey, v.bytes(), v.Signature) {
		return errors.New("invalid view-change record")
	}
	if v.Prepared != nil {
		p := v.Prepared
		if p.Phase != Prepare || p.Sequence != v.Sequence || p.View >= v.View || p.Digest != Digest(v.PreparedValue) {
			return errors.New("invalid view-change prepared value")
		}
		if err := n.verifyCertificate(*p); err != nil {
			return err
		}
		return n.validateValue(v.PreparedValue)
	}
	if len(v.PreparedValue) > 0 {
		return errors.New("uncertified prepared value")
	}
	return nil
}
func (n *Node) validateNewView(view uint64, records []ViewChangeRecord, value []byte) error {
	if len(records) < n.options.Config.Required() || len(records) > len(n.options.Config.Members) {
		return errors.New("new view lacks global quorum")
	}
	seen := map[uint64]bool{}
	var highest *ViewChangeRecord
	for i := range records {
		v := records[i]
		if v.View != view || seen[v.Sender] {
			return errors.New("duplicate/wrong-view change record")
		}
		seen[v.Sender] = true
		if err := n.verifyChange(v); err != nil {
			return err
		}
		if v.Prepared != nil {
			if highest == nil || v.Prepared.View > highest.Prepared.View {
				highest = &records[i]
			} else if v.Prepared.View == highest.Prepared.View && v.Prepared.Digest != highest.Prepared.Digest {
				return errors.New("conflicting highest prepared certificates")
			}
		}
	}
	if highest != nil && Digest(value) != highest.Prepared.Digest {
		return errors.New("new primary ignored highest prepared certificate")
	}
	return nil
}
func (n *Node) change(view uint64) error {
	if view <= n.state.View {
		if _, ok := n.state.Changes[view]; ok {
			return nil
		}
	}
	if view < n.state.View {
		return nil
	}
	n.state.View = view
	v := ViewChangeRecord{ConfigHash: n.state.ConfigHash, Sequence: n.state.Sequence, View: view, Sender: n.options.ID, Prepared: n.state.Prepared, PreparedValue: n.state.PreparedValue}
	v.Signature = ed25519.Sign(n.options.PrivateKey, v.bytes())
	n.state.Changes[view] = v
	if err := n.persist(); err != nil {
		return err
	}
	n.emit("view_change", n.memberIDs(), Message{ViewChange: &v})
	return nil
}
func (n *Node) onViewChange(v ViewChangeRecord) error {
	if v.View < n.state.View {
		return nil
	}
	if err := n.verifyChange(v); err != nil {
		return err
	}
	if n.changes[v.View] == nil {
		n.changes[v.View] = map[uint64]ViewChangeRecord{}
	}
	n.changes[v.View][v.Sender] = v
	f := (len(n.options.Config.Members) - 1) / 3
	if v.View > n.state.View && len(n.changes[v.View]) >= f+1 {
		if err := n.change(v.View); err != nil {
			return err
		}
	}
	if len(n.changes[v.View]) < n.options.Config.Required() {
		return nil
	}
	if v.View > n.state.View {
		if err := n.change(v.View); err != nil {
			return err
		}
	}
	e, _ := n.election(v.View)
	if e.Primary != n.options.ID {
		return nil
	}
	if _, alreadyProposed := n.state.ProposalPromises[v.View]; alreadyProposed {
		return nil
	}
	records := []ViewChangeRecord{}
	for _, record := range n.changes[v.View] {
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Sender < records[j].Sender })
	value := n.state.Value
	var highest *ViewChangeRecord
	for i := range records {
		if records[i].Prepared != nil && (highest == nil || records[i].Prepared.View > highest.Prepared.View) {
			highest = &records[i]
		}
	}
	if highest != nil {
		value = highest.PreparedValue
	}
	if len(value) == 0 {
		return nil
	}
	return n.propose(value, records)
}

// Recover broadcasts already-signed votes directly when a group aggregator is
// unavailable. The same global BFT quorum remains mandatory; Recovery preserves the native global certificate threshold.
func (n *Node) Recover() ([]Outbound, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.recover(true)
}

// RecoverVotes retransmits the small signed votes/VC records without repeatedly
// flooding the full new-view proposal. The adapter periodically calls Recover
// as well, so lost proposal delivery remains recoverable.
func (n *Node) RecoverVotes() ([]Outbound, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.recover(false)
}
func (n *Node) recover(includeProposal bool) ([]Outbound, error) {
	n.out = nil
	if n.failed != nil {
		return nil, n.failed
	}
	if p, ok := n.proposals[n.state.View]; ok && includeProposal {
		n.emit("recover_proposal", n.memberIDs(), Message{Proposal: &p})
	} else if p, ok := n.state.ProposalPromises[n.state.View]; ok && includeProposal {
		n.emit("recover_proposal", n.memberIDs(), Message{Proposal: &p})
	}
	if v, ok := n.state.PreparePromises[n.state.View]; ok {
		n.emit("vote", n.memberIDs(), Message{Vote: &v})
	}
	if v, ok := n.state.CommitPromises[n.state.View]; ok {
		n.emit("vote", n.memberIDs(), Message{Vote: &v})
	}
	if v, ok := n.state.Changes[n.state.View]; ok {
		n.emit("view_change", n.memberIDs(), Message{ViewChange: &v})
	}
	return n.actions(nil)
}
func (n *Node) ChangeView() ([]Outbound, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.out = nil
	if n.state.Decision != nil {
		return nil, nil
	}
	return n.actions(n.change(n.state.View + 1))
}
func (n *Node) PendingDecision() *Decision {
	n.mu.Lock()
	defer n.mu.Unlock()
	raw, _ := json.Marshal(n.state.Decision)
	var out *Decision
	_ = json.Unmarshal(raw, &out)
	return out
}

// InstallDecision is the state-transfer entry point. It verifies the complete
// global certificate and value before writing any journal state. The adapter
// must durably append the corresponding block before calling Advance.
func (n *Node) InstallDecision(d Decision) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.state.Decision != nil && Digest(n.state.Decision.Value) != Digest(d.Value) {
		return errors.New("state transfer conflicts with durable decision")
	}
	return n.onDecision(d.Certificate, d.Value)
}
func (n *Node) Snapshot() State {
	n.mu.Lock()
	defer n.mu.Unlock()
	raw, _ := json.Marshal(n.state)
	var out State
	_ = json.Unmarshal(raw, &out)
	return out
}

// Advance is called only after the Fabric adapter durably writes this exact
// decision. Reputation uses evidence inside the agreed value, never the varying
// subset of commit signatures a particular replica happened to receive.
func (n *Node) Advance() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	d := n.state.Decision
	if d == nil {
		return errors.New("no decision to advance")
	}
	var value Value
	if err := json.Unmarshal(d.Value, &value); err != nil {
		return err
	}
	observations := map[uint64]Observation{}
	if value.PreviousPrepare != nil {
		for _, v := range value.PreviousPrepare.Votes {
			o := observations[v.Sender]
			o.Prepared = true
			observations[v.Sender] = o
		}
	}
	if value.Previous != nil {
		for _, v := range value.Previous.Votes {
			o := observations[v.Sender]
			o.Committed = true
			o.Transactions = value.PreviousTransactions
			observations[v.Sender] = o
		}
	}
	for _, proof := range value.Faults {
		id := evidenceID(proof)
		if !n.state.Punished[id] {
			o := observations[proof.First.Sender]
			o.ProvenFault = true
			observations[proof.First.Sender] = o
			n.state.Punished[id] = true
		}
	}
	if value.Previous != nil || len(value.Faults) > 0 {
		for i := range n.state.Scores {
			o := observations[n.state.Scores[i].ID]
			o.Opportunities = value.PreviousTransactions
			n.state.Scores[i].Apply(o)
		}
	}
	n.state.PreviousDigest = Digest(d.Value)
	remaining := n.state.Evidence[:0]
	for _, p := range n.state.Evidence {
		if !n.state.Punished[evidenceID(p)] {
			remaining = append(remaining, p)
		}
	}
	n.state.Evidence = remaining
	n.state.LastCommit = &d.Certificate
	n.state.LastPrepare = n.state.Prepared
	if n.state.LastPrepare != nil && n.state.LastPrepare.Digest != d.Certificate.Digest {
		n.state.LastPrepare = nil
	}
	n.state.LastTransactionCount = 1
	if n.options.CountTransactions != nil {
		n.state.LastTransactionCount = n.options.CountTransactions(value.Data)
	}
	n.state.Sequence++
	n.state.View = 0
	n.state.Value = nil
	n.state.Prepared = nil
	n.state.PreparedValue = nil
	n.state.Decision = nil
	n.state.PreparePromises = map[uint64]Vote{}
	n.state.CommitPromises = map[uint64]Vote{}
	n.state.Changes = map[uint64]ViewChangeRecord{}
	n.state.ProposalPromises = map[uint64]Message{}
	if n.state.Sequence%n.options.Config.PrimaryElectionInterval == 0 {
		n.state.EpochScores = append([]Reputation{}, n.state.Scores...)
		n.state.Checkpoint = n.state.PreviousDigest
	}
	n.prepares = map[uint64]map[string]map[uint64]Vote{}
	n.commits = map[uint64]map[string]map[uint64]Vote{}
	n.changes = map[uint64]map[uint64]ViewChangeRecord{}
	n.echoes = map[uint64]map[string]map[uint64]bool{}
	n.proposals = map[uint64]Message{}
	n.emitted = map[string]bool{}
	n.verifiedCerts = nil
	return n.persist()
}
