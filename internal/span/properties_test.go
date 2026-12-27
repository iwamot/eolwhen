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

// lines are versions whose line runs out in a place worth naming: under a
// major of zero, under nothing but zeros, and at the patch.
var lines = []string{"8", "8.1", "8.1.3", "1", "1.2", "1.2.3", "0.3.0", "0.0.3", "0.0.0", "10.9.10"}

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

// upTo reports whether w is at or below the line the first held segments of
// v name.
func upTo(w, v padded, held int) bool {
	return slices.Compare(w[:held], v[:held]) <= 0
}

// checkAfter holds a function that says where a line runs out to the number
// of segments its reading of a version holds. The ceiling is looked for
// among every version the test knows: what is below it is what is in the
// line or before it, and nothing else.
func checkAfter(t *testing.T, fn func(string) (string, bool), held func(segments int, v padded) int) {
	t.Helper()
	for _, v := range append(everything(), lines...) {
		p, ok := oracle(v)
		got, gotOK := fn(v)
		if gotOK != ok || (!ok && got != "") {
			t.Errorf("(%q) = %q, %v; want ok %v", v, got, gotOK, ok)
		}
		if !ok {
			continue
		}
		n := held(strings.Count(v, ".")+1, p)
		end, ok := oracle(got)
		if !ok || strings.Count(got, ".")+1 != n {
			t.Errorf("(%q) = %q; want a version of %d segments", v, got, n)
			continue
		}
		// The last version of the line is a witness no list has.
		last := p
		for i := n; i < depth; i++ {
			last[i] = 1 << 40
		}
		for _, w := range append(witnesses(), last) {
			if below(w, end) != upTo(w, p, n) {
				t.Errorf("(%q) = %q, which is wrong for %v", v, got, w)
			}
		}
	}
}

func TestNextHoldsEverySegment(t *testing.T) {
	checkAfter(t, Next, func(n int, _ padded) int { return n })
}

func TestAfterLineHoldsAllButTheLastSegment(t *testing.T) {
	checkAfter(t, AfterLine, func(n int, _ padded) int { return max(n-1, 1) })
}

func TestAfterMinorHoldsTheMinorWhereThereIsOne(t *testing.T) {
	checkAfter(t, AfterMinor, func(n int, _ padded) int { return min(n, 2) })
}

func TestAfterCompatibleHoldsTheFirstSegmentThatIsNotZero(t *testing.T) {
	checkAfter(t, AfterCompatible, func(n int, v padded) int {
		if first := slices.IndexFunc(v[:n], func(s int) bool { return s != 0 }); first >= 0 {
			return first + 1
		}
		return n
	})
}

func TestPaddedIsTheSameVersionToThePatch(t *testing.T) {
	for _, v := range append(versions(), lines...) {
		got := Padded(v)
		x, _ := oracle(v)
		y, ok := oracle(got)
		segments := strings.Count(got, ".") + 1
		if !ok || x != y || segments != max(3, strings.Count(v, ".")+1) {
			t.Errorf("Padded(%q) = %q", v, got)
		}
	}
}

// starts are spans to narrow: nothing set, either end alone, and both.
func starts() []Span {
	var out []Span
	for _, from := range []string{"", "0", "6.1", "6.5", "9"} {
		for _, below := range []string{"", "6.1.7", "7", "10"} {
			out = append(out, Span{From: from, Below: below})
		}
	}
	return out
}

// narrowing says which versions a comparison lets through.
type narrowing func(w, v padded, segments int) bool

func floor(w, v padded, _ int) bool   { return !below(w, v) }
func ceiling(w, v padded, _ int) bool { return below(w, v) }
func exact(w, v padded, n int) bool   { return !below(w, v) && upTo(w, v, n) }

// checkNarrowing holds that narrowing a span leaves what the span and the
// comparison both admit, and that it is closed when either of them stops
// somewhere.
func checkNarrowing(t *testing.T, fn func(Span, string) (Span, bool), admits narrowing, closes bool) {
	t.Helper()
	ws := witnesses()
	for _, s := range starts() {
		for _, v := range versions() {
			p, _ := oracle(v)
			n := strings.Count(v, ".") + 1
			got, ok := fn(s, v)
			if !ok {
				t.Errorf("%+v by %q is refused", s, v)
				continue
			}
			if (got.Below != "") != (closes || s.Below != "") {
				t.Errorf("%+v by %q is %+v; want closed %v", s, v, got, closes || s.Below != "")
			}
			for _, w := range ws {
				if want := holds(s, w) && admits(w, p, n); holds(got, w) != want {
					t.Errorf("%+v by %q is %+v, which is wrong for %v", s, v, got, w)
				}
			}
		}
	}
}

