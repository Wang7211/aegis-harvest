package pkg

import (
	"bytes"
	"encoding/json"
	protocol "github.com/fabrictrace/mpbft"
	cb "github.com/hyperledger/fabric-protos-go-apiv2/common"
	"google.golang.org/protobuf/proto"
	"os"
	"testing"
)

func nativeProofFixture(t *testing.T) (*cb.Block, *ConsensusConfig) {
	t.Helper()
	raw, err := os.ReadFile("testdata/mpbft/native-config.block")
	if err != nil {
		t.Fatal(err)
	}
	b := &cb.Block{}
	if err = proto.Unmarshal(raw, b); err != nil {
		t.Fatal(err)
	}
	config, err := parseConsensusConfig(b, b.Header.Number+1)
	if err != nil {
		t.Fatal(err)
	}
	return b, config
}
func replaceQC(t *testing.T, b *cb.Block, change func(*protocol.Certificate)) {
	t.Helper()
	md := &cb.Metadata{}
	if err := proto.Unmarshal(b.Metadata.Metadata[cb.BlockMetadataIndex_ORDERER], md); err != nil {
		t.Fatal(err)
	}
	var qc protocol.Certificate
	if err := json.Unmarshal(md.Value, &qc); err != nil {
		t.Fatal(err)
	}
	change(&qc)
	md.Value, _ = json.Marshal(qc)
	b.Metadata.Metadata[cb.BlockMetadataIndex_ORDERER] = encoded(md)
}
func TestRealNativeOrderingProof(t *testing.T) {
	b, c := nativeProofFixture(t)
	proof, err := verifyOrderingProof(b, c)
	if err != nil {
		t.Fatal(err)
	}
	if !proof.Verified || proof.Quorum != 11 || proof.BLSBytes != 48 || len(proof.Voters) < 11 || c.Type != "mpbft" || len(c.Members) != 16 || c.FirstBlock != 893 {
		t.Fatalf("unexpected proof/config: %+v", proof)
	}
	raw, _ := json.Marshal(c)
	for _, privateProjection := range [][]byte{[]byte("BEGIN CERTIFICATE"), []byte("publicKey"), []byte("tlsCertificate"), []byte("globalThreshold")} {
		if bytes.Contains(raw, privateProjection) {
			t.Fatalf("raw protocol material leaked: %s", privateProjection)
		}
	}
}

func TestConsensusUsesSignedConfigPointer(t *testing.T) {
	b, _ := nativeProofFixture(t)
	b.Metadata.Metadata[cb.BlockMetadataIndex_LAST_CONFIG] = encoded(&cb.Metadata{Value: encoded(&cb.LastConfig{Index: 0})})
	index, err := signedLastConfig(b)
	if err != nil || index != 893 {
		t.Fatalf("unsigned auxiliary pointer was trusted: %d %v", index, err)
	}
}
func TestOrderingProofRejectsTampering(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*testing.T, *cb.Block, *ConsensusConfig)
	}{
		{"missing quorum", func(t *testing.T, b *cb.Block, _ *ConsensusConfig) {
			replaceQC(t, b, func(q *protocol.Certificate) { q.Votes = q.Votes[:10] })
		}},
		{"duplicate signer", func(t *testing.T, b *cb.Block, _ *ConsensusConfig) {
			replaceQC(t, b, func(q *protocol.Certificate) { q.Votes[1] = q.Votes[0] })
		}},
		{"forged BLS aggregate", func(t *testing.T, b *cb.Block, _ *ConsensusConfig) {
			replaceQC(t, b, func(q *protocol.Certificate) { q.Aggregate[0] ^= 1 })
		}},
		{"different transaction data", func(_ *testing.T, b *cb.Block, _ *ConsensusConfig) { b.Data.Data[0][len(b.Data.Data[0])-1] ^= 1 }},
		{"different enrolled identity", func(_ *testing.T, _ *cb.Block, c *ConsensusConfig) {
			c.Members[0].Certificate = c.Members[1].Certificate
		}},
		{"different signed metadata", func(t *testing.T, b *cb.Block, _ *ConsensusConfig) {
			md := &cb.Metadata{}
			om := &cb.OrdererBlockMetadata{}
			if err := proto.Unmarshal(b.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES], md); err != nil {
				t.Fatal(err)
			}
			if err := proto.Unmarshal(md.Value, om); err != nil {
				t.Fatal(err)
			}
			om.LastConfig.Index++
			md.Value = encoded(om)
			b.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES] = encoded(md)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			b, c := nativeProofFixture(t)
			test.change(t, b, c)
			if _, err := verifyOrderingProof(b, c); err == nil {
				t.Fatal("tampered ordering evidence accepted")
			}
		})
	}
}
