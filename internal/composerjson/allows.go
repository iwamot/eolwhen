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
	// Composer reads a constraint without regard to case: 8.X is 8.x, and V8
	// is v8.
	constraint = strings.ToLower(constraint)
	// An operator may be written away from its version, which would
	// otherwise read as a requirement of its own. What separates one
	// requirement from the next is a space or a comma, both meaning and.
	joined := operatorSpace.ReplaceAllString(strings.Join(strings.Fields(constraint), " "), "$1")
	fields := strings.FieldsFunc(joined, func(r rune) bool { return r == ',' || r == ' ' })
	if len(fields) == 0 {
		return span.Span{}, false
	}
	var s span.Span
	for len(fields) > 0 {
		if len(fields) > 2 && fields[1] == "-" {
			// Two ends with a dash between them hold both. An upper end left
			// unfinished holds the whole line it names, so 8.0 - 8.1 runs to
			// 8.2, and one written out in full stops at itself.
			from, to := strings.TrimPrefix(fields[0], "v"), strings.TrimPrefix(fields[2], "v")
			ceiling, ok := span.Next(to)
			if !ok || !span.Numeric(from) {
				return span.Span{}, false
			}
			s = s.AtLeast(from).Under(ceiling)
			fields = fields[3:]
			continue
		}
		// A stability flag says how finished a version has to be, and the
		// ends stay where they are: ^8.0@beta is ^8.0, betas among them.
		field, _, flagged := strings.Cut(fields[0], "@")
		fields = fields[1:]
		op, v := split(field)
		if flagged && op == "<=" {
			// The one end a flag does move: <=9@beta stops at the beta of 9
			// and leaves out 9 itself, which is where a cycle begins.
			return span.Span{}, false
		}
		if line, wild := trimWildcard(v); wild {
			// A wildcard names a line of versions rather than a version,
			// which is a range already: 8.1.* runs from 8.1 to 8.2. An
			// operator in front of one is not Composer, so it is not read,
			// and a bare * is every version there is and narrows nothing.
			if op != "" || !span.Numeric(line) {
				return span.Span{}, false
			}
			ceiling, _ := span.Next(line)
			s = s.AtLeast(line).Under(ceiling)
			continue
		}
		// Everything below is arithmetic on a version, so a requirement
		// that is not one is given up on here rather than in each branch.
		// An exclusion is held to it too: one of something that is not a
		// plain release, a pre-release among them, is not read past.
		if !span.Numeric(v) {
			return span.Span{}, false
		}
		if op == "!=" || op == "<>" {
			// Excluding one version leaves the rest of its line, and a
			// cycle is a line of versions, so the cycles the range reaches
			// are the same with it or without it.
			continue
		}
		switch op {
		case "~":
			ceiling, _ := span.AfterLine(v)
			s = s.AtLeast(v).Under(ceiling)
		case "^":
			ceiling, _ := span.AfterCompatible(v)
			s = s.AtLeast(v).Under(ceiling)
		default:
			if op == "==" {
				op = "="
			}
			if op == "" || op == "=" || op == "<=" {
				// Composer pads the shorter version with zeros.
				v = span.Padded(v)
			}
			// Every operator split leaves here is one Narrow reads, and the
			// version it is given has already been found to be numbers, so
			// there is no way for it to refuse.
			s, _ = s.Narrow(op, v)
		}
	}
	if !s.Closed() {
		return span.Span{}, false
	}
	return s, true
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
