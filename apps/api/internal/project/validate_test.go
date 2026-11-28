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

func TestParsePage(t *testing.T) {
	limit, offset, problem := parsePage("", "")
	if problem != "" || limit != defaultPageSize || offset != 0 {
		t.Errorf("defaults = %d, %d, %q", limit, offset, problem)
	}

	limit, offset, problem = parsePage("10", "20")
	if problem != "" || limit != 10 || offset != 20 {
		t.Errorf("parsePage(10, 20) = %d, %d, %q", limit, offset, problem)
	}

	for _, params := range [][2]string{{"0", ""}, {"201", ""}, {"abc", ""}, {"", "-1"}, {"", "x"}} {
		if _, _, problem := parsePage(params[0], params[1]); problem == "" {
			t.Errorf("parsePage(%q, %q) accepted invalid input", params[0], params[1])
		}
	}
}
