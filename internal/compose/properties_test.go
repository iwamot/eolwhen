package compose

import (
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-yaml/parser"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/yamlfile"
)

// body is a text and what it declares: the images as product and version, or
// a line to report. at is the line the image is on, counted from 1.
type body struct {
	text string
	at   int
	ds   []decl.Decl
	us   []decl.Unreadable
}

// images are references with what the image package reads in them.
var images = []body{
	{text: "postgres:11-alpine", ds: []decl.Decl{{Product: "postgres", Version: "11"}, {Version: "alpine"}}},
	{text: "redis:5", ds: []decl.Decl{{Product: "redis", Version: "5"}}},
	{text: "ghcr.io/acme/web:1.0", ds: []decl.Decl{{Product: "ghcr.io/acme/web", Version: "1.0"}}},
	{text: "postgres:${PG_TAG}", us: []decl.Unreadable{{Product: "postgres", Text: "${PG_TAG}", Reason: "takes its version from a variable"}}},
	{text: "nginx", us: []decl.Unreadable{{Product: "nginx", Reason: "names no tag, so it follows latest", Moving: true}}},
	{text: "scratch"},
	{text: "[a, b]"},
	{text: "{name: python:2.7}"},
}

// entry is a key with a value, read by the parser alone.
func entry(t *testing.T, value string) yamlfile.Entry {
	t.Helper()
	parsed, err := parser.ParseBytes([]byte(value), 0)
	if err != nil {
		t.Fatalf("%q is not YAML: %v", value, err)
	}
	return yamlfile.Entry{Key: "app", Value: parsed.Docs[0].Body}
}

// TestServiceIsItsImageUnlessItIsBuilt gives a service every image in each of
// the ways it may be written. What a service builds is named by its image,
// not based on it.
func TestServiceIsItsImageUnlessItIsBuilt(t *testing.T) {
	const file = "app/compose.yml"
	var all []body
	for _, i := range images {
		all = append(all,
			body{"image: " + i.text + "\n", 1, i.ds, i.us},
			body{"\"Image\": " + i.text + "\nports: [\"80:80\"]\n", 1, i.ds, i.us},
			body{"restart: always\nimage: &img " + i.text + "\n", 2, i.ds, i.us},
			body{"<<: {image: python:2.7}\nimage: " + i.text + "\n", 2, i.ds, i.us},
			body{"<<:\n  image: " + i.text + "\nports: []\n", 2, i.ds, i.us},
			body{"image: " + i.text + "\nenvironment:\n  image: python:2.6\n  build: .\n", 1, i.ds, i.us},
			body{text: "<<: {build: .}\nimage: " + i.text + "\n"})
		for _, build := range []string{".", "\n  context: .", ""} {
			all = append(all,
				body{text: "build: " + build + "\nimage: " + i.text + "\n"},
				body{text: "image: " + i.text + "\nbuild: " + build + "\n"})
		}
	}
	all = append(all, body{text: "build: .\n"}, body{text: "ports: [\"80:80\"]\n"}, body{text: "hello\n"}, body{text: "[image, python:2.7]\n"}, body{text: "null\n"})
	for _, s := range all {
		wantDs, wantUs := slices.Clone(s.ds), slices.Clone(s.us)
		src := decl.Source{File: file, Line: s.at}
		for i := range wantDs {
			wantDs[i].Source = src
		}
		for i := range wantUs {
			wantUs[i].Source = src
		}
		if ds, us := service(file, entry(t, s.text)); !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
			t.Errorf("service(%q) = %+v, %+v; want %+v, %+v", s.text, ds, us, wantDs, wantUs)
		}
	}
}

// preamble holds what looks like a service and is none.
const preamble = `name: demo
x-old: &old
  image: python:2.7
image: python:2.5
services:
`

// TestExtractReadsEveryService writes every image above every other, in one
// document and in one each.
func TestExtractReadsEveryService(t *testing.T) {
	const file = "app/compose.yml"
	for _, a := range images {
		for _, b := range images {
			for _, between := range []string{"", "volumes:\n  image: python:2.4\n---\n" + preamble} {
				doc := preamble
				var wantDs []decl.Decl
				var wantUs []decl.Unreadable
				for n, s := range []body{a, b} {
					if n > 0 {
						doc += between
					}
					doc += "  " + []string{"db", "web"}[n] + ":\n"
					src := decl.Source{File: file, Line: strings.Count(doc, "\n") + 1}
					for _, d := range s.ds {
						d.Source = src
						wantDs = append(wantDs, d)
					}
					for _, u := range s.us {
						u.Source = src
						wantUs = append(wantUs, u)
					}
					doc += "    image: " + s.text + "\n"
				}
				ds, us, skipped := Extract(file, []byte(doc))
				if skipped != "" || !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
					t.Errorf("Extract(%s) = %+v, %+v, %q; want %+v, %+v", doc, ds, us, skipped, wantDs, wantUs)
				}
			}
		}
	}
}

