package collaboration

import "errors"

type DocumentEvidence struct {
	Anchor         string      `json:"anchor"`
	Fields         []string    `json:"fields"`
	Proof          []ProofStep `json:"proof"`
	OwnerSignature string      `json:"ownerSignature"`
}

func evidenceType(action string) string {
	return map[string]string{"process": "processing_record", "dispatch": "shipping_record", "receive": "handover_record", "sell": "sales_record"}[action]
}
func selectEvidence(st *State, batch, org, typ, documentID string) (*DocumentEvidence, error) {
	d := st.Documents[documentID]
	if d == nil || d.BatchID != batch || d.Org != org || d.Type != typ || d.State != "anchored" || len(d.Fields) != 16 {
		return nil, errors.New("本环节必须选择由本企业签发、属于当前批次的已锚定凭证")
	}
	return &DocumentEvidence{Anchor: d.AnchorID, Fields: d.Fields, Proof: d.Proof, OwnerSignature: d.OwnerSignature}, nil
}
