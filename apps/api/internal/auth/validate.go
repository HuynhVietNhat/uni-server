package auth

import (
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

const (
	minPasswordLength = 12
	maxPasswordLength = 256
	maxNameLength     = 150
	maxOrgSlugLength  = 100
)

// validateSetup checks a setup request and returns a message per invalid
// field. An empty map means the request is valid.
func validateSetup(req setupRequest) map[string]string {
	fields := map[string]string{}
	if !validEmail(normalizeEmail(req.Email)) {
		fields["email"] = "must be a valid email address"
	}
	if msg := checkPassword(req.Password); msg != "" {
		fields["password"] = msg
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.DisplayName)) > maxNameLength {
		fields["display_name"] = fmt.Sprintf("must be at most %d characters", maxNameLength)
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.OrganizationName)) > maxNameLength {
		fields["organization_name"] = fmt.Sprintf("must be at most %d characters", maxNameLength)
	}
	return fields
}

// normalizeEmail lower-cases emails; the users table requires it.
func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func validEmail(s string) bool {
	if s == "" || len(s) > 255 {
		return false
	}
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s
}

func checkPassword(p string) string {
	switch n := utf8.RuneCountInString(p); {
	case n < minPasswordLength:
		return fmt.Sprintf("must be at least %d characters", minPasswordLength)
	case n > maxPasswordLength:
		return fmt.Sprintf("must be at most %d characters", maxPasswordLength)
	}
	return ""
}

// optionalString returns nil for blank strings so they are stored as NULL.
func optionalString(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
