package resolve

import (
	"reflect"
	"testing"
	"time"

	"github.com/iwamot/eolwhen/internal/catalog"
	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/timeline"
)

// A few products as endoflife.date publishes them, with fewer cycles.
var published, _ = catalog.Decode([]byte(`{"result": [
{"name": "redis", "links": {"html": "https://endoflife.date/redis"}, "releases": [
	{"name": "7.0", "eolFrom": "2024-07-29", "isEol": true},
	{"name": "6.2", "eolFrom": "2027-02-28"},
	{"name": "4.0", "eolFrom": "2020-04-30", "isEol": true}]},
{"name": "rails", "aliases": ["rubyonrails"], "identifiers": [{"type": "purl", "id": "pkg:gem/rails"}], "releases": [
	{"name": "8.1"},
	{"name": "7.1", "eolFrom": "2025-10-01", "isEol": true},
	{"name": "7.0", "eolFrom": "2025-04-01", "isEol": true},
	{"name": "5.0", "isEol": true}]},
{"name": "opensearch", "identifiers": [{"type": "purl", "id": "pkg:docker/opensearchproject/opensearch"}], "releases": [{"name": "2"}]},
{"name": "debian", "releases": [{"name": "12", "codename": "Bookworm", "eolFrom": "2028-06-30"}]},
{"name": "devuan", "releases": [{"name": "5", "codename": "Daedalus", "eolFrom": "2028-06-30"}]},
{"name": "github-actions-runner-images", "releases": [{"name": "macos-15"}, {"name": "macos-13", "eolFrom": "2025-12-04"}]}
]}`))

// The products of the catalog above by themselves.
var (
	redis = catalog.Product{Name: "redis", Links: catalog.Links{HTML: "https://endoflife.date/redis"}, Releases: []catalog.Release{
		{Name: "7.0", EOLFrom: "2024-07-29", IsEOL: true}, {Name: "6.2", EOLFrom: "2027-02-28"}, {Name: "4.0", EOLFrom: "2020-04-30", IsEOL: true}}}
	rails = catalog.Product{Name: "rails", Aliases: []string{"rubyonrails"}, Identifiers: []catalog.Identifier{{Type: "purl", ID: "pkg:gem/rails"}}, Releases: []catalog.Release{
		{Name: "8.1"}, {Name: "7.1", EOLFrom: "2025-10-01", IsEOL: true}, {Name: "7.0", EOLFrom: "2025-04-01", IsEOL: true}, {Name: "5.0", IsEOL: true}}}
	opensearch = catalog.Product{Name: "opensearch", Identifiers: []catalog.Identifier{{Type: "purl", ID: "pkg:docker/opensearchproject/opensearch"}}, Releases: []catalog.Release{{Name: "2"}}}
	debian     = catalog.Product{Name: "debian", Releases: []catalog.Release{{Name: "12", Codename: "Bookworm", EOLFrom: "2028-06-30"}}}
	runners    = catalog.Product{Name: "github-actions-runner-images", Releases: []catalog.Release{{Name: "macos-15"}, {Name: "macos-13", EOLFrom: "2025-12-04"}}}
)

// What a declaration of redis 6.2 comes to, and one of redis 3.2.
var (
	redis6 = timeline.Finding{Product: "redis", Cycle: "6.2", Version: "6.2.1", Matched: "name", Dated: "cycle", Page: "https://endoflife.date/redis",
		EOL: time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC), Source: decl.Source{File: "a", Line: 1},
		Later: []timeline.Successor{{Cycle: "7.0", EOL: time.Date(2024, 7, 29, 0, 0, 0, 0, time.UTC), Dated: true, Ended: true}}}
	redis3 = timeline.Finding{Product: "redis", Cycle: "<4.0", Version: "3.2", Matched: "name", Dated: "predates", Page: "https://endoflife.date/redis",
		EOL: time.Date(2020, 4, 30, 0, 0, 0, 0, time.UTC), Source: decl.Source{File: "a", Line: 2},
		Later: []timeline.Successor{{Cycle: "6.2", EOL: time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC), Dated: true}, {Cycle: "7.0", EOL: time.Date(2024, 7, 29, 0, 0, 0, 0, time.UTC), Dated: true, Ended: true}}}
)

