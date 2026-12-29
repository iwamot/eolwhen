package workflow

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/ruby"
	"github.com/iwamot/eolwhen/internal/yamlfile"
)

// shown writes out what was found, one text for each declaration and then
// one, with a ! in front, for each line that could not be read.
func shown(f found) []string {
	var out []string
	for _, d := range f.ds {
		out = append(out, fmt.Sprintf("%s %s:%d", d.Product, d.Version, d.Source.Line))
	}
	for _, u := range f.us {
		moving := ""
		if u.Moving {
			moving = " (moving)"
		}
		out = append(out, fmt.Sprintf("!%s %s %s%s:%d", u.Product, u.Text, u.Reason, moving, u.Source.Line))
	}
	return out
}

// at is what a value comes to when it is written on the line, in the order
// shown has it.
func at(line int, texts ...string) []string {
	var out []string
	for _, text := range texts {
		out = append(out, fmt.Sprintf("%s:%d", text, line))
	}
	return out
}

// ordered puts the declarations of several parts ahead of what could not be
// read, as shown does, and otherwise leaves them in order.
func ordered(parts ...[]string) []string {
	var ds, us []string
	for _, text := range slices.Concat(parts...) {
		if strings.HasPrefix(text, "!") {
			us = append(us, text)
		} else {
			ds = append(ds, text)
		}
	}
	return slices.Concat(ds, us)
}

func check(t *testing.T, text string, got found, want []string) {
	t.Helper()
	if s := shown(got); !slices.Equal(s, want) {
		t.Errorf("%q = %q; want %q", text, s, want)
	}
}

func TestDeclaredAndUnreadAreOnTheLineOfTheValue(t *testing.T) {
	for n := range 4 {
		e := entries(t, strings.Repeat("# c\n", n)+"a: 1")[0]
		check(t, "declared", declared(e, "node", "20"), at(n+1, "node 20"))
		check(t, "unread", unread(e, "node", "x", "is odd", false), at(n+1, "!node x is odd"))
		check(t, "unread", unread(e, "", "x", "is odd", true), at(n+1, "! x is odd (moving)"))
	}
}

// some are declarations and unreadable lines to put together, two of each on
// lines of their own.
func some(t *testing.T) []found {
	t.Helper()
	a, b := entries(t, "a: 1\nb: 2")[0], entries(t, "a: 1\nb: 2")[1]
	return []found{
		{}, declared(a, "node", "20"), declared(b, "node", "20"),
		unread(a, "go", "x", "is odd", false), unread(b, "go", "x", "is odd", false),
	}
}

func TestJoinKeepsEverythingInOrder(t *testing.T) {
	check(t, "join of nothing", join(), nil)
	for _, a := range some(t) {
		for _, b := range some(t) {
			for _, c := range some(t) {
				want := ordered(shown(a), shown(b), shown(c))
				check(t, "join", join(a, b, c), want)
				check(t, "join of a join", join(join(a, b), c), want)
				check(t, "join of a join", join(a, join(b, c)), want)
			}
		}
	}
}

// TestInNamesTheFileAndKeepsEachOnce repeats every declaration and complaint
// in every order; where the first of each was is where it stays.
func TestInNamesTheFileAndKeepsEachOnce(t *testing.T) {
	for _, file := range []string{"a.yml", "b.yml"} {
		for _, a := range some(t) {
			for _, b := range some(t) {
				for _, c := range some(t) {
					f := join(a, b, c)
					before := shown(f)
					var want []string
					for _, text := range before {
						if !slices.Contains(want, text) {
							want = append(want, text)
						}
					}
					got := f.in(file)
					check(t, "in", got, want)
					for _, d := range got.ds {
						if d.Source.File != file {
							t.Errorf("%+v is not in %q", d, file)
						}
					}
					for _, u := range got.us {
						if u.Source.File != file {
							t.Errorf("%+v is not in %q", u, file)
						}
					}
					check(t, "in changed what it was given", f, before)
					for _, d := range f.ds {
						if d.Source != (decl.Source{Line: d.Source.Line}) {
							t.Errorf("in named the file of %+v in what it was given", d)
						}
					}
				}
			}
		}
	}
}

const (
	runner        = "github-actions-runner-images "
	noRunner      = " takes its runner from an expression"
	noImage       = " takes its image from an expression"
	joinedRunner  = "${{ matrix.os }}-latest"
	missingMatrix = "${{ matrix.missing }}"
)