// TestExtractReadsWhatATemplateGives holds that a service with no image of
// its own has the one it refers to, defined above it, whatever the name is
// given to later on.
func TestExtractReadsWhatATemplateGives(t *testing.T) {
	for _, i := range images {
		for _, later := range []string{"", "x-new: &d python:3.13\n", "x-new: &d\n  image: python:3.13\n"} {
			for doc, line := range map[string]int{
				"x-image: &d " + i.text + "\nservices:\n  app:\n    image: *d\n":        4,
				"x-app: &d\n  image: " + i.text + "\nservices:\n  app:\n    <<: *d\n":   2,
				"x-app: &d\n  image: " + i.text + "\nservices:\n  app: *d\n":            2,
				"x-app: &d\n  image: " + i.text + "\nservices:\n  app:\n    <<: [*d]\n": 2,
			} {
				ds, us, skipped := Extract("compose.yml", []byte(doc+later))
				if skipped != "" || len(ds) != len(i.ds) || len(us) != len(i.us) {
					t.Errorf("Extract(%q) = %+v, %+v, %q", doc+later, ds, us, skipped)
					continue
				}
				src := decl.Source{File: "compose.yml", Line: line}
				for n, want := range i.ds {
					want.Source = src
					if ds[n] != want {
						t.Errorf("Extract(%q)[%d] = %+v; want %+v", doc+later, n, ds[n], want)
					}
				}
				for n, want := range i.us {
					want.Source = src
					if us[n] != want {
						t.Errorf("Extract(%q)[%d] = %+v; want %+v", doc+later, n, us[n], want)
					}
				}
			}
		}
	}
}

// TestExtractReadsNothingWithoutServices covers a file with none, one whose
// services are not a mapping, and one that is not YAML, which alone is set
// aside, whatever services came before the line that is not.
func TestExtractReadsNothingWithoutServices(t *testing.T) {
	for _, before := range []string{"", "name: demo\n", "x-old:\n  image: python:2.7\n"} {
		for _, services := range []string{"", "services:\n", "services: [a, b]\n", "services: hello\n", "services: {}\n"} {
			for broken, want := range map[string]string{"": "", "\tthis: is: not: yaml\n  - [\n": decl.NotYAML} {
				doc := before + services + broken
				ds, us, skipped := Extract("compose.yml", []byte(doc))
				if ds != nil || us != nil || skipped != want {
					t.Errorf("Extract(%q) = %+v, %+v, %q; want nothing and %q", doc, ds, us, skipped, want)
				}
			}
		}
	}
	doc := "services:\n  app:\n    image: python:2.7\n\tthis: is: not: yaml\n"
	if ds, us, skipped := Extract("compose.yml", []byte(doc)); ds != nil || us != nil || skipped != decl.NotYAML {
		t.Errorf("Extract(%q) = %+v, %+v, %q; want it set aside", doc, ds, us, skipped)
	}
}

// TestMatchesAStemAProfileAndAnExtension joins every stem, profile and
// extension: the stem and the extension decide, and a profile between them
// changes nothing, however it is set off from the stem.
func TestMatchesAStemAProfileAndAnExtension(t *testing.T) {
	stems := map[string]bool{
		"compose": true, "docker-compose": true, "composer": false, "docker-composer": false, "composeDev": false, "my-compose": false, "Compose": false, "docker": false, "": false,
	}
	extensions := map[string]bool{".yml": true, ".yaml": true, "": false, ".yml.bak": false, ".json": false, "yml": false, ".YML": false}
	for stem, compose := range stems {
		for _, profile := range []string{"", ".override", ".prod", ".a.b", ".", "-dev", "-prod", "_test", "2", "-dev.override", "-composer"} {
			for extension, yaml := range extensions {
				name := stem + profile + extension
				// A profile's own dot makes an extension of what is not one.
				if profile == "." && extension == "yml" {
					continue
				}
				if got := Matches(name); got != (compose && yaml) {
					t.Errorf("Matches(%q) = %v; want %v", name, got, compose && yaml)
				}
			}
		}
	}
}
