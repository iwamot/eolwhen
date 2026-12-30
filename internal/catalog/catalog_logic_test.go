package catalog

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

// Products as endoflife.date publishes them, with fewer release cycles.
var (
	rails = Product{
		Name:        "rails",
		Label:       "Ruby on Rails",
		Aliases:     []string{"rubyonrails"},
		Identifiers: []Identifier{{"repology", "ruby:rails"}, {"purl", "pkg:gem/rails"}, {"cpe", "cpe:2.3:a:rubyonrails:rails"}},
		Links:       Links{HTML: "https://endoflife.date/rails"},
		Releases:    []Release{{Name: "8.0", EOLFrom: "2026-11-07"}, {Name: "7.0", EOLFrom: "2025-04-01", IsEOL: true}},
	}
	debian = Product{
		Name:        "debian",
		Identifiers: []Identifier{{"purl", "pkg:docker/library/debian"}, {"purl", "pkg:oci/debian?repository_url=ghcr.io/acme"}},
		Releases:    []Release{{Name: "13", Codename: "Trixie"}, {Name: "12", Codename: "Bookworm"}},
	}
	ubuntu = Product{Name: "ubuntu", Releases: []Release{{Name: "24.04", Codename: "Noble Numbat"}}}
	small  = Catalog{
		byName:    map[string]Product{"rails": rails, "rubyonrails": rails, "debian": debian},
		byPackage: map[string]Product{"gem/rails": rails, "docker/library/debian": debian, "docker/ghcr.io/acme/debian": debian, "pypi/typing-extensions": ubuntu},
	}
)

func TestTag(t *testing.T) {
	for _, tt := range []struct {
		r    Release
		want string
	}{
		{Release{Codename: "Noble Numbat"}, "noble"},
		{Release{Codename: "Trixie"}, "trixie"},
		{Release{Name: "3.9"}, ""},
		{Release{Codename: " x"}, ""},
	} {
		if got := tt.r.tag(); got != tt.want {
			t.Errorf("%+v.tag() = %q, want %q", tt.r, got, tt.want)
		}
	}
}

