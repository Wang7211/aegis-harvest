package chaincode

import (
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"math/big"
	"strconv"
)

const quantityScale int64 = 1000000

type WorkspaceInput struct {
	BatchID  string  `json:"batchId"`
	Quantity float64 `json:"quantity"`
}
type WorkspaceAllocation struct {
	Used    int64 `json:"used"`
	Opening bool  `json:"opening"`
}

func recoverBatchQuantity(b *WorkspaceBatch) {
	if b.Quantity == 0 && len(b.Events) > 0 {
		var initial WorkspaceBatch
		if json.Unmarshal(b.Events[0].Data, &initial) == nil {
			b.Quantity = initial.Quantity
			b.Unit = initial.Unit
			b.MinTemp = initial.MinTemp
			b.MaxTemp = initial.MaxTemp
		}
	}
}

func quantityUnits(q float64) (int64, error) {
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(q, 'f', -1, 64))
	if !ok || r.Sign() < 0 || q > 1e9 {
		return 0, fmt.Errorf("quantity must be between 0 and 1000000000")
	}
	r.Mul(r, big.NewRat(quantityScale, 1))
	if !r.IsInt() {
		return 0, fmt.Errorf("quantity supports at most six decimal places")
	}
	return r.Num().Int64(), nil
}
func legacyAllocationFloor(ctx contractapi.TransactionContextInterface, id string) (int64, bool, error) {
	iterator, e := ctx.GetStub().GetStateByRange("ws:batch:", "ws:batch;")
	if e != nil {
		return 0, false, e
	}
	defer iterator.Close()
	var floor int64
	review := false
	for iterator.HasNext() {
		entry, e := iterator.Next()
		if e != nil {
			return 0, false, e
		}
		var child WorkspaceBatch
		if json.Unmarshal(entry.Value, &child) != nil {
			continue
		}
		recoverBatchQuantity(&child)
		for _, p := range child.Parents {
			if p == id && len(child.Inputs) == 0 {
				review = true
				if len(child.Parents) == 1 {
					q, e := quantityUnits(child.Quantity)
					if e != nil {
						return 0, false, e
					}
					floor += q
				}
				break
			}
		}
	}
	return floor, review, nil
}
func allocationState(ctx contractapi.TransactionContextInterface, b *WorkspaceBatch) (WorkspaceAllocation, bool, int64, error) {
	var a WorkspaceAllocation
	if e := wsRead(ctx, "allocation:"+b.ID, &a); e == nil {
		return a, false, 0, nil
	}
	if b.AccountingVersion > 0 {
		return a, false, 0, nil
	}
	floor, review, e := legacyAllocationFloor(ctx, b.ID)
	return a, review, floor, e
}
func attachAccounting(ctx contractapi.TransactionContextInterface, b *WorkspaceBatch) error {
	a, review, floor, e := allocationState(ctx, b)
	if e != nil {
		return e
	}
	total, e := quantityUnits(b.Quantity)
	if e != nil {
		return e
	}
	b.AllocatedQuantity = float64(a.Used) / float64(quantityScale)
	b.AvailableQuantity = float64(total-a.Used) / float64(quantityScale)
	b.LegacyMinimumUsed = float64(floor) / float64(quantityScale)
	b.AccountingStatus = "ready"
	if review {
		b.AccountingStatus = "review_required"
		b.AvailableQuantity = 0
	}
	return nil
}
func allocateBatchInputs(ctx contractapi.TransactionContextInterface, b *WorkspaceBatch) error {
	output, e := quantityUnits(b.Quantity)
	if e != nil || output <= 0 {
		return fmt.Errorf("positive output quantity with at most six decimal places required")
	}
	loss, e := quantityUnits(b.LossQuantity)
	if e != nil {
		return e
	}
	if len(b.Parents) == 0 {
		if len(b.Inputs) > 0 || loss != 0 {
			return fmt.Errorf("source batch cannot declare processing inputs or loss")
		}
		b.AccountingVersion = 1
		return nil
	}
	if len(b.Parents) > 5 || len(b.Inputs) != len(b.Parents) {
		return fmt.Errorf("each parent requires an explicit input quantity")
	}
	parents := map[string]bool{}
	for _, id := range b.Parents {
		if parents[id] {
			return fmt.Errorf("duplicate parent batch")
		}
		parents[id] = true
	}
	used := map[string]bool{}
	pending := map[string]WorkspaceAllocation{}
	var sum int64
	for _, input := range b.Inputs {
		if !parents[input.BatchID] || used[input.BatchID] {
			return fmt.Errorf("input quantities must match distinct parent batches")
		}
		used[input.BatchID] = true
		quantity, e := quantityUnits(input.Quantity)
		if e != nil || quantity <= 0 {
			return fmt.Errorf("positive input quantity required")
		}
		var parent WorkspaceBatch
		if e = wsRead(ctx, "batch:"+input.BatchID, &parent); e != nil {
			return e
		}
		if parent.Quantity == 0 && len(parent.Events) > 0 {
			var initial WorkspaceBatch
			if json.Unmarshal(parent.Events[0].Data, &initial) == nil {
				parent.Quantity = initial.Quantity
				parent.Unit = initial.Unit
			}
		}
		if parent.Unit != b.Unit {
			return fmt.Errorf("input and output units must match; convert units before submission")
		}
		a, review, _, e := allocationState(ctx, &parent)
		if e != nil {
			return e
		}
		if review {
			return fmt.Errorf("legacy parent requires reviewed opening allocation statement")
		}
		total, e := quantityUnits(parent.Quantity)
		if e != nil {
			return e
		}
		if quantity > total-a.Used {
			return fmt.Errorf("parent available quantity exceeded")
		}
		a.Used += quantity
		pending[parent.ID] = a
		sum += quantity
	}
	if output+loss != sum {
		return fmt.Errorf("input quantity must equal output quantity plus processing loss")
	}
	for _, input := range b.Inputs {
		if e = wsPut(ctx, "allocation:"+input.BatchID, pending[input.BatchID]); e != nil {
			return e
		}
	}
	b.InputQuantity = float64(sum) / float64(quantityScale)
	b.AccountingVersion = 1
	return nil
}
