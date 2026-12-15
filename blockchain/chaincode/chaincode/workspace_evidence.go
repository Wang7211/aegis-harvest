package chaincode

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
)

type WorkspaceEvidence struct {
	Anchor         string           `json:"anchor"`
	Fields         []string         `json:"fields"`
	Proof          []WorkspaceProof `json:"proof"`
	OwnerSignature string           `json:"ownerSignature"`
}

func stageEvidenceType(action string) string {
	return map[string]string{"process": "processing_record", "dispatch": "shipping_record", "receive": "handover_record", "sell": "sales_record"}[action]
}

func verifyWorkspaceEvidence(ctx contractapi.TransactionContextInterface, batch, org, typ string, evidence *WorkspaceEvidence) error {
	if evidence == nil || len(evidence.Fields) != 16 {
		return fmt.Errorf("anchored %s evidence required", typ)
	}
	f := evidence.Fields
	var anchor WorkspaceAnchor
	if e := wsRead(ctx, "anchor:"+evidence.Anchor, &anchor); e != nil {
		return e
	}
	if anchor.Owner != org || f[1] != batch || f[2] != typ || f[12] != anchor.ID {
		return fmt.Errorf("evidence batch, issuer or document type mismatch")
	}
	raw, _ := json.Marshal(f)
	root := wsHash(append([]byte("leaf:"), raw...))
	for _, step := range evidence.Proof {
		if step.Left {
			root = wsHash([]byte("node:" + step.Hash + root))
		} else {
			root = wsHash([]byte("node:" + root + step.Hash))
		}
	}
	if root != anchor.Root {
		return fmt.Errorf("evidence proof does not match current anchor")
	}
	var owner WorkspaceIdentity
	if e := wsRead(ctx, "identity:"+f[13], &owner); e != nil {
		return e
	}
	key, e := base64.StdEncoding.DecodeString(owner.PublicKey)
	if e != nil || len(key) != ed25519.PublicKeySize || owner.Org != org {
		return fmt.Errorf("evidence author must belong to its issuing enterprise")
	}
	sig, e := base64.StdEncoding.DecodeString(evidence.OwnerSignature)
	message := "DOC|" + f[0] + "|" + f[5] + "|" + f[8] + "|" + f[9] + "|" + f[15]
	if e != nil || wsHash(sig) != f[14] || !authorSignatureValid(ctx, &owner, &anchor, message, evidence.OwnerSignature) {
		return fmt.Errorf("invalid evidence owner signature")
	}
	return nil
}
