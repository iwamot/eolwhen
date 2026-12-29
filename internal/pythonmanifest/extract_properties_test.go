package pythonmanifest

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
)

var (
	names    = []string{"django", "Django", "typing_extensions", "zope.interface", "apache-airflow", "a", "py2"}
	extras   = []string{"", "[argon2]", " [argon2]", "[argon2,bcrypt]", "[ argon2 ] ", "[]"}
	specs    = []string{"", "==4.2.0", "== 4.2.0", ">=4", ">= 4.2", ">=4.2,<5", "~= 1.14.0", "4.2"}
	trailers = []string{"", "; python_version >= '3.9'", " ; sys_platform == \"linux\"", ";", "@ https://example.com/x.whl", " @ file:///x[1]==2"}
)

// TestRequirementTakesAPEP508LineApart puts a line together from its parts
// and holds that the name and the specifier come back out of it.
func TestRequirementTakesAPEP508LineApart(t *testing.T) {
	for _, name := range names {
		for _, extra := range extras {
			for _, spec := range specs {
				// A digit against a name with no extras between them is a
				// longer name and not a version.
				if extra == "" && spec == "4.2" {
					continue
				}
				for _, trailer := range trailers {
					for _, around := range []string{"", " ", "\t"} {
						for _, written := range []string{spec, "(" + spec + ")", " ( " + spec + " ) "} {
							line := around + name + extra + written + trailer + around
							got, specifier, ok := requirement(line)
							if !ok || got != name || specifier != spec {
								t.Errorf("requirement(%q) = %q, %q, %v; want %q, %q", line, got, specifier, ok, name, spec)
							}
						}
					}
				}
			}
		}
	}
}

// TestRequirementNeedsANameInFront holds that what follows no name, and
// extras nothing closes, are not a requirement whatever else is there.
func TestRequirementNeedsANameInFront(t *testing.T) {
	for _, spec := range specs {
		for _, trailer := range trailers {
			var lines []string
			if spec != "4.2" {
				lines = append(lines, spec+trailer, "  "+spec+trailer)
			}
			lines = append(lines, "[argon2]"+spec+trailer, "é"+spec+trailer, "django[argon2"+spec+trailer)
			for _, line := range lines {
				if name, specifier, ok := requirement(line); ok || name != "" || specifier != "" {
					t.Errorf("requirement(%q) = %q, %q, %v; want nothing", line, name, specifier, ok)
				}
			}
		}
	}
}

// TestNameRuneIsALetterADigitOrASeparator covers every rune of ASCII and
// some past it.
func TestNameRuneIsALetterADigitOrASeparator(t *testing.T) {
	const allowed = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_."
	for r := range rune(0x250) {
		if got, want := nameRune(r), strings.ContainsRune(allowed, r); got != want {
			t.Errorf("nameRune(%q) = %v; want %v", r, got, want)
		}
	}
}

// TestSplitTakesTheOperatorOffTheFront joins every operator, space and
// version, with the v PEP 440 allows and without it. A version is trimmed
// of space only behind an operator.
func TestSplitTakesTheOperatorOffTheFront(t *testing.T) {
	for _, op := range []string{"", "==", "===", "!=", ">", ">=", "<", "<=", "~="} {
		for _, v := range []string{"4.2.0", "4", "4.2.*", "4.2.0b1", ""} {
			for _, space := range []string{"", " ", "  "} {
				if op == "" && space != "" {
					continue
				}
				for _, written := range []string{v, "v" + v} {
					clause := op + space + written
					if gotOp, gotV := split(clause); gotOp != op || gotV != v {
						t.Errorf("split(%q) = %q, %q; want %q, %q", clause, gotOp, gotV, op, v)
					}
				}
			}
		}
	}
}

