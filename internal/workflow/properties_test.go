package workflow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/yamlfile"
)

// entries are the keys and values of a mapping, read by the parser alone.
func entries(t *testing.T, text string) []yamlfile.Entry {
	t.Helper()
	parsed, err := parser.ParseBytes([]byte(text), 0)
	if err != nil {
		t.Fatalf("%q is not YAML: %v", text, err)
	}
	var out []yamlfile.Entry
	for _, v := range parsed.Docs[0].Body.(*ast.MappingNode).Values {
		out = append(out, yamlfile.Entry{Key: v.Key.String(), Value: v.Value})
	}
	return out
}

// written are entries as their keys, values and lines are written.
func written(es []yamlfile.Entry) []string {
	var out []string
	for _, e := range es {
		at := e.Value.GetToken()
		out = append(out, fmt.Sprintf("%s=%s:%d", e.Key, at.Value, at.Position.Line))
	}
	return out
}

func TestMatchesAYAMLFileInTheWorkflowsDirectory(t *testing.T) {
	for dir, in := range map[string]bool{
		".github/workflows/": true, ".github/": false, "": false, "workflows/": false, "app/.github/workflows/": false, ".github/workflows": false, ".GitHub/workflows/": false,
	} {
		for _, base := range []string{"ci", "a.b", ""} {
			for ext, yaml := range map[string]bool{".yml": true, ".yaml": true, ".json": false, "": false, ".yml.bak": false, ".YML": false} {
				if got := Matches(dir + base + ext); got != (in && yaml) {
					t.Errorf("Matches(%q) = %v; want %v", dir+base+ext, got, in && yaml)
				}
			}
		}
	}
}

// TestHostedIsAFamilyAndAVersion puts everything a label may hold behind
// every name in front of it.
func TestHostedIsAFamilyAndAVersion(t *testing.T) {
	for family, known := range map[string]bool{"ubuntu": true, "macos": true, "windows": true, "xcode": true, "Ubuntu": false, "self": false, "": false, "my-ubuntu": false} {
		for rest, version := range map[string]bool{
			"-22.04": true, "-11-arm": true, "-13": true, "-latest": true, "-9x": true,
			"-x64-small": false, "-slim": false, "-latest-xl": false, "-": false, "": false, "22.04": false, "--1": false,
		} {
			if got := hosted(family + rest); got != (known && version) {
				t.Errorf("hosted(%q) = %v; want %v", family+rest, got, known && version)
			}
		}
	}
}

// TestImageOfLeavesOutTheMachine writes every machine behind every image.
// Those of a Mac are GitHub's own words, and in any other label they are part
// of a name somebody chose.
func TestImageOfLeavesOutTheMachine(t *testing.T) {
	for family, takes := range map[string]string{"macos": "-large -xlarge -intel", "xcode": "-xlarge", "ubuntu": "", "windows": "", "my-macos": "", "macosx": "", "": ""} {
		for _, version := range []string{"-13", "-26", "-latest", "-15-arm64", ""} {
			for _, machine := range []string{"", "-large", "-xlarge", "-intel", "-medium", "-arm", "large", "-large-x"} {
				label := family + version + machine
				want := label
				if machine != "" && slices.Contains(strings.Fields(takes), machine) {
					want = family + version
				}
				if got := imageOf(label); got != want {
					t.Errorf("imageOf(%q) = %q; want %q", label, got, want)
				}
			}
		}
	}
}

func TestCatalogLabelSpellsTheArchitectureInFull(t *testing.T) {
	for _, base := range []string{"ubuntu-24.04", "windows-11", "macos-13", ""} {
		for suffix, want := range map[string]string{"": "", "-arm": "-arm64", "-arm64": "-arm64", "-large": "-large", "-arm-x": "-arm-x", "arm": "arm"} {
			if got := catalogLabel(base + suffix); got != base+want {
				t.Errorf("catalogLabel(%q) = %q; want %q", base+suffix, got, base+want)
			}
		}
	}
}

func TestCutLastJoinsBackIntoTheText(t *testing.T) {
	for _, base := range []string{"", "1", "1.2", "1.", "."} {
		for _, last := range []string{"", "x", "20", "*"} {
			if gotBase, gotLast, ok := cutLast(base + "." + last); gotBase != base || gotLast != last || !ok {
				t.Errorf("cutLast(%q) = %q, %q, %v; want %q, %q", base+"."+last, gotBase, gotLast, ok, base, last)
			}
			if gotBase, gotLast, ok := cutLast(last); gotBase != last || gotLast != "" || ok {
				t.Errorf("cutLast(%q) = %q, %q, %v; want it whole", last, gotBase, gotLast, ok)
			}
		}
	}
}

