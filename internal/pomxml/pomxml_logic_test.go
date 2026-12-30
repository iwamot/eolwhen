package pomxml

import (
	"encoding/xml"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/xmlfile"
)

// The most a text may grow to, and one more.
var (
	full = strings.Repeat("a", 4096)
	over = strings.Repeat("a", 4097)
)

// The tokens of a dependency and of what comes after it.
var dependencyTokens = []xmlfile.Token{
	{Token: xml.StartElement{Name: xml.Name{Local: "dependency"}}, Line: 1},
	{Token: xml.StartElement{Name: xml.Name{Local: "groupId"}}, Line: 2},
	{Token: xml.CharData(" g "), Line: 2},
	{Token: xml.EndElement{Name: xml.Name{Local: "groupId"}}, Line: 2},
	{Token: xml.StartElement{Name: xml.Name{Local: "artifactId"}}, Line: 3},
	{Token: xml.CharData("a"), Line: 3},
	{Token: xml.EndElement{Name: xml.Name{Local: "artifactId"}}, Line: 3},
	{Token: xml.StartElement{Name: xml.Name{Local: "exclusions"}}, Line: 4},
	{Token: xml.StartElement{Name: xml.Name{Local: "groupId"}}, Line: 5},
	{Token: xml.CharData("other"), Line: 5},
	{Token: xml.EndElement{Name: xml.Name{Local: "groupId"}}, Line: 5},
	{Token: xml.EndElement{Name: xml.Name{Local: "exclusions"}}, Line: 6},
	{Token: xml.StartElement{Name: xml.Name{Local: "version"}}, Line: 7},
	{Token: xml.CharData("1.0"), Line: 7},
	{Token: xml.EndElement{Name: xml.Name{Local: "version"}}, Line: 8},
	{Token: xml.EndElement{Name: xml.Name{Local: "dependency"}}, Line: 9},
	{Token: xml.CharData("\n"), Line: 10},
}

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"pom.xml", true}, {"a.pom", false}, {"POM.xml", false}, {"", false},
	} {
		if got := Matches(tt.name); got != tt.want {
			t.Errorf("Matches(%q) = %v, want %v", tt.name, got, tt.want)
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
		{"pom.xml", []byte(`<project>
  <parent>
    <groupId>org.springframework.boot</groupId>
    <artifactId>spring-boot-starter-parent</artifactId>
    <version>2.7.0</version>
  </parent>
  <dependencies>
    <dependency>
      <groupId>org.apache.tomcat</groupId>
      <artifactId>tomcat-${kind}</artifactId>
      <version>${tomcat.version}</version>
    </dependency>
    <dependency>
      <groupId>${project.groupId}</groupId>
      <artifactId>x</artifactId>
      <version>${project.version}</version>
    </dependency>
    <dependency>
      <groupId>junit</groupId>
      <artifactId>junit</artifactId>
    </dependency>
  </dependencies>
  <properties>
    <tomcat.version>${tomcat.line}.1</tomcat.version>
    <tomcat.line>9.0</tomcat.line>
    <kind>api</kind>
  </properties>
</project>`),
			[]decl.Decl{
				{Ecosystem: "maven", Product: "org.springframework.boot/spring-boot-starter-parent", Version: "2.7.0", Source: decl.Source{File: "pom.xml", Line: 5}},
				{Ecosystem: "maven", Product: "org.apache.tomcat/tomcat-api", Version: "9.0.1", Source: decl.Source{File: "pom.xml", Line: 11}},
				{Ecosystem: "maven", Product: "org.springframework.boot/x", Version: "2.7.0", Source: decl.Source{File: "pom.xml", Line: 16}},
			},
			[]decl.Unreadable{{Ecosystem: "maven", Product: "junit/junit", Reason: "names no version here, so the POM it inherits from decides", Moving: true, Source: decl.Source{File: "pom.xml", Line: 18}}}, ""},
		{"pom.xml", []byte("<project/>"), nil, nil, ""},
		{"pom.xml", nil, nil, nil, ""},
		{"pom.xml", []byte("<project>"), nil, nil, "not XML"},
	} {
		if ds, us, skipped := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %s) = %+v, %+v, %q, want %+v, %+v, %q", tt.file, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestDependency(t *testing.T) {
	for _, tt := range []struct {
		file   string
		c      coord
		values map[string]string
		ds     []decl.Decl
		us     []decl.Unreadable
	}{
		{"p", coord{"${g}", "a", " [${v}] ", 3}, map[string]string{"g": "org", "v": "1.2"}, []decl.Decl{{Ecosystem: "maven", Product: "org/a", Version: "1.2", Source: decl.Source{File: "p", Line: 3}}}, nil},
		{"p", coord{"g", "a", "${v}", 3}, nil, nil, []decl.Unreadable{{Ecosystem: "maven", Product: "g/a", Text: "${v}", Reason: "takes its version from a property this file does not settle", Moving: true, Source: decl.Source{File: "p", Line: 3}}}},
		{"p", coord{"${g}", "a", "1", 3}, map[string]string{"g": ""}, nil, nil},
		{"p", coord{"g", "", "1", 3}, nil, nil, nil},
		{"p", coord{}, nil, nil, nil},
	} {
		if ds, us := dependency(tt.file, tt.c, tt.values); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("dependency(%q, %+v, %q) = %+v, %+v, want %+v, %+v", tt.file, tt.c, tt.values, ds, us, tt.ds, tt.us)
		}
	}
}

