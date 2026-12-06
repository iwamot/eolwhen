package gemfile

import (
	"slices"
	"strings"
	"testing"
)

// release reports whether v is a plain release: numbers between dots, read
// a character at a time rather than by the package's own reading.
func release(v string) bool {
	if v == "" {
		return false
	}
	for part := range strings.SplitSeq(v, ".") {
		if part == "" || len(part) > 18 || strings.Trim(part, "0123456789") != "" {
			return false
		}
	}
	return true
}

// TestAnExclusionNarrowsNothing holds that excluding one version changes no
// answer, and that an exclusion of something that is not a plain release is
// not read past.
func TestAnExclusionNarrowsNothing(t *testing.T) {
	bases := [][]string{
		{}, {"~> 6.1.0"}, {"~> 6.1"}, {">= 6.0", "< 7"}, {"6.1.3"}, {"= 6.1"},
		{"<= 6.1"}, {">= 6.0"}, {"> 6.0", "<= 6.2"}, {"x"}, {"~> 6.1", "~> 6.2"},
	}
	excluded := []string{
		"6.1.3", "6.1", "6", "7", "6.1.0.0", "7.1.0.rc1", "x", "+4.2", "-4",
		"1_0", "٤", "", "v6.1",
	}
	for _, base := range bases {
		without, okWithout := allows(base)
		for _, v := range excluded {
			for _, spelled := range []string{"!= " + v, "!=" + v, "  !=  " + v + " "} {
				for at := 0; at <= len(base); at++ {
					reqs := slices.Insert(slices.Clone(base), at, spelled)
					got, ok := allows(reqs)
					wantOK := okWithout && release(v)
					if ok != wantOK || (ok && got != without) {
						t.Errorf("allows(%q) = %+v, %v; want %+v, %v", reqs, got, ok, without, wantOK)
					}
				}
			}
		}
	}
}
