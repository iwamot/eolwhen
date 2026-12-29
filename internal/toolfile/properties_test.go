package toolfile

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/iwamot/eolwhen/internal/decl"
)

// key is what a tool is listed under, and what it names: a tool of its own,
// a package of a registry, or nothing where product is empty.
type key struct{ text, ecosystem, product string }

// registries are mise's backends and the purl type each one's names belong
// to. An empty one names no registry to look a name up in.
var registries = map[string]string{
	"aqua": "github", "github": "github", "ubi": "github", "cargo": "cargo", "conda": "conda", "dotnet": "nuget",
	"gem": "gem", "go": "golang", "npm": "npm", "pipx": "pypi", "spm": "swift",
	"vfox": "", "asdf": "", "http": "", "gitlab": "", "s3": "", "NPM": "", "": "",
}

// keys are bare names and every backend with every name.
func keys() []key {
	names := []string{"node", "owner/repo", "github.com/x/y/v2", "@types/node", "ns:name"}
	out := []key{{"go", "", "go"}, {"node", "", "node"}, {"jq", "", "jq"}}
	for _, name := range names {
		out = append(out, key{"core:" + name, "", name})
		for backend, ecosystem := range registries {
			k := key{text: backend + ":" + name}
			if ecosystem != "" {
				k.ecosystem, k.product = ecosystem, name
			}
			out = append(out, k)
		}
	}
	for backend := range registries {
		out = append(out, key{text: backend + ":"})
	}
	return append(out, key{text: "core:"})
}

// TestBackendReadsTheRegistryOffTheFront covers every backend there is with
// names that hold colons, slashes and signs of their own, and with options
// after the name.
func TestBackendReadsTheRegistryOffTheFront(t *testing.T) {
	for _, k := range keys() {
		for _, options := range []string{"", "[exe=rg]", "[tags=a:b,exe=x]"} {
			ecosystem, name, ok := backend(k.text + options)
			if ecosystem != k.ecosystem || name != k.product || ok != (k.product != "") {
				t.Errorf("backend(%q) = %q, %q, %v; want %q, %q", k.text+options, ecosystem, name, ok, k.ecosystem, k.product)
			}
		}
	}
}

// pin is a version as it is written, and what it comes to: a version, or
// the reason there is none.
type pin struct {
	text, version, reason string
	moving                bool
}

const (
	newest   = "names a moving target, not a version"
	resolved = "leaves the version for mise to resolve"
)

var pins = []pin{
	{"1.27.1", "1.27.1", "", false}, {"v2.8.4", "2.8.4", "", false}, {"20", "20", "", false}, {"1.0.0-rc.1", "1.0.0-rc.1", "", false},
	{"latest", "", newest, true}, {"lts", "", newest, true}, {"stable", "", newest, true}, {"lts-jod", "", newest, true},
	{"system", "", "defers to whatever is installed", true},
	{"ref:main", "", resolved, true}, {"prefix:1.27", "", resolved, true}, {"sub-2:lts", "", resolved, true}, {"1:2", "", resolved, true},
	{"anaconda3-2021.05", "", "is not a version", false}, {"v", "", "is not a version", false}, {"ltsx", "", "is not a version", false},
}

func TestReasonSaysWhereTheVersionIs(t *testing.T) {
	for _, p := range pins {
		if p.reason == "" {
			continue
		}
		if got, moving := reason(p.text); got != p.reason || moving != p.moving {
			t.Errorf("reason(%q) = %q, %v; want %q, %v", p.text, got, moving, p.reason, p.moving)
		}
	}
}

// TestReadIsADeclarationOrTheReasonThereIsNone gives every version to a tool
// and to a package.
func TestReadIsADeclarationOrTheReasonThereIsNone(t *testing.T) {
	src := decl.Source{File: "mise.toml", Line: 3}
	for _, k := range []key{{"", "", "node"}, {"", "npm", "typescript"}} {
		for _, p := range pins {
			var wantD decl.Decl
			var wantU decl.Unreadable
			if p.version != "" {
				wantD = decl.Decl{Ecosystem: k.ecosystem, Product: k.product, Version: p.version, Source: src}
			} else {
				wantU = decl.Unreadable{Source: src, Ecosystem: k.ecosystem, Product: k.product, Text: p.text, Reason: p.reason, Moving: p.moving}
			}
			if d, u, ok := read(k.ecosystem, k.product, p.text, src); d != wantD || u != wantU || ok != (p.version != "") {
				t.Errorf("read(%q, %q, %q) = %+v, %+v, %v; want %+v, %+v", k.ecosystem, k.product, p.text, d, u, ok, wantD, wantU)
			}
		}
	}
}

