// Package mpbft implements the consensus protocol independently of Fabric I/O.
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

type Member struct {
	ID           uint64 `json:"id"`
	Organization string `json:"organization"`
	PublicKey    []byte `json:"publicKey"`
}
type Config struct {
	Channel                 string            `json:"channel"`
	Epoch                   uint64            `json:"epoch"`
	FirstSequence           uint64            `json:"firstSequence"`
	Members                 []Member          `json:"members"`
	Groups                  int               `json:"groups"`
	GroupElectionInterval   uint64            `json:"groupElectionInterval"`
	PrimaryElectionInterval uint64            `json:"primaryElectionInterval"`
	Partitions              [][]uint64        `json:"partitions,omitempty"`
	GlobalThreshold         *ThresholdPublic  `json:"globalThreshold,omitempty"`
	GroupThresholds         []ThresholdPublic `json:"groupThresholds,omitempty"`
}

// Quorum requires an honest intersection between any two certificates even when
// n is not exactly 3f+1. Merely using floor(n/2)+1 is unsafe in the BFT model.
func Quorum(n, f int) (int, error) {
	if n < 1 || f < 0 || n < 3*f+1 {
		return 0, errors.New("require n >= 3f+1")
	}
	q := (n+f)/2 + 1
	if q > n-f {
		return 0, errors.New("quorum cannot make progress with f unavailable members")
	}
	return q, nil
}
func (c Config) Validate() error {
	if c.Channel == "" || c.Epoch == 0 || len(c.Members) < 4 || c.Groups < 1 || c.Groups > len(c.Members)/4 {
		return errors.New("require a channel, epoch and groups of at least four nodes")
	}
	if c.GroupElectionInterval == 0 || c.PrimaryElectionInterval == 0 || c.PrimaryElectionInterval%c.GroupElectionInterval != 0 {
		return errors.New("invalid election intervals")
	}
	seen := map[uint64]bool{}
	for _, m := range c.Members {
		if m.ID == 0 || seen[m.ID] || len(m.PublicKey) != ed25519.PublicKeySize || m.Organization == "" {
			return errors.New("invalid or duplicate member identity")
		}
		seen[m.ID] = true
	}
	_, err := Quorum(len(c.Members), (len(c.Members)-1)/3)
	if err != nil {
		return err
	}
	if len(c.Partitions) > 0 {
		if len(c.Partitions) != c.Groups {
			return errors.New("partition count mismatch")
		}
		assigned := map[uint64]bool{}
		for _, g := range c.Partitions {
			if len(g) < 4 {
				return errors.New("undersized partition")
			}
			for _, id := range g {
				if !seen[id] || assigned[id] {
					return errors.New("invalid partition membership")
				}
				assigned[id] = true
			}
		}
		if len(assigned) != len(seen) {
			return errors.New("incomplete partition membership")
		}
	}
	return err
}

// ValidateCrypto is called once at native Orderer startup, including all public
// polynomial commitments. Production must not start in unsigned/simulation mode.
func (c Config) ValidateCrypto() error {
	if err := c.Validate(); err != nil {
		return err
	}
	if c.GlobalThreshold == nil || len(c.GroupThresholds) != c.Groups || len(c.Partitions) != c.Groups {
		return errors.New("native mode requires global and group threshold keys with fixed epoch partitions")
	}
	if c.GlobalThreshold.Threshold != c.Required() {
		return errors.New("unsafe global cryptographic threshold")
	}
	if err := c.GlobalThreshold.Validate(); err != nil {
		return err
	}
	for _, m := range c.Members {
		if _, ok := c.GlobalThreshold.Shares[m.ID]; !ok {
			return errors.New("threshold roster differs from membership")
		}
	}
	if len(c.GlobalThreshold.Members) != len(c.Members) {
		return errors.New("extra global threshold members")
	}
	for i, p := range c.GroupThresholds {
		q, _ := Quorum(len(c.Partitions[i]), (len(c.Partitions[i])-1)/3)
		if p.Threshold != q || len(p.Members) != len(c.Partitions[i]) {
			return errors.New("unsafe group cryptographic threshold")
		}
		if err := p.Validate(); err != nil {
			return err
		}
		for _, id := range c.Partitions[i] {
			if _, ok := p.Shares[id]; !ok {
				return errors.New("group threshold roster mismatch")
			}
		}
	}
	return nil
}
func (c Config) Hash() string {
	v := c
	v.Members = append([]Member{}, c.Members...)
	sort.Slice(v.Members, func(i, j int) bool { return v.Members[i].ID < v.Members[j].ID })
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (c Config) Member(id uint64) (Member, bool) {
	for _, m := range c.Members {
		if m.ID == id {
			return m, true
		}
	}
	return Member{}, false
}
func (c Config) Required() int {
	q, e := Quorum(len(c.Members), (len(c.Members)-1)/3)
	if e != nil {
		panic(e)
	}
	return q
}
func (c Config) CheckMember(id uint64) error {
	if _, ok := c.Member(id); !ok {
		return fmt.Errorf("unknown member %d", id)
	}
	return nil
}
