package span

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The properties below read every bound against an oracle that knows
// nothing of this package: a version is ASCII digits between dots, read a
// digit at a time, and a bound is compared as if padded with zeros to a
// fixed depth. Ranges are checked by looking for a version that lies in
// them, among every version the test knows, rather than by comparing ends.

// depth is deeper than any version spelled below, so padding to it never
// cuts a segment off.
const depth = 5

type padded [depth]int

// oracle reads v as numbers, or reports that it is not a version.
func oracle(v string) (padded, bool) {
	var out padded
	parts := strings.Split(v, ".")
	if v == "" || len(parts) > depth {
		return out, false
	}
	for i, part := range parts {
		if part == "" || len(part) > 18 {
			return out, false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return out, false
			}
			out[i] = out[i]*10 + int(r-'0')
		}
	}
	return out, true
}

func below(a, b padded) bool { return slices.Compare(a[:], b[:]) < 0 }

// grid is every version of one or two segments drawn from 0, 1, 9 and 10:
// 1 and 10 share a first character, and 10 sorts before 9 as text.
func grid() []string {
	segs := []string{"0", "1", "9", "10"}
	out := slices.Clone(segs)
	for _, a := range segs {
		for _, b := range segs {
			out = append(out, a+"."+b)
		}
	}
	return out
}

// literals are the versions the examples this replaced were written with,
// at depths the grid does not reach and with a zero written out.
var literals = []string{
	"6", "6.0", "6.1", "6.1.0", "6.1.1", "6.1.2", "6.2", "6.9", "6.10",
	"7", "7.0", "5.2", "5.3", "3.0", "3.1", "3.2.0", "3.3", "4.0", "4.2",
	"4.2.1", "8.0", "9.0", "10", "18", "18.0.0", "18.1.0", "18.9.0", "19",
	"2.7", "6.1.7.6", "01", "007.1",
}

// probes are not versions: nothing, words, a pre-release, an empty or
// negative segment, a sign, a space, a digit from another script, an
// underscore, hex, and a segment too large to be a number.
var probes = []string{
	"", "latest", "next", "7.1.0.rc1", "6..1", ".1", "1.", "6.-1",
	"+1", "-0", "+4.2", "1.+2", " 1", "1 ", "٤", "1_0", "0x1",
	"99999999999999999999",
}

func versions() []string { return slices.Concat(grid(), literals) }

func everything() []string { return slices.Concat(versions(), probes) }

func TestNumericIsDigitsBetweenDots(t *testing.T) {
	for _, v := range everything() {
		_, want := oracle(v)
		if got := Numeric(v); got != want {
			t.Errorf("Numeric(%q) = %v; want %v", v, got, want)
		}
	}
}

func TestLowerComparesBoundsPaddedWithZeros(t *testing.T) {
	all := everything()
	for _, a := range all {
		for _, b := range all {
			x, okA := oracle(a)
			y, okB := oracle(b)
			want := okA && okB && below(x, y)
			if got := Lower(a, b); got != want {
				t.Errorf("Lower(%q, %q) = %v; want %v", a, b, got, want)
			}
		}
	}
}

// spans is every span whose ends are drawn from the versions, with either
// end left open.
func spans() []Span {
	ends := append([]string{""}, versions()...)
	var out []Span
	for _, from := range ends {
		for _, below := range ends {
			out = append(out, Span{From: from, Below: below})
		}
	}
	return out
}

// holds reports whether the span admits v: an open end stops nothing.
func holds(s Span, v padded) bool {
	if s.From != "" {
		from, _ := oracle(s.From)
		if below(v, from) {
			return false
		}
	}
	if s.Below != "" {
		end, _ := oracle(s.Below)
		if !below(v, end) {
			return false
		}
	}
	return true
}

// witnesses are versions to look for in a range. Where a range whose ends
// are among them admits anything, it admits one of its own ends or zero,
// so these are enough to decide it.
func witnesses() []padded {
	var out []padded
	for _, v := range append(versions(), "0") {
		p, _ := oracle(v)
		out = append(out, p)
	}
	return out
}

// admitted marks the witnesses a span holds.
func admitted(s Span, ws []padded) []bool {
	out := make([]bool, len(ws))
	for i, w := range ws {
		out[i] = holds(s, w)
	}
	return out
}

func any(xs []bool) bool { return slices.Contains(xs, true) }

func TestEmptyIsAClosedSpanAdmittingNothing(t *testing.T) {
	ws := witnesses()
	for _, s := range spans() {
		want := s.From != "" && s.Below != "" && !any(admitted(s, ws))
		if got := s.Empty(); got != want {
			t.Errorf("%+v.Empty() = %v; want %v", s, got, want)
		}
	}
}

// TestMeetsIsAVersionInBoth reads the second range the way a cycle is one:
// it starts below where it ends.
func TestMeetsIsAVersionInBoth(t *testing.T) {
	ws := witnesses()
	type cycle struct {
		lo, end string
		in      []bool
	}
	var cycles []cycle
	for _, lo := range versions() {
		for _, end := range versions() {
			x, _ := oracle(lo)
			y, _ := oracle(end)
			if below(x, y) {
				cycles = append(cycles, cycle{lo, end, admitted(Span{From: lo, Below: end}, ws)})
			}
		}
	}
	for _, s := range spans() {
		in := admitted(s, ws)
		for _, c := range cycles {
			want := false
			for i := range ws {
				if in[i] && c.in[i] {
					want = true
					break
				}
			}
			if got := s.Meets(c.lo, c.end); got != want {
				t.Errorf("%+v.Meets(%q, %q) = %v; want %v", s, c.lo, c.end, got, want)
			}
		}
	}
}

func TestPrecedesIsEveryVersionBelow(t *testing.T) {
	ws := witnesses()
	for _, s := range spans() {
		for _, v := range versions() {
			p, _ := oracle(v)
			// Nothing the span admits may reach v; v itself is the witness
			// where something does. A span with no ceiling reaches past
			// every version, and one that is empty — closed at both ends
			// with nothing between — has no version to be below v. An open
			// floor is not a bound, so `<0` is not empty.
			candidates := slices.Concat(ws, []padded{p})
			in := admitted(s, candidates)
			reaches := false
			for i, w := range candidates {
				if in[i] && !below(w, p) {
					reaches = true
				}
			}
			empty := s.From != "" && !any(in)
			want := s.Below != "" && !empty && !reaches
			if got := s.Precedes(v); got != want {
				t.Errorf("%+v.Precedes(%q) = %v; want %v", s, v, got, want)
			}
		}
	}
}

func TestNextIsTheFirstVersionPastAtTheSameDepth(t *testing.T) {
	for _, v := range everything() {
		p, ok := oracle(v)
		got, gotOK := Next(v)
		if gotOK != ok {
			t.Errorf("Next(%q) ok = %v; want %v", v, gotOK, ok)
			continue
		}
		if !ok {
			continue
		}
		n := strings.Count(v, ".")
		want := p
		want[n]++
		next, _ := oracle(got)
		if next != want || strings.Count(got, ".") != n {
			t.Errorf("Next(%q) = %q; want %v at the same depth", v, got, want[:n+1])
		}
	}
}

// A segment of numbers the grid produces is never this large, but the
// arithmetic must still refuse one rather than wrap.
func TestTooLargeIsNotANumber(t *testing.T) {
	huge := strconv.FormatUint(1<<63, 10)
	for _, v := range []string{huge, "1." + huge} {
		if Numeric(v) {
			t.Errorf("Numeric(%q) = true; want false", v)
		}
	}
}
