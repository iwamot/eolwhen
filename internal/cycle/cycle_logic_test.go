package cycle

import (
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/span"
)

// Release cycles as endoflife.date names them.
var (
	python  = []string{"3.14", "3.13", "3.10", "3.9", "3.1", "3.0", "2.7"}
	node    = []string{"24", "22", "20", "0.12"}
	rails   = []string{"8.0", "7.2", "7.1", "7.0", "6.1", "6.0"}
	runners = []string{"macos-15", "ubuntu-24.04", "windows-2025"}
)

func TestMatch(t *testing.T) {
	for _, tt := range []struct {
		v      string
		cycles []string
		want   string
		ok     bool
	}{
		// 3.10.2 starts with the characters of 3.1 and is not in it.
		{"3.10.2", python, "3.10", true},
		{"3.1.5", python, "3.1", true},
		{"3.10", python, "3.10", true},
		{"2.7.18", python, "2.7", true},
		{"22.11.0", node, "22", true},
		{"0.12.18", node, "0.12", true},
		{"macos-15", runners, "macos-15", true},
		// The longest of those that fit, whichever comes first.
		{"1.21.5", []string{"1", "1.21"}, "1.21", true},
		{"1.21.5", []string{"1.21", "1"}, "1.21", true},
		{"3", python, "", false},
		{"3.2.1", python, "", false},
		{"03.10", python, "", false},
		{"3.10-rc1", python, "", false},
		{"", python, "", false},
		{".10", python, "", false},
		{"3.10", nil, "", false},
		{"3.10", []string{""}, "", false},
	} {
		if got, ok := Match(tt.v, tt.cycles); got != tt.want || ok != tt.ok {
			t.Errorf("Match(%q, %q) = %q, %v, want %q, %v", tt.v, tt.cycles, got, ok, tt.want, tt.ok)
		}
	}
}

func TestRelease(t *testing.T) {
	for _, tt := range []struct {
		v, want string
	}{
		// As Go, PostgreSQL, Python, PHP, Ruby, Redis and pyenv write them.
		{"1.21rc2", "1.21"},
		{"1.18beta1", "1.18"},
		{"17beta1", "17"},
		{"9.5-alpha1", "9.5"},
		{"3.13.0rc2", "3.13.0"},
		{"3.14.0a1", "3.14.0"},
		{"3.14.0b4", "3.14.0"},
		{"8.4.0RC1", "8.4.0"},
		{"3.4.0-rc1", "3.4.0"},
		{"7.2-rc", "7.2"},
		{"3.13-dev", "3.13"},
		// As semantic versioning and RubyGems write them.
		{"1.9.0-rc.1", "1.9.0"},
		{"7.1.0.rc1", "7.1.0"},
		{"7.1.0.beta1", "7.1.0"},
		{"1.21", "1.21"},
		{"22", "22"},
		{"3.10.2", "3.10.2"},
		// A letter that marks something else.
		{"1.1.1a", "1.1.1a"},
		{"2.7.18-slim", "2.7.18-slim"},
		{"8u402", "8u402"},
		{"3.5-sp1", "3.5-sp1"},
		{"13t", "13t"},
		{"3.14-alpine", "3.14-alpine"},
		{"1.21rc2-custom", "1.21rc2-custom"},
		{"macos-15", "macos-15"},
		{"beta", "beta"},
		{"rc1", "rc1"},
		{".rc1", ".rc1"},
		{"", ""},
	} {
		if got := Release(tt.v); got != tt.want {
			t.Errorf("Release(%q) = %q, want %q", tt.v, got, tt.want)
		}
	}
}

func TestSegments(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want []string
	}{
		{"3.10.2", []string{"3", "10", "2"}},
		{"22", []string{"22"}},
		{"ubuntu-22.04", []string{"ubuntu-22", "04"}},
		{"3.", []string{"3", ""}},
		{"", nil},
		{".", nil},
		{".3", nil},
	} {
		if got := segments(tt.s); !slices.Equal(got, tt.want) {
			t.Errorf("segments(%q) = %q, want %q", tt.s, got, tt.want)
		}
	}
}

