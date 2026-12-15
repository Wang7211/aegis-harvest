package chaincode

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"time"
)

type WorkspaceSigningKey struct {
	PublicKey string `json:"publicKey"`
	Since     string `json:"since"`
	Until     string `json:"until"`
}
type WorkspaceRecovery struct {
	ID               string `json:"id"`
	User             string `json:"user"`
	PublicKey        string `json:"publicKey"`
	WalletDigest     string `json:"walletDigest"`
	NewSignature     string `json:"newSignature"`
	ManagerApproved  bool   `json:"managerApproved"`
	PlatformApproved bool   `json:"platformApproved"`
	Status           string `json:"status"`
	Expires          string `json:"expires"`
}

func signingTimeValid(at, since, until string) bool {
	t, e := time.Parse(time.RFC3339Nano, at)
	if e != nil {
		return false
	}
	if since != "" {
		start, e := time.Parse(time.RFC3339Nano, since)
		if e != nil || t.Before(start) {
			return false
		}
	}
	if until != "" {
		end, e := time.Parse(time.RFC3339Nano, until)
		if e != nil || !t.Before(end) {
			return false
		}
	}
	return true
}
func txTime(ctx contractapi.TransactionContextInterface) string {
	ts, e := ctx.GetStub().GetTxTimestamp()
	if e != nil {
		return ""
	}
	return time.Unix(ts.Seconds, int64(ts.Nanos)).UTC().Format(time.RFC3339Nano)
}
func verifyKeyProof(public, message, signature string) bool {
	key, e := base64.StdEncoding.DecodeString(public)
	if e != nil || len(key) != ed25519.PublicKeySize {
		return false
	}
	sig, e := base64.StdEncoding.DecodeString(signature)
	return e == nil && ed25519.Verify(key, []byte(message), sig)
}
func knownSigningKey(identity *WorkspaceIdentity, public string) bool {
	if identity.PublicKey == public {
		return true
	}
	for _, key := range identity.PreviousKeys {
		if key.PublicKey == public {
			return true
		}
	}
	return false
}
func rotateWorkspaceKey(ctx contractapi.TransactionContextInterface, target *WorkspaceIdentity, public string) error {
	if knownSigningKey(target, public) {
		return fmt.Errorf("replacement signing key must be new")
	}
	now := txTime(ctx)
	until := target.KeyUntil
	if until == "" {
		until = now
	}
	target.PreviousKeys = append(target.PreviousKeys, WorkspaceSigningKey{PublicKey: target.PublicKey, Since: target.KeySince, Until: until})
	target.PublicKey = public
	target.KeySince = now
	target.KeyUntil = ""
	target.RecoveryID = ""
	return wsPut(ctx, "identity:"+target.ID, target)
}
func initialAnchorTime(ctx contractapi.TransactionContextInterface, a *WorkspaceAnchor) string {
	if a.OriginalAt != "" {
		return a.OriginalAt
	}
	iterator, e := ctx.GetStub().GetHistoryForKey("ws:anchor:" + a.ID)
	if e != nil {
		return ""
	}
	defer iterator.Close()
	for iterator.HasNext() {
		entry, e := iterator.Next()
		if e != nil {
			return ""
		}
		if !entry.IsDelete {
			return time.Unix(entry.Timestamp.Seconds, int64(entry.Timestamp.Nanos)).UTC().Format(time.RFC3339Nano)
		}
	}
	return ""
}
func authorSignatureValid(ctx contractapi.TransactionContextInterface, owner *WorkspaceIdentity, anchor *WorkspaceAnchor, message, signature string) bool {
	published := initialAnchorTime(ctx, anchor)
	if verifyKeyProof(owner.PublicKey, message, signature) && ((owner.KeySince == "" && owner.KeyUntil == "") || signingTimeValid(published, owner.KeySince, owner.KeyUntil)) {
		return true
	}
	for _, key := range owner.PreviousKeys {
		if signingTimeValid(published, key.Since, key.Until) && verifyKeyProof(key.PublicKey, message, signature) {
			return true
		}
	}
	return false
}
func (s *SmartContract) RequestWorkspaceRecovery(ctx contractapi.TransactionContextInterface, input string) error {
	if e := wsAdmin(ctx); e != nil {
		return e
	}
	var r WorkspaceRecovery
	if e := json.Unmarshal([]byte(input), &r); e != nil {
		return e
	}
	if r.ID == "" || len(r.ID) > 100 || len(r.WalletDigest) != 64 {
		return fmt.Errorf("valid recovery request required")
	}
	var old WorkspaceRecovery
	if wsRead(ctx, "recovery:"+r.ID, &old) == nil {
		if old.User == r.User && old.PublicKey == r.PublicKey && old.WalletDigest == r.WalletDigest {
			return nil
		}
		return fmt.Errorf("recovery request collision")
	}
	var target WorkspaceIdentity
	if e := wsRead(ctx, "identity:"+r.User, &target); e != nil {
		return e
	}
	if target.Kind == "platform" || (target.MemberStatus != "active" && !(target.MemberStatus == "" && (target.Active || target.RecoveryID != ""))) || !wsOrganizationValid(ctx, target.Org, target.Kind) {
		return fmt.Errorf("active enterprise identity required for dual-approval recovery")
	}
	if knownSigningKey(&target, r.PublicKey) || !verifyKeyProof(r.PublicKey, "RECOVER|"+r.ID+"|"+r.User+"|"+r.PublicKey+"|"+r.WalletDigest, r.NewSignature) {
		return fmt.Errorf("new-key possession proof required")
	}
	r.ManagerApproved = false
	r.PlatformApproved = false
	r.Status = "pending"
	now, e := time.Parse(time.RFC3339Nano, txTime(ctx))
	if e != nil {
		return e
	}
	r.Expires = now.Add(24 * time.Hour).UTC().Format(time.RFC3339Nano)
	target.Active = false
	target.MemberStatus = "active"
	target.RecoveryID = r.ID
	if target.KeyUntil == "" {
		target.KeyUntil = txTime(ctx)
	}
	if e = wsPut(ctx, "identity:"+target.ID, &target); e != nil {
		return e
	}
	if e = wsPut(ctx, "recovery:"+r.ID, r); e != nil {
		return e
	}
	return wsPut(ctx, "current-recovery:"+r.User, r.ID)
}
func (s *SmartContract) GetWorkspaceRecovery(ctx contractapi.TransactionContextInterface, id string) (string, error) {
	return wsJSON(ctx, "recovery:"+id)
}
func applyRecoveryApproval(ctx contractapi.TransactionContextInterface, signer *WorkspaceIdentity, requestID string) error {
	var r WorkspaceRecovery
	if e := wsRead(ctx, "recovery:"+requestID, &r); e != nil {
		return e
	}
	var current string
	if wsRead(ctx, "current-recovery:"+r.User, &current) != nil || current != r.ID || r.Status != "pending" || !signingTimeValid(txTime(ctx), "", r.Expires) {
		return fmt.Errorf("current unexpired recovery request required")
	}
	var target WorkspaceIdentity
	if e := wsRead(ctx, "identity:"+r.User, &target); e != nil {
		return e
	}
	if target.RecoveryID != r.ID || target.MemberStatus != "active" || !wsOrganizationValid(ctx, target.Org, target.Kind) || signer.ID == target.ID {
		return fmt.Errorf("active target and independent reviewer required")
	}
	if signer.Kind == "platform" {
		if r.PlatformApproved {
			return fmt.Errorf("platform already approved")
		}
		r.PlatformApproved = true
	} else {
		var org struct{ Owner string }
		if wsRead(ctx, "organization:"+target.Org, &org) != nil || signer.Org != target.Org || org.Owner != signer.ID {
			return fmt.Errorf("enterprise owner approval required")
		}
		if r.ManagerApproved {
			return fmt.Errorf("enterprise already approved")
		}
		r.ManagerApproved = true
	}
	if r.ManagerApproved && r.PlatformApproved {
		target.Active = true
		if e := rotateWorkspaceKey(ctx, &target, r.PublicKey); e != nil {
			return e
		}
		r.Status = "approved"
	}
	return wsPut(ctx, "recovery:"+r.ID, r)
}
