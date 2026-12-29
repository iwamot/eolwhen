package pythonmanifest

import "testing"

// Space between an operator and its version changes nothing.
func TestSpaceAfterAPoetryOperatorSaysNothing(t *testing.T) {
	ops := []string{"==", "!=", ">=", "<=", "^", "~", "~=", ">", "<"}
	for _, a := range ops {
		for _, b := range ops {
			for _, between := range []string{",", ", ", " "} {
				for _, space := range []string{" ", "  ", "\t"} {
					tight := a + "2.28" + between + b + "3"
					spaced := a + space + "2.28" + between + b + space + "3"
					want, wantOK := poetryAllows(tight)
					if got, ok := poetryAllows(spaced); got != want || ok != wantOK {
						t.Fatalf("poetryAllows(%q) = %v, %v; want %v, %v as for %q", spaced, got, ok, want, wantOK, tight)
					}
				}
			}
		}
	}
	if _, ok := poetryAllows(">= 2.28, < 3"); !ok {
		t.Fatal("a closed range with spaces was not read")
	}
}
