// Package slug turns names into URL-safe identifiers.
package slug

import "strings"

// Make returns a slug of name: lower-case ASCII letters and digits separated
// by single dashes, at most maxLen bytes long. It returns "" when name has no
// ASCII letter or digit; the caller decides on a fallback or an error.
func Make(name string, maxLen int) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	s := b.String()
	if len(s) > maxLen {
		s = s[:maxLen]
	}
	return strings.TrimSuffix(s, "-")
}
