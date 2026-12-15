package pkg

// Public projection only: no raw arguments, read/write sets or certificates.
import (
	"context"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-protos-go-apiv2/common"
	"github.com/hyperledger/fabric-protos-go-apiv2/msp"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"math/big"
	"strconv"
	"time"
)

const channelName = "mychannel"

type BlockchainInfo struct {
	Height            uint64 `json:"height"`
	CurrentBlockHash  string `json:"currentBlockHash"`
	PreviousBlockHash string `json:"previousBlockHash"`
}
type AnchorInfo struct {
	ID            string `json:"id"`
	Root          string `json:"root"`
	ManifestCID   string `json:"manifestCID"`
	VersionDigest string `json:"versionDigest"`
	Owner         string `json:"owner"`
	Epoch         int    `json:"epoch"`
	Count         int    `json:"count"`
}
type TxInfo struct {
	TxID         string      `json:"txId"`
	TxHash       string      `json:"txHash"`
	BlockNumber  uint64      `json:"blockNumber"`
	Index        int         `json:"index"`
	Type         string      `json:"type"`
	Timestamp    string      `json:"timestamp"`
	Validation   string      `json:"validation"`
	Valid        bool        `json:"valid"`
	Channel      string      `json:"channel"`
	SubmitterMSP string      `json:"submitterMSP,omitempty"`
	EndorserMSPs []string    `json:"endorserMSPs"`
	Chaincode    string      `json:"chaincode,omitempty"`
	Function     string      `json:"function,omitempty"`
	Action       string      `json:"action"`
	Category     string      `json:"category"`
	EventID      string      `json:"eventId,omitempty"`
	Organization string      `json:"organization,omitempty"`
	BatchID      string      `json:"batchId,omitempty"`
	Revision     int         `json:"revision,omitempty"`
	Derived      bool        `json:"derived,omitempty"`
	Anchor       *AnchorInfo `json:"anchor,omitempty"`
}
type BlockInfo struct {
	BlockNumber  uint64   `json:"blockNumber"`
	BlockHash    string   `json:"blockHash"`
	DataHash     string   `json:"dataHash"`
	PreviousHash string   `json:"previousHash"`
	TxCount      int      `json:"txCount"`
	ValidCount   int      `json:"validCount"`
	Timestamp    string   `json:"timestamp"` // First transaction proposal time.
	Transactions []TxInfo `json:"transactions"`
}
type LedgerReader struct {
	gw   *client.Gateway
	conn *grpc.ClientConn
	qscc *client.Contract
}

