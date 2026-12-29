package catalog

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// casings are the ways a caller may write a name.
func casings(name string) []string {
	return []string{name, strings.ToLower(name), strings.ToUpper(name)}
}

func TestTagIsTheFirstWordLowercased(t *testing.T) {
	for _, first := range []string{"Noble", "bookworm", "TRIXIE", ""} {
		for _, rest := range []string{"", " Numbat", " a B", " "} {
			if got, want := (Release{Name: "24.04", Codename: first + rest}).tag(), strings.ToLower(first); got != want {
				t.Errorf("tag of %q = %q; want %q", first+rest, got, want)
			}
		}
	}
}

// TestEOLIsTheDayWritten writes every day of four years, a leap year among
// them, and what is close to a date.
func TestEOLIsTheDayWritten(t *testing.T) {
	for day := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC); day.Year() < 2027; day = day.AddDate(0, 0, 1) {
		written := day.Format("2006-01-02")
		if got, ok := (Release{EOLFrom: written, IsEOL: true}).EOL(); !ok || got != day {
			t.Errorf("EOL of %q = %v, %v", written, got, ok)
		}
		for _, broken := range []string{written + "T00:00:00Z", " " + written, written[:7], written[2:]} {
			if got, ok := (Release{EOLFrom: broken, IsEOL: true}).EOL(); ok || !got.IsZero() {
				t.Errorf("EOL of %q = %v, %v; want none", broken, got, ok)
			}
		}
	}
	for _, none := range []string{"", "soon", "true", "2026-02-30", "2026-13-01", "2026/01/01"} {
		if got, ok := (Release{EOLFrom: none}).EOL(); ok || !got.IsZero() {
			t.Errorf("EOL of %q = %v, %v; want none", none, got, ok)
		}
	}
}

func TestPageIsTheLinkPublished(t *testing.T) {
	for _, link := range []string{"", "https://endoflife.date/python"} {
		for _, name := range []string{"", "python"} {
			if got := (Product{Name: name, Links: Links{HTML: link}}).Page(); got != link {
				t.Errorf("Page of %q with %q = %q", name, link, got)
			}
		}
	}
}

// TestNormalizedJoinsRunsOnPyPIAlone writes names out of every three pieces.
func TestNormalizedJoinsRunsOnPyPIAlone(t *testing.T) {
	run := regexp.MustCompile("[-_.]+")
	pieces := []string{"a", "B", "é", "/", "@", "-", "_", ".", "--"}
	for _, a := range pieces {
		for _, b := range pieces {
			for _, c := range pieces {
				name := a + b + c
				if got, want := normalized("pypi", name), run.ReplaceAllString(strings.ToLower(name), "-"); got != want {
					t.Errorf("normalized(pypi, %q) = %q; want %q", name, got, want)
				}
				for _, ecosystem := range []string{"npm", "gem", "docker", ""} {
					if got, want := normalized(ecosystem, name), strings.ToLower(name); got != want {
						t.Errorf("normalized(%s, %q) = %q; want %q", ecosystem, name, got, want)
					}
				}
			}
		}
	}
}

