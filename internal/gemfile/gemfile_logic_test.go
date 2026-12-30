package gemfile

import (
	"reflect"
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
)

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"Gemfile", true},
		{"gems.rb", true},
		{"Gemfile.lock", false},
		{"gems.locked", false},
		{"gemfile", false},
		{"", false},
	} {
		if got := Matches(tt.name); got != tt.want {
			t.Errorf("Matches(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestExtract(t *testing.T) {
	for _, tt := range []struct {
		file string
		data []byte
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"Gemfile", []byte(`source "https://rubygems.org"
ruby "3.3.0"

# gem "sinatra", "1.0"
gem "rails", "~> 7.1.0"
=begin
gem "hanami", "1.0"
=end
group :test do
  gem "rspec"
end
__END__
gem "roda", "3.0"
`),
			[]decl.Decl{{Ecosystem: "gem", Product: "rails", Version: "~> 7.1.0", Allows: span.Span{From: "7.1.0", Below: "7.2"}, Source: decl.Source{File: "Gemfile", Line: 5}}},
			[]decl.Unreadable{{Ecosystem: "gem", Product: "rspec", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "Gemfile", Line: 10}}},
		},
		// Named over several lines, it is read as far as the first one goes.
		{"Gemfile", []byte("gem \"rails\",\r\n  \"7.1.0\"\r\n"),
			nil,
			[]decl.Unreadable{{Ecosystem: "gem", Product: "rails", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "Gemfile", Line: 1}}},
		},
		{"Gemfile", nil, nil, nil},
	} {
		if ds, us := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("Extract(%q, %s) = %+v, %+v, want %+v, %+v", tt.file, tt.data, ds, us, tt.ds, tt.us)
		}
	}
}

func TestGem(t *testing.T) {
	for _, tt := range []struct {
		src  decl.Source
		line string
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{decl.Source{File: "Gemfile", Line: 2}, `  gem 'rails', '>= 6.0', "< 7", require: false`,
			[]decl.Decl{{Ecosystem: "gem", Product: "rails", Version: ">= 6.0, < 7", Allows: span.Span{From: "6.0", Below: "7"}, Source: decl.Source{File: "Gemfile", Line: 2}}}, nil},
		{decl.Source{File: "Gemfile", Line: 2}, `gem("rails", "7.1.2")`,
			[]decl.Decl{{Ecosystem: "gem", Product: "rails", Version: "7.1.2", Allows: span.Span{From: "7.1.2", Below: "7.1.3"}, Source: decl.Source{File: "Gemfile", Line: 2}}}, nil},
		{decl.Source{File: "Gemfile", Line: 2}, `gem "rails", github: "rails/rails"`,
			nil, []decl.Unreadable{{Ecosystem: "gem", Product: "rails", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "Gemfile", Line: 2}}}},
		{decl.Source{File: "Gemfile", Line: 2}, `gem "rails", ">= 6.0"`,
			nil, []decl.Unreadable{{Ecosystem: "gem", Product: "rails", Text: ">= 6.0", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "Gemfile", Line: 2}}}},
		// No gem with a literal name.
		{decl.Source{}, `# gem "rails", "7.1.2"`, nil, nil},
		{decl.Source{}, `gem name, "7.1.2"`, nil, nil},
		{decl.Source{}, `gemspec`, nil, nil},
		{decl.Source{}, `gem ""`, nil, nil},
		{decl.Source{}, ``, nil, nil},
	} {
		if ds, us := gem(tt.src, tt.line); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("gem(%+v, %q) = %+v, %+v, want %+v, %+v", tt.src, tt.line, ds, us, tt.ds, tt.us)
		}
	}
}

func TestCode(t *testing.T) {
	for _, tt := range []struct{ lines, want []string }{
		{[]string{"a", "=begin", "b", "=end", "c"}, []string{"a", "", "", "", "c"}},
		{[]string{"=begin note\r", "b", "=end\tnote", "c"}, []string{"", "", "", "c"}},
		// Never closed, it runs to the end.
		{[]string{"a", "=begin", "b"}, []string{"a", "", ""}},
		{[]string{"a", "__END__\r", "b"}, []string{"a", "", ""}},
		// Not the marks they look like.
		{[]string{" =begin", "=beginning", "=end", " __END__", "__END__ "}, []string{" =begin", "=beginning", "=end", " __END__", "__END__ "}},
		{[]string{"=begin", " =end", "b"}, []string{"", "", ""}},
		{[]string{"=begin", "__END__", "=end", "b"}, []string{"", "", "", "b"}},
		{nil, nil},
	} {
		if got := code(tt.lines); !slices.Equal(got, tt.want) {
			t.Errorf("code(%q) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestOpens(t *testing.T) {
	for _, tt := range []struct {
		line, word string
		want       bool
	}{
		{"=begin", "=begin", true},
		{"=begin x", "=begin", true},
		{"=begin\tx", "=begin", true},
		{"=begin\r", "=begin", true},
		{"=beginx", "=begin", false},
		{" =begin", "=begin", false},
		{"", "=begin", false},
	} {
		if got := opens(tt.line, tt.word); got != tt.want {
			t.Errorf("opens(%q, %q) = %v, want %v", tt.line, tt.word, got, tt.want)
		}
	}
}

func TestRequirements(t *testing.T) {
	for _, tt := range []struct {
		rest string
		want []string
	}{
		{`, "~> 6.1"`, []string{"~> 6.1"}},
		{`, ">= 6.0", '< 7'`, []string{">= 6.0", "< 7"}},
		{`," 6.1 " , require: false`, []string{"6.1"}},
		{`, "6.1") # note, "7"`, []string{"6.1"}},
		{`, ""`, []string{""}},
		{`, require: "x"`, nil},
		{`, group: :test, "6.1"`, nil},
		{`, "6.1`, nil},
		{`"6.1"`, nil},
		{``, nil},
	} {
		if got := requirements(tt.rest); !slices.Equal(got, tt.want) {
			t.Errorf("requirements(%q) = %q, want %q", tt.rest, got, tt.want)
		}
	}
}
