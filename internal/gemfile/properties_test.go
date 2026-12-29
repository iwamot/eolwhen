package gemfile

import (
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/spantest"
)

// release reports whether v is a plain release: numbers between dots, read
// a character at a time rather than by the package's own reading.
func release(v string) bool {
	if v == "" {
		return false
	}
	for part := range strings.SplitSeq(v, ".") {
		if part == "" || len(part) > 18 || strings.Trim(part, "0123456789") != "" {
			return false
		}
	}
	return true
}

// TestAnExclusionNarrowsNothing holds that excluding one version changes no
// answer, and that an exclusion of something that is not a plain release is
// not read past.
func TestAnExclusionNarrowsNothing(t *testing.T) {
	bases := [][]string{
		{}, {"~> 6.1.0"}, {"~> 6.1"}, {">= 6.0", "< 7"}, {"6.1.3"}, {"= 6.1"},
		{"<= 6.1"}, {">= 6.0"}, {"> 6.0", "<= 6.2"}, {"x"}, {"~> 6.1", "~> 6.2"},
	}
	excluded := []string{
		"6.1.3", "6.1", "6", "7", "6.1.0.0", "7.1.0.rc1", "x", "+4.2", "-4",
		"1_0", "٤", "", "v6.1",
	}
	for _, base := range bases {
		without, okWithout := allows(base)
		for _, v := range excluded {
			for _, spelled := range []string{"!= " + v, "!=" + v, "  !=  " + v + " "} {
				for at := 0; at <= len(base); at++ {
					reqs := slices.Insert(slices.Clone(base), at, spelled)
					got, ok := allows(reqs)
					wantOK := okWithout && release(v)
					if ok != wantOK || (ok && got != without) {
						t.Errorf("allows(%q) = %+v, %v; want %+v, %v", reqs, got, ok, without, wantOK)
					}
				}
			}
		}
	}
}

var gemOps = []spantest.Op{
	{Text: "", Means: spantest.Exactly},
	{Text: "=", Means: spantest.Exactly},
	{Text: ">=", Means: spantest.AtLeast},
	{Text: ">", Means: spantest.Above, Edge: true},
	{Text: "<", Means: spantest.Below},
	{Text: "<=", Means: spantest.UpTo},
	{Text: "~>", Means: spantest.Tilde},
	{Text: "!=", Means: spantest.Except, Edge: true},
	{Text: "=>"},
	{Text: "^"},
}

// gemVersions are what a requirement is written with: every depth, one the
// others are padded to, and what is not a plain release at all.
var gemVersions = []string{
	"6", "7", "8", "6.0", "6.1", "6.5", "6.1.0", "6.0.3", "6.1.7", "6.1.7.6", "10.9",
	"7.1.0.rc1", "latest", "", "6..1", "6.-1", "99999999999999999999",
}

// TestAllowsHoldsWhatTheRequirementsAdmit reads every requirement there is
// to write with those, alone and beside every other, in either spelling of
// the space after an operator.
func TestAllowsHoldsWhatTheRequirementsAdmit(t *testing.T) {
	clauses := spantest.Clauses(gemOps, gemVersions, "")
	check := func(cs ...spantest.Clause) {
		for _, space := range []string{"", " "} {
			var reqs []string
			for _, c := range cs {
				reqs = append(reqs, c.Op+space+c.Version)
			}
			got, ok := allows(reqs)
			spantest.Check(t, strings.Join(reqs, ", "), got, ok, cs...)
		}
	}
	check()
	for _, a := range clauses {
		check(a)
		for _, b := range clauses {
			check(a, b)
		}
	}
}

// TestSplitTakesTheOperatorOffTheFront joins every operator, space and
// version, and holds that the operator and the version come back.
func TestSplitTakesTheOperatorOffTheFront(t *testing.T) {
	for _, op := range []string{"", "=", "!=", ">", ">=", "<", "<=", "~>"} {
		for _, v := range []string{"6.1.0", "7", "7.1.0.rc1", "latest", ""} {
			for _, space := range []string{"", " ", "  "} {
				for _, around := range []string{"", " "} {
					req := around + op + space + v + around
					if gotOp, gotV := split(req); gotOp != op || gotV != v {
						t.Errorf("split(%q) = %q, %q; want %q, %q", req, gotOp, gotV, op, v)
					}
				}
			}
		}
	}
}

