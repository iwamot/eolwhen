package runtimefile

import (
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/python"
	"github.com/iwamot/eolwhen/internal/span"
)

// file is one the package reads: the software it is about, and what its own
// writers put in front of a version.
type file struct {
	name, product string
	prefixes      []string
	settings      bool
	engine        func(string) (engine, version, reason string)
}

var files = []file{
	{".python-version", "python", nil, false, python.Read},
	{".nvmrc", "nodejs", []string{"node-", "nodejs-"}, true, nil},
	{".node-version", "nodejs", []string{"node-", "nodejs-"}, false, nil},
	{".ruby-version", "ruby", nil, false, engineOf},
	{".php-version", "php", nil, false, nil},
	{".go-version", "go", nil, false, nil},
	{".terraform-version", "terraform", nil, false, nil},
}

// engineOf reads which implementation of a language a line is of, for the
// lines the tests write.
func engineOf(s string) (engine, version, reason string) {
	engine, version = "ruby", s
	for _, name := range []string{"ruby", "jruby", "truffleruby"} {
		if rest, ok := strings.CutPrefix(s, name+"-"); ok {
			engine, version = name, rest
		}
	}
	if version == "head" {
		reason = branch
	}
	return engine, version, reason
}

// TestProductIsTheFilesOwn holds that a name is one of the files whole, and
// that no change to one is. A .java-version is not among them, since nine
// builds of Java are tracked and the file says which of them no more than
// the number in it does.
func TestProductIsTheFilesOwn(t *testing.T) {
	want := map[string]string{"go.mod": "go"}
	for _, f := range files {
		want[f.name] = f.product
	}
	names := []string{"", ".java-version", "package.json", "go.sum", "python-version", ".Python-Version"}
	for name := range want {
		names = append(names, name, "app/"+name)
		for i := range len(name) {
			names = append(names, name[:i], name[i+1:], name+name[i:])
		}
	}
	for _, name := range names {
		product, known := want[name]
		if got, ok := Product(name); got != product || ok != known {
			t.Errorf("Product(%q) = %q, %v; want %q, %v", name, got, ok, product, known)
		}
	}
}

// TestLookupFindsTheEntryOfAName holds that what comes back is the entry
// carrying the name, and that a name no entry carries has none.
func TestLookupFindsTheEntryOfAName(t *testing.T) {
	for _, name := range []string{
		".python-version", ".nvmrc", ".node-version", ".ruby-version", ".php-version", ".go-version", ".terraform-version", "go.mod",
	} {
		if i, ok := lookup(name); !ok || Files[i].Name != name {
			t.Errorf("lookup(%q) = %d, %v", name, i, ok)
		}
		for i := range len(name) {
			if _, ok := lookup(name[:i]); ok {
				t.Errorf("lookup(%q) is found", name[:i])
			}
		}
	}
}

// TestContentIsWhatIsInFrontOfAComment surrounds a text with every space and
// comment.
func TestContentIsWhatIsInFrontOfAComment(t *testing.T) {
	for _, text := range []string{"", "18", "lts/*", "a b", "x=y"} {
		for _, before := range []string{"", " ", "\t"} {
			for _, after := range []string{"", " ", "\r", "#", " # old", "#a#b"} {
				if got := content(before + text + after); got != text {
					t.Errorf("content(%q) = %q; want %q", before+text+after, got, text)
				}
			}
		}
	}
}

// TestSettingIsAPairWithAKey joins every key and value.
func TestSettingIsAPairWithAKey(t *testing.T) {
	for _, key := range []string{"", "flavor", "flavor "} {
		for _, equals := range []string{"", "=", " = ", "=="} {
			for _, value := range []string{"", "iojs", "a=b"} {
				line := strings.TrimSpace(key + equals + value)
				want := strings.Contains(line, "=") && !strings.HasPrefix(line, "=")
				if got := setting(line); got != want {
					t.Errorf("setting(%q) = %v; want %v", line, got, want)
				}
			}
		}
	}
}