func OpenLedgerReader() (*LedgerReader, error) {
	conn, _, err := tryConnectToPeers()
	if err != nil {
		return nil, err
	}
	gw, err := client.Connect(newIdentity(), client.WithSign(newSign()), client.WithClientConnection(conn), client.WithEvaluateTimeout(12*time.Second))
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &LedgerReader{gw: gw, conn: conn, qscc: gw.GetNetwork(channelName).GetContract("qscc")}, nil
}
func (r *LedgerReader) Close() { r.gw.Close(); r.conn.Close() }
func (r *LedgerReader) Info(ctx context.Context) (*BlockchainInfo, error) {
	raw, err := r.qscc.EvaluateWithContext(ctx, "GetChainInfo", client.WithArguments(channelName))
	if err != nil {
		return nil, err
	}
	var v common.BlockchainInfo
	if err = proto.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return &BlockchainInfo{v.Height, fmt.Sprintf("%x", v.CurrentBlockHash), fmt.Sprintf("%x", v.PreviousBlockHash)}, nil
}
func (r *LedgerReader) Block(ctx context.Context, n uint64) (*BlockInfo, error) {
	raw, err := r.qscc.EvaluateWithContext(ctx, "GetBlockByNumber", client.WithArguments(channelName, strconv.FormatUint(n, 10)))
	if err != nil {
		return nil, err
	}
	var b common.Block
	if err = proto.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	return parseBlock(&b)
}
func (r *LedgerReader) Transaction(ctx context.Context, id string) (*TxInfo, error) {
	raw, err := r.qscc.EvaluateWithContext(ctx, "GetBlockByTxID", client.WithArguments(channelName, id))
	if err != nil {
		return nil, err
	}
	var b common.Block
	if err = proto.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	parsed, err := parseBlock(&b)
	if err != nil {
		return nil, err
	}
	for _, tx := range parsed.Transactions {
		if tx.TxID == id {
			return &tx, nil
		}
	}
	return nil, fmt.Errorf("transaction not found")
}
func calculateBlockHash(h *common.BlockHeader) string {
	// Match Fabric protoutil.BlockHeaderBytes (ASN.1 DER).
	raw, _ := asn1.Marshal(struct {
		Number                 *big.Int
		PreviousHash, DataHash []byte
	}{new(big.Int).SetUint64(h.Number), h.PreviousHash, h.DataHash})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func identityMSP(raw []byte) string {
	var id msp.SerializedIdentity
	if proto.Unmarshal(raw, &id) != nil {
		return ""
	}
	return id.Mspid
}
func category(action string) string {
	switch action {
	case "batch.create", "batch.balance.open":
		return "supply"
	case "inspect.pass", "inspect.fail", "inspect.repass", "inspect.refail":
		return "quality"
	case "process":
		return "processing"
	case "dispatch", "temperature.alert":
		return "logistics"
	case "receive", "sell":
		return "sales"
	case "anchor.publish", "anchor.update":
		return "anchoring"
	case "freeze", "release", "recall", "case.review":
		return "exception"
	}
	return "governance"
}
func parseBlock(b *common.Block) (*BlockInfo, error) {
	if b.Header == nil || b.Data == nil {
		return nil, fmt.Errorf("incomplete block")
	}
	out := &BlockInfo{BlockNumber: b.Header.Number, BlockHash: calculateBlockHash(b.Header), DataHash: fmt.Sprintf("%x", b.Header.DataHash), PreviousHash: fmt.Sprintf("%x", b.Header.PreviousHash), TxCount: len(b.Data.Data), Transactions: []TxInfo{}}
	var flags []byte
	if b.Metadata != nil && len(b.Metadata.Metadata) > int(common.BlockMetadataIndex_TRANSACTIONS_FILTER) {
		flags = b.Metadata.Metadata[common.BlockMetadataIndex_TRANSACTIONS_FILTER]
	}
	for index, raw := range b.Data.Data {
		var env common.Envelope
		var payload common.Payload
		var header common.ChannelHeader
		if proto.Unmarshal(raw, &env) != nil || proto.Unmarshal(env.Payload, &payload) != nil || payload.Header == nil || proto.Unmarshal(payload.Header.ChannelHeader, &header) != nil {
			return nil, fmt.Errorf("malformed transaction at block %d index %d", b.Header.Number, index)
		}
		t := TxInfo{TxID: header.TxId, TxHash: fmt.Sprintf("%x", sha256.Sum256(raw)), BlockNumber: b.Header.Number, Index: index, Type: common.HeaderType_name[header.Type], Channel: header.ChannelId, Validation: "UNKNOWN", Action: "system", Category: "governance", EndorserMSPs: []string{}}
		if header.Timestamp != nil {
			t.Timestamp = header.Timestamp.AsTime().UTC().Format(time.RFC3339Nano)
		}
		if index < len(flags) {
			if name, ok := peer.TxValidationCode_name[int32(flags[index])]; ok {
				t.Validation = name
			}
			t.Valid = flags[index] == byte(peer.TxValidationCode_VALID)
		}
		var signature common.SignatureHeader
		if proto.Unmarshal(payload.Header.SignatureHeader, &signature) == nil {
			t.SubmitterMSP = identityMSP(signature.Creator)
		}
		if header.Type == int32(common.HeaderType_ENDORSER_TRANSACTION) {
			decodeBusiness(&t, payload.Data)
		}
		if t.Valid {
			out.ValidCount++
		}
		if index == 0 {
			out.Timestamp = t.Timestamp
		}
		out.Transactions = append(out.Transactions, t)
	}
	return out, nil
}
func decodeBusiness(t *TxInfo, raw []byte) {
	var tx peer.Transaction
	if proto.Unmarshal(raw, &tx) != nil || len(tx.Actions) == 0 {
		return
	}
	var cap peer.ChaincodeActionPayload
	if proto.Unmarshal(tx.Actions[0].Payload, &cap) != nil {
		return
	}
	var proposal peer.ChaincodeProposalPayload
	if proto.Unmarshal(cap.ChaincodeProposalPayload, &proposal) != nil {
		return
	}
	var spec peer.ChaincodeInvocationSpec
	if proto.Unmarshal(proposal.Input, &spec) != nil || spec.ChaincodeSpec == nil {
		return
	}
	cs := spec.ChaincodeSpec
	if cs.ChaincodeId != nil {
		t.Chaincode = cs.ChaincodeId.Name
	}
	if cs.Input == nil || len(cs.Input.Args) == 0 {
		return
	}
	t.Function = string(cs.Input.Args[0])
	t.Action = t.Function
	if cap.Action != nil {
		seen := map[string]bool{}
		for _, e := range cap.Action.Endorsements {
			m := identityMSP(e.Endorser)
			if m != "" && !seen[m] {
				seen[m] = true
				t.EndorserMSPs = append(t.EndorserMSPs, m)
			}
		}
	}
	if t.Chaincode != "trace" {
		return
	}
	switch t.Function {
	case "RecordWorkspaceEvent":
		if len(cs.Input.Args) < 2 {
			return
		}
		var ev struct {
			ID       string          `json:"id"`
			Action   string          `json:"action"`
			Org      string          `json:"org"`
			BatchID  string          `json:"batchId"`
			Revision int             `json:"revision"`
			Data     json.RawMessage `json:"data"`
		}
		if json.Unmarshal(cs.Input.Args[1], &ev) != nil {
			return
		}
		t.Action = ev.Action
		t.EventID = ev.ID
		t.Organization = ev.Org
		t.BatchID = ev.BatchID
		t.Revision = ev.Revision
		if ev.Action == "batch.create" {
			var batch struct {
				Parents []string `json:"parents"`
			}
			if json.Unmarshal(ev.Data, &batch) == nil {
				t.Derived = len(batch.Parents) > 0
			}
		}
		if ev.Action == "anchor.publish" || ev.Action == "anchor.update" {
			var a AnchorInfo
			if json.Unmarshal(ev.Data, &a) == nil {
				t.Anchor = &a
			}
		}
	case "RegisterWorkspaceOrganization":
		t.Action = "organization.register"
	case "RegisterWorkspaceIdentity":
		t.Action = "identity.register"
	case "InitializeWorkspace":
		t.Action = "workspace.initialize"
	}
	t.Category = category(t.Action)
	if t.Derived {
		t.Category = "processing"
	}
}