func TestAll(t *testing.T) {
	for _, tt := range []struct {
		c    catalog.Catalog
		ds   []decl.Decl
		us   []decl.Unreadable
		want Result
	}{
		{published,
			[]decl.Decl{
				{Product: "redis", Version: "3.2", Source: decl.Source{File: "a", Line: 2}},
				{Product: "redis", Version: "6.2.1", Source: decl.Source{File: "a", Line: 1}},
				{Product: "jq", Version: "1.7", Source: decl.Source{File: "b", Line: 9}},
				{Product: "redis", Version: "9", Source: decl.Source{File: "a", Line: 3}},
				{Ecosystem: "gem", Product: "rails", Version: "8.1.0", Source: decl.Source{File: "c"}},
				{Ecosystem: "gem", Product: "rails", Version: "5.0.0", Source: decl.Source{File: "d"}},
				{Ecosystem: "gem", Product: "rails", Version: "7", Source: decl.Source{File: "e", Line: 8}},
			},
			[]decl.Unreadable{
				{Product: "redis", Text: "x", Source: decl.Source{File: "a", Line: 62}},
				{Product: "yq", Text: "latest", Moving: true, Source: decl.Source{File: "b", Line: 1}},
				{Text: "ubuntu-latest", Moving: true, Source: decl.Source{File: "e", Line: 70}},
			},
			Result{
				Findings: []timeline.Finding{redis3, redis6},
				Unreadable: []decl.Unreadable{
					{Product: "redis", Text: "9", Reason: "no release cycle covers this version", Source: decl.Source{File: "a", Line: 3}},
					{Product: "redis", Text: "x", Source: decl.Source{File: "a", Line: 62}},
				},
				Moving: []decl.Unreadable{
					{Ecosystem: "gem", Product: "rails", Text: "7", Reason: "names a major line rather than a release cycle, so it follows the newest in that line", Moving: true, Source: decl.Source{File: "e", Line: 8}},
					{Text: "ubuntu-latest", Moving: true, Source: decl.Source{File: "e", Line: 70}},
				},
				Untracked: []decl.Decl{
					{Product: "yq", Version: "latest", Source: decl.Source{File: "b", Line: 1}},
					{Product: "jq", Version: "1.7", Source: decl.Source{File: "b", Line: 9}},
				},
				Undated: []timeline.Undated{{Product: "rails", Cycle: "8.1", Source: decl.Source{File: "c"}}},
				Ended:   []timeline.Undated{{Product: "rails", Cycle: "5.0", Source: decl.Source{File: "d"}}},
			}},
		// Nothing has to be looked up.
		{catalog.Catalog{}, nil, []decl.Unreadable{{Text: "x"}}, Result{Unreadable: []decl.Unreadable{{Text: "x"}}}},
		{catalog.Catalog{}, nil, nil, Result{}},
	} {
		if got := All(tt.c, tt.ds, tt.us); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("All(%+v, %+v) = %+v, want %+v", tt.ds, tt.us, got, tt.want)
		}
	}
}

func TestJoin(t *testing.T) {
	for _, tt := range []struct {
		parts []Result
		want  Result
	}{
		{[]Result{
			{Findings: []timeline.Finding{{Product: "a"}}, Unreadable: []decl.Unreadable{{Text: "a"}}, Moving: []decl.Unreadable{{Text: "b"}}},
			{Untracked: []decl.Decl{{Product: "a"}}, Undated: []timeline.Undated{{Product: "a"}}, Ended: []timeline.Undated{{Product: "b"}}},
			{Findings: []timeline.Finding{{Product: "c"}}, Unreadable: []decl.Unreadable{{Text: "c"}}, Moving: []decl.Unreadable{{Text: "d"}}, Untracked: []decl.Decl{{Product: "d"}}, Undated: []timeline.Undated{{Product: "e"}}, Ended: []timeline.Undated{{Product: "f"}}},
		}, Result{
			Findings:   []timeline.Finding{{Product: "a"}, {Product: "c"}},
			Unreadable: []decl.Unreadable{{Text: "a"}, {Text: "c"}},
			Moving:     []decl.Unreadable{{Text: "b"}, {Text: "d"}},
			Untracked:  []decl.Decl{{Product: "a"}, {Product: "d"}},
			Undated:    []timeline.Undated{{Product: "a"}, {Product: "e"}},
			Ended:      []timeline.Undated{{Product: "b"}, {Product: "f"}},
		}},
		{nil, Result{}},
	} {
		if got := join(tt.parts...); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("join(%+v) = %+v, want %+v", tt.parts, got, tt.want)
		}
	}
}