// TestOneLineFoldsAndCuts writes words with every space between them, up to
// and past the length where a text is cut.
func TestOneLineFoldsAndCuts(t *testing.T) {
	for _, word := range []string{"a", "${{", "é", "日本語"} {
		for n := range 70 {
			for _, space := range []string{" ", "\n", " \t\n  "} {
				words := slices.Repeat([]string{word}, n)
				got := oneLine(space + strings.Join(words, space) + space)
				whole := strings.Join(words, " ")
				if utf8.RuneCountInString(whole) <= 60 {
					if got != whole {
						t.Errorf("oneLine of %d %q = %q; want it whole", n, word, got)
					}
					continue
				}
				kept, cut := strings.CutSuffix(got, " …")
				if !cut || utf8.RuneCountInString(kept) != 60 || !strings.HasPrefix(whole, kept) {
					t.Errorf("oneLine of %d %q = %q; want 60 characters of it", n, word, got)
				}
			}
		}
	}
}

const (
	moves      = "names a moving target, not a version"
	noVersion  = "is not a version"
	expression = "takes its version from an expression"
	inRange    = "names a range of versions, so the action decides which one"
)

// inputs are what a version input may hold whichever action it is given to,
// with the version it comes to or the reason there is none.
var inputs = map[string]struct {
	version, reason string
	moving          bool
}{
	"20": {"20", "", false}, "3.10": {"3.10", "", false}, "1.21.5": {"1.21.5", "", false}, "3.13-dev": {"3.13", "", false},
	"15-ea": {"15", "", false}, "8.0.282+8": {"8.0.282+8", "", false}, "11.0.9.1": {"11.0.9.1", "", false}, "1.24.0-rc.1": {"1.24.0-rc.1", "", false},
	"latest": {"", moves, true}, "lts": {"", moves, true}, "lts/*": {"", moves, true}, "stable": {"", moves, true}, "*": {"", moves, true}, "x": {"", moves, true},
	"": {"", noVersion, false}, "hello": {"", noVersion, false}, "20, 22": {"", noVersion, false}, "^^1": {"", noVersion, false},
	"^1.21": {"", noVersion, false}, ">=3.9": {"", noVersion, false}, "8.1 - 8.3": {"", noVersion, false}, "20||22": {"", noVersion, false},
}

// TestVersionReadsWhatEveryActionTakes reads every input for an action with
// nothing of its own, a range being nothing to one that takes none.
func TestVersionReadsWhatEveryActionTakes(t *testing.T) {
	for text, want := range inputs {
		if got, admits, reason, moving := (syntax{}).version(text); got != want.version || reason != want.reason || moving != want.moving || admits != (span.Span{}) {
			t.Errorf("version(%q) = %q, %v, %q, %v; want %+v", text, got, admits, reason, moving, want)
		}
		for _, s := range []string{"${{ a }}" + text, text + "${{ a }}"} {
			if got, _, reason, moving := (syntax{}).version(s); got != "" || reason != expression || moving {
				t.Errorf("version(%q) = %q, %q, %v; want %q", s, got, reason, moving, expression)
			}
		}
	}
}

// TestVersionDropsTheVAndTheWildcards writes versions with a v in front and
// up to two wildcards behind.
func TestVersionDropsTheVAndTheWildcards(t *testing.T) {
	for _, text := range []string{"20", "3.10", "1.21.5"} {
		for _, v := range []string{"", "v"} {
			for _, wildcards := range []string{"", ".x", ".*", ".X", ".x.x", ".*.x"} {
				s := v + text + wildcards
				if got, admits, reason, _ := (syntax{}).version(s); got != text || reason != "" || admits != (span.Span{}) {
					t.Errorf("version(%q) = %q, %v, %q; want %q", s, got, admits, reason, text)
				}
			}
		}
	}
}

