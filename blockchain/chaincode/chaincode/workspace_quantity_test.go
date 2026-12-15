package chaincode

import (
	"encoding/json"
	"github.com/hyperledger/fabric-chaincode-go/shimtest"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"testing"
)

func TestAllocationBalancesAndProtectsParentAvailability(t *testing.T) {
	cc, e := contractapi.NewChaincode(&SmartContract{})
	if e != nil {
		t.Fatal(e)
	}
	stub := shimtest.NewMockStub("quantity", cc)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	stub.MockTransactionStart("allocation")
	defer stub.MockTransactionEnd("allocation")
	parent := WorkspaceBatch{ID: "P", Quantity: 100, Unit: "kg", AccountingVersion: 1}
	wsPut(ctx, "batch:P", parent)
	child := WorkspaceBatch{ID: "C1", Quantity: 55, LossQuantity: 5, Unit: "kg", Parents: []string{"P"}, Inputs: []WorkspaceInput{{"P", 60}}}
	if e = allocateBatchInputs(ctx, &child); e != nil {
		t.Fatal(e)
	}
	child.ID = "C2"
	if e = allocateBatchInputs(ctx, &child); e == nil {
		t.Fatal("parent quantity overspent")
	}
	child.Quantity = 35
	child.Inputs[0].Quantity = 40
	if e = allocateBatchInputs(ctx, &child); e != nil {
		t.Fatal(e)
	}
	if e = attachAccounting(ctx, &parent); e != nil || parent.AvailableQuantity != 0 || parent.AllocatedQuantity != 100 {
		t.Fatal("allocation balance incorrect", e, parent)
	}
	legacy := WorkspaceBatch{ID: "old", Quantity: 100, Unit: "kg"}
	wsPut(ctx, "batch:old", legacy)
	raw, _ := json.Marshal(WorkspaceBatch{ID: "old-child", Quantity: 30, Parents: []string{"old"}})
	stub.PutState("ws:batch:old-child", raw)
	child.Inputs = []WorkspaceInput{{"old", 10}}
	child.Parents = []string{"old"}
	child.Quantity = 10
	child.LossQuantity = 0
	if e = allocateBatchInputs(ctx, &child); e == nil {
		t.Fatal("legacy unreviewed allocation accepted")
	}
	floor, review, e := legacyAllocationFloor(ctx, "old")
	if e != nil || !review || floor != 30*quantityScale {
		t.Fatal("legacy minimum quantity lost", e)
	}
	if _, e = quantityUnits(0.0000001); e == nil {
		t.Fatal("excess decimal precision accepted")
	}
}