func TestUnread(t *testing.T) {
	for _, tt := range []struct {
		c    catalog.Catalog
		u    decl.Unreadable
		want Result
	}{
		{published, decl.Unreadable{Product: "redis", Text: "x"}, Result{Unreadable: []decl.Unreadable{{Product: "redis", Text: "x"}}}},
		{published, decl.Unreadable{Product: "redis", Text: "latest", Moving: true}, Result{Moving: []decl.Unreadable{{Product: "redis", Text: "latest", Moving: true}}}},
		{published, decl.Unreadable{Text: "ubuntu-latest", Moving: true}, Result{Moving: []decl.Unreadable{{Text: "ubuntu-latest", Moving: true}}}},
		{published, decl.Unreadable{Text: "x"}, Result{Unreadable: []decl.Unreadable{{Text: "x"}}}},
		{published, decl.Unreadable{Ecosystem: "gem", Product: "redis", Text: ">= 4", Reason: "r", Moving: true, Source: decl.Source{File: "a", Line: 2}},
			Result{Untracked: []decl.Decl{{Ecosystem: "gem", Product: "redis", Version: ">= 4", Source: decl.Source{File: "a", Line: 2}}}}},
	} {
		if got := unread(tt.c, tt.u); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("unread(%+v) = %+v, want %+v", tt.u, got, tt.want)
		}
	}
}

func TestDeclared(t *testing.T) {
	for _, tt := range []struct {
		c    catalog.Catalog
		d    decl.Decl
		want Result
	}{
		{published, decl.Decl{Product: "redis", Version: "6.2.1", Source: decl.Source{File: "a", Line: 1}}, Result{Findings: []timeline.Finding{redis6}}},
		{published, decl.Decl{Product: "redis", Version: "3.2", Source: decl.Source{File: "a", Line: 2}}, Result{Findings: []timeline.Finding{redis3}}},
		{published, decl.Decl{Product: "Redis", Version: "9", Source: decl.Source{File: "a", Line: 1}},
			Result{Unreadable: []decl.Unreadable{{Product: "redis", Text: "9", Reason: "no release cycle covers this version", Source: decl.Source{File: "a", Line: 1}}}}},
		{published, decl.Decl{Ecosystem: "gem", Product: "rails", Version: ">= 7, < 8", Allows: span.Span{From: "7", Below: "8"}},
			Result{Moving: []decl.Unreadable{{Ecosystem: "gem", Product: "rails", Text: ">= 7, < 8", Reason: "names a range of versions rather than one, so whatever installs it decides which one", Moving: true}}}},
		{published, decl.Decl{Ecosystem: "gem", Product: "redis", Version: "4.0"}, Result{Untracked: []decl.Decl{{Ecosystem: "gem", Product: "redis", Version: "4.0"}}}},
		{published, decl.Decl{Version: "slim"}, Result{}},
		{published, decl.Decl{}, Result{}},
	} {
		if got := declared(tt.c, tt.d); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("declared(%+v) = %+v, want %+v", tt.d, got, tt.want)
		}
	}
}