func TestAtLeastAdmitsWhatIsNotBelow(t *testing.T) {
	checkNarrowing(t, func(s Span, v string) (Span, bool) { return s.AtLeast(v), true }, floor, false)
}

func TestUnderAdmitsWhatIsBelow(t *testing.T) {
	checkNarrowing(t, func(s Span, v string) (Span, bool) { return s.Under(v), true }, ceiling, true)
}

// TestNarrowAdmitsWhatItsOperatorDoes reads `>` as admitting its own
// version too, the two differing by one no cycle turns on.
func TestNarrowAdmitsWhatItsOperatorDoes(t *testing.T) {
	for _, op := range []struct {
		text   string
		admits narrowing
		closes bool
	}{
		{"", exact, true}, {"=", exact, true}, {">=", floor, false}, {">", floor, false}, {"<", ceiling, true}, {"<=", upTo, true},
	} {
		checkNarrowing(t, func(s Span, v string) (Span, bool) { return s.Narrow(op.text, v) }, op.admits, op.closes)
	}
}

func TestClosedIsACeiling(t *testing.T) {
	for _, s := range spans() {
		if got := s.Closed(); got != (s.Below != "") {
			t.Errorf("%+v.Closed() = %v", s, got)
		}
	}
}

// TestNarrowRefusesWhatItCannotRead covers the operators a manifest has of
// its own, and what is not a version where the version after it is needed.
func TestNarrowRefusesWhatItCannotRead(t *testing.T) {
	for _, s := range starts() {
		for _, op := range []string{"~>", "~", "^", "~=", "!=", "==", "=>", " "} {
			for _, v := range everything() {
				if got, ok := s.Narrow(op, v); ok || got != s {
					t.Errorf("%+v.Narrow(%q, %q) = %+v, %v; want it refused", s, op, v, got, ok)
				}
			}
		}
		for _, op := range []string{"", "=", "<="} {
			for _, v := range probes {
				if got, ok := s.Narrow(op, v); ok || got != s {
					t.Errorf("%+v.Narrow(%q, %q) = %+v, %v; want it refused", s, op, v, got, ok)
				}
			}
		}
	}
}

// TestNumbersReadsEverySegment holds that the numbers are the segments of
// the version, and that a segment too large for one makes the whole of it
// unreadable rather than wrapping.
func TestNumbersReadsEverySegment(t *testing.T) {
	huge := strconv.FormatUint(1<<63, 10)
	for _, v := range append(everything(), huge, "1."+huge, huge+".1", strconv.FormatUint(1<<63-1, 10)+".x") {
		p, ok := oracle(v)
		var want []int
		if ok {
			want = p[:strings.Count(v, ".")+1]
		}
		if got, gotOK := Numbers(v); gotOK != ok || !slices.Equal(got, want) {
			t.Errorf("Numbers(%q) = %v, %v; want %v", v, got, gotOK, want)
		}
	}
	if got, ok := Numbers(strconv.FormatUint(1<<63-1, 10)); !ok || got[0] != 1<<63-1 {
		t.Errorf("Numbers of the largest there is = %v, %v", got, ok)
	}
}

// numbers are the segments of the versions of the grid.
func numbers() [][]int {
	var out [][]int
	for _, v := range grid() {
		p, _ := oracle(v)
		out = append(out, slices.Clone(p[:strings.Count(v, ".")+1]))
	}
	return out
}

func TestSegmentIsZeroPastTheEnd(t *testing.T) {
	for _, parts := range numbers() {
		for i := range depth {
			if got, want := segment(parts, i), append(slices.Clone(parts), make([]int, depth)...)[i]; got != want {
				t.Errorf("segment(%v, %d) = %d; want %d", parts, i, got, want)
			}
		}
	}
}

// TestBumpRaisesOneSegmentAndDropsTheRest reads what comes back as numbers.
func TestBumpRaisesOneSegmentAndDropsTheRest(t *testing.T) {
	for _, parts := range numbers() {
		before := slices.Clone(parts)
		for at := range parts {
			got, ok := oracle(bump(parts, at))
			var want padded
			copy(want[:], parts[:at+1])
			want[at]++
			if !ok || got != want {
				t.Errorf("bump(%v, %d) = %q", parts, at, bump(parts, at))
			}
		}
		if !slices.Equal(parts, before) {
			t.Errorf("bump changed %v to %v", before, parts)
		}
	}
}
