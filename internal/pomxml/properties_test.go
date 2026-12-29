package pomxml

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

func TestMatchesTheOneName(t *testing.T) {
	for _, before := range []string{"", ".", "a", "app/"} {
		for _, name := range []string{"pom.xml", "Pom.xml", "pom.XML", "pom", "build.gradle", ""} {
			for _, after := range []string{"", ".bak", " "} {
				whole := before + name + after
				if got, want := Matches(whole), before == "" && name == "pom.xml" && after == ""; got != want {
					t.Errorf("Matches(%q) = %v; want %v", whole, got, want)
				}
			}
		}
	}
}

// TestLineAtCountsFromOne puts the offset at every byte of texts whose lines
// are known.
func TestLineAtCountsFromOne(t *testing.T) {
	for _, lines := range [][]string{{""}, {"", "", ""}, {"a", "", "bc", "é\r"}} {
		data := []byte(strings.Join(lines, "\n"))
		offset := 0
		for i, line := range lines {
			for range len(line) + 1 {
				if got := lineAt(data, int64(offset)); got != i+1 {
					t.Errorf("lineAt(%q, %d) = %d; want %d", data, offset, got, i+1)
				}
				offset++
			}
		}
	}
}

// elements are names an element of a POM may have, for building every path
// of up to four of them.
var elements = []string{"project", "properties", "parent", "dependencies", "dependency", "profile"}

func paths() [][]string {
	all := [][]string{{}}
	level := [][]string{{}}
	for range 4 {
		var next [][]string
		for _, path := range level {
			for _, e := range elements {
				next = append(next, append(slices.Clone(path), e))
			}
		}
		all = append(all, next...)
		level = next
	}
	return all
}

func TestNamesIsTheParentOrADependency(t *testing.T) {
	for _, path := range paths() {
		joined := "/" + strings.Join(path, "/")
		want := strings.HasSuffix(joined, "/project/parent") || strings.HasSuffix(joined, "/dependencies/dependency")
		if got := names(path); got != want {
			t.Errorf("names(%q) = %v; want %v", joined, got, want)
		}
	}
}

func TestSetsIsAChildOfTheProjectsOwnProperties(t *testing.T) {
	for _, path := range paths() {
		joined := strings.Join(path, "/")
		rest, under := strings.CutPrefix(joined, "project/properties/")
		want := under && !strings.Contains(rest, "/")
		if got := sets(path); got != want {
			t.Errorf("sets(%q) = %v; want %v", joined, got, want)
		}
	}
}

// TestPropertyIsAReferenceAndNothingElse writes a reference to every name,
// and surrounds it.
func TestPropertyIsAReferenceAndNothingElse(t *testing.T) {
	for _, name := range []string{"v", "spring.version", "a-b", "", "$", "${v"} {
		if got, ok := property("${" + name + "}"); got != name || !ok {
			t.Errorf("property(%q) = %q, %v; want %q", "${"+name+"}", got, ok, name)
		}
		for _, v := range []string{name, "${" + name, "1.${" + name + "}", "${" + name + "}-SNAPSHOT", "${" + name + "}}", "{" + name + "}"} {
			if got, ok := property(v); got != "" || ok {
				t.Errorf("property(%q) = %q, %v; want none", v, got, ok)
			}
		}
	}
}

// Why a dependency names no version here.
const (
	fromParent   = "names no version here, so the POM it inherits from decides"
	fromProperty = "takes its version from a property this file does not settle"
	newest       = "asks for whatever is newest, not a version"
	aRange       = "names a range of versions rather than one, so the build decides which one"
)

// asked are versions as they may be written, and the reason each names none.
var asked = map[string]string{
	"1.2.17": "", "5.6.15.Final": "", "LATEST-1": "", "latest": "", "$v": "",
	"": fromParent, "LATEST": newest, "RELEASE": newest,
	"[1.0,2.0)": aRange, "[1.0]": aRange, "(,1.0]": aRange, "1.0,2.0": aRange,
	"${unset}": fromProperty, "1.${minor}": fromProperty, "${v}-SNAPSHOT": fromProperty, "${v": fromProperty, "[${v},2)": fromProperty,
}

