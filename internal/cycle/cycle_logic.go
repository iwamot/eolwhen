// Package cycle matches a declared version against the release cycles a
// product has.
package cycle

import (
	"regexp"
	"slices"
	"strings"

	"github.com/iwamot/eolwhen/internal/span"
)

// Match returns the longest cycle whose dot-separated segments are a prefix
// of v's.
//
// Comparing segments rather than the string is the whole point. Python has
// both a 3.1 and a 3.10 cycle, so strings.HasPrefix("3.10.2", "3.1") is true
// and would file a 3.10 declaration under a cycle that went end-of-life in
// 2012. Split first and the second segment, "10" against "1", settles it.
//
// Longest wins because a product can have cycles at more than one depth: Go
// declares 1.21 and 1.22 while Node.js declares 20 and 22, and a version like
// 1.21.5 must reach 1.21 rather than stopping at any shorter cycle that also
// fits.
func Match(v string, cycles []string) (string, bool) {
	want := segments(v)
	if len(want) == 0 {
		return "", false
	}
	best := ""
	bestLen := 0
	for _, c := range cycles {
		got := segments(c)
		if len(got) == 0 || len(got) > len(want) {
			continue
		}
		if !slices.Equal(want[:len(got)], got) {
			continue
		}
		if len(got) > bestLen {
			best, bestLen = c, len(got)
		}
	}
	return best, bestLen > 0
}

// prerelease is a version written up to a mark that puts it before a release:
// Go's 1.21rc2, PostgreSQL's 17beta1, pyenv's 3.13-dev.
var prerelease = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)*)[-._]?(?:(?:alpha|beta|rc|dev)[-._]?[0-9]*|[ab][0-9]+)$`)

// Release is the release a version leads up to, which is itself for a version
// that is no pre-release. A pre-release belongs to the cycle of the release it
// was made for: 17beta1 is PostgreSQL 17 before it was finished, and support
// for it did not outlast that cycle.
func Release(v string) string {
	if m := prerelease.FindStringSubmatch(v); m != nil {
		return m[1]
	}
	return v
}

// segments splits a version on dots. An empty string, or one that splits to
// an empty first segment, has no segments, so it matches nothing.
func segments(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ".")
	if parts[0] == "" {
		return nil
	}
	return parts
}

// Covering counts the cycles that fall under v, which is the other direction
// from Match: v's segments are a prefix of the cycle's rather than the other
// way round.
//
// A tag naming only a major line — redis:7, python-version: 3 — reaches no
// cycle, because it is not a version but a rule for following one: the image
// moves to 7.6 the day it exists. Counting what it would cover is how that is
// told apart from a version the catalog has simply never heard of.
func Covering(v string, cycles []string) int {
	want := segments(v)
	if len(want) == 0 {
		return 0
	}
	n := 0
	for _, c := range cycles {
		got := segments(c)
		if len(got) <= len(want) {
			continue
		}
		if slices.Equal(got[:len(want)], want) {
			n++
		}
	}
	return n
}

// Oldest is the lowest cycle a product numbers, compared as numbers rather
// than as text so that 2.7 comes before 3.10. A product that names its
// cycles with words — the runner images name theirs macos-15 — has no oldest
// of this kind, and neither has one with no cycles at all.
func Oldest(cycles []string) (string, bool) {
	oldest, best := "", []int(nil)
	for _, c := range cycles {
		got, ok := span.Numbers(c)
		if !ok {
			continue
		}
		if best == nil || less(got, best) {
			oldest, best = c, got
		}
	}
	return oldest, best != nil
}

// Before reports whether a is a lower version than b, segment by segment and
// as numbers. Anything either side spells with a word is not compared at
// all, and a version that only runs out — 1.2 against 1.2.3 — is not before
// it: it covers it.
func Before(a, b string) bool {
	x, okA := span.Numbers(a)
	y, okB := span.Numbers(b)
	if !okA || !okB {
		return false
	}
	return less(x, y)
}

func less(x, y []int) bool {
	for i := range min(len(x), len(y)) {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

// Sole returns the one cycle a requirement can be in, when the cycles the
// catalog tracks leave exactly one it could be.
//
// A manifest pins a range more often than a version: `gem "rails", "~> 6.1.0"`
// allows every 6.1.x, and which of them is installed is decided by a
// resolver this tool does not run. A range is still an answer when one cycle
// is the only one it reaches, because a row is about a cycle and not about
// a version — every version `~> 6.1.0` allows is Rails 6.1, and Rails 6.1
// has an end-of-life date. A range that reaches two cycles has no single
// date behind it and gets no row.
//
// Reaching a cycle is an overlap and not a fit. A range usually allows
// versions that were never released — `~> 6.1` runs up to 7 and Rails
// stopped at 6.1 — so asking the whole of a range to sit inside one cycle
// would leave the commonest way a Gemfile is written with no answer. The
// cost is that a version the catalog does not list reads the same whether it
// was never released or merely left out, so a range that runs across a cycle
// the catalog is missing is read as the cycle it does reach. Nothing here can
// tell those two apart.
func Sole(s span.Span, cycles []string) (string, bool) {
	found, n := "", 0
	for _, c := range cycles {
		// A cycle holds a line of versions rather than one version: 6.1
		// covers every 6.1.x, so it runs from 6.1 up to where 6.2 begins.
		// The two ranges meet when each starts before the other ends.
		end, ok := span.Next(c)
		if !ok {
			continue
		}
		if s.Meets(c, end) {
			found, n = c, n+1
		}
	}
	if n != 1 {
		return "", false
	}
	return found, true
}