// TestRequirementsStopAtWhatIsNotOne writes up to three quoted strings, and
// after them each of the things a gem line may carry.
func TestRequirementsStopAtWhatIsNotOne(t *testing.T) {
	reqs := []string{"~> 6.1.0", ">= 6.0", "", "x"}
	lists := [][]string{nil}
	for _, a := range reqs {
		lists = append(lists, []string{a})
		for _, b := range reqs {
			lists = append(lists, []string{a, b}, []string{b, a, b})
		}
	}
	for _, list := range lists {
		for _, q := range []string{`"`, "'"} {
			for _, sep := range []string{",", ", ", ",  "} {
				for _, tail := range []string{"", ", require: false", ", github: \"rails/rails\"", " # the framework", ", :git => 'x', '~> 1.0'", " \"1.0\""} {
					rest := ""
					for _, req := range list {
						rest += sep + q + req + q
					}
					if got := requirements(rest + tail); !slices.Equal(got, list) {
						t.Errorf("requirements(%q) = %q; want %q", rest+tail, got, list)
					}
				}
			}
		}
	}
}

// line is one line of a Gemfile, and the declaration or the set-aside line
// it comes to.
type line struct {
	text string
	d    *decl.Decl
	u    *decl.Unreadable
}

// linesOf are gem lines in each spelling of one, and lines that are not one.
func linesOf() []line {
	var out []line
	for _, before := range []string{"gem \"", "  gem \"", "\tgem  \""} {
		for _, gem := range []string{"rails", "sidekiq"} {
			for _, r := range []struct {
				written, text, from, below string
			}{
				{", \"~> 6.1.0\"", "~> 6.1.0", "6.1.0", "6.2"},
				{", \"6.1.7.6\", require: false", "6.1.7.6", "6.1.7.6", "6.1.7.7"},
				{", \">= 6.0\", \"< 7\" # the framework", ">= 6.0, < 7", "6.0", "7"},
				{"", "", "", ""}, {", \">= 6.0\"", ">= 6.0", "", ""}, {", github: \"x/y\"", "", "", ""},
			} {
				l := line{text: before + gem + "\"" + r.written}
				if r.below != "" {
					l.d = &decl.Decl{Ecosystem: "gem", Product: gem, Version: r.text, Allows: span.Span{From: r.from, Below: r.below}}
				} else {
					l.u = &decl.Unreadable{Ecosystem: "gem", Product: gem, Text: r.text,
						Reason: "names no single version here, so the lockfile decides which one", Moving: true}
				}
				out = append(out, l, line{text: "# " + l.text}, line{text: "  #" + l.text})
			}
		}
	}
	for _, text := range []string{
		"", "source \"https://rubygems.org\"", "ruby \"3.1.4\"", "gemspec", "gem name, \"~> 6.1.0\"",
		"group :production do", "end", "gems \"rails\", \"~> 6.1.0\"", "gem", "gem \"\", \"1.0\"",
	} {
		out = append(out, line{text: text})
	}
	return out
}

// TestExtractReadsEveryGemLine writes every line above every other, and
// holds that each is read as it would be alone, and sent to its own line.
func TestExtractReadsEveryGemLine(t *testing.T) {
	for _, a := range linesOf() {
		for _, b := range linesOf() {
			var wantDs []decl.Decl
			var wantUs []decl.Unreadable
			for i, l := range []line{a, {}, b} {
				src := decl.Source{File: "app/Gemfile", Line: i + 1}
				if l.d != nil {
					d := *l.d
					d.Source = src
					wantDs = append(wantDs, d)
				}
				if l.u != nil {
					u := *l.u
					u.Source = src
					wantUs = append(wantUs, u)
				}
			}
			body := a.text + "\n\n" + b.text
			ds, us := Extract("app/Gemfile", []byte(body))
			if !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
				t.Errorf("Extract(%q) = %+v, %+v; want %+v, %+v", body, ds, us, wantDs, wantUs)
			}
		}
	}
}