// identifiers are what upstream may publish, and the package each names.
func identifiers() map[Identifier]*pkg {
	out := map[Identifier]*pkg{
		{"purl", "pkg:gem"}: nil, {"purl", "npm/lodash"}: nil, {"purl", "pkg:npm/%zz"}: nil, {"purl", "pkg:npm/"}: nil, {"purl", "pkg:/x"}: nil, {"purl", ""}: nil, {"purl", "pkg:npm/@a"}: nil,
		{"cpe", "cpe:2.3:a:x:y"}: nil, {"repology", "pkg:gem/rails"}: nil, {"", "pkg:gem/rails"}: nil,
	}
	names := map[string]pkg{
		"gem/rails": {"gem", "rails"}, "GEM/Rails": {"gem", "rails"}, "docker/library/Python": {"docker", "library/python"},
		"npm/%40angular/core": {"npm", "@angular/core"}, "pypi/Typing__Extensions": {"pypi", "typing-extensions"}, "npm/a.b_c": {"npm", "a.b_c"},
	}
	for name, p := range names {
		for _, rest := range []string{"", "@1.0", "?arch=amd64", "#src/x", "@1.0?arch=amd64#src/x"} {
			out[Identifier{"purl", "pkg:" + name + rest}] = &p
		}
	}
	images := map[string]string{
		"docker/linuxserver/wireshark?repository_url=lscr.io":                   "lscr.io/linuxserver/wireshark",
		"oci/deno?repository_url=ghcr.io/denoland":                              "ghcr.io/denoland/deno",
		"oci/Deno?repository_url=ghcr.io/Denoland/":                             "ghcr.io/denoland/deno",
		"oci/deno@sha256:ab?arch=amd64&repository_url=ghcr.io%2Fdenoland#src/x": "ghcr.io/denoland/deno",
		"oci/argocd?repository_url=quay.io/argoproj":                            "quay.io/argoproj/argocd",
		"oci/etcd?repository_url=quay.io/repository/coreos":                     "quay.io/coreos/etcd",
		"oci/etcd?repository_url=example.com/repository/coreos":                 "example.com/repository/coreos/etcd",
	}
	for purl, name := range images {
		out[Identifier{"purl", "pkg:" + purl}] = &pkg{"docker", name}
	}
	return out
}

func TestRepositoryIsWhatGoesBeforeAnImagesName(t *testing.T) {
	for _, before := range []string{"pkg:oci/x", "pkg:oci/x@1.0", "x", ""} {
		for _, after := range []string{"", "#src/x?repository_url=no.example"} {
			for given, want := range map[string]string{
				"": "", "?": "", "?arch=amd64": "", "?repository_url=": "", "?repository_url=%zz": "",
				"?repository_url=ghcr.io": "ghcr.io/", "?repository_url=ghcr.io/a/b": "ghcr.io/a/b/", "?arch=amd64&repository_url=ghcr.io%2Fa/": "ghcr.io/a/",
				"?repository_url=quay.io/a": "quay.io/a/", "?repository_url=quay.io/repository/a": "quay.io/a/",
			} {
				if got := repository(before + given + after); got != want {
					t.Errorf("repository of %q = %q; want %q", before+given+after, got, want)
				}
			}
		}
	}
}

func TestPackagesAreTheNamesOfThePurls(t *testing.T) {
	for a, wantA := range identifiers() {
		for b, wantB := range identifiers() {
			var want []pkg
			for _, p := range []*pkg{wantA, wantB} {
				if p != nil {
					want = append(want, *p)
				}
			}
			if got := (Product{Name: "x", Identifiers: []Identifier{a, b}}).packages(); !slices.Equal(got, want) {
				t.Errorf("packages of %v and %v = %v; want %v", a, b, got, want)
			}
		}
	}
}

// releases are cycles of a product. Two of them share a name, and two a tag.
var releases = []Release{
	{Name: "24.04", Codename: "Noble Numbat"}, {Name: "12", Codename: "Bookworm"}, {Name: "macos-15"}, {Name: "13", Codename: "noble"}, {Name: "12", EOLFrom: "2020-01-01"}, {Name: ""},
}

// products are products of every choice of the releases, in their order.
func products() []Product {
	var out []Product
	for n := range 1 << len(releases) {
		p := Product{Name: "x"}
		for i, r := range releases {
			if n>>i&1 == 1 {
				p.Releases = append(p.Releases, r)
			}
		}
		out = append(out, p)
	}
	return out
}

// first is the first of the releases a test holds for, or none.
func first(rs []Release, test func(Release) bool) (Release, bool) {
	if i := slices.IndexFunc(rs, test); i >= 0 {
		return rs[i], true
	}
	return Release{}, false
}

func TestCyclesAreTheNamesInOrder(t *testing.T) {
	for _, p := range products() {
		got := p.Cycles()
		if len(got) != len(p.Releases) {
			t.Errorf("Cycles of %v = %q", p.Releases, got)
			continue
		}
		for i, r := range p.Releases {
			if got[i] != r.Name {
				t.Errorf("Cycles of %v = %q", p.Releases, got)
			}
		}
	}
}

