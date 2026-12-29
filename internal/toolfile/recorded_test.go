package toolfile

import (
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// TestExtractAgreesWithMise holds a mise.toml to the tools and versions mise
// read from it.
func TestExtractAgreesWithMise(t *testing.T) {
	asked := recorded.Load[struct {
		Files []struct {
			Text  string
			Tools map[string][]string
		}
	}](t, "testdata/mise.json")
	for _, file := range asked.Files {
		ds, us, _ := Extract("mise.toml", []byte(file.Text))
		var got, want []string
		for _, d := range ds {
			got = append(got, d.Ecosystem+" "+d.Product+" "+d.Version)
		}
		for _, u := range us {
			got = append(got, u.Ecosystem+" "+u.Product+" "+u.Text)
		}
		for key, versions := range file.Tools {
			ecosystem, name, _ := backend(key)
			for _, v := range versions {
				want = append(want, ecosystem+" "+name+" "+v)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q: read %q; mise read %q", file.Text, got, want)
		}
	}
}
