package resolve

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iwamot/eolwhen/internal/catalog"
	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/timeline"
)

// on is the first day of a month, which is the day every release below ends.
func on(year int, month time.Month) time.Time { return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC) }

// The products the tests ask about: one numbered, with a cycle of each kind
// of end; one whose oldest cycle has no date; and one that names its cycles
// with words.
var (
	rails = catalog.Product{
		Name: "rails", Aliases: []string{"ror"}, Links: catalog.Links{HTML: "https://endoflife.date/rails"},
		Identifiers: []catalog.Identifier{{Type: "purl", ID: "pkg:gem/rails"}, {Type: "purl", ID: "pkg:docker/acme/rails"}},
		Releases: []catalog.Release{
			{Name: "6.1", EOLFrom: "2024-02-01", Codename: "Oak Tree"}, {Name: "10"}, {Name: "7.0", IsEOL: true},
			{Name: "4.2", EOLFrom: "2017-04-01"}, {Name: "6.0", EOLFrom: "2023-03-01"},
		},
	}
	fresh   = catalog.Product{Name: "fresh", Releases: []catalog.Release{{Name: "2.0"}, {Name: "3.0", EOLFrom: "2030-05-01"}}}
	runners = catalog.Product{Name: "runners", Releases: []catalog.Release{{Name: "macos-15", EOLFrom: "2028-06-01"}, {Name: "windows-2025", EOLFrom: "2029-07-01"}}}
)

// The distributions images are built on, beside software that names its
// releases in words of its own and in some of theirs.
var (
	debian = catalog.Product{Name: "debian", Links: catalog.Links{HTML: "https://endoflife.date/debian"}, Releases: []catalog.Release{
		{Name: "12", Codename: "Bookworm", EOLFrom: "2028-06-01"}, {Name: "8", Codename: "Jessie", EOLFrom: "2020-07-01"},
	}}
	ubuntu   = catalog.Product{Name: "ubuntu", Releases: []catalog.Release{{Name: "24.04", Codename: "Noble Numbat"}, {Name: "16.04", Codename: "Xenial Xerus", IsEOL: true}}}
	opnsense = catalog.Product{Name: "opnsense", Releases: []catalog.Release{
		{Name: "23.7", Codename: "Noble Newt", EOLFrom: "2024-01-01"}, {Name: "17.7", Codename: "Free Fox", EOLFrom: "2018-01-01"},
		{Name: "26.7", Codename: "Xenial Xenops"}, {Name: "1", Codename: "Jessie", EOLFrom: "2020-06-01"},
	}}
)

// numbers are the segments of a version, padded with zeros.
func numbers(v string) [3]int {
	var out [3]int
	for i, s := range strings.Split(v, ".") {
		fmt.Sscan(s, &out[i])
	}
	return out
}

// versions are versions around every cycle of rails.
func versions() []string {
	var out []string
	for _, major := range []string{"3", "4", "6", "7", "10", "11"} {
		out = append(out, major)
		for _, minor := range []string{"0", "1", "2", "10"} {
			out = append(out, major+"."+minor, major+"."+minor+".9")
		}
	}
	return out
}

// under is the cycle of rails a version belongs to, or none.
func under(v string) string {
	for _, r := range rails.Releases {
		if strings.HasPrefix(v+".", r.Name+".") {
			return r.Name
		}
	}
	return ""
}

func TestMatchIsTheCycleOfTheVersionOrTheCodename(t *testing.T) {
	want := map[string]string{"oak": "6.1", "OAK": "6.1", "tree": "", "Oak Tree": "", "": "", "latest": "", "x6.1": ""}
	for _, v := range versions() {
		want[v] = under(v)
	}
	for v, cycle := range want {
		if got, ok := match(rails, v); got != cycle || ok != (cycle != "") {
			t.Errorf("match(%q) = %q, %v; want %q", v, got, ok, cycle)
		}
	}
	for _, v := range []string{"macos-15", "windows-2025"} {
		if got, ok := match(runners, v); got != v || !ok {
			t.Errorf("match(%q) = %q, %v", v, got, ok)
		}
	}
}