// TestResolveReadsAVersionOrSaysWhyThereIsNone holds that a version reads the
// same written in place and through a property this file sets, and that the
// properties are left as they were.
func TestResolveReadsAVersionOrSaysWhyThereIsNone(t *testing.T) {
	for text, reason := range asked {
		want := text
		if reason != "" {
			want = ""
		}
		for _, around := range []string{"", " ", "\n\t"} {
			props := map[string]string{"v": around + text + around, "other": "9.9"}
			before := maps.Clone(props)
			for _, written := range []string{text, "${v}"} {
				if v, got := resolve(around+written+around, props); v != want || got != reason {
					t.Errorf("resolve(%q) with v %q = %q, %q; want %q, %q", written, text, v, got, want, reason)
				}
			}
			if !maps.Equal(props, before) {
				t.Errorf("resolve changed %q to %q", before, props)
			}
		}
	}
}

// block is a piece of a POM, with the artifacts and properties it holds. The
// lines of the artifacts are counted from the first of the block.
type block struct {
	text   string
	coords []coord
	props  map[string]string
}

// artifacts writes one artifact in every shape under an element, the lines
// counted from the element's own.
func artifacts(element string) []block {
	open, end := "<"+element+">", "</"+element+">\n"
	return []block{
		{open + "\n<groupId>g</groupId>\n<artifactId>a</artifactId>\n<version>1.0</version>\n" + end,
			[]coord{{"g", "a", "1.0", 4}}, nil},
		{open + "<version>\n ${v}\n</version><artifactId> a </artifactId>\n<groupId>g<!-- x --></groupId>" + end,
			[]coord{{"g", "a", "${v}", 1}}, nil},
		// With no version, the line is the one it was named on.
		{open + "\n<groupId>g</groupId>\n<artifactId>a<x>b</x></artifactId>\n" + end,
			[]coord{{"g", "a", "", 1}}, nil},
		// What an exclusion names is not the dependency's own.
		{open + "\n<exclusions><exclusion><groupId>x</groupId><version>9</version></exclusion></exclusions>\n<version>2.0</version>\n" + end,
			[]coord{{"", "", "2.0", 3}}, nil},
		{open + end, []coord{{"", "", "", 1}}, nil},
	}
}

// blocks are what may stand in a project, each on lines of its own.
func blocks() []block {
	out := []block{
		{"<modelVersion>4.0.0</modelVersion>\n", nil, nil},
		{"<properties><v>1.2.3</v>\n<w.x> 4 </w.x></properties>\n", nil, map[string]string{"v": "1.2.3", "w.x": "4"}},
		{"<properties><v>5<!-- x --><y>6</y></v></properties>\n", nil, map[string]string{"v": "5"}},
		{"<profile><properties><v>9</v></properties></profile>\n", nil, nil},
		{"<build><parent><groupId>g</groupId></parent></build>\n", nil, nil},
		{"<dependency><groupId>g</groupId></dependency>\n", nil, nil},
	}
	out = append(out, artifacts("parent")...)
	for _, d := range artifacts("dependency") {
		for _, wrap := range []string{"", "dependencyManagement", "profile"} {
			open, end := "<dependencies>", "</dependencies>\n"
			if wrap != "" {
				open, end = "<"+wrap+">"+open, "</dependencies></"+wrap+">\n"
			}
			out = append(out, block{open + d.text + end, d.coords, nil})
		}
	}
	return out
}