func TestReleaseIsTheFirstOfTheName(t *testing.T) {
	for _, p := range products() {
		for _, cycle := range []string{"24.04", "12", "macos-15", "24", "Noble Numbat", ""} {
			want, _ := first(p.Releases, func(r Release) bool { return r.Name == cycle })
			if got := p.Release(cycle); got != want {
				t.Errorf("Release(%q) of %v = %v; want %v", cycle, p.Releases, got, want)
			}
		}
	}
}

func TestProductByCodenameIsTheFirstOfTheTag(t *testing.T) {
	tags := map[string][]string{"noble": {"Noble Numbat", "noble"}, "bookworm": {"Bookworm"}, "numbat": nil, "noble numbat": nil, "12": nil, "": nil}
	for _, p := range products() {
		for tag, names := range tags {
			want, found := first(p.Releases, func(r Release) bool { return slices.Contains(names, r.Codename) })
			for _, s := range casings(tag) {
				if got, ok := p.ByCodename(s); got != want || ok != found {
					t.Errorf("ByCodename(%q) of %v = %v, %v; want %v", s, p.Releases, got, ok, want)
				}
			}
		}
	}
}

// TestWithCodenamesNamesTheLinesOfNode holds the names to the ones Node.js
// publishes, and that no other product is given one, nor a cycle that has a
// name or is no long-term line.
func TestWithCodenamesNamesTheLinesOfNode(t *testing.T) {
	names := map[string]string{
		"26": "Lithium", "24": "Krypton", "22": "Jod", "20": "Iron", "18": "Hydrogen", "16": "Gallium", "14": "Fermium",
		"12": "Erbium", "10": "Dubnium", "8": "Carbon", "6": "Boron", "4": "Argon", "25": "", "19": "", "0.12": "", "": "",
	}
	for cycle, name := range names {
		for _, published := range []string{"", "Other"} {
			for _, product := range []string{"nodejs", "ruby", "node", ""} {
				given := []Release{{Name: cycle, Codename: published, EOLFrom: "2030-01-01"}, {Name: "7"}}
				want := slices.Clone(given)
				if product == "nodejs" && published == "" {
					want[0].Codename = name
				}
				before := slices.Clone(given)
				if got := withCodenames(product, given); !slices.Equal(got, want) {
					t.Errorf("withCodenames(%q, %v) = %v; want %v", product, before, got, want)
				}
				if !slices.Equal(given, before) {
					t.Errorf("withCodenames changed %v to %v", before, given)
				}
			}
		}
	}
	if got := withCodenames("nodejs", nil); got != nil {
		t.Errorf("withCodenames of no cycles = %v", got)
	}
}

func TestNumberedIsAnyCycleThatStartsWithADigit(t *testing.T) {
	names := []string{"", "macos-15", "v1", "1.29", "0", "9x", ".5"}
	for _, a := range names {
		for _, b := range names {
			_, want := first([]Release{{Name: a}, {Name: b}}, func(r Release) bool {
				return strings.Trim(r.Name[:min(len(r.Name), 1)], "0123456789") == "" && r.Name != ""
			})
			if got := (Product{Releases: []Release{{Name: a}, {Name: b}}}).Numbered(); got != want {
				t.Errorf("Numbered of %q and %q = %v; want %v", a, b, got, want)
			}
		}
	}
	if (Product{}).Numbered() {
		t.Error("Numbered of no cycles is true")
	}
}

// built is a catalog put together by hand: three products, under the names
// the tests look for.
func built() *Catalog {
	return &Catalog{
		products:   []Product{{Name: "debian", Releases: releases[:2]}, {Name: "rails"}, {Name: "nodejs", Releases: releases[2:]}},
		byName:     map[string]int{"debian": 0, "rails": 1, "nodejs": 2, "node": 2},
		byCodename: map[string]codename{"bookworm": {product: 0, release: 1, sole: true}, "noble": {}, "lab": {product: 2, release: 0, sole: true}},
		byPackage:  map[string]int{"gem/rails": 1, "docker/library/debian": 0, "docker/acme/node": 2, "pypi/a-b": 1, "npm/a.b": 2},
	}
}

