package pkg

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strconv"

	protocol "github.com/fabrictrace/mpbft"
	"github.com/hyperledger/fabric-gateway/pkg/client"
	cb "github.com/hyperledger/fabric-protos-go-apiv2/common"
	msppb "github.com/hyperledger/fabric-protos-go-apiv2/msp"
	ab "github.com/hyperledger/fabric-protos-go-apiv2/orderer"
	"google.golang.org/protobuf/proto"
)

type ConsensusMember struct {
	ID             uint64 `json:"id"`
	Organization   string `json:"organization"`
	Endpoint       string `json:"endpoint"`
	Certificate    []byte `json:"-"`
	TLSCertificate []byte `json:"-"`
}
type ConsensusConfig struct {
	Channel         string            `json:"channel"`
	Type            string            `json:"type"`
	State           string            `json:"state"`
	Height          uint64            `json:"height"`
	ConfigBlock     uint64            `json:"configBlock"`
	Epoch           uint64            `json:"epoch,omitempty"`
	FirstBlock      uint64            `json:"firstBlock,omitempty"`
	Quorum          int               `json:"quorum"`
	Faults          int               `json:"faults"`
	Members         []ConsensusMember `json:"members"`
	Groups          [][]uint64        `json:"groups,omitempty"`
	GroupInterval   uint64            `json:"groupInterval,omitempty"`
	PrimaryInterval uint64            `json:"primaryInterval,omitempty"`
	ConfigHash      string            `json:"configHash,omitempty"`
	Protocol        *protocol.Config  `json:"-"`
}
type OrderingProof struct {
	Number   uint64   `json:"number"`
	Hash     string   `json:"hash"`
	View     uint64   `json:"view"`
	Voters   []uint64 `json:"voters"`
	Quorum   int      `json:"quorum"`
	BLSBytes int      `json:"blsBytes"`
	Verified bool     `json:"verified"`
}
type protocolMetadata struct {
	Version  int             `json:"version"`
	Protocol protocol.Config `json:"protocol"`
	Nodes    []struct {
		ID             uint64 `json:"id"`
		Endpoint       string `json:"endpoint"`
		MSPID          string `json:"mspId"`
		Certificate    []byte `json:"certificate"`
		TLSCertificate []byte `json:"tlsCertificate"`
	} `json:"nodes"`
}

func (r *LedgerReader) rawBlock(ctx context.Context, n uint64) (*cb.Block, error) {
	raw, err := r.qscc.EvaluateWithContext(ctx, "GetBlockByNumber", client.WithArguments(channelName, strconv.FormatUint(n, 10)))
	if err != nil {
		return nil, err
	}
	b := &cb.Block{}
	if err = proto.Unmarshal(raw, b); err != nil {
		return nil, err
	}
	return b, nil
}
func (r *LedgerReader) Consensus(ctx context.Context) (*ConsensusConfig, *OrderingProof, error) {
	info, err := r.Info(ctx)
	if err != nil {
		return nil, nil, err
	}
	if info.Height == 0 {
		return nil, nil, errors.New("empty ledger")
	}
	tip, err := r.rawBlock(ctx, info.Height-1)
	if err != nil {
		return nil, nil, err
	}
	lastIndex, err := signedLastConfig(tip)
	if err != nil {
		return nil, nil, err
	}
	block := tip
	if lastIndex != tip.Header.Number {
		block, err = r.rawBlock(ctx, lastIndex)
		if err != nil {
			return nil, nil, err
		}
	}
	config, err := parseConsensusConfig(block, info.Height)
	if err != nil {
		return nil, nil, err
	}
	var proof *OrderingProof
	if config.Type == "mpbft" && tip.Header.Number >= config.FirstBlock {
		proof, err = verifyOrderingProof(tip, config)
		if err != nil {
			return nil, nil, err
		}
	}
	return config, proof, nil
}

