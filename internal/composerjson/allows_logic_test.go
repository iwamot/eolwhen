package composerjson

import (
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/span"
)

// The ranges are those the documentation of Composer gives for its own
// examples, a floor that leaves previews out aside.
func TestAllows(t *testing.T) {
	for _, tt := range []struct {
		constraint string
		want       span.Span
		ok         bool
	}{
		{"1.0.2", span.Span{From: "1.0.2", Below: "1.0.3"}, true},
		{"8.1", span.Span{From: "8.1.0", Below: "8.1.1"}, true},
		{"V8.1.3", span.Span{From: "8.1.3", Below: "8.1.4"}, true},
		{">=1.0 <2.0", span.Span{From: "1.0", Below: "2.0"}, true},
		{">=1.0,<1.1", span.Span{From: "1.0", Below: "1.1"}, true},
		{">= 1.0 , < 1.1", span.Span{From: "1.0", Below: "1.1"}, true},
		{">=1.0 !=1.0.5 <1.1", span.Span{From: "1.0", Below: "1.1"}, true},
		{"1.0 - 2.0", span.Span{From: "1.0", Below: "2.1"}, true},
		{"1.0.0 - 2.1.0", span.Span{From: "1.0.0", Below: "2.1.1"}, true},
		{"1.0 - 2.0 !=1.5.0", span.Span{From: "1.0", Below: "2.1"}, true},
		{"1.0.*", span.Span{From: "1.0", Below: "1.1"}, true},
		{"8.X", span.Span{From: "8", Below: "9"}, true},
		{"~1.2", span.Span{From: "1.2", Below: "2"}, true},
		{"~1.2.3", span.Span{From: "1.2.3", Below: "1.3"}, true},
		{"^1.2.3", span.Span{From: "1.2.3", Below: "2"}, true},
		{"^0.3", span.Span{From: "0.3", Below: "0.4"}, true},
		{"^8.0@beta", span.Span{From: "8.0", Below: "9"}, true},
		// Open upwards.
		{">=8.1", span.Span{}, false},
		{"!=8.1.3", span.Span{}, false},
		{"*", span.Span{}, false},
		// Two ranges rather than one, however Composer spells the union.
		{"^10.0 || ^11.0", span.Span{}, false},
		{"^10.0|^11.0", span.Span{}, false},
		// No plain release.
		{"dev-main", span.Span{}, false},
		{"2.0.x-dev", span.Span{}, false},
		{"^8.0-beta1", span.Span{}, false},
		{"self.version", span.Span{}, false},
		{"8.0 - dev-main", span.Span{}, false},
		{">=8.0 <8.1 dev-main", span.Span{}, false},
		{"8.0 -", span.Span{}, false},
		{"", span.Span{}, false},
		{" , ", span.Span{}, false},
	} {
		if got, ok := allows(tt.constraint); got != tt.want || ok != tt.ok {
			t.Errorf("allows(%q) = %+v, %v, want %+v, %v", tt.constraint, got, ok, tt.want, tt.ok)
		}
	}
}

func TestRequirements(t *testing.T) {
	for _, tt := range []struct {
		constraint string
		want       []string
	}{
		{">=8.1 <8.3", []string{">=8.1", "<8.3"}},
		{">=8.1,<8.3", []string{">=8.1", "<8.3"}},
		{" >=  8.1\t,  <\n8.3 ", []string{">=8.1", "<8.3"}},
		{"^ 8.1", []string{"^8.1"}},
		{"~ 8.1", []string{"~8.1"}},
		{"<= 8.1", []string{"<=8.1"}},
		{"> 8.1", []string{">8.1"}},
		{"= 8.1", []string{"=8.1"}},
		{"== 8.1", []string{"==8.1"}},
		{"!= 8.1", []string{"!=8.1"}},
		{"<> 8.1", []string{"<>8.1"}},
		{"8.0 - 8.1", []string{"8.0", "-", "8.1"}},
		{"V8.X", []string{"v8.x"}},
		{" , ", nil},
		{"", nil},
	} {
		if got := requirements(tt.constraint); !slices.Equal(got, tt.want) {
			t.Errorf("requirements(%q) = %q, want %q", tt.constraint, got, tt.want)
		}
	}
}

