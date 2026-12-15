package collaboration

import (
	"errors"
	"net"
	"net/url"
	"testing"
)

func TestJobFailureClassification(t *testing.T) {
	if permanentJobError(&url.Error{Op: "Post", URL: "http://authority/rotate", Err: &net.DNSError{Name: "authority", IsNotFound: true}}) {
		t.Fatal("temporary container DNS outage classified as business validation failure")
	}
	for _, v := range []struct {
		message   string
		permanent bool
	}{
		{"credential expiry must be a future calendar date", true}, {"grant expiry must be within the next 90 days", true}, {"read or verify scope required", true}, {"rpc error: available quantity exceeded", true}, {"rpc error: batch has changed", true}, {"Error 1644: acceptance projection outage", false}, {"network timeout", false}, {"collaboration authority: HTTP 503", false}, {"storage HTTP 502", false}, {"enterprise governance synchronization pending", false}, {"concurrent workspace change; retry operation", false},
	} {
		if got := permanentJobError(errors.New(v.message)); got != v.permanent {
			t.Errorf("%q permanent=%v", v.message, got)
		}
	}
}
