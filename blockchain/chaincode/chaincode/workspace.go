package chaincode

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"strconv"
	"time"
)

type WorkspaceIdentity struct {
	KeySince     string                `json:"keySince,omitempty"`
	KeyUntil     string                `json:"keyUntil,omitempty"`
	RecoveryID   string                `json:"recoveryId,omitempty"`
	MemberStatus string                `json:"memberStatus,omitempty"`
	PreviousKeys []WorkspaceSigningKey `json:"previousKeys,omitempty"`
	ID           string                `json:"id"`
	Org          string                `json:"org"`
	MSP          string                `json:"msp"`
	Kind         string                `json:"kind"`
	PublicKey    string                `json:"publicKey"`
	Active       bool                  `json:"active"`
}
type WorkspaceBatch struct {
	ReviewedAfterFreeze bool              `json:"reviewedAfterFreeze"`
	LastReviewDocument  string            `json:"lastReviewDocument,omitempty"`
	TemperatureCases    map[string]bool   `json:"temperatureCases,omitempty"`
	Inputs              []WorkspaceInput  `json:"inputs,omitempty"`
	LossQuantity        float64           `json:"lossQuantity"`
	InputQuantity       float64           `json:"inputQuantity"`
	AllocatedQuantity   float64           `json:"allocatedQuantity"`
	AvailableQuantity   float64           `json:"availableQuantity"`
	LegacyMinimumUsed   float64           `json:"legacyMinimumUsed"`
	AccountingVersion   int               `json:"accountingVersion"`
	AccountingStatus    string            `json:"accountingStatus"`
	Evidence            map[string]string `json:"evidence,omitempty"`
	RecallSource        string            `json:"recallSource,omitempty"`
	ID                  string            `json:"id"`
	Title               string            `json:"title"`
	Origin              string            `json:"origin"`
	Quantity            float64           `json:"quantity"`
	Unit                string            `json:"unit"`
	MinTemp             float64           `json:"minTemp"`
	MaxTemp             float64           `json:"maxTemp"`
	Owner               string            `json:"owner"`
	Participants        map[string]string `json:"participants"`
	Parents             []string          `json:"parents"`
	Status              string            `json:"status"`
	BeforeFreeze        string            `json:"beforeFreeze"`
	Revision            int               `json:"revision"`
	Events              []WorkspaceEvent  `json:"events"`
	LastReport          string            `json:"lastReport"`
	ReportVersion       int               `json:"reportVersion"`
}
type WorkspaceAnchor struct {
	OriginalAt    string `json:"originalAt,omitempty"`
	ID            string `json:"id"`
	Root          string `json:"root"`
	ManifestCID   string `json:"manifestCID"`
	VersionDigest string `json:"versionDigest"`
	Owner         string `json:"owner"`
	Epoch         int    `json:"epoch"`
	Count         int    `json:"count"`
	TxID          string `json:"txId"`
}
type WorkspaceProof struct {
	Hash string `json:"hash"`
	Left bool   `json:"left"`
}
type WorkspaceEvent struct {
	ID       string          `json:"id"`
	Action   string          `json:"action"`
	Actor    string          `json:"actor"`
	Org      string          `json:"org"`
	BatchID  string          `json:"batchId"`
	Revision int             `json:"revision"`
	Data     json.RawMessage `json:"data"`
	Time     string          `json:"time"`
}

