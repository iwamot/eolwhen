package projectfile

import (
	"encoding/xml"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

func TestMatchesTheExtensionInAnyCase(t *testing.T) {
	for ext, want := range map[string]bool{
		".csproj": true, ".fsproj": true, ".vbproj": true, ".sln": false, ".props": false, ".proj": false, ".csproj.user": false, "csproj": false, "": false,
	} {
		for _, base := range []string{"App", "My.App", "", "app.csproj "} {
			for _, name := range []string{base + ext, base + strings.ToUpper(ext)} {
				if got := Matches(name); got != want {
					t.Errorf("Matches(%q) = %v; want %v", name, got, want)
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

// TestNumericIsDigitsAndDots puts every byte in every place of a version.
func TestNumericIsDigitsAndDots(t *testing.T) {
	for b := range 256 {
		c := string([]byte{byte(b)})
		for _, s := range []string{c, c + "4", "4" + c, "4" + c + "8"} {
			if got, want := numeric(s), strings.Contains("0123456789.", c); got != want {
				t.Errorf("numeric(%q) = %v; want %v", s, got, want)
			}
		}
	}
	if numeric("") {
		t.Error("numeric of nothing is true")
	}
}

func TestSpreadPutsADotBetweenDigits(t *testing.T) {
	for _, digits := range []string{"", "4", "48", "472", "481", "4000"} {
		got := spread(digits)
		if strings.ReplaceAll(got, ".", "") != digits || got != strings.Join(strings.Split(digits, ""), ".") {
			t.Errorf("spread(%q) = %q", digits, got)
		}
	}
}

func TestMajorIsTheNumberBeforeTheFirstDot(t *testing.T) {
	for _, n := range []int{0, 1, 4, 5, 10, 48} {
		for _, rest := range []string{"", ".0", ".9.1", "."} {
			if got := major(strconv.Itoa(n) + rest); got != n {
				t.Errorf("major(%d%s) = %d", n, rest, got)
			}
		}
	}
	if got := major(strings.Repeat("9", 40)); got <= 48 {
		t.Errorf("major of a number past counting = %d", got)
	}
}

func TestFrameworkChangesOneVersion(t *testing.T) {
	for _, v := range []string{"3.5", "3.5.1", "3", "4.8", "13.5", "3.5-sp1", ""} {
		want := v
		if v == "3.5" {
			want = "3.5-sp1"
		}
		if got := framework(v); got != want {
			t.Errorf("framework(%q) = %q; want %q", v, got, want)
		}
	}
}

// answer is what a value declares, or the reason it declares nothing.
type answer struct {
	product, version, reason string
	moving                   bool
}

const (
	noMoniker = "is not a target framework moniker"
	noVersion = "is not a target framework version"
	variable  = "is written as an MSBuild property, whose value this file does not settle"
)

// monikers are target frameworks with no platform behind them.
var monikers = map[string]answer{
	"net6.0": {"dotnet", "6.0", "", false}, "net10.0": {"dotnet", "10.0", "", false},
	"netcoreapp3.1": {"dotnet", "3.1", "", false}, "netcoreapp2": {"dotnet", "2", "", false}, "netcoreapp21": {"dotnet", "2.1", "", false},
	// NuGet tells the two products apart by the version, however it is written.
	"net6": {"dotnet", "6", "", false}, "net60": {"dotnet", "6.0", "", false}, "net5.0": {"dotnet", "5.0", "", false},
	"net4.8": {"dotnetfx", "4.8", "", false}, "net4.7.2": {"dotnetfx", "4.7.2", "", false}, "net3.5": {"dotnetfx", "3.5-sp1", "", false},
	"net10": {"dotnetfx", "1.0", "", false},
	"net48": {"dotnetfx", "4.8", "", false}, "net472": {"dotnetfx", "4.7.2", "", false}, "net40": {"dotnetfx", "4.0", "", false},
	"net35":          {"dotnetfx", "3.5-sp1", "", false},
	"netstandard2.0": {"netstandard", "2.0", "", false}, "uap10.0": {"uap", "10.0", "", false},
	"xamarin.ios": {"xamarin.ios", "", "", false}, "portable": {"portable", "", "", false},
	"net": {"", "", noMoniker, false}, "netcoreapp": {"", "", noMoniker, false}, "net4x": {"", "", noMoniker, false},
	// The names NuGet has for them in full, and the one .NET Platform Standard had.
	".netframework472": {"dotnetfx", "4.7.2", "", false}, "netframework4.8": {"dotnetfx", "4.8", "", false}, ".netcoreapp3.1": {"dotnet", "3.1", "", false},
	"dotnet5.4": {"netplatform", "5.4", "", false}, "dotnet": {"netplatform", "", "", false},
	"uap1x.0": {"", "", noMoniker, false}, "8.0": {"", "", noMoniker, false}, "": {"", "", noMoniker, false},
}

// TestMonikerIsReadWithoutItsPlatform writes every moniker in both cases and
// with every platform.
func TestMonikerIsReadWithoutItsPlatform(t *testing.T) {
	for text, want := range monikers {
		for _, platform := range []string{"", "-windows", "-windows10.0.19041.0", "-android", "-net45+win8", "-"} {
			for _, written := range []string{text + platform, strings.ToUpper(text + platform)} {
				product, version, reason := moniker(written)
				if got := (answer{product, version, reason, false}); got != want {
					t.Errorf("moniker(%q) = %+v; want %+v", written, got, want)
				}
			}
		}
	}
}

// versions are what follows the v of the property an older project has.
var versions = map[string]string{"4.7.2": "4.7.2", "4.8": "4.8", "3.5": "3.5-sp1", "8.0": "8.0", "Latest": "", "": "", "et48": ""}

// TestTargetReadsAVersionByItsFramework gives each framework the versions,
// with the v and without.
func TestTargetReadsAVersionByItsFramework(t *testing.T) {
	for id, name := range map[string]string{".NETFramework": "dotnetfx", ".netframework": "dotnetfx", ".NETCoreApp": "dotnet", "Silverlight": "silverlight", ".NETPortable": ".netportable"} {
		for v, cycle := range versions {
			want := answer{name, cycle, "", false}
			switch {
			case cycle == "":
				want = answer{"", "", noVersion, false}
			case name != "dotnetfx":
				want.version = v
			}
			for _, written := range []string{v, "v" + v, "V" + v} {
				product, version, reason, moving := target(id, written)
				if got := (answer{product, version, reason, moving}); got != want {
					t.Errorf("target(%q, %q) = %+v; want %+v", id, written, got, want)
				}
			}
		}
	}
}

// TestTargetLeavesAReferenceToMSBuild puts a reference on either side of a
// value, and in the place of the framework.
func TestTargetLeavesAReferenceToMSBuild(t *testing.T) {
	want := answer{"", "", variable, true}
	for text := range monikers {
		for _, pair := range [][2]string{{"", text + "$(X)"}, {"", "$(X)" + text}, {".NETFramework", "v4$(X)"}, {"$(X)", "v4.8"}, {".NET$(X)", text}} {
			product, version, reason, moving := target(pair[0], pair[1])
			if got := (answer{product, version, reason, moving}); got != want {
				t.Errorf("target(%q, %q) = %+v; want %+v", pair[0], pair[1], got, want)
			}
		}
	}
}

// TestIdentifierIsOfItsOwnGroupFirst puts the identifiers of two groups, a
// moniker and an empty property in every order.
func TestIdentifierIsOfItsOwnGroupFirst(t *testing.T) {
	one := property{identifierProperty, []string{"One"}, 1, 1}
	two := property{identifierProperty, []string{"Two"}, 2, 2}
	tfm := property{plural, []string{"net8.0"}, 3, 3}
	none := property{single, nil, 4, 4}
	for _, c := range []struct {
		props []property
		want  map[int]string
	}{
		{nil, map[int]string{1: ".netframework"}},
		{[]property{none}, map[int]string{1: ".netframework"}},
		{[]property{tfm}, map[int]string{1: "", 3: ""}},
		{[]property{one}, map[int]string{1: "One", 3: "One"}},
		{[]property{one, tfm, none}, map[int]string{1: "One", 3: "One"}},
		{[]property{one, two, tfm}, map[int]string{1: "One", 2: "Two"}},
	} {
		for _, order := range permutations(c.props) {
			for group, want := range c.want {
				if id, ok := identifier(order, group); id != want || ok != (want != "") {
					t.Errorf("identifier(%+v, %d) = %q, %v; want %q", order, group, id, ok, want)
				}
			}
		}
	}
}

func permutations(props []property) [][]property {
	if len(props) < 2 {
		return [][]property{props}
	}
	var out [][]property
	for i := range props {
		for _, rest := range permutations(slices.Delete(slices.Clone(props), i, i+1)) {
			out = append(out, append([]property{props[i]}, rest...))
		}
	}
	return out
}

// TestSplitKeepsAFunctionWhole joins entries with semicolons.
func TestSplitKeepsAFunctionWhole(t *testing.T) {
	entries := []string{"net8.0", "$(X)", "$(X.Replace('a;b', ';'))", "$([A.B]::C((1;2);3))", "a)"}
	for _, a := range entries {
		for _, b := range entries {
			for _, sep := range []string{";", " ; ", ";;", ";\n ;"} {
				if got := split(sep + a + sep + b + sep); !slices.Equal(got, []string{a, b}) {
					t.Errorf("split(%q, %q with %q) = %q", a, b, sep, got)
				}
			}
		}
	}
	for _, empty := range []string{"", " ", ";", " ; ;"} {
		if got := split(empty); got != nil {
			t.Errorf("split(%q) = %q", empty, got)
		}
	}
}

// TestExpandChangesOnlyWhatIsKnown puts every piece beside every other.
func TestExpandChangesOnlyWhatIsKnown(t *testing.T) {
	known := map[string]string{"x": "1", "my-name_2": "a;b", "empty": ""}
	pieces := map[string]string{
		"$(X)": "1", "$(x)": "1", "$(My-Name_2)": "a;b", "$(Empty)": "", "$(Y)": "$(Y)", "$( X )": "$( X )", "$(X.Trim())": "$(X.Trim())", "$X": "$X", "": "", "net": "net", "%(X)": "%(X)",
	}
	for a, x := range pieces {
		for b, y := range pieces {
			if got := expand(a+b, known); got != x+y {
				t.Errorf("expand(%q) = %q; want %q", a+b, got, x+y)
			}
		}
	}
}

func TestItselfIsAReferenceAlone(t *testing.T) {
	for entry, want := range map[string]bool{
		"$(TargetFrameworks)": true, "$(targetframeworks)": true, "$(TargetFramework)": false, "$(TargetFrameworks)-windows": false, "x$(TargetFrameworks)": false, "TargetFrameworks": false, "$(TargetFrameworks.Trim())": false, "": false,
	} {
		if got := itself(entry, plural); got != want {
			t.Errorf("itself(%q) = %v", entry, got)
		}
	}
}

// standing is what each target framework property lists at the end.
func standing(sets []setting) map[string][]string {
	out := map[string][]string{}
	for _, p := range settle(sets) {
		out[p.name] = append(out[p.name], p.values...)
	}
	return out
}

// TestSettleReplacesUnlessMSBuildMayPassOver sets each property twice, with
// something between that has nothing to do with it.
func TestSettleReplacesUnlessMSBuildMayPassOver(t *testing.T) {
	for _, name := range wanted {
		self := "$(" + strings.ToUpper(name) + ")"
		for _, between := range [][]setting{nil, {{}}, {{name: "other", value: "z"}}} {
			for _, first := range []bool{false, true} {
				for _, c := range []struct {
					value       string
					conditional bool
					want        []string
				}{
					{"b", false, []string{"b"}},
					{"", false, nil},
					{"b", true, []string{"a", "b"}},
					{self + ";b", false, []string{"a", "b"}},
					{"b;" + self, true, []string{"a", "b"}},
					{"b;$(other.Trim())", false, []string{"b", "$(other.Trim())"}},
				} {
					sets := append([]setting{{name: name, value: "a", conditional: first}}, between...)
					sets = append(sets, setting{name: name, value: c.value, conditional: c.conditional})
					if got := standing(sets)[name]; !slices.Equal(got, c.want) {
						t.Errorf("settle(%+v) has %q; want %q", sets, got, c.want)
					}
				}
			}
		}
	}
}

// TestSettleKnowsAPropertyFromTheLastPlaceThatSetsIt refers to x after each
// way of setting it.
func TestSettleKnowsAPropertyFromTheLastPlaceThatSetsIt(t *testing.T) {
	x := func(value string, conditional bool) setting {
		return setting{name: "x", value: value, conditional: conditional}
	}
	for _, c := range []struct {
		before []setting
		want   []string
	}{
		{nil, []string{"$(X)-w"}},
		{[]setting{x("1", false)}, []string{"1-w"}},
		{[]setting{x("1", false), x("2", false)}, []string{"2-w"}},
		{[]setting{x("1", false), x("$(x)2", false)}, []string{"12-w"}},
		{[]setting{x("1;2", false)}, []string{"1", "2-w"}},
		{[]setting{x("1", false), x("2", true)}, []string{"$(X)-w"}},
		{[]setting{x("1", true), x("2", false)}, []string{"2-w"}},
		{[]setting{x("$(y)", false)}, []string{"$(X)-w"}},
		{[]setting{x("1", false), {}}, []string{"$(X)-w"}},
		{[]setting{{}, x("1", false)}, []string{"1-w"}},
	} {
		for _, name := range wanted {
			sets := append(slices.Clone(c.before), setting{name: name, value: "$(X)-w"}, x("9", false))
			if got := standing(sets)[name]; !slices.Equal(got, c.want) {
				t.Errorf("settle(%+v) has %q; want %q", sets, got, c.want)
			}
		}
	}
}

// block is a piece of a project file, with the properties it sets. The lines
// and the groups are counted from the first of the block.
type block struct {
	text   string
	sets   []setting
	groups int
}

const when = " Condition=\"'$(OS)' == 'x'\""

var blocks = []block{
	{"<PropertyGroup>\n<OutputType>Exe</OutputType>\n<TargetFramework>net6.0</TargetFramework>\n</PropertyGroup>\n",
		[]setting{{"outputtype", "Exe", 2, 1, false}, {"targetframework", "net6.0", 3, 1, false}}, 1},
	{"<PropertyGroup" + when + "><targetframeworks>\n a;b \n</targetframeworks>\n<X>v4</X></PropertyGroup>\n",
		[]setting{{"targetframeworks", "a;b", 1, 1, true}, {"x", "v4", 4, 1, true}}, 1},
	{"<PropertyGroup><X" + when + ">a<!-- x -->b<y>c</y></X><X></X></PropertyGroup>\n",
		[]setting{{"x", "ab", 1, 1, true}, {"x", "", 1, 1, false}}, 1},
	{"<Choose><When" + when + "><PropertyGroup><X>1</X></PropertyGroup></When>\n<Otherwise><PropertyGroup><X>2</X></PropertyGroup></Otherwise></Choose>\n",
		[]setting{{"x", "1", 1, 1, true}, {"x", "2", 2, 2, true}}, 2},
	{"<ImportGroup" + when + "><Import Project=\"a.props\" /></ImportGroup>\n", []setting{{}}, 0},
	// A target sets its properties while the project builds.
	{"<Target Name=\"t\"><PropertyGroup><X>net48</X></PropertyGroup></Target>\n", nil, 1},
	// The same name is metadata on a reference to another project.
	{"<ItemGroup><ProjectReference><TargetFramework>net48</TargetFramework></ProjectReference></ItemGroup>\n", nil, 0},
	{"<TargetFramework>net48</TargetFramework>\n", nil, 0},
	{"", nil, 0},
}

// TestSetsIsForAPropertyGroupMSBuildEvaluates nests a PropertyGroup in every
// place the project file schema gives it: under the project, and under the
// When and Otherwise of a Choose, which may hold another Choose.
func TestSetsIsForAPropertyGroupMSBuildEvaluates(t *testing.T) {
	places := [][]string{{"Project"}}
	for from := 0; len(places) < 1+2+4+8; from++ {
		for _, branch := range []string{"When", "Otherwise"} {
			places = append(places, slices.Concat(places[from], []string{"Choose", branch}))
		}
	}
	for _, place := range places {
		for _, c := range []struct {
			under []string
			want  bool
		}{
			{[]string{"PropertyGroup"}, true},
			// What a property holds is its value.
			{[]string{"PropertyGroup", "TargetFramework"}, false},
			{nil, false},
			{[]string{"Choose"}, false},
			// The same name is metadata on an item.
			{[]string{"ItemGroup"}, false},
			{[]string{"ItemGroup", "ProjectReference"}, false},
		} {
			stack := slices.Concat(place, c.under)
			if got := sets(stack); got != c.want {
				t.Errorf("sets(%q) = %v; want %v", stack, got, c.want)
			}
		}
	}
	// These the schema has under the project alone. A PropertyGroup in a
	// target is evaluated while the target runs.
	for _, stack := range [][]string{
		nil,
		{"Project", "Target"},
		{"Project", "Target", "PropertyGroup"},
		{"Project", "Target", "ItemGroup", "ProjectReference"},
		{"Project", "ItemDefinitionGroup", "ProjectReference"},
		{"Project", "ImportGroup"},
		{"Project", "ProjectExtensions"},
		{"Project", "UsingTask", "ParameterGroup"},
	} {
		if sets(stack) {
			t.Errorf("sets(%q) = true", stack)
		}
	}
}

// TestConditionalIsWhatMSBuildMayPassOver writes each element that supports a
// Condition with one and without, before and after its other attributes. An
// Otherwise takes no attributes and depends on the conditions of the When
// elements above it.
func TestConditionalIsWhatMSBuildMayPassOver(t *testing.T) {
	attr := func(name, value string) xml.Attr { return xml.Attr{Name: xml.Name{Local: name}, Value: value} }
	element := func(name string, attrs ...xml.Attr) xml.StartElement {
		return xml.StartElement{Name: xml.Name{Local: name}, Attr: attrs}
	}
	others := map[string][]xml.Attr{
		"PropertyGroup":   nil,
		"TargetFramework": nil,
		"ItemGroup":       nil,
		"ImportGroup":     nil,
		"Import":          {attr("Project", "Condition.props"), attr("Sdk", "Condition")},
		"Compile":         {attr("Include", "Condition"), attr("Exclude", "Otherwise")},
		"Target":          {attr("Name", "Condition"), attr("DependsOnTargets", "Otherwise")},
	}
	for name, attrs := range others {
		if e := element(name, attrs...); conditional(e) {
			t.Errorf("conditional(%+v) = true", e)
		}
		for _, condition := range []string{"'$(OS)' == 'Windows_NT'", "Exists('a.props')", "!$(X)", "true", "false"} {
			for i := range len(attrs) + 1 {
				if e := element(name, slices.Insert(slices.Clone(attrs), i, attr("Condition", condition))...); !conditional(e) {
					t.Errorf("conditional(%+v) = false", e)
				}
			}
		}
	}
	for e, want := range map[string]bool{"Otherwise": true, "Choose": false, "Project": false} {
		if got := conditional(element(e)); got != want {
			t.Errorf("conditional of a bare %s = %v; want %v", e, got, want)
		}
	}
	if !conditional(element("When", attr("Condition", "'$(X)' == ''"))) {
		t.Error("conditional of a When = false")
	}
}

// TestSettingsAreThoseOfTheProject writes every block above every other, with
// a byte order mark, in another encoding, and in neither.
func TestSettingsAreThoseOfTheProject(t *testing.T) {
	for _, a := range blocks {
		for _, b := range blocks {
			var want []setting
			place := func(sets []setting, line, group int) {
				for _, s := range sets {
					if s.name != "" {
						s.line += line
						s.group += group
					}
					want = append(want, s)
				}
			}
			place(a.sets, 1, 0)
			place(b.sets, 1+strings.Count(a.text, "\n"), a.groups)
			for _, mark := range []string{"", "\xef\xbb\xbf", "<?xml version=\"1.0\" encoding=\"windows-1252\"?><!-- \xe9 -->"} {
				body := mark + "<Project Sdk=\"Microsoft.NET.Sdk\">\n" + a.text + b.text + "</Project>\n"
				if got, skipped := settings([]byte(body)); skipped != "" || !slices.Equal(got, want) {
					t.Errorf("settings(%q) = %+v, %q; want %+v", body, got, skipped, want)
				}
			}
		}
	}
}

// TestSettingsAreWholeOrNothing cuts a document at every byte. Until
// something is written it is an empty one, and after that it is one only
// when all of it is there.
func TestSettingsAreWholeOrNothing(t *testing.T) {
	const whole = "<Project><PropertyGroup><TargetFramework>net6.0<x>y</x></TargetFramework></PropertyGroup><ItemGroup></ItemGroup></Project>"
	for i := range len(whole) {
		want := decl.NotXML
		if i == 0 {
			want = ""
		}
		if got, skipped := settings([]byte(whole[:i])); got != nil || skipped != want {
			t.Errorf("settings(%q) = %+v, %q; want nothing and %q", whole[:i], got, skipped, want)
		}
	}
	for _, broken := range []string{
		"<Project></PropertyGroup>", "<Project><PropertyGroup><TargetFramework>a<x></TargetFramework></PropertyGroup></Project>",
	} {
		if got, skipped := settings([]byte(broken)); got != nil || skipped != decl.NotXML {
			t.Errorf("settings(%q) = %+v, %q; want %q alone", broken, got, skipped, decl.NotXML)
		}
	}
}

// TestExtractReadsEveryEntryOfAList joins values with semicolons, with empty
// entries among them.
func TestExtractReadsEveryEntryOfAList(t *testing.T) {
	entries := map[string]answer{"$(X)": {"", "", variable, true}, "$(X.Replace(';', ','))": {"", "", variable, true}}
	for text, a := range monikers {
		if text != "" {
			entries[text] = a
		}
	}
	for a := range entries {
		for b := range entries {
			for _, sep := range []string{";", " ; ", ";;", ";\n ;"} {
				var ds []decl.Decl
				var us []decl.Unreadable
				for _, e := range []struct {
					text string
					line int
				}{{a, 2}, {b, 2}, {b, 3 + strings.Count(sep, "\n")}} {
					src, want := decl.Source{File: "a/App.csproj", Line: e.line}, entries[e.text]
					if want.reason != "" {
						us = append(us, decl.Unreadable{Source: src, Text: e.text, Reason: want.reason, Moving: want.moving})
					} else {
						ds = append(ds, decl.Decl{Product: want.product, Version: want.version, Source: src})
					}
				}
				body := "<Project>\n<PropertyGroup><TargetFrameworks>" + a + sep + b + ";</TargetFrameworks>\n<TargetFramework>" + b + "</TargetFramework></PropertyGroup></Project>"
				gotDs, gotUs, skipped := Extract("a/App.csproj", []byte(body))
				if skipped != "" || !slices.Equal(gotDs, ds) || !slices.Equal(gotUs, us) {
					t.Errorf("Extract(%q) = %+v, %+v, %q; want %+v, %+v", body, gotDs, gotUs, skipped, ds, us)
				}
				// The same file with its end missing declares nothing at all.
				cut := strings.TrimSuffix(body, "</Project>")
				if gotDs, gotUs, skipped := Extract("a/App.csproj", []byte(cut)); gotDs != nil || gotUs != nil || skipped != decl.NotXML {
					t.Errorf("Extract(%q) = %+v, %+v, %q; want %q alone", cut, gotDs, gotUs, skipped, decl.NotXML)
				}
			}
		}
	}
}
