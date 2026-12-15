// SPDX-License-Identifier: Apache-2.0
package mpbft

import (
	"bytes"
	"errors"

	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	ab "github.com/hyperledger/fabric-protos-go/orderer"
	"github.com/hyperledger/fabric/protoutil"
)

// IsCertificateInChannel checks the native public roster without loading any
// local voting keys. Bootstrap replication uses the same TLS identity binding
// as the native ordering transport.
func IsCertificateInChannel(block *cb.Block, localTLS []byte) (bool, error) {
	if block == nil || block.Header == nil {
		return false, errors.New("missing configuration block")
	}
	env, err := protoutil.ExtractEnvelope(block, 0)
	if err != nil {
		return false, err
	}
	config := &cb.ConfigEnvelope{}
	if _, err = protoutil.UnmarshalEnvelopeOfType(env, cb.HeaderType_CONFIG, config); err != nil {
		return false, err
	}
	group := config.GetConfig().GetChannelGroup().GetGroups()["Orderer"]
	if group == nil || group.Values["ConsensusType"] == nil {
		return false, errors.New("missing ordering configuration")
	}
	ct := &ab.ConsensusType{}
	if err = proto.Unmarshal(group.Values["ConsensusType"].Value, ct); err != nil {
		return false, err
	}
	if ct.Type != "mpbft" {
		return false, errors.New("unsupported ordering configuration")
	}
	metadata, err := decodeMetadata(ct.Metadata)
	if err != nil {
		return false, err
	}
	local, err := certificate(localTLS)
	if err != nil {
		return false, err
	}
	for _, node := range metadata.Nodes {
		candidate, err := certificate(node.TLSCertificate)
		if err != nil {
			return false, err
		}
		if bytes.Equal(local.RawTBSCertificate, candidate.RawTBSCertificate) {
			return true, nil
		}
	}
	return false, nil
}