func TestEOL(t *testing.T) {
	for _, tt := range []struct {
		r    Release
		want time.Time
		ok   bool
	}{
		{Release{EOLFrom: "2024-10-07"}, time.Date(2024, 10, 7, 0, 0, 0, 0, time.UTC), true},
		{Release{EOLFrom: "2024-02-29"}, time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC), true},
		{Release{EOLFrom: "2023-02-29"}, time.Time{}, false},
		{Release{EOLFrom: "2024-10"}, time.Time{}, false},
		{Release{EOLFrom: "2024-10-07T00:00:00Z"}, time.Time{}, false},
		{Release{IsEOL: true}, time.Time{}, false},
	} {
		if got, ok := tt.r.EOL(); got != tt.want || ok != tt.ok {
			t.Errorf("%+v.EOL() = %v, %v, want %v, %v", tt.r, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPage(t *testing.T) {
	for _, tt := range []struct {
		p    Product
		want string
	}{
		{rails, "https://endoflife.date/rails"},
		{debian, ""},
	} {
		if got := tt.p.Page(); got != tt.want {
			t.Errorf("%+v.Page() = %q, want %q", tt.p, got, tt.want)
		}
	}
}

// The purls are written as the specification of package-url has them.
func TestPackageOf(t *testing.T) {
	for _, tt := range []struct {
		id   Identifier
		want pkg
		ok   bool
	}{
		{Identifier{"purl", "pkg:gem/rails"}, pkg{"gem", "rails"}, true},
		{Identifier{"purl", "pkg:gem/ruby-advisory-db-check@0.12.4"}, pkg{"gem", "ruby-advisory-db-check"}, true},
		{Identifier{"purl", "pkg:npm/%40angular/core"}, pkg{"npm", "@angular/core"}, true},
		{Identifier{"purl", "pkg:npm/%40angular/animation@12.3.1"}, pkg{"npm", "@angular/animation"}, true},
		{Identifier{"purl", "pkg:golang/google.golang.org/genproto#googleapis/api/annotations"}, pkg{"golang", "google.golang.org/genproto"}, true},
		{Identifier{"purl", "pkg:maven/org.apache.xmlgraphics/batik-anim@1.9.1?packaging=sources"}, pkg{"maven", "org.apache.xmlgraphics/batik-anim"}, true},
		{Identifier{"purl", "pkg:rpm/fedora/curl?arch=i386"}, pkg{"rpm", "fedora/curl"}, true},
		{Identifier{"purl", "pkg:PyPI/Django_Rest"}, pkg{"pypi", "django-rest"}, true},
		{Identifier{"purl", "pkg:docker/library/python"}, pkg{"docker", "library/python"}, true},
		{Identifier{"purl", "pkg:docker/customer/dockerimage@sha256:244fd47e?repository_url=gcr.io"}, pkg{"docker", "gcr.io/customer/dockerimage"}, true},
		{Identifier{"purl", "pkg:oci/deno?repository_url=ghcr.io/denoland"}, pkg{"docker", "ghcr.io/denoland/deno"}, true},
		{Identifier{"cpe", "pkg:gem/rails"}, pkg{}, false},
		{Identifier{"purl", "cpe:2.3:a:rubyonrails:rails"}, pkg{}, false},
		{Identifier{"purl", "pkg:gem"}, pkg{}, false},
		{Identifier{"purl", "pkg:gem/"}, pkg{}, false},
		{Identifier{"purl", "pkg:/rails"}, pkg{}, false},
		{Identifier{"purl", "pkg:npm/%4"}, pkg{}, false},
		{Identifier{}, pkg{}, false},
	} {
		if got, ok := packageOf(tt.id); got != tt.want || ok != tt.ok {
			t.Errorf("packageOf(%+v) = %+v, %v, want %+v, %v", tt.id, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPackages(t *testing.T) {
	for _, tt := range []struct {
		p    Product
		want []pkg
	}{
		{rails, []pkg{{"gem", "rails"}}},
		{debian, []pkg{{"docker", "library/debian"}, {"docker", "ghcr.io/acme/debian"}}},
		{ubuntu, nil},
	} {
		if got := tt.p.packages(); !slices.Equal(got, tt.want) {
			t.Errorf("%+v.packages() = %+v, want %+v", tt.p, got, tt.want)
		}
	}
}

func TestRepository(t *testing.T) {
	for _, tt := range []struct{ purl, want string }{
		{"pkg:oci/deno?repository_url=ghcr.io/denoland", "ghcr.io/denoland/"},
		{"pkg:oci/deno?repository_url=ghcr.io/denoland/", "ghcr.io/denoland/"},
		{"pkg:oci/deno?tag=1&repository_url=ghcr.io%2Fdenoland#x", "ghcr.io/denoland/"},
		{"pkg:oci/keycloak?repository_url=quay.io/repository/keycloak", "quay.io/keycloak/"},
		{"pkg:oci/keycloak?repository_url=quay.io/keycloak", "quay.io/keycloak/"},
		{"pkg:docker/library/python", ""},
		{"pkg:oci/deno?tag=1", ""},
		{"pkg:oci/deno?repository_url=", ""},
		{"pkg:oci/deno?repository_url=%zz", ""},
		{"pkg:oci/deno#?repository_url=x", ""},
		{"", ""},
	} {
		if got := repository(tt.purl); got != tt.want {
			t.Errorf("repository(%q) = %q, want %q", tt.purl, got, tt.want)
		}
	}
}

// PyPA gives the names as ones that are all the same to PyPI.
func TestNormalized(t *testing.T) {
	for _, tt := range []struct{ ecosystem, name, want string }{
		{"pypi", "friendly-bard", "friendly-bard"},
		{"pypi", "Friendly-Bard", "friendly-bard"},
		{"pypi", "FRIENDLY-BARD", "friendly-bard"},
		{"pypi", "friendly.bard", "friendly-bard"},
		{"pypi", "friendly_bard", "friendly-bard"},
		{"pypi", "friendly--bard", "friendly-bard"},
		{"pypi", "FrIeNdLy-._.-bArD", "friendly-bard"},
		{"npm", "Socket.IO", "socket.io"},
		{"gem", "a__b", "a__b"},
		{"pypi", "", ""},
	} {
		if got := normalized(tt.ecosystem, tt.name); got != tt.want {
			t.Errorf("normalized(%q, %q) = %q, want %q", tt.ecosystem, tt.name, got, tt.want)
		}
	}
}

func TestCycles(t *testing.T) {
	for _, tt := range []struct {
		p    Product
		want []string
	}{
		{rails, []string{"8.0", "7.0"}},
		{Product{Name: "x"}, nil},
	} {
		if got := tt.p.Cycles(); !slices.Equal(got, tt.want) {
			t.Errorf("%+v.Cycles() = %q, want %q", tt.p, got, tt.want)
		}
	}
}

func TestByCodename(t *testing.T) {
	for _, tt := range []struct {
		p    Product
		s    string
		want Release
		ok   bool
	}{
		{debian, "bookworm", Release{Name: "12", Codename: "Bookworm"}, true},
		{debian, "Bookworm", Release{Name: "12", Codename: "Bookworm"}, true},
		{ubuntu, "noble", Release{Name: "24.04", Codename: "Noble Numbat"}, true},
		{ubuntu, "noble numbat", Release{}, false},
		{ubuntu, "numbat", Release{}, false},
		{debian, "12", Release{}, false},
		{debian, "", Release{}, false},
		{rails, "", Release{}, false},
		{rails, "bookworm", Release{}, false},
	} {
		if got, ok := tt.p.ByCodename(tt.s); got != tt.want || ok != tt.ok {
			t.Errorf("%+v.ByCodename(%q) = %+v, %v, want %+v, %v", tt.p, tt.s, got, ok, tt.want, tt.ok)
		}
	}
}

func TestRelease(t *testing.T) {
	for _, tt := range []struct {
		p     Product
		cycle string
		want  Release
	}{
		{rails, "7.0", Release{Name: "7.0", EOLFrom: "2025-04-01", IsEOL: true}},
		{rails, "7", Release{}},
		{rails, "", Release{}},
		{Product{}, "7.0", Release{}},
	} {
		if got := tt.p.Release(tt.cycle); got != tt.want {
			t.Errorf("%+v.Release(%q) = %+v, want %+v", tt.p, tt.cycle, got, tt.want)
		}
	}
}

// The names are those of https://nodejs.org/dist/index.json.
func TestWithCodenames(t *testing.T) {
	for _, tt := range []struct {
		product        string
		releases, want []Release
	}{
		{"nodejs", []Release{{Name: "25"}, {Name: "26"}, {Name: "24"}, {Name: "22"}, {Name: "20"}, {Name: "18"}, {Name: "16"}, {Name: "14"}, {Name: "12"}, {Name: "10"}, {Name: "8"}, {Name: "6"}, {Name: "4"}},
			[]Release{{Name: "25"}, {Name: "26", Codename: "Lithium"}, {Name: "24", Codename: "Krypton"}, {Name: "22", Codename: "Jod"}, {Name: "20", Codename: "Iron"}, {Name: "18", Codename: "Hydrogen"}, {Name: "16", Codename: "Gallium"}, {Name: "14", Codename: "Fermium"}, {Name: "12", Codename: "Erbium"}, {Name: "10", Codename: "Dubnium"}, {Name: "8", Codename: "Carbon"}, {Name: "6", Codename: "Boron"}, {Name: "4", Codename: "Argon"}}},
		{"nodejs", []Release{{Name: "22", Codename: "Upstream"}}, []Release{{Name: "22", Codename: "Upstream"}}},
		{"electron", []Release{{Name: "22"}}, []Release{{Name: "22"}}},
		{"nodejs", nil, nil},
	} {
		if got := withCodenames(tt.product, tt.releases); !slices.Equal(got, tt.want) {
			t.Errorf("withCodenames(%q, %+v) = %+v, want %+v", tt.product, tt.releases, got, tt.want)
		}
	}
}

func TestDecode(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want Catalog
	}{
		{[]byte(`{"schema_version":"1.2.0","total":2,"result":[
{"name":"rails","label":"Ruby on Rails","aliases":["rubyonrails"],"category":"framework",
 "identifiers":[{"type":"repology","id":"ruby:rails"},{"type":"purl","id":"pkg:gem/rails"},{"type":"cpe","id":"cpe:2.3:a:rubyonrails:rails"}],
 "links":{"html":"https://endoflife.date/rails","icon":null},
 "releases":[{"name":"8.0","codename":null,"isEol":false,"eolFrom":"2026-11-07"},{"name":"7.0","codename":null,"isEol":true,"eolFrom":"2025-04-01"}]},
{"name":"nodejs","releases":[{"name":"22","eolFrom":null}]}]}`),
			Catalog{
				byName: map[string]Product{
					"rails": rails, "rubyonrails": rails,
					"nodejs": {Name: "nodejs", Releases: []Release{{Name: "22", Codename: "Jod"}}},
				},
				byPackage: map[string]Product{"gem/rails": rails},
			}},
	} {
		if got, err := Decode(tt.data); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Decode(%s) = %+v, %v, want %+v", tt.data, got, err, tt.want)
		}
	}
}

func TestDecodeRefuses(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want string
	}{
		{nil, "decoding the endoflife.date catalog: unexpected end of JSON input"},
		{[]byte(`[]`), "decoding the endoflife.date catalog: json: cannot unmarshal array into Go value of type catalog.document"},
		{[]byte(`{"result":[]}`), "the endoflife.date catalog came back with no products"},
		{[]byte(`null`), "the endoflife.date catalog came back with no products"},
	} {
		if got, err := Decode(tt.data); err == nil || err.Error() != tt.want {
			t.Errorf("Decode(%s) = %+v, %v, want %s", tt.data, got, err, tt.want)
		}
	}
}

func TestByName(t *testing.T) {
	for _, tt := range []struct {
		products []Product
		want     map[string]Product
	}{
		{[]Product{{Name: "Go", Aliases: []string{"Golang", ""}}}, map[string]Product{"go": {Name: "Go", Aliases: []string{"Golang", ""}}, "golang": {Name: "Go", Aliases: []string{"Golang", ""}}}},
		// A name wins over an alias, whichever comes first.
		{[]Product{{Name: "a"}, {Name: "b", Aliases: []string{"a"}}}, map[string]Product{"a": {Name: "a"}, "b": {Name: "b", Aliases: []string{"a"}}}},
		{[]Product{{Name: "b", Aliases: []string{"a"}}, {Name: "a"}}, map[string]Product{"a": {Name: "a"}, "b": {Name: "b", Aliases: []string{"a"}}}},
		{[]Product{{Label: "No name"}}, map[string]Product{}},
		{nil, map[string]Product{}},
	} {
		if got := byName(tt.products); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("byName(%+v) = %+v, want %+v", tt.products, got, tt.want)
		}
	}
}

func TestByPackage(t *testing.T) {
	for _, tt := range []struct {
		products []Product
		want     map[string]Product
	}{
		{[]Product{rails, debian}, map[string]Product{"gem/rails": rails, "docker/library/debian": debian, "docker/ghcr.io/acme/debian": debian}},
		// The first to claim a name keeps it.
		{[]Product{rails, {Name: "x", Identifiers: []Identifier{{"purl", "pkg:gem/rails"}}}}, map[string]Product{"gem/rails": rails}},
		{nil, map[string]Product{}},
	} {
		if got := byPackage(tt.products); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("byPackage(%+v) = %+v, want %+v", tt.products, got, tt.want)
		}
	}
}

func TestLookup(t *testing.T) {
	for _, tt := range []struct {
		c    Catalog
		name string
		want Product
		ok   bool
	}{
		{small, "rails", rails, true},
		{small, "RubyOnRails", rails, true},
		{small, "ruby on rails", Product{}, false},
		{small, "", Product{}, false},
		{Catalog{}, "rails", Product{}, false},
	} {
		if got, ok := tt.c.Lookup(tt.name); !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
			t.Errorf("Lookup(%q) = %+v, %v, want %+v, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestByPackageCatalog(t *testing.T) {
	for _, tt := range []struct {
		c               Catalog
		ecosystem, name string
		want            Product
		ok              bool
	}{
		{small, "gem", "rails", rails, true},
		{small, "GEM", "Rails", rails, true},
		{small, "pypi", "Typing_Extensions", ubuntu, true},
		{small, "npm", "rails", Product{}, false},
		// An alias is no name of a package.
		{small, "gem", "rubyonrails", Product{}, false},
		{small, "", "", Product{}, false},
		{Catalog{}, "gem", "rails", Product{}, false},
	} {
		if got, ok := tt.c.ByPackage(tt.ecosystem, tt.name); !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
			t.Errorf("ByPackage(%q, %q) = %+v, %v, want %+v, %v", tt.ecosystem, tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestByImage(t *testing.T) {
	for _, tt := range []struct {
		c    Catalog
		name string
		want Product
		ok   bool
	}{
		{small, "ghcr.io/acme/debian", debian, true},
		{small, "library/debian", debian, true},
		{small, "acme/debian", Product{}, false},
		{small, "", Product{}, false},
	} {
		if got, ok := tt.c.ByImage(tt.name); !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
			t.Errorf("ByImage(%q) = %+v, %v, want %+v, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNumbered(t *testing.T) {
	for _, tt := range []struct {
		p    Product
		want bool
	}{
		{rails, true},
		{Product{Releases: []Release{{Name: "rolling"}, {Name: "9"}}}, true},
		{Product{Releases: []Release{{Name: "0.12"}}}, true},
		{Product{Releases: []Release{{Name: "macos-15"}, {Name: "windows-2025"}, {Name: ""}}}, false},
		{Product{}, false},
	} {
		if got := tt.p.Numbered(); got != tt.want {
			t.Errorf("%+v.Numbered() = %v, want %v", tt.p, got, tt.want)
		}
	}
}
