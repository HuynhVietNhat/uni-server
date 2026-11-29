package server

import (
	"strings"
	"testing"
)

func TestValidateName(t *testing.T) {
	if clean, problem := validateName("  vps-hanoi-1 "); problem != "" || clean != "vps-hanoi-1" {
		t.Fatalf("validateName = %q, %q; want trimmed name and no problem", clean, problem)
	}
	for _, name := range []string{"", "   ", strings.Repeat("x", 151)} {
		if _, problem := validateName(name); problem == "" {
			t.Errorf("validateName(%q) accepted an invalid name", name)
		}
	}
}
