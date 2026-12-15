package chaincode

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
)

func verifyEvidenceContext(evidence *WorkspaceEvidence, aad string) ([]string, error) {
	raw, e := base64.StdEncoding.DecodeString(aad)
	if e != nil || evidence == nil || len(evidence.Fields) != 16 || wsHash(raw) != evidence.Fields[8] {
		return nil, fmt.Errorf("evidence AAD commitment mismatch")
	}
	var context []string
	if json.Unmarshal(raw, &context) != nil || len(context) != 10 {
		return nil, fmt.Errorf("bound document context required")
	}
	f := evidence.Fields
	if context[0] != f[0] || context[1] != f[12] || context[2] != f[1] || context[3] != f[2] || context[4] != f[9] || context[6] != f[10] || context[7] != f[11] || context[8] != f[13] {
		return nil, fmt.Errorf("document context differs from evidence")
	}
	return context, nil
}
func applyTemperatureAlert(ctx contractapi.TransactionContextInterface, b *WorkspaceBatch, raw json.RawMessage) error {
	var in struct {
		Evidence      *WorkspaceEvidence `json:"evidence"`
		AAD           string             `json:"aad"`
		SummaryDigest string             `json:"summaryDigest"`
		OutOfRange    bool               `json:"outOfRange"`
	}
	if e := json.Unmarshal(raw, &in); e != nil {
		return e
	}
	if !in.OutOfRange || len(in.SummaryDigest) != 64 {
		return fmt.Errorf("backend-attested out-of-range summary required")
	}
	if e := verifyWorkspaceEvidence(ctx, b.ID, b.Participants["logistics"], "temperature_csv", in.Evidence); e != nil {
		return e
	}
	context, e := verifyEvidenceContext(in.Evidence, in.AAD)
	if e != nil {
		return e
	}
	if context[9] != in.SummaryDigest {
		return fmt.Errorf("temperature summary commitment mismatch")
	}
	if b.Status != "in_transit" && !(b.Status == "frozen" && b.BeforeFreeze == "in_transit") {
		return fmt.Errorf("temperature alert requires an in-transit batch")
	}
	if b.Status != "frozen" {
		b.BeforeFreeze = b.Status
		b.Status = "frozen"
	}
	if b.TemperatureCases == nil {
		b.TemperatureCases = map[string]bool{}
	}
	b.TemperatureCases["case_temp_"+in.Evidence.Fields[0]] = true
	b.ReviewedAfterFreeze = false
	return nil
}
