package collaboration

import "testing"

func TestQuantityPrecisionAndMassBalance(t *testing.T) {
	st := NewState()
	st.Batches["A"] = &Batch{ID: "A", Quantity: 0.3, Unit: "kg", AccountingVersion: 1, AvailableQuantity: 0.3}
	if e := validateInputs(st, 0.2, 0.1, "kg", []string{"A"}, []BatchInput{{"A", 0.3}}); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		out, loss, input float64
		unit             string
	}{{0.3, 0.1, 0.3, "kg"}, {0.4, 0, 0.4, "kg"}, {0.1, 0.2, 0.3, "g"}, {0.0000001, 0, 0.0000001, "kg"}} {
		if e := validateInputs(st, test.out, test.loss, test.unit, []string{"A"}, []BatchInput{{"A", test.input}}); e == nil {
			t.Fatal("invalid quantity accepted", test)
		}
	}
	st.Batches["legacy"] = &Batch{ID: "legacy", Quantity: 100, Unit: "kg"}
	st.Batches["old-child"] = &Batch{ID: "old-child", Quantity: 20, Parents: []string{"legacy"}}
	if e := validateInputs(st, 10, 0, "kg", []string{"legacy"}, []BatchInput{{"legacy", 10}}); e == nil {
		t.Fatal("legacy usage silently treated as zero")
	}
}
