package collaboration

import "testing"

func TestBootstrapCredentialMigrationPreservesCreationPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, username, password string
		existingAdmin, allowed   bool
	}{
		{"existing administrator changed by operator", "admin", "admin", true, true},
		{"new or ordinary account cannot use short bootstrap", "admin", "admin", false, false},
		{"empty existing administrator password rejected", "admin", "", true, false},
		{"empty username rejected", "", "long-bootstrap-password", true, false},
		{"new bootstrap retains strong default", "platform_admin", "long-bootstrap-password", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validateBootstrapCredentials(tc.username, tc.password, tc.existingAdmin); (got == nil) != tc.allowed {
				t.Fatalf("allowed=%v, error=%v", tc.allowed, got)
			}
		})
	}
}