// runners are runner labels, with what each comes to.
var runners = map[string][]string{
	"macos-13":                {runner + "macos-13"},
	"ubuntu-24.04-arm":        {runner + "ubuntu-24.04-arm64"},
	"ubuntu-latest":           {"! ubuntu-latest names latest, not a version (moving)"},
	"macos-14-xlarge":         {runner + "macos-14"},
	"macos-15-intel":          {runner + "macos-15"},
	"xcode-27-xlarge":         {runner + "xcode-27"},
	"macos-latest-large":      {"! macos-latest-large names latest, not a version (moving)"},
	"ubuntu-latest-large":     nil,
	"my-machine":              nil,
	"ubuntu-slim":             nil,
	"'" + joinedRunner + "'":  {"! " + joinedRunner + noRunner},
	"'" + missingMatrix + "'": {"! " + missingMatrix + noRunner},
	"[a]":                     nil,
	"{a: b}":                  nil,
}

// values are a matrix with one key, x, listing the texts on lines of their
// own, the first of them on line 1.
func values(t *testing.T, texts ...string) matrix {
	t.Helper()
	m := matrix{"x": nil}
	if len(texts) > 0 {
		m["x"], _ = entries(t, "x: ["+strings.Join(texts, ",\n ")+"]")[0].Sequence()
	}
	return m
}

const key = "${{ matrix.x }}"

func TestLabelIsReadWhereItIsWritten(t *testing.T) {
	for text, want := range runners {
		check(t, text, label(entries(t, "a: 1\nb: "+text)[1], values(t)), at(2, want...))
		for other, also := range runners {
			e := entries(t, "\n\n\na: "+key)[0]
			check(t, text+" and "+other, label(e, values(t, text, other)), ordered(at(1, want...), at(2, also...)))
		}
	}
	e := entries(t, "a: "+key)[0]
	check(t, "no values", label(e, values(t)), nil)
	check(t, "no matrix", label(e, nil), at(1, "! "+key+noRunner))
	// What a matrix lists is not looked up in the matrix again.
	check(t, "itself", label(e, values(t, "'"+key+"'")), at(1, "! "+key+noRunner))
}

// TestLabelsAndRunsOnReadEveryShape writes the labels alone, in a list and
// under a group.
func TestLabelsAndRunsOnReadEveryShape(t *testing.T) {
	for a, first := range runners {
		for b, second := range runners {
			// A list in the list is not a label, and neither is a mapping.
			list := "[" + a + ",\n    " + b + "]"
			want := ordered(at(1, first...), at(2, second...))
			check(t, list, labels(entries(t, "a: "+list)[0], nil), want)
			check(t, list, runsOn(entries(t, "a: "+list)[0], nil), want)
			check(t, list, runsOn(entries(t, "a: {group: g, labels: "+list+"}")[0], nil), want)
		}
		check(t, a, labels(entries(t, "a: "+a)[0], nil), at(1, first...))
		check(t, a, runsOn(entries(t, "a: "+a)[0], nil), at(1, first...))
		check(t, a, runsOn(entries(t, "a: {labels: "+a+"}")[0], nil), at(1, first...))
		check(t, a, runsOn(entries(t, "a: {group: "+a+"}")[0], nil), nil)
		check(t, a, runsOn(entries(t, "a: {labels: ['"+key+"']}")[0], values(t, a)), at(1, first...))
	}
}

// images are image references, with what each comes to.
var images = map[string][]string{
	"postgres:16":             {"postgres 16"},
	"node:20-bookworm":        {"node 20", " bookworm"},
	"redis":                   {"!redis  names no tag, so it follows latest (moving)"},
	"'node:${{ x }}'":         {"!node ${{ x }} takes its version from a variable"},
	"'" + missingMatrix + "'": {"! " + missingMatrix + noImage},
	"scratch":                 nil,
	"''":                      nil,
	"[a]":                     nil,
	"{other: 'node:20'}":      nil,
}

func TestReferenceIsReadWhereItIsWritten(t *testing.T) {
	for text, want := range images {
		check(t, text, reference(entries(t, "a: 1\nb: "+text)[1], values(t)), at(2, want...))
		for other, also := range images {
			e := entries(t, "\n\n\na: "+key)[0]
			var parts [][]string
			for i, texts := range [][]string{want, also} {
				parts = append(parts, at(i+1, texts...))
			}
			check(t, text+" and "+other, reference(e, values(t, text, other)), ordered(parts...))
		}
	}
	e := entries(t, "a: "+key)[0]
	check(t, "no values", reference(e, values(t)), nil)
	check(t, "no matrix", reference(e, nil), at(1, "! "+key+noImage))
}

