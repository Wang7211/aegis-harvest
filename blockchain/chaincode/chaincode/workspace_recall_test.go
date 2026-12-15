package chaincode

import (
	"encoding/json"
	"github.com/hyperledger/fabric-chaincode-go/shimtest"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"testing"
)

func TestRecallQueryAndImmutableAnchorVersions(t *testing.T) {
	cc, e := contractapi.NewChaincode(&SmartContract{})
	if e != nil {
		t.Fatal(e)
	}
	stub := shimtest.NewMockStub("recall", cc)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	stub.MockTransactionStart("seed")
	defer stub.MockTransactionEnd("seed")
	for _, b := range []WorkspaceBatch{{ID: "root", Status: "recalled"}, {ID: "middle", Parents: []string{"root"}, Status: "processed"}, {ID: "leaf", Parents: []string{"middle"}, Status: "received", Revision: 9}} {
		if e := wsPut(ctx, "batch:"+b.ID, b); e != nil {
			t.Fatal(e)
		}
	}
	s := new(SmartContract)
	raw, e := s.GetWorkspaceBatch(ctx, "leaf")
	if e != nil {
		t.Fatal(e)
	}
	var result WorkspaceBatch
	json.Unmarshal([]byte(raw), &result)
	if result.Status != "recalled" || result.RecallSource != "root" || result.Revision != 9 {
		t.Fatal("missing inherited recall", raw)
	}
	var original WorkspaceBatch
	wsRead(ctx, "batch:leaf", &original)
	if original.Status != "received" {
		t.Fatal("query rewrote recorded state")
	}
	old := WorkspaceAnchor{ID: "A", Epoch: 1, Root: "old-root"}
	current := WorkspaceAnchor{ID: "A", Epoch: 2, Root: "new-root"}
	wsPut(ctx, "anchor-version:A:1", old)
	wsPut(ctx, "anchor:A", current)
	raw, e = s.GetWorkspaceAnchorVersion(ctx, "A", "1")
	if e != nil {
		t.Fatal(e)
	}
	var historical WorkspaceAnchor
	json.Unmarshal([]byte(raw), &historical)
	if historical.Root != "old-root" {
		t.Fatal("historical root lost")
	}
}