// TestMatchesTheTwoNamesAlone holds that no change to either name is a
// match.
func TestMatchesTheTwoNamesAlone(t *testing.T) {
	others := []string{"", "Gemfile.lock", "gemfile", "rails.gemspec", "Gems.rb"}
	for _, name := range []string{"Gemfile", "gems.rb"} {
		if !Matches(name) {
			t.Errorf("Matches(%q) = false", name)
		}
		for i := range len(name) {
			others = append(others, name[:i], name[i+1:], name+name[i:])
		}
	}
	for _, other := range others {
		if Matches(other) {
			t.Errorf("Matches(%q) = true", other)
		}
	}
}

// TestCodeEmptiesWhatIsNotRuby puts blocks of each kind in every order, and
// holds that every line of Ruby stays where it was.
func TestCodeEmptiesWhatIsNotRuby(t *testing.T) {
	const gem = `gem "rails"`
	blocks := []struct{ lines, code []string }{
		{[]string{gem}, []string{gem}},
		{[]string{" =begin", gem, "=beginning", "=end", "x = __END__", " __END__", "__END__ "}, []string{" =begin", gem, "=beginning", "=end", "x = __END__", " __END__", "__END__ "}},
		{[]string{"=begin", gem, " =end", "=ending", "__END__", "=begin", "=end"}, make([]string, 7)},
		{[]string{"=begin why", gem, "=end that is why"}, make([]string, 3)},
		{[]string{"=begin\r", gem, "=end\r"}, make([]string, 3)},
	}
	for _, a := range blocks {
		for _, b := range blocks {
			lines := slices.Concat(a.lines, b.lines, []string{gem})
			want := slices.Concat(a.code, b.code, []string{gem})
			if got := code(lines); !slices.Equal(got, want) {
				t.Errorf("code(%q) = %q; want %q", lines, got, want)
			}
			for _, end := range []string{"__END__", "__END__\r"} {
				lines := slices.Concat(a.lines, []string{end}, b.lines)
				want := slices.Concat(a.code, make([]string, 1+len(b.lines)))
				if got := code(lines); !slices.Equal(got, want) {
					t.Errorf("code(%q) = %q; want %q", lines, got, want)
				}
			}
			// A comment nothing ends takes the rest of the file.
			lines = slices.Concat(a.lines, []string{"=begin", gem, gem})
			if got, want := code(lines), slices.Concat(a.code, make([]string, 3)); !slices.Equal(got, want) {
				t.Errorf("code(%q) = %q; want %q", lines, got, want)
			}
		}
	}
}

func TestOpensIsTheWholeWordAtTheStart(t *testing.T) {
	for _, word := range []string{"=begin", "=end"} {
		for after, want := range map[string]bool{"": true, " ": true, "\tx": true, "\r": true, "x": false, "=": false, "_ ": false} {
			for _, before := range []string{"", " ", "x"} {
				if got := opens(before+word+after, word); got != (want && before == "") {
					t.Errorf("opens(%q, %q) = %v", before+word+after, word, got)
				}
			}
		}
		if opens(word[:3], word) {
			t.Errorf("opens(%q, %q) is true", word[:3], word)
		}
	}
}

// TestExtractReadsAGemHoweverItsArgumentsAreGiven holds that the ways Ruby
// takes them come to the same declaration.
func TestExtractReadsAGemHoweverItsArgumentsAreGiven(t *testing.T) {
	for _, args := range []string{`"rails", "~> 6.1.0"`, `'rails', '~> 6.1.0', require: false`, `"rails"`, `"rails", ">= 6.0", "< 7"`} {
		wantDs, wantUs := Extract("Gemfile", []byte("gem "+args))
		if len(wantDs)+len(wantUs) != 1 {
			t.Fatalf("gem %s declares %+v, %+v", args, wantDs, wantUs)
		}
		for _, way := range []string{"gem(%)", "gem( % )", "gem (%)", "gem%", "  gem\t%", "gem(%) if x"} {
			line := strings.Replace(way, "%", args, 1)
			if ds, us := Extract("Gemfile", []byte(line)); !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
				t.Errorf("Extract(%q) = %+v, %+v; want %+v, %+v", line, ds, us, wantDs, wantUs)
			}
		}
	}
}
