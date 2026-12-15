// SPDX-License-Identifier: Apache-2.0
package mpbft

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	ab "github.com/hyperledger/fabric-protos-go/orderer"
	"github.com/hyperledger/fabric/common/crypto/tlsgen"
	"github.com/hyperledger/fabric/internal/configtxgen/encoder"
	"github.com/hyperledger/fabric/internal/configtxgen/genesisconfig"
	"github.com/hyperledger/fabric/internal/testutil/mpbftfixture"
	"github.com/hyperledger/fabric/protoutil"
	"github.com/stretchr/testify/require"
)

func TestNativeProfileAndPublicCertificateMembership(t *testing.T) {
	ca, err := tlsgen.NewCA()
	require.NoError(t, err)
	local, err := ca.NewServerCertKeyPair("127.0.0.1")
	require.NoError(t, err)
	raw := mpbftfixture.Bytes(t, "native-profile", local.Cert)
	path := filepath.Join(t.TempDir(), "public.json")
	require.NoError(t, os.WriteFile(path, raw, 0600))
	policies := map[string]*genesisconfig.Policy{}
	for _, name := range []string{"Admins", "Readers", "Writers", "BlockValidation"} {
		policies[name] = &genesisconfig.Policy{Type: "ImplicitMeta", Rule: "ANY Writers"}
	}
	profile := &genesisconfig.Orderer{OrdererType: "mpbft", MPBFTMetadataFile: path, BatchTimeout: time.Second, BatchSize: genesisconfig.BatchSize{MaxMessageCount: 10, AbsoluteMaxBytes: 256 << 10, PreferredMaxBytes: 128 << 10}, Policies: policies}
	group, err := encoder.NewOrdererGroup(profile)
	require.NoError(t, err)
	ct := &ab.ConsensusType{}
	require.NoError(t, proto.Unmarshal(group.Values["ConsensusType"].Value, ct))
	require.Equal(t, "mpbft", ct.Type)
	require.Equal(t, raw, ct.Metadata)
	metadata, err := decodeMetadata(raw)
	require.NoError(t, err)
	require.True(t, proto.Equal(BlockValidationPolicy(metadata), group.Policies["BlockValidation"].Policy))
	config := &cb.ConfigEnvelope{Config: &cb.Config{ChannelGroup: &cb.ConfigGroup{Groups: map[string]*cb.ConfigGroup{"Orderer": group}}}}
	block := protoutil.NewBlock(0, nil)
	block.Data.Data = [][]byte{protoutil.MarshalOrPanic(&cb.Envelope{Payload: protoutil.MarshalOrPanic(&cb.Payload{
		Header: &cb.Header{ChannelHeader: protoutil.MarshalOrPanic(&cb.ChannelHeader{Type: int32(cb.HeaderType_CONFIG), ChannelId: "native-profile"})}, Data: protoutil.MarshalOrPanic(config),
	})})}
	member, err := IsCertificateInChannel(block, local.Cert)
	require.NoError(t, err)
	require.True(t, member)
	foreign, err := ca.NewServerCertKeyPair("127.0.0.1")
	require.NoError(t, err)
	member, err = IsCertificateInChannel(block, foreign.Cert)
	require.NoError(t, err)
	require.False(t, member)
	_, err = IsCertificateInChannel(block, []byte("invalid"))
	require.Error(t, err)
	_, err = IsCertificateInChannel(nil, local.Cert)
	require.Error(t, err)
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1}`), 0600))
	_, err = encoder.NewOrdererGroup(profile)
	require.Error(t, err)
}
