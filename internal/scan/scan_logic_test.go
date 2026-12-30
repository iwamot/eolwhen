package scan

import (
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
)

// What the system answers for a path that cannot be opened.
var (
	denied = &fs.PathError{Op: "open", Path: "/w/a", Err: fs.ErrPermission}
	gone   = &fs.PathError{Op: "open", Path: "/w/a", Err: fs.ErrNotExist}
)

func TestJoin(t *testing.T) {
	for _, tt := range []struct {
		parts []Found
		want  Found
	}{
		{[]Found{
			{Declared: []decl.Decl{{Product: "a"}}, Skipped: []decl.Skipped{{File: "x"}}},
			{Unreadable: []decl.Unreadable{{Product: "b"}}},
			{Declared: []decl.Decl{{Product: "c"}}, Unreadable: []decl.Unreadable{{Product: "d"}}, Skipped: []decl.Skipped{{File: "y"}}},
		}, Found{[]decl.Decl{{Product: "a"}, {Product: "c"}}, []decl.Unreadable{{Product: "b"}, {Product: "d"}}, []decl.Skipped{{File: "x"}, {File: "y"}}}},
		{nil, Found{}},
	} {
		if got := join(tt.parts...); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("join(%+v) = %+v, want %+v", tt.parts, got, tt.want)
		}
	}
}

func TestStepAt(t *testing.T) {
	for _, tt := range []struct {
		root, path string
		mode       fs.FileMode
		want       step
	}{
		{"/w", "/w/.nvmrc", 0, readIt},
		{"/w", "/w/.github/workflows/ci.yml", 0, readIt},
		{"/w", "/w/ci.yml", 0, passOver},
		{"/w", "/w/a", fs.ModeDir, passOver},
		{"/w", "/w/.git", fs.ModeDir, stayOut},
		{"/w", "/w/.terraform", fs.ModeDir, stayOut},
		{"/w", "/w/.tox", fs.ModeDir, stayOut},
		{"/w", "/w/.venv", fs.ModeDir, stayOut},
		{"/w", "/w/__pycache__", fs.ModeDir, stayOut},
		{"/w", "/w/a/node_modules", fs.ModeDir, stayOut},
		{"/w", "/w/third-party", fs.ModeDir, stayOut},
		{"/w", "/w/third_party", fs.ModeDir, stayOut},
		{"/w", "/w/vendor", fs.ModeDir, stayOut},
		{"/w", "/w/venv", fs.ModeDir, stayOut},
		{"/w/vendor", "/w/vendor", fs.ModeDir, passOver},
		{"/w/vendor", "/w/vendor/vendor", fs.ModeDir, stayOut},
		{"/w", "/w/vendor", 0, passOver},
		{"/w", "/w/.nvmrc", fs.ModeSymlink, passOver},
		{"/w", "/w/.nvmrc", fs.ModeNamedPipe, passOver},
		{"/w", "/w/.nvmrc", fs.ModeDir, passOver},
		{"", "", 0, passOver},
	} {
		if got := stepAt(tt.root, tt.path, tt.mode); got != tt.want {
			t.Errorf("stepAt(%q, %q, %v) = %d, want %d", tt.root, tt.path, tt.mode, got, tt.want)
		}
	}
}

func TestRead(t *testing.T) {
	for _, tt := range []struct {
		root, path string
		data       []byte
		want       Found
	}{
		{"/w", "/w/a/.nvmrc", []byte("\ufeff20\n"), Found{Declared: []decl.Decl{{Product: "nodejs", Version: "20", Source: decl.Source{File: "a/.nvmrc", Line: 1}}}}},
		{"/w", "/w/.nvmrc", []byte("node\n"), Found{Unreadable: []decl.Unreadable{{Product: "nodejs", Text: "node", Reason: "names a moving target, not a version", Moving: true, Source: decl.Source{File: ".nvmrc", Line: 1}}}}},
		{"/w", "/w/package.json", []byte("{"), Found{Skipped: []decl.Skipped{{File: "package.json", Reason: "not JSON"}}}},
		{"/w", "/w/a.txt", []byte("20\n"), Found{}},
		{"/w", "/w/.nvmrc", nil, Found{}},
	} {
		if got := read(tt.root, tt.path, tt.data); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("read(%q, %q, %q) = %+v, want %+v", tt.root, tt.path, tt.data, got, tt.want)
		}
	}
}

func TestIsNeeded(t *testing.T) {
	for _, tt := range []struct {
		root, path string
		want       bool
	}{
		{"/w", "/w", true}, {"/w", "/w/a", false},
	} {
		if got := isNeeded(tt.root, tt.path); got != tt.want {
			t.Errorf("isNeeded(%q, %q) = %v, want %v", tt.root, tt.path, got, tt.want)
		}
	}
}

func TestUnopened(t *testing.T) {
	for _, tt := range []struct {
		root, path string
		err        error
		want       Found
	}{
		{"/w", "/w/a", denied, Found{Unreadable: []decl.Unreadable{{Reason: "could not be read: permission denied", Source: decl.Source{File: "a"}}}}},
	} {
		if got := unopened(tt.root, tt.path, tt.err); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("unopened(%q, %q, %v) = %+v, want %+v", tt.root, tt.path, tt.err, got, tt.want)
		}
	}
}