func TestUnplaced(t *testing.T) {
	for _, tt := range []struct {
		u    decl.Unreadable
		want Result
	}{
		{decl.Unreadable{Text: "a", Moving: true}, Result{Moving: []decl.Unreadable{{Text: "a", Moving: true}}}},
		{decl.Unreadable{Text: "a"}, Result{Unreadable: []decl.Unreadable{{Text: "a"}}}},
	} {
		if got := unplaced(tt.u); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("unplaced(%+v) = %+v, want %+v", tt.u, got, tt.want)
		}
	}
}

func TestInOrder(t *testing.T) {
	for _, tt := range []struct{ r, want Result }{
		{Result{
			Findings:   []timeline.Finding{{Source: decl.Source{File: "b"}}, {Source: decl.Source{File: "a"}}},
			Unreadable: []decl.Unreadable{{Source: decl.Source{File: "b"}}, {Source: decl.Source{File: "a"}}},
			Moving:     []decl.Unreadable{{Source: decl.Source{File: "d"}}, {Source: decl.Source{File: "c"}}},
			Untracked:  []decl.Decl{{Source: decl.Source{File: "b"}}, {Source: decl.Source{File: "a"}}},
			Undated:    []timeline.Undated{{Source: decl.Source{File: "b"}}, {Source: decl.Source{File: "a"}}},
			Ended:      []timeline.Undated{{Source: decl.Source{File: "d"}}, {Source: decl.Source{File: "c"}}},
		}, Result{
			Findings:   []timeline.Finding{{Source: decl.Source{File: "b"}}, {Source: decl.Source{File: "a"}}},
			Unreadable: []decl.Unreadable{{Source: decl.Source{File: "a"}}, {Source: decl.Source{File: "b"}}},
			Moving:     []decl.Unreadable{{Source: decl.Source{File: "c"}}, {Source: decl.Source{File: "d"}}},
			Untracked:  []decl.Decl{{Source: decl.Source{File: "a"}}, {Source: decl.Source{File: "b"}}},
			Undated:    []timeline.Undated{{Source: decl.Source{File: "a"}}, {Source: decl.Source{File: "b"}}},
			Ended:      []timeline.Undated{{Source: decl.Source{File: "c"}}, {Source: decl.Source{File: "d"}}},
		}},
		{Result{}, Result{}},
	} {
		if got := inOrder(tt.r); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("inOrder(%+v) = %+v, want %+v", tt.r, got, tt.want)
		}
	}
}

func TestUnreadableInOrder(t *testing.T) {
	for _, tt := range []struct{ us, want []decl.Unreadable }{
		{[]decl.Unreadable{{Text: "1", Source: decl.Source{File: "a", Line: 62}}, {Text: "2", Source: decl.Source{File: "a", Line: 8}}, {Text: "3", Source: decl.Source{File: "a", Line: 62}}},
			[]decl.Unreadable{{Text: "2", Source: decl.Source{File: "a", Line: 8}}, {Text: "1", Source: decl.Source{File: "a", Line: 62}}, {Text: "3", Source: decl.Source{File: "a", Line: 62}}}},
		{nil, nil},
	} {
		if got := unreadableInOrder(tt.us); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("unreadableInOrder(%+v) = %+v, want %+v", tt.us, got, tt.want)
		}
	}
}

func TestDeclaredInOrder(t *testing.T) {
	for _, tt := range []struct{ ds, want []decl.Decl }{
		{[]decl.Decl{{Version: "1", Source: decl.Source{File: "b"}}, {Version: "2", Source: decl.Source{File: "a"}}, {Version: "3", Source: decl.Source{File: "b"}}},
			[]decl.Decl{{Version: "2", Source: decl.Source{File: "a"}}, {Version: "1", Source: decl.Source{File: "b"}}, {Version: "3", Source: decl.Source{File: "b"}}}},
		{nil, nil},
	} {
		if got := declaredInOrder(tt.ds); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("declaredInOrder(%+v) = %+v, want %+v", tt.ds, got, tt.want)
		}
	}
}

