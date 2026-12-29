// Package catalog reads the endoflife.date product catalog.
//
// The API is beta and says breaking changes can happen, so only the fields
// this tool needs are decoded and everything else is ignored. Dates are kept
// as the strings the document carried and parsed when a release is actually
// looked up, which keeps a malformed date on a product nobody asked about
// from affecting the run.
package catalog

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// URL is the whole catalog in one document: every product, its names, and
// every release cycle with its end-of-life date.
const URL = "https://endoflife.date/api/v1/products/full"

// Release is one release cycle of a product. EOLFrom is the date support
// ends, as written, and is empty when none has been announced. Codename is
// the name the cycle also goes by, which the Debian family uses as its image
// tag and everyone else leaves empty.
//
// IsEOL is upstream's own answer to whether support has ended, which is not
// the same question as whether a date was published: hundreds of cycles are
// marked ended with no date on them, and reading only the date leaves a
// cycle that is certainly over looking like one that is merely too new to
// have been dated. A missing or null field decodes as false, which claims
// nothing, and nothing is read into the absence.
type Release struct {
	Name     string `json:"name"`
	EOLFrom  string `json:"eolFrom"`
	IsEOL    bool   `json:"isEol"`
	Codename string `json:"codename"`
}

// tag is the codename as an image tag: lowercased, and cut to its first
// word, because Ubuntu names a cycle "Noble Numbat" and tags it noble while
// Debian names one "Trixie" and tags it trixie.
func (r Release) tag() string {
	name, _, _ := strings.Cut(strings.ToLower(r.Codename), " ")
	return name
}

// EOL parses EOLFrom. ok is false when no date was announced, and also when
// the date does not parse, because either way there is no day to place on
// the timeline.
func (r Release) EOL() (t time.Time, ok bool) {
	if r.EOLFrom == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.DateOnly, r.EOLFrom)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// Identifier is a name upstream publishes for a product in somebody else's
// namespace: a purl, a CPE, a repology name. The purls of type docker and
// oci are what an image is looked up in, because they say which image is
// which software — upstream's own answer to the question an image name
// outside the official library cannot answer on its own.
type Identifier struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Product is one piece of software with its release cycles. Aliases are the
// other names upstream accepts for it, which is how `node` reaches nodejs
// and `alpine` reaches alpine-linux without a table of our own.
type Product struct {
	Name        string       `json:"name"`
	Label       string       `json:"label"`
	Aliases     []string     `json:"aliases"`
	Identifiers []Identifier `json:"identifiers"`
	Links       Links        `json:"links"`
	Releases    []Release    `json:"releases"`
}

// Links are the pages upstream publishes for a product. Only the one that
// leads back to endoflife.date's own page is read: it is where the dates
// this tool reports can be checked against the table they came from, and
// reading it beats building the address out of the name, which would be a
// guess about somebody else's routing.
type Links struct {
	HTML string `json:"html"`
}

// Page is where to go and check what this tool said about a product. It is
// empty when upstream published no page, which is nothing to stand in for:
// a guessed address that answers with a 404 is worse than none.
func (p Product) Page() string { return p.Links.HTML }

// pkg is a name this product is published under somewhere else: the
// ecosystem a purl names, and the name within it. pkg:gem/rails says the
// product rails is the gem called rails, and pkg:docker/library/python says
// which image is Python.
type pkg struct {
	ecosystem string
	name      string
}

// packages lists every name this product is published under, as its purls
// name them. A purl may carry a version or qualifiers after the name, and
// neither is part of the name, but for the registry an image is on.
//
// The name is percent-decoded, because a purl escapes what would otherwise
// be punctuation of its own: @angular/core is pkg:npm/%40angular/core.
func (p Product) packages() []pkg {
	var out []pkg
	for _, id := range p.Identifiers {
		if id.Type != "purl" {
			continue
		}
		rest, ok := strings.CutPrefix(id.ID, "pkg:")
		if !ok {
			continue
		}
		ecosystem, name, ok := strings.Cut(rest, "/")
		if !ok {
			continue
		}
		name, _, _ = strings.Cut(name, "@")
		name, _, _ = strings.Cut(name, "?")
		name, _, _ = strings.Cut(name, "#")
		decoded, err := url.PathUnescape(name)
		if err != nil || ecosystem == "" || decoded == "" {
			continue
		}
		eco := strings.ToLower(ecosystem)
		if eco == "docker" || eco == "oci" {
			eco, decoded = "docker", repository(id.ID)+decoded
		}
		out = append(out, pkg{eco, normalized(eco, decoded)})
	}
	return out
}

