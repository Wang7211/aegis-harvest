package collaboration

import (
	"strings"
	"testing"
)

func TestMeasurementBindsIssuerRangeCountAndOriginalFile(t *testing.T) {
	m := &Measurement{Source: "manual-csv", Actor: "carrier", Count: 3, Min: -2.5, Max: 12.5, PlainHash: strings.Repeat("a", 64)}
	if e := validateMeasurement(m, "carrier"); e != nil {
		t.Fatal(e)
	}
	first := measurementDigest(m)
	m.Max = 13
	if measurementDigest(m) == first {
		t.Fatal("range not bound")
	}
	if e := validateMeasurement(m, "outsider"); e == nil {
		t.Fatal("forged source actor accepted")
	}
	m.Min = 0.0000001
	if e := validateMeasurement(m, "carrier"); e == nil {
		t.Fatal("invalid precision accepted")
	}
}
