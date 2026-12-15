package mpbft

import (
	"bytes"
	"encoding/json"
	protocol "github.com/fabrictrace/mpbft"
	"testing"
)

func TestMaximumConfigurationNewViewFitsWireFrame(t *testing.T) {
	// Worst-case sixteen-member proof, even though normal new-view emission
	// needs only eleven records. Include maximum admitted Fabric signatures.
	data, _ := json.Marshal(batch{PreviousHash: bytes.Repeat([]byte{1}, 32), Config: true, Envelopes: [][]byte{bytes.Repeat([]byte{2}, maxConfigBytes)}})
	commit := protocol.Certificate{Phase: protocol.Commit, Sequence: 1, Digest: string(bytes.Repeat([]byte{'a'}, 64)), Aggregate: bytes.Repeat([]byte{3}, 48)}
	prepare := protocol.Certificate{Phase: protocol.Prepare, Sequence: 1, Digest: commit.Digest, Aggregate: bytes.Repeat([]byte{4}, 48)}
	for i := uint64(1); i <= 16; i++ {
		v := protocol.Vote{ConfigHash: commit.Digest, Channel: "mychannel", Epoch: 1, Sequence: 1, Digest: commit.Digest, Sender: i, Signature: bytes.Repeat([]byte{5}, 64), BLSShare: bytes.Repeat([]byte{6}, 48), GroupShare: bytes.Repeat([]byte{7}, 48), FabricSignature: bytes.Repeat([]byte{8}, 4096)}
		commit.Votes = append(commit.Votes, v)
		v.FabricSignature = nil
		prepare.Votes = append(prepare.Votes, v)
	}
	value, _ := json.Marshal(protocol.Value{Data: data, Previous: &commit, PreviousPrepare: &prepare, PreviousTransactions: 1})
	msg := protocol.Message{Kind: "g_preprepare", Value: value, Signature: bytes.Repeat([]byte{9}, 64)}
	for i := uint64(1); i <= 16; i++ {
		msg.NewView = append(msg.NewView, protocol.ViewChangeRecord{ConfigHash: commit.Digest, Sequence: 2, View: 1, Sender: i, Prepared: &prepare, PreparedValue: value, Signature: bytes.Repeat([]byte{10}, 64)})
	}
	frame, err := json.Marshal(packet{Channel: "mychannel", Message: &msg})
	if err != nil {
		t.Fatal(err)
	}
	if len(frame) >= 16<<20 {
		t.Fatalf("configuration recovery proof exceeds HTTP frame: %d", len(frame))
	}
	t.Logf("maximum configuration new-view frame: %d bytes", len(frame))
}
