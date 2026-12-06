package gemfile

import (
	"strings"

	"github.com/iwamot/eolwhen/internal/span"
)

// allows reads what a gem's requirements let it be: the lowest version they
// admit, and the first version past them.
//
// ok is false when the requirements leave the upper end open, or name
// something this does not read. There is no range to place then, and no
// version either: a gem allowed to be anything from 6.0 upwards will be
// whatever the resolver picked, which is written in the lockfile and not
// here. An exclusion — != 6.1.3 — narrows neither end, and is read past: it
// takes one version out of the middle, and the rest of its line stays.
func allows(reqs []string) (span.Span, bool) {
	if len(reqs) == 0 {
		return span.Span{}, false
	}
	var s span.Span
	for _, req := range reqs {
		op, v := split(req)
		// Everything below is arithmetic on a version, so a requirement
		// that is not one is given up on here rather than in each branch.
		// An exclusion is held to it too: one of something that is not a
		// plain release, a pre-release among them, is not read past.
		if !span.Numeric(v) {
			return span.Span{}, false
		}
		if op == "!=" {
			// Excluding one version leaves the rest of its line, and a
			// cycle is a line of versions, so the cycles the range reaches
			// are the same with it or without it.
			continue
		}
		switch op {
		case "~>":
			ceiling, _ := span.AfterLine(v)
			s = s.AtLeast(v).Under(ceiling)
		default:
			if op == "" || op == "=" || op == "<=" {
				// RubyGems pads the shorter version with zeros.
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

// split reads a requirement as its operator and its version. A requirement
// with no operator is an exact version, which is what a Gemfile written from
// a lockfile looks like.
func split(req string) (op, v string) {
	req = strings.TrimSpace(req)
	for _, o := range []string{"~>", ">=", "<=", "!=", ">", "<", "="} {
		if rest, found := strings.CutPrefix(req, o); found {
			return o, strings.TrimSpace(rest)
		}
	}
	return "", req
}