// TestPoetrySplitTakesTheOperatorOffTheFront joins every operator Poetry has
// with every version.
func TestPoetrySplitTakesTheOperatorOffTheFront(t *testing.T) {
	for _, op := range []string{"", "==", "!=", ">", ">=", "<", "<=", "^", "~", "~="} {
		for _, v := range []string{"4.2.0", "4", "1.2.*", "*", "latest", ""} {
			if gotOp, gotV := poetrySplit(op + v); gotOp != op || gotV != v {
				t.Errorf("poetrySplit(%q) = %q, %q; want %q, %q", op+v, gotOp, gotV, op, v)
			}
		}
	}
}

func TestComparisonRespellsEqualityAlone(t *testing.T) {
	for _, op := range []string{"", "=", "==", "===", "!=", ">", ">=", "<", "<=", "~="} {
		want := op
		if op == "==" {
			want = "="
		}
		if got := comparison(op); got != want {
			t.Errorf("comparison(%q) = %q; want %q", op, got, want)
		}
	}
}

func TestReasonSaysWhoDecides(t *testing.T) {
	for runtime, want := range map[bool]string{false: byInstall, true: byHost} {
		if got := reason(runtime); got != want {
			t.Errorf("reason(%v) = %q; want %q", runtime, got, want)
		}
	}
}

func TestEcosystemOfIsNoneForARuntime(t *testing.T) {
	for runtime, want := range map[bool]string{false: "pypi", true: ""} {
		if got := ecosystemOf(runtime); got != want {
			t.Errorf("ecosystemOf(%v) = %q; want %q", runtime, got, want)
		}
	}
}

// TestTomlReasonTellsAParseErrorFromAnyOther wraps each error up to twice.
func TestTomlReasonTellsAParseErrorFromAnyOther(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{{toml.ParseError{}, decl.NotTOML}, {errors.New("incompatible types"), decl.Shape}} {
		for _, err := range []error{tt.err, fmt.Errorf("a: %w", tt.err), fmt.Errorf("b: %w", fmt.Errorf("a: %w", tt.err))} {
			if got := tomlReason(err); got != tt.want {
				t.Errorf("tomlReason(%v) = %q; want %q", err, got, tt.want)
			}
		}
	}
}

const (
	byInstall = "names no single version here, so what gets installed decides which one"
	byHost    = "names no single version here, so whatever the host has decides which one"
)

// asked is a requirement, and the range read in it. One that does not close
// is set aside.
type asked struct{ name, spec, from, below string }

// answered are requirements in both dialects, with what every reader of
// them should come to: a declaration or a line set aside, and python as the
// runtime it is.
func answered(path string, as []asked, lines []int) ([]decl.Decl, []decl.Unreadable) {
	var ds []decl.Decl
	var us []decl.Unreadable
	for i, a := range as {
		src := decl.Source{File: path, Line: lines[i]}
		ecosystem, why := "pypi", byInstall
		if a.name == "python" {
			ecosystem, why = "", byHost
		}
		if a.below == "" {
			us = append(us, decl.Unreadable{Source: src, Ecosystem: ecosystem, Product: a.name, Text: a.spec, Reason: why, Moving: true})
			continue
		}
		ds = append(ds, decl.Decl{Ecosystem: ecosystem, Product: a.name, Version: a.spec, Allows: span.Span{From: a.from, Below: a.below}, Source: src})
	}
	return ds, us
}

var pep508s = []asked{
	{"Django", "==2.2.0", "2.2.0", "2.2.1"}, {"numpy", "~= 1.14.0", "1.14.0", "1.15"}, {"wagtail", "==4.1.*", "4.1", "4.2"},
	{"django", ">=4.2,<5", "4.2", "5"}, {"requests", ">=2.0", "", ""}, {"ansible", "", "", ""}, {"python", "==3.11.*", "3.11", "3.12"}, {"python", ">=3.9", "", ""},
}

