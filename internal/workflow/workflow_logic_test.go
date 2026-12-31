package workflow

import (
	"reflect"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/yamlfile"
)

// The actions the rows below are about.
var (
	node   = setups["actions/setup-node"]
	pythn  = setups["actions/setup-python"]
	golang = setups["actions/setup-go"]
	dotnet = setups["actions/setup-dotnet"]
	java   = setups["actions/setup-java"]
	rubies = setups["ruby/setup-ruby"]
	php    = setups["shivammathur/setup-php"]
)

// A matrix with two versions under v and an image that is left out under i,
// and the variables of an env: block.
var (
	versionsOf = matrix{
		"v": {{Kind: yamlfile.Text, Line: 5, Text: "18"}, {Kind: yamlfile.Text, Line: 6, Text: "20"}},
		"o": {{Kind: yamlfile.Text, Line: 7, Text: "macos-13"}, {Kind: yamlfile.Text, Line: 8, Text: "${{ matrix.o }}"}},
		"i": {{Kind: yamlfile.Text, Line: 9, Text: ""}, {Kind: yamlfile.Text, Line: 10, Text: "node:18"}, {Kind: yamlfile.Text, Line: 11, Text: "${{ matrix.i }}"}},
		"e": nil,
	}
	variables = env{"node_version": {Key: "node_version", Kind: yamlfile.Text, Line: 2, Text: "20"}}
)

// An expression that is as long as is shown, and one more.
var (
	shown = strings.Repeat("é", 60)
	cut   = strings.Repeat("é", 61)
)

func TestImplementation(t *testing.T) {
	for _, tt := range []struct {
		s                                  syntax
		product, text, of, version, reason string
	}{
		{pythn.syntax, "python", "pypy3.10", "pypy", "3.10", ""},
		{pythn.syntax, "python", "3.12", "python", "3.12", ""},
		{rubies.syntax, "ruby", "jruby-9.4", "jruby", "9.4", ""},
		{rubies.syntax, "ruby", "head", "ruby", "head", "names a development build, not a version"},
		{node.syntax, "node", "jruby-9.4", "node", "jruby-9.4", ""},
		{syntax{}, "", "", "", "", ""},
	} {
		if of, version, reason := tt.s.implementation(tt.product, tt.text); of != tt.of || version != tt.version || reason != tt.reason {
			t.Errorf("%+v.implementation(%q, %q) = %q, %q, %q, want %q, %q, %q", tt.s, tt.product, tt.text, of, version, reason, tt.of, tt.version, tt.reason)
		}
	}
}

func TestAdmits(t *testing.T) {
	for _, tt := range []struct {
		s    syntax
		text string
		want span.Span
		ok   bool
	}{
		{syntax{Range: npmRange}, "^20.1", span.Span{From: "20.1", Below: "21"}, true},
		{syntax{Range: npmRange}, "~3.13.0-0", span.Span{From: "3.13.0", Below: "3.14"}, true},
		{syntax{Range: npmRange}, ">=20", span.Span{}, false},
		{syntax{Range: npmRange}, "18 || 20", span.Span{}, false},
		{syntax{Range: unreadRange}, "^20.1", span.Span{}, false},
		{syntax{}, "^20.1", span.Span{}, false},
	} {
		if got, ok := tt.s.admits(tt.text); got != tt.want || ok != tt.ok {
			t.Errorf("%+v.admits(%q) = %+v, %v, want %+v, %v", tt.s, tt.text, got, ok, tt.want, tt.ok)
		}
	}
}

// The labels are ones GitHub documents, and ones it does not.
func TestImageOf(t *testing.T) {
	for _, tt := range []struct{ label, want string }{
		{"macos-15-xlarge", "macos-15"},
		{"macos-15-large", "macos-15"},
		{"macos-15-intel", "macos-15"},
		{"macos-latest-large", "macos-latest"},
		{"xcode-26-xlarge", "xcode-26"},
		{"xcode-26-large", "xcode-26-large"},
		{"ubuntu-24.04-large", "ubuntu-24.04-large"},
		{"macos-15", "macos-15"},
		{"", ""},
	} {
		if got := imageOf(tt.label); got != tt.want {
			t.Errorf("imageOf(%q) = %q, want %q", tt.label, got, tt.want)
		}
	}
}

func TestHosted(t *testing.T) {
	for _, tt := range []struct {
		label string
		want  bool
	}{
		{"ubuntu-24.04", true}, {"ubuntu-latest", true}, {"macos-15", true}, {"windows-2022", true}, {"xcode-26", true}, {"windows-11-arm", true},
		{"ubuntu-slim", false}, {"ubuntu-x64-small", false}, {"ubuntu-", false}, {"ubuntu", false}, {"ubuntu-/", false}, {"ubuntu-:", false},
		{"self-hosted", false}, {"Ubuntu-24.04", false}, {"", false},
	} {
		if got := hosted(tt.label); got != tt.want {
			t.Errorf("hosted(%q) = %v, want %v", tt.label, got, tt.want)
		}
	}
}

