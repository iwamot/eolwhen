package projectfile

import (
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
	noLegacy  = "is not a .NET Framework version"
	variable  = "is written as an MSBuild property, whose value is set outside this file"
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

// legacies are values of the property an older project has.
var legacies = map[string]answer{
	"v4.7.2": {"dotnetfx", "4.7.2", "", false}, "V4.8": {"dotnetfx", "4.8", "", false}, "v3.5": {"dotnetfx", "3.5-sp1", "", false},
	"4.7.2": {"", "", noLegacy, false}, "vLatest": {"", "", noLegacy, false}, "v": {"", "", noLegacy, false}, "": {"", "", noLegacy, false}, "net48": {"", "", noLegacy, false},
}

// TestTargetReadsAValueByItsProperty gives each property the values of both
// vocabularies. An MSBuild property standing in for one is said to be that
// wherever it is.
func TestTargetReadsAValueByItsProperty(t *testing.T) {
	check := func(property, text string, want answer) {
		t.Helper()
		product, version, reason, moving := target(property, text)
		if got := (answer{product, version, reason, moving}); got != want {
			t.Errorf("target(%q, %q) = %+v; want %+v", property, text, got, want)
		}
	}
	for _, property := range []string{"TargetFramework", "TargetFrameworks"} {
		for text, want := range monikers {
			check(property, text, want)
			check(property, text+"$(X)", answer{"", "", variable, true})
			check(property, "$(X)"+text, answer{"", "", variable, true})
		}
	}
	for text, want := range legacies {
		check("TargetFrameworkVersion", text, want)
		check("TargetFrameworkVersion", text+"$(X)", answer{"", "", variable, true})
	}
}

// block is a piece of a project file, with the properties it sets. The lines
// are counted from the first of the block.
type block struct {
	text  string
	props []property
}

var blocks = []block{
	{"<PropertyGroup>\n<OutputType>Exe</OutputType>\n<TargetFramework>net6.0</TargetFramework>\n</PropertyGroup>\n", []property{{"TargetFramework", "net6.0", 3}}},
	{"<PropertyGroup Condition=\"'$(OS)' == 'x'\"><targetframeworks>\n a;b \n</targetframeworks>\n<TargetFrameworkVersion>v4</TargetFrameworkVersion></PropertyGroup>\n",
		[]property{{"TargetFrameworks", "a;b", 1}, {"TargetFrameworkVersion", "v4", 4}}},
	{"<PropertyGroup><TargetFramework>a<!-- x -->b<y>c</y></TargetFramework><TargetFramework></TargetFramework></PropertyGroup>\n",
		[]property{{"TargetFramework", "ab", 1}, {"TargetFramework", "", 1}}},
	{"<PropertyGroup><X><TargetFramework>net48</TargetFramework></X></PropertyGroup>\n", nil},
	// The same name is metadata on a reference to another project.
	{"<ItemGroup><ProjectReference><TargetFramework>net48</TargetFramework></ProjectReference></ItemGroup>\n", nil},
	{"<TargetFramework>net48</TargetFramework>\n", nil},
	{"", nil},
}

// TestPropertiesAreThoseOfAPropertyGroup writes every block above every
// other, with a byte order mark, in another encoding, and in neither.
func TestPropertiesAreThoseOfAPropertyGroup(t *testing.T) {
	for _, a := range blocks {
		for _, b := range blocks {
			var want []property
			for _, p := range a.props {
				p.line++
				want = append(want, p)
			}
			for _, p := range b.props {
				p.line += 1 + strings.Count(a.text, "\n")
				want = append(want, p)
			}
			for _, mark := range []string{"", "\xef\xbb\xbf", "<?xml version=\"1.0\" encoding=\"windows-1252\"?><!-- \xe9 -->"} {
				body := mark + "<Project Sdk=\"Microsoft.NET.Sdk\">\n" + a.text + b.text + "</Project>\n"
				if got, skipped := properties([]byte(body)); skipped != "" || !slices.Equal(got, want) {
					t.Errorf("properties(%q) = %+v, %q; want %+v", body, got, skipped, want)
				}
			}
		}
	}
}

// TestPropertiesAreWholeOrNothing cuts a document at every byte. Until
// something is written it is an empty one, and after that it is one only
// when all of it is there.
func TestPropertiesAreWholeOrNothing(t *testing.T) {
	const whole = "<Project><PropertyGroup><TargetFramework>net6.0<x>y</x></TargetFramework></PropertyGroup><ItemGroup></ItemGroup></Project>"
	for i := range len(whole) {
		want := decl.NotXML
		if i == 0 {
			want = ""
		}
		if got, skipped := properties([]byte(whole[:i])); got != nil || skipped != want {
			t.Errorf("properties(%q) = %+v, %q; want nothing and %q", whole[:i], got, skipped, want)
		}
	}
	for _, broken := range []string{
		"<Project></PropertyGroup>", "<Project><PropertyGroup><TargetFramework>a<x></TargetFramework></PropertyGroup></Project>",
	} {
		if got, skipped := properties([]byte(broken)); got != nil || skipped != decl.NotXML {
			t.Errorf("properties(%q) = %+v, %q; want %q alone", broken, got, skipped, decl.NotXML)
		}
	}
}

// TestExtractReadsEveryEntryOfAList joins values with semicolons, with empty
// entries among them.
func TestExtractReadsEveryEntryOfAList(t *testing.T) {
	entries := map[string]answer{"$(X)": {"", "", variable, true}}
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
