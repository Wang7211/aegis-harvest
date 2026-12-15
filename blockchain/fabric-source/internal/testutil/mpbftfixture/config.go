// SPDX-License-Identifier: Apache-2.0
// Package mpbftfixture builds public native configuration for Fabric unit tests.
package mpbftfixture

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"testing"

	protocol "github.com/fabrictrace/mpbft"
	"github.com/hyperledger/fabric/common/crypto/tlsgen"
	"github.com/hyperledger/fabric/common/mpbftconfig"
	"github.com/stretchr/testify/require"
)

func Metadata(t *testing.T, channel string, localTLS []byte) mpbftconfig.Metadata {
	t.Helper()
	ca, err := tlsgen.NewCA()
	require.NoError(t, err)
	metadata := mpbftconfig.Metadata{Version: 1, Protocol: protocol.Config{
		Channel: channel, Epoch: 1, FirstSequence: 1, Groups: 1,
		GroupElectionInterval: 5, PrimaryElectionInterval: 10,
		Partitions: [][]uint64{{1, 2, 3, 4}},
	}}
	for id := uint64(1); id <= 4; id++ {
		public, _, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		signing, err := ca.NewServerCertKeyPair("127.0.0.1")
		require.NoError(t, err)
		transport, err := ca.NewServerCertKeyPair("127.0.0.1")
		require.NoError(t, err)
		tlsCert := transport.Cert
		if id == 1 && localTLS != nil {
			tlsCert = localTLS
		}
		metadata.Protocol.Members = append(metadata.Protocol.Members, protocol.Member{ID: id, Organization: "SampleOrg", PublicKey: public})
		metadata.Nodes = append(metadata.Nodes, mpbftconfig.Identity{ID: id, MSPID: "SampleOrg", Endpoint: fmt.Sprintf("127.0.0.1:%d", 7080+id), Certificate: signing.Cert, TLSCertificate: tlsCert})
	}
	global, _, err := protocol.GenerateThreshold([]uint64{1, 2, 3, 4}, 3, "unit/global")
	require.NoError(t, err)
	group, _, err := protocol.GenerateThreshold([]uint64{1, 2, 3, 4}, 3, "unit/group")
	require.NoError(t, err)
	metadata.Protocol.GlobalThreshold = &global
	metadata.Protocol.GroupThresholds = []protocol.ThresholdPublic{group}
	return metadata
}

func Bytes(t *testing.T, channel string, localTLS []byte) []byte {
	t.Helper()
	raw, err := json.Marshal(Metadata(t, channel, localTLS))
	require.NoError(t, err)
	require.NoError(t, mpbftconfig.ValidateMetadata(raw))
	return raw
}