func TestCatalogLabel(t *testing.T) {
	for _, tt := range []struct{ label, want string }{
		{"ubuntu-24.04-arm", "ubuntu-24.04-arm64"}, {"windows-11-arm", "windows-11-arm64"}, {"ubuntu-24.04", "ubuntu-24.04"}, {"", ""},
	} {
		if got := catalogLabel(tt.label); got != tt.want {
			t.Errorf("catalogLabel(%q) = %q, want %q", tt.label, got, tt.want)
		}
	}
}

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		path string
		want bool
	}{
		{".github/workflows/ci.yml", true},
		{".github/workflows/ci.yaml", true},
		{".github/workflows/ci.json", false},
		{"a/.github/workflows/ci.yml", false},
		{".github/ci.yml", false},
		{"", false},
	} {
		if got := Matches(tt.path); got != tt.want {
			t.Errorf("Matches(%q) = %v, want %v", tt.path, got, tt.want)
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
		{".github/workflows/ci.yml", []byte(`env:
  GO: "1.21"
jobs:
  test:
    runs-on: ${{ matrix.os }}
    strategy:
      matrix:
        os: [macos-13, ubuntu-latest]
        node: [18]
    container: node:20-buster
    services:
      db:
        image: postgres:12
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with:
          node-version: ${{ matrix.node }}
      - uses: actions/setup-node@v4
        with:
          node-version: ${{ matrix.node }}
      - uses: actions/setup-go@v5
        with:
          go-version: ${{ env.GO }}
`), []decl.Decl{
			{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{File: ".github/workflows/ci.yml", Line: 8}},
			{Product: "node", Version: "20", Source: decl.Source{File: ".github/workflows/ci.yml", Line: 10}},
			{Version: "buster", Source: decl.Source{File: ".github/workflows/ci.yml", Line: 10}},
			{Product: "postgres", Version: "12", Source: decl.Source{File: ".github/workflows/ci.yml", Line: 13}},
			{Product: "node", Version: "18", Source: decl.Source{File: ".github/workflows/ci.yml", Line: 9}},
			{Product: "go", Version: "1.21", Source: decl.Source{File: ".github/workflows/ci.yml", Line: 2}},
		}, []decl.Unreadable{{Text: "ubuntu-latest", Reason: "names latest, not a version", Moving: true, Source: decl.Source{File: ".github/workflows/ci.yml", Line: 8}}}, ""},
		{"f", []byte("on: push\n"), nil, nil, ""},
		{"f", nil, nil, nil, ""},
		{"f", []byte("jobs: [\n"), nil, nil, "not YAML"},
	} {
		if ds, us, skipped := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %s) = %+v, %+v, %q, want %+v, %+v, %q", tt.file, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestDeclared(t *testing.T) {
	for _, tt := range []struct {
		e                yamlfile.Entry
		product, version string
		want             found
	}{
		{yamlfile.Entry{Line: 3}, "node", "20", found{ds: []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{Line: 3}}}}},
	} {
		if got := declared(tt.e, tt.product, tt.version); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("declared(%+v, %q, %q) = %+v, want %+v", tt.e, tt.product, tt.version, got, tt.want)
		}
	}
}

func TestUnread(t *testing.T) {
	for _, tt := range []struct {
		e                     yamlfile.Entry
		product, text, reason string
		moving                bool
		want                  found
	}{
		{yamlfile.Entry{Line: 3}, "node", "x", "r", true, found{us: []decl.Unreadable{{Product: "node", Text: "x", Reason: "r", Moving: true, Source: decl.Source{Line: 3}}}}},
	} {
		if got := unread(tt.e, tt.product, tt.text, tt.reason, tt.moving); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("unread(%+v, %q, %q, %q, %v) = %+v, want %+v", tt.e, tt.product, tt.text, tt.reason, tt.moving, got, tt.want)
		}
	}
}

func TestJoin(t *testing.T) {
	for _, tt := range []struct {
		parts []found
		want  found
	}{
		{[]found{{ds: []decl.Decl{{Version: "1"}}}, {us: []decl.Unreadable{{Text: "a"}}}, {ds: []decl.Decl{{Version: "2"}}, us: []decl.Unreadable{{Text: "b"}}}},
			found{[]decl.Decl{{Version: "1"}, {Version: "2"}}, []decl.Unreadable{{Text: "a"}, {Text: "b"}}}},
		{nil, found{}},
	} {
		if got := join(tt.parts...); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("join(%+v) = %+v, want %+v", tt.parts, got, tt.want)
		}
	}
}

func TestIn(t *testing.T) {
	for _, tt := range []struct {
		f    found
		file string
		want found
	}{
		{found{[]decl.Decl{{Version: "1", Source: decl.Source{Line: 1}}, {Version: "1", Source: decl.Source{Line: 2}}, {Version: "1", Source: decl.Source{Line: 1}}}, []decl.Unreadable{{Text: "a"}, {Text: "b"}, {Text: "a"}}}, "f",
			found{[]decl.Decl{{Version: "1", Source: decl.Source{File: "f", Line: 1}}, {Version: "1", Source: decl.Source{File: "f", Line: 2}}}, []decl.Unreadable{{Text: "a", Source: decl.Source{File: "f"}}, {Text: "b", Source: decl.Source{File: "f"}}}}},
		{found{}, "f", found{}},
	} {
		if got := tt.f.in(tt.file); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.in(%q) = %+v, want %+v", tt.f, tt.file, got, tt.want)
		}
	}
}

func TestDocument(t *testing.T) {
	for _, tt := range []struct {
		root []yamlfile.Entry
		want found
	}{
		{[]yamlfile.Entry{
			{Key: "env", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "v", Kind: yamlfile.Text, Line: 1, Text: "20"}}},
			{Key: "jobs", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{
				{Key: "a", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "runs-on", Kind: yamlfile.Text, Line: 3, Text: "macos-13"}}},
				{Key: "b", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "steps", Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{
					{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v4"},
					{Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "node-version", Kind: yamlfile.Text, Line: 5, Text: "${{ env.V }}"}}},
				}}}}}},
			}},
		}, found{ds: []decl.Decl{{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 3}}, {Product: "node", Version: "20", Source: decl.Source{Line: 1}}}}},
		{[]yamlfile.Entry{{Key: "jobs", Kind: yamlfile.List}}, found{}},
		{[]yamlfile.Entry{{Key: "on"}}, found{}},
		{nil, found{}},
	} {
		if got := document(tt.root); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("document(%+v) = %+v, want %+v", tt.root, got, tt.want)
		}
	}
}