// ranges are every span between two of these versions, or open at an end.
func ranges() []span.Span {
	ends := []string{"", "3.0", "4.2", "6", "6.0.4", "6.1", "6.1.9", "6.2", "7", "8", "10", "12"}
	var out []span.Span
	for _, from := range ends {
		for _, below := range ends {
			out = append(out, span.Span{From: from, Below: below})
		}
	}
	return out
}

// admitted are the versions a span lets in, of every version there might be
// up to 13.
func admitted(s span.Span) [][3]int {
	var out [][3]int
	from, below := numbers(s.From), numbers(s.Below)
	for n := range 13 * 4 * 10 {
		v := [3]int{n / 40, n / 10 % 4, n % 10}
		if slices.Compare(v[:], from[:]) >= 0 && (s.Below == "" || slices.Compare(v[:], below[:]) < 0) {
			out = append(out, v)
		}
	}
	return out
}

// TestReachIsTheOneCycleARangeIsIn holds that a range with an end reaches a
// cycle when the versions it lets in are of one cycle alone, whatever the
// version beside it says, and that without one the version is what is read.
func TestReachIsTheOneCycleARangeIsIn(t *testing.T) {
	for _, s := range ranges() {
		cycles := map[string]bool{}
		for _, v := range admitted(s) {
			if c := under(fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])); c != "" {
				cycles[c] = true
			}
		}
		for _, v := range []string{"4.2.1", "~> 6", "oak"} {
			want := map[string]string{"4.2.1": "4.2", "~> 6": "", "oak": "6.1"}[v]
			if s.Below != "" {
				want = ""
				for c := range cycles {
					if len(cycles) == 1 {
						want = c
					}
				}
			}
			if got, ok := reach(rails, decl.Decl{Version: v, Allows: s}); got != want || ok != (want != "") {
				t.Errorf("reach(%q, %+v) = %q, %v; want %q", v, s, got, ok, want)
			}
		}
	}
}

// older reports whether a version comes before another in the segments both
// have.
func older(v, than string) bool {
	x, y := strings.Split(v, "."), strings.Split(than, ".")
	n := min(len(x), len(y))
	a, b := numbers(strings.Join(x[:n], ".")), numbers(strings.Join(y[:n], "."))
	return slices.Compare(a[:], b[:]) < 0
}

func TestBelowIsWhenEveryVersionIsOlder(t *testing.T) {
	for _, oldest := range []string{"4.2", "6", "10"} {
		for _, v := range versions() {
			if got, want := below(decl.Decl{Version: v}, oldest), older(v, oldest); got != want {
				t.Errorf("below(%q, %q) = %v; want %v", v, oldest, got, want)
			}
		}
		for _, s := range ranges() {
			if s.Below == "" {
				continue
			}
			end := numbers(oldest)
			all := admitted(s)
			want := len(all) > 0 && !slices.ContainsFunc(all, func(v [3]int) bool { return slices.Compare(v[:], end[:]) >= 0 })
			if got := below(decl.Decl{Version: "99", Allows: s}, oldest); got != want {
				t.Errorf("below(%+v, %q) = %v; want %v", s, oldest, got, want)
			}
		}
		if below(decl.Decl{Version: "slim"}, oldest) {
			t.Errorf("a word is below %q", oldest)
		}
	}
}

// TestPredatingCarriesTheOldestCyclesDay asks about a product with a dated
// oldest cycle, and about those with none to carry over.
func TestPredatingCarriesTheOldestCyclesDay(t *testing.T) {
	for _, v := range append(versions(), "slim", "macos-11", "", "1.0") {
		var want catalog.Release
		name := ""
		if v != "" && strings.Trim(v[:1], "0123456789") == "" && older(v, "4.2") {
			want, name = rails.Releases[3], "<4.2"
		}
		if cycle, release, ok := predating(rails, decl.Decl{Version: v}); cycle != name || release != want || ok != (name != "") {
			t.Errorf("predating(%q) = %q, %v, %v; want %q", v, cycle, release, ok, name)
		}
		for _, p := range []catalog.Product{fresh, runners, {}} {
			if cycle, release, ok := predating(p, decl.Decl{Version: v}); cycle != "" || release != (catalog.Release{}) || ok {
				t.Errorf("predating(%s, %q) = %q, %v, %v; want none", p.Name, v, cycle, release, ok)
			}
		}
	}
}