// decode reads one TOML value.
func decode(t *testing.T, text string) (toml.MetaData, toml.Primitive) {
	t.Helper()
	var doc struct{ Tool toml.Primitive }
	md, err := toml.Decode("tool = "+text, &doc)
	if err != nil {
		t.Fatal(err)
	}
	return md, doc.Tool
}

// singles are the ways one version is written, and what mise takes each as.
func singles() map[string]string {
	out := map[string]string{
		"20": "", "true": "", "{}": "", "[]": "", "[\"20\"]": "", "\"\"": "",
		"{ version = \"\" }": "", "{ version = 20 }": "", "{ os = [\"linux\"] }": "",
	}
	for _, p := range pins {
		one := "\"" + p.text + "\""
		out[one] = p.text
		out["{ version = "+one+" }"] = p.text
		out["{ os = [\"linux\"], version = "+one+" }"] = p.text
		for _, word := range []string{"prefix", "ref", "path"} {
			out["{ "+word+" = "+one+" }"] = word + ":" + p.text
		}
	}
	return out
}

func TestVersionOfReadsAStringOrATable(t *testing.T) {
	for text, want := range singles() {
		if md, p := decode(t, text); versionOf(md, p) != want {
			t.Errorf("versionOf(%s) = %q; want %q", text, versionOf(md, p), want)
		}
	}
}

// TestVersionsOfReadsOneOrAList writes every single alone and in lists with
// every other.
func TestVersionsOfReadsOneOrAList(t *testing.T) {
	check := func(text string, versions ...string) {
		t.Helper()
		want := slices.DeleteFunc(versions, func(v string) bool { return v == "" })
		if md, p := decode(t, text); !slices.Equal(versionsOf(md, p), want) {
			t.Errorf("versionsOf(%s) = %q; want %q", text, versionsOf(md, p), want)
		}
	}
	check("[]")
	for a, first := range singles() {
		if !strings.HasPrefix(a, "[") {
			check(a, first)
		}
		check("["+a+"]", first)
		for b, second := range singles() {
			check("["+a+", "+b+"]", first, second)
		}
	}
}

// TestKeyOfIsWhatStandsBeforeTheEqualsSign writes keys with and without
// quotes, and with an equals sign inside the quotes and in the value.
func TestKeyOfIsWhatStandsBeforeTheEqualsSign(t *testing.T) {
	for _, equals := range []string{"=", " = ", "\t="} {
		for _, value := range []string{`"20"`, `{ version = "20" }`, `"a=b"`} {
			for _, name := range []string{"node", "npm:next", "npm:next[a=b,c=d]"} {
				for _, quote := range []string{"", `"`, `'`} {
					if quote == "" && name != "node" {
						continue
					}
					if line := quote + name + quote + equals + value; keyOf(line) != name {
						t.Errorf("keyOf(%q) = %q; want %q", line, keyOf(line), name)
					}
				}
			}
		}
	}
	for _, line := range []string{"", "node", "= 1", `"20",`, `"20"`, `"`, "]", "# node"} {
		if got := keyOf(line); got != "" {
			t.Errorf("keyOf(%q) = %q; want nothing", line, got)
		}
	}
}

// TestLineOfFindsTheKeysOfTheToolsTable writes a key in every spelling in the
// table and around it. Only the table's own lines are looked through.
func TestLineOfFindsTheKeysOfTheToolsTable(t *testing.T) {
	for _, before := range []string{"", "\n", "node = \"1\"\n", "[settings]\nnode = \"1\"\n"} {
		for _, name := range []string{"node", "npm:@types/node"} {
			for _, written := range []string{name, "\"" + name + "\"", "'" + name + "'", "\t" + name} {
				for i, equals := range []string{"=", " = "} {
					header := []string{"[tools]", "  [tools]  # what we use"}[i]
					body := before + header + "\n\n" + written + equals + "\"20\"\nbun = \"1\"\nno key\n= 1\n[env]\n" + written + equals + "\"x\"\n"
					at := strings.Count(before, "\n")
					want := map[string]int{name: at + 3, "bun": at + 4}
					if got := lineOf([]byte(body)); !maps.Equal(got, want) {
						t.Errorf("lineOf(%q) = %v; want %v", body, got, want)
					}
				}
			}
		}
	}
}

