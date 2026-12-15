// Local, offline channel configuration preparation. This command never submits
// a transaction or signs a channel administration update.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	msppb "github.com/hyperledger/fabric-protos-go/msp"
	ab "github.com/hyperledger/fabric-protos-go/orderer"
	"github.com/hyperledger/fabric/internal/configtxlator/update"
	native "github.com/hyperledger/fabric/orderer/consensus/mpbft"
	"github.com/hyperledger/fabric/protoutil"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func load(path string) []byte { b, err := os.ReadFile(path); must(err); return b }
func certs(path string) [][]byte {
	entries, err := os.ReadDir(path)
	must(err)
	out := [][]byte{}
	for _, e := range entries {
		if !e.IsDir() {
			out = append(out, load(filepath.Join(path, e.Name())))
		}
	}
	return out
}
func reset(g *cb.ConfigGroup) {
	g.Version = 0
	for _, v := range g.Values {
		v.Version = 0
	}
	for _, p := range g.Policies {
		p.Version = 0
	}
	for _, child := range g.Groups {
		reset(child)
	}
}
func endpoints(config *cb.Config, m native.Metadata, preserveExistingPorts bool) {
	addresses := []string{}
	for _, n := range m.Nodes {
		host, _, err := net.SplitHostPort(n.Endpoint)
		must(err)
		port := "7050"
		if preserveExistingPorts && n.ID == 2 {
			port = "7052"
		}
		if preserveExistingPorts && n.ID == 3 {
			port = "7054"
		}
		addresses = append(addresses, net.JoinHostPort(host, port))
	}
	if v := config.ChannelGroup.Values["OrdererAddresses"]; v != nil {
		v.Value = protoutil.MarshalOrPanic(&cb.OrdererAddresses{Addresses: addresses})
	}
	orderer := config.ChannelGroup.Groups["Orderer"]
	for _, g := range orderer.Groups {
		if v := g.Values["Endpoints"]; v != nil {
			v.Value = protoutil.MarshalOrPanic(&cb.OrdererAddresses{Addresses: addresses})
		}
	}
	orderer.Policies["BlockValidation"] = &cb.ConfigPolicy{ModPolicy: "Admins", Policy: native.BlockValidationPolicy(m)}
}
func main() {
	mode := flag.String("mode", "", "genesis, maintenance, normal, tick, config, header, or audit")
	input := flag.String("block", "", "source config block protobuf")
	meta := flag.String("metadata", "", "public MP-PBFT metadata JSON")
	mspDir := flag.String("orderer-msp", "", "replacement orderer organization MSP directory (genesis only)")
	output := flag.String("out", "", "new output file")
	flag.Parse()
	if *input == "" || (*output == "" && *mode != "audit" && *mode != "header" && *mode != "config") {
		must(fmt.Errorf("-block and -out are required"))
	}
	if _, err := os.Stat(*output); err == nil {
		must(fmt.Errorf("output already exists: %s", *output))
	}
	block := &cb.Block{}
	must(proto.Unmarshal(load(*input), block))
	if *mode == "header" {
		if block.Header == nil || block.Data == nil {
			must(fmt.Errorf("incomplete block"))
		}
		b, err := json.Marshal(map[string]interface{}{"number": block.Header.Number, "hash": hex.EncodeToString(protoutil.BlockHeaderHash(block.Header)), "transactions": len(block.Data.Data)})
		must(err)
		fmt.Println(string(b))
		return
	}
	if *mode == "audit" {
		raw := load(*meta)
		must(native.ValidateMetadata(raw))
		var m native.Metadata
		must(json.Unmarshal(raw, &m))
		report, err := native.AuditBlock(block, m)
		must(err)
		b, err := json.MarshalIndent(report, "", "  ")
		must(err)
		fmt.Println(string(b))
		return
	}
	envelope, err := protoutil.ExtractEnvelope(block, 0)
	must(err)
	ce := &cb.ConfigEnvelope{}
	header, err := protoutil.UnmarshalEnvelopeOfType(envelope, cb.HeaderType_CONFIG, ce)
	must(err)
	if ce.Config == nil || ce.Config.ChannelGroup == nil || ce.Config.ChannelGroup.Groups["Orderer"] == nil {
		must(fmt.Errorf("source is not a channel config block"))
	}
	previous := proto.Clone(ce.Config).(*cb.Config)
	next := proto.Clone(previous).(*cb.Config)
	orderer := next.ChannelGroup.Groups["Orderer"]
	ct := &ab.ConsensusType{}
	must(proto.Unmarshal(orderer.Values["ConsensusType"].Value, ct))
	channel := header.ChannelId
	if *mode == "config" {
		info := map[string]interface{}{"channel": channel, "configBlock": block.Header.Number, "type": ct.Type, "state": ct.State.String()}
		if ct.Type == "mpbft" {
			var m native.Metadata
			must(json.Unmarshal(ct.Metadata, &m))
			must(native.ValidateMetadata(ct.Metadata))
			info["nodes"] = len(m.Nodes)
			info["groups"] = m.Protocol.Groups
			info["quorum"] = m.Protocol.Required()
			info["firstBlock"] = m.Protocol.FirstSequence
			info["configHash"] = m.Protocol.Hash()
		}
		b, err := json.Marshal(info)
		must(err)
		fmt.Println(string(b))
		return
	}
	switch *mode {
	case "genesis":
		raw := load(*meta)
		must(native.ValidateMetadata(raw))
		var m native.Metadata
		must(json.Unmarshal(raw, &m))
		if *mode == "genesis" {
			channel = m.Protocol.Channel
			ct.State = ab.ConsensusType_STATE_NORMAL
			if m.Protocol.FirstSequence != 1 {
				must(fmt.Errorf("genesis activation must be block 1"))
			}
		}
		ct.Type = "mpbft"
		ct.Metadata = raw
		endpoints(next, m, false)
		if *mspDir != "" {
			if *mode != "genesis" {
				must(fmt.Errorf("MSP replacement is allowed only for an isolated genesis"))
			}
			for _, g := range orderer.Groups {
				mspValue := g.Values["MSP"]
				mc := &msppb.MSPConfig{}
				must(proto.Unmarshal(mspValue.Value, mc))
				fm := &msppb.FabricMSPConfig{}
				must(proto.Unmarshal(mc.Config, fm))
				fm.RootCerts = certs(filepath.Join(*mspDir, "cacerts"))
				fm.TlsRootCerts = certs(filepath.Join(*mspDir, "tlscacerts"))
				fm.Admins = certs(filepath.Join(*mspDir, "admincerts"))
				fm.IntermediateCerts = nil
				fm.TlsIntermediateCerts = nil
				fm.RevocationList = nil
				if len(fm.RootCerts) != 1 {
					must(fmt.Errorf("expected one root CA"))
				}
				if fm.FabricNodeOus != nil {
					for _, ou := range []*msppb.FabricOUIdentifier{fm.FabricNodeOus.ClientOuIdentifier, fm.FabricNodeOus.PeerOuIdentifier, fm.FabricNodeOus.AdminOuIdentifier, fm.FabricNodeOus.OrdererOuIdentifier} {
						if ou != nil {
							ou.Certificate = fm.RootCerts[0]
						}
					}
				}
				mc.Config = protoutil.MarshalOrPanic(fm)
				mspValue.Value = protoutil.MarshalOrPanic(mc)
			}
		}
	case "maintenance":
		if ct.State != ab.ConsensusType_STATE_NORMAL {
			must(fmt.Errorf("channel is already in maintenance"))
		}
		ct.State = ab.ConsensusType_STATE_MAINTENANCE
	case "normal":
		if ct.Type != "mpbft" || ct.State != ab.ConsensusType_STATE_MAINTENANCE {
			must(fmt.Errorf("expected native MP-PBFT maintenance config"))
		}
		ct.State = ab.ConsensusType_STATE_NORMAL
	case "tick":
		if ct.Type != "mpbft" {
			must(fmt.Errorf("test update requires MP-PBFT"))
		}
		timeout := &ab.BatchTimeout{}
		must(proto.Unmarshal(orderer.Values["BatchTimeout"].Value, timeout))
		if timeout.Timeout == "1s" {
			timeout.Timeout = "2s"
		} else {
			timeout.Timeout = "1s"
		}
		orderer.Values["BatchTimeout"].Value = protoutil.MarshalOrPanic(timeout)
	default:
		must(fmt.Errorf("unknown -mode"))
	}
	orderer.Values["ConsensusType"].Value = protoutil.MarshalOrPanic(ct)
	var result []byte
	if *mode == "genesis" {
		reset(next.ChannelGroup)
		next.Sequence = 0
		env := &cb.Envelope{Payload: protoutil.MarshalOrPanic(&cb.Payload{Header: &cb.Header{ChannelHeader: protoutil.MarshalOrPanic(&cb.ChannelHeader{Type: int32(cb.HeaderType_CONFIG), ChannelId: channel})}, Data: protoutil.MarshalOrPanic(&cb.ConfigEnvelope{Config: next})})}
		genesis := protoutil.NewBlock(0, nil)
		genesis.Data = &cb.BlockData{Data: [][]byte{protoutil.MarshalOrPanic(env)}}
		genesis.Header.DataHash = protoutil.BlockDataHash(genesis.Data)
		genesis.Metadata.Metadata[cb.BlockMetadataIndex_LAST_CONFIG] = protoutil.MarshalOrPanic(&cb.Metadata{Value: protoutil.MarshalOrPanic(&cb.LastConfig{Index: 0})})
		genesis.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES] = protoutil.MarshalOrPanic(&cb.Metadata{Value: protoutil.MarshalOrPanic(&cb.OrdererBlockMetadata{LastConfig: &cb.LastConfig{Index: 0}})})
		result = protoutil.MarshalOrPanic(genesis)
	} else {
		change, err := update.Compute(previous, next)
		must(err)
		change.ChannelId = channel
		result = protoutil.MarshalOrPanic(&cb.Envelope{Payload: protoutil.MarshalOrPanic(&cb.Payload{Header: &cb.Header{ChannelHeader: protoutil.MarshalOrPanic(&cb.ChannelHeader{Type: int32(cb.HeaderType_CONFIG_UPDATE), ChannelId: channel})}, Data: protoutil.MarshalOrPanic(&cb.ConfigUpdateEnvelope{ConfigUpdate: protoutil.MarshalOrPanic(change)})})})
	}
	must(os.WriteFile(*output, result, 0600))
	fmt.Printf("Prepared %s for channel %s: %s (%d bytes); no transaction submitted\n", *mode, channel, *output, len(result))
}
