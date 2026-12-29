package gemfile

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/recorded"
)

// A Gemfile is a program, and a gem line is read only as one is usually
// written.
var (
	// passedOver are the ones with a gem that is not found, or with text that
	// is taken for one.
	passedOver = regexp.MustCompile(strings.Join([]string{
		`gem %q`, `gem \\\n`, `gem\(\n`, // the name is not beside the word
		`\{ gem`, `then gem`, `self\.gem`, `; gem`, // the word does not open its line
		`<<~T`, // a string of several lines
	}, "|"))
	// unreadForms are the ones no range is taken from.
	unreadForms = regexp.MustCompile(strings.Join([]string{
		`",\s*\\?\n\s*"`,                                              // the next line goes on with it
		`%q\(`, `%w`, `ENV`, `\["`, `freeze,`, `\\x3e`, `\?`, `s", v`, // it is worked out
		`"require" =>`, // a string that is a key and no requirement
		`beta`,         // a pre-release
	}, "|"))
	// halfRead are the ones with a requirement that is read and one that is
	// not. The range is the wider for it, and a cycle is still named only
	// where the whole of it lies in one.
	halfRead = regexp.MustCompile(`"\." "0"|"~> 6\.0", v`)
)

// TestExtractAgreesWithBundler holds a Gemfile to the gems Bundler found in
// it, each on its line and with its range.
func TestExtractAgreesWithBundler(t *testing.T) {
	asked := recorded.Load[struct {
		Versions []string
		Files    []struct {
			Text  string
			Found []struct {
				Name, Admits string
				Line         int
			}
		}
	}](t, "testdata/bundler.json")
	for _, file := range asked.Files {
		ds, us := Extract("Gemfile", []byte(file.Text))
		var got, want []string
		for _, d := range ds {
			got = append(got, fmt.Sprint(d.Source.Line, d.Product))
		}
		for _, u := range us {
			got = append(got, fmt.Sprint(u.Source.Line, u.Product))
		}
		for _, f := range file.Found {
			want = append(want, fmt.Sprint(f.Line, f.Name))
			one := slices.DeleteFunc(slices.Clone(ds), func(d decl.Decl) bool { return d.Product != f.Name })
			if passedOver.MatchString(file.Text) || halfRead.MatchString(file.Text) {
				continue
			}
			recorded.Check(t, file.Text, file.Text, one, asked.Versions, f.Admits, unreadForms.MatchString(file.Text))
		}
		slices.Sort(got)
		slices.Sort(want)
		if same := slices.Equal(got, want); same == passedOver.MatchString(file.Text) {
			t.Errorf("%q: read %q; Bundler found %q", file.Text, got, want)
		}
	}
}