// TestReadAnswersEveryEntry gives every pair of requirements, with one that
// names no package between them.
func TestReadAnswersEveryEntry(t *testing.T) {
	for _, a := range pep508s {
		for _, b := range pep508s {
			for _, nothing := range []string{"", "==4.2.0", "[x]"} {
				var es []entry
				for i, r := range []asked{a, {name: "", spec: nothing}, b} {
					es = append(es, entry{text: r.name + r.spec, line: i + 7, runtime: r.name == "python"})
				}
				wantDs, wantUs := answered("a/b.txt", []asked{a, b}, []int{7, 9})
				if ds, us := read("a/b.txt", es); !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
					t.Errorf("read(%+v) = %+v, %+v; want %+v, %+v", es, ds, us, wantDs, wantUs)
				}
			}
		}
	}
}

// TestRequirementsTxtKeepsTheRequirements writes a requirement with each of
// the things pip allows after it, above another and among the lines that
// hold none, and holds that each comes back alone, with its line.
func TestRequirementsTxtKeepsTheRequirements(t *testing.T) {
	after := []string{
		"", "  ", " # what it runs on", " \\\n    --hash=sha256:deadbeef", " --hash=sha256:deadbeef", " --hash=sha256:dead \\\n --hash=sha256:beef",
	}
	between := []string{"", "# django==1.0", "   # django==1.0", "-r requirements/dev.txt", "-e .", "--index-url https://example.com/simple", "  --no-deps"}
	texts := []string{"django==4.2.0", "numpy ~= 1.14.0", "ansible", "a; python_version >= '3.9'", "[project", "==1"}
	for _, a := range texts {
		for _, tail := range after {
			for _, other := range between {
				for _, b := range texts {
					first := other + "\n  " + a + tail + "\n" + other + "\n"
					want := []entry{{text: a, line: 2}, {text: b, line: strings.Count(first, "\n") + 1}}
					if got := requirementsTxt([]byte(first + b)); !slices.Equal(got, want) {
						t.Errorf("requirementsTxt(%q) = %+v; want %+v", first+b, got, want)
					}
				}
				if got := requirementsTxt([]byte(other)); got != nil {
					t.Errorf("requirementsTxt(%q) = %+v; want nothing", other, got)
				}
			}
		}
	}
}

// TestListsKeepsEveryRequirementInOrder holds that what the project needs is
// first, then its extras by name, then its groups by name.
func TestListsKeepsEveryRequirementInOrder(t *testing.T) {
	named := []map[string][]string{nil, {"b": {"b1", "b2"}, "a": {"a1"}}, {"z": nil, "y": {"y1"}, "x": {"x1"}}}
	flat := []string{"", "a1 b1 b2", "x1 y1"}
	for _, own := range [][]string{nil, {"p1"}, {"p2", "p1"}} {
		for i, extras := range named {
			for j, groups := range named {
				var doc tables
				doc.Project.Dependencies, doc.Project.Optional, doc.Groups = own, extras, groups
				want := slices.Concat(own, strings.Fields(flat[i]), strings.Fields(flat[j]))
				if got := slices.Concat(lists(doc)...); !slices.Equal(got, want) {
					t.Errorf("lists(%+v) = %q; want %q", doc, got, want)
				}
			}
		}
	}
}

// TestPyprojectReadsEveryList writes a requirement in each of the lists, and
// holds that the interpreter is first and that the same requirement in two
// lists, or two on one line, are each sent to the line that wrote them.
func TestPyprojectReadsEveryList(t *testing.T) {
	texts := []string{"django>=4.2,<5", "requests", "wagtail~=5.2.0"}
	for _, a := range texts {
		for _, b := range texts {
			if a == b {
				continue
			}
			for _, python := range []string{">=3.9", " ==3.11.* ", " ", ""} {
				body := "[project]\nname = \"demo\"\nrequires-python = \"" + python + "\"\ndependencies = [\n\"" + a + "\",\n\n\"" + b + "\"\n]\n" +
					"[project.optional-dependencies]\nall = [\"" + b + "\", \"" + a + "\"]\n[dependency-groups]\ndev = []\ntest = [\n\"" + a + "\"]\n"
				want := []entry{{text: a, line: 5}, {text: b, line: 7}, {text: b, line: 10}, {text: a, line: 10}, {text: a, line: 14}}
				if spec := strings.TrimSpace(python); spec != "" {
					want = slices.Insert(want, 0, entry{text: "python " + spec, line: 3, runtime: true})
				}
				if got, skipped := pyproject([]byte(body)); skipped != "" || !slices.Equal(got, want) {
					t.Errorf("pyproject(%q) = %+v, %q; want %+v", body, got, skipped, want)
				}
			}
		}
	}
}