// TestContainerAndServicesReadTheImage writes a container both ways, and
// every service beside every other.
func TestContainerAndServicesReadTheImage(t *testing.T) {
	for a, first := range images {
		check(t, a, container(entries(t, "a: "+a)[0], nil), at(1, first...))
		check(t, a, container(entries(t, "a:\n  env: {image: 'go:1'}\n  image: "+a)[0], nil), at(3, first...))
		check(t, a, container(entries(t, "a: {options: x}")[0], nil), nil)
		check(t, a, container(entries(t, "a: {image: '"+key+"'}")[0], values(t, a)), at(1, first...))
		for b, second := range images {
			text := "a:\n  db: {image: " + a + "}\n  none: {ports: [1]}\n  web: {image: " + b + "}"
			check(t, text, services(entries(t, text)[0], nil), ordered(at(2, first...), at(4, second...)))
		}
	}
	for _, text := range []string{"a: hello", "a: [{image: 'node:20'}]", "a: {}", "a:"} {
		check(t, text, services(entries(t, text)[0], nil), nil)
	}
}

// versionsOf is what every input of inputs comes to as a version of product.
func versionsOf(product string) map[string][]string {
	out := map[string][]string{}
	for text, want := range inputs {
		switch {
		case text == "":
		case want.reason == "":
			out[text] = []string{product + " " + want.version}
		case want.moving:
			out[text] = []string{"!" + product + " " + text + " " + want.reason + " (moving)"}
		default:
			out[text] = []string{"!" + product + " " + text + " " + want.reason}
		}
	}
	return out
}

func TestOneVersionIsOfTheProductOrOfTheEngineItNames(t *testing.T) {
	e := entries(t, "a: 1")[0]
	for text, want := range versionsOf("node") {
		check(t, text, oneVersion(e, text, "node", syntax{}), at(1, want...))
	}
	for engine, prefixes := range map[string][]string{"ruby": {"", "ruby-"}, "jruby": {"jruby-"}} {
		for _, prefix := range prefixes {
			for text, want := range versionsOf(engine) {
				check(t, prefix+text, oneVersion(e, prefix+text, "ruby", syntax{Engine: ruby.Read}), at(1, want...))
			}
			check(t, prefix+"head", oneVersion(e, prefix+"head", "ruby", syntax{Engine: ruby.Read}), at(1, "!"+engine+" head names a development build, not a version (moving)"))
		}
	}
}

// TestVersionsReadsALineEach writes every version above every other, with
// blank lines and spaces about them. All are on the line of the value.
func TestVersionsReadsALineEach(t *testing.T) {
	table := versionsOf("node")
	table[""] = nil
	for a, first := range table {
		for b, second := range table {
			text := "x: 1\na: \"" + a + "\\n\\n  " + b + "  \\n\""
			check(t, text, versions(entries(t, text)[1], "node", syntax{}), ordered(at(2, first...), at(2, second...)))
		}
	}
	for _, text := range []string{"a: [20]", "a: {b: 20}", "a:"} {
		check(t, text, versions(entries(t, text)[0], "node", syntax{}), nil)
	}
	check(t, "engine", versions(entries(t, "a: \"3.3\\njruby-9.4\"")[0], "ruby", syntax{Engine: ruby.Read}), at(1, "ruby 3.3", "jruby 9.4"))
}

// TestInputIsReadWhereTheVersionIsWritten writes every version in the field,
// in the matrix and in a variable, each on a line of its own.
func TestInputIsReadWhereTheVersionIsWritten(t *testing.T) {
	const variable = "${{ env.V }}"
	for text, want := range versionsOf("node") {
		quoted := "'" + text + "'"
		vars := env{"v": entries(t, "\n\na: "+quoted)[0]}
		m := values(t, "'1'", quoted)
		for _, c := range []struct {
			field string
			want  []string
		}{
			{quoted, at(5, want...)},
			{"' " + variable + " '", at(3, want...)},
			{"' " + key + " '", ordered(at(1, "node 1"), at(2, want...))},
		} {
			e := entries(t, "\n\n\n\na: "+c.field)[0]
			check(t, c.field, input(e, "node", syntax{}, m, vars), c.want)
		}
	}
	for _, field := range []string{key, variable, "${{ inputs.v }}", "v" + key} {
		check(t, field, input(entries(t, "a: "+field)[0], "node", syntax{}, nil, nil), at(1, "!node "+field+" takes its version from an expression"))
	}
	check(t, "a list", input(entries(t, "a: [20]")[0], "node", syntax{}, nil, nil), nil)
}

