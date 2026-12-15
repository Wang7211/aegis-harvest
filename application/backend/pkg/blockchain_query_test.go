package pkg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/hyperledger/fabric-protos-go-apiv2/common"
	"github.com/hyperledger/fabric-protos-go-apiv2/msp"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"google.golang.org/protobuf/proto"
	"strings"
	"testing"
)

func encoded(v proto.Message) []byte {
	b, e := proto.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
func TestFabricHeaderHashUsesDER(t *testing.T) {
	der, _ := hex.DecodeString("300b0201010402010204020304")
	expected := sha256.Sum256(der)
	got := calculateBlockHash(&common.BlockHeader{Number: 1, PreviousHash: []byte{1, 2}, DataHash: []byte{3, 4}})
	if got != hex.EncodeToString(expected[:]) {
		t.Fatalf("not Fabric DER hash: %s", got)
	}
}
func TestPublicTransactionProjectionAndValidation(t *testing.T) {
	secret := "DO_NOT_EXPOSE_TEST_SIGNATURE_OR_MANIFEST"
	event := `{"id":"event-1","action":"anchor.update","org":"enterprise-A","actor":"PRIVATE_PERSON","data":{"id":"BID-1","root":"` + strings.Repeat("a", 64) + `","epoch":2,"count":3,"manifestCID":"bafy-manifest","owner":"enterprise-A","versionDigest":"digest","documents":["` + secret + `"]}}`
	args := [][]byte{[]byte("RecordWorkspaceEvent"), []byte(event), []byte(secret)}
	cap := &peer.ChaincodeActionPayload{ChaincodeProposalPayload: encoded(&peer.ChaincodeProposalPayload{Input: encoded(&peer.ChaincodeInvocationSpec{ChaincodeSpec: &peer.ChaincodeSpec{ChaincodeId: &peer.ChaincodeID{Name: "trace"}, Input: &peer.ChaincodeInput{Args: args}}})}), Action: &peer.ChaincodeEndorsedAction{Endorsements: []*peer.Endorsement{{Endorser: encoded(&msp.SerializedIdentity{Mspid: "Org2MSP", IdBytes: []byte(secret)})}}}}
	env := encoded(&common.Envelope{Payload: encoded(&common.Payload{Header: &common.Header{ChannelHeader: encoded(&common.ChannelHeader{Type: int32(common.HeaderType_ENDORSER_TRANSACTION), TxId: strings.Repeat("b", 64), ChannelId: "mychannel"})}, Data: encoded(&peer.Transaction{Actions: []*peer.TransactionAction{{Payload: encoded(cap)}}})})})
	for _, code := range []byte{byte(peer.TxValidationCode_VALID), byte(peer.TxValidationCode_MVCC_READ_CONFLICT)} {
		b := &common.Block{Header: &common.BlockHeader{Number: 7}, Data: &common.BlockData{Data: [][]byte{env}}, Metadata: &common.BlockMetadata{Metadata: [][]byte{nil, nil, nil, {code}}}}
		b.Metadata.Metadata[common.BlockMetadataIndex_TRANSACTIONS_FILTER] = []byte{code}
		out, e := parseBlock(b)
		if e != nil {
			t.Fatal(e)
		}
		tx := out.Transactions[0]
		if tx.Valid != (code == 0) || tx.Anchor == nil || tx.Anchor.Epoch != 2 || tx.Action != "anchor.update" || tx.Category != "anchoring" || tx.EndorserMSPs[0] != "Org2MSP" {
			t.Fatalf("projection mismatch: %+v", tx)
		}
		raw, _ := json.Marshal(out)
		if bytes.Contains(raw, []byte(secret)) || bytes.Contains(raw, []byte("PRIVATE_PERSON")) {
			t.Fatal("private argument leaked")
		}
		b.Metadata = nil
		unknown, e := parseBlock(b)
		if e != nil || unknown.Transactions[0].Validation != "UNKNOWN" || unknown.Transactions[0].Valid {
			t.Fatal("missing validation metadata must remain unknown")
		}
	}
	if _, e := parseBlock(&common.Block{}); e == nil {
		t.Fatal("malformed block accepted")
	}
}