func TestBetween(t *testing.T) {
	for _, tt := range []struct {
		s        span.Span
		from, to string
		want     span.Span
		ok       bool
	}{
		{span.Span{}, "8.0", "8.1", span.Span{From: "8.0", Below: "8.2"}, true},
		{span.Span{}, "v8.0", "v8.1.0", span.Span{From: "8.0", Below: "8.1.1"}, true},
		{span.Span{From: "8.0.5", Below: "9"}, "8.0", "8.1", span.Span{From: "8.0.5", Below: "8.2"}, true},
		{span.Span{}, "9", "8", span.Span{From: "9", Below: "9"}, true},
		{span.Span{}, "8.0", "*", span.Span{}, false},
		{span.Span{}, "*", "8.1", span.Span{}, false},
		{span.Span{}, "", "", span.Span{}, false},
	} {
		if got, ok := between(tt.s, tt.from, tt.to); got != tt.want || ok != tt.ok {
			t.Errorf("between(%+v, %q, %q) = %+v, %v, want %+v, %v", tt.s, tt.from, tt.to, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNarrow(t *testing.T) {
	for _, tt := range []struct {
		s           span.Span
		requirement string
		want        span.Span
		ok          bool
	}{
		{span.Span{}, "8.1", span.Span{From: "8.1.0", Below: "8.1.1"}, true},
		{span.Span{}, "=8.1.3", span.Span{From: "8.1.3", Below: "8.1.4"}, true},
		{span.Span{}, "==8.1.3", span.Span{From: "8.1.3", Below: "8.1.4"}, true},
		{span.Span{}, "<=9", span.Span{Below: "9.0.1"}, true},
		{span.Span{}, "<9", span.Span{Below: "9"}, true},
		{span.Span{Below: "9"}, ">=8.1", span.Span{From: "8.1", Below: "9"}, true},
		{span.Span{Below: "9"}, ">8.1", span.Span{From: "8.1", Below: "9"}, true},
		{span.Span{}, "~8.1", span.Span{From: "8.1", Below: "9"}, true},
		{span.Span{}, "^8.1", span.Span{From: "8.1", Below: "9"}, true},
		{span.Span{}, "8.1.*", span.Span{From: "8.1", Below: "8.2"}, true},
		{span.Span{}, "8.x", span.Span{From: "8", Below: "9"}, true},
		{span.Span{From: "8", Below: "9"}, "!=8.1.3", span.Span{From: "8", Below: "9"}, true},
		{span.Span{From: "8", Below: "9"}, "<>8.1.3", span.Span{From: "8", Below: "9"}, true},
		// A flag leaves every end where it is but one.
		{span.Span{}, "^8.0@beta", span.Span{From: "8.0", Below: "9"}, true},
		{span.Span{}, "<9@dev", span.Span{Below: "9"}, true},
		{span.Span{}, "<=9@beta", span.Span{}, false},
		{span.Span{}, "@dev", span.Span{}, false},
		{span.Span{}, "^8.*", span.Span{}, false},
		{span.Span{}, "*", span.Span{}, false},
		{span.Span{}, "!=8.0-rc1", span.Span{}, false},
		{span.Span{}, "dev-main", span.Span{}, false},
		{span.Span{}, "", span.Span{}, false},
	} {
		if got, ok := narrow(tt.s, tt.requirement); got != tt.want || ok != tt.ok {
			t.Errorf("narrow(%+v, %q) = %+v, %v, want %+v, %v", tt.s, tt.requirement, got, ok, tt.want, tt.ok)
		}
	}
}

func TestTrimWildcard(t *testing.T) {
	for _, tt := range []struct {
		v, line string
		wild    bool
	}{
		{"8.1.*", "8.1", true},
		{"8.*.*", "8", true},
		{"8.x", "8", true},
		{"8.1", "8.1", false},
		{"8.*.1", "8.*.1", false},
		{"*", "*", false},
		{"x", "x", false},
		{"", "", false},
	} {
		if line, wild := trimWildcard(tt.v); line != tt.line || wild != tt.wild {
			t.Errorf("trimWildcard(%q) = %q, %v, want %q, %v", tt.v, line, wild, tt.line, tt.wild)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, tt := range []struct{ field, op, v string }{
		{">=8.1", ">=", "8.1"},
		{"<=8.1", "<=", "8.1"},
		{"==8.1", "==", "8.1"},
		{"!=8.1", "!=", "8.1"},
		{"<>8.1", "<>", "8.1"},
		{"^8.1", "^", "8.1"},
		{"~8.1", "~", "8.1"},
		{">8.1", ">", "8.1"},
		{"<8.1", "<", "8.1"},
		{"=v8.1", "=", "8.1"},
		{"v8.1", "", "8.1"},
		{"8.1", "", "8.1"},
		{"", "", ""},
	} {
		if op, v := split(tt.field); op != tt.op || v != tt.v {
			t.Errorf("split(%q) = %q, %q, want %q, %q", tt.field, op, v, tt.op, tt.v)
		}
	}
}