// Why a declaration reached no cycle.
const (
	noRange   = "names a range no version can be in"
	aRange    = "names a range of versions rather than one, so whatever installs it decides which one"
	aVariant  = "names a variant or an alias, not a version"
	aMajor    = "names a major line rather than a release cycle, so it follows the newest in that line"
	unheardOf = "no release cycle covers this version"
)

// TestUnmatchedSaysWhy gives every version alone and in every range, the
// range being what is answered first.
func TestUnmatchedSaysWhy(t *testing.T) {
	alone := map[string]string{"alpine": aVariant, "latest-slim": aVariant, "": aVariant, "^1": aVariant}
	for _, v := range versions() {
		alone[v] = unheardOf
		for _, r := range rails.Releases {
			if strings.HasPrefix(r.Name, v+".") {
				alone[v] = aMajor
			}
		}
	}
	for v, reason := range alone {
		for _, s := range ranges() {
			want := reason
			switch {
			case s.From != "" && s.Below != "" && len(admitted(s)) == 0:
				want = noRange
			case s.Below != "":
				want = aRange
			}
			moving := want != noRange && want != unheardOf
			if got, gotMoving := unmatched(rails, decl.Decl{Version: v, Allows: s}); got != want || gotMoving != moving {
				t.Errorf("unmatched(%q, %+v) = %q, %v; want %q", v, s, got, gotMoving, want)
			}
		}
	}
	// A product that names its cycles with words has no variants.
	for _, v := range []string{"windows-2019", "macos", "latest", "7"} {
		if got, moving := unmatched(runners, decl.Decl{Version: v}); got != unheardOf || moving {
			t.Errorf("unmatched(runners, %q) = %q, %v; want %q", v, got, moving, unheardOf)
		}
	}
}

// newer are the cycles of rails after its first two, as a finding lists them.
var newer = []timeline.Successor{
	{Cycle: "6.0", EOL: on(2023, 3), Dated: true}, {Cycle: "6.1", EOL: on(2024, 2), Dated: true}, {Cycle: "7.0", Ended: true}, {Cycle: "10"},
}

func TestLaterIsEveryNewerCycleInOrder(t *testing.T) {
	order := rails
	for turn := range rails.Releases {
		order.Releases = slices.Concat(rails.Releases[turn:], rails.Releases[:turn])
		before := slices.Clone(order.Releases)
		for from, want := range map[string][]timeline.Successor{
			"3.0": append([]timeline.Successor{{Cycle: "4.2", EOL: on(2017, 4), Dated: true}}, newer...),
			"4.2": newer, "6.0": newer[1:], "6.1": newer[2:], "7.0": newer[3:], "10": nil, "macos-15": nil, "": nil,
		} {
			if got := later(order, from); !slices.Equal(got, want) {
				t.Errorf("later(%q) = %+v; want %+v", from, got, want)
			}
		}
		if !slices.Equal(order.Releases, before) {
			t.Errorf("later changed %v to %v", before, order.Releases)
		}
	}
	if got := later(runners, "macos-15"); got != nil {
		t.Errorf("later of a product of words = %+v; want none", got)
	}
}

func TestNamedTellsTheNameFromAnAlias(t *testing.T) {
	for name, want := range map[string]string{"rails": "name", "Rails": "name", "RAILS": "name", "ror": "alias", "rail": "alias", "": "alias"} {
		if got := named(rails, name); got != want {
			t.Errorf("named(%q) = %q; want %q", name, got, want)
		}
	}
}