func signedLastConfig(block *cb.Block) (uint64, error) {
	if block == nil || block.Header == nil || block.Metadata == nil || len(block.Metadata.Metadata) <= int(cb.BlockMetadataIndex_SIGNATURES) {
		return 0, errors.New("missing signed ordering metadata")
	}
	md := &cb.Metadata{}
	om := &cb.OrdererBlockMetadata{}
	if err := proto.Unmarshal(block.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES], md); err != nil {
		return 0, err
	}
	if err := proto.Unmarshal(md.Value, om); err != nil {
		return 0, err
	}
	if om.LastConfig == nil || om.LastConfig.Index > block.Header.Number {
		return 0, errors.New("invalid signed config pointer")
	}
	return om.LastConfig.Index, nil
}
func parseConsensusConfig(block *cb.Block, height uint64) (*ConsensusConfig, error) {
	if block == nil || block.Header == nil || block.Data == nil || len(block.Data.Data) != 1 {
		return nil, errors.New("invalid configuration block")
	}
	env := &cb.Envelope{}
	payload := &cb.Payload{}
	header := &cb.ChannelHeader{}
	ce := &cb.ConfigEnvelope{}
	if err := proto.Unmarshal(block.Data.Data[0], env); err != nil {
		return nil, err
	}
	if err := proto.Unmarshal(env.Payload, payload); err != nil {
		return nil, err
	}
	if payload.Header == nil {
		return nil, errors.New("missing config header")
	}
	if err := proto.Unmarshal(payload.Header.ChannelHeader, header); err != nil {
		return nil, err
	}
	if header.Type != int32(cb.HeaderType_CONFIG) || header.ChannelId != channelName {
		return nil, errors.New("unexpected config channel/type")
	}
	if err := proto.Unmarshal(payload.Data, ce); err != nil {
		return nil, err
	}
	if ce.Config == nil || ce.Config.ChannelGroup == nil {
		return nil, errors.New("missing channel config")
	}
	orderer := ce.Config.ChannelGroup.Groups["Orderer"]
	if orderer == nil || orderer.Values["ConsensusType"] == nil {
		return nil, errors.New("missing ordering configuration")
	}
	ct := &ab.ConsensusType{}
	if err := proto.Unmarshal(orderer.Values["ConsensusType"].Value, ct); err != nil {
		return nil, err
	}
	out := &ConsensusConfig{Channel: channelName, Type: ct.Type, State: ct.State.String(), Height: height, ConfigBlock: block.Header.Number}
	switch ct.Type {
	case "mpbft":
		var meta protocolMetadata
		if err := json.Unmarshal(ct.Metadata, &meta); err != nil {
			return nil, err
		}
		if meta.Version != 1 || meta.Protocol.Channel != channelName || len(meta.Nodes) != len(meta.Protocol.Members) || len(meta.Nodes) > 16 {
			return nil, errors.New("invalid native metadata")
		}
		if err := meta.Protocol.ValidateCrypto(); err != nil {
			return nil, err
		}
		seen := map[uint64]bool{}
		for _, node := range meta.Nodes {
			member, ok := meta.Protocol.Member(node.ID)
			if !ok || seen[node.ID] || node.MSPID != member.Organization {
				return nil, errors.New("invalid native identity roster")
			}
			seen[node.ID] = true
			out.Members = append(out.Members, ConsensusMember{ID: node.ID, Organization: node.MSPID, Endpoint: node.Endpoint, Certificate: node.Certificate, TLSCertificate: node.TLSCertificate})
		}
		out.Protocol = &meta.Protocol
		out.Epoch = meta.Protocol.Epoch
		out.FirstBlock = meta.Protocol.FirstSequence
		out.Groups = meta.Protocol.Partitions
		out.GroupInterval = meta.Protocol.GroupElectionInterval
		out.PrimaryInterval = meta.Protocol.PrimaryElectionInterval
		out.Quorum = meta.Protocol.Required()
		out.Faults = (len(out.Members) - 1) / 3
		out.ConfigHash = meta.Protocol.Hash()
	default:
		return nil, fmt.Errorf("unsupported consensus type %s", ct.Type)
	}
	return out, nil
}
func parseCertificate(raw []byte) (*x509.Certificate, error) {
	p, _ := pem.Decode(raw)
	if p == nil {
		return nil, errors.New("invalid PEM identity")
	}
	return x509.ParseCertificate(p.Bytes)
}
func verifyOrderingProof(block *cb.Block, config *ConsensusConfig) (*OrderingProof, error) {
	if config.Protocol == nil || block == nil || block.Header == nil || block.Data == nil || block.Metadata == nil || len(block.Metadata.Metadata) <= int(cb.BlockMetadataIndex_ORDERER) {
		return nil, errors.New("missing native ordering proof")
	}
	qc := &cb.Metadata{}
	if err := proto.Unmarshal(block.Metadata.Metadata[cb.BlockMetadataIndex_ORDERER], qc); err != nil {
		return nil, err
	}
	var cert protocol.Certificate
	if err := json.Unmarshal(qc.Value, &cert); err != nil {
		return nil, err
	}
	if cert.Sequence != block.Header.Number || cert.Phase != protocol.Commit {
		return nil, errors.New("ordering certificate round mismatch")
	}
	if err := protocol.VerifyCertificate(*config.Protocol, cert); err != nil {
		return nil, err
	}
	md := &cb.Metadata{}
	om := &cb.OrdererBlockMetadata{}
	cm := &cb.Metadata{}
	if err := proto.Unmarshal(block.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES], md); err != nil {
		return nil, err
	}
	if err := proto.Unmarshal(md.Value, om); err != nil {
		return nil, err
	}
	if err := proto.Unmarshal(om.ConsenterMetadata, cm); err != nil {
		return nil, err
	}
	var audit protocol.FabricAudit
	if err := json.Unmarshal(cm.Value, &audit); err != nil {
		return nil, err
	}
	if audit.Version != 1 {
		return nil, errors.New("unknown ordering audit version")
	}
	isConfig := false
	if len(block.Data.Data) == 1 {
		env := &cb.Envelope{}
		p := &cb.Payload{}
		h := &cb.ChannelHeader{}
		if proto.Unmarshal(block.Data.Data[0], env) == nil && proto.Unmarshal(env.Payload, p) == nil && p.Header != nil && proto.Unmarshal(p.Header.ChannelHeader, h) == nil {
			isConfig = h.Type == int32(cb.HeaderType_CONFIG)
		}
	}
	audit.Value.Data, _ = json.Marshal(protocol.FabricBatch{PreviousHash: block.Header.PreviousHash, Config: isConfig, Envelopes: block.Data.Data})
	value, err := json.Marshal(audit.Value)
	if err != nil {
		return nil, err
	}
	if protocol.Digest(value) != cert.Digest {
		return nil, errors.New("ordering proof does not bind block data")
	}
	dataHash := sha256.Sum256(bytes.Join(block.Data.Data, nil))
	if !bytes.Equal(dataHash[:], block.Header.DataHash) {
		return nil, errors.New("block data hash mismatch")
	}
	header, err := asn1.Marshal(struct {
		Number                 *big.Int
		PreviousHash, DataHash []byte
	}{new(big.Int).SetUint64(block.Header.Number), block.Header.PreviousHash, block.Header.DataHash})
	if err != nil {
		return nil, err
	}
	members := map[uint64]ConsensusMember{}
	for _, m := range config.Members {
		members[m.ID] = m
	}
	out := &OrderingProof{Number: block.Header.Number, Hash: calculateBlockHash(block.Header), View: cert.View, Quorum: config.Quorum, BLSBytes: len(cert.Aggregate)}
	for _, vote := range cert.Votes {
		member, ok := members[vote.Sender]
		if !ok || len(vote.FabricSignature) > 4096 {
			return nil, errors.New("unknown or oversized Fabric signer")
		}
		sig := &cb.MetadataSignature{}
		sh := &cb.SignatureHeader{}
		sid := &msppb.SerializedIdentity{}
		if err = proto.Unmarshal(vote.FabricSignature, sig); err != nil {
			return nil, err
		}
		if err = proto.Unmarshal(sig.SignatureHeader, sh); err != nil {
			return nil, err
		}
		if err = proto.Unmarshal(sh.Creator, sid); err != nil {
			return nil, err
		}
		actual, e := parseCertificate(sid.IdBytes)
		if e != nil {
			return nil, e
		}
		expected, e := parseCertificate(member.Certificate)
		if e != nil {
			return nil, e
		}
		if sid.Mspid != member.Organization || !bytes.Equal(actual.RawTBSCertificate, expected.RawTBSCertificate) {
			return nil, errors.New("Fabric signer is not the certified ordering node")
		}
		key, ok := actual.PublicKey.(*ecdsa.PublicKey)
		if !ok {
			return nil, errors.New("unsupported Fabric signer key")
		}
		message := append(append(append([]byte{}, md.Value...), sig.SignatureHeader...), header...)
		hash := sha256.Sum256(message)
		if !ecdsa.VerifyASN1(key, hash[:], sig.Signature) {
			return nil, errors.New("invalid Fabric block signature")
		}
		out.Voters = append(out.Voters, vote.Sender)
	}
	out.Verified = true
	return out, nil
}