func TestLenIsTheNumberOfProducts(t *testing.T) {
	for n := range 4 {
		if got := (&Catalog{products: make([]Product, n)}).Len(); got != n {
			t.Errorf("Len of %d products = %d", n, got)
		}
	}
}

// checkFinds holds that each name reaches its product however it is cased,
// and that one with no product reaches none.
func checkFinds(t *testing.T, find func(string) (Product, bool), names map[string]string) {
	t.Helper()
	for name, want := range names {
		for _, s := range casings(name) {
			if got, ok := find(s); got.Name != want || ok != (want != "") {
				t.Errorf("%q finds %q, %v; want %q", s, got.Name, ok, want)
			}
		}
	}
}

func TestLookupIgnoresCase(t *testing.T) {
	checkFinds(t, built().Lookup, map[string]string{"debian": "debian", "nodejs": "nodejs", "node": "nodejs", "gem/rails": "", "bookworm": "", "": ""})
}

func TestByImageLooksAmongDockersNames(t *testing.T) {
	checkFinds(t, built().ByImage, map[string]string{"library/debian": "debian", "acme/node": "nodejs", "debian": "", "rails": "", "docker/library/debian": "", "": ""})
}

func TestByPackageLooksInOneEcosystem(t *testing.T) {
	names := map[string]map[string]string{
		"gem":    {"rails": "rails", "a-b": "", "library/debian": "", "debian": "", "": ""},
		"docker": {"library/debian": "debian", "rails": ""},
		"pypi":   {"a-b": "rails", "a.b": "rails", "a__b": "rails", "ab": "", "rails": ""},
		"npm":    {"a.b": "nodejs", "a-b": "", "node": ""},
		"":       {"rails": "", "gem/rails": ""},
	}
	for ecosystem, finds := range names {
		for _, e := range casings(ecosystem) {
			checkFinds(t, func(name string) (Product, bool) { return built().ByPackage(e, name) }, finds)
		}
	}
}

func TestCatalogByCodenameIsAWordOfOneProduct(t *testing.T) {
	for word, want := range map[string][2]string{"bookworm": {"debian", "12"}, "lab": {"nodejs", "macos-15"}, "noble": {}, "slim": {}, "debian": {}, "": {}} {
		for _, s := range casings(word) {
			if p, r, ok := built().ByCodename(s); p.Name != want[0] || r.Name != want[1] || ok != (want[0] != "") {
				t.Errorf("ByCodename(%q) = %q, %q, %v; want %q", s, p.Name, r.Name, ok, want)
			}
		}
	}
}

// parts are what a product may be published with. Between them they claim
// each other's names, packages and codenames.
var parts = []Product{
	{Name: "one", Label: "One", Aliases: []string{"two", "Uno", ""}, Releases: []Release{{Name: "1", Codename: "Shared Word", EOLFrom: "2020-01-01"}, {Name: "2", Codename: "Only One"}}},
	{Name: "Two", Aliases: []string{"one", "deux"}, Identifiers: []Identifier{{"purl", "pkg:gem/x"}, {"purl", "pkg:npm/y@1"}}, Releases: []Release{{Name: "1", Codename: "shared"}}},
	{Name: "", Aliases: []string{"deux"}, Identifiers: []Identifier{{"purl", "pkg:gem/x"}, {"cpe", "x"}}, Links: Links{HTML: "https://example.com"}, Releases: []Release{{Name: "3", IsEOL: true}}},
	{Name: "four", Releases: []Release{{Name: "4", Codename: "shared"}, {Name: "5", Codename: "Twice"}, {Name: "6", Codename: "twice"}}},
}

