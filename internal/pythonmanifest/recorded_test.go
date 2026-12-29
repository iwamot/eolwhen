package pythonmanifest

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/recorded"
)

// unread are the requirements no range is taken from, though they have one.
var (
	unreadByPackaging = regexp.MustCompile(strings.Join([]string{
		`rc1|dev0|a0|post1`, // a pre-release or a post-release
		`===`, `!=4\.2\.\*`, // a comparison of text, and a hole in a range
		`, *($|\)| ;| $)`, // a comma with nothing after it
	}, "|"))
	unreadByPoetry = regexp.MustCompile(strings.Join([]string{
		`rc1|dev0|a0|post1|\+l`, // a pre-release, a post-release or a build
		`\|`, `!=4\.2\.\*`,      // several ranges, and a hole in one
		`v4`, `^=[^=]`, `<=?4(\.2)?\.\*`, // forms Poetry takes and does not document
	}, "|"))
)

// TestExtractAgreesWithPackaging holds a requirement's range to what
// packaging, the library pip reads one with, answered for it.
func TestExtractAgreesWithPackaging(t *testing.T) {
	asked := recorded.Load[recorded.Requirements](t, "testdata/packaging.json")
	for requirement, admits := range asked.Admits {
		ds, _, _ := Extract("pyproject.toml", []byte("[project]\ndependencies = ["+strconv.Quote(requirement)+"]\n"))
		recorded.Check(t, requirement, requirement, ds, asked.Versions, admits, unreadByPackaging.MatchString(requirement))
	}
}

// TestExtractAgreesWithPoetry does the same for a Poetry constraint.
func TestExtractAgreesWithPoetry(t *testing.T) {
	asked := recorded.Load[recorded.Requirements](t, "testdata/poetry.json")
	for constraint, admits := range asked.Admits {
		ds, _, _ := Extract("pyproject.toml", []byte("[tool.poetry.dependencies]\np = "+strconv.Quote(constraint)+"\n"))
		recorded.Check(t, constraint, constraint, ds, asked.Versions, admits, unreadByPoetry.MatchString(constraint))
	}
}

// broken are the files whose requirement is cut by the end of a line, which
// no range is taken from.
var broken = regexp.MustCompile(`django \\\n==|,\\\n`)

// TestExtractAgreesWithPip holds a requirements file to the requirements pip
// found in it, each on its line.
func TestExtractAgreesWithPip(t *testing.T) {
	asked := recorded.Load[struct {
		Versions []string
		Files    []struct {
			Text  string
			Found []struct {
				Name, Admits string
				Line         int
			}
		}
	}](t, "testdata/pip.json")
	for _, file := range asked.Files {
		ds, us, _ := Extract("requirements.txt", []byte(file.Text))
		got, named := map[string]bool{}, map[string]bool{}
		for _, d := range ds {
			got[fmt.Sprint(d.Source.Line, d.Product)] = true
		}
		for _, u := range us {
			named[fmt.Sprint(u.Source.Line, u.Product)] = true
		}
		for _, f := range file.Found {
			at := fmt.Sprint(f.Line, f.Name)
			if !got[at] && !named[at] {
				t.Errorf("%q: passed over %s", file.Text, at)
			}
			delete(got, at)
			one := slices.DeleteFunc(slices.Clone(ds), func(d decl.Decl) bool { return d.Product != f.Name })
			recorded.Check(t, file.Text, file.Text, one, asked.Versions, f.Admits, broken.MatchString(file.Text))
		}
		// A line pip takes for a path or an address may be named as one that
		// was not read, and declares nothing.
		if len(got) > 0 {
			t.Errorf("%q: read %v, which pip did not find", file.Text, got)
		}
	}
}