func wsRead(ctx contractapi.TransactionContextInterface, key string, out interface{}) error {
	b, e := ctx.GetStub().GetState("ws:" + key)
	if e != nil {
		return e
	}
	if b == nil {
		return fmt.Errorf("record not found: %s", key)
	}
	return json.Unmarshal(b, out)
}
func wsPut(ctx contractapi.TransactionContextInterface, key string, v interface{}) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return ctx.GetStub().PutState("ws:"+key, b)
}
func wsAdmin(ctx contractapi.TransactionContextInterface) error {
	id, e := ctx.GetClientIdentity().GetID()
	if e != nil {
		return e
	}
	var admin string
	if e = wsRead(ctx, "admin", &admin); e != nil {
		return e
	}
	if id != admin {
		return fmt.Errorf("platform operator identity required")
	}
	return nil
}
func (s *SmartContract) InitializeWorkspace(ctx contractapi.TransactionContextInterface) error {
	m, e := ctx.GetClientIdentity().GetMSPID()
	if e != nil || m != "Org1MSP" {
		return fmt.Errorf("Org1 operator required")
	}
	id, e := ctx.GetClientIdentity().GetID()
	if e != nil {
		return e
	}
	var old string
	if wsRead(ctx, "admin", &old) == nil {
		if old != id {
			return fmt.Errorf("already initialized by another operator")
		}
		return nil
	}
	return wsPut(ctx, "admin", id)
}
func (s *SmartContract) RegisterWorkspaceIdentity(ctx contractapi.TransactionContextInterface, input string) error {
	if e := wsAdmin(ctx); e != nil {
		return e
	}
	var v WorkspaceIdentity
	if e := json.Unmarshal([]byte(input), &v); e != nil {
		return e
	}
	key, e := base64.StdEncoding.DecodeString(v.PublicKey)
	if e != nil || len(key) != ed25519.PublicKeySize || v.ID == "" {
		return fmt.Errorf("valid user signing key required")
	}
	var old WorkspaceIdentity
	if wsRead(ctx, "identity:"+v.ID, &old) == nil {
		if old.PublicKey != v.PublicKey {
			return fmt.Errorf("signing key replacement requires a separate recovery procedure")
		}
		v.KeySince = old.KeySince
		v.PreviousKeys = old.PreviousKeys
		v.KeyUntil = old.KeyUntil
		v.RecoveryID = old.RecoveryID
		if v.RecoveryID != "" {
			v.Active = false
		}
	}
	return wsPut(ctx, "identity:"+v.ID, v)
}
func wsJSON(ctx contractapi.TransactionContextInterface, key string) (string, error) {
	b, e := ctx.GetStub().GetState("ws:" + key)
	if e != nil {
		return "", e
	}
	if b == nil {
		return "", fmt.Errorf("record not found")
	}
	return string(b), nil
}
func (s *SmartContract) GetWorkspaceIdentity(ctx contractapi.TransactionContextInterface, id string) (string, error) {
	return wsJSON(ctx, "identity:"+id)
}
func (s *SmartContract) GetWorkspaceBatch(ctx contractapi.TransactionContextInterface, id string) (string, error) {
	var b WorkspaceBatch
	if e := wsRead(ctx, "batch:"+id, &b); e != nil {
		return "", e
	}
	if b.Status != "recalled" {
		source, e := wsRecallSource(ctx, &b)
		if e != nil {
			return "", e
		}
		if source != "" {
			b.Status = "recalled"
			b.RecallSource = source
		}
	}
	if b.Quantity == 0 && len(b.Events) > 0 {
		var initial WorkspaceBatch
		if json.Unmarshal(b.Events[0].Data, &initial) == nil {
			b.Quantity = initial.Quantity
			b.Unit = initial.Unit
			b.MinTemp = initial.MinTemp
			b.MaxTemp = initial.MaxTemp
		}
	}
	if e := attachAccounting(ctx, &b); e != nil {
		return "", e
	}
	raw, e := json.Marshal(b)
	return string(raw), e
}
func (s *SmartContract) GetWorkspaceAnchor(ctx contractapi.TransactionContextInterface, id string) (string, error) {
	var a WorkspaceAnchor
	if e := wsRead(ctx, "anchor:"+id, &a); e != nil {
		return "", e
	}
	a.OriginalAt = initialAnchorTime(ctx, &a)
	raw, e := json.Marshal(a)
	return string(raw), e
}
func (s *SmartContract) RegisterWorkspaceOrganization(ctx contractapi.TransactionContextInterface, input string) error {
	if e := wsAdmin(ctx); e != nil {
		return e
	}
	var o struct{ ID, Kind, Status, ValidUntil, Owner string }
	if e := json.Unmarshal([]byte(input), &o); e != nil {
		return e
	}
	kinds := map[string]bool{"farmer": true, "quality": true, "factory": true, "logistics": true, "shop": true}
	if o.ID == "" || !kinds[o.Kind] || (o.Status != "approved" && o.Status != "suspended" && o.Status != "exited") {
		return fmt.Errorf("approved enterprise required")
	}
	return wsPut(ctx, "organization:"+o.ID, o)
}
func wsOrganizationValid(ctx contractapi.TransactionContextInterface, org, kind string) bool {
	var o struct{ ID, Kind, Status, ValidUntil string }
	if wsRead(ctx, "organization:"+org, &o) != nil || o.Status != "approved" || o.Kind != kind {
		return false
	}
	if o.ValidUntil == "" {
		return true
	}
	expiry, e := time.Parse(time.RFC3339, o.ValidUntil+"T23:59:59+08:00")
	ts, err := ctx.GetStub().GetTxTimestamp()
	return e == nil && err == nil && time.Unix(ts.Seconds, 0).Before(expiry)
}
func (s *SmartContract) GetWorkspaceReceipt(ctx contractapi.TransactionContextInterface, id string) (string, error) {
	var v string
	e := wsRead(ctx, "receipt:"+id, &v)
	return v, e
}
func wsHash(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func (s *SmartContract) RecordWorkspaceEvent(ctx contractapi.TransactionContextInterface, payload, signature string) (string, error) {
	if len(payload) > 128*1024 {
		return "", fmt.Errorf("event too large")
	}
	var ev WorkspaceEvent
	if e := json.Unmarshal([]byte(payload), &ev); e != nil {
		return "", e
	}
	if ev.ID == "" || len(ev.ID) > 100 {
		return "", fmt.Errorf("event ID required")
	}
	var signer WorkspaceIdentity
	if e := wsRead(ctx, "identity:"+ev.Actor, &signer); e != nil {
		return "", e
	}
	if !signer.Active || signer.Org != ev.Org {
		return "", fmt.Errorf("inactive or mismatched enterprise identity")
	}
	if signer.Kind != "revocation" && signer.Kind != "platform" && signer.Kind != "exception" && !wsOrganizationValid(ctx, signer.Org, signer.Kind) {
		return "", fmt.Errorf("enterprise credential is not currently valid")
	}
	if signer.Kind == "revocation" && ev.Action != "anchor.update" {
		return "", fmt.Errorf("revocation service can only advance existing anchors")
	}
	if signer.Kind == "exception" && ev.Action != "temperature.alert" {
		return "", fmt.Errorf("exception service can only record bound temperature alerts")
	}
	m, e := ctx.GetClientIdentity().GetMSPID()
	if e != nil || m != signer.MSP {
		return "", fmt.Errorf("transaction MSP does not match business signer")
	}
	pub, e := base64.StdEncoding.DecodeString(signer.PublicKey)
	if e != nil {
		return "", e
	}
	sig, e := base64.StdEncoding.DecodeString(signature)
	if e != nil || !ed25519.Verify(pub, []byte(payload), sig) {
		return "", fmt.Errorf("invalid business signature")
	}
	var prior string
	if wsRead(ctx, "receipt:"+ev.ID, &prior) == nil {
		var digest string
		if wsRead(ctx, "digest:"+ev.ID, &digest) != nil || digest != wsHash([]byte(payload)) {
			return "", fmt.Errorf("event ID reused with different content")
		}
		return prior, nil
	}
	switch ev.Action {
	case "identity.rotate":
		var rotation struct{ PublicKey, WalletDigest, NewSignature string }
		if e = json.Unmarshal(ev.Data, &rotation); e != nil {
			return "", e
		}
		if len(rotation.WalletDigest) != 64 || !verifyKeyProof(rotation.PublicKey, "ROTATE|"+signer.ID+"|"+rotation.PublicKey+"|"+rotation.WalletDigest, rotation.NewSignature) {
			return "", fmt.Errorf("new signing-key proof required")
		}
		if e = rotateWorkspaceKey(ctx, &signer, rotation.PublicKey); e != nil {
			return "", e
		}
	case "identity.recover.approve":
		var approval struct{ RequestID string }
		if e = json.Unmarshal(ev.Data, &approval); e != nil {
			return "", e
		}
		if e = applyRecoveryApproval(ctx, &signer, approval.RequestID); e != nil {
			return "", e
		}
	case "batch.create":
		var b WorkspaceBatch
		if e = json.Unmarshal(ev.Data, &b); e != nil {
			return "", e
		}
		if b.ID != ev.BatchID || b.Owner != ev.Org || b.Title == "" || len(b.Participants) != 5 {
			return "", fmt.Errorf("invalid batch participants")
		}
		for _, role := range []string{"farmer", "quality", "factory", "logistics", "shop"} {
			if !wsOrganizationValid(ctx, b.Participants[role], role) {
				return "", fmt.Errorf("approved enterprise required for each participant")
			}
		}
		if b.Participants[signer.Kind] != ev.Org {
			return "", fmt.Errorf("creator must be the assigned producer")
		}
		var exists WorkspaceBatch
		if wsRead(ctx, "batch:"+b.ID, &exists) == nil {
			return "", fmt.Errorf("batch already exists")
		}
		if signer.Kind != "farmer" && signer.Kind != "factory" {
			return "", fmt.Errorf("producer role required")
		}
		if signer.Kind == "factory" && len(b.Parents) == 0 {
			return "", fmt.Errorf("derived batch requires parent batches")
		}
		for _, id := range b.Parents {
			var p WorkspaceBatch
			if e = wsRead(ctx, "batch:"+id, &p); e != nil {
				return "", e
			}
			if p.Status == "recalled" || p.Status == "frozen" || p.Participants[signer.Kind] != ev.Org {
				return "", fmt.Errorf("parent batch is unavailable or unrelated")
			}
		}
		b.Status = "pending_inspection"
		b.RecallSource = ""
		if source, e := wsRecallSource(ctx, &b); e != nil || source != "" {
			return "", fmt.Errorf("parent batch is affected by recall or exceeds the ancestry limit")
		}
		b.Revision = 1
		b.Status = "pending_inspection"
		b.AccountingVersion = 0
		if e = allocateBatchInputs(ctx, &b); e != nil {
			return "", e
		}
		b.Events = []WorkspaceEvent{ev}
		if e = wsPut(ctx, "batch:"+b.ID, b); e != nil {
			return "", e
		}
	case "batch.balance.open":
		if signer.Kind != "platform" {
			return "", fmt.Errorf("platform reviewer required")
		}
		if e = wsAdmin(ctx); e != nil {
			return "", e
		}
		var input struct {
			BatchID      string             `json:"batchId"`
			UsedQuantity float64            `json:"usedQuantity"`
			Evidence     *WorkspaceEvidence `json:"evidence"`
			ReasonDigest string             `json:"reasonDigest"`
		}
		if e = json.Unmarshal(ev.Data, &input); e != nil {
			return "", e
		}
		var b WorkspaceBatch
		if e = wsRead(ctx, "batch:"+input.BatchID, &b); e != nil {
			return "", e
		}
		var existing WorkspaceAllocation
		if wsRead(ctx, "allocation:"+b.ID, &existing) == nil {
			return "", fmt.Errorf("opening allocation already recorded")
		}
		floor, review, e := legacyAllocationFloor(ctx, b.ID)
		recoverBatchQuantity(&b)
		if e != nil {
			return "", e
		}
		if !review {
			return "", fmt.Errorf("no legacy allocation review required")
		}
		used, e := quantityUnits(input.UsedQuantity)
		if e != nil {
			return "", e
		}
		total, e := quantityUnits(b.Quantity)
		if e != nil || used < floor || used > total {
			return "", fmt.Errorf("opening quantity must cover known legacy usage and stay within batch total")
		}
		if len(input.ReasonDigest) != 64 {
			return "", fmt.Errorf("review reason required")
		}
		if e = verifyWorkspaceEvidence(ctx, b.ID, b.Owner, "allocation_statement", input.Evidence); e != nil {
			return "", e
		}
		if e = wsPut(ctx, "allocation:"+b.ID, WorkspaceAllocation{Used: used, Opening: true}); e != nil {
			return "", e
		}
	case "anchor.publish", "anchor.update":
		var a WorkspaceAnchor
		if e = json.Unmarshal(ev.Data, &a); e != nil {
			return "", e
		}
		if (a.Owner != ev.Org && signer.Kind != "revocation") || a.Count < 1 || a.Count > 100 || len(a.Root) != 64 || len(a.VersionDigest) != 64 || len(a.ManifestCID) < 10 {
			return "", fmt.Errorf("invalid anchor")
		}
		var old WorkspaceAnchor
		oldErr := wsRead(ctx, "anchor:"+a.ID, &old)
		if ev.Action == "anchor.publish" {
			if oldErr == nil || a.Epoch != 1 {
				return "", fmt.Errorf("anchor already exists or invalid initial epoch")
			}
		} else if oldErr != nil || (old.Owner != ev.Org && signer.Kind != "revocation") || a.Owner != old.Owner || a.Epoch != old.Epoch+1 {
			return "", fmt.Errorf("anchor version must advance by one")
		}
		a.TxID = ctx.GetStub().GetTxID()
		if ev.Action == "anchor.publish" {
			a.OriginalAt = txTime(ctx)
		} else {
			a.OriginalAt = initialAnchorTime(ctx, &old)
		}
		if oldErr == nil {
			if e = wsPut(ctx, fmt.Sprintf("anchor-version:%s:%d", a.ID, old.Epoch), old); e != nil {
				return "", e
			}
		}
		if e = wsPut(ctx, fmt.Sprintf("anchor-version:%s:%d", a.ID, a.Epoch), a); e != nil {
			return "", e
		}
		if e = wsPut(ctx, "anchor:"+a.ID, a); e != nil {
			return "", e
		}
	default:
		var b WorkspaceBatch
		if e = wsRead(ctx, "batch:"+ev.BatchID, &b); e != nil {
			return "", e
		}
		if ev.Revision != b.Revision && !(signer.Kind == "exception" && ev.Action == "temperature.alert" && ev.Revision == 0) {
			return "", fmt.Errorf("batch has changed; refresh before submitting")
		}
		if source, e := wsRecallSource(ctx, &b); e != nil {
			return "", e
		} else if source != "" && source != b.ID && ev.Action != "case.review" {
			return "", fmt.Errorf("batch is affected by upstream recall: %s", source)
		}
		var d struct {
			Evidence             *WorkspaceEvidence `json:"evidence"`
			ReportAnchor         string             `json:"reportAnchor"`
			ReportFields         []string           `json:"reportFields"`
			ReportProof          []WorkspaceProof   `json:"reportProof"`
			ReportOwnerSignature string             `json:"reportOwnerSignature"`
			ReviewDocumentID     string             `json:"reviewDocumentId"`
		}
		if e = json.Unmarshal(ev.Data, &d); e != nil {
			return "", e
		}
		assigned := b.Participants[signer.Kind] == ev.Org
		if typ := stageEvidenceType(ev.Action); typ != "" {
			if e = verifyWorkspaceEvidence(ctx, b.ID, ev.Org, typ, d.Evidence); e != nil {
				return "", e
			}
			if b.Evidence == nil {
				b.Evidence = map[string]string{}
			}
			b.Evidence[ev.Action] = d.Evidence.Fields[0]
		}
		switch ev.Action {
		case "temperature.alert":
			if signer.Kind != "exception" {
				return "", fmt.Errorf("restricted exception service required")
			}
			if e = applyTemperatureAlert(ctx, &b, ev.Data); e != nil {
				return "", e
			}
		case "case.review":
			if !assigned || signer.Kind != "quality" {
				return "", fmt.Errorf("assigned inspection reviewer required")
			}
			var review struct {
				CaseID           string             `json:"caseId"`
				Evidence         *WorkspaceEvidence `json:"evidence"`
				AAD              string             `json:"aad"`
				ResolutionDigest string             `json:"resolutionDigest"`
			}
			if e = json.Unmarshal(ev.Data, &review); e != nil {
				return "", e
			}
			if review.CaseID == "" || len(review.ResolutionDigest) != 64 {
				return "", fmt.Errorf("case and review conclusion required")
			}
			if e = verifyWorkspaceEvidence(ctx, b.ID, ev.Org, "review_report", review.Evidence); e != nil {
				return "", e
			}
			context, e := verifyEvidenceContext(review.Evidence, review.AAD)
			if e != nil {
				return "", e
			}
			binding, _ := json.Marshal([]string{"case", review.CaseID, b.ID})
			if context[9] != wsHash(binding) {
				return "", fmt.Errorf("review report belongs to another case")
			}
			var prior string
			if wsRead(ctx, "case-review:"+review.CaseID, &prior) == nil {
				return "", fmt.Errorf("case already reviewed")
			}
			if e = wsPut(ctx, "case-review:"+review.CaseID, ev.ID); e != nil {
				return "", e
			}
			if b.TemperatureCases != nil {
				delete(b.TemperatureCases, review.CaseID)
			}
			if b.Status == "frozen" {
				b.ReviewedAfterFreeze = true
				b.LastReviewDocument = review.Evidence.Fields[0]
			}
		case "inspect.pass", "inspect.fail", "inspect.repass", "inspect.refail":
			if !assigned || signer.Kind != "quality" || (b.Status != "pending_inspection" && b.Status != "inspection_failed") {
				return "", fmt.Errorf("assigned inspection organization and inspection state required")
			}
			if e = verifyWorkspaceEvidence(ctx, b.ID, ev.Org, "inspection_report", &WorkspaceEvidence{Anchor: d.ReportAnchor, Fields: d.ReportFields, Proof: d.ReportProof, OwnerSignature: d.ReportOwnerSignature}); e != nil {
				return "", e
			}

			reportVersion, parseErr := strconv.Atoi(d.ReportFields[10])
			if parseErr != nil || reportVersion < 1 {
				return "", fmt.Errorf("valid report version required")
			}
			isReview := ev.Action == "inspect.repass" || ev.Action == "inspect.refail"
			if (b.Status == "inspection_failed") != isReview {
				return "", fmt.Errorf("failed inspection requires an explicit reinspection")
			}
			if isReview && (d.ReportFields[0] == b.LastReport || d.ReportFields[11] != b.LastReport || reportVersion <= b.ReportVersion) {
				return "", fmt.Errorf("reinspection requires a newer report linked to the previous report")
			}
			b.LastReport = d.ReportFields[0]
			b.ReportVersion = reportVersion
			b.Status = "inspection_passed"
			if ev.Action == "inspect.fail" || ev.Action == "inspect.refail" {
				b.Status = "inspection_failed"
			}
		case "process":
			if !assigned || signer.Kind != "factory" || b.Status != "inspection_passed" {
				return "", fmt.Errorf("assigned factory and passed inspection required")
			}
			b.Status = "processed"
		case "dispatch":
			if !assigned || signer.Kind != "logistics" || b.Status != "processed" {
				return "", fmt.Errorf("assigned logistics and processed batch required")
			}
			b.Status = "in_transit"
		case "receive":
			if !assigned || signer.Kind != "shop" || b.Status != "in_transit" {
				return "", fmt.Errorf("assigned receiver and in-transit batch required")
			}
			b.Status = "received"
		case "sell":
			return "", fmt.Errorf("separate sale action retired; receive completes sales acceptance")
		case "freeze":
			if !assigned || (signer.Kind != "quality" && signer.Kind != "logistics" && signer.Kind != "farmer" && signer.Kind != "factory") || b.Status == "recalled" || b.Status == "frozen" {
				return "", fmt.Errorf("assigned responsible party required")
			}
			b.BeforeFreeze = b.Status
			b.Status = "frozen"
			b.ReviewedAfterFreeze = false
		case "release":
			if !b.ReviewedAfterFreeze || d.ReviewDocumentID == "" || d.ReviewDocumentID != b.LastReviewDocument {
				return "", fmt.Errorf("new anchored review after freeze required")
			}
			if len(b.TemperatureCases) > 0 {
				return "", fmt.Errorf("anchored review required for every temperature exception")
			}
			if !assigned || signer.Kind != "quality" || b.Status != "frozen" {
				return "", fmt.Errorf("inspection review required")
			}
			b.Status = b.BeforeFreeze
			b.BeforeFreeze = ""
		case "recall":
			if !assigned || (signer.Kind != "quality" && signer.Kind != "farmer" && signer.Kind != "factory") {
				return "", fmt.Errorf("assigned quality organization or producer required")
			}
			b.Status = "recalled"
		default:
			return "", fmt.Errorf("unknown business action")
		}
		b.Revision++
		b.Events = append(b.Events, ev)
		if e = wsPut(ctx, "batch:"+b.ID, b); e != nil {
			return "", e
		}
	}
	txid := ctx.GetStub().GetTxID()
	if e = wsPut(ctx, "receipt:"+ev.ID, txid); e != nil {
		return "", e
	}
	if e = wsPut(ctx, "digest:"+ev.ID, wsHash([]byte(payload))); e != nil {
		return "", e
	}
	ctx.GetStub().SetEvent("WorkspaceCommitted", []byte(ev.ID))
	return txid, nil
}