func TestUnmarked(t *testing.T) {
	for _, tt := range []struct{ data, want []byte }{
		{[]byte("\ufeffa\ufeff"), []byte("a\ufeff")},
		{[]byte("a"), []byte("a")},
		{nil, nil},
	} {
		if got := unmarked(tt.data); !slices.Equal(got, tt.want) {
			t.Errorf("unmarked(%q) = %q, want %q", tt.data, got, tt.want)
		}
	}
}

func TestBelow(t *testing.T) {
	for _, tt := range []struct{ root, path, want string }{
		{"/w", "/w/a/b", "a/b"},
		{"/", "/a/b", "a/b"},
		{"w", "w/w/b", "w/b"},
		{"/w", "/wx/b", "/wx/b"},
		{"/w", "/w", "/w"},
		{"", "", ""},
	} {
		if got := below(tt.root, tt.path); got != tt.want {
			t.Errorf("below(%q, %q) = %q, want %q", tt.root, tt.path, got, tt.want)
		}
	}
}

func TestUnreadableAt(t *testing.T) {
	for _, tt := range []struct {
		root, path string
		err        error
		want       decl.Unreadable
	}{
		{"/w", "/w/a", denied, decl.Unreadable{Reason: "could not be read: permission denied", Source: decl.Source{File: "a"}}},
		{"/w", "/w/a", gone, decl.Unreadable{Reason: "could not be read", Source: decl.Source{File: "a"}}},
		{"/w", "/w/a", errors.New("permission denied"), decl.Unreadable{Reason: "could not be read", Source: decl.Source{File: "a"}}},
		{"/w", "/w/a", nil, decl.Unreadable{Reason: "could not be read", Source: decl.Source{File: "a"}}},
	} {
		if got := unreadableAt(tt.root, tt.path, tt.err); got != tt.want {
			t.Errorf("unreadableAt(%q, %q, %v) = %+v, want %+v", tt.root, tt.path, tt.err, got, tt.want)
		}
	}
}

func TestKindOf(t *testing.T) {
	for _, tt := range []struct {
		path string
		want kind
	}{
		{"a/.nvmrc", runtimefileKind},
		{"go.mod", runtimefileKind},
		{"a/Dockerfile", dockerfileKind},
		{"compose.yaml", composeKind},
		{"mise.toml", toolfileKind},
		{".tool-versions", toolfileKind},
		{"Gemfile", gemfileKind},
		{"composer.json", composerjsonKind},
		{"package.json", packagejsonKind},
		{"pyproject.toml", pythonmanifestKind},
		{"requirements/dev.txt", pythonmanifestKind},
		{"a.csproj", projectfileKind},
		{"pom.xml", pomxmlKind},
		{".github/workflows/ci.yml", workflowKind},
		{"workflows/ci.yml", unrecognized},
		{"README.md", unrecognized},
		{"", unrecognized},
	} {
		if got := kindOf(tt.path); got != tt.want {
			t.Errorf("kindOf(%q) = %d, want %d", tt.path, got, tt.want)
		}
	}
}

func TestExtract(t *testing.T) {
	for _, tt := range []struct {
		k      kind
		file   string
		data   []byte
		ds     []decl.Decl
		us     []decl.Unreadable
		reason string
	}{
		{runtimefileKind, ".nvmrc", []byte("20"), []decl.Decl{{Product: "nodejs", Version: "20", Source: decl.Source{File: ".nvmrc", Line: 1}}}, nil, ""},
		{dockerfileKind, "Dockerfile", []byte("FROM node:20"), []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{File: "Dockerfile", Line: 1}}}, nil, ""},
		{composeKind, "compose.yaml", []byte("a: ["), nil, nil, "not YAML"},
		{toolfileKind, ".tool-versions", []byte("nodejs 20"), []decl.Decl{{Product: "nodejs", Version: "20", Source: decl.Source{File: ".tool-versions", Line: 1}}}, nil, ""},
		{gemfileKind, "Gemfile", []byte("gem 'rails', '7.0.1'"), []decl.Decl{{Ecosystem: "gem", Product: "rails", Version: "7.0.1", Allows: span.Span{From: "7.0.1", Below: "7.0.2"}, Source: decl.Source{File: "Gemfile", Line: 1}}}, nil, ""},
		{composerjsonKind, "composer.json", []byte("{"), nil, nil, "not JSON"},
		{packagejsonKind, "package.json", []byte("{"), nil, nil, "not JSON"},
		{pythonmanifestKind, "pyproject.toml", []byte("a"), nil, nil, "not TOML"},
		{projectfileKind, "a.csproj", []byte("<a>"), nil, nil, "not XML"},
		{pomxmlKind, "pom.xml", []byte("<a>"), nil, nil, "not XML"},
		{workflowKind, ".github/workflows/a.yml", []byte("a: ["), nil, nil, "not YAML"},
		{unrecognized, "a", []byte("20"), nil, nil, ""},
	} {
		if ds, us, reason := extract(tt.k, tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || reason != tt.reason {
			t.Errorf("extract(%d, %q, %q) = %+v, %+v, %q, want %+v, %+v, %q", tt.k, tt.file, tt.data, ds, us, reason, tt.ds, tt.us, tt.reason)
		}
	}
}