// TestNormalizeTakesOffOneOfEach puts at most one of the file's prefixes, an
// lts/ and a v in front of a version, in the order they are written.
func TestNormalizeTakesOffOneOfEach(t *testing.T) {
	prefixes := []string{"node-", "nodejs-"}
	for _, prefix := range append(prefixes, "") {
		for _, lts := range []string{"", "lts/"} {
			for _, v := range []string{"", "v"} {
				for _, rest := range []string{"18.0.0", "hydrogen", "ruby-2.6", "*", ""} {
					if got := normalize(prefix+lts+v+rest, prefixes); got != rest {
						t.Errorf("normalize(%q) = %q; want %q", prefix+lts+v+rest, got, rest)
					}
				}
			}
		}
	}
	// Another file's prefix is part of the version.
	if got := normalize("node-18", nil); got != "node-18" {
		t.Errorf("normalize(%q) with no prefixes = %q", "node-18", got)
	}
}

// TestCodenameIsOneLowercaseWord puts every byte in a word.
func TestCodenameIsOneLowercaseWord(t *testing.T) {
	for b := range 256 {
		for _, word := range []string{string([]byte{byte(b)}), string([]byte{'a', byte(b), 'z'})} {
			if got, want := codename(word), b >= 'a' && b <= 'z'; got != want {
				t.Errorf("codename(%q) = %v; want %v", word, got, want)
			}
		}
	}
	for word, want := range map[string]bool{"": false, "latest": false, "latests": true, "hydrogen": true} {
		if got := codename(word); got != want {
			t.Errorf("codename(%q) = %v; want %v", word, got, want)
		}
	}
}

// TestLooksLikeVersionIsADigitInFront puts every byte in front of a text.
func TestLooksLikeVersionIsADigitInFront(t *testing.T) {
	for b := range 256 {
		for _, rest := range []string{"", ".9", "x"} {
			s := string([]byte{byte(b)}) + rest
			if got, want := looksLikeVersion(s), strings.ContainsRune("0123456789", rune(b)); got != want {
				t.Errorf("looksLikeVersion(%q) = %v; want %v", s, got, want)
			}
		}
	}
	if looksLikeVersion("") {
		t.Error("looksLikeVersion of nothing is true")
	}
}

// TestReasonSaysWhatIsFollowed holds that a word is followed only whole, and
// that a prefix takes anything after it.
func TestReasonSaysWhatIsFollowed(t *testing.T) {
	type answer struct {
		reason string
		moving bool
	}
	other := answer{bad, false}
	matching := answer{"names the newest release matching a pattern, not a version", true}
	want := map[string]answer{"": other, "anaconda3-2021.05": other, "LTS": other}
	for text, a := range map[string]answer{
		"lts": {newest, true}, "node": {newest, true}, "latest": {newest, true}, "stable": {newest, true},
		"min-required": {"defers to what the configuration requires", true}, "system": {"defers to whatever is installed", true},
	} {
		want[text], want[text+"x"], want["x"+text], want[text[:len(text)-1]] = a, other, other, other
	}
	for _, rest := range []string{"", "*", "latest", "^1.5", "hydrogen"} {
		want["lts/"+rest], want["latest:"+rest] = answer{newest, true}, matching
	}
	for text, a := range want {
		if got, moving := reason(text); got != a.reason || moving != a.moving {
			t.Errorf("reason(%q) = %q, %v; want %q, %v", text, got, moving, a.reason, a.moving)
		}
	}
}

// TestExtractReadsAFileByItsName gives every name the same body: a go.mod is
// read for its directive, any other for its lines, and a file that is none
// of them for nothing.
func TestExtractReadsAFileByItsName(t *testing.T) {
	const body = "1.2.3\ngo 1.16\n"
	for _, dir := range []string{"", "app/"} {
		for _, f := range files {
			path := dir + f.name
			ds, us := Extract(path, []byte(body))
			wantDs := []decl.Decl{{Product: f.product, Version: "1.2.3", Source: decl.Source{File: path, Line: 1}}}
			wantUs := []decl.Unreadable{{Source: decl.Source{File: path, Line: 2}, Product: f.product, Text: "go", Reason: bad}}
			if !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
				t.Errorf("Extract(%q) = %+v, %+v; want %+v, %+v", path, ds, us, wantDs, wantUs)
			}
		}
		path := dir + "go.mod"
		want := []decl.Decl{{Product: "go", Version: "1.16", Source: decl.Source{File: path, Line: 2}}}
		if ds, us := Extract(path, []byte(body)); !slices.Equal(ds, want) || us != nil {
			t.Errorf("Extract(%q) = %+v, %+v; want %+v", path, ds, us, want)
		}
		for _, other := range []string{".java-version", "package.json", "go.sum"} {
			if ds, us := Extract(dir+other, []byte(body)); ds != nil || us != nil {
				t.Errorf("Extract(%q) = %+v, %+v; want nothing", dir+other, ds, us)
			}
		}
	}
}

