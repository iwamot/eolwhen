package composerjson

import (
	"regexp"
	"strings"

	"github.com/iwamot/eolwhen/internal/span"
)

// operatorSpace is an operator with the version pushed away from it, which
// Composer allows and which would otherwise read as two requirements.
var operatorSpace = regexp.MustCompile(`(\^|~|>=|<=|==|!=|<>|>|<|=)\s+`)

// allows reads what a constraint lets a package be: the lowest version it
// admits, and the first version past it.
//
// ok is false when the constraint leaves the upper end open, or is a union,
// which leaves two ranges behind rather than one, or names something that is
// not a plain release: a branch, a pre-release. There is no range to place
// then, and no version either: a package allowed to be anything from 8.0
// upwards will be whatever the resolver picked, which is written in the
// composer.lock and not here.
func allows(constraint string) (span.Span, bool) {
	if strings.Contains(constraint, "|") {
		return span.Span{}, false
	}
	fields := requirements(constraint)
	if len(fields) == 0 {
		return span.Span{}, false
	}
	var s span.Span
	for len(fields) > 0 {
		taken := 1
		var ok bool
		if len(fields) > 2 && fields[1] == "-" {
			taken = 3
			s, ok = between(s, fields[0], fields[2])
		} else {
			s, ok = narrow(s, fields[0])
		}
		if !ok {
			return span.Span{}, false
		}
		fields = fields[taken:]
	}
	if !s.Closed() {
		return span.Span{}, false
	}
	return s, true
}

// requirements is a constraint split into the ones that have to hold at once,
// a dash between two versions being a word of its own. What separates them is
// a space or a comma, both meaning and, except where the space only pushes an
// operator away from its version, which would otherwise read as a requirement
// of its own.
//
// Composer reads a constraint without regard to case: 8.X is 8.x, and V8 is
// v8.
func requirements(constraint string) []string {
	spaced := strings.Join(strings.Fields(strings.ToLower(constraint)), " ")
	joined := operatorSpace.ReplaceAllString(spaced, "$1")
	return strings.FieldsFunc(joined, func(r rune) bool { return r == ',' || r == ' ' })
}

// between is a range with two ends holding that have a dash between them. An
// upper end left unfinished holds the whole line it names, so 8.0 - 8.1 runs
// to 8.2, and one written out in full stops at itself.
func between(s span.Span, from, to string) (narrowed span.Span, ok bool) {
	from, to = strings.TrimPrefix(from, "v"), strings.TrimPrefix(to, "v")
	ceiling, ok := span.Next(to)
	if !ok || !span.Numeric(from) {
		return span.Span{}, false
	}
	return s.AtLeast(from).Under(ceiling), true
}

// narrow is a range with one more requirement holding, ok being false for
// one this does not read.
func narrow(s span.Span, requirement string) (narrowed span.Span, ok bool) {
	// A stability flag says how finished a version has to be, and the ends
	// stay where they are: ^8.0@beta is ^8.0, betas among them.
	field, _, flagged := strings.Cut(requirement, "@")
	op, v := split(field)
	if flagged && op == "<=" {
		// The one end a flag does move: <=9@beta stops at the beta of 9 and
		// leaves out 9 itself, which is where a cycle begins.
		return span.Span{}, false
	}
	if line, wild := trimWildcard(v); wild {
		// A wildcard names a line of versions rather than a version, which is
		// a range already: 8.1.* runs from 8.1 to 8.2. An operator in front
		// of one is not Composer, so it is not read, and a bare * is every
		// version there is and narrows nothing.
		if op != "" {
			return span.Span{}, false
		}
		ceiling, ok := span.Next(line)
		return s.AtLeast(line).Under(ceiling), ok
	}
	// Everything below is arithmetic on a version, so a requirement that is
	// not one is given up on here rather than in each branch. An exclusion is
	// held to it too: one of something that is not a plain release, a
	// pre-release among them, is not read past.
	if !span.Numeric(v) {
		return span.Span{}, false
	}
	switch op {
	case "!=", "<>":
		// Excluding one version leaves the rest of its line, and a cycle is
		// a line of versions, so the cycles the range reaches are the same
		// with it or without it.
		return s, true
	case "~":
		ceiling, ok := span.AfterLine(v)
		return s.AtLeast(v).Under(ceiling), ok
	case "^":
		ceiling, ok := span.AfterCompatible(v)
		return s.AtLeast(v).Under(ceiling), ok
	case "", "=", "==", "<=":
		// Composer pads the shorter version with zeros.
		v = span.Padded(v)
	}
	if op == "==" {
		op = "="
	}
	return s.Narrow(op, v)
}

// trimWildcard takes the wildcard segments off the end of a version. Composer
// writes one as * or x, and 8.*.* names the same line as 8.*. wild is false
// when the version ends in anything else, and for a wildcard on its own,
// which has no line in front of it.
func trimWildcard(v string) (line string, wild bool) {
	for {
		i := strings.LastIndex(v, ".")
		if i < 0 || (v[i+1:] != "*" && v[i+1:] != "x") {
			return v, wild
		}
		v, wild = v[:i], true
	}
}

// split reads one requirement as its operator and its version. A version may
// carry the v Composer allows in front of it, which is not part of the
// number.
func split(field string) (op, v string) {
	for _, o := range []string{">=", "<=", "==", "!=", "<>", "^", "~", ">", "<", "="} {
		if rest, found := strings.CutPrefix(field, o); found {
			return o, strings.TrimPrefix(rest, "v")
		}
	}
	return "", strings.TrimPrefix(field, "v")
}