func TestUndatedInOrder(t *testing.T) {
	for _, tt := range []struct{ us, want []timeline.Undated }{
		{[]timeline.Undated{{Cycle: "1", Source: decl.Source{File: "b"}}, {Cycle: "2", Source: decl.Source{File: "a"}}, {Cycle: "3", Source: decl.Source{File: "b"}}},
			[]timeline.Undated{{Cycle: "2", Source: decl.Source{File: "a"}}, {Cycle: "1", Source: decl.Source{File: "b"}}, {Cycle: "3", Source: decl.Source{File: "b"}}}},
		{nil, nil},
	} {
		if got := undatedInOrder(tt.us); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("undatedInOrder(%+v) = %+v, want %+v", tt.us, got, tt.want)
		}
	}
}

func TestTracked(t *testing.T) {
	for _, tt := range []struct {
		c               catalog.Catalog
		ecosystem, name string
		want            bool
	}{
		{published, "", "redis", true},
		{published, "gem", "rails", true},
		{published, "", "opensearchproject/opensearch", true},
		{published, "gem", "redis", false},
		{published, "", "jq", false},
		{catalog.Catalog{}, "", "redis", false},
	} {
		if got := tracked(tt.c, tt.ecosystem, tt.name); got != tt.want {
			t.Errorf("tracked(%q, %q) = %v, want %v", tt.ecosystem, tt.name, got, tt.want)
		}
	}
}

func TestProduct(t *testing.T) {
	for _, tt := range []struct {
		c               catalog.Catalog
		ecosystem, name string
		want            catalog.Product
		matched         string
		ok              bool
	}{
		{published, "", "redis", redis, "name", true},
		{published, "", "RubyOnRails", rails, "alias", true},
		{published, "", "opensearchproject/opensearch", opensearch, "image", true},
		{published, "gem", "rails", rails, "package", true},
		{published, "gem", "rubyonrails", catalog.Product{}, "package", false},
		{published, "docker", "opensearchproject/opensearch", opensearch, "package", true},
		{published, "", "jq", catalog.Product{}, "image", false},
		{published, "", "", catalog.Product{}, "image", false},
	} {
		if got, matched, ok := product(tt.c, tt.ecosystem, tt.name); !reflect.DeepEqual(got, tt.want) || matched != tt.matched || ok != tt.ok {
			t.Errorf("product(%q, %q) = %+v, %q, %v, want %+v, %q, %v", tt.ecosystem, tt.name, got, matched, ok, tt.want, tt.matched, tt.ok)
		}
	}
}

func TestNamed(t *testing.T) {
	for _, tt := range []struct {
		p          catalog.Product
		name, want string
	}{
		{rails, "rails", "name"},
		{rails, "Rails", "name"},
		{rails, "rubyonrails", "alias"},
	} {
		if got := named(tt.p, tt.name); got != tt.want {
			t.Errorf("named(%+v, %q) = %q, want %q", tt.p, tt.name, got, tt.want)
		}
	}
}

func TestPredating(t *testing.T) {
	for _, tt := range []struct {
		p       catalog.Product
		d       decl.Decl
		cycle   string
		release catalog.Release
		ok      bool
	}{
		{redis, decl.Decl{Version: "3.2"}, "<4.0", catalog.Release{Name: "4.0", EOLFrom: "2020-04-30", IsEOL: true}, true},
		{redis, decl.Decl{Version: "~> 3.2", Allows: span.Span{From: "3.2", Below: "4"}}, "<4.0", catalog.Release{Name: "4.0", EOLFrom: "2020-04-30", IsEOL: true}, true},
		{redis, decl.Decl{Version: ">= 3, < 8", Allows: span.Span{From: "3", Below: "8"}}, "", catalog.Release{}, false},
		{redis, decl.Decl{Version: "4.0"}, "", catalog.Release{}, false},
		{redis, decl.Decl{Version: "9"}, "", catalog.Release{}, false},
		{redis, decl.Decl{}, "", catalog.Release{}, false},
		// The oldest cycle has no date to carry over.
		{rails, decl.Decl{Version: "4.2"}, "", catalog.Release{}, false},
		// Words have no order.
		{runners, decl.Decl{Version: "macos-11"}, "", catalog.Release{}, false},
		{catalog.Product{}, decl.Decl{Version: "3.2"}, "", catalog.Release{}, false},
	} {
		if cycle, release, ok := predating(tt.p, tt.d); cycle != tt.cycle || release != tt.release || ok != tt.ok {
			t.Errorf("predating(%+v, %+v) = %q, %+v, %v, want %q, %+v, %v", tt.p, tt.d, cycle, release, ok, tt.cycle, tt.release, tt.ok)
		}
	}
}

