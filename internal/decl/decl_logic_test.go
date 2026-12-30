package decl

import "testing"

func TestWhat(t *testing.T) {
	for _, tt := range []struct{ product, text, want string }{
		{"python", "3.8", "python 3.8"},
		{"", "ubuntu-latest", "ubuntu-latest"},
		{"rails", "", "rails"},
		{"", "", ""},
	} {
		if got := what(tt.product, tt.text); got != tt.want {
			t.Errorf("what(%q, %q) = %q, want %q", tt.product, tt.text, got, tt.want)
		}
	}
}

func TestWhatDecl(t *testing.T) {
	for _, tt := range []struct {
		d    Decl
		want string
	}{
		{Decl{Ecosystem: "gem", Product: "rails", Version: "~> 7.1", Source: Source{"Gemfile", 3}}, "rails ~> 7.1"},
		{Decl{Ecosystem: "gem", Product: "rails"}, "rails"},
		{Decl{Version: "bookworm"}, "bookworm"},
		{Decl{}, ""},
	} {
		if got := tt.d.What(); got != tt.want {
			t.Errorf("%+v.What() = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestWhatUnreadable(t *testing.T) {
	for _, tt := range []struct {
		u    Unreadable
		want string
	}{
		{Unreadable{Product: "node", Text: "lts/*", Reason: "moves"}, "node lts/*"},
		{Unreadable{Text: "ubuntu-latest", Reason: "moves"}, "ubuntu-latest"},
		{Unreadable{Product: "node", Reason: "moves"}, "node"},
		{Unreadable{Reason: "could not be read"}, ""},
	} {
		if got := tt.u.What(); got != tt.want {
			t.Errorf("%+v.What() = %q, want %q", tt.u, got, tt.want)
		}
	}
}

func TestCompare(t *testing.T) {
	for _, tt := range []struct {
		s, o Source
		want int
	}{
		{Source{"a", 1}, Source{"b", 1}, -1},
		{Source{"b", 1}, Source{"a", 9}, 1},
		// As numbers, 8 comes before 62.
		{Source{"a", 8}, Source{"a", 62}, -1},
		{Source{"a", 62}, Source{"a", 8}, 1},
		{Source{"a", 0}, Source{"a", 1}, -1},
		{Source{"a", 8}, Source{"a", 8}, 0},
		{Source{}, Source{}, 0},
	} {
		if got := tt.s.Compare(tt.o); got != tt.want {
			t.Errorf("%+v.Compare(%+v) = %d, want %d", tt.s, tt.o, got, tt.want)
		}
	}
}

func TestString(t *testing.T) {
	for _, tt := range []struct {
		s    Source
		want string
	}{
		{Source{"web/Dockerfile", 12}, "web/Dockerfile:12"},
		{Source{"web/Dockerfile", 0}, "web/Dockerfile"},
		{Source{}, ""},
	} {
		if got := tt.s.String(); got != tt.want {
			t.Errorf("%+v.String() = %q, want %q", tt.s, got, tt.want)
		}
	}
}