func TestJob(t *testing.T) {
	for _, tt := range []struct {
		e        yamlfile.Entry
		workflow env
		want     found
	}{
		{yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{
			{Key: "steps", Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{
				{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v4"},
				{Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "node-version", Kind: yamlfile.Text, Line: 9, Text: "${{ env.NODE_VERSION }}"}}},
			}}}},
			{Key: "services", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "db", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.Text, Line: 8, Text: "postgres:12"}}}}},
			{Key: "container", Kind: yamlfile.Text, Line: 7, Text: "node:18"},
			{Key: "runs-on", Kind: yamlfile.Text, Line: 6, Text: "${{ matrix.os }}"},
			{Key: "strategy", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "matrix", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "os", Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Text, Line: 5, Text: "macos-13"}}}}}}},
		}}, variables, found{ds: []decl.Decl{
			{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 5}},
			{Product: "node", Version: "18", Source: decl.Source{Line: 7}},
			{Product: "postgres", Version: "12", Source: decl.Source{Line: 8}},
			{Product: "node", Version: "20", Source: decl.Source{Line: 2}},
		}}},
		{yamlfile.Entry{Kind: yamlfile.Mapping}, nil, found{}},
		{yamlfile.Entry{Kind: yamlfile.Text, Text: "x"}, nil, found{}},
		{yamlfile.Entry{}, nil, found{}},
	} {
		if got := job(tt.e, tt.workflow); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("job(%+v, %+v) = %+v, want %+v", tt.e, tt.workflow, got, tt.want)
		}
	}
}

func TestMatrixOf(t *testing.T) {
	for _, tt := range []struct {
		job  []yamlfile.Entry
		want matrix
	}{
		{[]yamlfile.Entry{{Key: "strategy", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "matrix", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "v", Kind: yamlfile.List, Under: []yamlfile.Entry{{Text: "1"}}}}}}}}, matrix{"v": {{Text: "1"}}}},
		{[]yamlfile.Entry{{Key: "strategy", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "matrix", Kind: yamlfile.Text, Text: "${{ fromJSON(x) }}"}}}}, nil},
		{[]yamlfile.Entry{{Key: "strategy", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "fail-fast"}}}}, nil},
		{[]yamlfile.Entry{{Key: "strategy", Kind: yamlfile.Text, Text: "x"}}, nil},
		{[]yamlfile.Entry{{Key: "matrix", Kind: yamlfile.Mapping}}, nil},
		{nil, nil},
	} {
		if got := matrixOf(tt.job); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("matrixOf(%+v) = %+v, want %+v", tt.job, got, tt.want)
		}
	}
}

func TestListed(t *testing.T) {
	for _, tt := range []struct {
		keys []yamlfile.Entry
		want matrix
	}{
		{[]yamlfile.Entry{
			{Key: "include", Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "v", Text: "3"}, {Key: "w", Text: "4"}}}}},
			{Key: "v", Kind: yamlfile.List, Under: []yamlfile.Entry{{Text: "1"}, {Text: "2"}}},
			{Key: "exclude", Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "v", Text: "1"}}}}},
			{Key: "empty", Kind: yamlfile.List},
			{Key: "x", Kind: yamlfile.Text, Text: "${{ fromJSON(x) }}"},
		}, matrix{"v": {{Key: "v", Text: "3"}, {Text: "1"}, {Text: "2"}}, "w": {{Key: "w", Text: "4"}}, "empty": nil}},
		{nil, matrix{}},
	} {
		if got := listed(tt.keys); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("listed(%+v) = %+v, want %+v", tt.keys, got, tt.want)
		}
	}
}

func TestPairs(t *testing.T) {
	for _, tt := range []struct{ combinations, want []yamlfile.Entry }{
		{[]yamlfile.Entry{{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "a"}, {Key: "b"}}}, {Kind: yamlfile.Text, Text: "x"}, {Kind: yamlfile.List, Under: []yamlfile.Entry{{Text: "y"}}}, {Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "a"}}}},
			[]yamlfile.Entry{{Key: "a"}, {Key: "b"}, {Key: "a"}}},
		{nil, nil},
	} {
		if got := pairs(tt.combinations); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("pairs(%+v) = %+v, want %+v", tt.combinations, got, tt.want)
		}
	}
}

func TestLookupMatrix(t *testing.T) {
	for _, tt := range []struct {
		m             matrix
		text          string
		want          []yamlfile.Entry
		named, listed bool
	}{
		{matrix{"node-version": {{Text: "1"}}}, "${{ matrix.Node-Version }}", []yamlfile.Entry{{Text: "1"}}, true, true},
		{matrix{"v": {{Text: "1"}}}, "${{matrix.v}}", []yamlfile.Entry{{Text: "1"}}, true, true},
		{matrix{"v": nil}, "${{ matrix.v }}", nil, true, true},
		{matrix{"v": nil}, "${{ matrix.w }}", nil, true, false},
		{nil, "${{ matrix.v }}", nil, true, false},
		{matrix{"v": nil}, "a-${{ matrix.v }}", nil, false, false},
		{matrix{"v": nil}, "${{ matrix.v || 1 }}", nil, false, false},
		{matrix{"v": nil}, "${{ matrix.v.x }}", nil, false, false},
		{matrix{"v": nil}, "v", nil, false, false},
		{nil, "", nil, false, false},
	} {
		if got, named, listed := tt.m.lookup(tt.text); !reflect.DeepEqual(got, tt.want) || named != tt.named || listed != tt.listed {
			t.Errorf("%+v.lookup(%q) = %+v, %v, %v, want %+v, %v, %v", tt.m, tt.text, got, named, listed, tt.want, tt.named, tt.listed)
		}
	}
}

func TestWith(t *testing.T) {
	for _, tt := range []struct {
		e     env
		scope []yamlfile.Entry
		want  env
	}{
		{env{"a": {Key: "a", Text: "1"}, "b": {Key: "b", Text: "2"}}, []yamlfile.Entry{{Key: "env", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "b", Text: "3"}, {Key: "c", Text: "4"}}}},
			env{"a": {Key: "a", Text: "1"}, "b": {Key: "b", Text: "3"}, "c": {Key: "c", Text: "4"}}},
		{env{"a": {Key: "a"}}, []yamlfile.Entry{{Key: "steps"}}, env{"a": {Key: "a"}}},
		{env{"a": {Key: "a"}}, []yamlfile.Entry{{Key: "env", Kind: yamlfile.Text, Text: "${{ fromJSON(x) }}"}}, env{}},
		{nil, nil, nil},
	} {
		if got := tt.e.with(tt.scope); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.with(%+v) = %+v, want %+v", tt.e, tt.scope, got, tt.want)
		}
	}
}

