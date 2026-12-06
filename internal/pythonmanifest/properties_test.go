package pythonmanifest

import (
	"strconv"
	"testing"

	pep440 "github.com/aquasecurity/go-pep440-version"
)

// The properties below hold allows to a PEP 440 implementation that shares
// none of its code: whatever that implementation lets a specifier admit
// must lie inside the range allows reads from it, and a specifier it
// refuses to parse must not be read at all. allows may read a range wider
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
func installable() []pep440.Version {
	var out []pep440.Version
	for _, major := range []int{3, 4, 5} {
		for _, minor := range []int{0, 1, 2, 3, 10} {
			base := strconv.Itoa(major) + "." + strconv.Itoa(minor)
			out = append(out, pep440.MustParse(base))
			for _, patch := range []int{0, 1, 9, 10} {
				out = append(out, pep440.MustParse(base+"."+strconv.Itoa(patch)))
			}
		}
		out = append(out, pep440.MustParse(strconv.Itoa(major)))
	}
	return out
}

func TestAllowsHoldsEveryVersionPEP440Admits(t *testing.T) {
	vs := installable()
	for _, spec := range specifiers() {
		s, ok := allows(spec)
		oracle, err := pep440.NewSpecifiers(spec)
		if err != nil {
			if ok {
				t.Errorf("allows(%q) = %q..%q; PEP 440 refuses it: %v", spec, s.From, s.Below, err)
			}
			continue
		}
		if !ok {
			continue
		}
		// An open floor stops nothing, and no release is below 0.
		from, below := pep440.MustParse("0"), pep440.MustParse(s.Below)
		if s.From != "" {
			from = pep440.MustParse(s.From)
		}
		for _, v := range vs {
			if oracle.Check(v) && (v.LessThan(from) || !v.LessThan(below)) {
				t.Errorf("allows(%q) = %q..%q leaves out %s, which PEP 440 admits", spec, s.From, s.Below, v)
			}
		}
	}
}