// The forms are those the POM reference gives for a version.
func TestResolve(t *testing.T) {
	for _, tt := range []struct{ version, v, reason string }{
		{" 1.2.3 ", "1.2.3", ""},
		{"1.2.3.RELEASE", "1.2.3.RELEASE", ""},
		{"[1.2]", "1.2", ""},
		{"", "", "names no version here, so the POM it inherits from decides"},
		{"  ", "", "names no version here, so the POM it inherits from decides"},
		{"1.${minor}", "", "takes its version from a property this file does not settle"},
		{"[${v}]", "", "takes its version from a property this file does not settle"},
		{"LATEST", "", "asks for whatever is newest, not a version"},
		{"RELEASE", "", "asks for whatever is newest, not a version"},
		{"[1.2,1.3)", "", "names a range of versions rather than one, so the build decides which one"},
		{"(,1.0]", "", "names a range of versions rather than one, so the build decides which one"},
		{"1,2", "", "names a range of versions rather than one, so the build decides which one"},
		{"[]", "", "names a range of versions rather than one, so the build decides which one"},
		{"[1 2]", "", "names a range of versions rather than one, so the build decides which one"},
	} {
		if v, reason := resolve(tt.version); v != tt.v || reason != tt.reason {
			t.Errorf("resolve(%q) = %q, %q, want %q, %q", tt.version, v, reason, tt.v, tt.reason)
		}
	}
}

func TestReferences(t *testing.T) {
	for _, tt := range []struct{ props, own, want map[string]string }{
		{map[string]string{"version": "p", "x": "1", "project.version": "q"}, map[string]string{"version": "2", "groupId": "g"}, map[string]string{
			"version": "p", "x": "1", "groupId": "g",
			"project.version": "2", "project.groupId": "g", "pom.version": "2", "pom.groupId": "g",
		}},
		{nil, nil, map[string]string{}},
	} {
		if got := references(tt.props, tt.own); !maps.Equal(got, tt.want) {
			t.Errorf("references(%q, %q) = %q, want %q", tt.props, tt.own, got, tt.want)
		}
	}
}

func TestSettled(t *testing.T) {
	for _, tt := range []struct{ written, want map[string]string }{
		{map[string]string{"a": "${b}.${c}", "b": "1", "c": "${b}${d}"}, map[string]string{"a": "1.1${d}", "b": "1", "c": "1${d}"}},
		{map[string]string{"a": "${a}"}, map[string]string{"a": "${a}"}},
		{map[string]string{"a": "x${b}", "b": "y${a}"}, map[string]string{"a": "xy${a}", "b": "y${a}"}},
		{map[string]string{"a": full, "b": "${a}", "c": "${a}a", "d": "${c}"}, map[string]string{"a": full, "b": full, "d": "${c}"}},
		{map[string]string{"a": over}, map[string]string{"a": over}},
		{nil, map[string]string{}},
	} {
		if got := settled(tt.written); !maps.Equal(got, tt.want) {
			t.Errorf("settled(%.80q) = %.80q, want %.80q", tt.written, got, tt.want)
		}
	}
}

