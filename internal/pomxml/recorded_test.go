package pomxml

import (
	"maps"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// TestExtractAgreesWithMaven holds a POM to the versions in the effective
// model Maven built from it, its parent holding nothing but its coordinates.
//
// What Maven leaves in the model as a reference, a range or the word for the
// newest is no version yet, and is left unread. A range of one version is
// that version.
func TestExtractAgreesWithMaven(t *testing.T) {
	asked := recorded.Load[struct {
		Poms []struct {
			Text         string
			Dependencies map[string]string
		}
	}](t, "testdata/maven.json")
	for _, pom := range asked.Poms {
		want := map[string]string{}
		for name, v := range pom.Dependencies {
			if v == "[1.2]" {
				v = "1.2"
			}
			if !strings.Contains(v, "${") && !strings.ContainsAny(v, "[(") && v != "LATEST" && v != "RELEASE" {
				want[name] = v
			}
		}
		ds, us, skipped := Extract("pom.xml", []byte(pom.Text))
		got := map[string]string{}
		for _, d := range ds {
			if d.Product != "pg/pa" {
				got[d.Product] = d.Version
			}
		}
		if !maps.Equal(got, want) || skipped != "" {
			t.Errorf("%q: read %q, %+v, %q; Maven made %q", pom.Text, got, us, skipped, pom.Dependencies)
		}
	}
}