func TestCodename(t *testing.T) {
	for _, tt := range []struct {
		c    catalog.Catalog
		d    decl.Decl
		want Result
	}{
		{published, decl.Decl{Version: "bookworm", Source: decl.Source{File: "Dockerfile", Line: 1}},
			Result{Findings: []timeline.Finding{{Product: "debian", Cycle: "12", Version: "bookworm", Matched: "codename", Dated: "cycle", EOL: time.Date(2028, 6, 30, 0, 0, 0, 0, time.UTC), Source: decl.Source{File: "Dockerfile", Line: 1}}}}},
		{published, decl.Decl{Version: "slim"}, Result{}},
		// Official images do not stand on it.
		{published, decl.Decl{Version: "daedalus"}, Result{}},
		{published, decl.Decl{}, Result{}},
		{catalog.Catalog{}, decl.Decl{Version: "bookworm"}, Result{}},
	} {
		if got := codename(tt.c, tt.d); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("codename(%+v) = %+v, want %+v", tt.d, got, tt.want)
		}
	}
}

func TestPlaced(t *testing.T) {
	for _, tt := range []struct {
		f       found
		release catalog.Release
		want    Result
	}{
		{found{redis, "6.2", decl.Decl{Product: "redis", Version: "6.2.1", Source: decl.Source{File: "a", Line: 1}}, "name", "cycle"}, catalog.Release{Name: "6.2", EOLFrom: "2027-02-28"}, Result{Findings: []timeline.Finding{redis6}}},
		{found{redis, "<4.0", decl.Decl{Product: "redis", Version: "3.2", Source: decl.Source{File: "a", Line: 2}}, "name", "predates"}, catalog.Release{Name: "4.0", EOLFrom: "2020-04-30", IsEOL: true}, Result{Findings: []timeline.Finding{redis3}}},
		{found{rails, "8.1", decl.Decl{Source: decl.Source{File: "a", Line: 2}}, "package", "cycle"}, catalog.Release{Name: "8.1"}, Result{Undated: []timeline.Undated{{Product: "rails", Cycle: "8.1", Source: decl.Source{File: "a", Line: 2}}}}},
		{found{rails, "5.0", decl.Decl{Source: decl.Source{File: "a", Line: 2}}, "package", "cycle"}, catalog.Release{Name: "5.0", IsEOL: true}, Result{Ended: []timeline.Undated{{Product: "rails", Cycle: "5.0", Source: decl.Source{File: "a", Line: 2}}}}},
	} {
		if got := placed(tt.f, tt.release); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("placed(%+v, %+v) = %+v, want %+v", tt.f, tt.release, got, tt.want)
		}
	}
}

func TestLater(t *testing.T) {
	for _, tt := range []struct {
		p    catalog.Product
		from string
		want []timeline.Successor
	}{
		{catalog.Product{Releases: []catalog.Release{{Name: "3.10", EOLFrom: "2026-10-31"}, {Name: "3.9", IsEOL: true}, {Name: "3.11"}, {Name: "3.8"}, {Name: "beta"}}}, "3.8",
			[]timeline.Successor{{Cycle: "3.9", Ended: true}, {Cycle: "3.10", EOL: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC), Dated: true}, {Cycle: "3.11"}}},
		{redis, "7.0", nil},
		{runners, "macos-13", nil},
		{redis, "", nil},
		{catalog.Product{}, "3.8", nil},
	} {
		if got := later(tt.p, tt.from); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("later(%+v, %q) = %+v, want %+v", tt.p, tt.from, got, tt.want)
		}
	}
}