// documented are the versions each action's own documentation writes, with
// what each comes to. One that comes to nothing here moves.
var documented = map[string]map[string]string{
	"actions/setup-node": {
		"22": "22", "20.19": "20.19", "22.17.1": "22.17.1", "24.x": "24", "v24.0.0-v8-canary2025030537242e55ac": "24.0.0-v8-canary2025030537242e55ac",
		"lts/iron": "iron", "lts/jod": "jod", "lts/Hydrogen": "hydrogen", "lts/*": "", "lts/-1": "", "lts/-2": "", "*": "", "latest": "", "current": "", "node": "",
		"24-nightly": "24", "24-v8-canary": "24", "24.0.0-nightly": "24.0.0-nightly", "24.0.0-rc.4": "24.0.0-rc.4", ">=10.15.0": "",
	},
	"actions/setup-python": {
		"3.13": "3.13", "3.12.6": "3.12.6", "3.13t": "3.13", "3.13t-dev": "3.13", "3.14-dev": "3.14", "3.16.0-alpha.1": "3.16.0-alpha.1",
		"3.x": "3", ">=3.13": "", ">=3.11 <3.15": ">=3.11 <3.15 = 3.11 to 3.15", "3.11.0 - 3.14.0": "3.11.0 - 3.14.0 = 3.11.0 to 3.14.1",
		"3.13.0-alpha - 3.13.0": "3.13.0-alpha - 3.13.0 = 3.13.0 to 3.13.1",
	},
	"actions/setup-go": {
		"1.25": "1.25", "1.24.11": "1.24.11", "1.24.0-rc.1": "1.24.0-rc.1", "go1.21": "1.21", "go1.21.5": "1.21.5", "go1.18beta2": "1.18", "go1.21rc2": "1.21",
		"stable": "", "oldstable": "", ">=1.25.0-rc.1": "", "^1.25.1": "^1.25.1 = 1.25.1 to 2", "~1.24.1": "~1.24.1 = 1.24.1 to 1.25",
		"<1.25.0": "<1.25.0 =  to 1.25.0", ">=1.22.0 <1.24.0": ">=1.22.0 <1.24.0 = 1.22.0 to 1.24.0",
	},
	// It takes a range, and does not say what it makes of one.
	"actions/setup-dotnet": {
		"9.0.308": "9.0.308", "8.0": "8.0", "8.0.x": "8.0", "8": "8", "8.x": "8", "8.0.4xx": "8.0.4xx", "10.0.100-preview.1.25120.13": "10.0.100-preview.1.25120.13",
		"latest": "", "LTS": "", "STS": "", "5.0 - 8.0": "", ">=8": "", "~8.0.100": "",
	},
	"actions/setup-java": {
		"21": "21", "11.0": "11.0", "11.0.4": "11.0.4", "8.0.282+8": "8.0.282+8", "11.0.9.1": "11.0.9.1", "26.0.2.1+1": "26.0.2.1+1",
		"15-ea": "15", "15.0.0-ea": "15.0.0-ea", "latest": "", ">=17 <18": ">=17 <18 = 17 to 18",
	},
	"ruby/setup-ruby": {
		"2.6": "2.6", "2.6.5": "2.6.5", "ruby-2.6.5": "2.6.5", "ruby": "", "head": "", ".ruby-version": "", ".tool-versions": "", "mise.toml": "",
	},
	"shivammathur/setup-php": {
		"8.5": "8.5", "8.4.1": "8.4.1", "8.x": "8", "lowest": "", "highest": "", "latest": "", "nightly": "", "master": "", "pre-installed": "",
	},
}

func TestEveryActionReadsWhatItDocuments(t *testing.T) {
	e := entries(t, "a: 1")[0]
	for action, versions := range documented {
		setup, ok := setups[action]
		if !ok {
			t.Errorf("%s is not read", action)
		}
		for text, want := range versions {
			got := oneVersion(e, text, "p", setup.syntax)
			if want == "" {
				if len(got.ds) != 0 || len(got.us) != 1 || !got.us[0].Moving {
					t.Errorf("%s: %q = %+v; want it to move", action, text, got)
				}
				continue
			}
			read := ""
			if len(got.ds) == 1 {
				read = got.ds[0].Version
				if admits := got.ds[0].Allows; admits.Closed() {
					read += " = " + admits.From + " to " + admits.Below
				}
			}
			if read != want || len(got.us) != 0 {
				t.Errorf("%s: %q = %+v; want %q", action, text, got, want)
			}
		}
	}
}