func TestLookupEnv(t *testing.T) {
	for _, tt := range []struct {
		e             env
		text          string
		want          []yamlfile.Entry
		named, listed bool
	}{
		{variables, "${{ env.NODE_VERSION }}", []yamlfile.Entry{{Key: "node_version", Kind: yamlfile.Text, Line: 2, Text: "20"}}, true, true},
		{variables, "${{env.X}}", nil, true, false},
		{nil, "${{ env.NODE_VERSION }}", nil, true, false},
		{variables, "${{ env.NODE_VERSION }}.1", nil, false, false},
		{variables, "${{ matrix.node_version }}", nil, false, false},
		{variables, "", nil, false, false},
	} {
		if got, named, listed := tt.e.lookup(tt.text); !reflect.DeepEqual(got, tt.want) || named != tt.named || listed != tt.listed {
			t.Errorf("%+v.lookup(%q) = %+v, %v, %v, want %+v, %v, %v", tt.e, tt.text, got, named, listed, tt.want, tt.named, tt.listed)
		}
	}
}

func TestRunsOn(t *testing.T) {
	for _, tt := range []struct {
		e    yamlfile.Entry
		m    matrix
		want found
	}{
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "macos-13"}, nil, found{ds: []decl.Decl{{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "group", Kind: yamlfile.Text, Text: "ubuntu-20.04"}, {Key: "labels", Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Text, Line: 2, Text: "ubuntu-22.04"}}}}}, nil,
			found{ds: []decl.Decl{{Product: "github-actions-runner-images", Version: "ubuntu-22.04", Source: decl.Source{Line: 2}}}}},
		{yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "group", Kind: yamlfile.Text, Text: "ubuntu-20.04"}}}, nil, found{}},
		{yamlfile.Entry{Kind: yamlfile.Text, Text: "${{ matrix.o }}"}, matrix{"o": {{Kind: yamlfile.Text, Line: 7, Text: "macos-13"}}}, found{ds: []decl.Decl{{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 7}}}}},
		{yamlfile.Entry{}, nil, found{}},
	} {
		if got := runsOn(tt.e, tt.m); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("runsOn(%+v, %+v) = %+v, want %+v", tt.e, tt.m, got, tt.want)
		}
	}
}

func TestLabels(t *testing.T) {
	for _, tt := range []struct {
		e    yamlfile.Entry
		m    matrix
		want found
	}{
		{yamlfile.Entry{Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Text, Text: "self-hosted"}, {Kind: yamlfile.Text, Line: 1, Text: "macos-13"}, {Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Text, Text: "macos-14"}}}, {Kind: yamlfile.Text, Line: 2, Text: "ubuntu-latest"}}}, nil,
			found{[]decl.Decl{{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 1}}}, []decl.Unreadable{{Text: "ubuntu-latest", Reason: "names latest, not a version", Moving: true, Source: decl.Source{Line: 2}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "macos-13"}, nil, found{ds: []decl.Decl{{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.List}, nil, found{}},
		{yamlfile.Entry{}, nil, found{}},
	} {
		if got := labels(tt.e, tt.m); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("labels(%+v, %+v) = %+v, want %+v", tt.e, tt.m, got, tt.want)
		}
	}
}

func TestLabel(t *testing.T) {
	for _, tt := range []struct {
		e    yamlfile.Entry
		m    matrix
		want found
	}{
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "windows-11-arm"}, nil, found{ds: []decl.Decl{{Product: "github-actions-runner-images", Version: "windows-11-arm64", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "macos-15-xlarge"}, nil, found{ds: []decl.Decl{{Product: "github-actions-runner-images", Version: "macos-15", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "macos-latest-large"}, nil, found{us: []decl.Unreadable{{Text: "macos-latest-large", Reason: "names latest, not a version", Moving: true, Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Text: "self-hosted"}, nil, found{}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ matrix.o }}"}, versionsOf, found{
			[]decl.Decl{{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 7}}},
			[]decl.Unreadable{{Text: "${{ matrix.o }}", Reason: "takes its runner from an expression", Source: decl.Source{Line: 8}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Text: "${{ matrix.e }}"}, versionsOf, found{}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ matrix.none }}"}, versionsOf, found{us: []decl.Unreadable{{Text: "${{ matrix.none }}", Reason: "takes its runner from an expression", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ a &&\n  b }}"}, nil, found{us: []decl.Unreadable{{Text: "${{ a && b }}", Reason: "takes its runner from an expression", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.List}, nil, found{}},
		{yamlfile.Entry{}, nil, found{}},
	} {
		if got := label(tt.e, tt.m); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("label(%+v, %+v) = %+v, want %+v", tt.e, tt.m, got, tt.want)
		}
	}
}

func TestServices(t *testing.T) {
	for _, tt := range []struct {
		e    yamlfile.Entry
		m    matrix
		want found
	}{
		{yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{
			{Key: "db", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.Text, Line: 1, Text: "postgres:12"}}},
			{Key: "cache", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "image", Kind: yamlfile.Text, Line: 2, Text: "${{ matrix.i }}"}}},
		}}, matrix{"i": {{Kind: yamlfile.Text, Line: 3, Text: "redis:6"}}}, found{ds: []decl.Decl{{Product: "postgres", Version: "12", Source: decl.Source{Line: 1}}, {Product: "redis", Version: "6", Source: decl.Source{Line: 3}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Text: "x"}, nil, found{}},
		{yamlfile.Entry{}, nil, found{}},
	} {
		if got := services(tt.e, tt.m); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("services(%+v, %+v) = %+v, want %+v", tt.e, tt.m, got, tt.want)
		}
	}
}

func TestContainer(t *testing.T) {
	for _, tt := range []struct {
		e    yamlfile.Entry
		m    matrix
		want found
	}{
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "node:20"}, nil, found{ds: []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "options"}, {Key: "image", Kind: yamlfile.Text, Line: 2, Text: "node:20"}}}, nil, found{ds: []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{Line: 2}}}}},
		{yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "options"}}}, nil, found{}},
		{yamlfile.Entry{}, nil, found{}},
	} {
		if got := container(tt.e, tt.m); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("container(%+v, %+v) = %+v, want %+v", tt.e, tt.m, got, tt.want)
		}
	}
}

