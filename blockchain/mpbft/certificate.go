package mpbft

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type Phase string

const (
	Prepare Phase = "prepare"
	Commit  Phase = "commit"
)

type Vote struct {
	ConfigHash      string `json:"configHash"`
	Channel         string `json:"channel"`
	Epoch           uint64 `json:"epoch"`
	Sequence        uint64 `json:"sequence"`
	View            uint64 `json:"view"`
	Phase           Phase  `json:"phase"`
	Digest          string `json:"digest"`
	Sender          uint64 `json:"sender"`
	Signature       []byte `json:"signature"`
	BLSShare        []byte `json:"blsShare,omitempty"`
	GroupShare      []byte `json:"groupShare,omitempty"`
	FabricSignature []byte `json:"fabricSignature,omitempty"`
}

func Digest(value []byte) string { h := sha256.Sum256(value); return hex.EncodeToString(h[:]) }
func (v Vote) signingBytes() []byte {
	v.Signature = nil
	b, _ := json.Marshal(v)
	return append([]byte("MPPBFT/VOTE/v1\x00"), b...)
}
func (v Vote) statementBytes() []byte {
	v.Sender = 0
	v.Signature = nil
	v.BLSShare = nil
	v.GroupShare = nil
	v.FabricSignature = nil
	b, _ := json.Marshal(v)
	return append([]byte("MPPBFT/STATEMENT/v1\x00"), b...)
}
func NewThresholdVote(c Config, id, sequence, view uint64, phase Phase, digest string, key ed25519.PrivateKey, globalSecret, groupSecret, fabricSignature []byte) (Vote, error) {
	m, ok := c.Member(id)
	if !ok || len(key) != ed25519.PrivateKeySize || !ed25519.PublicKey(m.PublicKey).Equal(key.Public()) || c.GlobalThreshold == nil {
		return Vote{}, errors.New("invalid threshold signing identity")
	}
	v := Vote{ConfigHash: c.Hash(), Channel: c.Channel, Epoch: c.Epoch, Sequence: sequence, View: view, Phase: phase, Digest: digest, Sender: id, FabricSignature: fabricSignature}
	p, err := c.GlobalThreshold.Sign(id, globalSecret, v.statementBytes())
	if err != nil {
		return Vote{}, err
	}
	v.BLSShare = p.Signature
	found := false
	for group, ids := range c.Partitions {
		for _, member := range ids {
			if member == id {
				p, err = c.GroupThresholds[group].Sign(id, groupSecret, v.statementBytes())
				if err != nil {
					return Vote{}, err
				}
				v.GroupShare = p.Signature
				found = true
			}
		}
	}
	if !found {
		return Vote{}, errors.New("no threshold group for signer")
	}
	v.Signature = ed25519.Sign(key, v.signingBytes())
	return v, VerifyVote(c, v)
}
func NewVote(c Config, id, sequence, view uint64, phase Phase, digest string, key ed25519.PrivateKey) (Vote, error) {
	m, ok := c.Member(id)
	if !ok || len(key) != ed25519.PrivateKeySize || !ed25519.PublicKey(m.PublicKey).Equal(key.Public()) {
		return Vote{}, errors.New("signing key does not match member")
	}
	v := Vote{ConfigHash: c.Hash(), Channel: c.Channel, Epoch: c.Epoch, Sequence: sequence, View: view, Phase: phase, Digest: digest, Sender: id}
	v.Signature = ed25519.Sign(key, v.signingBytes())
	if err := VerifyVote(c, v); err != nil {
		return Vote{}, err
	}
	return v, nil
}
func VerifyVote(c Config, v Vote) error {
	if v.ConfigHash != c.Hash() || v.Channel != c.Channel || v.Epoch != c.Epoch {
		return errors.New("vote configuration/domain mismatch")
	}
	if v.Phase != Prepare && v.Phase != Commit {
		return errors.New("unknown vote phase")
	}
	if raw, e := hex.DecodeString(v.Digest); e != nil || len(raw) != sha256.Size {
		return errors.New("invalid vote digest")
	}
	m, ok := c.Member(v.Sender)
	if !ok || !ed25519.Verify(m.PublicKey, v.signingBytes(), v.Signature) {
		return errors.New("invalid vote signature")
	}
	if c.GlobalThreshold != nil {
		if err := c.GlobalThreshold.VerifyPartial(PartialSignature{v.Sender, v.BLSShare}, v.statementBytes()); err != nil {
			return err
		}
		found := false
		for group, ids := range c.Partitions {
			for _, id := range ids {
				if id == v.Sender {
					found = true
					if err := c.GroupThresholds[group].VerifyPartial(PartialSignature{v.Sender, v.GroupShare}, v.statementBytes()); err != nil {
						return err
					}
				}
			}
		}
		if !found {
			return errors.New("threshold signer has no group")
		}
	}
	return nil
}

