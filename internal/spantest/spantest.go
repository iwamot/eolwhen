// Package spantest checks a reader of version requirements against the
// versions the requirement admits.
//
// Every manifest has operators of its own, and each package reading one has
// its own reader. What they answer is the same kind of thing, a range, and
// it is held here to the meaning of the operators rather than to the ends of
// the range: a version the requirement admits must lie in it, and one it
// does not admit must not. Nothing here uses the arithmetic of the span
// package, whose ends are read back as numbers and compared a segment at a
// time. Only tests import it.
package spantest

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/span"
)

// Admits reports whether a requirement admits a version, both written as
// the numbers they are made of.
type Admits func(v []int) bool

// Op is an operator a manifest writes in front of a version.
type Op struct {
	Text string
	// Means is what the operator admits for the version after it, and nil
	// for one that is not read whatever follows. It returns nil for a
	// version the operator does not take.
	Means func(bound []int) Admits
	// Edge says the range may also hold the very version the operator
	// names, which `>` and `!=` leave out: one version, and never the one
	// that decides a cycle.
	Edge bool
	// Wild is what the operator admits for a version ending in a wildcard,
	// given the numbers in front of it, and nil for one that takes none.
	Wild func(bound []int) Admits
}

// Clause is one operator and version, as written and as meant.
type Clause struct {
	Op, Version string
	admits      Admits
	bound       []int
	near        [][]int
	edge        bool
}

// Clauses pairs every operator with every version. prefix is what a version
// may carry in front of its numbers, and wildcards the segments that are
// free to be anything.
func Clauses(ops []Op, versions []string, prefix string, wildcards ...string) []Clause {
	var out []Clause
	for _, op := range ops {
		for _, v := range versions {
			c := Clause{Op: op.Text, Version: v, edge: op.Edge}
			line, wild := strings.TrimPrefix(v, prefix), false
			for op.Wild != nil {
				i := strings.LastIndex(line, ".")
				if i < 0 || !slices.Contains(wildcards, line[i+1:]) {
					break
				}
				line, wild = line[:i], true
			}
			bound, ok := Release(line)
			switch {
			case !ok || op.Means == nil:
			case wild:
				c.bound, c.admits = bound, op.Wild(bound)
			default:
				c.bound, c.admits = bound, op.Means(bound)
			}
			c.near = around(c.bound)
			out = append(out, c)
		}
	}
	return out
}

// Release reads a plain release as numbers: digits between dots, a digit at
// a time.
func Release(s string) ([]int, bool) {
	var out []int
	for part := range strings.SplitSeq(s, ".") {
		if part == "" || len(part) > 18 {
			return nil, false
		}
		n := 0
		for _, r := range part {
			if r < '0' || r > '9' {
				return nil, false
			}
			n = n*10 + int(r-'0')
		}
		out = append(out, n)
	}
	return out, true
}

// compare orders two versions, the shorter read as if padded with zeros.
func compare(a, b []int) int {
	for i := range max(len(a), len(b)) {
		if c := cmp.Compare(at(a, i), at(b, i)); c != 0 {
			return c
		}
	}
	return 0
}

func at(v []int, i int) int {
	if i < len(v) {
		return v[i]
	}
	return 0
}

// AtLeast admits the bound and everything past it.
func AtLeast(bound []int) Admits { return func(v []int) bool { return compare(v, bound) >= 0 } }

// Above admits everything past the bound.
func Above(bound []int) Admits { return func(v []int) bool { return compare(v, bound) > 0 } }

// Below admits everything short of the bound.
func Below(bound []int) Admits { return func(v []int) bool { return compare(v, bound) < 0 } }

// UpTo admits the bound and everything short of it.
func UpTo(bound []int) Admits { return func(v []int) bool { return compare(v, bound) <= 0 } }

// Exactly admits the bound alone.
func Exactly(bound []int) Admits { return func(v []int) bool { return compare(v, bound) == 0 } }

// Except admits everything but the bound.
func Except(bound []int) Admits { return func(v []int) bool { return compare(v, bound) != 0 } }

// Under admits the line of versions the bound names.
func Under(bound []int) Admits { return Line(len(bound))(bound) }

// Line admits the versions from the bound up that share its first held
// segments.
func Line(held int) func(bound []int) Admits {
	return func(bound []int) Admits {
		return func(v []int) bool {
			for i := range held {
				if at(v, i) != at(bound, i) {
					return false
				}
			}
			return compare(v, bound) >= 0
		}
	}
}

// Caret holds everything up to the first segment that is not zero.
func Caret(bound []int) Admits {
	first := slices.IndexFunc(bound, func(n int) bool { return n != 0 })
	if first < 0 {
		first = len(bound) - 1
	}
	return Line(first + 1)(bound)
}

// Tilde holds all but the last segment given, and the major at the least.
func Tilde(bound []int) Admits { return Line(max(len(bound)-1, 1))(bound) }

// NpmTilde holds the major and the minor, where there is one.
func NpmTilde(bound []int) Admits { return Line(min(len(bound), 2))(bound) }

// around are releases on every side of a bound: each segment one down, as
// it is and one up, with what follows left off, at zero and further on.
func around(bound []int) [][]int {
	var out [][]int
	for i := range bound {
		for _, step := range []int{-1, 0, 1} {
			v := slices.Clone(bound[:i+1])
			v[i] += step
			if v[i] < 0 {
				continue
			}
			out = append(out, v)
			for _, next := range []int{0, 1, 9, 10} {
				out = append(out, slices.Concat(v, []int{next}), slices.Concat(v, []int{next, next}))
			}
		}
	}
	return out
}

// unbounded is further on than any version a test writes.
var unbounded = []int{1 << 40}

// Check holds one answer to the clauses it was read from, all of which have
// to hold at once. There must be an answer when every clause is one to read
// and together they stop somewhere, and otherwise none.
func Check(t *testing.T, written string, got span.Span, ok bool, clauses ...Clause) {
	t.Helper()
	readable := len(clauses) > 0
	for _, c := range clauses {
		readable = readable && c.admits != nil
	}
	admits := func(v []int) bool {
		return !slices.ContainsFunc(clauses, func(c Clause) bool { return !c.admits(v) })
	}
	if want := readable && !admits(unbounded); ok != want {
		t.Errorf("%q = %+v, %v; want ok %v", written, got, ok, want)
		return
	}
	if !ok {
		if got != (span.Span{}) {
			t.Errorf("%q = %+v, not ok; want no range", written, got)
		}
		return
	}
	from, okFrom := Release(got.From)
	below, okBelow := Release(got.Below)
	if !okBelow || (got.From != "" && !okFrom) {
		t.Errorf("%q = %+v; want ends that are versions", written, got)
		return
	}
	for _, c := range clauses {
		for _, v := range c.near {
			in := compare(v, from) >= 0 && compare(v, below) < 0
			switch {
			case admits(v) && !in:
				t.Errorf("%q = %+v leaves out %v, which it admits", written, got, v)
			// A release has three segments at most, so what a range holds
			// between two of those is nothing to install.
			case in && !admits(v) && len(v) <= 3 && !edge(clauses, v):
				t.Errorf("%q = %+v holds %v, which it does not admit", written, got, v)
			}
		}
	}
}

// edge reports whether v is a version a clause names only to leave out.
func edge(clauses []Clause, v []int) bool {
	return slices.ContainsFunc(clauses, func(c Clause) bool { return c.edge && compare(v, c.bound) == 0 })
}