func TestReference(t *testing.T) {
	for _, tt := range []struct {
		e    yamlfile.Entry
		m    matrix
		want found
	}{
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "node:20-alpine3.19"}, nil, found{ds: []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{Line: 1}}, {Product: "alpine", Version: "3.19", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "node:latest"}, nil, found{us: []decl.Unreadable{{Product: "node", Text: "latest", Reason: "names latest, not a version", Moving: true, Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ matrix.i }}"}, versionsOf, found{
			[]decl.Decl{{Product: "node", Version: "18", Source: decl.Source{Line: 10}}},
			[]decl.Unreadable{{Text: "${{ matrix.i }}", Reason: "takes its image from an expression", Source: decl.Source{Line: 11}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ matrix.none }}"}, versionsOf, found{us: []decl.Unreadable{{Text: "${{ matrix.none }}", Reason: "takes its image from an expression", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Text: "scratch"}, nil, found{}},
		{yamlfile.Entry{Kind: yamlfile.Text}, nil, found{}},
		{yamlfile.Entry{Kind: yamlfile.List}, nil, found{}},
		{yamlfile.Entry{}, nil, found{}},
	} {
		if got := reference(tt.e, tt.m); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("reference(%+v, %+v) = %+v, want %+v", tt.e, tt.m, got, tt.want)
		}
	}
}

func TestSteps(t *testing.T) {
	for _, tt := range []struct {
		e    yamlfile.Entry
		m    matrix
		vars env
		want found
	}{
		{yamlfile.Entry{Kind: yamlfile.List, Under: []yamlfile.Entry{
			{Kind: yamlfile.Text, Text: "x"},
			{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{
				{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v4"},
				{Key: "env", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "node_version", Kind: yamlfile.Text, Line: 5, Text: "18"}}},
				{Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "node-version", Kind: yamlfile.Text, Text: "${{ env.NODE_VERSION }}"}}},
			}},
			{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{
				{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v4"},
				{Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "node-version", Kind: yamlfile.Text, Text: "${{ env.NODE_VERSION }}"}}},
			}},
		}}, nil, variables, found{ds: []decl.Decl{{Product: "node", Version: "18", Source: decl.Source{Line: 5}}, {Product: "node", Version: "20", Source: decl.Source{Line: 2}}}}},
		{yamlfile.Entry{Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "parallel", Kind: yamlfile.List, Under: []yamlfile.Entry{{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v7"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "node-version", Kind: yamlfile.Text, Line: 7, Text: "18"}}}}}}}}}}}, nil, nil, found{ds: []decl.Decl{{Product: "node", Version: "18", Source: decl.Source{Line: 7}}}}},
		{yamlfile.Entry{Kind: yamlfile.Mapping}, nil, nil, found{}},
		{yamlfile.Entry{}, nil, nil, found{}},
	} {
		if got := steps(tt.e, tt.m, tt.vars); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("steps(%+v, %+v, %+v) = %+v, want %+v", tt.e, tt.m, tt.vars, got, tt.want)
		}
	}
}

// A step, a group of two of them, a group of that group, and a group that
// holds no steps.
var (
	firstStep      = yamlfile.Entry{Line: 1, Kind: yamlfile.Mapping}
	secondStep     = yamlfile.Entry{Line: 2, Kind: yamlfile.Mapping}
	parallelSteps  = yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "parallel", Kind: yamlfile.List, Under: []yamlfile.Entry{firstStep, secondStep}}}}
	nestedParallel = yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "parallel", Kind: yamlfile.List, Under: []yamlfile.Entry{parallelSteps}}}}
	parallelText   = yamlfile.Entry{Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "parallel", Kind: yamlfile.Text, Text: "x"}}}
)

func TestUngrouped(t *testing.T) {
	for _, tt := range []struct{ items, want []yamlfile.Entry }{
		{[]yamlfile.Entry{firstStep, {Kind: yamlfile.Text, Text: "x"}}, []yamlfile.Entry{firstStep, {Kind: yamlfile.Text, Text: "x"}}},
		{[]yamlfile.Entry{parallelSteps, firstStep}, []yamlfile.Entry{parallelSteps, firstStep, secondStep, firstStep}},
		{[]yamlfile.Entry{nestedParallel}, []yamlfile.Entry{nestedParallel, parallelSteps}},
		{[]yamlfile.Entry{parallelText}, []yamlfile.Entry{parallelText}},
		{nil, nil},
	} {
		if got := ungrouped(tt.items); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ungrouped(%+v) = %+v, want %+v", tt.items, got, tt.want)
		}
	}
}