// TestPyprojectSendsWhatItCannotFindToTheFile writes a requirement across
// lines, so that no line of the file has it.
func TestPyprojectSendsWhatItCannotFindToTheFile(t *testing.T) {
	const text = "django>=4.2,<5"
	for i := 1; i < len(text); i++ {
		body := "[project]\ndependencies = [\"\"\"" + text[:i] + "\\\n" + text[i:] + "\"\"\"]\n"
		if got, skipped := pyproject([]byte(body)); skipped != "" || !slices.Equal(got, []entry{{text: text}}) {
			t.Errorf("pyproject(%q) = %+v, %q", body, got, skipped)
		}
	}
}

// constraints are what a Poetry table may give a dependency, and the version
// it asks for. One taken from somewhere else asks for none.
var constraints = map[string]string{
	`"^4.2"`: "^4.2", `"*"`: "*", `""`: "", `{version = "2.7.3", optional = true}`: "2.7.3",
	`{git = "https://example.com/mylib.git"}`: "", `{path = "../mylib"}`: "", `{version = 2}`: "", `2`: "",
	`[{version = "^1.0", python = "<3.10"}, {version = "^2.0", python = ">=3.10"}]`: "",
}

// TestPoetryReadsEveryTable writes the tables in both orders, with every
// constraint in each. They are read the project's first and the groups' by
// name, each by key, and the same key in two tables keeps two lines.
func TestPoetryReadsEveryTable(t *testing.T) {
	for a, wantA := range constraints {
		for b, wantB := range constraints {
			own := "[tool.poetry.dependencies]\nzope = " + a + "\n\"python\" = " + b + "\n"
			dev := "[tool.poetry.group.dev.dependencies]\nzope = " + b + "\n"
			ci := "[tool.poetry.group.ci.dependencies]\n# x = 1\nzope = " + a + "\n"
			for _, doc := range []struct {
				body           string
				own, dev, inCI int
			}{{own + dev + ci, 1, 4, 6}, {ci + dev + "[tool.ruff]\nzope = 1\n" + own, 8, 4, 1}} {
				want := []poetryDecl{
					{name: "python", constraint: wantB, line: doc.own + 2, runtime: true},
					{name: "zope", constraint: wantA, line: doc.own + 1},
					{name: "zope", constraint: wantA, line: doc.inCI + 2},
					{name: "zope", constraint: wantB, line: doc.dev + 1},
				}
				if got, skipped := poetry([]byte(doc.body)); skipped != "" || !slices.Equal(got, want) {
					t.Errorf("poetry(%q) = %+v, %q; want %+v", doc.body, got, skipped, want)
				}
			}
		}
	}
}

// TestPoetryDependenciesListsTheTablesInOrder holds that the project's own
// table is first and the groups' follow by name, each with what it holds.
func TestPoetryDependenciesListsTheTablesInOrder(t *testing.T) {
	groups := []string{"dev", "ci", "test", "a.b"}
	for i := range len(groups) + 1 {
		var doc poetryDoc
		doc.Tool.Poetry.Dependencies = map[string]toml.Primitive{"own": {}}
		doc.Tool.Poetry.Group = map[string]struct {
			Dependencies map[string]toml.Primitive `toml:"dependencies"`
		}{}
		want := []string{"tool.poetry.dependencies own"}
		for _, g := range slices.Sorted(slices.Values(groups[:i])) {
			entry := doc.Tool.Poetry.Group[g]
			entry.Dependencies = map[string]toml.Primitive{"in " + g: {}}
			doc.Tool.Poetry.Group[g] = entry
			want = append(want, "tool.poetry.group."+g+".dependencies in "+g)
		}
		var got []string
		for _, tb := range poetryDependencies(doc) {
			got = append(got, tb.name+" "+strings.Join(slices.Collect(maps.Keys(tb.deps)), ","))
		}
		if !slices.Equal(got, want) {
			t.Errorf("poetryDependencies of %q = %q; want %q", groups[:i], got, want)
		}
	}
}

