package chaincode

import (
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"strconv"
)

// A single recall transaction affects every descendant at read/validation time.
// It cannot partially update a subset of downstream lots, and does not rewrite
// their recorded workflow history. New batches may reference existing parents
// only; the bounded graph traversal also limits transaction read sets.
func wsRecallSource(ctx contractapi.TransactionContextInterface, b *WorkspaceBatch) (string, error) {
	queue := []WorkspaceBatch{*b}
	seen := map[string]bool{}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current.ID] {
			continue
		}
		seen[current.ID] = true
		if len(seen) > 256 {
			return "", fmt.Errorf("batch ancestry exceeds 256 records")
		}
		if current.Status == "recalled" {
			return current.ID, nil
		}
		for _, id := range current.Parents {
			var parent WorkspaceBatch
			if e := wsRead(ctx, "batch:"+id, &parent); e != nil {
				return "", e
			}
			queue = append(queue, parent)
		}
	}
	return "", nil
}

func (s *SmartContract) GetWorkspaceAnchorVersion(ctx contractapi.TransactionContextInterface, id, epoch string) (string, error) {
	version, e := strconv.Atoi(epoch)
	if e != nil || version < 1 {
		return "", fmt.Errorf("positive anchor epoch required")
	}
	key := fmt.Sprintf("anchor-version:%s:%d", id, version)
	if raw, e := wsJSON(ctx, key); e == nil {
		return raw, nil
	}
	// Pre-upgrade anchors are recoverable from Fabric's immutable key history.
	iterator, e := ctx.GetStub().GetHistoryForKey("ws:anchor:" + id)
	if e != nil {
		return "", e
	}
	defer iterator.Close()
	for iterator.HasNext() {
		entry, e := iterator.Next()
		if e != nil {
			return "", e
		}
		if entry.IsDelete {
			continue
		}
		var a WorkspaceAnchor
		if json.Unmarshal(entry.Value, &a) == nil && a.Epoch == version {
			return string(entry.Value), nil
		}
	}
	return "", fmt.Errorf("anchor version not found")
}