func TestStep(t *testing.T) {
	for _, tt := range []struct {
		entries []yamlfile.Entry
		m       matrix
		vars    env
		want    found
	}{
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v4"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "cache", Kind: yamlfile.Text, Text: "npm"}, {Key: "node-version", Kind: yamlfile.Text, Text: "${{ matrix.v }}"}}}}, versionsOf, nil,
			found{ds: []decl.Decl{{Product: "node", Version: "18", Source: decl.Source{Line: 5}}, {Product: "node", Version: "20", Source: decl.Source{Line: 6}}}}},
		// The channel says which line latest is the newest of, and nothing
		// where a version is asked for.
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-dotnet@v5"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "dotnet-version", Kind: yamlfile.Text, Line: 1, Text: "latest"}, {Key: "dotnet-channel", Kind: yamlfile.Text, Line: 2, Text: "6.0"}}}}, nil, nil,
			found{[]decl.Decl{{Product: "dotnet", Version: "6.0", Source: decl.Source{Line: 2}}}, []decl.Unreadable{{Product: "dotnet", Text: "latest", Reason: "names a moving target, not a version", Moving: true, Source: decl.Source{Line: 1}}}}},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-dotnet@v5"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "dotnet-version", Kind: yamlfile.Text, Line: 1, Text: "8.0.x"}, {Key: "dotnet-channel", Kind: yamlfile.Text, Line: 2, Text: "6.0"}}}}, nil, nil,
			found{ds: []decl.Decl{{Product: "dotnet", Version: "8.0", Source: decl.Source{Line: 1}}}}},
		// The runtimes installed beside the SDK are .NET as well.
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-dotnet@v6"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "dotnet-version", Kind: yamlfile.Text, Line: 1, Text: "10.0.x"}, {Key: "dotnet-runtime", Kind: yamlfile.Text, Line: 2, Text: "8.0.x\n9.0.x"}}}}, nil, nil,
			found{ds: []decl.Decl{{Product: "dotnet", Version: "10.0", Source: decl.Source{Line: 1}}, {Product: "dotnet", Version: "8.0", Source: decl.Source{Line: 2}}, {Product: "dotnet", Version: "9.0", Source: decl.Source{Line: 2}}}}},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-dotnet@v6"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "dotnet-runtime", Kind: yamlfile.Text, Line: 1, Text: "latest"}, {Key: "dotnet-channel", Kind: yamlfile.Text, Line: 2, Text: "8.0"}}}}, nil, nil,
			found{[]decl.Decl{{Product: "dotnet", Version: "8.0", Source: decl.Source{Line: 2}}}, []decl.Unreadable{{Product: "dotnet", Text: "latest", Reason: "names a moving target, not a version", Moving: true, Source: decl.Source{Line: 1}}}}},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-java@v4"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "java-version", Kind: yamlfile.Text, Line: 1, Text: "17"}, {Key: "distribution", Kind: yamlfile.Text, Line: 2, Text: "oracle"}}}}, nil, nil,
			found{ds: []decl.Decl{{Product: "oracle-jdk", Version: "17", Source: decl.Source{Line: 1}}}}},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-java@v4"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "java-version", Kind: yamlfile.Text, Line: 1, Text: "17"}, {Key: "distribution", Kind: yamlfile.Text, Line: 2, Text: "${{ matrix.d }}"}}}}, nil, nil,
			found{us: []decl.Unreadable{{Text: "${{ matrix.d }}", Reason: "takes its distribution from an expression", Source: decl.Source{Line: 2}}}}},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/checkout@v4"}, {Key: "with", Kind: yamlfile.Mapping}}, nil, nil, found{}},
		{nil, nil, nil, found{}},
	} {
		if got := step(tt.entries, tt.m, tt.vars); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("step(%+v, %+v, %+v) = %+v, want %+v", tt.entries, tt.m, tt.vars, got, tt.want)
		}
	}
}

func TestReads(t *testing.T) {
	for _, tt := range []struct {
		s    setup
		key  string
		with []yamlfile.Entry
		want bool
	}{
		{node, "node-version", nil, true},
		{node, "cache", nil, false},
		{node, "", nil, false},
		{node, "dotnet-runtime", nil, false},
		{setups["actions/setup-dotnet"], "dotnet-version", nil, true},
		{setups["actions/setup-dotnet"], "dotnet-runtime", nil, true},
		{setups["actions/setup-dotnet"], "dotnet-channel", nil, false},
		{setups["actions/setup-dotnet"], "dotnet-channel", []yamlfile.Entry{{Key: "dotnet-version", Kind: yamlfile.Text, Text: "latest"}}, true},
		{setups["actions/setup-dotnet"], "dotnet-channel", []yamlfile.Entry{{Key: "dotnet-runtime", Kind: yamlfile.Text, Text: "latest"}}, true},
	} {
		if got := tt.s.reads(tt.key, tt.with); got != tt.want {
			t.Errorf("%+v.reads(%q, %+v) = %v, want %v", tt.s, tt.key, tt.with, got, tt.want)
		}
	}
}

func TestSetupOf(t *testing.T) {
	for _, tt := range []struct {
		step   []yamlfile.Entry
		action setup
		with   []yamlfile.Entry
		ok     bool
	}{
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v4"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "a"}}}}, node, []yamlfile.Entry{{Key: "a"}}, true},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "Actions/Setup-Node@v7"}, {Key: "with", Kind: yamlfile.Mapping, Under: []yamlfile.Entry{{Key: "a"}}}}, node, []yamlfile.Entry{{Key: "a"}}, true},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "ruby/setup-ruby"}, {Key: "with", Kind: yamlfile.Mapping}}, rubies, nil, true},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/setup-node@v4"}}, setup{}, nil, false},
		{[]yamlfile.Entry{{Key: "uses", Kind: yamlfile.Text, Text: "actions/checkout@v4"}, {Key: "with", Kind: yamlfile.Mapping}}, setup{}, nil, false},
		{[]yamlfile.Entry{{Key: "run", Kind: yamlfile.Text, Text: "actions/setup-node@v4"}, {Key: "with", Kind: yamlfile.Mapping}}, setup{}, nil, false},
		{nil, setup{}, nil, false},
	} {
		if action, with, ok := setupOf(tt.step); action != tt.action || !reflect.DeepEqual(with, tt.with) || ok != tt.ok {
			t.Errorf("setupOf(%+v) = %+v, %+v, %v, want %+v, %+v, %v", tt.step, action, with, ok, tt.action, tt.with, tt.ok)
		}
	}
}

func TestSoftware(t *testing.T) {
	for _, tt := range []struct {
		s       setup
		with    []yamlfile.Entry
		product string
		unnamed found
	}{
		{node, nil, "node", found{}},
		{java, []yamlfile.Entry{{Key: "distribution", Kind: yamlfile.Text, Text: "temurin"}}, "temurin", found{}},
		{java, []yamlfile.Entry{{Key: "distribution", Kind: yamlfile.Text, Line: 3, Text: "${{ x }}"}}, "", found{us: []decl.Unreadable{{Text: "${{ x }}", Reason: "takes its distribution from an expression", Source: decl.Source{Line: 3}}}}},
		{java, nil, "", found{}},
	} {
		if product, unnamed := tt.s.software(tt.with); product != tt.product || !reflect.DeepEqual(unnamed, tt.unnamed) {
			t.Errorf("%+v.software(%+v) = %q, %+v, want %q, %+v", tt.s, tt.with, product, unnamed, tt.product, tt.unnamed)
		}
	}
}

