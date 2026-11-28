package auth

import (
	"strings"
	"testing"
)

func TestValidEmail(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"admin@example.com", true},
		{"not-an-email", false},
		{"Admin <admin@example.com>", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := validEmail(tt.in); got != tt.want {
			t.Errorf("validEmail(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestValidateSetup(t *testing.T) {
	valid := setupRequest{Email: " Admin@Example.com ", Password: "a-long-enough-password"}
	if fields := validateSetup(valid); len(fields) != 0 {
		t.Fatalf("valid request rejected: %v", fields)
	}

	invalid := setupRequest{Email: "nope", Password: "short", OrganizationName: strings.Repeat("x", 151)}
	fields := validateSetup(invalid)
	for _, name := range []string{"email", "password", "organization_name"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("expected an error for %s, got %v", name, fields)
		}
	}
}