func TestCovering(t *testing.T) {
	for _, tt := range []struct {
		v      string
		cycles []string
		want   int
	}{
		{"3", python, 6},
		{"2", python, 1},
		{"4", python, 0},
		// A cycle does not cover itself, nor what only starts like it.
		{"3.1", python, 0},
		{"3.10.2", python, 0},
		{"22", node, 0},
		{"0", node, 1},
		{"", python, 0},
		{"3", nil, 0},
	} {
		if got := Covering(tt.v, tt.cycles); got != tt.want {
			t.Errorf("Covering(%q, %q) = %d, want %d", tt.v, tt.cycles, got, tt.want)
		}
	}
}

func TestOldest(t *testing.T) {
	for _, tt := range []struct {
		cycles []string
		want   string
		ok     bool
	}{
		{python, "2.7", true},
		{[]string{"3.10", "3.9"}, "3.9", true},
		{[]string{"2", "10"}, "2", true},
		// A name that is no number has no place in the order.
		{[]string{"3.5-sp1", "4.0"}, "4.0", true},
		// Of one that only runs out, the first is kept.
		{[]string{"4", "4.0"}, "4", true},
		{runners, "", false},
		{nil, "", false},
	} {
		if got, ok := Oldest(tt.cycles); got != tt.want || ok != tt.ok {
			t.Errorf("Oldest(%q) = %q, %v, want %q, %v", tt.cycles, got, ok, tt.want, tt.ok)
		}
	}
}

func TestBefore(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"3.2", "4.0", true},
		{"3.9", "3.10", true},
		{"4.0", "3.2", false},
		{"3.10", "3.9", false},
		{"4.0", "4.0", false},
		// One that only runs out covers the other.
		{"1.2", "1.2.3", false},
		{"1.2.3", "1.2", false},
		{"macos-14", "macos-15", false},
		{"3.2", "beta", false},
		{"", "4.0", false},
	} {
		if got := Before(tt.a, tt.b); got != tt.want {
			t.Errorf("Before(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestLess(t *testing.T) {
	for _, tt := range []struct {
		x, y []int
		want bool
	}{
		{[]int{3, 9}, []int{3, 10}, true},
		{[]int{3, 10}, []int{3, 9}, false},
		{[]int{2, 9}, []int{3, 0}, true},
		{[]int{3}, []int{3, 1}, false},
		{[]int{3, 1}, []int{3}, false},
		{nil, []int{3}, false},
		{nil, nil, false},
	} {
		if got := less(tt.x, tt.y); got != tt.want {
			t.Errorf("less(%v, %v) = %v, want %v", tt.x, tt.y, got, tt.want)
		}
	}
}

func TestSole(t *testing.T) {
	for _, tt := range []struct {
		s      span.Span
		cycles []string
		want   string
		ok     bool
	}{
		{span.Span{From: "6.1.0", Below: "6.2"}, rails, "6.1", true},
		// Up to 7, with nothing between 6.1 and 7.0.
		{span.Span{From: "6.1", Below: "7"}, rails, "6.1", true},
		{span.Span{From: "7.0.8", Below: "7.0.9"}, rails, "7.0", true},
		{span.Span{From: "6", Below: "7"}, rails, "", false},
		{span.Span{From: "6.1", Below: "7.0.1"}, rails, "", false},
		{span.Span{From: "5.0", Below: "6"}, rails, "", false},
		{span.Span{From: "6.1.9", Below: "6.1.1"}, rails, "", false},
		{span.Span{From: "8.0"}, rails, "8.0", true},
		{span.Span{}, rails, "", false},
		// Cycles named with words are passed over.
		{span.Span{From: "15", Below: "16"}, runners, "", false},
		{span.Span{From: "15", Below: "16"}, nil, "", false},
	} {
		if got, ok := Sole(tt.s, tt.cycles); got != tt.want || ok != tt.ok {
			t.Errorf("Sole(%+v, %q) = %q, %v, want %q, %v", tt.s, tt.cycles, got, ok, tt.want, tt.ok)
		}
	}
}