func TestUnmatched(t *testing.T) {
	for _, tt := range []struct {
		p      catalog.Product
		d      decl.Decl
		reason string
		moving bool
	}{
		{redis, decl.Decl{Version: ">= 7, < 6", Allows: span.Span{From: "7", Below: "6"}}, "names a range no version can be in", false},
		{redis, decl.Decl{Version: ">= 6, < 8", Allows: span.Span{From: "6", Below: "8"}}, "names a range of versions rather than one, so whatever installs it decides which one", true},
		{redis, decl.Decl{Version: "alpine"}, "names a variant or an alias, not a version", true},
		{redis, decl.Decl{}, "names a variant or an alias, not a version", true},
		{redis, decl.Decl{Version: ":"}, "names a variant or an alias, not a version", true},
		{redis, decl.Decl{Version: "7"}, "names a major line rather than a release cycle, so it follows the newest in that line", true},
		{redis, decl.Decl{Version: "9"}, "no release cycle covers this version", false},
		{redis, decl.Decl{Version: "0.1"}, "no release cycle covers this version", false},
		{runners, decl.Decl{Version: "macos-99"}, "no release cycle covers this version", false},
	} {
		if reason, moving := unmatched(tt.p, tt.d); reason != tt.reason || moving != tt.moving {
			t.Errorf("unmatched(%+v, %+v) = %q, %v, want %q, %v", tt.p, tt.d, reason, moving, tt.reason, tt.moving)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, tt := range []struct {
		p       catalog.Product
		v, want string
		ok      bool
	}{
		{redis, "6.2.1", "6.2", true},
		{debian, "bookworm", "12", true},
		{debian, "12.4", "12", true},
		{runners, "macos-13", "macos-13", true},
		{redis, "7.0-rc1", "7.0", true},
		{debian, "12rc1", "12", true},
		{redis, "7rc1", "", false},
		{redis, "6", "", false},
		{redis, "", "", false},
	} {
		if got, ok := match(tt.p, tt.v); got != tt.want || ok != tt.ok {
			t.Errorf("match(%+v, %q) = %q, %v, want %q, %v", tt.p, tt.v, got, ok, tt.want, tt.ok)
		}
	}
}

func TestBelow(t *testing.T) {
	for _, tt := range []struct {
		d      decl.Decl
		oldest string
		want   bool
	}{
		{decl.Decl{Version: "3.2"}, "4.0", true},
		{decl.Decl{Version: "4.0"}, "4.0", false},
		{decl.Decl{Version: "3.2rc1"}, "4.0", true},
		{decl.Decl{Version: "4.0rc1"}, "4.0", false},
		{decl.Decl{Version: "beta"}, "4.0", false},
		{decl.Decl{Version: "5.0", Allows: span.Span{From: "3.2", Below: "4"}}, "4.0", true},
		{decl.Decl{Version: "3.2", Allows: span.Span{From: "3.2", Below: "5"}}, "4.0", false},
	} {
		if got := below(tt.d, tt.oldest); got != tt.want {
			t.Errorf("below(%+v, %q) = %v, want %v", tt.d, tt.oldest, got, tt.want)
		}
	}
}

func TestReach(t *testing.T) {
	for _, tt := range []struct {
		p    catalog.Product
		d    decl.Decl
		want string
		ok   bool
	}{
		{redis, decl.Decl{Version: "6.2.1"}, "6.2", true},
		{rails, decl.Decl{Version: "~> 7.0.1", Allows: span.Span{From: "7.0.1", Below: "7.1"}}, "7.0", true},
		{rails, decl.Decl{Version: "7.0", Allows: span.Span{From: "7.0", Below: "8"}}, "", false},
		{redis, decl.Decl{Version: "9"}, "", false},
		{redis, decl.Decl{}, "", false},
	} {
		if got, ok := reach(tt.p, tt.d); got != tt.want || ok != tt.ok {
			t.Errorf("reach(%+v, %+v) = %q, %v, want %q, %v", tt.p, tt.d, got, ok, tt.want, tt.ok)
		}
	}
}
