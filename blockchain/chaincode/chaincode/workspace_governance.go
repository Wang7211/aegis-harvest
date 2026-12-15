package chaincode

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
)

// One receipt fences a whole organization/member registry transition.
func (s *SmartContract) ApplyWorkspaceGovernance(ctx contractapi.TransactionContextInterface, input string) error {
	if e := wsAdmin(ctx); e != nil {
		return e
	}
	var in struct {
		OperationID  string            `json:"operationId"`
		Organization json.RawMessage   `json:"organization"`
		Identities   []json.RawMessage `json:"identities"`
	}
	if e := json.Unmarshal([]byte(input), &in); e != nil {
		return e
	}
	if in.OperationID == "" {
		return fmt.Errorf("operation id required")
	}
	sum := sha256.Sum256([]byte(input))
	digest := hex.EncodeToString(sum[:])
	var old string
	if wsRead(ctx, "governance:"+in.OperationID, &old) == nil {
		if old != digest {
			return fmt.Errorf("governance operation collision")
		}
		return nil
	}
	if len(in.Organization) > 0 && string(in.Organization) != "null" {
		if e := s.RegisterWorkspaceOrganization(ctx, string(in.Organization)); e != nil {
			return e
		}
	}
	for _, v := range in.Identities {
		if e := s.RegisterWorkspaceIdentity(ctx, string(v)); e != nil {
			return e
		}
	}
	return wsPut(ctx, "governance:"+in.OperationID, digest)
}
