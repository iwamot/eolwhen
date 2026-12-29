package pythonmanifest

import (
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/spantest"
)

var poetryOps = []spantest.Op{
	{Text: "", Means: spantest.Exactly, Wild: spantest.Under},
	{Text: "==", Means: spantest.Exactly, Wild: spantest.Under},
	{Text: "!=", Means: spantest.Except, Edge: true},
	{Text: ">=", Means: spantest.AtLeast},
	{Text: ">", Means: spantest.Above, Edge: true},
	{Text: "<=", Means: spantest.UpTo},
	{Text: "<", Means: spantest.Below},
	{Text: "^", Means: spantest.Caret},
	{Text: "~", Means: spantest.NpmTilde},
	{Text: "~=", Means: spantest.Tilde},
}

var poetryVersions = []string{
	"1", "3", "4", "5", "4.2", "3.9", "1.14", "2.28", "4.2.0", "4.2.1", "4.2.9", "0.3.0", "0.0.3", "1.14.0", "1.26.0",
	"4.1.*", "1.*", "*", "x.*", "x", "", "+4.2", "4.2.0b1", "latest", "1.0@beta",
}

// TestPoetryAllowsHoldsWhatTheConstraintAdmits reads every constraint there
// is to write with those, alone and beside every other.
func TestPoetryAllowsHoldsWhatTheConstraintAdmits(t *testing.T) {
	clauses := spantest.Clauses(poetryOps, poetryVersions, "", "*")
	check := func(cs ...spantest.Clause) {
		for _, sep := range []string{",", ", "} {
			var written []string
			for _, c := range cs {
				// A clause with nothing in it is not a clause: what is
				// left is the other one.
				if c.Op+c.Version == "" {
					return
				}
				written = append(written, c.Op+c.Version)
			}
			constraint := strings.Join(written, sep)
			got, ok := poetryAllows(constraint)
			spantest.Check(t, constraint, got, ok, cs...)
		}
	}
	check()
	for _, a := range clauses {
		check(a)
		for _, b := range clauses {
			check(a, b)
		}
	}
}

// TestPoetryAllowsReadsNoUnion holds that a constraint closed on its own is
// not read as one side of a union.
func TestPoetryAllowsReadsNoUnion(t *testing.T) {
	closed := []string{"^1.0", "~1.14", "4.1.*", "4.2.0", ">=2.28,<3"}
	for _, a := range closed {
		for _, b := range append(closed, ">=1.0", "<2.0") {
			for _, join := range []string{" || ", "||"} {
				if got, ok := poetryAllows(a + join + b); ok {
					t.Errorf("poetryAllows(%q) = %+v; want nothing", a+join+b, got)
				}
			}
		}
	}
}
