package composerjson

import (
	"slices"
	"strings"
	"testing"
)

// release reports whether v is a plain release, with the v Composer allows
// in front: numbers between dots, read a character at a time rather than by
// the package's own reading.
func release(v string) bool {
	v = strings.TrimPrefix(v, "v")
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
		{"^8.0"}, {"~8.1"}, {">=8.0", "<9"}, {"8.1.3"}, {"=8.1"}, {"<=8.1"},
		{"8.1.*"}, {">=8.0"}, {"v8.1"}, {"x"}, {"^8.0", "^8.1"},
	}
	excluded := []string{
		"8.0.3", "8.1", "8", "9", "v8.0.3", "8.1.0-RC1", "8.1.0RC1", "x",
		"+8", "1_0", "٤", "",
	}
	for _, base := range bases {
		without, okWithout := allows(strings.Join(base, " "))
		for _, v := range excluded {
			for _, spelled := range []string{"!=" + v, "!= " + v} {
				for at := 0; at <= len(base); at++ {
					fields := slices.Insert(slices.Clone(base), at, spelled)
					for _, sep := range []string{" ", ",", ", "} {
						constraint := strings.Join(fields, sep)
						got, ok := allows(constraint)
						wantOK := okWithout && release(v)
						if ok != wantOK || (ok && got != without) {
							t.Errorf("allows(%q) = %+v, %v; want %+v, %v", constraint, got, ok, without, wantOK)
						}
					}
				}
			}
		}
	}
}
