package semver

import (
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// TestIsAgreesWithSemver holds what is taken for a range to what semver, the
// package npm reads one with, takes for one. A side of a union left empty is
// the one form it takes and this does not.
func TestIsAgreesWithSemver(t *testing.T) {
	asked := recorded.Load[struct{ Ranges map[string]bool }](t, "testdata/ranges.json")
	for text, valid := range asked.Ranges {
		empty := strings.HasPrefix(text, "||") || strings.HasSuffix(text, "||")
		if got := Is(text); got != (valid && !empty) {
			t.Errorf("Is(%q) = %v; semver says %v", text, got, valid)
		}
	}
}
