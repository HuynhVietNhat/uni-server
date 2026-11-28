package slug

import (
	"strings"
	"testing"
)

func TestMake(t *testing.T) {
	tests := []struct {
		in     string
		maxLen int
		want   string
	}{
		{"Acme Corp", 100, "acme-corp"},
		{"  Hello,  World!  ", 100, "hello-world"},
		{"Công ty ABC", 100, "c-ng-ty-abc"},
		{"!!!", 100, ""},
		{"", 100, ""},
		{strings.Repeat("a", 120), 100, strings.Repeat("a", 100)},
		{"abc def", 4, "abc"},
	}
	for _, tt := range tests {
		if got := Make(tt.in, tt.maxLen); got != tt.want {
			t.Errorf("Make(%q, %d) = %q, want %q", tt.in, tt.maxLen, got, tt.want)
		}
	}
}