// TestFromReleaseReadsThePreviewAtTheFront writes a preview at the front of
// a range and further on. Only the one it starts at is read as its release.
func TestFromReleaseReadsThePreviewAtTheFront(t *testing.T) {
	for _, op := range []string{"", ">=", ">", "=", "^", "~", ">= ", "v"} {
		for _, preview := range []string{"", "-0", "-alpha", "-rc.1", "-a-b.2"} {
			for _, rest := range []string{"", " - 3.13.0", " <3.14.0-rc.1", " - 3.13.0-rc.1", " || 3.12.0-0"} {
				if got, want := fromRelease(op+"3.13.0"+preview+rest), op+"3.13.0"+rest; got != want {
					t.Errorf("fromRelease(%q) = %q; want %q", op+"3.13.0"+preview+rest, got, want)
				}
			}
		}
	}
	for _, text := range []string{"<3.13.0-rc.1", "<=3.13.0-0", "latest", "", "3.13-dev"} {
		if got := fromRelease(text); got != text {
			t.Errorf("fromRelease(%q) = %q; want it whole", text, got)
		}
	}
}

// references are fields written as one name of a context, with the name, and
// fields that are something more, or something else.
func references(context string) map[string]string {
	out := map[string]string{}
	for _, name := range []string{"node", "NODE_2", "_x"} {
		for _, space := range []string{"", " ", "  "} {
			whole := "${{" + space + context + "." + name + space + "}}"
			out[whole] = strings.ToLower(name)
			for _, more := range []string{"v" + whole, whole + ".x", whole + whole, whole + "\n"} {
				out[more] = ""
			}
		}
	}
	for _, other := range []string{"", "20", "${{ inputs.node }}", "${{ " + context + " }}", "${{ " + context + ". }}", "${{ " + context + ".2x }}", "${{ " + context + ".node || 20 }}", "${{ my" + context + ".node }}"} {
		out[other] = ""
	}
	return out
}

// TestMatrixLookupTellsANameFromAListedOne looks every field up where the
// matrix has every choice of the names, one of them with no values.
func TestMatrixLookupTellsANameFromAListedOne(t *testing.T) {
	values := entries(t, "a: 18\nb: 20\n")
	fields := references("matrix")
	fields["${{ matrix.node-version }}"] = "node-version"
	for text, name := range fields {
		for n := range 8 {
			m := matrix{"other": values}
			for i, key := range []string{"node", "node_2", "node-version"} {
				if n>>i&1 == 1 {
					m[key] = values[:i]
				}
			}
			want, has := m[name]
			vs, named, listed := m.lookup(text)
			if !slices.Equal(vs, want) || named != (name != "") || listed != has {
				t.Errorf("lookup(%q) in %v = %v, %v, %v; want %v, %v, %v", text, m, vs, named, listed, want, name != "", has)
			}
		}
		if vs, named, listed := matrix(nil).lookup(text); vs != nil || named != (name != "") || listed {
			t.Errorf("lookup(%q) with no matrix = %v, %v, %v", text, vs, named, listed)
		}
	}
}

func TestEnvLookupTellsANameFromASetOne(t *testing.T) {
	values := entries(t, "a: 18\nb: 20\nc: 22\n")
	fields := references("env")
	// A variable is not named with a dash.
	fields["${{ env.node-version }}"] = ""
	for text, name := range fields {
		for n := range 8 {
			e := env{"other": values[0]}
			for i, key := range []string{"node", "node_2", "_x"} {
				if n>>i&1 == 1 {
					e[key] = values[i]
				}
			}
			var want []yamlfile.Entry
			v, has := e[name]
			if has {
				want = []yamlfile.Entry{v}
			}
			vs, named, listed := e.lookup(text)
			if !slices.Equal(vs, want) || named != (name != "") || listed != has {
				t.Errorf("lookup(%q) in %v = %v, %v, %v; want %v, %v, %v", text, e, vs, named, listed, want, name != "", has)
			}
		}
	}
}