// TestInFileOrderIsByLineAndThenByName gives four names every choice of a
// line, or of none.
func TestInFileOrderIsByLineAndThenByName(t *testing.T) {
	names := []string{"bun", "go", "node", "zig"}
	for n := range 81 {
		lines, tools := map[string]int{}, map[string]toml.Primitive{}
		var keyed []string
		for i, name := range names {
			tools[name] = toml.Primitive{}
			choice := n / []int{1, 3, 9, 27}[i] % 3
			if choice > 0 {
				lines[name] = choice * 5
			}
			// A name with no line sorts behind every line.
			keyed = append(keyed, []string{"9", "05", "10"}[choice]+" "+name)
		}
		slices.Sort(keyed)
		var want []string
		for _, k := range keyed {
			want = append(want, strings.Fields(k)[1])
		}
		if got := inFileOrder(tools, lines); !slices.Equal(got, want) {
			t.Errorf("inFileOrder(%v) = %q; want %q", lines, got, want)
		}
	}
}

// TestExtractReadsAFileByItsName gives each of the names a body that is
// only read by its own reader.
func TestExtractReadsAFileByItsName(t *testing.T) {
	for _, dir := range []string{"", "tools/"} {
		for _, name := range []string{"mise.toml", ".mise.toml", ".tool-versions"} {
			path := dir + name
			body, broken := "[tools]\ngo = \"1.27.1\"\n", decl.NotTOML
			if name == ".tool-versions" {
				body, broken = "\ngo 1.27.1\n", ""
			}
			want := []decl.Decl{{Product: "go", Version: "1.27.1", Source: decl.Source{File: path, Line: 2}}}
			if ds, us, skipped := Extract(path, []byte(body)); !slices.Equal(ds, want) || us != nil || skipped != "" {
				t.Errorf("Extract(%q) = %+v, %+v, %q; want %+v", path, ds, us, skipped, want)
			}
			if ds, us, skipped := Extract(path, []byte("[tools\n")); ds != nil || us != nil || skipped != broken {
				t.Errorf("Extract(%q) of what is not TOML = %+v, %+v, %q; want %q", path, ds, us, skipped, broken)
			}
		}
	}
}

// answers is what a tool list should come to.
type answers struct {
	ds []decl.Decl
	us []decl.Unreadable
}

func (a *answers) add(k key, p pin, path string, line int) {
	if k.product == "" {
		return
	}
	src := decl.Source{File: path, Line: line}
	if p.version == "" {
		a.us = append(a.us, decl.Unreadable{Source: src, Ecosystem: k.ecosystem, Product: k.product, Text: p.text, Reason: p.reason, Moving: p.moving})
		return
	}
	a.ds = append(a.ds, decl.Decl{Ecosystem: k.ecosystem, Product: k.product, Version: p.version, Source: src})
}

func (a *answers) check(t *testing.T, fn extract, path, body, skipped string) {
	t.Helper()
	ds, us, why := fn(path, []byte(body))
	if why != skipped || !slices.Equal(ds, a.ds) || !slices.Equal(us, a.us) {
		t.Errorf("(%q, %q) = %+v, %+v, %q; want %+v, %+v, %q", path, body, ds, us, why, a.ds, a.us, skipped)
	}
}

// extract is the shape of the function under test.
type extract func(path string, data []byte) ([]decl.Decl, []decl.Unreadable, string)

// lineByLine gives toolVersions that shape, there being no file it sets
// aside.
func lineByLine(path string, data []byte) ([]decl.Decl, []decl.Unreadable, string) {
	ds, us := toolVersions(path, data)
	return ds, us, ""
}

// shapes are the ways mise takes the versions of a tool.
var shapes = []struct {
	write func(a, b pin) string
	holds int
}{
	{func(a, _ pin) string { return `"` + a.text + `"` }, 1},
	{func(a, _ pin) string { return `'` + a.text + `' # "9.9"` }, 1},
	{func(a, b pin) string { return `["` + a.text + `", "` + b.text + `"]` }, 2},
	{func(a, _ pin) string { return `{ version = "` + a.text + `", virtualenv = ".venv" }` }, 1},
	{func(a, b pin) string { return `[{ version = "` + a.text + `", os = ["linux"] }, "` + b.text + `"]` }, 2},
	{func(pin, pin) string { return `[]` }, 0},
	{func(pin, pin) string { return `127` }, 0},
	{func(pin, pin) string { return `{ virtualenv = ".venv" }` }, 0},
	{func(pin, pin) string { return `{ version = 127 }` }, 0},
}

