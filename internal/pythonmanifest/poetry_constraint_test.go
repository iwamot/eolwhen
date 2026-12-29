package pythonmanifest

import (
	"testing"

	"github.com/BurntSushi/toml"
)

// TestPoetryConstraintIsTheVersionOfADependencyOfOneVersion writes each
// constraint alone and in tables, and each way a dependency names no version
// or more than one.
func TestPoetryConstraintIsTheVersionOfADependencyOfOneVersion(t *testing.T) {
	shapes := map[string]string{
		"{}": "", "[]": "", "3": "", "true": "", "{ version = 3 }": "",
		"{ git = \"https://example.com/a.git\", rev = \"1.0\" }": "",
		"{ path = \"../a\" }": "", "{ url = \"https://example.com/a-1.0.whl\" }": "",
	}
	for _, constraint := range []string{"", "*", "^3.12", "~2.28", ">=3.9,<3.13", "1.0.0-rc.1", "^2.7 || ^3.9"} {
		written := "\"" + constraint + "\""
		shapes[written] = constraint
		shapes["{ version = "+written+" }"] = constraint
		shapes["{ extras = [\"a\"], version = "+written+", optional = true }"] = constraint
		shapes["["+written+"]"] = ""
		shapes["[{ version = "+written+", python = \"<3.10\" }, { version = \"2\", python = \">=3.10\" }]"] = ""
	}
	for text, want := range shapes {
		var doc struct{ Dependency toml.Primitive }
		md, err := toml.Decode("dependency = "+text, &doc)
		if err != nil {
			t.Fatal(err)
		}
		if got := poetryConstraint(md, doc.Dependency); got != want {
			t.Errorf("poetryConstraint(%s) = %q; want %q", text, got, want)
		}
	}
}
