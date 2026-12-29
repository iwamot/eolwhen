package pomxml

import (
	"cmp"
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

// TestIdentifiesIsAFieldOfTheProject puts every field under every path.
func TestIdentifiesIsAFieldOfTheProject(t *testing.T) {
	for _, path := range paths() {
		for _, field := range []string{"groupId", "artifactId", "version", "name", "parent"} {
			want := slices.Equal(path, []string{"project"}) && field != "name" && field != "parent"
			if got := identifies(append(slices.Clone(path), field)); got != want {
				t.Errorf("identifies(%q, %q) = %v; want %v", path, field, got, want)
			}
		}
	}
}

// TestValueIsTheProjectsUnderItsNameAndAPropertyFirstWithout sets a name in
// every combination of the places it may be set.
func TestValueIsTheProjectsUnderItsNameAndAPropertyFirstWithout(t *testing.T) {
	for _, field := range []string{"version", "parent.version"} {
		for _, prefix := range []string{"", "project.", "pom."} {
			for _, own := range []string{"", "own"} {
				for _, property := range []string{"", "property"} {
					p := pom{props: map[string]string{"other": "x"}, own: map[string]string{"artifactId": "x"}}
					if own != "" {
						p.own[field] = own
					}
					if property != "" {
						p.props[prefix+field] = property
					}
					want := own
					if want == "" || (prefix == "" && property != "") {
						want = property
					}
					if got, ok := p.value(prefix + field); got != want || ok != (want != "") {
						t.Errorf("value(%q) with own %q and property %q = %q, %v; want %q", prefix+field, own, property, got, ok, want)
					}
				}
			}
		}
	}
}

// TestCoordinatesInheritTheGroupAndTheVersion leaves out every combination
// of the fields a project and its parent write.
func TestCoordinatesInheritTheGroupAndTheVersion(t *testing.T) {
	for _, group := range []string{"", "g"} {
		for _, version := range []string{"", "1"} {
			for _, parent := range []coord{{}, {group: "pg", artifact: "pa", version: "2"}, {group: "pg", artifact: "pa"}} {
				want := map[string]string{
					"groupId": cmp.Or(group, parent.group), "artifactId": "a", "version": cmp.Or(version, parent.version),
					"parent.groupId": parent.group, "parent.artifactId": parent.artifact, "parent.version": parent.version,
				}
				maps.DeleteFunc(want, func(_, v string) bool { return v == "" })
				got := coordinates(map[string]string{"groupId": group, "artifactId": "a", "version": version}, parent)
				if !maps.Equal(got, want) {
					t.Errorf("coordinates(%q, %q, %+v) = %q; want %q", group, version, parent, got, want)
				}
			}
		}
	}
}

// TestExpandStandsEachReferenceForItsValue joins every piece a text may be
// made of to every other, each coming to what it does on its own.
func TestExpandStandsEachReferenceForItsValue(t *testing.T) {
	p := pom{
		props: map[string]string{
			"v": "1.2", "empty": "", "chain": "${v}", "joined": "${chain}.${v}-${unset}",
			"self": "${self}", "there": "<${back}>", "back": "${there}",
		},
		own: map[string]string{"version": "9"},
	}
	pieces := map[string]string{
		"": "", "1.": "1.", "$v ": "$v ", "{v}": "{v}", "}": "}", " ": " ",
		"${v}": "1.2", "${empty}": "", "${chain}": "1.2", "${project.version}": "9",
		"${unset}": "${unset}", "${joined}": "1.2.1.2-${unset}", "${ v }": "${ v }", "${${v}": "${${v}",
		// One that comes back to itself is left where it does.
		"${self}": "${self}", "${there}": "<${there}>",
	}
	for a, first := range pieces {
		for b, second := range pieces {
			if got := p.expand(a + b); got != first+second {
				t.Errorf("expand(%q) = %q; want %q", a+b, got, first+second)
			}
		}
	}
	if got := p.expand("${v"); got != "${v" {
		t.Errorf("expand of a reference nothing closes = %q", got)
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
	"[1.0,2.0)": aRange, "[1.0],[2.0]": aRange, "[]": aRange, "(,1.0]": aRange, "1.0,2.0": aRange,
	"${unset}": fromProperty, "1.${minor}": fromProperty, "${unset}-SNAPSHOT": fromProperty, "${v": fromProperty, "[${unset},2)": fromProperty, "[${unset}]": fromProperty,
}

// TestResolveReadsAVersionOrSaysWhyThereIsNone holds that the space around a
// version is no part of it, and that a range of one version is that version.
func TestResolveReadsAVersionOrSaysWhyThereIsNone(t *testing.T) {
	for text, reason := range asked {
		want := text
		if reason != "" {
			want = ""
		}
		for _, around := range []string{"", " ", "\n\t"} {
			if v, got := resolve(around + text + around); v != want || got != reason {
				t.Errorf("resolve(%q) = %q, %q; want %q, %q", around+text+around, v, got, want, reason)
			}
		}
		if reason == "" {
			if v, got := resolve("[" + text + "]"); v != text || got != "" {
				t.Errorf("resolve(%q) = %q, %q; want %q", "["+text+"]", v, got, text)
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
	// own are the project's fields in it, and parent what a parent in it
	// leaves the project to refer to.
	own, parent map[string]string
}

// artifacts writes one artifact in every shape under an element, the lines
// counted from the element's own.
func artifacts(element string) []block {
	open, end := "<"+element+">", "</"+element+">\n"
	return []block{
		{open + "\n<groupId>g</groupId>\n<artifactId>a</artifactId>\n<version>1.0</version>\n" + end,
			[]coord{{"g", "a", "1.0", 4}}, nil, nil, nil},
		{open + "<version>\n ${v}\n</version><artifactId> a </artifactId>\n<groupId>g<!-- x --></groupId>" + end,
			[]coord{{"g", "a", "${v}", 1}}, nil, nil, nil},
		// With no version, the line is the one it was named on.
		{open + "\n<groupId>g</groupId>\n<artifactId>a<x>b</x></artifactId>\n" + end,
			[]coord{{"g", "a", "", 1}}, nil, nil, nil},
		// What an exclusion names is not the dependency's own.
		{open + "\n<exclusions><exclusion><groupId>x</groupId><version>9</version></exclusion></exclusions>\n<version>2.0</version>\n" + end,
			[]coord{{"", "", "2.0", 3}}, nil, nil, nil},
		{open + end, []coord{{"", "", "", 1}}, nil, nil, nil},
	}
}

// blocks are what may stand in a project, each on lines of its own.
func blocks() []block {
	out := []block{
		{"<modelVersion>4.0.0</modelVersion><name>&copy; x</name>\n", nil, nil, nil, nil},
		{"<version>\n7 </version><artifactId>p</artifactId>\n", nil, nil, map[string]string{"version": "7", "artifactId": "p"}, nil},
		{"<properties><v>1.2.3</v>\n<w.x> 4 </w.x></properties>\n", nil, map[string]string{"v": "1.2.3", "w.x": "4"}, nil, nil},
		{"<properties><v>5<!-- x --><y>6</y></v></properties>\n", nil, map[string]string{"v": "5"}, nil, nil},
		{"<profile><properties><v>9</v></properties></profile>\n", nil, nil, nil, nil},
		{"<build><parent><groupId>g</groupId></parent></build>\n", nil, nil, nil, nil},
		{"<dependency><groupId>g</groupId></dependency>\n", nil, nil, nil, nil},
	}
	for _, p := range artifacts("parent") {
		p.parent = coordinates(nil, p.coords[0])
		out = append(out, p)
	}
	for _, d := range artifacts("dependency") {
		for _, wrap := range []string{"", "dependencyManagement", "profile"} {
			open, end := "<dependencies>", "</dependencies>\n"
			if wrap != "" {
				open, end = "<"+wrap+">"+open, "</dependencies></"+wrap+">\n"
			}
			out = append(out, block{open + d.text + end, d.coords, nil, nil, nil})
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
			// The last parent is the one inherited from, and what the
			// project writes stands over it.
			own := map[string]string{}
			if b.parent != nil {
				maps.Copy(own, b.parent)
			} else {
				maps.Copy(own, a.parent)
			}
			maps.Copy(own, a.own)
			maps.Copy(own, b.own)
			for _, top := range []string{utf8Top, "\xef\xbb\xbf" + utf8Top, latinTop} {
				body := top + a.text + b.text + "</project>\n"
				got, skipped := parse([]byte(body))
				if skipped != "" || !slices.Equal(got.coords, want) || !maps.Equal(got.props, props) || !maps.Equal(got.own, own) {
					t.Errorf("parse(%q) = %+v, %q; want %+v, %q, %q", body, got, skipped, want, props, own)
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
		p, skipped := parse([]byte(whole[:i]))
		if len(p.coords)+len(p.props)+len(p.own) != 0 || skipped != want {
			t.Errorf("parse(%q) = %+v, %q; want nothing and %q", whole[:i], p, skipped, want)
		}
	}
	for _, broken := range []string{"<project></module>", "<project><properties><v><x></v></properties></project>", "<project>&nope;</project>"} {
		if p, skipped := parse([]byte(broken)); len(p.coords)+len(p.props)+len(p.own) != 0 || skipped != decl.NotXML {
			t.Errorf("parse(%q) = %+v, %q; want %q alone", broken, p, skipped, decl.NotXML)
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