// TestDecodeIndexesEveryProduct decodes every order of three of the parts,
// and holds that a name is its product's own before it is anybody's alias,
// that a package is the first to claim it, and that a codename two products
// have is neither's.
func TestDecodeIndexesEveryProduct(t *testing.T) {
	for n := range len(parts) * len(parts) * len(parts) {
		chosen := []Product{parts[n%4], parts[n/4%4], parts[n/16]}
		data, err := json.Marshal(map[string]any{"schema_version": "1.2.0", "result": chosen})
		if err != nil {
			t.Fatal(err)
		}
		c, err := Decode(data)
		if err != nil {
			t.Fatalf("Decode(%s): %v", data, err)
		}
		if !reflect.DeepEqual(c.products, chosen) {
			t.Errorf("Decode(%s) has %+v", data, c.products)
		}
		// A later claim to a name replaces an earlier one of its kind.
		names, packages := map[string]int{}, map[string]int{}
		for i, p := range slices.Backward(chosen) {
			if _, taken := names[strings.ToLower(p.Name)]; !taken && p.Name != "" {
				names[strings.ToLower(p.Name)] = i
			}
		}
		owners := map[string][]codename{}
		for i, p := range slices.Backward(chosen) {
			for _, a := range p.Aliases {
				if _, taken := names[strings.ToLower(a)]; !taken && a != "" {
					names[strings.ToLower(a)] = i
				}
			}
			switch p.Name {
			case "Two":
				packages["gem/x"], packages["npm/y"] = i, i
			case "":
				packages["gem/x"] = i
			}
		}
		for i, p := range chosen {
			for j, r := range p.Releases {
				if r.Codename != "" {
					tag := strings.ToLower(strings.Fields(r.Codename)[0])
					owners[tag] = append(owners[tag], codename{product: i, release: j, sole: true})
				}
			}
		}
		codenames := map[string]codename{}
		for tag, all := range owners {
			codenames[tag] = all[0]
			if slices.ContainsFunc(all, func(c codename) bool { return c.product != all[0].product }) {
				codenames[tag] = codename{}
			}
		}
		if !maps.Equal(c.byName, names) || !maps.Equal(c.byPackage, packages) || !maps.Equal(c.byCodename, codenames) {
			t.Errorf("Decode(%s) indexes %v, %v, %v; want %v, %v, %v", data, c.byName, c.byPackage, c.byCodename, names, packages, codenames)
		}
	}
}

// TestDecodeRefusesWhatIsNoCatalog cuts a catalog at every byte.
func TestDecodeRefusesWhatIsNoCatalog(t *testing.T) {
	const whole = `{"result":[{"name":"python"}]}`
	for i := range len(whole) {
		if c, err := Decode([]byte(whole[:i])); c != nil || err == nil || !strings.HasPrefix(err.Error(), "decoding the endoflife.date catalog: ") {
			t.Errorf("Decode(%q) = %v, %v", whole[:i], c, err)
		}
	}
	for _, empty := range []string{`{}`, `{"result":[]}`, `{"result":null}`, `null`, `{"products":[{"name":"python"}]}`} {
		if c, err := Decode([]byte(empty)); c != nil || err == nil || !strings.HasSuffix(err.Error(), "came back with no products") {
			t.Errorf("Decode(%q) = %v, %v", empty, c, err)
		}
	}
}

// TestAnsweredReadsOnlyAnOK gives every status a body that is a catalog and
// one that is not. Only an OK is read, and the rest say whose turn it is.
func TestAnsweredReadsOnlyAnOK(t *testing.T) {
	const whole = `{"result":[{"name":"python"}]}`
	for status := 100; status < 600; status++ {
		for _, body := range []string{whole, "", "<html>"} {
			c, err := answered(status, []byte(body))
			if status == 200 && body == whole {
				if err != nil || c.Len() != 1 {
					t.Errorf("answered(%d, %q) = %v, %v", status, body, c, err)
				}
				continue
			}
			if c != nil || err == nil {
				t.Errorf("answered(%d, %q) = %v, %v; want an error", status, body, c, err)
				continue
			}
			said := err.Error()
			if status != 200 && !strings.Contains(said, fmt.Sprintf("HTTP %d;", status)) {
				t.Errorf("answered(%d) = %q; want the status in it", status, said)
			}
			if strings.Contains(said, "retry later") != (status >= 500) || strings.Contains(said, "retry once") != (status < 500 && status != 200) {
				t.Errorf("answered(%d) = %q", status, said)
			}
		}
	}
}
