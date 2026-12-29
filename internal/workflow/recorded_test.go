package workflow

import (
	"regexp"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
	"github.com/iwamot/eolwhen/internal/semver"
)

// unreadForms are the ranges that are set aside though they stop somewhere:
// the unions, and those whose upper end is a preview.
var unreadForms = regexp.MustCompile(`\|\||<=? ?[0-9.]+-| - [0-9.]+-`)

// TestOneVersionAgreesWithSemver holds the range an action is given to what
// semver, the package the actions read one with, answered for it.
func TestOneVersionAgreesWithSemver(t *testing.T) {
	asked := recorded.Load[recorded.Requirements](t, "testdata/semver.json")
	e := entries(t, "a: 1")[0]
	for text, admits := range asked.Admits {
		got := oneVersion(e, text, "node", syntax{Range: semver.Allows})
		recorded.Check(t, text, text, got.ds, asked.Versions, admits, unreadForms.MatchString(text))
	}
}