type Certificate struct {
	Phase     Phase  `json:"phase"`
	Sequence  uint64 `json:"sequence"`
	View      uint64 `json:"view"`
	Digest    string `json:"digest"`
	Votes     []Vote `json:"votes"`
	Aggregate []byte `json:"aggregate,omitempty"`
}

func NewCertificate(c Config, votes []Vote) (Certificate, error) {
	if len(votes) == 0 {
		return Certificate{}, errors.New("empty certificate")
	}
	first := votes[0]
	out := Certificate{Phase: first.Phase, Sequence: first.Sequence, View: first.View, Digest: first.Digest, Votes: append([]Vote{}, votes...)}
	sort.Slice(out.Votes, func(i, j int) bool { return out.Votes[i].Sender < out.Votes[j].Sender })
	if c.GlobalThreshold != nil {
		partials := make([]PartialSignature, 0, len(out.Votes))
		for _, v := range out.Votes {
			partials = append(partials, PartialSignature{v.Sender, v.BLSShare})
		}
		sig, err := c.GlobalThreshold.Combine(partials, first.statementBytes())
		if err != nil {
			return out, err
		}
		out.Aggregate = sig
	}
	return out, VerifyCertificate(c, out)
}
func VerifyCertificate(c Config, cert Certificate) error {
	if len(cert.Votes) < c.Required() || len(cert.Votes) > len(c.Members) {
		return fmt.Errorf("require %d unique votes", c.Required())
	}
	seen := map[uint64]bool{}
	for _, v := range cert.Votes {
		if seen[v.Sender] {
			return errors.New("duplicate certificate signer")
		}
		seen[v.Sender] = true
		if v.Sequence != cert.Sequence || v.View != cert.View || v.Digest != cert.Digest || v.Phase != cert.Phase {
			return errors.New("mixed certificate values")
		}
		if err := VerifyVote(c, v); err != nil {
			return err
		}
	}
	if c.GlobalThreshold != nil {
		if err := c.GlobalThreshold.Verify(cert.Aggregate, cert.Votes[0].statementBytes()); err != nil {
			return err
		}
	}
	return nil
}

// GroupBundle is a transport optimization, never an authorization to lower the
// global certificate threshold. Partial bundles may be forwarded during recovery.
type GroupBundle struct {
	Group     int    `json:"group"`
	Votes     []Vote `json:"votes"`
	Aggregate []byte `json:"aggregate,omitempty"`
}

func NewGroupBundle(c Config, e Election, group int, votes []Vote) (GroupBundle, error) {
	b := GroupBundle{Group: group, Votes: append([]Vote{}, votes...)}
	if len(c.GroupThresholds) > group && group >= 0 && len(votes) > 0 {
		p := c.GroupThresholds[group]
		partials := []PartialSignature{}
		for _, v := range votes {
			partials = append(partials, PartialSignature{v.Sender, v.GroupShare})
		}
		sig, err := p.Combine(partials, votes[0].statementBytes())
		if err != nil {
			return b, err
		}
		b.Aggregate = sig
	}
	return b, VerifyGroupBundle(c, e, b, true)
}

func VerifyGroupBundle(c Config, election Election, b GroupBundle, requireLocalQuorum bool) error {
	if b.Group < 0 || b.Group >= len(election.Groups) || election.ConfigHash != c.Hash() {
		return errors.New("invalid group")
	}
	members := map[uint64]bool{}
	for _, id := range election.Groups[b.Group] {
		members[id] = true
	}
	if len(b.Votes) == 0 || len(b.Votes) > len(members) {
		return errors.New("invalid group bundle size")
	}
	first := b.Votes[0]
	seen := map[uint64]bool{}
	for _, v := range b.Votes {
		if !members[v.Sender] || seen[v.Sender] {
			return errors.New("nonmember or duplicate group vote")
		}
		seen[v.Sender] = true
		if v.View != election.View || v.Sequence != election.Sequence || v.Phase != first.Phase || v.Digest != first.Digest {
			return errors.New("mixed group vote")
		}
		if err := VerifyVote(c, v); err != nil {
			return err
		}
	}
	if requireLocalQuorum {
		q, _ := Quorum(len(members), (len(members)-1)/3)
		if len(b.Votes) < q {
			return errors.New("insufficient local quorum")
		}
		if c.GlobalThreshold != nil {
			if err := c.GroupThresholds[b.Group].Verify(b.Aggregate, first.statementBytes()); err != nil {
				return err
			}
		}
	}
	return nil
}

type Equivocation struct {
	First  Vote `json:"first"`
	Second Vote `json:"second"`
}

func (e Equivocation) Verify(c Config) error {
	if err := VerifyVote(c, e.First); err != nil {
		return err
	}
	if err := VerifyVote(c, e.Second); err != nil {
		return err
	}
	a, b := e.First, e.Second
	if a.Sender != b.Sender || a.Sequence != b.Sequence || a.View != b.View || a.Phase != b.Phase || a.Digest == b.Digest {
		return errors.New("not a conflicting signed vote pair")
	}
	return nil
}
