package pythonmanifest

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
)

func TestReadPoetry(t *testing.T) {
	for _, tt := range []struct {
		path    string
		data    []byte
		ds      []decl.Decl
		us      []decl.Unreadable
		skipped string
	}{
		{"p", []byte("[tool.poetry.dependencies]\npython = \"~3.9\"\ndjango = \"~4.2\"\nflask = \">=2\"\n"),
			[]decl.Decl{
				{Ecosystem: "pypi", Product: "django", Version: "~4.2", Allows: span.Span{From: "4.2", Below: "4.3"}, Source: decl.Source{File: "p", Line: 3}},
				{Product: "python", Version: "~3.9", Allows: span.Span{From: "3.9", Below: "3.10"}, Source: decl.Source{File: "p", Line: 2}},
			},
			[]decl.Unreadable{{Ecosystem: "pypi", Product: "flask", Text: ">=2", Reason: "names no single version here, so what gets installed decides which one", Moving: true, Source: decl.Source{File: "p", Line: 4}}}, ""},
		{"p", nil, nil, nil, ""},
		{"p", []byte("a\n"), nil, nil, "not TOML"},
	} {
		if ds, us, skipped := readPoetry(tt.path, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("readPoetry(%q, %q) = %+v, %+v, %q, want %+v, %+v, %q", tt.path, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestPoetry(t *testing.T) {
	for _, tt := range []struct {
		data    []byte
		want    []asked
		skipped string
	}{
		{[]byte("[tool.poetry.group.test.dependencies]\ndjango = \"^4\"\n[tool.poetry.dependencies]\npython = \"^3.9\"\ndjango = {git = \"https://example.com\"}\n[tool.poetry.dependencies.flask]\nversion = \"2\"\n"),
			[]asked{{"django", "", 5, false}, {"flask", "2", 0, false}, {"python", "^3.9", 4, true}, {"django", "^4", 2, false}}, ""},
		{nil, nil, ""},
		{[]byte("a\n"), nil, "not TOML"},
	} {
		if got, skipped := poetry(tt.data); !slices.Equal(got, tt.want) || skipped != tt.skipped {
			t.Errorf("poetry(%q) = %+v, %q, want %+v, %q", tt.data, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestPoetryTables(t *testing.T) {
	for _, tt := range []struct {
		data    []byte
		want    []poetryTable
		skipped string
	}{
		{[]byte("[tool.poetry.group.test.dependencies]\na = \"1\"\n[tool.poetry.group.dev.dependencies]\nb = \"2\"\n[tool.poetry.dependencies]\nc = \"3\"\n"),
			[]poetryTable{
				{"tool.poetry.dependencies", map[string]string{"c": "3"}},
				{"tool.poetry.group.dev.dependencies", map[string]string{"b": "2"}},
				{"tool.poetry.group.test.dependencies", map[string]string{"a": "1"}},
			}, ""},
		{nil, []poetryTable{{"tool.poetry.dependencies", map[string]string{}}}, ""},
		{[]byte("tool = 3\n"), nil, "not the shape it is read for"},
		{[]byte("tool\n"), nil, "not TOML"},
	} {
		if got, skipped := poetryTables(tt.data); !reflect.DeepEqual(got, tt.want) || skipped != tt.skipped {
			t.Errorf("poetryTables(%q) = %+v, %q, want %+v, %q", tt.data, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestConstraints(t *testing.T) {
	for _, tt := range []struct {
		deps map[string]any
		want map[string]string
	}{
		{map[string]any{"a": "^1", "b": map[string]any{"version": "2"}, "c": nil}, map[string]string{"a": "^1", "b": "2", "c": ""}},
		{nil, map[string]string{}},
	} {
		if got := constraints(tt.deps); !maps.Equal(got, tt.want) {
			t.Errorf("constraints(%v) = %q, want %q", tt.deps, got, tt.want)
		}
	}
}

func TestConstraint(t *testing.T) {
	for _, tt := range []struct {
		value any
		want  string
	}{
		{"^1.0", "^1.0"},
		{map[string]any{"version": "^1.0", "optional": true}, "^1.0"},
		{map[string]any{"git": "https://example.com", "rev": "1.0"}, ""},
		{map[string]any{"version": int64(1)}, ""},
		{[]map[string]any{{"version": "^1.0"}, {"version": "^2.0"}}, ""},
		{[]any{"^1.0"}, ""},
		{int64(1), ""},
		{nil, ""},
	} {
		if got := constraint(tt.value); got != tt.want {
			t.Errorf("constraint(%v) = %q, want %q", tt.value, got, tt.want)
		}
	}
}

func TestPoetryLines(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want map[string]int
	}{
		{[]byte("top = 1\n[a.b] # note\r\nx = \"1=2\"\r\n  \"y\"=2\n'z' = 3\n# note\n= 4\n\n[c]\nx = 5\n"), map[string]int{".top": 1, "a.b.x": 3, "a.b.y": 4, "a.b.z": 5, "c.x": 10}},
		{nil, map[string]int{}},
	} {
		if got := poetryLines(tt.data); !maps.Equal(got, tt.want) {
			t.Errorf("poetryLines(%q) = %v, want %v", tt.data, got, tt.want)
		}
	}
}

// The ranges are those the documentation of Poetry gives for each form.
func TestPoetryAllows(t *testing.T) {
	for _, tt := range []struct {
		constraint string
		want       span.Span
		ok         bool
	}{
		{"^1.2.3", span.Span{From: "1.2.3", Below: "2"}, true},
		{"^0.2.3", span.Span{From: "0.2.3", Below: "0.3"}, true},
		{"~1.2.3", span.Span{From: "1.2.3", Below: "1.3"}, true},
		{"~1", span.Span{From: "1", Below: "2"}, true},
		{"1.2.*", span.Span{From: "1.2", Below: "1.3"}, true},
		{">=3.9, <3.13", span.Span{From: "3.9", Below: "3.13"}, true},
		{">= 3.9 < 3.13", span.Span{From: "3.9", Below: "3.13"}, true},
		{">=3.9,<3.13,!=3.10", span.Span{From: "3.9", Below: "3.13"}, true},
		{">=3.9", span.Span{}, false},
		{"!=3.9", span.Span{}, false},
		{"^2.7 || ^3.9", span.Span{}, false},
		{"^2.7@beta", span.Span{}, false},
		{"^2.7,x", span.Span{}, false},
		{"*", span.Span{}, false},
		{",", span.Span{}, false},
		{"", span.Span{}, false},
	} {
		if got, ok := poetryAllows(tt.constraint); got != tt.want || ok != tt.ok {
			t.Errorf("poetryAllows(%q) = %+v, %v, want %+v, %v", tt.constraint, got, ok, tt.want, tt.ok)
		}
	}
}

func TestClauses(t *testing.T) {
	for _, tt := range []struct {
		constraint string
		want       []string
	}{
		{">= 3.9,<  3.13 != 3.10", []string{">=3.9", "<3.13", "!=3.10"}},
		{"~=\t3.9", []string{"~=3.9"}},
		{"3.9", []string{"3.9"}},
		{" , ", nil},
		{"", nil},
	} {
		if got := clauses(tt.constraint); !slices.Equal(got, tt.want) {
			t.Errorf("clauses(%q) = %q, want %q", tt.constraint, got, tt.want)
		}
	}
}

func TestNarrow(t *testing.T) {
	for _, tt := range []struct {
		s      span.Span
		clause string
		want   span.Span
		ok     bool
	}{
		{span.Span{}, "^1.2", span.Span{From: "1.2", Below: "2"}, true},
		{span.Span{}, "~1.2", span.Span{From: "1.2", Below: "1.3"}, true},
		{span.Span{}, "~=1.2.3", span.Span{From: "1.2.3", Below: "1.3"}, true},
		{span.Span{}, "~=1.2", span.Span{From: "1.2", Below: "2"}, true},
		{span.Span{}, "1.2.*", span.Span{From: "1.2", Below: "1.3"}, true},
		{span.Span{}, "==1.2.*", span.Span{From: "1.2", Below: "1.3"}, true},
		{span.Span{}, "1.2", span.Span{From: "1.2.0", Below: "1.2.1"}, true},
		{span.Span{}, "==1.2.3", span.Span{From: "1.2.3", Below: "1.2.4"}, true},
		{span.Span{}, "<=1.2", span.Span{Below: "1.2.1"}, true},
		{span.Span{}, ">=1.2", span.Span{From: "1.2"}, true},
		{span.Span{From: "1.2"}, "<2", span.Span{From: "1.2", Below: "2"}, true},
		{span.Span{From: "1", Below: "1.5"}, "^1.2", span.Span{From: "1.2", Below: "1.5"}, true},
		{span.Span{From: "1", Below: "2"}, "!=1.5", span.Span{From: "1", Below: "2"}, true},
		{span.Span{}, "!=x", span.Span{}, false},
		{span.Span{}, ">=1.2.*", span.Span{}, false},
		{span.Span{}, "^x", span.Span{}, false},
		{span.Span{}, "*", span.Span{}, false},
		{span.Span{}, "", span.Span{}, false},
	} {
		if got, ok := narrow(tt.s, tt.clause); got != tt.want || ok != tt.ok {
			t.Errorf("narrow(%+v, %q) = %+v, %v, want %+v, %v", tt.s, tt.clause, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPoetrySplit(t *testing.T) {
	for _, tt := range []struct{ field, op, v string }{
		{"==1", "==", "1"}, {"!=1", "!=", "1"}, {">=1", ">=", "1"}, {"<=1", "<=", "1"}, {"~=1", "~=", "1"},
		{"^1", "^", "1"}, {"~1", "~", "1"}, {">1", ">", "1"}, {"<1", "<", "1"}, {"1", "", "1"}, {"=1", "", "=1"}, {"^", "^", ""}, {"", "", ""},
	} {
		if op, v := poetrySplit(tt.field); op != tt.op || v != tt.v {
			t.Errorf("poetrySplit(%q) = %q, %q, want %q, %q", tt.field, op, v, tt.op, tt.v)
		}
	}
}
