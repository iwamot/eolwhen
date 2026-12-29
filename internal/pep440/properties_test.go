package pep440

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	library "github.com/aquasecurity/go-pep440-version"

	"github.com/iwamot/eolwhen/internal/spantest"
)

// The properties below hold Allows to a PEP 440 implementation that shares
// none of its code: whatever that implementation lets a specifier admit
// must lie inside the range Allows reads from it, and a specifier it
// refuses to parse must not be read at all. Allows may read a range wider
// than PEP 440's, since `>` is read as `>=` and an exclusion as nothing; it
// may never read one narrower, because a version left out of it is a cycle
// left out of the answer.

var operators = []string{"==", "!=", ">=", "<=", ">", "<", "~=", "==="}

// clauseVersions are the versions a clause is written with: one, two and
// three segments, wildcards on each, the v PEP 440 allows in front, a
// pre-release, a local version, and what PEP 440 does not write at all — a
// sign, a word, nothing.
var clauseVersions = []string{
	"4", "4.2", "4.2.0", "4.2.9", "4.*", "4.2.*", "v4.2", " 4.2",
	"4.2.0b1", "4.2+local", "+4.2", "-4", "x", "",
}

func specifiers() []string {
	var clauses []string
	for _, op := range operators {
		for _, v := range clauseVersions {
			clauses = append(clauses, op+v)
		}
	}
	out := append([]string{}, clauses...)
	for _, a := range clauses {
		for _, b := range clauses {
			out = append(out, a+","+b)
		}
	}
	return out
}

// installable are final releases around the versions the clauses name, at
// every depth a release is written with.
func installable() []library.Version {
	var out []library.Version
	for _, major := range []int{3, 4, 5} {
		for _, minor := range []int{0, 1, 2, 3, 10} {
			base := strconv.Itoa(major) + "." + strconv.Itoa(minor)
			out = append(out, library.MustParse(base))
			for _, patch := range []int{0, 1, 9, 10} {
				out = append(out, library.MustParse(base+"."+strconv.Itoa(patch)))
			}
		}
		out = append(out, library.MustParse(strconv.Itoa(major)))
	}
	return out
}

func TestAllowsHoldsEveryVersionPEP440Admits(t *testing.T) {
	vs := installable()
	for _, spec := range specifiers() {
		s, ok := Allows(spec)
		oracle, err := library.NewSpecifiers(spec)
		if err != nil {
			if ok {
				t.Errorf("Allows(%q) = %q..%q; PEP 440 refuses it: %v", spec, s.From, s.Below, err)
			}
			continue
		}
		if !ok {
			continue
		}
		// An open floor stops nothing, and no release is below 0.
		from, below := library.MustParse("0"), library.MustParse(s.Below)
		if s.From != "" {
			from = library.MustParse(s.From)
		}
		for _, v := range vs {
			if oracle.Check(v) && (v.LessThan(from) || !v.LessThan(below)) {
				t.Errorf("Allows(%q) = %q..%q leaves out %s, which PEP 440 admits", spec, s.From, s.Below, v)
			}
		}
	}
}

// compatible is `~=`, which PEP 440 gives at least two segments.
func compatible(bound []int) spantest.Admits {
	if len(bound) < 2 {
		return nil
	}
	return spantest.Tilde(bound)
}

var pep440Ops = []spantest.Op{
	{Text: "==", Means: spantest.Exactly, Wild: spantest.Under},
	{Text: "!=", Means: spantest.Except, Edge: true},
	{Text: ">=", Means: spantest.AtLeast},
	{Text: ">", Means: spantest.Above, Edge: true},
	{Text: "<=", Means: spantest.UpTo},
	{Text: "<", Means: spantest.Below},
	{Text: "~=", Means: compatible},
	{Text: "==="},
	{Text: ""},
}

// TestAllowsHoldsNothingPEP440DoesNotAdmit is the other side of the property
// above: which specifiers are read at all, and that the range read from one
// is no wider than it.
func TestAllowsHoldsNothingPEP440DoesNotAdmit(t *testing.T) {
	versions := append([]string{"5", "3.9", "4.2.1", "0.3.0", "x.*", "1.26.0"}, clauseVersions...)
	// PEP 440 allows the space the oracle above is given in one version.
	versions = slices.DeleteFunc(versions, func(v string) bool { return strings.HasPrefix(v, " ") })
	clauses := spantest.Clauses(pep440Ops, versions, "v", "*")
	check := func(cs ...spantest.Clause) {
		for _, space := range []string{"", " "} {
			for _, sep := range []string{",", ", "} {
				var written []string
				for _, c := range cs {
					written = append(written, c.Op+space+c.Version)
				}
				specifier := strings.Join(written, sep)
				got, ok := Allows(specifier)
				spantest.Check(t, specifier, got, ok, cs...)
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

// TestSplitTakesTheOperatorOffTheFront joins every operator, space and
// version, with the v PEP 440 allows and without it. A version is trimmed
// of space only behind an operator.
func TestSplitTakesTheOperatorOffTheFront(t *testing.T) {
	for _, op := range []string{"", "==", "===", "!=", ">", ">=", "<", "<=", "~="} {
		for _, v := range []string{"4.2.0", "4", "4.2.*", "4.2.0b1", ""} {
			for _, space := range []string{"", " ", "  "} {
				if op == "" && space != "" {
					continue
				}
				for _, written := range []string{v, "v" + v} {
					clause := op + space + written
					if gotOp, gotV := split(clause); gotOp != op || gotV != v {
						t.Errorf("split(%q) = %q, %q; want %q, %q", clause, gotOp, gotV, op, v)
					}
				}
			}
		}
	}
}

func TestComparisonRespellsEqualityAlone(t *testing.T) {
	for _, op := range []string{"", "=", "==", "===", "!=", ">", ">=", "<", "<=", "~="} {
		want := op
		if op == "==" {
			want = "="
		}
		if got := Comparison(op); got != want {
			t.Errorf("Comparison(%q) = %q; want %q", op, got, want)
		}
	}
}

// TestIsIsAnOperatorInFront puts everything a line may start with in front of
// what may follow it.
func TestIsIsAnOperatorInFront(t *testing.T) {
	for _, rest := range []string{"", "3.12", " 3.12", "x", ",<3"} {
		for _, op := range operators {
			if !Is(op + rest) {
				t.Errorf("Is(%q) = false", op+rest)
			}
		}
		for _, front := range []string{"", "=", "~", "!", "^", "3.12", "3.12>=", "python>=", " >="} {
			if Is(front + rest) {
				t.Errorf("Is(%q) = true", front+rest)
			}
		}
	}
}
