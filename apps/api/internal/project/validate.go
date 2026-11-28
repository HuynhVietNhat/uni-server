package project

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/your-org/unified-server/apps/api/internal/platform/slug"
)

const (
	maxNameLength        = 150
	maxDescriptionLength = 1000
	defaultPageSize      = 50
	maxPageSize          = 200
	maxOffset            = 1_000_000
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

// parsePage reads the ?limit and ?offset query parameters (spec 6: collection
// endpoints are paginated). Missing values use the defaults.
func parsePage(limitParam, offsetParam string) (limit, offset int, problem string) {
	limit, offset = defaultPageSize, 0
	if limitParam != "" {
		n, err := strconv.Atoi(limitParam)
		if err != nil || n < 1 || n > maxPageSize {
			return 0, 0, fmt.Sprintf("limit must be between 1 and %d", maxPageSize)
		}
		limit = n
	}
	if offsetParam != "" {
		n, err := strconv.Atoi(offsetParam)
		if err != nil || n < 0 || n > maxOffset {
			return 0, 0, fmt.Sprintf("offset must be between 0 and %d", maxOffset)
		}
		offset = n
	}
	return limit, offset, ""
}
