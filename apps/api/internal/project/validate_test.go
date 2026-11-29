package project

import (
	"strings"
	"testing"
)

func TestValidateName(t *testing.T) {
	clean, projectSlug, problem := validateName("  My Shop  ")
	if problem != "" || clean != "My Shop" || projectSlug != "my-shop" {
		t.Fatalf("validateName = %q, %q, %q; want %q, %q, no problem", clean, projectSlug, problem, "My Shop", "my-shop")
	}

	for _, name := range []string{"", "   ", "!!!", strings.Repeat("x", 151)} {
		if _, _, problem := validateName(name); problem == "" {
			t.Errorf("validateName(%q) accepted an invalid name", name)
		}
	}
}

func TestValidateDescription(t *testing.T) {
	if clean, problem := validateDescription("   "); clean != nil || problem != "" {
		t.Errorf("blank description = %v, %q; want nil, no problem", clean, problem)
	}
	if clean, problem := validateDescription(" Online store "); problem != "" || clean == nil || *clean != "Online store" {
		t.Errorf("validateDescription trimmed incorrectly: %v, %q", clean, problem)
	}
	if _, problem := validateDescription(strings.Repeat("x", 1001)); problem == "" {
		t.Error("a 1001-character description was accepted")
	}
}