// TestAsksForLatestIsTheWordAlone writes the versions of a step a line each.
func TestAsksForLatestIsTheWordAlone(t *testing.T) {
	for _, a := range []string{"latest", "LATEST", "8.0", "latest-8", ""} {
		for _, b := range []string{"latest", "9.x", ""} {
			with := entries(t, "v: \""+a+"\\n"+b+"\"")
			want := strings.EqualFold(a, "latest") || b == "latest"
			if got := asksForLatest(with, "v"); got != want {
				t.Errorf("asksForLatest of %q and %q = %v; want %v", a, b, got, want)
			}
			if asksForLatest(with, "other") {
				t.Errorf("asksForLatest of an input that is not there is true")
			}
		}
	}
	if asksForLatest(entries(t, "v: [latest]"), "v") {
		t.Error("asksForLatest of a list is true")
	}
}

func TestInstallsNamesTheBuildOrSaysWhyNot(t *testing.T) {
	for text, want := range map[string]struct {
		product string
		unnamed []string
	}{
		"temurin": {product: "temurin"}, "' Temurin '": {product: "temurin"}, "microsoft": {product: "microsoft-build-of-openjdk"}, "Oracle": {product: "oracle-jdk"},
		"''": {}, "' '": {}, "[a]": {}, "{a: b}": {},
		key: {unnamed: at(2, "! "+key+" takes its distribution from an expression")},
	} {
		with := entries(t, "java-version: 21\ndistribution: "+text)
		product, unnamed := installs(with, "distribution")
		if product != want.product {
			t.Errorf("installs(%q) = %q; want %q", text, product, want.product)
		}
		check(t, text, unnamed, want.unnamed)
		product, unnamed = installs(with, "other")
		if product != "" {
			t.Errorf("installs with no input = %q; want none", product)
		}
		check(t, "no input", unnamed, nil)
	}
}

// used are steps, each a mapping on one line, with what each comes to.
var used = map[string][]string{
	"{uses: actions/setup-node@v4, with: {node-version: 20}}":                              {"node 20"},
	"{with: {python-version: 3.10}, uses: actions/setup-python}":                           {"python 3.10"},
	"{uses: actions/setup-python@v6, with: {python-version: 3.14t-dev}}":                   {"python 3.14"},
	"{uses: actions/setup-python@v6, with: {python-version: pypy3.10}}":                    {"pypy 3.10"},
	"{uses: ruby/setup-ruby@v1, with: {ruby-version: jruby-9.4}}":                          {"jruby 9.4"},
	"{uses: actions/setup-java@v4, with: {java-version: 21, distribution: oracle}}":        {"oracle-jdk 21"},
	"{uses: actions/setup-java@v4, with: {java-version: 21}}":                              nil,
	"{uses: actions/setup-java@v4, with: {java-version: 21, distribution: '" + key + "'}}": {"! " + key + " takes its distribution from an expression"},
	"{uses: actions/setup-go@v5, env: {V: 1.22}, with: {go-version: '${{ env.V }}'}}":      {"go 1.22"},
	"{uses: actions/setup-go@v5, with: {go-version: '${{ env.OUTER }}'}}":                  {"go 1.21"},
	"{uses: actions/setup-dotnet@v4, with: {dotnet-version: '" + missingMatrix + "'}}":     {"!dotnet " + missingMatrix + " takes its version from an expression"},
	"{uses: actions/setup-dotnet@v4, with: {dotnet-version: latest, dotnet-channel: 8.0}}": {"dotnet 8.0", "!dotnet latest " + moves + " (moving)"},
	"{uses: actions/setup-dotnet@v4, with: {dotnet-channel: LTS, dotnet-version: 9.0}}":    {"dotnet 9.0"},
	"{uses: actions/setup-dotnet@v4, with: {dotnet-channel: 6.0}}":                         nil,
	"{uses: actions/setup-python@v6, with: {python-version: '>=3.9'}}":                     {"!python >=3.9 " + inRange + " (moving)"},
	"{uses: actions/setup-node@v4, with: {cache: npm}}":                                    nil,
	"{uses: actions/setup-node@v4, with: hello}":                                           nil,
	"{uses: actions/setup-node@v4}":                                                        nil,
	"{uses: someone/setup-node@v4, with: {node-version: 20}}":                              nil,
	"{uses: [actions/setup-node], with: {node-version: 20}}":                               nil,
	"{with: {node-version: 20}}":                                                           nil,
	"{run: make}":                                                                          nil,
}

