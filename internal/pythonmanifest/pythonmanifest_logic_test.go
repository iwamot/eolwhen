package pythonmanifest

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
)

// Some of what a pyproject.toml may hold, as it is decoded.
var (
	floored  = tables{Project: project{Python: " >=3.9 ", Dependencies: []string{"django==4.2.1"}}}
	extras   = tables{Project: project{Dependencies: []string{"a"}, Optional: map[string][]string{"z": {"b"}, "c": {"d", "e"}}}, Groups: map[string][]any{"test": {"f"}, "dev": {map[string]any{"include-group": "test"}, "g"}}}
	twice    = tables{Project: project{Dependencies: []string{"a==1", "a==1"}}}
	nowhere  = tables{Project: project{Dependencies: []string{"a==1"}}}
	ofPython = tables{Project: project{Python: ">=3.9"}}
)

func TestReason(t *testing.T) {
	for _, tt := range []struct {
		runtime bool
		want    string
	}{
		{true, "names no single version here, so whatever the host has decides which one"},
		{false, "names no single version here, so what gets installed decides which one"},
	} {
		if got := reason(tt.runtime); got != tt.want {
			t.Errorf("reason(%v) = %q, want %q", tt.runtime, got, tt.want)
		}
	}
}

func TestEcosystemOf(t *testing.T) {
	for _, tt := range []struct {
		runtime bool
		want    string
	}{
		{true, ""}, {false, "pypi"},
	} {
		if got := ecosystemOf(tt.runtime); got != tt.want {
			t.Errorf("ecosystemOf(%v) = %q, want %q", tt.runtime, got, tt.want)
		}
	}
}

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		path string
		want bool
	}{
		{"pyproject.toml", true},
		{"a/pyproject.toml", true},
		{"requirements.txt", true},
		{"a/requirements-dev.txt", true},
		{"requirements/base.txt", true},
		{"a/requirements/base.txt", true},
		{"requirements/base.in", false},
		{"dev-requirements.txt", false},
		{"requirements/a/base.txt", false},
		{"requirements.in", false},
		{"poetry.lock", false},
		{"", false},
	} {
		if got := Matches(tt.path); got != tt.want {
			t.Errorf("Matches(%q) = %v, want %v", tt.path, got, tt.want)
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
		{"a/pyproject.toml", []byte("[project]\ndependencies = [\"django==4.2.1\"]\n"), []decl.Decl{{Ecosystem: "pypi", Product: "django", Version: "==4.2.1", Allows: span.Span{From: "4.2.1", Below: "4.2.2"}, Source: decl.Source{File: "a/pyproject.toml", Line: 2}}}, nil, ""},
		{"requirements.txt", []byte("django~=4.2.0\nflask\n"),
			[]decl.Decl{{Ecosystem: "pypi", Product: "django", Version: "~=4.2.0", Allows: span.Span{From: "4.2.0", Below: "4.3"}, Source: decl.Source{File: "requirements.txt", Line: 1}}},
			[]decl.Unreadable{{Ecosystem: "pypi", Product: "flask", Reason: "names no single version here, so what gets installed decides which one", Moving: true, Source: decl.Source{File: "requirements.txt", Line: 2}}}, ""},
		{"requirements.txt", nil, nil, nil, ""},
		{"pyproject.toml", nil, nil, nil, ""},
		{"pyproject.toml", []byte("[project\n"), nil, nil, "not TOML"},
	} {
		if ds, us, skipped := Extract(tt.path, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %q) = %+v, %+v, %q, want %+v, %+v, %q", tt.path, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestPyprojectToml(t *testing.T) {
	for _, tt := range []struct {
		path    string
		data    []byte
		ds      []decl.Decl
		us      []decl.Unreadable
		skipped string
	}{
		{"p", []byte("[project]\nrequires-python = \">=3.9\"\ndependencies = [\"django==4.2.*\"]\n[tool.poetry.dependencies]\npython = \"~3.12\"\nflask = \"*\"\n"),
			[]decl.Decl{
				{Ecosystem: "pypi", Product: "django", Version: "==4.2.*", Allows: span.Span{From: "4.2", Below: "4.3"}, Source: decl.Source{File: "p", Line: 3}},
				{Product: "python", Version: "~3.12", Allows: span.Span{From: "3.12", Below: "3.13"}, Source: decl.Source{File: "p", Line: 5}},
			},
			[]decl.Unreadable{
				{Product: "python", Text: ">=3.9", Reason: "names no single version here, so whatever the host has decides which one", Moving: true, Source: decl.Source{File: "p", Line: 2}},
				{Ecosystem: "pypi", Product: "flask", Text: "*", Reason: "names no single version here, so what gets installed decides which one", Moving: true, Source: decl.Source{File: "p", Line: 6}},
			}, ""},
		{"p", []byte("[project]\ndependencies = 3\n"), nil, nil, "not the shape it is read for"},
		{"p", []byte("[project]\ndependencies = [\"django==4.2.*\"]\n[tool]\npoetry = 3\n"), nil, nil, "not the shape it is read for"},
		{"p", []byte("a\n"), nil, nil, "not TOML"},
		{"p", nil, nil, nil, ""},
	} {
		if ds, us, skipped := pyprojectToml(tt.path, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("pyprojectToml(%q, %q) = %+v, %+v, %q, want %+v, %+v, %q", tt.path, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestRead(t *testing.T) {
	for _, tt := range []struct {
		path    string
		entries []entry
		ds      []decl.Decl
		us      []decl.Unreadable
	}{
		{"p", []entry{{"django == 4.2.1 ; python_version >= '3.9'", 1, false}, {"[x]", 2, false}, {"flask>=2", 3, false}, {"python ==3.9.*", 4, true}},
			[]decl.Decl{
				{Ecosystem: "pypi", Product: "django", Version: "== 4.2.1", Allows: span.Span{From: "4.2.1", Below: "4.2.2"}, Source: decl.Source{File: "p", Line: 1}},
				{Product: "python", Version: "==3.9.*", Allows: span.Span{From: "3.9", Below: "3.10"}, Source: decl.Source{File: "p", Line: 4}},
			},
			[]decl.Unreadable{{Ecosystem: "pypi", Product: "flask", Text: ">=2", Reason: "names no single version here, so what gets installed decides which one", Moving: true, Source: decl.Source{File: "p", Line: 3}}}},
		{"p", nil, nil, nil},
	} {
		if ds, us := read(tt.path, tt.entries); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("read(%q, %+v) = %+v, %+v, want %+v, %+v", tt.path, tt.entries, ds, us, tt.ds, tt.us)
		}
	}
}

func TestPlaced(t *testing.T) {
	for _, tt := range []struct {
		path    string
		a       asked
		allowed span.Span
		ok      bool
		ds      []decl.Decl
		us      []decl.Unreadable
	}{
		{"p", asked{"django", "==4.2", 1, false}, span.Span{From: "4.2", Below: "4.3"}, true, []decl.Decl{{Ecosystem: "pypi", Product: "django", Version: "==4.2", Allows: span.Span{From: "4.2", Below: "4.3"}, Source: decl.Source{File: "p", Line: 1}}}, nil},
		{"p", asked{"python", "==3.9", 1, true}, span.Span{From: "3.9"}, true, []decl.Decl{{Product: "python", Version: "==3.9", Allows: span.Span{From: "3.9"}, Source: decl.Source{File: "p", Line: 1}}}, nil},
		{"p", asked{"django", "", 1, false}, span.Span{}, false, nil, []decl.Unreadable{{Ecosystem: "pypi", Product: "django", Reason: "names no single version here, so what gets installed decides which one", Moving: true, Source: decl.Source{File: "p", Line: 1}}}},
		{"p", asked{"python", ">=3", 1, true}, span.Span{From: "3"}, false, nil, []decl.Unreadable{{Product: "python", Text: ">=3", Reason: "names no single version here, so whatever the host has decides which one", Moving: true, Source: decl.Source{File: "p", Line: 1}}}},
	} {
		if ds, us := placed(tt.path, tt.a, tt.allowed, tt.ok); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("placed(%q, %+v, %+v, %v) = %+v, %+v, want %+v, %+v", tt.path, tt.a, tt.allowed, tt.ok, ds, us, tt.ds, tt.us)
		}
	}
}

func TestRequirementsTxt(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want []entry
	}{
		{[]byte("# note\r\ndjango==4.2.1 \\\r\n    --hash=sha256:abc\r\n-r base.txt\r\nflask\r\n"), []entry{{"django==4.2.1", 2, false}, {"flask", 5, false}}},
		{nil, nil},
	} {
		if got := requirementsTxt(tt.data); !slices.Equal(got, tt.want) {
			t.Errorf("requirementsTxt(%q) = %+v, want %+v", tt.data, got, tt.want)
		}
	}
}

func TestRequirementOn(t *testing.T) {
	for _, tt := range []struct{ line, want string }{
		{" django==4.2.1 # note", "django==4.2.1"},
		{"django==4.2.1 --hash=sha256:abc", "django==4.2.1"},
		{"django==4.2.1 \\\r", "django==4.2.1"},
		{"django==4.2.1; python_version < \"3.9\"", "django==4.2.1; python_version < \"3.9\""},
		{"-r base.txt", ""},
		{"-e .", ""},
		{"--index-url https://example.com", ""},
		{"    --hash=sha256:abc \\", ""},
		{"# django==4.2.1", ""},
		{"\\", ""},
		{"", ""},
	} {
		if got := requirementOn(tt.line); got != tt.want {
			t.Errorf("requirementOn(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

// A dependency group may include another, as PEP 735 has it.
func TestPyproject(t *testing.T) {
	for _, tt := range []struct {
		data    []byte
		want    []entry
		skipped string
	}{
		{[]byte(`[project]
requires-python = ">=3.9"
dependencies = [
  "django==4.2.1",
]
[project.optional-dependencies]
x = ['flask==2.0']
[dependency-groups]
test = ["pytest==7"]
dev = [{include-group = "test"}, "black==23"]
`), []entry{{"python >=3.9", 2, true}, {"django==4.2.1", 4, false}, {"flask==2.0", 7, false}, {"black==23", 10, false}, {"pytest==7", 9, false}}, ""},
		{[]byte("[tool.black]\n"), nil, ""},
		{nil, nil, ""},
		{[]byte("[project]\nrequires-python = 3\n"), nil, "not the shape it is read for"},
		{[]byte("[dependency-groups]\ndev = \"pytest\"\n"), nil, "not the shape it is read for"},
		{[]byte("project\n"), nil, "not TOML"},
	} {
		if got, skipped := pyproject(tt.data); !slices.Equal(got, tt.want) || skipped != tt.skipped {
			t.Errorf("pyproject(%s) = %+v, %q, want %+v, %q", tt.data, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestWritten(t *testing.T) {
	for _, tt := range []struct {
		doc  tables
		data []byte
		want []entry
	}{
		{floored, []byte("dependencies = ['django==4.2.1']\nrequires-python = ' >=3.9 '\n"), []entry{{"python >=3.9", 2, true}, {"django==4.2.1", 1, false}}},
		{twice, []byte("'a==1',\n'a==1'\n"), []entry{{"a==1", 1, false}, {"a==1", 2, false}}},
		{nowhere, nil, []entry{{"a==1", 0, false}}},
		{ofPython, nil, []entry{{"python >=3.9", 0, true}}},
		{tables{}, []byte("requires-python"), nil},
	} {
		if got := written(tt.doc, tt.data); !slices.Equal(got, tt.want) {
			t.Errorf("written(%+v, %q) = %+v, want %+v", tt.doc, tt.data, got, tt.want)
		}
	}
}

func TestLists(t *testing.T) {
	for _, tt := range []struct {
		doc  tables
		want [][]string
	}{
		{extras, [][]string{{"a"}, {"d", "e"}, {"b"}, {"g"}, {"f"}}},
		{tables{}, [][]string{nil}},
	} {
		if got := lists(tt.doc); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("lists(%+v) = %q, want %q", tt.doc, got, tt.want)
		}
	}
}

func TestOwnIn(t *testing.T) {
	for _, tt := range []struct {
		group []any
		want  []string
	}{
		{[]any{"a", map[string]any{"include-group": "test"}, "b==1", int64(3), nil}, []string{"a", "b==1"}},
		{[]any{map[string]any{"include-group": "test"}}, nil},
		{nil, nil},
	} {
		if got := ownIn(tt.group); !slices.Equal(got, tt.want) {
			t.Errorf("ownIn(%v) = %q, want %q", tt.group, got, tt.want)
		}
	}
}

func TestLinesOf(t *testing.T) {
	for _, tt := range []struct {
		data  []byte
		texts []string
		want  []int
	}{
		{[]byte("'a', 'b'\n\n'b', 'a'\n'a'"), []string{"a", "b", "a", "a", "a", "b", "c"}, []int{1, 1, 3, 4, 0, 3, 0}},
		{[]byte("'ansible-lint',\n'ansible',\n'my-ansible'"), []string{"ansible", "ansible-lint", "my-ansible"}, []int{2, 1, 3}},
		{nil, []string{"a"}, []int{0}},
		{[]byte("a"), nil, nil},
	} {
		if got := linesOf(tt.data, tt.texts); !slices.Equal(got, tt.want) {
			t.Errorf("linesOf(%q, %q) = %v, want %v", tt.data, tt.texts, got, tt.want)
		}
	}
}

func TestLineBelow(t *testing.T) {
	for _, tt := range []struct {
		lines  []string
		text   string
		passed int
		want   int
	}{
		{[]string{"a", `"a"`, "'a'"}, "a", 0, 2},
		{[]string{"a", `"a"`, "'a'"}, "a", 2, 3},
		{[]string{"a", `"ab"`}, "a", 0, 1},
		{[]string{"a", `"ab"`}, "a", 1, 2},
		{[]string{"a"}, "a", 1, 0},
		{[]string{"a"}, "a", 5, 0},
		{[]string{"a"}, "a", -1, 1},
		{[]string{"a"}, "b", 0, 0},
		{nil, "a", 0, 0},
	} {
		if got := lineBelow(tt.lines, tt.text, tt.passed); got != tt.want {
			t.Errorf("lineBelow(%q, %q, %d) = %d, want %d", tt.lines, tt.text, tt.passed, got, tt.want)
		}
	}
}

// The error of a file that is not TOML with another around it.
var errWrapped = fmt.Errorf("pyproject.toml: %w", toml.ParseError{Message: "x"})

func TestTomlReason(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{toml.ParseError{Message: "x"}, "not TOML"},
		{errWrapped, "not TOML"},
		{errors.New("toml: incompatible types"), "not the shape it is read for"},
		{nil, "not the shape it is read for"},
	} {
		if got := tomlReason(tt.err); got != tt.want {
			t.Errorf("tomlReason(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}
