// Package recorded holds a reader to what the tool that owns a format
// answered for it.
//
// The answers are in each package's testdata, one file per tool, with the
// tool's version. They were asked of the tool itself over inputs listed from
// what the format allows, before looking at how this program reads them, so
// that a form nobody here thought of has a place to show. Only tests import
// this package.
package recorded

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/spantest"
)

// Load reads one file of answers.
func Load[T any](t *testing.T, path string) T {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return out
}

// Requirements is what a tool answered for requirements on their own.
type Requirements struct {
	Tool string
	// Versions are the ones the tool was asked about.
	Versions []string
	// Admits has a digit for each version, 1 where the requirement admits it.
	Admits map[string]string
}

// Differs says how a range differs from what a tool answered for a
// requirement, and is empty where it does not. A range may also hold the
// very version the requirement names, which `>` and `!=` leave out: one
// version, and never the one that decides a cycle.
func Differs(requirement string, allows span.Span, versions []string, admits string) string {
	for i, v := range versions {
		in := compare(v, allows.From) >= 0 && compare(v, allows.Below) < 0
		if want := admits[i] == '1'; in != want && (want || !names(requirement, v)) {
			if want {
				return "leaves out " + v
			}
			return "takes in " + v
		}
	}
	return ""
}

// Bounded reports whether a requirement admits some of the versions and not
// the newest, which is what makes a range of it.
func Bounded(admits string) bool {
	return strings.Contains(admits, "1") && strings.HasSuffix(admits, "0")
}

// names reports whether a text names a version, which it may write without
// the zeros at its end.
func names(text, version string) bool {
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }) {
		if compare(word, version) == 0 {
			return true
		}
	}
	return false
}

// compare orders two releases as the numbers they are made of, the missing
// ones being zeros. It shares nothing with the arithmetic under test.
func compare(a, b string) int { return slices.Compare(release(a), release(b)) }

func release(v string) []int {
	out, _ := spantest.Release(v)
	for len(out) > 0 && out[len(out)-1] == 0 {
		out = out[:len(out)-1]
	}
	return out
}

// Check holds the one declaration a reader found for a requirement to what
// the tool answered. unread says which forms the reader does not take a
// range from; one it was thought to read, or not to, has to be there as said.
func Check(t *testing.T, text, requirement string, ds []decl.Decl, versions []string, admits string, unread bool) {
	t.Helper()
	var allows span.Span
	if len(ds) > 0 {
		allows = ds[0].Allows
	}
	switch {
	case allows.Closed():
		if why := Differs(requirement, allows, versions, admits); why != "" {
			t.Errorf("%q: %s to %s %s", text, allows.From, allows.Below, why)
		}
		if unread {
			t.Errorf("%q: %s to %s, from a form said not to be read", text, allows.From, allows.Below)
		}
	case Bounded(admits) && !unread:
		t.Errorf("%q: no range was read", text)
	}
}