// load is a catalog of the products, by the only way there is to make one.
func load(t *testing.T) *catalog.Catalog {
	t.Helper()
	data, err := json.Marshal(map[string]any{"result": []catalog.Product{opnsense, rails, fresh, runners, debian, ubuntu}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// plain and packaged are what each name reaches, outside an ecosystem and in
// the gem one: a product and how it was matched.
var (
	plain = map[string][2]string{
		"rails": {"rails", "name"}, "Rails": {"rails", "name"}, "ror": {"rails", "alias"}, "acme/rails": {"rails", "image"}, "fresh": {"fresh", "name"},
		"jq": {}, "acme/app": {}, "gem/rails": {}, "": {},
	}
	// An alias is no name of a package.
	packaged = map[string][2]string{"rails": {"rails", "package"}, "Rails": {"rails", "package"}, "ror": {}, "acme/rails": {}, "fresh": {}, "jq": {}, "": {}}
)

func TestProductLooksWhereTheNameIsFrom(t *testing.T) {
	c := load(t)
	for ecosystem, names := range map[string]map[string][2]string{"": plain, "gem": packaged} {
		for name, want := range names {
			p, matched, ok := product(c, ecosystem, name)
			if p.Name != want[0] || ok != (want[0] != "") || (ok && matched != want[1]) {
				t.Errorf("product(%q, %q) = %q, %q, %v; want %q", ecosystem, name, p.Name, matched, ok, want)
			}
		}
	}
}

func TestTrackedIsAnyNameThatReachesAProduct(t *testing.T) {
	c := load(t)
	for ecosystem, names := range map[string]map[string][2]string{"": plain, "gem": packaged} {
		for name, want := range names {
			if got := tracked(c, ecosystem, name); got != (want[0] != "") {
				t.Errorf("tracked(%q, %q) = %v; want %v", ecosystem, name, got, want[0] != "")
			}
		}
	}
}

// line is one line an extractor handed over, read or not, and where it
// should end up. The places are filled in when it is put in a file.
type line struct {
	d    *decl.Decl
	u    *decl.Unreadable
	want Result
}

func lines() []line {
	row := func(cycle, version, matched, dated string, eol time.Time, later []timeline.Successor) Result {
		return Result{Findings: []timeline.Finding{{Product: "rails", Cycle: cycle, Version: version, Matched: matched, Dated: dated, Page: "https://endoflife.date/rails", EOL: eol, Later: later}}}
	}
	why := func(ecosystem, product, text, reason string) []decl.Unreadable {
		return []decl.Unreadable{{Ecosystem: ecosystem, Product: product, Text: text, Reason: reason}}
	}
	moving := func(us []decl.Unreadable) []decl.Unreadable {
		us[0].Moving = true
		return us
	}
	range61 := span.Span{From: "6.1.0", Below: "6.2"}
	out := []line{
		{d: &decl.Decl{Product: "rails", Version: "6.1.7"}, want: row("6.1", "6.1.7", "name", "cycle", on(2024, 2), newer[2:])},
		{d: &decl.Decl{Product: "ror", Version: "oak"}, want: row("6.1", "oak", "alias", "cycle", on(2024, 2), newer[2:])},
		{d: &decl.Decl{Product: "acme/rails", Version: "3.2"}, want: row("<4.2", "3.2", "image", "predates", on(2017, 4), newer)},
		{d: &decl.Decl{Ecosystem: "gem", Product: "rails", Version: "~> 6.1.0", Allows: range61}, want: row("6.1", "~> 6.1.0", "package", "cycle", on(2024, 2), newer[2:])},
		{d: &decl.Decl{Version: "jessie"}, want: Result{Findings: []timeline.Finding{{
			Product: "debian", Cycle: "8", Version: "jessie", Matched: "codename", Dated: "cycle", Page: "https://endoflife.date/debian",
			EOL: on(2020, 7), Later: []timeline.Successor{{Cycle: "12", EOL: on(2028, 6), Dated: true}},
		}}}},
		{d: &decl.Decl{Version: "noble"}, want: Result{Undated: []timeline.Undated{{Product: "ubuntu", Cycle: "24.04"}}}},
		{d: &decl.Decl{Version: "xenial"}, want: Result{Ended: []timeline.Undated{{Product: "ubuntu", Cycle: "16.04"}}}},
		// A word no distribution has was a build variant, whatever else goes
		// by it.
		{d: &decl.Decl{Version: "slim"}},
		{d: &decl.Decl{Version: "free"}},
		{d: &decl.Decl{Version: "oak"}},
		{d: &decl.Decl{Product: "rails", Version: "10.1"}, want: Result{Undated: []timeline.Undated{{Product: "rails", Cycle: "10"}}}},
		{d: &decl.Decl{Product: "ror", Version: "7.0"}, want: Result{Ended: []timeline.Undated{{Product: "rails", Cycle: "7.0"}}}},
		{d: &decl.Decl{Product: "ror", Version: "11"}, want: Result{Unreadable: why("", "rails", "11", unheardOf)}},
		{d: &decl.Decl{Product: "rails", Version: "6"}, want: Result{Moving: moving(why("", "rails", "6", aMajor))}},
		{d: &decl.Decl{Ecosystem: "gem", Product: "rails", Version: ">= 9", Allows: span.Span{From: "6", Below: "8"}}, want: Result{Moving: moving(why("gem", "rails", ">= 9", aRange))}},
	}
	untracked := decl.Decl{Ecosystem: "gem", Product: "ror", Version: "~> 6.1.0", Allows: range61}
	out = append(out, line{d: &untracked, want: Result{Untracked: []decl.Decl{untracked}}})
	for _, move := range []bool{false, true} {
		for product, known := range map[string]bool{"rails": true, "": true, "ror": false} {
			u := decl.Unreadable{Ecosystem: "gem", Product: product, Text: "latest", Reason: "why", Moving: move}
			l := line{u: &u}
			switch {
			case !known:
				l.want.Untracked = []decl.Decl{{Ecosystem: "gem", Product: product, Version: "latest"}}
			case move:
				l.want.Moving = []decl.Unreadable{u}
			default:
				l.want.Unreadable = []decl.Unreadable{u}
			}
			out = append(out, l)
		}
	}
	return out
}

// collect adds one line's result to another's, each entry given its place.
func collect(r *Result, more Result, at decl.Source) {
	for _, f := range more.Findings {
		f.Source = at
		r.Findings = append(r.Findings, f)
	}
	for _, u := range more.Unreadable {
		u.Source = at
		r.Unreadable = append(r.Unreadable, u)
	}
	for _, u := range more.Moving {
		u.Source = at
		r.Moving = append(r.Moving, u)
	}
	for _, d := range more.Untracked {
		d.Source = at
		r.Untracked = append(r.Untracked, d)
	}
	for _, u := range more.Undated {
		u.Source = at
		r.Undated = append(r.Undated, u)
	}
	for _, u := range more.Ended {
		u.Source = at
		r.Ended = append(r.Ended, u)
	}
}

// TestAllFilesEveryLine hands over every pair of lines in either order, and
// holds that each ends up where it would alone. What is set aside is in the
// order of the file, and the rows in the order they were handed over.
func TestAllFilesEveryLine(t *testing.T) {
	c := load(t)
	all := lines()
	for _, a := range all {
		for _, b := range all {
			for _, swapped := range []bool{false, true} {
				places := []decl.Source{{File: "Gemfile", Line: 8}, {File: "Gemfile", Line: 62}}
				var ds []decl.Decl
				var us []decl.Unreadable
				var want Result
				for i, l := range []line{a, b} {
					collect(&want, l.want, places[i])
				}
				given := []int{0, 1}
				if swapped {
					slices.Reverse(given)
					slices.Reverse(want.Findings)
				}
				for _, i := range given {
					l := []line{a, b}[i]
					if l.d != nil {
						d := *l.d
						d.Source = places[i]
						ds = append(ds, d)
					} else {
						u := *l.u
						u.Source = places[i]
						us = append(us, u)
					}
				}
				gaveDs, gaveUs := slices.Clone(ds), slices.Clone(us)
				if got := All(c, ds, us); !reflect.DeepEqual(got, want) {
					t.Errorf("All(%+v, %+v) = %+v; want %+v", ds, us, got, want)
				}
				if !slices.Equal(ds, gaveDs) || !slices.Equal(us, gaveUs) {
					t.Errorf("All changed what it was given: %+v, %+v", ds, us)
				}
			}
		}
	}
}

// TestAllNeedsNoCatalogForLinesThatNameNothing gives it none.
func TestAllNeedsNoCatalogForLinesThatNameNothing(t *testing.T) {
	for n := range 4 {
		var us []decl.Unreadable
		var want Result
		for i := range n {
			u := decl.Unreadable{Text: "ubuntu-latest", Moving: i%2 == 0, Source: decl.Source{File: "ci.yml", Line: i}}
			us = append(us, u)
			if u.Moving {
				want.Moving = append(want.Moving, u)
			} else {
				want.Unreadable = append(want.Unreadable, u)
			}
		}
		if got := All(nil, nil, us); !reflect.DeepEqual(got, want) {
			t.Errorf("All(%+v) = %+v; want %+v", us, got, want)
		}
	}
}
