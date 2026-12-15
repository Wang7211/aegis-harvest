package collaboration

import "testing"

func TestStageEvidenceRequiresSameBatchIssuerTypeAndAnchor(t *testing.T) {
	st := NewState()
	d := &Document{ID: "D", BatchID: "B", Org: "P", Type: "processing_record", State: "anchored", Fields: make([]string, 16)}
	st.Documents[d.ID] = d
	if _, e := selectEvidence(st, "B", "P", "processing_record", "D"); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct{ batch, org, typ, id string }{{"OTHER", "P", "processing_record", "D"}, {"B", "OTHER", "processing_record", "D"}, {"B", "P", "shipping_record", "D"}, {"B", "P", "processing_record", "missing"}} {
		if _, e := selectEvidence(st, test.batch, test.org, test.typ, test.id); e == nil {
			t.Fatal("invalid evidence accepted", test)
		}
	}
	d.State = "stored"
	if _, e := selectEvidence(st, "B", "P", "processing_record", "D"); e == nil {
		t.Fatal("unpublished evidence accepted")
	}
}
