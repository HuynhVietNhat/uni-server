package project

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/your-org/unified-server/apps/api/internal/platform/slug"
)

const (
	maxNameLength        = 150
	maxDescriptionLength = 1000
)

// validateName trims name and derives its slug. problem is non-empty when
// the name is invalid.
func validateName(name string) (clean, projectSlug, problem string) {
	clean = strings.TrimSpace(name)
	switch {
	case clean == "":
		return "", "", "is required"
	case utf8.RuneCountInString(clean) > maxNameLength:
		return "", "", fmt.Sprintf("must be at most %d characters", maxNameLength)
	}
	projectSlug = slug.Make(clean, maxNameLength)
	if projectSlug == "" {
		return "", "", "must contain at least one letter or digit (a-z, 0-9)"
	}
	return clean, projectSlug, ""
}

// validateDescription trims description. A blank description is stored as
// NULL. problem is non-empty when the description is too long.
func validateDescription(description string) (clean *string, problem string) {
	trimmed := strings.TrimSpace(description)
	if utf8.RuneCountInString(trimmed) > maxDescriptionLength {
		return nil, fmt.Sprintf("must be at most %d characters", maxDescriptionLength)
	}
	if trimmed == "" {
		return nil, ""
	}
	return &trimmed, ""
}
