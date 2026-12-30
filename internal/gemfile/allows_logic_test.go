package gemfile

import (
	"testing"

	"github.com/iwamot/eolwhen/internal/span"
)

// The ranges are those the guides of RubyGems give: ~> 2.2 is >= 2.2, < 3
// and ~> 2.2.0 is >= 2.2.0, < 2.3.
func TestAllows(t *testing.T) {
	for _, tt := range []struct {
		reqs []string
		want span.Span
		ok   bool
	}{
		{[]string{"~> 2.2"}, span.Span{From: "2.2", Below: "3"}, true},
		{[]string{"~> 2.2.0"}, span.Span{From: "2.2.0", Below: "2.3"}, true},
		{[]string{"~> 2.2", ">= 2.2.3"}, span.Span{From: "2.2.3", Below: "3"}, true},
		{[]string{"6.1.4"}, span.Span{From: "6.1.4", Below: "6.1.5"}, true},
		{[]string{">= 6.0", "< 7"}, span.Span{From: "6.0", Below: "7"}, true},
		{[]string{"~> 6.1", "!= 6.1.3"}, span.Span{From: "6.1", Below: "7"}, true},
		// Open upwards.
		{[]string{">= 6.0"}, span.Span{}, false},
		{[]string{"!= 6.1.3"}, span.Span{}, false},
		{[]string{"~> 7.1.0.rc1"}, span.Span{}, false},
		{[]string{"~> 7.1", "x"}, span.Span{}, false},
		{[]string{""}, span.Span{}, false},
		{nil, span.Span{}, false},
	} {
		if got, ok := allows(tt.reqs); got != tt.want || ok != tt.ok {
			t.Errorf("allows(%q) = %+v, %v, want %+v, %v", tt.reqs, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNarrow(t *testing.T) {
	for _, tt := range []struct {
		s    span.Span
		req  string
		want span.Span
		ok   bool
	}{
		{span.Span{}, "6.1", span.Span{From: "6.1.0", Below: "6.1.1"}, true},
		{span.Span{}, "= 6.1.4", span.Span{From: "6.1.4", Below: "6.1.5"}, true},
		{span.Span{}, "<= 7", span.Span{Below: "7.0.1"}, true},
		{span.Span{From: "6"}, "< 7", span.Span{From: "6", Below: "7"}, true},
		{span.Span{}, "> 6.0", span.Span{From: "6.0"}, true},
		{span.Span{}, "~> 6", span.Span{From: "6", Below: "7"}, true},
		{span.Span{From: "6.1.2"}, "~> 6.1.0", span.Span{From: "6.1.2", Below: "6.2"}, true},
		{span.Span{From: "6", Below: "7"}, "!= 6.1.3", span.Span{From: "6", Below: "7"}, true},
		{span.Span{}, "!= 7.1.0.rc1", span.Span{}, false},
		{span.Span{}, "^6.1", span.Span{}, false},
		{span.Span{}, "~>", span.Span{}, false},
		{span.Span{}, "", span.Span{}, false},
	} {
		if got, ok := narrow(tt.s, tt.req); got != tt.want || ok != tt.ok {
			t.Errorf("narrow(%+v, %q) = %+v, %v, want %+v, %v", tt.s, tt.req, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, tt := range []struct{ req, op, v string }{
		{"~> 6.1", "~>", "6.1"},
		{">= 6.1", ">=", "6.1"},
		{"<= 6.1", "<=", "6.1"},
		{"!= 6.1", "!=", "6.1"},
		{"> 6.1", ">", "6.1"},
		{"< 6.1", "<", "6.1"},
		{"=6.1", "=", "6.1"},
		{"  ~>   6.1  ", "~>", "6.1"},
		{" 6.1 ", "", "6.1"},
		{"~6.1", "", "~6.1"},
		{"", "", ""},
	} {
		if op, v := split(tt.req); op != tt.op || v != tt.v {
			t.Errorf("split(%q) = %q, %q, want %q, %q", tt.req, op, v, tt.op, tt.v)
		}
	}
}