// repository is where the image a purl names is, written as it goes before
// the name in a FROM line: pkg:oci/deno?repository_url=ghcr.io/denoland is
// ghcr.io/denoland/deno. It is empty where the purl names no registry, which
// is how an image on Docker Hub is published.
//
// Upstream gives some of quay.io's as the page of the repository, which has
// a /repository the image does not.
func repository(purl string) string {
	purl, _, _ = strings.Cut(purl, "#")
	_, qualifiers, _ := strings.Cut(purl, "?")
	values, err := url.ParseQuery(qualifiers)
	if err != nil || values.Get("repository_url") == "" {
		return ""
	}
	at := strings.TrimSuffix(values.Get("repository_url"), "/") + "/"
	if rest, ok := strings.CutPrefix(at, "quay.io/repository/"); ok {
		return "quay.io/" + rest
	}
	return at
}

// normalized is a package name as its registry compares one, which is what
// makes two spellings of a name the same package.
//
// PyPI is the one registry here that says so outright: it compares a name
// with every run of dashes, underscores and dots reduced to a single dash
// and the whole lowercased, so Django and django are one name, and so are
// typing_extensions and typing-extensions. A manifest may write any of them
// and reach the product. Nowhere else says anything of the kind, so nowhere
// else gets more than the lowercase.
func normalized(ecosystem, name string) string {
	name = strings.ToLower(name)
	if ecosystem != "pypi" {
		return name
	}
	var b strings.Builder
	separated := false
	for _, r := range name {
		if r == '-' || r == '_' || r == '.' {
			if !separated {
				b.WriteByte('-')
				separated = true
			}
			continue
		}
		b.WriteRune(r)
		separated = false
	}
	return b.String()
}

// Cycles lists the cycle names, for matching a declared version.
func (p Product) Cycles() []string {
	out := make([]string, 0, len(p.Releases))
	for _, r := range p.Releases {
		out = append(out, r.Name)
	}
	return out
}

// ByCodename finds the cycle whose codename is written as s, which is how
// `FROM debian:bookworm` and `FROM ubuntu:jammy` name a version without
// giving a number. A product with no codenames matches nothing.
func (p Product) ByCodename(s string) (Release, bool) {
	s = strings.ToLower(s)
	if s == "" {
		return Release{}, false
	}
	for _, r := range p.Releases {
		if r.Codename != "" && r.tag() == s {
			return r, true
		}
	}
	return Release{}, false
}

// Release returns the cycle by name, or the zero Release when there is none.
// The zero value announces no end-of-life date, which is how a caller that
// hands back a name Cycles did not produce is answered rather than crashed.
func (p Product) Release(cycle string) Release {
	for _, r := range p.Releases {
		if r.Name == cycle {
			return r
		}
	}
	return Release{}
}

// nodeCodenames are the names Node.js gives its long-term lines, which nvm
// takes as lts/hydrogen and the official image as node:hydrogen. Upstream
// leaves the codename of every Node.js cycle empty, so they are the ones
// nodejs.org/dist/index.json has. A line named after this list was written
// goes unread until it is added.
var nodeCodenames = map[string]string{
	"4": "Argon", "6": "Boron", "8": "Carbon", "10": "Dubnium", "12": "Erbium", "14": "Fermium",
	"16": "Gallium", "18": "Hydrogen", "20": "Iron", "22": "Jod", "24": "Krypton", "26": "Lithium",
}

// withCodenames is the cycles of a product with the codenames Node.js gives
// its own, one upstream does publish being left as it is.
func withCodenames(product string, releases []Release) []Release {
	if product != "nodejs" {
		return releases
	}
	out := slices.Clone(releases)
	for i, r := range out {
		if r.Codename == "" {
			out[i].Codename = nodeCodenames[r.Name]
		}
	}
	return out
}

// Catalog is the decoded document, indexed by every name a product answers
// to and by every codename its cycles carry.
type Catalog struct {
	products   []Product
	byName     map[string]int
	byCodename map[string]codename
	byPackage  map[string]int
}

// codename is where a cycle's codename leads: the product and the release,
// and whether the word belongs to one of them alone.
type codename struct {
	product int
	release int
	sole    bool
}

type document struct {
	Result []Product `json:"result"`
}