func TestAsksForLatest(t *testing.T) {
	for _, tt := range []struct {
		with  []yamlfile.Entry
		input string
		want  bool
	}{
		{[]yamlfile.Entry{{Key: "v", Kind: yamlfile.Text, Text: "Latest"}}, "v", true},
		{[]yamlfile.Entry{{Key: "v", Kind: yamlfile.Text, Text: "8.0\nlatest\n"}}, "v", true},
		{[]yamlfile.Entry{{Key: "v", Kind: yamlfile.Text, Text: "latest-8"}}, "v", false},
		{[]yamlfile.Entry{{Key: "v", Kind: yamlfile.List}}, "v", false},
		{[]yamlfile.Entry{{Key: "w", Kind: yamlfile.Text, Text: "latest"}}, "v", false},
		{nil, "", false},
	} {
		if got := asksForLatest(tt.with, tt.input); got != tt.want {
			t.Errorf("asksForLatest(%+v, %q) = %v, want %v", tt.with, tt.input, got, tt.want)
		}
	}
}

func TestInput(t *testing.T) {
	for _, tt := range []struct {
		e       yamlfile.Entry
		product string
		s       syntax
		m       matrix
		vars    env
		want    found
	}{
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "20"}, "node", node.syntax, nil, nil, found{ds: []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: " ${{ matrix.v }}\n"}, "node", node.syntax, versionsOf, nil, found{ds: []decl.Decl{{Product: "node", Version: "18", Source: decl.Source{Line: 5}}, {Product: "node", Version: "20", Source: decl.Source{Line: 6}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ env.NODE_VERSION }}"}, "node", node.syntax, nil, variables, found{ds: []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{Line: 2}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ env.X }}"}, "node", node.syntax, nil, variables, found{us: []decl.Unreadable{{Product: "node", Text: "${{ env.X }}", Reason: "takes its version from an expression", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "${{ inputs.x }}"}, "node", node.syntax, nil, nil, found{us: []decl.Unreadable{{Product: "node", Text: "${{ inputs.x }}", Reason: "takes its version from an expression", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text, Text: "${{ matrix.e }}"}, "node", node.syntax, versionsOf, nil, found{}},
		{yamlfile.Entry{}, "node", node.syntax, nil, nil, found{}},
	} {
		if got := input(tt.e, tt.product, tt.s, tt.m, tt.vars); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("input(%+v, %q, %+v, %+v, %+v) = %+v, want %+v", tt.e, tt.product, tt.s, tt.m, tt.vars, got, tt.want)
		}
	}
}

func TestVersions(t *testing.T) {
	for _, tt := range []struct {
		e       yamlfile.Entry
		product string
		s       syntax
		want    found
	}{
		{yamlfile.Entry{Kind: yamlfile.Text, Line: 1, Text: "3.9\n\n  pypy3.10  \nx\n"}, "python", pythn.syntax,
			found{[]decl.Decl{{Product: "python", Version: "3.9", Source: decl.Source{Line: 1}}, {Product: "pypy", Version: "3.10", Source: decl.Source{Line: 1}}}, []decl.Unreadable{{Product: "python", Text: "x", Reason: "names a moving target, not a version", Moving: true, Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Kind: yamlfile.Text}, "python", pythn.syntax, found{}},
		{yamlfile.Entry{Kind: yamlfile.List}, "python", pythn.syntax, found{}},
	} {
		if got := versions(tt.e, tt.product, tt.s); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("versions(%+v, %q, %+v) = %+v, want %+v", tt.e, tt.product, tt.s, got, tt.want)
		}
	}
}

func TestOneVersion(t *testing.T) {
	for _, tt := range []struct {
		e             yamlfile.Entry
		text, product string
		s             syntax
		want          found
	}{
		{yamlfile.Entry{Line: 1}, "^20.1", "node", node.syntax, found{ds: []decl.Decl{{Product: "node", Version: "^20.1", Allows: span.Span{From: "20.1", Below: "21"}, Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Line: 1}, "jruby-9.4", "ruby", rubies.syntax, found{ds: []decl.Decl{{Product: "jruby", Version: "9.4", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Line: 1}, "truffleruby-head", "ruby", rubies.syntax, found{us: []decl.Unreadable{{Product: "truffleruby", Text: "head", Reason: "names a development build, not a version", Moving: true, Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Line: 1}, "nope", "php", php.syntax, found{us: []decl.Unreadable{{Product: "php", Text: "nope", Reason: "is not a version", Source: decl.Source{Line: 1}}}}},
		{yamlfile.Entry{Line: 1}, "", "php", php.syntax, found{us: []decl.Unreadable{{Product: "php", Reason: "is not a version", Source: decl.Source{Line: 1}}}}},
	} {
		if got := oneVersion(tt.e, tt.text, tt.product, tt.s); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("oneVersion(%+v, %q, %q, %+v) = %+v, want %+v", tt.e, tt.text, tt.product, tt.s, got, tt.want)
		}
	}
}

func TestInstalls(t *testing.T) {
	for _, tt := range []struct {
		with    []yamlfile.Entry
		input   string
		product string
		unnamed found
	}{
		{[]yamlfile.Entry{{Key: "d", Kind: yamlfile.Text, Text: " Microsoft "}}, "d", "microsoft-build-of-openjdk", found{}},
		{[]yamlfile.Entry{{Key: "d", Kind: yamlfile.Text, Text: "oracle"}}, "d", "oracle-jdk", found{}},
		// setup-java's graalvm is Oracle's, and the catalog's is the Community one.
		{[]yamlfile.Entry{{Key: "d", Kind: yamlfile.Text, Text: "graalvm"}}, "d", "oracle-graalvm", found{}},
		{[]yamlfile.Entry{{Key: "d", Kind: yamlfile.Text, Text: "graalvm-community"}}, "d", "graalvm-ce", found{}},
		{[]yamlfile.Entry{{Key: "d", Kind: yamlfile.Text, Text: "corretto"}}, "d", "corretto", found{}},
		{[]yamlfile.Entry{{Key: "d", Kind: yamlfile.Text, Line: 2, Text: "${{ x }}"}}, "d", "", found{us: []decl.Unreadable{{Text: "${{ x }}", Reason: "takes its distribution from an expression", Source: decl.Source{Line: 2}}}}},
		{[]yamlfile.Entry{{Key: "d", Kind: yamlfile.Text}}, "d", "", found{}},
		{[]yamlfile.Entry{{Key: "d"}}, "d", "", found{}},
		{nil, "d", "", found{}},
	} {
		if product, unnamed := installs(tt.with, tt.input); product != tt.product || !reflect.DeepEqual(unnamed, tt.unnamed) {
			t.Errorf("installs(%+v, %q) = %q, %+v, want %q, %+v", tt.with, tt.input, product, unnamed, tt.product, tt.unnamed)
		}
	}
}

// The forms are those the README of each action gives.
func TestVersion(t *testing.T) {
	for _, tt := range []struct {
		s       syntax
		text, v string
		admits  span.Span
		reason  string
		moving  bool
	}{
		{node.syntax, "20", "20", span.Span{}, "", false},
		{node.syntax, "v20.1.0", "20.1.0", span.Span{}, "", false},
		{node.syntax, "20.x", "20", span.Span{}, "", false},
		{node.syntax, "20.X.*", "20", span.Span{}, "", false},
		{node.syntax, "lts/Hydrogen", "hydrogen", span.Span{}, "", false},
		{node.syntax, "24-nightly", "24", span.Span{}, "", false},
		{node.syntax, "20.0.0-rc.1", "20.0.0-rc.1", span.Span{}, "", false},
		{node.syntax, "lts/*", "", span.Span{}, "names a moving target, not a version", true},
		{node.syntax, "lts/-1", "", span.Span{}, "names a moving target, not a version", true},
		{node.syntax, "current", "", span.Span{}, "names a moving target, not a version", true},
		{node.syntax, "node", "", span.Span{}, "names a moving target, not a version", true},
		{node.syntax, "latest", "", span.Span{}, "names a moving target, not a version", true},
		{node.syntax, "*", "", span.Span{}, "names a moving target, not a version", true},
		{node.syntax, "x.x", "", span.Span{}, "names a moving target, not a version", true},
		{node.syntax, ">=20 <21", ">=20 <21", span.Span{From: "20", Below: "21"}, "", false},
		{node.syntax, "18 || 20", "", span.Span{}, "names a range of versions, so the action decides which one", true},
		{node.syntax, ">=20", "", span.Span{}, "names a range of versions, so the action decides which one", true},
		{node.syntax, "hydrogen", "", span.Span{}, "is not a version", false},
		{pythn.syntax, "~3.13.0-0", "~3.13.0-0", span.Span{From: "3.13.0", Below: "3.14"}, "", false},
		{golang.syntax, "1.21.x", "1.21", span.Span{}, "", false},
		{golang.syntax, "go1.21rc2", "1.21", span.Span{}, "", false},
		{golang.syntax, "stable", "", span.Span{}, "names a moving target, not a version", true},
		{golang.syntax, "oldstable", "", span.Span{}, "names a moving target, not a version", true},
		{dotnet.syntax, "8.0.x", "8.0", span.Span{}, "", false},
		{dotnet.syntax, "LTS", "", span.Span{}, "names a moving target, not a version", true},
		{dotnet.syntax, "^8.0", "", span.Span{}, "names a range of versions, so the action decides which one", true},
		{java.syntax, "15-ea", "15", span.Span{}, "", false},
		{rubies.syntax, "^3.1", "", span.Span{}, "is not a version", false},
		{php.syntax, "8.1", "8.1", span.Span{}, "", false},
		{php.syntax, "highest", "", span.Span{}, "names a moving target, not a version", true},
		{php.syntax, "pre-installed", "", span.Span{}, "names a moving target, not a version", true},
		{php.syntax, "8.${{ x }}", "", span.Span{}, "takes its version from an expression", false},
		{syntax{}, "", "", span.Span{}, "is not a version", false},
	} {
		if v, admits, reason, moving := tt.s.version(tt.text); v != tt.v || admits != tt.admits || reason != tt.reason || moving != tt.moving {
			t.Errorf("%+v.version(%q) = %q, %+v, %q, %v, want %q, %+v, %q, %v", tt.s, tt.text, v, admits, reason, moving, tt.v, tt.admits, tt.reason, tt.moving)
		}
	}
}

func TestFromRelease(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		{"3.13.0-alpha - 3.13", "3.13.0 - 3.13"},
		{"~3.13.0-0", "~3.13.0"},
		{">= v3.13.0-rc.1 <3.14", ">= v3.13.0 <3.14"},
		{"^1.2.3-beta", "^1.2.3"},
		{"<3.13.0-rc.1", "<3.13.0-rc.1"},
		{">=3.12 <3.13.0-rc.1", ">=3.12 <3.13.0-rc.1"},
		{"3.13-dev", "3.13-dev"},
		{"", ""},
	} {
		if got := fromRelease(tt.text); got != tt.want {
			t.Errorf("fromRelease(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestOneLine(t *testing.T) {
	for _, tt := range []struct{ s, want string }{
		{" ${{\n  a ||\tb }}\n", "${{ a || b }}"},
		{shown, shown},
		{cut, shown + " …"},
		{"", ""},
	} {
		if got := oneLine(tt.s); got != tt.want {
			t.Errorf("oneLine(%q) = %q, want %q", tt.s, got, tt.want)
		}
	}
}

func TestCutLast(t *testing.T) {
	for _, tt := range []struct {
		s, base, last string
		found         bool
	}{
		{"1.2.x", "1.2", "x", true}, {"1.", "1", "", true}, {".", "", "", true}, {"1", "1", "", false}, {"", "", "", false},
	} {
		if base, last, found := cutLast(tt.s); base != tt.base || last != tt.last || found != tt.found {
			t.Errorf("cutLast(%q) = %q, %q, %v, want %q, %q, %v", tt.s, base, last, found, tt.base, tt.last, tt.found)
		}
	}
}
