package mpbft

import (
	"bytes"
	"encoding/hex"
	"errors"

	protocol "github.com/fabrictrace/mpbft"
	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	"github.com/hyperledger/fabric/protoutil"
)

type BlockAudit struct {
	Type     string   `json:"type"`
	Channel  string   `json:"channel"`
	Number   uint64   `json:"number"`
	Hash     string   `json:"hash"`
	View     uint64   `json:"view"`
	Quorum   int      `json:"quorum"`
	Voters   []uint64 `json:"voters"`
	BLSBytes int      `json:"blsBytes"`
}

// AuditBlock verifies the self-authenticating QC and each roster-bound MSP
// signature. The caller must obtain Metadata from a trusted channel config.
func AuditBlock(block *cb.Block, m Metadata) (BlockAudit, error) {
	var out BlockAudit
	c := &Chain{metadata: m}
	d, err := c.decisionFromBlock(block)
	if err != nil {
		return out, err
	}
	if d.Sequence != d.Certificate.Sequence || d.Certificate.Phase != protocol.Commit || d.Certificate.Digest != protocol.Digest(d.Value) {
		return out, errors.New("block/commit certificate mismatch")
	}
	if err = protocol.VerifyCertificate(m.Protocol, d.Certificate); err != nil {
		return out, err
	}
	md := &cb.Metadata{}
	if err = proto.Unmarshal(block.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES], md); err != nil {
		return out, err
	}
	if !bytes.Equal(block.Header.DataHash, protoutil.BlockDataHash(block.Data)) {
		return out, errors.New("block data hash mismatch")
	}
	out = BlockAudit{Type: "mpbft", Channel: m.Protocol.Channel, Number: d.Sequence, Hash: hex.EncodeToString(protoutil.BlockHeaderHash(block.Header)), View: d.Certificate.View, Quorum: m.Protocol.Required(), BLSBytes: len(d.Certificate.Aggregate)}
	for _, v := range d.Certificate.Votes {
		if err = m.VerifyFabric(v, md.Value, protoutil.BlockHeaderBytes(block.Header)); err != nil {
			return BlockAudit{}, err
		}
		out.Voters = append(out.Voters, v.Sender)
	}
	return out, nil
}