// TestMiseTomlReadsEveryTool writes every key with every version in
// every shape, above another tool that sorts before it and between tables
// that list no tools.
func TestMiseTomlReadsEveryTool(t *testing.T) {
	const path = "tools/mise.toml"
	for _, k := range keys() {
		for i, p := range pins {
			q := pins[(i+5)%len(pins)]
			for _, s := range shapes {
				var want answers
				for _, v := range []pin{p, q}[:s.holds] {
					want.add(k, v, path, 5)
				}
				want.add(key{"actionlint", "", "actionlint"}, q, path, 7)
				want.check(t, miseToml, path, "[settings]\n\""+k.text+"\" = \"decoy\"\n\n[tools]\n\""+k.text+"\" = "+s.write(p, q)+
					"\n# a comment\nactionlint = \""+q.text+"\"\n[env]\n\""+k.text+"\" = \"decoy\"\n", "")
			}
		}
	}
}

// TestMiseTomlReadsDownTheFile lists tools in every order. A tool
// written as a table of its own has no line that is looked for, and comes
// after the ones that have, by name.
func TestMiseTomlReadsDownTheFile(t *testing.T) {
	tools := []string{"zig", "bun", "node", "go"}
	for _, a := range tools {
		for _, b := range tools {
			for _, c := range tools {
				for _, d := range tools {
					order := []string{a, b, c, d}
					if len(slices.Compact(slices.Sorted(slices.Values(order)))) != len(tools) {
						continue
					}
					var want answers
					for i, name := range order[:2] {
						want.add(key{name, "", name}, pins[0], "mise.toml", 5+i)
					}
					for _, name := range slices.Sorted(slices.Values(order[2:])) {
						want.add(key{name, "", name}, pins[1], "mise.toml", 0)
					}
					want.check(t, miseToml, "mise.toml", "[tools."+c+"]\nversion = \"v2.8.4\"\n\n[tools]\n"+
						a+" = \"1.27.1\"\n"+b+" = \"1.27.1\"\n[tools."+d+"]\nversion = \"v2.8.4\"\n", "")
				}
			}
		}
	}
}

// TestMiseTomlIsReadWholeOrNotAtAll puts a line that is not TOML after
// each tool.
func TestMiseTomlIsReadWholeOrNotAtAll(t *testing.T) {
	for _, tools := range []string{"", "[tools]\n", "[tools]\ngo = \"1.27.1\"\n", "min_version = \"2026.9.5\"\n"} {
		for _, bad := range []string{"[tools\n", "go = \n", "= 1\n", "go\n", "x = \"1\n"} {
			new(answers).check(t, miseToml, "mise.toml", tools+bad, decl.NotTOML)
		}
	}
	for _, empty := range []string{"", "\n", "# go = \"1.27.1\"\n", "[tools]\n", "min_version = \"2026.9.5\"\n", "[tasks]\ngo = \"1.27.1\"\n"} {
		new(answers).check(t, miseToml, "mise.toml", empty, "")
	}
}

// TestToolVersionsReadsEveryLine writes two versions of every tool
// on one line, above another, with a comment after them and lines that list
// no tool between. A colon is no backend to asdf, so a name with one is
// passed over, and no line sets the file aside.
func TestToolVersionsReadsEveryLine(t *testing.T) {
	const path = "sub/.tool-versions"
	for _, k := range keys() {
		if strings.Contains(k.text, ":") {
			k.product = ""
		}
		for i, p := range pins {
			q := pins[(i+5)%len(pins)]
			for _, between := range []string{"", "# ruby 2.6.2", "python", "[tools", "   "} {
				for _, space := range []string{" ", "\t", "  "} {
					for _, tail := range []string{"", " # old 1.0", "#old", " "} {
						var want answers
						want.add(k, p, path, 2)
						want.add(k, q, path, 2)
						want.add(key{"ruby", "", "ruby"}, q, path, 4)
						want.check(t, lineByLine, path, between+"\n"+k.text+space+p.text+space+q.text+tail+"\n"+between+"\n"+space+"ruby"+space+q.text, "")
					}
				}
			}
		}
	}
}

// TestMatchesTheThreeNamesAlone holds that no change to one of the names is
// a match, but for the one that makes another of them.
func TestMatchesTheThreeNamesAlone(t *testing.T) {
	names := []string{"mise.toml", ".mise.toml", ".tool-versions"}
	others := []string{"", "pyproject.toml", "mise.lock", "Mise.toml", "mise.local.toml"}
	for _, name := range names {
		if !Matches(name) {
			t.Errorf("Matches(%q) = false", name)
		}
		for i := range len(name) {
			others = append(others, name[:i], name[i+1:], name+name[i:])
		}
	}
	for _, other := range others {
		if Matches(other) != slices.Contains(names, other) {
			t.Errorf("Matches(%q) = %v", other, Matches(other))
		}
	}
}