// TestPoetryLinesFindsEveryKey writes a key in every table and spelling, and
// holds that it is found under its table and nowhere else.
func TestPoetryLinesFindsEveryKey(t *testing.T) {
	for _, before := range []string{"", "\n\n", "# a = 1\n", "[project]\nname = \"demo\"\n"} {
		for _, header := range []string{"tool.poetry.dependencies", "tool.poetry.group.dev.dependencies", "x"} {
			for _, written := range []string{"django", "\"django\"", "'django'", "  django"} {
				for _, equals := range []string{"=", " = "} {
					body := before + "[" + header + "]\n\n" + written + equals + "\"==4.2\"\nnot a key\n = 1\n"
					want := map[string]int{header + ".django": strings.Count(before, "\n") + 3}
					if strings.Contains(before, "name") {
						want["project.name"] = 2
					}
					if strings.Contains(before, "#") {
						want[".# a"] = 1
					}
					if got := poetryLines([]byte(body)); !maps.Equal(got, want) {
						t.Errorf("poetryLines(%q) = %v; want %v", body, got, want)
					}
				}
			}
		}
	}
}

// poetries are requirements in Poetry's own dialect, in the order their keys
// are read.
var poetries = []asked{
	{"apache-airflow", "2.7.3", "2.7.3", "2.7.4"}, {"django", "^4.2", "4.2", "5"}, {"numpy", "~1.14.0", "1.14.0", "1.15"},
	{"python", "^3.9", "3.9", "4"}, {"python", ">=3.9", "", ""}, {"six", "*", "", ""},
}

// TestReadPoetryAnswersEveryDependency writes every two of them in a table.
func TestReadPoetryAnswersEveryDependency(t *testing.T) {
	for i, a := range poetries {
		for _, b := range poetries[i+1:] {
			if a.name == b.name {
				continue
			}
			body := "[tool.poetry.dependencies]\n" + b.name + " = \"" + b.spec + "\"\n" + a.name + " = \"" + a.spec + "\"\n"
			wantDs, wantUs := answered("a/pyproject.toml", []asked{a, b}, []int{3, 2})
			ds, us, skipped := readPoetry("a/pyproject.toml", []byte(body))
			if skipped != "" || !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
				t.Errorf("readPoetry(%q) = %+v, %+v, %q; want %+v, %+v", body, ds, us, skipped, wantDs, wantUs)
			}
		}
	}
}

// TestExtractReadsAManifestByItsName gives the same directory's two kinds of
// file their requirements. A pyproject.toml may declare in both of its ways
// at once, and Poetry's come after.
func TestExtractReadsAManifestByItsName(t *testing.T) {
	for _, a := range pep508s {
		for _, dir := range []string{"", "app/"} {
			if a.name != "python" {
				path := dir + "requirements.txt"
				wantDs, wantUs := answered(path, []asked{a}, []int{2})
				ds, us, skipped := Extract(path, []byte("[project\n"+a.name+a.spec+"\n"))
				if skipped != "" || !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
					t.Errorf("Extract(%q) of %+v = %+v, %+v, %q; want %+v, %+v", path, a, ds, us, skipped, wantDs, wantUs)
				}
			}
			for _, b := range poetries {
				path := dir + "pyproject.toml"
				wantDs, wantUs := answered(path, []asked{a, b}, []int{4, 2})
				list := "dependencies = [\"" + a.name + a.spec + "\"]"
				if a.name == "python" {
					list = "requires-python = \"" + a.spec + "\""
				}
				ds, us, skipped := Extract(path, []byte("[tool.poetry.dependencies]\n"+b.name+" = \""+b.spec+"\"\n[project]\n"+list+"\n"))
				if skipped != "" || !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
					t.Errorf("Extract(%q) of %+v and %+v = %+v, %+v, %q; want %+v, %+v", path, a, b, ds, us, skipped, wantDs, wantUs)
				}
			}
		}
	}
}

