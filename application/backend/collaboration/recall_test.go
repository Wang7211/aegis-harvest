package collaboration

import "testing"

func TestRecallAffectsAllDescendantsWithoutRewritingThem(t *testing.T) {
	st := NewState()
	st.Batches["root"] = &Batch{ID: "root", Status: "recalled"}
	st.Batches["middle"] = &Batch{ID: "middle", Parents: []string{"root"}, Status: "processed"}
	st.Batches["leaf"] = &Batch{ID: "leaf", Parents: []string{"middle"}, Status: "received", Revision: 9, Participants: map[string]string{"shop": "S"}}
	derived := effectiveBatch(st, st.Batches["leaf"])
	if derived.Status != "recalled" || derived.RecallSource != "root" || derived.Revision != 9 {
		t.Fatal("downstream recall missing")
	}
	if st.Batches["leaf"].Status != "received" || st.Batches["middle"].Status != "processed" {
		t.Fatal("recorded workflow overwritten")
	}
	if ValidateStage(derived, "shop", "S", "sell") == nil {
		t.Fatal("recalled descendant sale accepted")
	}
}