// TestEnvWithLaysTheScopesOwnOverIt gives a scope every env: block above
// every set of variables from outside. One nobody can read leaves none.
func TestEnvWithLaysTheScopesOwnOverIt(t *testing.T) {
	outer := entries(t, "node: 18\ngo: 1.21\n")
	blocks := map[string]map[string]string{
		"": {}, "env: {}\n": {}, "env: {node: 20}\n": {"node": "20"}, "env:\n  Node: 20\n  ruby: 3.3\n": {"node": "20", "ruby": "3.3"},
		"env: ${{ fromJSON(x) }}\n": nil, "env: [a]\n": nil, "env:\n": nil,
	}
	for block, sets := range blocks {
		for n := range 4 {
			e, want := env{}, map[string]string{}
			for i, v := range outer {
				if n>>i&1 == 1 {
					e[v.Key], want[v.Key] = v, v.Value.String()
				}
			}
			before := maps.Clone(e)
			maps.Copy(want, sets)
			if sets == nil {
				want = map[string]string{}
			}
			got := map[string]string{}
			for name, v := range e.with(entries(t, "name: x\n"+block)) {
				got[name] = v.Value.String()
			}
			if !maps.Equal(got, want) {
				t.Errorf("%v with %q = %v; want %v", before, block, got, want)
			}
			if !maps.Equal(e, before) {
				t.Errorf("with %q changed %v to %v", block, before, e)
			}
		}
	}
}

// keys are lines of a matrix, and the values each lists under a name, with
// the line of the block each is on.
var keys = []struct {
	text   string
	values map[string][]string
}{
	{"Node: [18, 20]\n", map[string][]string{"node": {"node=18:1", "node=20:1"}}},
	{"go:\n  - '1.21'\n  - 1.22\n", map[string][]string{"go": {"go=1.21:2", "go=1.22:3"}}},
	{"empty: []\n", map[string][]string{"empty": nil}},
	{"include:\n  - node: 22\n    Go: 1.23\n  - hello\n  - node: 24\n", map[string][]string{"node": {"node=22:2", "node=24:5"}, "go": {"go=1.23:3"}}},
	{"exclude:\n  - node: 16\n", nil},
	{"built: ${{ fromJSON(x) }}\n", nil},
	{"include: ${{ fromJSON(x) }}\n", nil},
	{"", nil},
}

// TestMatrixOfListsEveryValueUnderItsKey writes every line above every other.
func TestMatrixOfListsEveryValueUnderItsKey(t *testing.T) {
	for i, a := range keys {
		for j, b := range keys {
			name := func(text string) string { return strings.SplitN(text, ":", 2)[0] }
			if i == j || name(a.text) == name(b.text) {
				continue
			}
			const top = "name: x\nstrategy:\n  matrix:\n"
			body := a.text + b.text + "last: [1]\n"
			want := map[string][]string{"last": {fmt.Sprintf("last=1:%d", 4+strings.Count(a.text+b.text, "\n"))}}
			for n, k := range []map[string][]string{a.values, b.values} {
				for name, values := range k {
					want[name] = append(want[name], nil...)
					for _, v := range values {
						value, line, _ := strings.Cut(v, ":")
						at := 0
						fmt.Sscan(line, &at)
						want[name] = append(want[name], fmt.Sprintf("%s:%d", value, at+3+n*strings.Count(a.text, "\n")))
					}
				}
			}
			text := top + "    " + strings.ReplaceAll(strings.TrimSuffix(body, "\n"), "\n", "\n    ")
			got := map[string][]string{}
			for name, values := range matrixOf(entries(t, text)) {
				got[name] = written(values)
			}
			if !maps.EqualFunc(got, want, slices.Equal) {
				t.Errorf("matrixOf(%q) = %q; want %q", text, got, want)
			}
		}
	}
}

func TestMatrixOfIsNoneWithoutAList(t *testing.T) {
	for _, value := range []string{"", " hello", " [a]", " ${{ fromJSON(x) }}"} {
		for _, text := range []string{"matrix: {node: [1]}", "strategy:" + value, "strategy:\n  fail-fast: true\n  matrix:" + value} {
			if got := matrixOf(entries(t, text)); got != nil {
				t.Errorf("matrixOf(%q) = %v; want none", text, got)
			}
		}
	}
}

// jobs are jobs that declare one thing each, with the line of it. The
// variable GO is the workflow's, and what each job lists is its own.
var jobs = []struct {
	text string
	d    decl.Decl
	u    decl.Unreadable
}{
	{text: "    runs-on: macos-13\n", d: decl.Decl{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{Line: 1}}},
	{text: "    strategy:\n      matrix:\n        os: [windows-2022]\n    runs-on: ${{ matrix.os }}\n",
		d: decl.Decl{Product: "github-actions-runner-images", Version: "windows-2022", Source: decl.Source{Line: 3}}},
	{text: "    runs-on: ${{ matrix.os }}\n", u: decl.Unreadable{Text: "${{ matrix.os }}", Reason: "takes its runner from an expression", Source: decl.Source{Line: 1}}},
	{text: "    uses: ./.github/workflows/other.yml\n"},
	{text: "    hello\n"},
}

