package cycle

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/span"
)

// The properties below check every version in a small grid against every
// cycle list in a handful, so the whole domain is exercised on each run.
// The segments 1 and 10, and 9 and 10, are there because text and numbers
// disagree on them: "10" starts with "1", and "10" sorts before "9".
var gridSegments = []int{0, 1, 9, 10}

// grid is every version of one up to depth segments drawn from
// gridSegments.
func grid(depth int) [][]int {
	var out [][]int
	var walk func(prefix []int)
	walk = func(prefix []int) {
		if len(prefix) > 0 {
			out = append(out, slices.Clone(prefix))
		}
		if len(prefix) == depth {
			return
		}
		for _, n := range gridSegments {
			walk(append(prefix, n))
		}
	}
	walk(nil)
	return out
}

func spell(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ".")
}

func spellAll(vs [][]int) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = spell(v)
	}
	return out
}

// cycleLists are shaped like the catalogs a product has: flat majors,
// major.minor lines, lines of mixed depth, cycles nested under one another,
// segments written with a leading zero as Ubuntu numbers its releases, and
// names that are words. One list starts at 9 and 10 alone, so its oldest is
// not also first as text.
var cycleLists = [][]string{
	{"22.04", "18.04", "14.10", "14.04"},
	{"1", "1.21"},
	{"10", "9", "1", "0"},
	{"10.1", "10.0", "9.10", "9.9", "9.1", "1.10", "1.9", "1.1"},
	{"10.1", "10.0", "9.10", "9.9"},
	{"1", "1.10", "1.10.1", "9", "9.1"},
	{"10", "9.10", "9.1", "1"},
	{"1.10.1", "1.10.0", "1.9", "1.1"},
	{"10.0", "9.x", "next", "1.0"},
	nil,
	// What real products have, at the depths they number them.
	{"3.14", "3.13", "3.12", "3.11", "3.10", "3.9", "3.1", "2.7"},
	{"8.1", "8.0", "7.2", "7.1", "7.0", "6.1", "6.0", "5.2"},
	{"5.2", "5.1", "5.0", "4.2", "4.1", "4.0"},
	{"26", "24", "22", "21", "20", "19", "18", "17", "14"},
	{"1.25", "1.24", "1.21", "1.16", "1.13", "1.12"},
	{"8.0", "7.4", "7.2", "7.0"},
	{"macos-15", "ubuntu-24.04", "windows-2025"},
}

// probes are versions the grid does not produce: nothing, a leading dot,
// words, a word after a number, segments written with a leading zero, and
// versions of real products whose segments the grid's do not reach.
var probes = []string{
	"", ".9", ".10", "latest", "9.x", "9.x.1", "next", "bookworm", "macos-15",
	"14.04", "14.10", "22.04", "18.04.6",
	"3.9.10", "3.10.2", "3.1.4", "4.0.1", "14.19.0", "22", "16.04", "3", "7", "8",
	"20", "3.12", "2.5", "windows-2019", "ubuntu-24.04",
	"2.7", "3.1", "3.2", "3.2.1", "3.10", "4.0", "1.2", "1.2.3", "1.21.5",
	// A sign, a space or a digit from another script is not a number here,
	// however a parser of numbers might read it.
	"+9", "-0", "+1.10", "1.+9", " 9", "9 ", "٩", "1_0",
}

func versions() []string { return append(spellAll(grid(3)), probes...) }

