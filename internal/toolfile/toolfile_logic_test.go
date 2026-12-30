package toolfile

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/iwamot/eolwhen/internal/decl"
)

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"mise.toml", true},
		{".mise.toml", true},
		{".tool-versions", true},
		{"mise.lock", false},
		{"tool-versions", false},
		{"", false},
	} {
		if got := Matches(tt.name); got != tt.want {
			t.Errorf("Matches(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestExtract(t *testing.T) {
	for _, tt := range []struct {
		path    string
		data    []byte
		ds      []decl.Decl
		us      []decl.Unreadable
		skipped string
	}{
		{"a/.tool-versions", []byte("nodejs 20.1.0\n"), []decl.Decl{{Product: "nodejs", Version: "20.1.0", Source: decl.Source{File: "a/.tool-versions", Line: 1}}}, nil, ""},
		{"a/mise.toml", []byte("[tools]\nnode = \"20\"\n"), []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{File: "a/mise.toml", Line: 2}}}, nil, ""},
		{".tool-versions", nil, nil, nil, ""},
		{"mise.toml", nil, nil, nil, ""},
		{"mise.toml", []byte("[tools\n"), nil, nil, "not TOML"},
	} {
		if ds, us, skipped := Extract(tt.path, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %q) = %+v, %+v, %q, want %+v, %+v, %q", tt.path, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestMiseToml(t *testing.T) {
	for _, tt := range []struct {
		path    string
		data    []byte
		ds      []decl.Decl
		us      []decl.Unreadable
		skipped string
	}{
		{"mise.toml", []byte(`[env]
node = "9"

[tools]
python = ["3.8", "latest"]
node = "20"
"npm:next" = "14.1"
"asdf:x/y" = "1"

[tools.ruby]
version = "3.0"
`),
			[]decl.Decl{
				{Product: "python", Version: "3.8", Source: decl.Source{File: "mise.toml", Line: 5}},
				{Product: "node", Version: "20", Source: decl.Source{File: "mise.toml", Line: 6}},
				{Ecosystem: "npm", Product: "next", Version: "14.1", Source: decl.Source{File: "mise.toml", Line: 7}},
				{Product: "ruby", Version: "3.0", Source: decl.Source{File: "mise.toml", Line: 10}},
			},
			[]decl.Unreadable{{Product: "python", Text: "latest", Reason: "names a moving target, not a version", Moving: true, Source: decl.Source{File: "mise.toml", Line: 5}}}, ""},
		// Written where no line is found for it.
		{"mise.toml", []byte("tools = {node = \"20\"}\n"), []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{File: "mise.toml"}}}, nil, ""},
		{"mise.toml", []byte("[env]\n"), nil, nil, ""},
		{"mise.toml", []byte("tools = 3\n"), nil, nil, "not the shape it is read for"},
		{"mise.toml", []byte("a\n"), nil, nil, "not TOML"},
	} {
		if ds, us, skipped := miseToml(tt.path, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("miseToml(%q, %s) = %+v, %+v, %q, want %+v, %+v, %q", tt.path, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestPinned(t *testing.T) {
	for _, tt := range []struct {
		ecosystem, name string
		versions        []string
		src             decl.Source
		ds              []decl.Decl
		us              []decl.Unreadable
	}{
		{"npm", "next", []string{"14", "x", "15"}, decl.Source{File: "a", Line: 2},
			[]decl.Decl{{Ecosystem: "npm", Product: "next", Version: "14", Source: decl.Source{File: "a", Line: 2}}, {Ecosystem: "npm", Product: "next", Version: "15", Source: decl.Source{File: "a", Line: 2}}},
			[]decl.Unreadable{{Ecosystem: "npm", Product: "next", Text: "x", Reason: "is not a version", Source: decl.Source{File: "a", Line: 2}}}},
		{"", "node", nil, decl.Source{}, nil, nil},
	} {
		if ds, us := pinned(tt.ecosystem, tt.name, tt.versions, tt.src); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("pinned(%q, %q, %q, %+v) = %+v, %+v, want %+v, %+v", tt.ecosystem, tt.name, tt.versions, tt.src, ds, us, tt.ds, tt.us)
		}
	}
}

// The forms are those the documentation of mise gives for [tools].
func TestToolsIn(t *testing.T) {
	for _, tt := range []struct {
		data    []byte
		want    map[string][]string
		skipped string
	}{
		{[]byte(`min_version = "2026.1"
[tools]
terraform = "1.0.0"
erlang = ["23.3", "24.0"]
python = {version = "3.10", virtualenv = ".venv"}
go = [{version = "1.21", os = ["linux"]}, "1.22"]
node = {prefix = "20"}
ruby = {ref = "main"}
jq = {os = ["linux"]}
zig = []
[[tools.bun]]
version = "1.1"
[[tools.bun]]
version = "1.2"
`), map[string][]string{
			"terraform": {"1.0.0"}, "erlang": {"23.3", "24.0"}, "python": {"3.10"}, "go": {"1.21", "1.22"}, "node": {"prefix:20"}, "ruby": {"ref:main"},
			"jq": {}, "zig": nil, "bun": {"1.1", "1.2"},
		}, ""},
		{[]byte("a = 1\n"), map[string][]string{}, ""},
		{nil, map[string][]string{}, ""},
		{[]byte("tools = \"node\"\n"), nil, "not the shape it is read for"},
		{[]byte("[tools]\nnode\n"), nil, "not TOML"},
	} {
		if got, skipped := toolsIn(tt.data); !reflect.DeepEqual(got, tt.want) || skipped != tt.skipped {
			t.Errorf("toolsIn(%s) = %q, %q, want %q, %q", tt.data, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestVersionsIn(t *testing.T) {
	for _, tt := range []struct {
		value any
		want  []string
	}{
		{"20", []string{"20"}},
		{map[string]any{"version": "20"}, []string{"20"}},
		{[]any{"20", int64(1), "", map[string]any{"path": "/x"}}, []string{"20", "path:/x"}},
		{[]map[string]any{{"version": "20"}, {}}, []string{"20"}},
		{[]any{[]any{"20"}}, nil},
		{"", nil},
		{true, nil},
		{nil, nil},
	} {
		if got := versionsIn(tt.value); !slices.Equal(got, tt.want) {
			t.Errorf("versionsIn(%v) = %q, want %q", tt.value, got, tt.want)
		}
	}
}

func TestVersionIn(t *testing.T) {
	for _, tt := range []struct {
		value any
		want  string
	}{
		{"20", "20"},
		{map[string]any{"version": "20"}, "20"},
		{int64(20), ""},
		{[]any{"20"}, ""},
		{nil, ""},
	} {
		if got := versionIn(tt.value); got != tt.want {
			t.Errorf("versionIn(%v) = %q, want %q", tt.value, got, tt.want)
		}
	}
}

func TestVersionOf(t *testing.T) {
	for _, tt := range []struct {
		options map[string]any
		want    string
	}{
		{map[string]any{"version": "20", "prefix": "19", "ref": "main", "path": "/x"}, "20"},
		{map[string]any{"version": "", "prefix": "19", "ref": "main", "path": "/x"}, "prefix:19"},
		{map[string]any{"ref": "main", "path": "/x"}, "ref:main"},
		{map[string]any{"path": "/x"}, "path:/x"},
		{map[string]any{"version": int64(20)}, ""},
		{map[string]any{"os": []any{"linux"}}, ""},
		{nil, ""},
	} {
		if got := versionOf(tt.options); got != tt.want {
			t.Errorf("versionOf(%v) = %q, want %q", tt.options, got, tt.want)
		}
	}
}

func TestToolVersions(t *testing.T) {
	for _, tt := range []struct {
		path string
		data []byte
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"f", []byte("# note\r\npython 3.8.1 2.7.18 system\r\njq\r\nnodejs 20\r\n"),
			[]decl.Decl{
				{Product: "python", Version: "3.8.1", Source: decl.Source{File: "f", Line: 2}},
				{Product: "python", Version: "2.7.18", Source: decl.Source{File: "f", Line: 2}},
				{Product: "nodejs", Version: "20", Source: decl.Source{File: "f", Line: 4}},
			},
			[]decl.Unreadable{{Product: "python", Text: "system", Reason: "defers to whatever is installed", Moving: true, Source: decl.Source{File: "f", Line: 2}}}},
		{"f", nil, nil, nil},
	} {
		if ds, us := toolVersions(tt.path, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("toolVersions(%q, %q) = %+v, %+v, want %+v, %+v", tt.path, tt.data, ds, us, tt.ds, tt.us)
		}
	}
}

func TestToolLine(t *testing.T) {
	for _, tt := range []struct {
		line, name string
		versions   []string
	}{
		{"ruby 2.5.3 # note", "ruby", []string{"2.5.3"}},
		{"\tpython  3.7.2 2.7.15 system\r", "python", []string{"3.7.2", "2.7.15", "system"}},
		{"elixir ref:v1.0.2-a", "elixir", []string{"ref:v1.0.2-a"}},
		{"npm:next 14", "", nil},
		{"ruby #2.5.3", "", nil},
		{"ruby", "", nil},
		{"# ruby 2.5.3", "", nil},
		{"", "", nil},
	} {
		if name, versions := toolLine(tt.line); name != tt.name || !slices.Equal(versions, tt.versions) {
			t.Errorf("toolLine(%q) = %q, %q, want %q, %q", tt.line, name, versions, tt.name, tt.versions)
		}
	}
}

func TestBackend(t *testing.T) {
	for _, tt := range []struct {
		key, ecosystem, name string
		ok                   bool
	}{
		{"node", "", "node", true},
		{"core:node", "", "node", true},
		{"aqua:cli/cli", "github", "cli/cli", true},
		{"github:cli/cli", "github", "cli/cli", true},
		{"ubi:cli/cli", "github", "cli/cli", true},
		{"cargo:ripgrep", "cargo", "ripgrep", true},
		{"conda:x", "conda", "x", true},
		{"dotnet:x", "nuget", "x", true},
		{"gem:rails", "gem", "rails", true},
		{"go:x.y/z", "golang", "x.y/z", true},
		{"npm:@angular/cli", "npm", "@angular/cli", true},
		{"pipx:black", "pypi", "black", true},
		{"spm:x/y", "swift", "x/y", true},
		{"ubi:cli/cli[exe=gh]", "github", "cli/cli", true},
		{"node[a=b:c]", "", "node", true},
		{"asdf:x/y", "", "", false},
		{"vfox:x", "", "", false},
		{"http:x", "", "", false},
		{"npm:", "", "", false},
		{"core:", "", "", false},
		{":x", "", "", false},
		{"", "", "", true},
	} {
		if ecosystem, name, ok := backend(tt.key); ecosystem != tt.ecosystem || name != tt.name || ok != tt.ok {
			t.Errorf("backend(%q) = %q, %q, %v, want %q, %q, %v", tt.key, ecosystem, name, ok, tt.ecosystem, tt.name, tt.ok)
		}
	}
}

func TestRead(t *testing.T) {
	for _, tt := range []struct {
		ecosystem, name, v string
		src                decl.Source
		d                  decl.Decl
		u                  decl.Unreadable
		ok                 bool
	}{
		{"npm", "next", "v14.1", decl.Source{File: "a", Line: 2}, decl.Decl{Ecosystem: "npm", Product: "next", Version: "14.1", Source: decl.Source{File: "a", Line: 2}}, decl.Unreadable{}, true},
		{"", "node", "20", decl.Source{}, decl.Decl{Product: "node", Version: "20"}, decl.Unreadable{}, true},
		{"npm", "next", "latest", decl.Source{File: "a", Line: 2}, decl.Decl{}, decl.Unreadable{Ecosystem: "npm", Product: "next", Text: "latest", Reason: "names a moving target, not a version", Moving: true, Source: decl.Source{File: "a", Line: 2}}, false},
		{"", "node", "20:x", decl.Source{}, decl.Decl{}, decl.Unreadable{Product: "node", Text: "20:x", Reason: "leaves the version for mise to resolve", Moving: true}, false},
		{"", "node", "v", decl.Source{}, decl.Decl{}, decl.Unreadable{Product: "node", Text: "v", Reason: "is not a version"}, false},
		{"", "node", "", decl.Source{}, decl.Decl{}, decl.Unreadable{Product: "node", Reason: "is not a version"}, false},
	} {
		if d, u, ok := read(tt.ecosystem, tt.name, tt.v, tt.src); d != tt.d || u != tt.u || ok != tt.ok {
			t.Errorf("read(%q, %q, %q, %+v) = %+v, %+v, %v, want %+v, %+v, %v", tt.ecosystem, tt.name, tt.v, tt.src, d, u, ok, tt.d, tt.u, tt.ok)
		}
	}
}

func TestReason(t *testing.T) {
	for _, tt := range []struct {
		v, want string
		moving  bool
	}{
		{"latest", "names a moving target, not a version", true},
		{"lts", "names a moving target, not a version", true},
		{"stable", "names a moving target, not a version", true},
		{"lts-jod", "names a moving target, not a version", true},
		{"system", "defers to whatever is installed", true},
		{"prefix:20", "leaves the version for mise to resolve", true},
		{"ref:main", "leaves the version for mise to resolve", true},
		{"sub-2:lts", "leaves the version for mise to resolve", true},
		{"x", "is not a version", false},
		{"", "is not a version", false},
	} {
		if got, moving := reason(tt.v); got != tt.want || moving != tt.moving {
			t.Errorf("reason(%q) = %q, %v, want %q, %v", tt.v, got, moving, tt.want, tt.moving)
		}
	}
}

func TestLineOf(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want map[string]int
	}{
		{[]byte(`tools.go = "1"
[env]
node = "9"
[tools]
node = "20"
"npm:next[exe=x]" = "14"
python.version = "3"
[tools.ruby]
version = "3"
[[tools.bun]]
version = "1"
[[tools.bun]]
version = "2"
`), map[string]int{"go": 1, "node": 5, "npm:next[exe=x]": 6, "python": 7, "ruby": 8, "bun": 10}},
		{nil, map[string]int{}},
	} {
		if got := lineOf(tt.data); !maps.Equal(got, tt.want) {
			t.Errorf("lineOf(%s) = %v, want %v", tt.data, got, tt.want)
		}
	}
}

func TestHeaderOf(t *testing.T) {
	for _, tt := range []struct {
		line string
		want toml.Key
	}{
		{"[tools]", toml.Key{"tools"}},
		{" [tools . \"a.b\"] # note\r", toml.Key{"tools", "a.b"}},
		{"[[tools.bun]]", toml.Key{"tools", "bun"}},
		{"[tools", nil},
		{"a = [1]", nil},
		{"", nil},
	} {
		if got := headerOf(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("headerOf(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestKeyOf(t *testing.T) {
	for _, tt := range []struct {
		line string
		want toml.Key
	}{
		{`node = "20"`, toml.Key{"node"}},
		{`tools."a.b" = "x=y"`, toml.Key{"tools", "a.b"}},
		{`"npm:next[exe=x]" = "14"`, toml.Key{"npm:next[exe=x]"}},
		{"  node=[ # note", toml.Key{"node"}},
		{`# node = "20"`, nil},
		{`"node = "20"`, nil},
		{"node", nil},
		{"= 1", nil},
		{"", nil},
	} {
		if got := keyOf(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("keyOf(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestFirstKey(t *testing.T) {
	for _, tt := range []struct {
		text string
		want toml.Key
	}{
		{"a.b = 1\nc = 2\n", toml.Key{"a", "b"}},
		{"[a]\n", toml.Key{"a"}},
		{"# a\n", nil},
		{"a", nil},
		{"", nil},
	} {
		if got := firstKey(tt.text); !slices.Equal(got, tt.want) {
			t.Errorf("firstKey(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestInFileOrder(t *testing.T) {
	for _, tt := range []struct {
		tools map[string][]string
		lines map[string]int
		want  []string
	}{
		{map[string][]string{"d": nil, "c": nil, "b": nil, "a": nil}, map[string]int{"b": 9, "c": 2, "other": 1}, []string{"c", "b", "a", "d"}},
		{map[string][]string{"b": nil, "a": nil}, nil, []string{"a", "b"}},
		{nil, nil, nil},
	} {
		if got := inFileOrder(tt.tools, tt.lines); !slices.Equal(got, tt.want) {
			t.Errorf("inFileOrder(%q, %v) = %q, want %q", tt.tools, tt.lines, got, tt.want)
		}
	}
}