// TestParseGathersArtifactsAndProperties writes every block above every
// other, with a byte order mark, in another encoding, and in neither.
func TestParseGathersArtifactsAndProperties(t *testing.T) {
	const (
		utf8Top  = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<project xmlns=\"http://maven.apache.org/POM/4.0.0\">\n"
		latinTop = "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?>\n<project><!-- \xe9 -->\n"
	)
	for _, a := range blocks() {
		for _, b := range blocks() {
			var want []coord
			for _, c := range a.coords {
				c.line += 2
				want = append(want, c)
			}
			for _, c := range b.coords {
				c.line += 2 + strings.Count(a.text, "\n")
				want = append(want, c)
			}
			// The last to set a property is the one that says what it is.
			props := map[string]string{}
			maps.Copy(props, a.props)
			maps.Copy(props, b.props)
			for _, top := range []string{utf8Top, "\xef\xbb\xbf" + utf8Top, latinTop} {
				body := top + a.text + b.text + "</project>\n"
				coords, got, skipped := parse([]byte(body))
				if skipped != "" || !slices.Equal(coords, want) || !maps.Equal(got, props) {
					t.Errorf("parse(%q) = %+v, %q, %q; want %+v, %q", body, coords, got, skipped, want, props)
				}
			}
		}
	}
}

// TestParseIsWholeOrNothing cuts a document at every byte. Until something
// is written it is an empty one, and after that it is one only when all of
// it is there.
func TestParseIsWholeOrNothing(t *testing.T) {
	const whole = "<project><parent><groupId>g</groupId><version>1</version></parent><properties><v>1</v></properties>" +
		"<dependencies><dependency><groupId>g<x>y</x></groupId></dependency></dependencies></project>"
	for i := range len(whole) {
		want := decl.NotXML
		if i == 0 {
			want = ""
		}
		coords, props, skipped := parse([]byte(whole[:i]))
		if len(coords) != 0 || len(props) != 0 || skipped != want {
			t.Errorf("parse(%q) = %+v, %q, %q; want nothing and %q", whole[:i], coords, props, skipped, want)
		}
	}
	for _, broken := range []string{"<project></module>", "<project><properties><v><x></v></properties></project>", "<project>&nope;</project>"} {
		if coords, props, skipped := parse([]byte(broken)); coords != nil || props != nil || skipped != decl.NotXML {
			t.Errorf("parse(%q) = %+v, %q, %q; want %q alone", broken, coords, props, skipped, decl.NotXML)
		}
	}
}

// TestExtractDeclaresWhatHasAGroupAndAnArtifact gives a parent and a
// dependency every version, above the properties they may use.
func TestExtractDeclaresWhatHasAGroupAndAnArtifact(t *testing.T) {
	for _, group := range []string{"", "org.x"} {
		for _, artifact := range []string{"", "core"} {
			for text, reason := range asked {
				body := "<project>\n<parent>\n<groupId>" + group + "</groupId>\n<artifactId>" + artifact + "</artifactId>\n<version>" + text + "</version></parent>\n" +
					"<dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId>\n<version>${set}</version></dependency></dependencies>\n" +
					"<properties><set>3.4</set></properties></project>"
				var ds []decl.Decl
				var us []decl.Unreadable
				if group != "" && artifact != "" {
					src := decl.Source{File: "app/pom.xml", Line: 5}
					if reason == "" {
						ds = append(ds, decl.Decl{Ecosystem: "maven", Product: "org.x/core", Version: text, Source: src})
					} else {
						us = append(us, decl.Unreadable{Ecosystem: "maven", Product: "org.x/core", Text: text, Reason: reason, Moving: true, Source: src})
					}
				}
				ds = append(ds, decl.Decl{Ecosystem: "maven", Product: "g/a", Version: "3.4", Source: decl.Source{File: "app/pom.xml", Line: 7}})
				gotDs, gotUs, skipped := Extract("app/pom.xml", []byte(body))
				if skipped != "" || !slices.Equal(gotDs, ds) || !slices.Equal(gotUs, us) {
					t.Errorf("Extract(%q) = %+v, %+v, %q; want %+v, %+v", body, gotDs, gotUs, skipped, ds, us)
				}
				// The same file with its end missing declares nothing at all.
				cut := strings.TrimSuffix(body, "</project>")
				if gotDs, gotUs, skipped := Extract("app/pom.xml", []byte(cut)); gotDs != nil || gotUs != nil || skipped != decl.NotXML {
					t.Errorf("Extract(%q) = %+v, %+v, %q; want %q alone", cut, gotDs, gotUs, skipped, decl.NotXML)
				}
			}
		}
	}
}