// numeric reads a cycle as numbers, or reports that a word is in it. A
// number is ASCII digits and nothing else, read one digit at a time.
func numeric(s string) ([]int, bool) {
	if s == "" {
		return nil, false
	}
	var out []int
	for part := range strings.SplitSeq(s, ".") {
		if part == "" {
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

// Under a cycle means being the cycle or one of the versions it names: the
// cycle's text, followed by nothing or by a dot.
func under(v, c string) bool {
	return c != "" && (v == c || strings.HasPrefix(v, c+"."))
}

func TestMatchIsTheDeepestCycleAVersionIsUnder(t *testing.T) {
	for _, cycles := range cycleLists {
		for _, v := range versions() {
			want := ""
			for _, c := range cycles {
				if under(v, c) && len(c) > len(want) {
					want = c
				}
			}
			got, ok := Match(v, cycles)
			if got != want || ok != (want != "") {
				t.Errorf("Match(%q, %v) = %q, %v; want %q", v, cycles, got, ok, want)
			}
		}
	}
}

func TestCoveringCountsTheCyclesUnderAVersion(t *testing.T) {
	for _, cycles := range cycleLists {
		for _, v := range versions() {
			want := 0
			for _, c := range cycles {
				if c != v && under(c, v) {
					want++
				}
			}
			if got := Covering(v, cycles); got != want {
				t.Errorf("Covering(%q, %v) = %d; want %d", v, cycles, got, want)
			}
		}
	}
}

func TestOldestIsTheLowestNumberedCycle(t *testing.T) {
	for _, cycles := range cycleLists {
		// Nested cycles — 8 and 8.1 — have no lowest by number, so a list
		// with them is left out.
		if slices.ContainsFunc(cycles, func(a string) bool {
			return slices.ContainsFunc(cycles, func(b string) bool { return a != b && under(b, a) })
		}) {
			continue
		}
		// Every order a catalog could list them in gives the same answer.
		reversed := slices.Clone(cycles)
		slices.Reverse(reversed)
		for _, order := range [][]string{cycles, reversed} {
			want, best := "", []int(nil)
			for _, c := range order {
				if n, ok := numeric(c); ok && (best == nil || slices.Compare(n, best) < 0) {
					want, best = c, n
				}
			}
			got, ok := Oldest(order)
			if got != want || ok != (want != "") {
				t.Errorf("Oldest(%v) = %q, %v; want %q", order, got, ok, want)
			}
		}
	}
}

func TestBeforeComparesTheSegmentsBothVersionsHave(t *testing.T) {
	vs := versions()
	for _, a := range vs {
		for _, b := range vs {
			x, okA := numeric(a)
			y, okB := numeric(b)
			// A version that runs out where the other goes on covers it, so
			// only the segments both have are compared.
			n := min(len(x), len(y))
			want := okA && okB && slices.Compare(x[:n], y[:n]) < 0
			if got := Before(a, b); got != want {
				t.Errorf("Before(%q, %q) = %v; want %v", a, b, got, want)
			}
		}
	}
}

// within reads a span the way a requirement means it: from its floor,
// inclusive, up to its ceiling, exclusive, with each bound padded with zeros
// and an unset end stopping nothing. A bound that is a word holds nothing.
func within(v []int, s span.Span) bool {
	pad := func(x []int, n int) []int {
		out := slices.Clone(x)
		for len(out) < n {
			out = append(out, 0)
		}
		return out
	}
	if s.Below != "" {
		below, ok := numeric(s.Below)
		n := max(len(v), len(below))
		if !ok || slices.Compare(pad(v, n), pad(below, n)) >= 0 {
			return false
		}
	}
	if s.From != "" {
		from, ok := numeric(s.From)
		n := max(len(v), len(from))
		if !ok || slices.Compare(pad(v, n), pad(from, n)) < 0 {
			return false
		}
	}
	return true
}

// ends are the bounds a manifest's requirements come to for the products
// above, with one end left open, and with a word where a bound should be.
var ends = []span.Span{
	{From: "6.1.0", Below: "6.2"}, {From: "6.1", Below: "7"}, {From: "6.1.7.6", Below: "6.1.7.7"},
	{From: "17.0.0", Below: "18"}, {From: "4.2", Below: "4.3"}, {From: "6.1.4", Below: "6.2"},
	{From: "6", Below: "7"}, {From: "5.0.0", Below: "6"}, {From: "0", Below: "99"},
	{From: "3.0", Below: "3.1"}, {From: "9.0", Below: "10"}, {From: "15", Below: "16"},
	{Below: "5.3"}, {Below: "6.2"}, {From: "6.1.0"}, {From: "8.1"}, {From: "99"}, {},
	{From: "latest", Below: "6.2"}, {From: "6.1", Below: "latest"}, {From: "18.9.0", Below: "18.1.0"},
}

func TestSoleIsTheOneCycleAnAllowedVersionIsUnder(t *testing.T) {
	bounds := spellAll(grid(2))
	spans := slices.Clone(ends)
	for _, from := range append(bounds, "") {
		for _, below := range bounds {
			spans = append(spans, span.Span{From: from, Below: below})
		}
	}
	for _, cycles := range cycleLists {
		// Versions under each cycle are candidates too, so a cycle whose
		// segments the grid does not reach — 1.21 — has versions to count.
		candidates := spellAll(grid(4))
		// So are the floors, a range of one version holding nothing else.
		for _, s := range ends {
			candidates = append(candidates, s.From)
		}
		for _, c := range cycles {
			for _, suffix := range []string{"", ".0", ".1", ".9", ".10"} {
				candidates = append(candidates, c+suffix)
			}
		}
		for _, s := range spans {
			var reached []string
			for _, c := range cycles {
				if slices.ContainsFunc(candidates, func(v string) bool {
					n, ok := numeric(v)
					return ok && under(v, c) && within(n, s)
				}) {
					reached = append(reached, c)
				}
			}
			want := ""
			if len(reached) == 1 {
				want = reached[0]
			}
			got, ok := Sole(s, cycles)
			if got != want || ok != (want != "") {
				t.Errorf("Sole(%+v, %v) = %q, %v; want %q (reached %v)", s, cycles, got, ok, want, reached)
			}
		}
	}
}

func TestSegmentsJoinBackIntoTheVersion(t *testing.T) {
	for _, v := range versions() {
		got := segments(v)
		// Nothing, and a version that starts with a dot, have none.
		if v == "" || v[0] == '.' {
			if got != nil {
				t.Errorf("segments(%q) = %q; want none", v, got)
			}
			continue
		}
		if strings.Join(got, ".") != v || len(got) != strings.Count(v, ".")+1 {
			t.Errorf("segments(%q) = %q", v, got)
		}
	}
}

func TestLessComparesTheSegmentsBothHave(t *testing.T) {
	for _, x := range grid(3) {
		for _, y := range grid(3) {
			n := min(len(x), len(y))
			if got, want := less(x, y), slices.Compare(x[:n], y[:n]) < 0; got != want {
				t.Errorf("less(%v, %v) = %v; want %v", x, y, got, want)
			}
		}
	}
}