func TestExpand(t *testing.T) {
	for _, tt := range []struct {
		text   string
		values map[string]string
		want   string
		ok     bool
	}{
		{"${a}-${b}", map[string]string{"a": "1", "B": "2"}, "1-${b}", true},
		{"$a ${a", map[string]string{"a": "1"}, "$a ${a", true},
		{"${a}", map[string]string{"a": over}, "", false},
		{"", nil, "", true},
	} {
		if got, ok := expand(tt.text, tt.values); got != tt.want || ok != tt.ok {
			t.Errorf("expand(%q, %.80q) = %q, %v, want %q, %v", tt.text, tt.values, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSettle(t *testing.T) {
	for _, tt := range []struct {
		text   string
		values map[string]string
		want   string
	}{
		{"a${b}", map[string]string{"b": "1"}, "a1"},
		{"${b}", map[string]string{"b": full}, full},
		{"${b}", map[string]string{"b": over}, "${b}"},
		{"", nil, ""},
	} {
		if got := settle(tt.text, tt.values); got != tt.want {
			t.Errorf("settle(%q, %.80q) = %.80q, want %.80q", tt.text, tt.values, got, tt.want)
		}
	}
}

func TestCoordinates(t *testing.T) {
	for _, tt := range []struct {
		written map[string]string
		parent  coord
		want    map[string]string
	}{
		{map[string]string{"artifactId": "a", "version": "2"}, coord{group: "g", artifact: "p", version: "1"},
			map[string]string{"groupId": "g", "artifactId": "a", "version": "2", "parent.groupId": "g", "parent.artifactId": "p", "parent.version": "1"}},
		{map[string]string{"version": ""}, coord{group: "g", version: "1"}, map[string]string{"groupId": "g", "version": "1", "parent.groupId": "g", "parent.version": "1"}},
		{nil, coord{}, map[string]string{}},
	} {
		if got := coordinates(tt.written, tt.parent); !maps.Equal(got, tt.want) {
			t.Errorf("coordinates(%q, %+v) = %q, want %q", tt.written, tt.parent, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		data    []byte
		want    pom
		skipped string
	}{
		{[]byte(`<project xmlns="http://maven.apache.org/POM/4.0.0">
<groupId>me</groupId><artifactId>app</artifactId><version>2</version>
<name>&copy; me</name>
<parent><groupId>g</groupId><artifactId>p</artifactId>
<version>1</version></parent>
<properties><a.b> 3 </a.b><c/></properties>
<dependencyManagement><dependencies>
<dependency><groupId>m</groupId><artifactId>n</artifactId></dependency>
</dependencies></dependencyManagement>
<profiles><profile>
<properties><a.b>9</a.b></properties>
<dependencies><dependency><version>4</version></dependency></dependencies>
</profile></profiles>
<build><plugins><plugin><version>5</version></plugin></plugins></build>
</project>`), pom{
			[]coord{{"g", "p", "1", 5}, {"m", "n", "", 8}, {"", "", "4", 12}},
			map[string]string{"a.b": "3", "c": ""},
			map[string]string{"groupId": "me", "artifactId": "app", "version": "2", "parent.groupId": "g", "parent.artifactId": "p", "parent.version": "1"},
		}, ""},
		{nil, pom{nil, map[string]string{}, map[string]string{}}, ""},
		{[]byte("<project>"), pom{}, "not XML"},
	} {
		if got, skipped := parse(tt.data); !reflect.DeepEqual(got, tt.want) || skipped != tt.skipped {
			t.Errorf("parse(%s) = %+v, %q, want %+v, %q", tt.data, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestNames(t *testing.T) {
	for _, tt := range []struct {
		path []string
		want bool
	}{
		{[]string{"project", "parent"}, true},
		{[]string{"project", "dependencies", "dependency"}, true},
		{[]string{"project", "profiles", "profile", "dependencies", "dependency"}, true},
		{[]string{"project", "x", "parent"}, false},
		{[]string{"project", "dependency"}, false},
		{[]string{"parent"}, false},
		{nil, false},
	} {
		if got := names(tt.path); got != tt.want {
			t.Errorf("names(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestSets(t *testing.T) {
	for _, tt := range []struct {
		path []string
		want bool
	}{
		{[]string{"project", "properties", "a"}, true},
		{[]string{"project", "properties"}, false},
		{[]string{"project", "properties", "a", "b"}, false},
		{[]string{"project", "build", "a"}, false},
		{[]string{"x", "properties", "a"}, false},
		{[]string{"project", "profiles", "profile", "properties", "a"}, false},
		{nil, false},
	} {
		if got := sets(tt.path); got != tt.want {
			t.Errorf("sets(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestIdentifies(t *testing.T) {
	for _, tt := range []struct {
		path []string
		want bool
	}{
		{[]string{"project", "groupId"}, true},
		{[]string{"project", "artifactId"}, true},
		{[]string{"project", "version"}, true},
		{[]string{"project", "name"}, false},
		{[]string{"x", "version"}, false},
		{[]string{"project", "parent", "version"}, false},
		{[]string{"project"}, false},
		{nil, false},
	} {
		if got := identifies(tt.path); got != tt.want {
			t.Errorf("identifies(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestArtifact(t *testing.T) {
	for _, tt := range []struct {
		ts   []xmlfile.Token
		from int
		want coord
		next int
	}{
		{dependencyTokens, 1, coord{"g", "a", "1.0", 7}, 16},
		// No version, and no end tag.
		{dependencyTokens[:7], 1, coord{"g", "a", "", 1}, 7},
		{dependencyTokens, 16, coord{line: 9}, 17},
		{dependencyTokens, 99, coord{}, 17},
		{dependencyTokens[1:], -1, coord{"g", "a", "1.0", 7}, 15},
		{nil, 0, coord{}, 0},
	} {
		if got, next := artifact(tt.ts, tt.from); got != tt.want || next != tt.next {
			t.Errorf("artifact(%+v, %d) = %+v, %d, want %+v, %d", tt.ts, tt.from, got, next, tt.want, tt.next)
		}
	}
}
