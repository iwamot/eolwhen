// Package semver reads a version range as npm's semver package does, which is
// what a package.json names one with, and what several of the setup-* actions
// of GitHub take.
package semver

import (
	"regexp"
	"slices"
	"strings"

	"github.com/iwamot/eolwhen/internal/span"
)

// unread are the shapes of requirement this does not read. A union leaves
// two ranges behind rather than one. A colon or a slash means the requirement
// is not a version range at all: an alias, a workspace, a file, a repository,
// a tarball.
var unread = []string{"||", ":", "/"}

// operatorSpace is an operator with the version pushed away from it, which
// npm allows and which would otherwise read as two comparators.
var operatorSpace = regexp.MustCompile(`(\^|~|>=|<=|>|<|=)\s+`)

// reRange is a range as semver's documentation writes the grammar of one:
// comparators with space between them, or two versions with a dash, and any
// number of those with the bars of a union between. A preview stands behind a
// version written in full and behind no other.
var reRange = func() *regexp.Regexp {
	const (
		segment     = `(?:0|[1-9][0-9]*|[xX*])`
		version     = `v?` + segment + `(?:\.` + segment + `(?:\.` + segment + `(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)?)?`
		comparator  = `(?:(?:\^|~|>=|<=|>|<|=)\s*)?` + version
		comparators = comparator + `(?:\s+` + comparator + `)*`
		stretch     = `(?:` + version + `\s+-\s+` + version + `|` + comparators + `)`
	)
	return regexp.MustCompile(`^` + stretch + `(?:\s*\|\|\s*` + stretch + `)*$`)
}()

// Is reports whether a text is written as a range is, whatever it admits. A
// version on its own is one, and so is a wildcard.
func Is(text string) bool { return reRange.MatchString(text) }

// wildcards are the ways npm writes a segment that is free to be anything.
var wildcards = []string{"x", "X", "*"}

// Allows reads what a requirement lets a package be: the lowest version it
// admits, and the first version past it.
//
// ok is false when the requirement leaves the upper end open, or is one of
// the shapes above, or is a dist-tag rather than a version at all. There is
// no range to place then, and no version either: a package allowed to be
// anything from 16 upwards will be whatever the resolver picked, which is
// written in the lockfile and not here.
func Allows(requirement string) (span.Span, bool) {
	for _, u := range unread {
		if strings.Contains(requirement, u) {
			return span.Span{}, false
		}
	}
	if ends := strings.Fields(requirement); len(ends) == 3 && ends[1] == "-" {
		return between(ends[0], ends[2])
	}
	fields := comparators(requirement)
	if len(fields) == 0 {
		return span.Span{}, false
	}
	var s span.Span
	for _, field := range fields {
		var ok bool
		if s, ok = narrow(s, field); !ok {
			return span.Span{}, false
		}
	}
	if !s.Closed() {
		return span.Span{}, false
	}
	return s, true
}

// comparators is a requirement split into the ones that have to hold at once.
// Space is what separates them, except where it only pushes an operator away
// from its version, which would otherwise read as a comparator of its own.
func comparators(requirement string) []string {
	joined := strings.Join(strings.Fields(requirement), " ")
	return strings.Fields(operatorSpace.ReplaceAllString(joined, "$1"))
}

// narrow is a range with one more comparator holding, ok being false for one
// this does not read.
func narrow(s span.Span, comparator string) (narrowed span.Span, ok bool) {
	op, v := split(comparator)
	if line, wild := trimWildcard(v); wild {
		// A wildcard segment names a line of versions rather than a
		// version, as a version npm leaves unfinished does: 16.x is 16
		// and ^16.x is ^16. One that is nothing but a wildcard is every
		// version there is, and leaves no number to read below.
		v = line
	}
	// Everything below is arithmetic on a version, so a requirement
	// that is not one — a dist-tag, a pre-release — is given up on here
	// rather than in each branch.
	if !span.Numeric(v) {
		return span.Span{}, false
	}
	switch op {
	case "~":
		ceiling, ok := span.AfterMinor(v)
		return s.AtLeast(v).Under(ceiling), ok
	case "^":
		ceiling, ok := span.AfterCompatible(v)
		return s.AtLeast(v).Under(ceiling), ok
	case ">":
		// A version npm leaves unfinished names a line rather than a
		// version, and a `>` in front of one excludes the whole line:
		// >18 admits nothing below 19, and >18.1 nothing below 18.2.
		// Written out in full it excludes one version, which is the
		// single version Narrow reads as no difference at all.
		if strings.Count(v, ".") < 2 {
			floor, ok := span.Next(v)
			return s.AtLeast(floor), ok
		}
	}
	return s.Narrow(op, v)
}

// between reads a range written as two ends with a dash between them, which
// holds both and is a whole requirement by itself. An upper end left
// unfinished holds the whole line it names, so 18 - 20 runs to 21, and one
// written out in full stops at itself. An end may carry the = and the v npm
// passes over.
func between(from, to string) (span.Span, bool) {
	from, _ = trimWildcard(strings.TrimLeft(from, "=v"))
	to, _ = trimWildcard(strings.TrimLeft(to, "=v"))
	ceiling, ok := span.Next(to)
	if !ok || !span.Numeric(from) {
		return span.Span{}, false
	}
	return span.Span{}.AtLeast(from).Under(ceiling), true
}

// trimWildcard takes the wildcard segments off the end of a version: 1.x.x
// names the same line as 1.x, and both are every 1. wild is false when the
// version ends in a number, which is the usual case and no line at all.
func trimWildcard(v string) (line string, wild bool) {
	for {
		i := strings.LastIndex(v, ".")
		if i < 0 {
			break
		}
		if !slices.Contains(wildcards, v[i+1:]) {
			break
		}
		v, wild = v[:i], true
	}
	if slices.Contains(wildcards, v) {
		// Nothing but a wildcard: there is no line left to name.
		return "", true
	}
	return v, wild
}

// split reads one comparator as its operator and its version. A version may
// carry the v npm allows in front of it, which is not part of the number.
func split(field string) (op, v string) {
	for _, o := range []string{">=", "<=", "^", "~", ">", "<", "="} {
		if rest, found := strings.CutPrefix(field, o); found {
			return o, strings.TrimPrefix(rest, "v")
		}
	}
	return "", strings.TrimPrefix(field, "v")
}