// TestExtractReadsAWholePyprojectOrNothing holds that one table of a shape
// it should not have, or one line that is not TOML, sets aside a file
// whatever else is in it, in whichever way that was declared.
func TestExtractReadsAWholePyprojectOrNothing(t *testing.T) {
	parts := []string{
		"", "[project.optional-dependencies]\nweb = [\"wagtail~=5.2.0\"]\n", "[tool.poetry.group.a.dependencies]\ndjango = \"^4.2\"\n",
	}
	broken := map[string]string{
		"[broken\n":                               decl.NotTOML,
		"[a]\nb = \n":                             decl.NotTOML,
		"[a]\nb = \"c\n":                          decl.NotTOML,
		"[project]\nrequires-python = 3\n":        decl.Shape,
		"[project]\ndependencies = \"django\"\n":  decl.Shape,
		"[project]\ndependencies = [4]\n":         decl.Shape,
		"[dependency-groups]\ndev = \"pytest\"\n": decl.Shape,
		"[tool.poetry.group]\ndev = 3\n":          decl.Shape,
	}
	for _, part := range parts {
		for bad, want := range broken {
			body := part + bad
			ds, us, skipped := Extract("pyproject.toml", []byte(body))
			if ds != nil || us != nil || skipped != want {
				t.Errorf("Extract(%q) = %+v, %+v, %q; want nothing and %q", body, ds, us, skipped, want)
			}
		}
	}
	for body, want := range map[string]string{
		"project = 3\n": decl.Shape, "tool = 3\n": decl.Shape,
		"": "", "[project]\nname = \"demo\"\n": "", "[tool.ruff]\nline-length = 100\n": "",
	} {
		ds, us, skipped := Extract("pyproject.toml", []byte(body))
		if ds != nil || us != nil || skipped != want {
			t.Errorf("Extract(%q) = %+v, %+v, %q; want nothing and %q", body, ds, us, skipped, want)
		}
	}
}

// TestMatchesTheNamesAndTheDirectory joins every directory with every name:
// a pyproject.toml is one anywhere, and a text file is one by its own name
// or by the directory it sits in.
func TestMatchesTheNamesAndTheDirectory(t *testing.T) {
	dirs := map[string]bool{
		"": false, "src/": false, "docs/": false, "requirements/": true, "app/requirements/": true,
		"requirements/old/": false, "requirements-old/": false,
	}
	files := []struct {
		name             string
		always, inTheirs bool
	}{
		{"pyproject.toml", true, true},
		{"requirements.txt", true, true}, {"requirements-dev.txt", true, true}, {"requirements_test.txt", true, true},
		{"base.txt", false, true}, {"dev.txt", false, true}, {"constraints.txt", false, true}, {"dev-requirements.txt", false, true},
		{"requirements.in", false, false}, {"setup.py", false, false}, {"poetry.lock", false, false},
		{"Pyproject.toml", false, false}, {"pyproject.toml.bak", false, false}, {"requirements", false, false},
	}
	for dir, theirs := range dirs {
		for _, f := range files {
			want := f.always || (theirs && f.inTheirs)
			if got := Matches(dir + f.name); got != want {
				t.Errorf("Matches(%q) = %v; want %v", dir+f.name, got, want)
			}
		}
		if Matches(dir) {
			t.Errorf("Matches(%q) = true", dir)
		}
	}
}
