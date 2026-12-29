package semver

import (
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/spantest"
)

// line reads a version npm leaves unfinished as the line it names, and one
// written in full as itself.
func line(bound []int) spantest.Admits { return spantest.Line(len(bound))(bound) }

// throughLine admits everything up to the end of the line the bound names.
func throughLine(bound []int) spantest.Admits {
	below := spantest.Below(bound)
	return func(v []int) bool { return below(v) || line(bound)(v) }
}

// pastLine admits everything past the end of the line the bound names.
func pastLine(bound []int) spantest.Admits {
	return func(v []int) bool { return !throughLine(bound)(v) }
}

// npmOps read a version ending in a wildcard as they read one left
// unfinished: ^4.x is ^4.
var npmOps = []spantest.Op{
	{Text: "", Means: line, Wild: line},
	{Text: "=", Means: line, Wild: line},
	{Text: ">=", Means: spantest.AtLeast, Wild: spantest.AtLeast},
	{Text: ">", Means: pastLine, Wild: pastLine, Edge: true},
	{Text: "<", Means: spantest.Below, Wild: spantest.Below},
	{Text: "<=", Means: throughLine, Wild: throughLine},
	{Text: "^", Means: spantest.Caret, Wild: spantest.Caret},
	{Text: "~", Means: spantest.NpmTilde, Wild: spantest.NpmTilde},
}

var npmVersions = []string{
	"4", "6", "18", "19", "20", "1.2", "3.4", "18.1", "4.0.0", "5.0.0", "4.18.2", "13.4.1", "1.3.0",
	"0.3.0", "0.0.3", "18.1.0", "v1.3.0", "v18",
	"18.x", "3.4.x", "1.X", "1.2.*", "1.x.x", "1.X.*",
	"*", "x", "x.2", "x.x", "one.two", "latest", "next", "1.0.0-beta.1",
}

// TestAllowsHoldsWhatTheRequirementAdmits reads every requirement there is
// to write with those, alone and beside every other, with an operator held
// against its version and away from it.
func TestAllowsHoldsWhatTheRequirementAdmits(t *testing.T) {
	clauses := spantest.Clauses(npmOps, npmVersions, "v", "x", "X", "*")
	check := func(cs ...spantest.Clause) {
		for _, space := range []string{"", " "} {
			var written []string
			for _, c := range cs {
				written = append(written, c.Op+space+c.Version)
			}
			for _, sep := range []string{" ", "  "} {
				requirement := strings.Join(written, sep)
				got, ok := Allows(requirement)
				spantest.Check(t, requirement, got, ok, cs...)
			}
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

// TestBetweenHoldsBothEnds joins every two versions with a dash. It holds
// what is from the lower end up and in the line of the upper one or below it,
// and is read where both name a version.
func TestBetweenHoldsBothEnds(t *testing.T) {
	op := func(text string) []spantest.Op {
		for _, o := range npmOps {
			if o.Text == text {
				return []spantest.Op{o}
			}
		}
		panic(text)
	}
	from := spantest.Clauses(op(">="), npmVersions, "v", "x", "X", "*")
	to := spantest.Clauses(op("<="), npmVersions, "v", "x", "X", "*")
	for _, a := range from {
		for _, b := range to {
			for _, front := range []string{"", "=", "v"} {
				if front == "v" && (strings.HasPrefix(a.Version, "v") || strings.HasPrefix(b.Version, "v")) {
					continue
				}
				// What stands on either side of the dash, already apart.
				got, ok := between(front+a.Version, front+b.Version)
				spantest.Check(t, "between "+front+a.Version+" and "+front+b.Version, got, ok, a, b)
				for _, dash := range []string{" - ", "  -  "} {
					requirement := front + a.Version + dash + front + b.Version
					got, ok := Allows(requirement)
					spantest.Check(t, requirement, got, ok, a, b)
				}
			}
		}
	}
	for _, requirement := range []string{"4 -", "- 4", "4 - 5 6", "4 - 5 - 6", "4 -5", "4- 5", "^4 - 5", "4 - <5", "4 - 5 || 6", ">=4 - 5"} {
		if got, ok := Allows(requirement); ok {
			t.Errorf("Allows(%q) = %+v; want nothing", requirement, got)
		}
	}
}

// TestAllowsReadsNothingButOneRange holds that a requirement closed on its
// own is not read once it is one side of a union, or
// what follows the name of somewhere else to install from.
func TestAllowsReadsNothingButOneRange(t *testing.T) {
	closed := []string{"^1", "^2", "1.0.0", "2.0.0", "18.x", ">=4 <6"}
	var unread []string
	for _, a := range closed {
		if _, ok := Allows(a); !ok {
			t.Errorf("Allows(%q) is not read", a)
		}
		for _, from := range []string{
			"npm:lodash-es@", "workspace:", "file:../shared/", "github:owner/repo#", "owner/repo#",
			"git+https://example.com/x.git#", "https://example.com/x.tgz?v=",
		} {
			unread = append(unread, from+a)
		}
		for _, b := range closed {
			unread = append(unread, a+" || "+b, a+"||"+b)
		}
	}
	for _, requirement := range slices.Concat(unread, []string{"workspace:*", "owner/repo", "file:../shared"}) {
		if got, ok := Allows(requirement); ok {
			t.Errorf("Allows(%q) = %+v; want nothing", requirement, got)
		}
	}
}

// TestSplitTakesTheOperatorOffTheFront joins every operator and version,
// with the v npm allows and without it.
func TestSplitTakesTheOperatorOffTheFront(t *testing.T) {
	for _, op := range []string{"", "=", ">", ">=", "<", "<=", "^", "~"} {
		for _, v := range []string{"4.18.2", "18", "18.x", "latest", ""} {
			for _, written := range []string{v, "v" + v} {
				if gotOp, gotV := split(op + written); gotOp != op || gotV != v {
					t.Errorf("split(%q) = %q, %q; want %q, %q", op+written, gotOp, gotV, op, v)
				}
			}
		}
	}
}

// TestTrimWildcardLeavesTheLine writes up to three wildcards after a line,
// and holds that the line comes back, and that only a last segment that is
// a wildcard whole is one.
func TestTrimWildcardLeavesTheLine(t *testing.T) {
	wild := []string{"x", "X", "*"}
	for _, line := range []string{"18", "3.4", "1.2.3", "one", "x.2", "1.2x", "xx"} {
		if got, ok := trimWildcard(line); got != line || ok {
			t.Errorf("trimWildcard(%q) = %q, %v; want it whole", line, got, ok)
		}
		for _, a := range wild {
			for _, b := range wild {
				for _, v := range []string{line + "." + a, line + "." + a + "." + b, line + "." + a + "." + b + "." + a} {
					if got, ok := trimWildcard(v); got != line || !ok {
						t.Errorf("trimWildcard(%q) = %q, %v; want %q", v, got, ok, line)
					}
				}
			}
		}
	}
	for _, a := range wild {
		for _, v := range []string{a, a + "." + a, a + ".x.*"} {
			if got, ok := trimWildcard(v); got != "" || !ok {
				t.Errorf("trimWildcard(%q) = %q, %v; want no line", v, got, ok)
			}
		}
	}
}