// line is what one line of a version file says, and what it comes to: a
// version, or the reason there is none, or neither.
type line struct {
	text            string
	version, reason string
	// product is another implementation the line names in the file's
	// place, and shown what is quoted where it is not the first word.
	product, shown string
	moving         bool
}

const (
	newest = "names a moving target, not a version"
	branch = "names a development build, not a version"
	bad    = "is not a version"
)

// linesOf are the lines a file may have, with what each means in that file.
func linesOf(f file) []line {
	var out []line
	versions := []string{"3.9.10", "18", "2.6.2", "1.0.0-rc.1"}
	for _, v := range versions {
		out = append(out, line{text: v, version: v}, line{text: "v" + v, version: v})
	}
	// A prefix is the file's own, and in any other file it is part of a
	// word that is no version.
	for _, p := range []string{"python-", "node-", "nodejs-", "ruby-", "php-", "go-", "terraform-", "iojs-"} {
		text := p + "18.0.0"
		if slices.Contains(f.prefixes, p) || (f.engine != nil && p == f.product+"-") {
			out = append(out, line{text: text, version: "18.0.0"}, line{text: p + "v18.0.0", version: "18.0.0"})
		} else {
			out = append(out, line{text: text, reason: bad})
		}
	}
	for _, text := range []string{"lts", "lts/*", "lts/latest", "lts/-1", "lts/", "node", "latest", "stable"} {
		out = append(out, line{text: text, reason: newest, moving: true})
	}
	out = append(out,
		line{text: "latest:^1.5", reason: "names the newest release matching a pattern, not a version", moving: true},
		line{text: "min-required", reason: "defers to what the configuration requires", moving: true},
		line{text: "system", reason: "defers to whatever is installed", moving: true},
		line{text: "anaconda3-2021.05", reason: bad}, line{text: "hydrogen", reason: bad}, line{text: "=iojs", reason: bad},
		// nvm's codename for a release line names the line.
		line{text: "lts/hydrogen", version: "hydrogen"}, line{text: "lts/iron", version: "iron"},
		line{text: "lts/Iron", reason: newest, moving: true},
	)
	// A pair is nvm's way to write a setting beside the version.
	pair := line{text: "flavor=iojs", reason: bad}
	if f.settings {
		pair = line{text: "flavor=iojs"}
	}
	out = append(out, pair)
	if f.product == "python" {
		out = append(out,
			line{text: "cpython@3.12.1", version: "3.12.1"}, line{text: "3.13t", version: "3.13"},
			line{text: "pypy3.10-7.3.12", version: "3.10-7.3.12", product: "pypy"})
	}
	if f.product == "ruby" {
		out = append(out,
			line{text: "jruby-9.4.8.0", version: "9.4.8.0", product: "jruby"},
			line{text: "truffleruby-24.1.0", version: "24.1.0", product: "truffleruby"},
			line{text: "ruby-head", shown: "head", reason: branch, moving: true},
			line{text: "jruby-head", shown: "head", reason: branch, product: "jruby", moving: true})
	}
	return append(out, line{}, line{text: "# 3.8"}, line{text: "   # 3.8"}, line{text: "\t"})
}

// TestVersionLinesReadsEveryLine writes every line there is above another one,
// with what may follow the version on it: a comment, held against it or
// not, and a second word, which the version managers do not read.
func TestVersionLinesReadsEveryLine(t *testing.T) {
	for _, f := range files {
		path := "app/" + f.name
		read := File{Name: f.name, Product: f.product, Prefixes: f.prefixes, Settings: f.settings, Engine: f.engine}
		all := linesOf(f)
		for i, a := range all {
			for _, b := range []line{all[(i+7)%len(all)], all[(i+16)%len(all)]} {
				for _, tail := range []string{"", " # legacy 2.7", "# legacy", " trailing 2.7", "  ", "\r"} {
					// What follows an empty line is not on it.
					if a.text == "" {
						tail = ""
					}
					var wantDs []decl.Decl
					var wantUs []decl.Unreadable
					for at, l := range []line{a, {}, b} {
						src := decl.Source{File: path, Line: at + 1}
						product := f.product
						if l.product != "" {
							product = l.product
						}
						shown := l.text
						if l.shown != "" {
							shown = l.shown
						}
						switch {
						case l.version != "":
							wantDs = append(wantDs, decl.Decl{Product: product, Version: l.version, Source: src})
						case l.reason != "":
							wantUs = append(wantUs, decl.Unreadable{Source: src, Product: product, Text: shown, Reason: l.reason, Moving: l.moving})
						}
					}
					if tail == " trailing 2.7" && a.version == "" && a.reason == "" {
						continue
					}
					body := " " + a.text + tail + "\n\n" + b.text
					// A byte order mark in front is no part of the first line.
					for _, body := range []string{body, "\ufeff" + body} {
						ds, us := versionLines(path, read, []byte(body))
						if !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
							t.Errorf("versionLines(%q, %q) = %+v, %+v; want %+v, %+v", path, body, ds, us, wantDs, wantUs)
						}
					}
				}
			}
		}
	}
}

