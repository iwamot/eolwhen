package span

import (
	"math"
	"slices"
	"strconv"
	"testing"
)

// The largest number there is, and the one after it.
var (
	largest  = strconv.Itoa(math.MaxInt)
	tooLarge = "9223372036854775808"
)

func TestClosed(t *testing.T) {
	for _, tt := range []struct {
		s    Span
		want bool
	}{
		{Span{}, false},
		{Span{From: "6.0"}, false},
		{Span{Below: "7"}, true},
		{Span{From: "6.0", Below: "7"}, true},
		{Span{From: "7", Below: "6"}, true},
	} {
		if got := tt.s.Closed(); got != tt.want {
			t.Errorf("%+v.Closed() = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestAtLeast(t *testing.T) {
	for _, tt := range []struct {
		s    Span
		v    string
		want Span
	}{
		{Span{}, "6.0", Span{From: "6.0"}},
		{Span{From: "6.0", Below: "7"}, "6.1", Span{From: "6.1", Below: "7"}},
		{Span{From: "6.1"}, "6.0", Span{From: "6.1"}},
		// The same version, written with and without its zeros.
		{Span{From: "6.1"}, "6.1.0", Span{From: "6.1"}},
		// As numbers, 10 is above 9.
		{Span{From: "3.9"}, "3.10", Span{From: "3.10"}},
		{Span{From: "3.10"}, "3.9", Span{From: "3.10"}},
		// A floor above the ceiling stays, for Empty to find.
		{Span{Below: "7"}, "8", Span{From: "8", Below: "7"}},
		{Span{From: "6"}, "beta", Span{From: "6"}},
		{Span{From: "6"}, "", Span{From: "6"}},
		{Span{}, "", Span{}},
	} {
		if got := tt.s.AtLeast(tt.v); got != tt.want {
			t.Errorf("%+v.AtLeast(%q) = %+v, want %+v", tt.s, tt.v, got, tt.want)
		}
	}
}

func TestUnder(t *testing.T) {
	for _, tt := range []struct {
		s    Span
		v    string
		want Span
	}{
		{Span{}, "7", Span{Below: "7"}},
		{Span{From: "6", Below: "8"}, "7", Span{From: "6", Below: "7"}},
		{Span{Below: "7"}, "8", Span{Below: "7"}},
		{Span{Below: "7"}, "7.0", Span{Below: "7"}},
		{Span{Below: "3.10"}, "3.9", Span{Below: "3.9"}},
		{Span{Below: "3.9"}, "3.10", Span{Below: "3.9"}},
		{Span{From: "8"}, "7", Span{From: "8", Below: "7"}},
		{Span{Below: "7"}, "beta", Span{Below: "7"}},
		{Span{Below: "7"}, "", Span{Below: "7"}},
		{Span{}, "", Span{}},
	} {
		if got := tt.s.Under(tt.v); got != tt.want {
			t.Errorf("%+v.Under(%q) = %+v, want %+v", tt.s, tt.v, got, tt.want)
		}
	}
}

func TestNarrow(t *testing.T) {
	for _, tt := range []struct {
		s     Span
		op, v string
		want  Span
		ok    bool
	}{
		{Span{}, "", "6.1.4", Span{"6.1.4", "6.1.5"}, true},
		{Span{}, "=", "6.1.4", Span{"6.1.4", "6.1.5"}, true},
		{Span{}, "=", "6", Span{"6", "7"}, true},
		{Span{}, ">=", "6.0", Span{From: "6.0"}, true},
		{Span{}, ">", "6.0", Span{From: "6.0"}, true},
		{Span{}, "<", "7", Span{Below: "7"}, true},
		{Span{}, "<=", "7.0.1", Span{Below: "7.0.2"}, true},
		// What was there stays where it is narrower.
		{Span{"6", "7"}, ">=", "5", Span{"6", "7"}, true},
		{Span{"6", "7"}, "<", "8", Span{"6", "7"}, true},
		{Span{"6", "7"}, "=", "6.1", Span{"6.1", "6.2"}, true},
		{Span{"6", "7"}, ">", "6.1", Span{"6.1", "7"}, true},
		// An equality needs the version after, and there is none.
		{Span{"6", "7"}, "=", "beta", Span{"6", "7"}, false},
		{Span{"6", "7"}, "<=", "", Span{"6", "7"}, false},
		{Span{"6", "7"}, "", largest, Span{"6", "7"}, false},
		// Each manifest reads its own operators.
		{Span{"6", "7"}, "~>", "6.1", Span{"6", "7"}, false},
		{Span{"6", "7"}, "^", "6.1", Span{"6", "7"}, false},
		{Span{"6", "7"}, "==", "6.1", Span{"6", "7"}, false},
		{Span{"6", "7"}, "!=", "6.1", Span{"6", "7"}, false},
	} {
		if got, ok := tt.s.Narrow(tt.op, tt.v); got != tt.want || ok != tt.ok {
			t.Errorf("%+v.Narrow(%q, %q) = %+v, %v, want %+v, %v", tt.s, tt.op, tt.v, got, ok, tt.want, tt.ok)
		}
	}
}

func TestEmpty(t *testing.T) {
	for _, tt := range []struct {
		s    Span
		want bool
	}{
		{Span{}, false},
		{Span{From: "6"}, false},
		{Span{Below: "6"}, false},
		{Span{"6", "7"}, false},
		{Span{"3.9", "3.10"}, false},
		{Span{"18.9.0", "18.1.0"}, true},
		{Span{"3.10", "3.9"}, true},
		{Span{"6", "6"}, true},
		{Span{"6", "6.0"}, true},
	} {
		if got := tt.s.Empty(); got != tt.want {
			t.Errorf("%+v.Empty() = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestMeets(t *testing.T) {
	for _, tt := range []struct {
		s         Span
		lo, below string
		want      bool
	}{
		{Span{"6.1.0", "6.2"}, "6.1", "6.2", true},
		{Span{"6.0", "7"}, "6.1", "6.2", true},
		{Span{"6.1.4", "6.1.5"}, "6.1", "6.2", true},
		// One that only touches the end of the other.
		{Span{"6.2", "7"}, "6.1", "6.2", false},
		{Span{"6.0", "6.1"}, "6.1", "6.2", false},
		{Span{"7", "8"}, "6.1", "6.2", false},
		{Span{"5", "6"}, "6.1", "6.2", false},
		// An end nothing has set stops nothing.
		{Span{}, "6.1", "6.2", true},
		{Span{From: "6.0"}, "6.1", "6.2", true},
		{Span{From: "6.2"}, "6.1", "6.2", false},
		{Span{Below: "7"}, "6.1", "6.2", true},
		{Span{Below: "6.1"}, "6.1", "6.2", false},
		// One that allows nothing meets nothing.
		{Span{"6.1.9", "6.1.1"}, "6.1", "6.2", false},
	} {
		if got := tt.s.Meets(tt.lo, tt.below); got != tt.want {
			t.Errorf("%+v.Meets(%q, %q) = %v, want %v", tt.s, tt.lo, tt.below, got, tt.want)
		}
	}
}

func TestPrecedes(t *testing.T) {
	for _, tt := range []struct {
		s    Span
		v    string
		want bool
	}{
		{Span{"3.0", "3.1"}, "4.0", true},
		{Span{"3.0", "4"}, "4.0", true},
		{Span{"3.0", "4.1"}, "4.0", false},
		{Span{"4.0", "4.1"}, "4.0", false},
		{Span{"3.9", "3.10"}, "3.10", true},
		{Span{Below: "4"}, "4.0", true},
		{Span{From: "3.0"}, "4.0", false},
		{Span{}, "4.0", false},
		{Span{"3.5", "3.1"}, "4.0", false},
	} {
		if got := tt.s.Precedes(tt.v); got != tt.want {
			t.Errorf("%+v.Precedes(%q) = %v, want %v", tt.s, tt.v, got, tt.want)
		}
	}
}

func TestNext(t *testing.T) {
	for _, tt := range []struct {
		v, want string
		ok      bool
	}{
		{"6.1.7.6", "6.1.7.7", true},
		{"6.1", "6.2", true},
		{"3.9", "3.10", true},
		{"0", "1", true},
		{"6.09", "6.10", true},
		{largest, "", false},
		{"1." + largest, "", false},
		{"", "", false},
		{"6.x", "", false},
	} {
		if got, ok := Next(tt.v); got != tt.want || ok != tt.ok {
			t.Errorf("Next(%q) = %q, %v, want %q, %v", tt.v, got, ok, tt.want, tt.ok)
		}
	}
}

// RubyGems gives ~> 2.2 as >= 2.2, < 3 and ~> 2.2.0 as >= 2.2.0, < 2.3; the
// examples of Composer's ~ and PEP 440's ~= are the same.
func TestAfterLine(t *testing.T) {
	for _, tt := range []struct {
		v, want string
		ok      bool
	}{
		{"2.2", "3", true},
		{"2.2.0", "2.3", true},
		{"1.4.5.0", "1.4.6", true},
		{"6", "7", true},
		{"0.0.3", "0.1", true},
		{largest + ".1", "", false},
		{"", "", false},
		{"2.2rc1", "", false},
	} {
		if got, ok := AfterLine(tt.v); got != tt.want || ok != tt.ok {
			t.Errorf("AfterLine(%q) = %q, %v, want %q, %v", tt.v, got, ok, tt.want, tt.ok)
		}
	}
}

// The documentation of npm's semver gives ~1.2.3 as <1.3.0-0, ~1.2 as
// <1.3.0-0, ~1 as <2.0.0-0 and ~0 as <1.0.0-0.
func TestAfterMinor(t *testing.T) {
	for _, tt := range []struct {
		v, want string
		ok      bool
	}{
		{"1.2.3", "1.3", true},
		{"1.2", "1.3", true},
		{"1", "2", true},
		{"0.2.3", "0.3", true},
		{"0", "1", true},
		{"1." + largest, "", false},
		{"", "", false},
		{"x", "", false},
	} {
		if got, ok := AfterMinor(tt.v); got != tt.want || ok != tt.ok {
			t.Errorf("AfterMinor(%q) = %q, %v, want %q, %v", tt.v, got, ok, tt.want, tt.ok)
		}
	}
}

// The documentation of npm's semver gives ^1.2.3 as <2.0.0-0, ^0.2.3 as
// <0.3.0-0, ^0.0.3 as <0.0.4-0, ^0.0 as <0.1.0-0 and ^0.x as <1.0.0-0.
func TestAfterCompatible(t *testing.T) {
	for _, tt := range []struct {
		v, want string
		ok      bool
	}{
		{"1.2.3", "2", true},
		{"8.1", "9", true},
		{"18", "19", true},
		{"0.2.3", "0.3", true},
		{"0.0.3", "0.0.4", true},
		{"0.0", "0.1", true},
		{"0", "1", true},
		{"0.0.0", "0.0.1", true},
		{largest, "", false},
		{"", "", false},
		{"1.2.3-beta.2", "", false},
	} {
		if got, ok := AfterCompatible(tt.v); got != tt.want || ok != tt.ok {
			t.Errorf("AfterCompatible(%q) = %q, %v, want %q, %v", tt.v, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPadded(t *testing.T) {
	for _, tt := range []struct{ v, want string }{
		{"4", "4.0.0"},
		{"4.2", "4.2.0"},
		{"4.2.1", "4.2.1"},
		{"4.2.1.3", "4.2.1.3"},
		{"", ".0.0"},
	} {
		if got := Padded(tt.v); got != tt.want {
			t.Errorf("Padded(%q) = %q, want %q", tt.v, got, tt.want)
		}
	}
}

func TestNumeric(t *testing.T) {
	for _, tt := range []struct {
		v    string
		want bool
	}{
		{"6.1.7.6", true},
		{"6", true},
		{"", false},
		{"7.1.0.rc1", false},
		{"bookworm", false},
	} {
		if got := Numeric(tt.v); got != tt.want {
			t.Errorf("Numeric(%q) = %v, want %v", tt.v, got, tt.want)
		}
	}
}

func TestLower(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"6.0", "6.1", true},
		{"6.1", "6.0", false},
		{"3.9", "3.10", true},
		{"3.10", "3.9", false},
		// The shorter is padded with zeros.
		{"6.1", "6.1.0", false},
		{"6.1.0", "6.1", false},
		{"6.1", "6.1.1", true},
		{"6.1.1", "6.1", false},
		{"6.1.1", "7", true},
		{"06", "6", false},
		{"", "6", false},
		{"6", "beta", false},
		{"beta", "6", false},
	} {
		if got := Lower(tt.a, tt.b); got != tt.want {
			t.Errorf("Lower(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestBump(t *testing.T) {
	for _, tt := range []struct {
		parts []int
		at    int
		want  string
		ok    bool
	}{
		{[]int{6, 1, 7}, 2, "6.1.8", true},
		{[]int{6, 1, 7}, 1, "6.2", true},
		{[]int{6, 1, 7}, 0, "7", true},
		{[]int{6, 1, 7}, 3, "", false},
		{[]int{6, 1, 7}, -1, "", false},
		{nil, 0, "", false},
		{[]int{math.MaxInt - 1}, 0, largest, true},
		{[]int{math.MaxInt}, 0, "", false},
	} {
		if got, ok := bump(tt.parts, tt.at); got != tt.want || ok != tt.ok {
			t.Errorf("bump(%v, %d) = %q, %v, want %q, %v", tt.parts, tt.at, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNumbers(t *testing.T) {
	for _, tt := range []struct {
		v    string
		want []int
		ok   bool
	}{
		{"6.1.7.6", []int{6, 1, 7, 6}, true},
		{"0", []int{0}, true},
		{"22.04", []int{22, 4}, true},
		{largest, []int{math.MaxInt}, true},
		{tooLarge, nil, false},
		{"", nil, false},
		{".", nil, false},
		{"6.", nil, false},
		{".6", nil, false},
		{"6..1", nil, false},
		{"6.x", nil, false},
		{"6.1-rc1", nil, false},
		{"-6", nil, false},
		{"+6", nil, false},
		{" 6", nil, false},
		{"6 ", nil, false},
		{"0x6", nil, false},
		{"1_000", nil, false},
		{"６", nil, false},
	} {
		if got, ok := Numbers(tt.v); !slices.Equal(got, tt.want) || ok != tt.ok {
			t.Errorf("Numbers(%q) = %v, %v, want %v, %v", tt.v, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSegment(t *testing.T) {
	for _, tt := range []struct {
		s       []int
		i, want int
	}{
		{[]int{6, 1}, 0, 6},
		{[]int{6, 1}, 1, 1},
		{[]int{6, 1}, 2, 0},
		{[]int{6, 1}, -1, 0},
		{nil, 0, 0},
	} {
		if got := segment(tt.s, tt.i); got != tt.want {
			t.Errorf("segment(%v, %d) = %d, want %d", tt.s, tt.i, got, tt.want)
		}
	}
}
