package packagejson

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// unreadForms are the requirements no range is taken from, though they have one.
var unreadForms = regexp.MustCompile(strings.Join([]string{
	`[-+]b`, `-0`, // a pre-release or a build
	`\|\|`, `^\* - `, // several ranges, and two ends of which one is any version
	`~>`, `^==(\d(\.\d)?$|.*[xX*])`, // operators npm takes and does not document
}, "|"))

// TestExtractAgreesWithSemver holds a dependency's range to what semver, the
// package npm reads one with, answered for it.
func TestExtractAgreesWithSemver(t *testing.T) {
	asked := recorded.Load[recorded.Requirements](t, "testdata/semver.json")
	for requirement, admits := range asked.Admits {
		quoted, err := json.Marshal(requirement)
		if err != nil {
			t.Fatal(err)
		}
		ds, _, _ := Extract("package.json", []byte(`{"dependencies": {"p": `+string(quoted)+`}}`))
		recorded.Check(t, requirement, requirement, ds, asked.Versions, admits, unreadForms.MatchString(requirement))
	}
}