// TestVersionLinesReadsARangeWhole writes a range with what may be around it.
// It is one line, spaces and all, in a file that may carry one, and a word
// that is no version in any other.
func TestVersionLinesReadsARangeWhole(t *testing.T) {
	ranges := map[string]span.Span{
		">=3.11,<3.12": {From: "3.11", Below: "3.12"}, ">= 3.11 , < 3.12": {From: "3.11", Below: "3.12"},
		"==3.12.*": {From: "3.12", Below: "3.13"}, "~=3.11.0": {From: "3.11.0", Below: "3.12"},
		">=3.11": {}, "!=3.12": {}, ">=3.11 <3.12": {}, "==": {},
	}
	for _, f := range Files[:len(Files)-1] {
		for text, admits := range ranges {
			for _, before := range []string{"\n", "\n ", "\ufeff\n"} {
				for _, after := range []string{"", "\r", " # uv reads this", "# uv"} {
					ds, us := versionLines("app/"+f.Name, f, []byte(before+text+after+"\n"))
					src := decl.Source{File: "app/" + f.Name, Line: 2}
					var wantDs []decl.Decl
					wantUs := []decl.Unreadable{{Source: src, Product: f.Product, Text: text, Reason: hostDecides, Moving: true}}
					switch {
					case f.Name != ".python-version":
						// An .nvmrc takes one with an = in it for a setting.
						if len(ds) != 0 || slices.ContainsFunc(us, func(u decl.Unreadable) bool { return u.Reason != bad }) {
							t.Errorf("versionLines(%q, %q) = %+v, %+v; want no version", f.Name, text, ds, us)
						}
						continue
					case admits != span.Span{}:
						wantDs, wantUs = []decl.Decl{{Product: "python", Version: text, Allows: admits, Source: src}}, nil
					}
					if !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
						t.Errorf("versionLines(%q, %q) = %+v, %+v; want %+v, %+v", f.Name, text, ds, us, wantDs, wantUs)
					}
				}
			}
		}
	}
}

// TestGoModReadsTheFirstDirective writes the directive with every space and
// comment go.mod allows, among the lines that are not it. The first one is
// the module's, and the toolchain is not read.
func TestGoModReadsTheFirstDirective(t *testing.T) {
	const path = "app/go.mod"
	others := []string{"", "module example.com/x", "going 1.21", "go", "// go 1.2", "toolchain go1.25.1", "require go 1.3"}
	for _, before := range others {
		for _, after := range append(others, "go 1.99") {
			for _, space := range []string{" ", "\t", "  "} {
				for _, tail := range []string{"", " // the oldest supported", "\t//", "\r"} {
					for v, reason := range map[string]string{
						"1.21.5": "", "1.16": "", "1.27rc1": "", "tip": bad, "v1.2": bad, "latest": newest, "system": "defers to whatever is installed",
					} {
						src := decl.Source{File: path, Line: 2}
						var wantDs []decl.Decl
						var wantUs []decl.Unreadable
						if reason == "" {
							wantDs = []decl.Decl{{Product: "go", Version: v, Source: src}}
						} else {
							wantUs = []decl.Unreadable{{Source: src, Product: "go", Text: v, Reason: reason, Moving: reason != bad}}
						}
						body := before + "\ngo" + space + v + tail + "\n" + after
						ds, us := goMod(path, []byte(body))
						if !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
							t.Errorf("goMod(%q) = %+v, %+v; want %+v, %+v", body, ds, us, wantDs, wantUs)
						}
					}
				}
			}
		}
		if ds, us := goMod(path, []byte(before)); ds != nil || us != nil {
			t.Errorf("goMod(%q) = %+v, %+v; want nothing", before, ds, us)
		}
	}
}