// TestExtractReadsEachJobOnItsOwn writes every job above every other, in one
// document and in one each, among keys that are not jobs.
func TestExtractReadsEachJobOnItsOwn(t *testing.T) {
	const file = ".github/workflows/ci.yml"
	const top = "on: push\nruns-on: macos-12\njobs:\n"
	for _, a := range jobs {
		for _, b := range jobs {
			for _, between := range []string{"", "---\n" + top} {
				body := top
				var ds []decl.Decl
				var us []decl.Unreadable
				for i, j := range []int{0, 1} {
					job := a
					if j == 1 {
						job = b
						body += between
					}
					body += fmt.Sprintf("  job%d:\n", i)
					src := decl.Source{File: file, Line: strings.Count(body, "\n")}
					if d := job.d; d.Product != "" {
						d.Source = decl.Source{File: file, Line: src.Line + d.Source.Line}
						ds = append(ds, d)
					}
					if u := job.u; u.Text != "" {
						u.Source = decl.Source{File: file, Line: src.Line + u.Source.Line}
						us = append(us, u)
					}
					body += job.text
				}
				gotDs, gotUs, skipped := Extract(file, []byte(body))
				if skipped != "" || !slices.Equal(gotDs, ds) || !slices.Equal(gotUs, us) {
					t.Errorf("Extract(%q) = %+v, %+v, %q; want %+v, %+v", body, gotDs, gotUs, skipped, ds, us)
				}
			}
		}
	}
}

// TestExtractDeclaresALineOnce gives a number of jobs the workflow's one
// variable, which is one line however many of them read it.
func TestExtractDeclaresALineOnce(t *testing.T) {
	for n := range 4 {
		for value, reason := range map[string]string{"1.21": "", "hello": noVersion} {
			body := "env:\n  GO: '" + value + "'\njobs:\n  first:\n    runs-on: macos-13\n"
			for i := range n {
				body += fmt.Sprintf("  job%d:\n    steps:\n      - uses: actions/setup-go@v5\n        with: {go-version: '${{ env.GO }}'}\n", i)
			}
			ds := []decl.Decl{{Product: "github-actions-runner-images", Version: "macos-13", Source: decl.Source{File: "ci.yml", Line: 5}}}
			var us []decl.Unreadable
			if src := (decl.Source{File: "ci.yml", Line: 2}); n > 0 && reason == "" {
				ds = append(ds, decl.Decl{Product: "go", Version: value, Source: src})
			} else if n > 0 {
				us = append(us, decl.Unreadable{Product: "go", Text: value, Reason: reason, Source: src})
			}
			gotDs, gotUs, skipped := Extract("ci.yml", []byte(body))
			if skipped != "" || !slices.Equal(gotDs, ds) || !slices.Equal(gotUs, us) {
				t.Errorf("Extract(%q) = %+v, %+v, %q; want %+v, %+v", body, gotDs, gotUs, skipped, ds, us)
			}
		}
	}
}

// TestExtractReadsNothingWithoutJobs covers a file with none, and one that is
// not YAML, which alone is set aside.
func TestExtractReadsNothingWithoutJobs(t *testing.T) {
	for _, text := range []string{"", "on: push\n", "jobs:\n", "jobs: [a]\n", "jobs: hello\n", "jobs: {}\n", "- a\n", "jobs:\n  a:\n    runs-on: my-machine\n"} {
		for broken, want := range map[string]string{"": "", "\tthis: is: not: yaml\n  - [\n": decl.NotYAML} {
			if ds, us, skipped := Extract("ci.yml", []byte(text+broken)); ds != nil || us != nil || skipped != want {
				t.Errorf("Extract(%q) = %+v, %+v, %q; want nothing and %q", text+broken, ds, us, skipped, want)
			}
		}
	}
	const cut = "jobs:\n  a:\n    runs-on: macos-13\n\tthis: is: not: yaml\n"
	if ds, us, skipped := Extract("ci.yml", []byte(cut)); ds != nil || us != nil || skipped != decl.NotYAML {
		t.Errorf("Extract(%q) = %+v, %+v, %q; want it set aside", cut, ds, us, skipped)
	}
}
