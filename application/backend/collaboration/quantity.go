package collaboration

import (
	"errors"
	"math/big"
	"strconv"
	"strings"
)

const quantityScale int64 = 1000000

type BatchInput struct {
	BatchID  string  `json:"batchId"`
	Quantity float64 `json:"quantity"`
}

func localAccounting(st *State, b *Batch) *Batch {
	copy := *b
	if b.AccountingVersion > 0 || b.AccountingStatus == "ready" {
		return &copy
	}
	copy.AccountingStatus = "ready"
	copy.LegacyMinimumUsed = 0
	copy.AvailableQuantity = b.Quantity - b.AllocatedQuantity
	for _, child := range st.Batches {
		if len(child.Inputs) > 0 {
			continue
		}
		for _, p := range child.Parents {
			if p == b.ID {
				copy.AccountingStatus = "review_required"
				copy.AvailableQuantity = 0
				if len(child.Parents) == 1 {
					copy.LegacyMinimumUsed += child.Quantity
				}
				break
			}
		}
	}
	return &copy
}
func terminalAllocationError(message string) bool {
	for _, text := range []string{"available quantity exceeded", "input quantity must equal", "legacy parent requires", "opening allocation already", "opening quantity must", "evidence batch, issuer", "evidence proof does not", "anchored processing_record evidence required", "anchored shipping_record evidence required", "anchored handover_record evidence required", "anchored sales_record evidence required"} {
		if strings.Contains(message, text) {
			return true
		}
	}
	return false
}

func quantityUnits(q float64) (int64, error) {
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(q, 'f', -1, 64))
	if !ok || r.Sign() < 0 || q > 1e9 {
		return 0, errors.New("数量须在 0 至 1000000000 之间")
	}
	r.Mul(r, big.NewRat(quantityScale, 1))
	if !r.IsInt() {
		return 0, errors.New("数量最多保留六位小数")
	}
	return r.Num().Int64(), nil
}
func validateInputs(st *State, quantity, loss float64, unit string, parents []string, inputs []BatchInput) error {
	out, e := quantityUnits(quantity)
	if e != nil || out <= 0 {
		return errors.New("产出数量须大于零，最多保留六位小数")
	}
	waste, e := quantityUnits(loss)
	if e != nil {
		return e
	}
	if len(parents) == 0 {
		if len(inputs) > 0 || waste != 0 {
			return errors.New("来源批次无需填写加工投入或损耗")
		}
		return nil
	}
	if len(parents) != len(inputs) {
		return errors.New("请逐一填写上游批次的投入数量")
	}
	ids := map[string]bool{}
	for _, id := range parents {
		if ids[id] {
			return errors.New("不能重复选择上游批次")
		}
		ids[id] = true
	}
	used := map[string]bool{}
	var sum int64
	for _, v := range inputs {
		if !ids[v.BatchID] || used[v.BatchID] {
			return errors.New("投入明细必须与上游批次逐一对应")
		}
		used[v.BatchID] = true
		p := st.Batches[v.BatchID]
		if p != nil {
			p = localAccounting(st, p)
		}
		if p == nil || p.Unit != unit {
			return errors.New("投入与产出单位必须一致，请先统一计量单位")
		}
		if p.AccountingStatus == "review_required" {
			return errors.New("历史用量需提交期初台账并经平台核对")
		}
		q, e := quantityUnits(v.Quantity)
		if e != nil || q <= 0 {
			return errors.New("投入数量须大于零，最多保留六位小数")
		}
		total, _ := quantityUnits(p.Quantity)
		allocated, _ := quantityUnits(p.AllocatedQuantity)
		if q > total-allocated {
			return errors.New("投入数量超过上游批次可用数量")
		}
		sum += q
	}
	if out+waste != sum {
		return errors.New("投入总量必须等于产出数量加加工损耗")
	}
	return nil
}
