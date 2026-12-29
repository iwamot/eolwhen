package dockerfile

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// unreadForms are the Dockerfiles with an image that is reported rather than
// read.
var unreadForms = regexp.MustCompile(strings.Join([]string{
	`TARGETARCH`,                        // what the build runs on is not in the file
	`\$\{V[%#/]`,                        // a part of a value cut off or put in place of another
	`^ARG V=?\nFROM python:3?\$\{V[-+]`, // a default that tells no value from an empty one
}, "|"))

// TestExtractAgreesWithBuildKit holds a Dockerfile to the images BuildKit
// found in it. What one image declares is the image package's to say, so
// each is written on its own in a FROM and read back.
func TestExtractAgreesWithBuildKit(t *testing.T) {
	asked := recorded.Load[struct {
		Files []struct {
			Text   string
			Images []struct {
				Ref  string
				Line int
			}
		}
	}](t, "testdata/buildkit.json")
	for _, file := range asked.Files {
		got := declared(file.Text, 0)
		var want []string
		for _, i := range file.Images {
			want = append(want, declared("FROM "+i.Ref+"\n", i.Line-1)...)
		}
		slices.Sort(want)
		if same := slices.Equal(got, want); same == unreadForms.MatchString(file.Text) {
			t.Errorf("%q: read %q; BuildKit found %q", file.Text, got, want)
		}
	}
}

// declared is every line of what a Dockerfile declares, its lines counted
// from after the ones above it.
func declared(text string, above int) []string {
	var out []string
	ds, us := Extract("Dockerfile", []byte(text))
	for _, d := range ds {
		out = append(out, fmt.Sprintf("%d %s %s", d.Source.Line+above, d.Product, d.Version))
	}
	for _, u := range us {
		out = append(out, fmt.Sprintf("%d %s %s: %s", u.Source.Line+above, u.Product, u.Text, u.Reason))
	}
	slices.Sort(out)
	return out
}
