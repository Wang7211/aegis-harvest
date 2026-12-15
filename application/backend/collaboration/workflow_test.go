package collaboration

import "testing"

func TestWorkflowRejectsUnrelatedAndPrematureOperations(t *testing.T) {
	b := &Batch{Participants: map[string]string{"farmer": "f", "quality": "q", "factory": "p", "logistics": "l", "shop": "s"}, Status: "pending_inspection"}
	if ValidateStage(b, "quality", "outsider", "inspect.pass") == nil {
		t.Fatal("another inspector gained access")
	}
	if ValidateStage(b, "factory", "p", "process") == nil {
		t.Fatal("processing skipped inspection")
	}
	b.Status = "inspection_failed"
	if ValidateStage(b, "factory", "p", "process") == nil {
		t.Fatal("failed report accepted")
	}
	if e := ValidateStage(b, "quality", "q", "inspect.repass"); e != nil {
		t.Fatal(e)
	}
	b.Status = "inspection_passed"
	if e := ValidateStage(b, "factory", "p", "process"); e != nil {
		t.Fatal(e)
	}
	b.Status = "frozen"
	if ValidateStage(b, "shop", "s", "sell") == nil {
		t.Fatal("frozen lot sold")
	}
	if ValidateStage(b, "logistics", "l", "release") == nil {
		t.Fatal("carrier bypassed review")
	}
}