// TestStepAndStepsReadWhatTheActionInstalls reads every step alone and above
// every other, the variables of one never reaching the next.
func TestStepAndStepsReadWhatTheActionInstalls(t *testing.T) {
	outer := env{"outer": entries(t, "a: 1.21")[0]}
	for a, first := range used {
		// A step reads its own env: laid over the job's by steps.
		alone := entries(t, "a: "+a)[0]
		own, ok := alone.Mapping()
		if !ok {
			t.Fatalf("%q is not a step", a)
		}
		check(t, a, step(own, nil, outer.with(own)), at(1, first...))
		for b, second := range used {
			text := "a:\n  - " + a + "\n  - hello\n  - " + b
			want := ordered(stepAt(2, first), stepAt(4, second))
			check(t, text, steps(entries(t, text)[0], nil, outer), want)
		}
	}
	for _, text := range []string{"a: hello", "a: {uses: actions/setup-node@v4, with: {node-version: 20}}", "a: []", "a:"} {
		check(t, text, steps(entries(t, text)[0], nil, nil), nil)
	}
}

// stepAt is what a step on the line comes to. The version that OUTER holds is
// on line 1, where the variable is set.
func stepAt(line int, texts []string) []string {
	if slices.Equal(texts, []string{"go 1.21"}) {
		line = 1
	}
	return at(line, texts...)
}

// parts are the parts of a job, in the order they are read, each on a line
// of its own.
var parts = []struct{ text, want string }{
	{"runs-on: '${{ matrix.os }}'", ""},
	{"container: node:20", "node 20"},
	{"services: {db: {image: 'postgres:16'}}", "postgres 16"},
	{"steps: [{uses: actions/setup-go@v5, with: {go-version: '${{ env.V }}'}}]", ""},
}

// TestJobReadsEachPartItHas gives a job every choice of parts. The matrix is
// on line 2 of the job, and the variable on line 3.
func TestJobReadsEachPartItHas(t *testing.T) {
	for n := range 1 << len(parts) {
		for _, reversed := range []bool{false, true} {
			text := "a:\n  strategy: {matrix: {os: [macos-13]}}\n  env: {V: 1.22}\n"
			order := []int{0, 1, 2, 3}
			if reversed {
				slices.Reverse(order)
			}
			lines := map[int]int{}
			for _, i := range order {
				if n>>i&1 == 1 {
					lines[i] = strings.Count(text, "\n") + 1
					text += "  " + parts[i].text + "\n"
				}
			}
			var want []string
			for i, p := range parts {
				switch line, ok := lines[i]; {
				case !ok:
				case i == 0:
					want = append(want, at(2, runner+"macos-13")...)
				case i == 3:
					want = append(want, at(3, "go 1.22")...)
				default:
					want = append(want, at(line, p.want)...)
				}
			}
			outer := env{"v": entries(t, "a: 1.0")[0]}
			check(t, text, job(entries(t, text)[0], outer), want)
		}
	}
	for _, text := range []string{"a: hello", "a: [b]", "a: {}", "a:"} {
		check(t, text, job(entries(t, text)[0], nil), nil)
	}
}

func TestDocumentReadsItsJobsWithItsVariables(t *testing.T) {
	const top = "env: {V: 1.22}\nruns-on: macos-12\njobs:\n"
	const useV = "{steps: [{uses: actions/setup-go@v5, with: {go-version: '${{ env.V }}'}}]}\n"
	for _, c := range []struct {
		text string
		want []string
	}{
		{top + "  a: {runs-on: macos-13}\n  b: " + useV + "  c: {runs-on: macos-14}\n",
			[]string{runner + "macos-13:4", "go 1.22:1", runner + "macos-14:6"}},
		{"jobs:\n  b: " + useV, []string{"!go ${{ env.V }} takes its version from an expression:2"}},
		{top, nil}, {"jobs: hello", nil}, {"jobs: [a]", nil}, {"on: push", nil},
	} {
		check(t, c.text, document(entries(t, c.text)), c.want)
	}
	check(t, "nothing", document([]yamlfile.Entry(nil)), nil)
}
