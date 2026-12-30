package packagejson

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
		{"package.json", true},
		{"package-lock.json", false},
		{"Package.json", false},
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
		{"web/package.json", []byte(`{
  "name": "shop",
  "version": "1.0.0",
  "packageManager": "pnpm@10.18.0+sha512.abc",
  "engines": {"node": "^18"},
  "dependencies": {"next": "~14.1.0"},
  "devDependencies": {"vue": ">=3"},
  "peerDependencies": {"react": "18.x"},
  "optionalDependencies": {"@angular/core": "17.0.1"},
  "scripts": {"next": "14"}
}`),
			[]decl.Decl{
				{Product: "pnpm", Version: "10.18.0", Source: decl.Source{File: "web/package.json", Line: 4}},
				{Product: "node", Version: "^18", Allows: span.Span{From: "18", Below: "19"}, Source: decl.Source{File: "web/package.json", Line: 5}},
				{Ecosystem: "npm", Product: "next", Version: "~14.1.0", Allows: span.Span{From: "14.1.0", Below: "14.2"}, Source: decl.Source{File: "web/package.json", Line: 6}},
				{Ecosystem: "npm", Product: "react", Version: "18.x", Allows: span.Span{From: "18", Below: "19"}, Source: decl.Source{File: "web/package.json", Line: 8}},
				{Ecosystem: "npm", Product: "@angular/core", Version: "17.0.1", Allows: span.Span{From: "17.0.1", Below: "17.0.2"}, Source: decl.Source{File: "web/package.json", Line: 9}},
			},
			[]decl.Unreadable{
				{Ecosystem: "npm", Product: "vue", Text: ">=3", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "web/package.json", Line: 7}},
			}, ""},
		{"package.json", []byte(`{"name": "shop"}`), nil, nil, ""},
		// npm once took engines as a list.
		{"package.json", []byte(`{"engines": ["node >= 0.8"]}`), nil, nil, "not the shape it is read for"},
		{"package.json", []byte(`{"packageManager": {}}`), nil, nil, "not the shape it is read for"},
		{"package.json", []byte("// x\n{}"), nil, nil, "not JSON"},
		{"package.json", nil, nil, nil, "not JSON"},
	} {
		if ds, us, skipped := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %s) = %+v, %+v, %q, want %+v, %+v, %q", tt.file, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestDeclared(t *testing.T) {
	for _, tt := range []struct {
		file string
		m    jsonfile.Member
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"package.json", jsonfile.Member{In: "dependencies", Name: "next", Value: "14.1.0", Line: 3},
			[]decl.Decl{{Ecosystem: "npm", Product: "next", Version: "14.1.0", Allows: span.Span{From: "14.1.0", Below: "14.1.1"}, Source: decl.Source{File: "package.json", Line: 3}}}, nil},
		{"package.json", jsonfile.Member{In: "dependencies", Name: "next", Value: "latest", Line: 3},
			nil, []decl.Unreadable{{Ecosystem: "npm", Product: "next", Text: "latest", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "package.json", Line: 3}}}},
		{"package.json", jsonfile.Member{In: "engines", Name: "node", Value: "18.x", Line: 3},
			[]decl.Decl{{Product: "node", Version: "18.x", Allows: span.Span{From: "18", Below: "19"}, Source: decl.Source{File: "package.json", Line: 3}}}, nil},
		{"package.json", jsonfile.Member{In: "engines", Name: "node", Value: ">=18", Line: 3},
			nil, []decl.Unreadable{{Product: "node", Text: ">=18", Reason: "names no single version here, so whatever the host has decides which one", Moving: true, Source: decl.Source{File: "package.json", Line: 3}}}},
		{"package.json", jsonfile.Member{In: "packageManager", Name: "packageManager", Value: "yarn@4.1.0", Line: 3},
			[]decl.Decl{{Product: "yarn", Version: "4.1.0", Source: decl.Source{File: "package.json", Line: 3}}}, nil},
		{"package.json", jsonfile.Member{In: "packageManager", Name: "packageManager", Value: "yarn@^4", Line: 3},
			nil, []decl.Unreadable{{Text: "yarn@^4", Reason: "does not name a package manager and a version of it", Source: decl.Source{File: "package.json", Line: 3}}}},
		// A package may have the name of a member.
		{"package.json", jsonfile.Member{In: "dependencies", Name: "engines", Value: "", Line: 3},
			nil, []decl.Unreadable{{Ecosystem: "npm", Product: "engines", Reason: "names no single version here, so the lockfile decides which one", Moving: true, Source: decl.Source{File: "package.json", Line: 3}}}},
	} {
		if ds, us := declared(tt.file, tt.m); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("declared(%q, %+v) = %+v, %+v, want %+v, %+v", tt.file, tt.m, ds, us, tt.ds, tt.us)
		}
	}
}

func TestPackageManager(t *testing.T) {
	for _, tt := range []struct {
		text, name, version string
		ok                  bool
	}{
		{"pnpm@10.18.0", "pnpm", "10.18.0", true},
		{"yarn@3.2.3+sha224.953c8233f7a92884eee2de69a1b92d1f2ec1655e66d08071ba9a02fa", "yarn", "3.2.3", true},
		{"npm@10", "npm", "10", true},
		{"pnpm", "", "", false},
		{"pnpm@", "", "", false},
		{"@10.18.0", "", "", false},
		{"pnpm@latest", "", "", false},
		{"pnpm@^10", "", "", false},
		{"pnpm@10.0.0-rc.1", "", "", false},
		{"yarn@https://example.com/yarn.js", "", "", false},
		{"", "", "", false},
	} {
		if name, version, ok := packageManager(tt.text); name != tt.name || version != tt.version || ok != tt.ok {
			t.Errorf("packageManager(%q) = %q, %q, %v, want %q, %q, %v", tt.text, name, version, ok, tt.name, tt.version, tt.ok)
		}
	}
}
