package collaboration

import "errors"

// Existing platform administrators may retain an explicitly configured login
// password after an operator changes their credentials. New bootstraps and
// promotion of ordinary accounts still require the original minimum length.
func validateBootstrapCredentials(username, password string, existingAdmin bool) error {
	if username == "" || password == "" {
		return errors.New("bootstrap administrator credentials required")
	}
	if len(password) < 16 && !existingAdmin {
		return errors.New("new bootstrap administrator password requires at least 16 bytes")
	}
	return nil
}
