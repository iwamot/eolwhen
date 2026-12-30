package compose

import (
	"reflect"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/yamlfile"
)

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"compose.yaml", true},
		{"compose.yml", true},
		{"docker-compose.yaml", true},
		{"docker-compose.yml", true},
		{"compose.override.yml", true},
		{"docker-compose-dev.yml", true},
		{"docker-compose_test.yml", true},
		{"compose2.yaml", true},
		{"composer.yml", false},
		{"composeX.yml", false},
		{"my-compose.yml", false},
		{"compose.json", false},
		{"compose", false},
		{"compose.yml.bak", false},
		{"", false},
	} {
		if got := Matches(tt.name); got != tt.want {
			t.Errorf("Matches(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestExtract(t *testing.T) {
	for _, tt := range []struct {
		file    string
		data    []byte
		ds      []decl.Decl
		us      []decl.Unreadable
		skipped string
	}{
		{"compose.yaml", []byte(`x-defaults: &defaults
  image: redis:3.2
services:
  db:
    image: postgres:12
  cache:
    <<: *defaults
    image: redis:latest
  queue:
    <<: *defaults
  web:
    build: .
    image: python:3.8
volumes:
  data:
    image: mysql:5
`),
			[]decl.Decl{
				{Product: "postgres", Version: "12", Source: decl.Source{File: "compose.yaml", Line: 5}},
				{Product: "redis", Version: "3.2", Source: decl.Source{File: "compose.yaml", Line: 2}},
			},
			[]decl.Unreadable{{Product: "redis", Text: "latest", Reason: "names latest, not a version", Moving: true, Source: decl.Source{File: "compose.yaml", Line: 8}}}, ""},
		// Several documents are read one after another.
		{"compose.yaml", []byte("a: b\n---\nservices: {db: {image: 'postgres:12'}}\n"), []decl.Decl{{Product: "postgres", Version: "12", Source: decl.Source{File: "compose.yaml", Line: 3}}}, nil, ""},
		{"compose.yaml", []byte("services: [a]\n"), nil, nil, ""},
		{"compose.yaml", nil, nil, nil, ""},
		{"compose.yaml", []byte("services: [a\n"), nil, nil, "not YAML"},
	} {
		if ds, us, skipped := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %s) = %+v, %+v, %q, want %+v, %+v, %q", tt.file, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestServices(t *testing.T) {
	for _, tt := range []struct{ root, want []yamlfile.Entry }{
		{[]yamlfile.Entry{{Key: "version"}, {Key: "services", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "db"}, {Key: "web"}}}}, []yamlfile.Entry{{Key: "db"}, {Key: "web"}}},
		{[]yamlfile.Entry{{Key: "services", Kind: yamlfile.List, Under: []yamlfile.Entry{{Text: "db"}}}}, nil},
		{[]yamlfile.Entry{{Key: "services"}}, nil},
		{[]yamlfile.Entry{{Key: "db"}}, nil},
		{nil, nil},
	} {
		if got := services(tt.root); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("services(%+v) = %+v, want %+v", tt.root, got, tt.want)
		}
	}
}

func TestService(t *testing.T) {
	for _, tt := range []struct {
		file string
		svc  yamlfile.Entry
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"c.yml", yamlfile.Entry{Key: "web", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.Text, Line: 4, Text: "python:3.8-buster"}}},
			[]decl.Decl{{Product: "python", Version: "3.8", Source: decl.Source{File: "c.yml", Line: 4}}, {Version: "buster", Source: decl.Source{File: "c.yml", Line: 4}}}, nil},
		{"c.yml", yamlfile.Entry{Key: "web", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.Text, Line: 4, Text: "python:${V}"}}},
			nil, []decl.Unreadable{{Product: "python", Text: "${V}", Reason: "takes its version from a variable", Source: decl.Source{File: "c.yml", Line: 4}}}},
		// The image is what the build comes out as.
		{"c.yml", yamlfile.Entry{Key: "web", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.Text, Text: "python:3.8"}, {Key: "build"}}}, nil, nil},
		{"c.yml", yamlfile.Entry{Key: "web", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.Text, Text: "scratch"}}}, nil, nil},
		{"c.yml", yamlfile.Entry{Key: "web", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.List}}}, nil, nil},
		{"c.yml", yamlfile.Entry{Key: "web", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "command"}}}, nil, nil},
		{"c.yml", yamlfile.Entry{Key: "web", Kind: yamlfile.Text, Text: "python:3.8"}, nil, nil},
		{"c.yml", yamlfile.Entry{}, nil, nil},
	} {
		if ds, us := service(tt.file, tt.svc); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("service(%q, %+v) = %+v, %+v, want %+v, %+v", tt.file, tt.svc, ds, us, tt.ds, tt.us)
		}
	}
}
