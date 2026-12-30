package semver

import (
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/span"
)

// The answers are those of npm's semver package 7.8.6, whose validRange is
// null for what is no range.
func TestIs(t *testing.T) {
	for _, tt := range []struct {
		text string
		want bool
	}{
		{"1", true},
		{"1.2", true},
		{"1.2.3", true},
		{"v1.2.3", true},
		{"x", true},
		{"*", true},
		{"1.x", true},
		{"1.X.x", true},
		{">=1", true},
		{"> 1", true},
		{"^1.2", true},
		{"~ 1", true},
		{"=1", true},
		{">=1.2 <2", true},
		{"1 - 2", true},
		{"1.2.3 - 2.3", true},
		{"1 || 2", true},
		{"1||2.x", true},
		{">=1 <2 || 3 - 4", true},
		{"1.2.3-beta.4", true},
		{"1.2.3+build", true},
		{"^1.2.3-beta.4+build", true},
		{"1.2.x-beta", true},
		{"0.2", true},
		{"01.2", false},
		{"1.02", false},
		{"1.2 - ", false},
		{"latest", false},
		// npm reads no text as every version. Nobody wrote a range there.
		{"", false},
		{"1,2", false},
		{"!=1", false},
		{"=>1", false},
		{"^^1", false},
		{">=", false},
		{"-1", false},
		{"1.2.3.4", false},
		{"1-beta", false},
		{"workspace:*", false},
		{"1.2 foo", false},
	} {
		if got := Is(tt.text); got != tt.want {
			t.Errorf("Is(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

// The ranges are those the documentation of npm's semver desugars its
// examples to, a floor that leaves previews out aside.
func TestAllows(t *testing.T) {
	for _, tt := range []struct {
		requirement string
		want        span.Span
		ok          bool
	}{
		{"1.2.3", span.Span{From: "1.2.3", Below: "1.2.4"}, true},
		{"=1.2.3", span.Span{From: "1.2.3", Below: "1.2.4"}, true},
		{"v1.2.3", span.Span{From: "1.2.3", Below: "1.2.4"}, true},
		{"1.2", span.Span{From: "1.2", Below: "1.3"}, true},
		{"1", span.Span{From: "1", Below: "2"}, true},
		{"1.x", span.Span{From: "1", Below: "2"}, true},
		{"1.2.x", span.Span{From: "1.2", Below: "1.3"}, true},
		{"1.2.*", span.Span{From: "1.2", Below: "1.3"}, true},
		{"1.X.X", span.Span{From: "1", Below: "2"}, true},
		{"~1.2.3", span.Span{From: "1.2.3", Below: "1.3"}, true},
		{"~1.2", span.Span{From: "1.2", Below: "1.3"}, true},
		{"~1", span.Span{From: "1", Below: "2"}, true},
		{"~0.2.3", span.Span{From: "0.2.3", Below: "0.3"}, true},
		{"^1.2.3", span.Span{From: "1.2.3", Below: "2"}, true},
		{"^0.2.3", span.Span{From: "0.2.3", Below: "0.3"}, true},
		{"^0.0.3", span.Span{From: "0.0.3", Below: "0.0.4"}, true},
		{"^1.2.x", span.Span{From: "1.2", Below: "2"}, true},
		{"^0.0.x", span.Span{From: "0.0", Below: "0.1"}, true},
		{"^0.x", span.Span{From: "0", Below: "1"}, true},
		{"^v18", span.Span{From: "18", Below: "19"}, true},
		{">=1.2.7 <1.3.0", span.Span{From: "1.2.7", Below: "1.3.0"}, true},
		{">1.2.7 <=1.3.0", span.Span{From: "1.2.7", Below: "1.3.1"}, true},
		{">18 <20", span.Span{From: "19", Below: "20"}, true},
		{">=18 <=20", span.Span{From: "18", Below: "21"}, true},
		{"<4", span.Span{Below: "4"}, true},
		{"  >=  16   <  17 ", span.Span{From: "16", Below: "17"}, true},
		{"^ 18", span.Span{From: "18", Below: "19"}, true},
		{"1.2.3 - 2.3.4", span.Span{From: "1.2.3", Below: "2.3.5"}, true},
		{"1.2 - 2.3.4", span.Span{From: "1.2", Below: "2.3.5"}, true},
		{"1.2.3 - 2.3", span.Span{From: "1.2.3", Below: "2.4"}, true},
		{"1.2.3 - 2", span.Span{From: "1.2.3", Below: "3"}, true},
		// No version can be in it, and that is a range all the same.
		{">=18.9.0 <18.1.0", span.Span{From: "18.9.0", Below: "18.1.0"}, true},
		// Open upwards.
		{">=16", span.Span{}, false},
		{">16", span.Span{}, false},
		{"*", span.Span{}, false},
		{"", span.Span{}, false},
		{" ", span.Span{}, false},
		// Two ranges rather than one.
		{"^7 || ^8", span.Span{}, false},
		// No range of versions.
		{"latest", span.Span{}, false},
		{"npm:lodash-es@^4", span.Span{}, false},
		{"workspace:^1", span.Span{}, false},
		{"file:../x", span.Span{}, false},
		{"acme/x#semver:^1", span.Span{}, false},
		{"https://example.com/x.tgz", span.Span{}, false},
		// A preview has no place in an order of numbers.
		{"^1.2.3-beta.2", span.Span{}, false},
		{"1.2.3+build", span.Span{}, false},
		{">=1 <2 beta", span.Span{}, false},
		{"1.2.3 - x", span.Span{}, false},
		{"^9223372036854775807", span.Span{}, false},
	} {
		if got, ok := Allows(tt.requirement); got != tt.want || ok != tt.ok {
			t.Errorf("Allows(%q) = %+v, %v, want %+v, %v", tt.requirement, got, ok, tt.want, tt.ok)
		}
	}
}

func TestComparators(t *testing.T) {
	for _, tt := range []struct {
		requirement string
		want        []string
	}{
		{">=1.2 <2", []string{">=1.2", "<2"}},
		{"  >=  1.2 \t <\n2 ", []string{">=1.2", "<2"}},
		{"^ 1", []string{"^1"}},
		{"~ 1", []string{"~1"}},
		{"= 1", []string{"=1"}},
		{"<= 1", []string{"<=1"}},
		{"> 1", []string{">1"}},
		{"1 2", []string{"1", "2"}},
		{">", []string{">"}},
		{" ", nil},
		{"", nil},
	} {
		if got := comparators(tt.requirement); !slices.Equal(got, tt.want) {
			t.Errorf("comparators(%q) = %q, want %q", tt.requirement, got, tt.want)
		}
	}
}

func TestNarrow(t *testing.T) {
	for _, tt := range []struct {
		s          span.Span
		comparator string
		want       span.Span
		ok         bool
	}{
		{span.Span{}, ">=1.2", span.Span{From: "1.2"}, true},
		{span.Span{From: "1.2"}, "<2", span.Span{From: "1.2", Below: "2"}, true},
		{span.Span{From: "1.2"}, "<2.x", span.Span{From: "1.2", Below: "2"}, true},
		{span.Span{From: "1.2"}, "<=2", span.Span{From: "1.2", Below: "3"}, true},
		{span.Span{}, "^1.2.3", span.Span{From: "1.2.3", Below: "2"}, true},
		{span.Span{}, "~1.2.3", span.Span{From: "1.2.3", Below: "1.3"}, true},
		{span.Span{Below: "1.2.9"}, "~1.2.3", span.Span{From: "1.2.3", Below: "1.2.9"}, true},
		// One left unfinished is the line it names, and > clears it.
		{span.Span{}, ">18", span.Span{From: "19"}, true},
		{span.Span{}, ">18.1", span.Span{From: "18.2"}, true},
		{span.Span{}, ">18.x", span.Span{From: "19"}, true},
		{span.Span{}, ">18.1.0", span.Span{From: "18.1.0"}, true},
		{span.Span{}, "*", span.Span{}, false},
		{span.Span{}, "latest", span.Span{}, false},
		{span.Span{}, "", span.Span{}, false},
		{span.Span{}, ">1.2.3-rc.1", span.Span{}, false},
	} {
		if got, ok := narrow(tt.s, tt.comparator); got != tt.want || ok != tt.ok {
			t.Errorf("narrow(%+v, %q) = %+v, %v, want %+v, %v", tt.s, tt.comparator, got, ok, tt.want, tt.ok)
		}
	}
}

func TestBetween(t *testing.T) {
	for _, tt := range []struct {
		from, to string
		want     span.Span
		ok       bool
	}{
		{"18", "20", span.Span{From: "18", Below: "21"}, true},
		{"18.1", "20.2.0", span.Span{From: "18.1", Below: "20.2.1"}, true},
		{"18.x", "20.x", span.Span{From: "18", Below: "21"}, true},
		{"v18", "=v20", span.Span{From: "18", Below: "21"}, true},
		{"20", "18", span.Span{From: "20", Below: "19"}, true},
		{"*", "20", span.Span{}, false},
		{"18", "*", span.Span{}, false},
		{"18", "20.0.0-rc.1", span.Span{}, false},
		{"beta", "20", span.Span{}, false},
		{"", "", span.Span{}, false},
	} {
		if got, ok := between(tt.from, tt.to); got != tt.want || ok != tt.ok {
			t.Errorf("between(%q, %q) = %+v, %v, want %+v, %v", tt.from, tt.to, got, ok, tt.want, tt.ok)
		}
	}
}

func TestTrimWildcard(t *testing.T) {
	for _, tt := range []struct {
		v, line string
		wild    bool
	}{
		{"1.x", "1", true},
		{"1.2.X", "1.2", true},
		{"1.*.x", "1", true},
		{"x", "", true},
		{"*", "", true},
		{"x.x.x", "", true},
		{"1.2.3", "1.2.3", false},
		{"1.x.3", "1.x.3", false},
		{"1", "1", false},
		{"", "", false},
		{"1.xx", "1.xx", false},
	} {
		if line, wild := trimWildcard(tt.v); line != tt.line || wild != tt.wild {
			t.Errorf("trimWildcard(%q) = %q, %v, want %q, %v", tt.v, line, wild, tt.line, tt.wild)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, tt := range []struct{ field, op, v string }{
		{">=1.2", ">=", "1.2"},
		{"<=1.2", "<=", "1.2"},
		{">1.2", ">", "1.2"},
		{"<1.2", "<", "1.2"},
		{"^1.2", "^", "1.2"},
		{"~1.2", "~", "1.2"},
		{"=v1.2", "=", "1.2"},
		{"v1.2", "", "1.2"},
		{"1.2", "", "1.2"},
		{"latest", "", "latest"},
		{">=", ">=", ""},
		{"", "", ""},
	} {
		if op, v := split(tt.field); op != tt.op || v != tt.v {
			t.Errorf("split(%q) = %q, %q, want %q, %q", tt.field, op, v, tt.op, tt.v)
		}
	}
}