// Decode reads the catalog document. A product is indexed under its name and
// each of its aliases, lowercased, so a lookup is case-insensitive.
func Decode(data []byte) (*Catalog, error) {
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("decoding the endoflife.date catalog: %w", err)
	}
	if len(doc.Result) == 0 {
		return nil, fmt.Errorf("the endoflife.date catalog came back with no products")
	}
	for i, p := range doc.Result {
		doc.Result[i].Releases = withCodenames(p.Name, p.Releases)
	}
	c := &Catalog{
		products:   doc.Result,
		byName:     make(map[string]int, len(doc.Result)*2),
		byCodename: map[string]codename{},
		byPackage:  map[string]int{},
	}
	// Aliases go in first and names second, so a product's own name always
	// wins over another product's alias for the same string.
	for i, p := range doc.Result {
		for _, a := range p.Aliases {
			if a != "" {
				c.byName[strings.ToLower(a)] = i
			}
		}
	}
	for i, p := range doc.Result {
		if p.Name != "" {
			c.byName[strings.ToLower(p.Name)] = i
		}
	}
	// A product is indexed under every name a purl publishes for it, kept
	// apart by ecosystem: the gem called rails and an npm package of the
	// same name would be different declarations about different software.
	// The first product to claim a name keeps it: upstream owns these
	// strings, so two products naming one package is its own bug and not an
	// ambiguity to resolve here.
	for i, p := range doc.Result {
		for _, pk := range p.packages() {
			key := pk.ecosystem + "/" + pk.name
			if _, seen := c.byPackage[key]; !seen {
				c.byPackage[key] = i
			}
		}
	}
	// A codename is indexed across the whole catalog, and a word two
	// products both use is marked as belonging to neither.
	for i, p := range doc.Result {
		for j, r := range p.Releases {
			tag := r.tag()
			if tag == "" {
				continue
			}
			was, seen := c.byCodename[tag]
			switch {
			case !seen:
				c.byCodename[tag] = codename{product: i, release: j, sole: true}
			case was.sole && was.product != i:
				c.byCodename[tag] = codename{}
			}
		}
	}
	return c, nil
}

// ByCodename finds the product and cycle a codename names, across the whole
// catalog. It reads the variant an image tag carries — the -bookworm in
// python:3.12-bookworm — where the word names the software as well as the
// version, because only Debian calls a release bookworm.
//
// A word two products share answers neither: which one a tag meant would be
// a guess, and a codename is worth reading precisely because it needs none.
func (c *Catalog) ByCodename(s string) (Product, Release, bool) {
	at, ok := c.byCodename[strings.ToLower(s)]
	if !ok || !at.sole {
		return Product{}, Release{}, false
	}
	p := c.products[at.product]
	return p, p.Releases[at.release], true
}

// Lookup finds a product by its name or any alias, ignoring case.
func (c *Catalog) Lookup(name string) (Product, bool) {
	i, ok := c.byName[strings.ToLower(name)]
	if !ok {
		return Product{}, false
	}
	return c.products[i], true
}

// ByPackage finds the product published under a name in one ecosystem, as
// endoflife.date itself names it: the gem rails is Ruby on Rails because
// upstream publishes pkg:gem/rails for it, not because the name reads that
// way.
//
// This is the whole of what is known about a package name, and the
// ecosystem is half of the question: the gem pg is the PostgreSQL driver
// and not PostgreSQL, and nothing outside this table would say so. A name
// nobody published a purl for is a declaration of software the catalog does
// not track, not a line to go and look at.
func (c *Catalog) ByPackage(ecosystem, name string) (Product, bool) {
	eco := strings.ToLower(ecosystem)
	i, ok := c.byPackage[eco+"/"+normalized(eco, name)]
	if !ok {
		return Product{}, false
	}
	return c.products[i], true
}

// ByImage finds the product an image repository holds, which is the same
// question asked of the ecosystem an image comes from:
// opensearchproject/opensearch is OpenSearch because upstream publishes
// pkg:docker/opensearchproject/opensearch for it, and ghcr.io/denoland/deno
// is Deno because it publishes pkg:oci/deno?repository_url=ghcr.io/denoland.
//
// This is the whole of what is known about a name outside the official
// library. An image nobody published a purl for is one whose contents are
// not knowable from the line.
func (c *Catalog) ByImage(name string) (Product, bool) {
	return c.ByPackage("docker", name)
}

// Len is the number of products, for the note that says how many were read.
func (c *Catalog) Len() int { return len(c.products) }

// Numbered reports whether this product names its cycles with numbers, as
// nearly every product does. The runner images are the exception — their
// cycles are macos-15 and windows-2025 — and knowing which kind a product is
// settles what a declaration that starts with a letter can have meant.
func (p Product) Numbered() bool {
	for _, r := range p.Releases {
		if r.Name != "" && r.Name[0] >= '0' && r.Name[0] <= '9' {
			return true
		}
	}
	return false
}
