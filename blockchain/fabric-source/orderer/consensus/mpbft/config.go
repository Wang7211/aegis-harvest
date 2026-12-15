// SPDX-License-Identifier: Apache-2.0
// Native MP-PBFT ordering integration for the Fabric Trace research system.
package mpbft

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"errors"
	"fmt"

	"github.com/hyperledger/fabric/common/channelconfig"
	public "github.com/hyperledger/fabric/common/mpbftconfig"

	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	"github.com/hyperledger/fabric/protoutil"
)

type Identity = public.Identity
type Metadata = public.Metadata
type LocalSecret struct {
	ID           uint64 `json:"id"`
	PrivateKey   []byte `json:"privateKey"`
	GlobalSecret []byte `json:"globalSecret"`
	GroupSecret  []byte `json:"groupSecret"`
}

func certificate(raw []byte) (*x509.Certificate, error) { return public.Certificate(raw) }
func decodeMetadata(raw []byte) (Metadata, error)       { return public.Decode(raw) }
func ValidateMetadata(raw []byte) error                 { return public.ValidateMetadata(raw) }
func BlockValidationPolicy(metadata Metadata) *cb.Policy {
	return public.BlockValidationPolicy(metadata)
}
func validateBlockPolicy(config *cb.Config, m Metadata) error {
	if config == nil || config.ChannelGroup == nil || config.ChannelGroup.Groups["Orderer"] == nil {
		return errors.New("missing Orderer group")
	}
	policy := config.ChannelGroup.Groups["Orderer"].Policies["BlockValidation"]
	if policy == nil || !proto.Equal(policy.Policy, BlockValidationPolicy(m)) {
		return errors.New("MP-PBFT requires the exact global node-quorum BlockValidation policy")
	}
	return nil
}
func (c *Consenter) ValidateConsensusMetadata(old, new channelconfig.Orderer, newChannel bool) error {
	if !newChannel && old.ConsensusType() == "mpbft" && new.ConsensusType() == "mpbft" && bytes.Equal(old.ConsensusMetadata(), new.ConsensusMetadata()) {
		return nil
	}
	m, err := decodeMetadata(new.ConsensusMetadata())
	if err != nil {
		return err
	}
	if !newChannel && old.ConsensusType() == "mpbft" && !bytes.Equal(old.ConsensusMetadata(), new.ConsensusMetadata()) {
		return errors.New("membership/threshold reconfiguration requires an epoch transition, not implemented yet")
	}
	if m.Protocol.Channel == "" {
		return errors.New("missing channel")
	}
	return nil
}
func (c *Consenter) IsChannelMember(block *cb.Block) (bool, error) {
	env, err := protoutil.ExtractEnvelope(block, 0)
	if err != nil {
		return false, err
	}
	config := &cb.ConfigEnvelope{}
	_, err = protoutil.UnmarshalEnvelopeOfType(env, cb.HeaderType_CONFIG, config)
	if err != nil {
		return false, err
	}
	group := config.Config.GetChannelGroup().GetGroups()["Orderer"]
	if group == nil {
		return false, errors.New("missing Orderer config")
	}
	v := group.Values["ConsensusType"]
	if v == nil {
		return false, errors.New("missing ConsensusType")
	}
	// Decode here without configtxlator opaque metadata assumptions.
	var ct struct{}
	_ = ct
	return c.memberFromConsensus(v.Value)
}
func (c *Consenter) validateLocal(m Metadata) error {
	member, ok := m.Protocol.Member(c.secret.ID)
	if !ok || len(c.secret.PrivateKey) != ed25519.PrivateKeySize || !ed25519.PublicKey(member.PublicKey).Equal(ed25519.PrivateKey(c.secret.PrivateKey).Public()) {
		return fmt.Errorf("local MP-PBFT key does not match configured node %d", c.secret.ID)
	}
	if _, err := m.Protocol.GlobalThreshold.Sign(c.secret.ID, c.secret.GlobalSecret, []byte("MPPBFT/local-key-check")); err != nil {
		return err
	}
	for i, ids := range m.Protocol.Partitions {
		for _, id := range ids {
			if id == c.secret.ID {
				if _, err := m.Protocol.GroupThresholds[i].Sign(id, c.secret.GroupSecret, []byte("MPPBFT/local-key-check")); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
