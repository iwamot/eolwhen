package composerjson

import (
	"reflect"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/jsonfile"
	"github.com/iwamot/eolwhen/internal/span"
)

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"composer.json", true},
		{"composer.lock", false},
		{"my-composer.json", false},
		{"Composer.json", false},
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
		{"composer.json", []byte(`{
  "name": "acme/shop",
  "require": {
    "php": "~8.2.0",
    "ext-json": "*",
    "laravel/framework": "^11.0"
  },
  "require-dev": {
    "phpunit/phpunit": "^10 || ^11"
  },
  "conflict": {"symfony/console": "<6"}
}`),
			[]decl.Decl{
				{Product: "php", Version: "~8.2.0", Allows: span.Span{From: "8.2.0", Below: "8.3"}, Source: decl.Source{File: "composer.json", Line: 4}},
				{Ecosystem: "composer", Product: "laravel/framework", Version: "^11.0", Allows: span.Span{From: "11.0", Below: "12"}, Source: decl.Source{File: "composer.json", Line: 6}},
			},
			[]decl.Unreadable{
				{Ecosystem: "composer", Product: "phpunit/phpunit", Text: "^10 || ^11", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "composer.json", Line: 9}},
			}, ""},
		{"composer.json", []byte(`{"name": "acme/shop"}`), nil, nil, ""},
		{"composer.json", []byte(`{"require": "x"}`), nil, nil, "not the shape it is read for"},
		{"composer.json", []byte(`{"require": {`), nil, nil, "not JSON"},
		{"composer.json", nil, nil, nil, "not JSON"},
	} {
		if ds, us, skipped := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %s) = %+v, %+v, %q, want %+v, %+v, %q", tt.file, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestRequired(t *testing.T) {
	for _, tt := range []struct {
		file string
		m    jsonfile.Member
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"composer.json", jsonfile.Member{In: "require", Name: "Symfony/Console", Value: "6.4.*", Line: 3},
			[]decl.Decl{{Ecosystem: "composer", Product: "symfony/console", Version: "6.4.*", Allows: span.Span{From: "6.4", Below: "6.5"}, Source: decl.Source{File: "composer.json", Line: 3}}}, nil},
		{"composer.json", jsonfile.Member{In: "require", Name: "PHP", Value: "8.1.*", Line: 3},
			[]decl.Decl{{Product: "php", Version: "8.1.*", Allows: span.Span{From: "8.1", Below: "8.2"}, Source: decl.Source{File: "composer.json", Line: 3}}}, nil},
		{"composer.json", jsonfile.Member{In: "require", Name: "php", Value: ">=8.1", Line: 3},
			nil, []decl.Unreadable{{Product: "php", Text: ">=8.1", Reason: "names no single version here, so whatever the host has decides which one", Moving: true, Source: decl.Source{File: "composer.json", Line: 3}}}},
		{"composer.json", jsonfile.Member{In: "require", Name: "acme/x", Line: 3},
			nil, []decl.Unreadable{{Ecosystem: "composer", Product: "acme/x", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "composer.json", Line: 3}}}},
		{"composer.json", jsonfile.Member{In: "require", Name: "EXT-intl", Value: "8.1.*", Line: 3}, nil, nil},
	} {
		if ds, us := required(tt.file, tt.m); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("required(%q, %+v) = %+v, %+v, want %+v, %+v", tt.file, tt.m, ds, us, tt.ds, tt.us)
		}
	}
}

func TestReason(t *testing.T) {
	for _, tt := range []struct {
		runtime bool
		want    string
	}{
		{true, "names no single version here, so whatever the host has decides which one"},
		{false, "names no single version here, so the lockfile decides which one"},
	} {
		if got := reason(tt.runtime); got != tt.want {
			t.Errorf("reason(%v) = %q, want %q", tt.runtime, got, tt.want)
		}
	}
}

// The names are those of the platform packages Composer documents.
func TestPlatform(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"hhvm", true},
		{"ext-gd", true},
		{"lib-curl", true},
		{"composer", true},
		{"composer-plugin-api", true},
		{"composer-runtime-api", true},
		{"php-64bit", true},
		{"php-ipv6", true},
		{"php-zts", true},
		{"php-debug", true},
		{"php", false},
		{"composer/semver", false},
		{"ext-acme/x", false},
		{"php-http/discovery", false},
		{"", false},
	} {
		if got := platform(tt.name); got != tt.want {
			t.Errorf("platform(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}
