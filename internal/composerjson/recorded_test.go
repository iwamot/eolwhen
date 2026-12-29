package composerjson

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// unreadForms are the constraints no range is taken from, though they have one.
var unreadForms = regexp.MustCompile(strings.Join([]string{
	`\|`, // several ranges
	`\d[-_.]?(beta|RC|rc|alpha|patch|p|b)\d*`, // a pre-release or a patch release
	`-(stable|dev|alpha)|\+b1`,                // a stability written into the version, a branch, a build
	`<=[^ ,]*@`, ` @`,                         // a flag that moves an end, and one on its own
	` as `, // an alias, which names two versions
}, "|"))

// TestExtractAgreesWithComposer holds a package's range to what Composer
// answered for it.
func TestExtractAgreesWithComposer(t *testing.T) {
	asked := recorded.Load[recorded.Requirements](t, "testdata/composer.json")
	for constraint, admits := range asked.Admits {
		quoted, err := json.Marshal(constraint)
		if err != nil {
			t.Fatal(err)
		}
		ds, _, _ := Extract("composer.json", []byte(`{"require": {"a/p": `+string(quoted)+`}}`))
		recorded.Check(t, constraint, constraint, ds, asked.Versions, admits, unreadForms.MatchString(constraint))
	}
}
