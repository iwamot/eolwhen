package pep440

import (
	"testing"

	"github.com/iwamot/eolwhen/internal/span"
)

// The examples are those of the version specifiers of PyPA, which gives
// ~= 2.2 as >= 2.2, == 2.* and ~= 1.4.5.0 as >= 1.4.5.0, == 1.4.5.*, and pads
// the shorter version of a comparison with zeros.
func TestAllows(t *testing.T) {
	for _, tt := range []struct {
		specifier string
		want      span.Span
		ok        bool
	}{
		{"==4.2.1", span.Span{From: "4.2.1", Below: "4.2.2"}, true},
		{"==4.2", span.Span{From: "4.2.0", Below: "4.2.1"}, true},
		{"== v4.2.1", span.Span{From: "4.2.1", Below: "4.2.2"}, true},
		{"==4.2.*", span.Span{From: "4.2", Below: "4.3"}, true},
		{"==4.*", span.Span{From: "4", Below: "5"}, true},
		{"~=2.2", span.Span{From: "2.2", Below: "3"}, true},
		{"~=1.4.5.0", span.Span{From: "1.4.5.0", Below: "1.4.6"}, true},
		{"~= 0.9, >= 1.0, != 1.3.4.*, < 2.0", span.Span{}, false},
		{"~= 0.9, >= 0.9.5, != 0.9.6, < 2.0", span.Span{From: "0.9.5", Below: "1"}, true},
		{">=3.12,<3.13", span.Span{From: "3.12", Below: "3.13"}, true},
		{">=4.2, <=4.2.9", span.Span{From: "4.2", Below: "4.2.10"}, true},
		{">4.2,<=5", span.Span{From: "4.2", Below: "5.0.1"}, true},
		{"<4", span.Span{Below: "4"}, true},
		{">=5,<4", span.Span{From: "5", Below: "4"}, true},
		// Open upwards.
		{">=4.2", span.Span{}, false},
		{"!=4.2.3", span.Span{}, false},
		// What narrows no range to one stretch, or is no specifier.
		{"", span.Span{}, false},
		{",", span.Span{}, false},
		{"==4.2,", span.Span{}, false},
		{"4.2.1", span.Span{}, false},
		{"===4.2.1", span.Span{}, false},
		{"==4.2.1.post1", span.Span{}, false},
		{"==4.2+local", span.Span{}, false},
		{"==1!4.2", span.Span{}, false},
		{">=4.2rc1,<5", span.Span{}, false},
		{"^4.2", span.Span{}, false},
	} {
		if got, ok := Allows(tt.specifier); got != tt.want || ok != tt.ok {
			t.Errorf("Allows(%q) = %+v, %v, want %+v, %v", tt.specifier, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNarrow(t *testing.T) {
	for _, tt := range []struct {
		s      span.Span
		clause string
		want   span.Span
		ok     bool
	}{
		{span.Span{}, ">=4.2", span.Span{From: "4.2"}, true},
		{span.Span{}, ">4.2", span.Span{From: "4.2"}, true},
		{span.Span{From: "4.2"}, "<5", span.Span{From: "4.2", Below: "5"}, true},
		{span.Span{}, "<=5", span.Span{Below: "5.0.1"}, true},
		{span.Span{}, "==4", span.Span{From: "4.0.0", Below: "4.0.1"}, true},
		{span.Span{From: "4.2.3"}, "==4.2.*", span.Span{From: "4.2.3", Below: "4.3"}, true},
		{span.Span{}, "~=4.2.0", span.Span{From: "4.2.0", Below: "4.3"}, true},
		{span.Span{From: "4.2", Below: "5"}, "!=4.2.3", span.Span{From: "4.2", Below: "5"}, true},
		// A compatible release has two segments at least.
		{span.Span{}, "~=4", span.Span{}, false},
		// Only equality takes a wildcard here: one that excludes a line can
		// take a whole cycle out.
		{span.Span{}, "!=4.2.*", span.Span{}, false},
		{span.Span{}, ">=4.2.*", span.Span{}, false},
		{span.Span{}, "==.*", span.Span{}, false},
		{span.Span{}, "==4.2b1", span.Span{}, false},
		{span.Span{}, "!=4.2b1", span.Span{}, false},
		{span.Span{}, "===4.2", span.Span{}, false},
		{span.Span{}, "4.2", span.Span{}, false},
		{span.Span{}, "==", span.Span{}, false},
		{span.Span{}, "", span.Span{}, false},
	} {
		if got, ok := narrow(tt.s, tt.clause); got != tt.want || ok != tt.ok {
			t.Errorf("narrow(%+v, %q) = %+v, %v, want %+v, %v", tt.s, tt.clause, got, ok, tt.want, tt.ok)
		}
	}
}

func TestIs(t *testing.T) {
	for _, tt := range []struct {
		text string
		want bool
	}{
		{"==3.12.*", true},
		{">=3.12,<3.13", true},
		{"~=3.12", true},
		{"!=3.12", true},
		{"===3.12", true},
		{">3", true},
		{"<4", true},
		{"<=4", true},
		{"3.12", false},
		{"pypy3.10", false},
		{"=3.12", false},
		{"", false},
	} {
		if got := Is(tt.text); got != tt.want {
			t.Errorf("Is(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestComparison(t *testing.T) {
	for _, tt := range []struct{ op, want string }{
		{"==", "="},
		{"===", "==="},
		{">=", ">="},
		{"!=", "!="},
		{"", ""},
	} {
		if got := Comparison(tt.op); got != tt.want {
			t.Errorf("Comparison(%q) = %q, want %q", tt.op, got, tt.want)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, tt := range []struct{ clause, op, v string }{
		{"===4.2", "===", "4.2"},
		{"==4.2", "==", "4.2"},
		{"!=4.2", "!=", "4.2"},
		{">=4.2", ">=", "4.2"},
		{"<=4.2", "<=", "4.2"},
		{"~=4.2", "~=", "4.2"},
		{">4.2", ">", "4.2"},
		{"<4.2", "<", "4.2"},
		{"==  v4.2 ", "==", "4.2"},
		{"v4.2", "", "4.2"},
		{"4.2", "", "4.2"},
		{"~4.2", "", "~4.2"},
		{"==", "==", ""},
		{"", "", ""},
	} {
		if op, v := split(tt.clause); op != tt.op || v != tt.v {
			t.Errorf("split(%q) = %q, %q, want %q, %q", tt.clause, op, v, tt.op, tt.v)
		}
	}
}
