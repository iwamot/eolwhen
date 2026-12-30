package projectfile

import (
	"encoding/xml"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

// The most a text may grow to, and one more.
var (
	full = strings.Repeat("a", 4096)
	over = strings.Repeat("a", 4097)
)

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"a.csproj", true}, {"a.fsproj", true}, {"a.vbproj", true}, {"A.CSPROJ", true}, {".csproj", true},
		{"a.sln", false}, {"csproj", false}, {"a.csproj.user", false}, {"", false},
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
		{"a.csproj", []byte("<Project Sdk=\"Microsoft.NET.Sdk\">\n<PropertyGroup>\n<Net>net6.0</Net>\n<TargetFrameworks>$(Net);net472;$(Other);x5-</TargetFrameworks>\n</PropertyGroup>\n</Project>"),
			[]decl.Decl{{Product: "dotnet", Version: "6.0", Source: decl.Source{File: "a.csproj", Line: 4}}, {Product: "dotnetfx", Version: "4.7.2", Source: decl.Source{File: "a.csproj", Line: 4}}, {Product: "x", Version: "5", Source: decl.Source{File: "a.csproj", Line: 4}}},
			[]decl.Unreadable{{Text: "$(Other)", Reason: "is written as an MSBuild property, whose value this file does not settle", Moving: true, Source: decl.Source{File: "a.csproj", Line: 4}}}, ""},
		{"a.csproj", []byte("<Project xmlns=\"http://schemas.microsoft.com/developer/msbuild/2003\"><PropertyGroup><TargetFrameworkVersion>v4.5</TargetFrameworkVersion></PropertyGroup></Project>"),
			[]decl.Decl{{Product: "dotnetfx", Version: "4.5", Source: decl.Source{File: "a.csproj", Line: 1}}}, nil, ""},
		// The version is not looked at beside a moniker, nor is the identifier
		// a target itself.
		{"a.csproj", []byte("<Project><PropertyGroup><TargetFramework>net8.0</TargetFramework><TargetFrameworkVersion>v4.5</TargetFrameworkVersion></PropertyGroup></Project>"),
			[]decl.Decl{{Product: "dotnet", Version: "8.0", Source: decl.Source{File: "a.csproj", Line: 1}}}, nil, ""},
		{"a.csproj", []byte("<Project><PropertyGroup><TargetFrameworkIdentifier>.NETCoreApp</TargetFrameworkIdentifier></PropertyGroup></Project>"), nil, nil, ""},
		{"a.csproj", nil, nil, nil, ""},
		{"a.csproj", []byte("<Project>"), nil, nil, "not XML"},
	} {
		if ds, us, skipped := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) || skipped != tt.skipped {
			t.Errorf("Extract(%q, %s) = %+v, %+v, %q, want %+v, %+v, %q", tt.file, tt.data, ds, us, skipped, tt.ds, tt.us, tt.skipped)
		}
	}
}

func TestFrameworkOf(t *testing.T) {
	for _, tt := range []struct {
		props  []property
		p      property
		id     string
		looked bool
	}{
		{nil, property{name: "targetframework"}, "", true},
		{nil, property{name: "targetframeworks"}, "", true},
		{nil, property{name: "targetframeworkidentifier"}, "", false},
		{nil, property{name: "targetframeworkversion"}, ".netframework", true},
		{[]property{{name: "targetframeworkidentifier", values: []string{"X"}, group: 2}, {name: "targetframeworkidentifier", values: []string{"Y"}, group: 3}}, property{name: "targetframeworkversion", group: 2}, "X", true},
		{[]property{{name: "targetframework", values: []string{"net8.0"}}}, property{name: "targetframeworkversion"}, "", false},
	} {
		if id, looked := frameworkOf(tt.props, tt.p); id != tt.id || looked != tt.looked {
			t.Errorf("frameworkOf(%+v, %+v) = %q, %v, want %q, %v", tt.props, tt.p, id, looked, tt.id, tt.looked)
		}
	}
}

func TestTargets(t *testing.T) {
	for _, tt := range []struct {
		file, id string
		p        property
		ds       []decl.Decl
		us       []decl.Unreadable
	}{
		{"f", "", property{values: []string{"net8.0", "$(X)", "8"}, line: 3},
			[]decl.Decl{{Product: "dotnet", Version: "8.0", Source: decl.Source{File: "f", Line: 3}}},
			[]decl.Unreadable{{Text: "$(X)", Reason: "is written as an MSBuild property, whose value this file does not settle", Moving: true, Source: decl.Source{File: "f", Line: 3}}, {Text: "8", Reason: "is not a target framework moniker", Source: decl.Source{File: "f", Line: 3}}}},
		{"f", ".NETFramework", property{values: []string{"v4.8"}}, []decl.Decl{{Product: "dotnetfx", Version: "4.8", Source: decl.Source{File: "f"}}}, nil},
		{"f", "", property{}, nil, nil},
	} {
		if ds, us := targets(tt.file, tt.id, tt.p); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("targets(%q, %q, %+v) = %+v, %+v, want %+v, %+v", tt.file, tt.id, tt.p, ds, us, tt.ds, tt.us)
		}
	}
}

func TestIdentifier(t *testing.T) {
	for _, tt := range []struct {
		props []property
		group int
		id    string
		ok    bool
	}{
		{nil, 1, ".netframework", true},
		{[]property{{name: "targetframeworkidentifier", values: []string{"A"}, group: 1}, {name: "targetframeworkidentifier", values: []string{"B"}, group: 2}}, 1, "A", true},
		{[]property{{name: "targetframeworkidentifier", values: []string{"A"}, group: 1}, {name: "targetframeworkidentifier", values: []string{"B"}, group: 2}}, 3, "B", true},
		{[]property{{name: "targetframework", values: []string{"net8.0"}}, {name: "targetframeworkidentifier", values: []string{"A"}, group: 2}}, 1, "A", true},
		{[]property{{name: "targetframework", values: []string{"net8.0"}}}, 1, "", false},
		{[]property{{name: "targetframeworks", values: []string{"net8.0"}}}, 1, "", false},
		{[]property{{name: "targetframework"}, {name: "targetframeworkidentifier", group: 1}}, 1, ".netframework", true},
		{[]property{{name: "targetframeworkversion", values: []string{"v4.5"}}}, 1, ".netframework", true},
	} {
		if id, ok := identifier(tt.props, tt.group); id != tt.id || ok != tt.ok {
			t.Errorf("identifier(%+v, %d) = %q, %v, want %q, %v", tt.props, tt.group, id, ok, tt.id, tt.ok)
		}
	}
}

func TestTarget(t *testing.T) {
	for _, tt := range []struct {
		id, text, product, version, reason string
		moving                             bool
	}{
		{"", "net8.0-windows", "dotnet", "8.0", "", false},
		{"", "8", "", "", "is not a target framework moniker", false},
		{".NETFramework", "V4.7.2", "dotnetfx", "4.7.2", "", false},
		{".netframework", "3.5", "dotnetfx", "3.5-sp1", "", false},
		{".NETCoreApp", "v3.1", "dotnet", "3.1", "", false},
		{"Silverlight", "v5.0", "silverlight", "5.0", "", false},
		{".NETFramework", "latest", "", "", "is not a target framework version", false},
		{".NETFramework", "v", "", "", "is not a target framework version", false},
		{"", "$(X)", "", "", "is written as an MSBuild property, whose value this file does not settle", true},
		{"$(X)", "v4.5", "", "", "is written as an MSBuild property, whose value this file does not settle", true},
		{"", "", "", "", "is not a target framework moniker", false},
	} {
		if product, version, reason, moving := target(tt.id, tt.text); product != tt.product || version != tt.version || reason != tt.reason || moving != tt.moving {
			t.Errorf("target(%q, %q) = %q, %q, %q, %v, want %q, %q, %q, %v", tt.id, tt.text, product, version, reason, moving, tt.product, tt.version, tt.reason, tt.moving)
		}
	}
}

// The monikers are those the documentation of .NET and NuGet list.
func TestMoniker(t *testing.T) {
	for _, tt := range []struct{ text, product, version, reason string }{
		{"net8.0", "dotnet", "8.0", ""},
		{"net10.0", "dotnet", "10.0", ""},
		{"net5.0", "dotnet", "5.0", ""},
		{"net5", "dotnet", "5", ""},
		{"NET8.0-Windows10.0.19041", "dotnet", "8.0", ""},
		{"netcoreapp3.1", "dotnet", "3.1", ""},
		{"netcoreapp21", "dotnet", "2.1", ""},
		{"net48", "dotnetfx", "4.8", ""},
		{"net472", "dotnetfx", "4.7.2", ""},
		{"net4.7.2", "dotnetfx", "4.7.2", ""},
		{"net35", "dotnetfx", "3.5-sp1", ""},
		{"net11", "dotnetfx", "1.1", ""},
		{".NETFramework472", "dotnetfx", "4.7.2", ""},
		{"netstandard2.0", "netstandard", "2.0", ""},
		{"dotnet5.4", "netplatform", "5.4", ""},
		{"uap10.0", "uap", "10.0", ""},
		{"uap", "uap", "", ""},
		{"portable-net45+win8", "portable", "", ""},
		{"net", "", "", "is not a target framework moniker"},
		{"net8.x", "", "", "is not a target framework moniker"},
		{"uap10.x", "", "", "is not a target framework moniker"},
		{"8.0", "", "", "is not a target framework moniker"},
		{"-windows", "", "", "is not a target framework moniker"},
		{"", "", "", "is not a target framework moniker"},
	} {
		if product, version, reason := moniker(tt.text); product != tt.product || version != tt.version || reason != tt.reason {
			t.Errorf("moniker(%q) = %q, %q, %q, want %q, %q, %q", tt.text, product, version, reason, tt.product, tt.version, tt.reason)
		}
	}
}

func TestMonikerParts(t *testing.T) {
	for _, tt := range []struct {
		text, identifier, digits string
		ok                       bool
	}{
		{"Net8.0-Windows", "net", "8.0", true},
		{".NETFramework472", "net", "472", true},
		{".NETCoreApp3.1", "netcoreapp", "3.1", true},
		{"monoandroid", "monoandroid", "", true},
		{"8.0", "", "", false},
		{"-x", "", "", false},
		{"", "", "", false},
	} {
		if identifier, digits, ok := monikerParts(tt.text); identifier != tt.identifier || digits != tt.digits || ok != tt.ok {
			t.Errorf("monikerParts(%q) = %q, %q, %v, want %q, %q, %v", tt.text, identifier, digits, ok, tt.identifier, tt.digits, tt.ok)
		}
	}
}

func TestMajor(t *testing.T) {
	for _, tt := range []struct {
		v    string
		want int
	}{
		{"4.7.2", 4}, {"10", 10}, {"99999999999999999999.0", math.MaxInt}, {"", math.MaxInt},
	} {
		if got := major(tt.v); got != tt.want {
			t.Errorf("major(%q) = %d, want %d", tt.v, got, tt.want)
		}
	}
}

func TestSpread(t *testing.T) {
	for _, tt := range []struct{ digits, want string }{
		{"472", "4.7.2"}, {"8", "8"}, {"", ""},
	} {
		if got := spread(tt.digits); got != tt.want {
			t.Errorf("spread(%q) = %q, want %q", tt.digits, got, tt.want)
		}
	}
}

func TestFramework(t *testing.T) {
	for _, tt := range []struct{ v, want string }{
		{"3.5", "3.5-sp1"}, {"3.0", "3.0"}, {"4.8.1", "4.8.1"}, {"", ""},
	} {
		if got := framework(tt.v); got != tt.want {
			t.Errorf("framework(%q) = %q, want %q", tt.v, got, tt.want)
		}
	}
}

func TestNumeric(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"0", true}, {"9.10", true}, {"4.x", false}, {"/", false}, {":", false}, {"-1", false}, {"", false},
	} {
		if got := numeric(tt.s); got != tt.want {
			t.Errorf("numeric(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestSettle(t *testing.T) {
	for _, tt := range []struct {
		sets []setting
		want []property
	}{
		{[]setting{{name: "x", value: "net6.0"}, {name: "targetframework", value: "$(X)", line: 2, group: 1}, {name: "targetframework", value: "net8.0", line: 3, group: 1}},
			[]property{{"targetframework", []string{"net8.0"}, 3, 1}}},
		// What is imported may set it again.
		{[]setting{{name: "x", value: "net6.0"}, {}, {name: "targetframework", value: "$(x)"}}, []property{{name: "targetframework", values: []string{"$(x)"}}}},
		{nil, nil},
	} {
		if got := settle(tt.sets); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("settle(%+v) = %+v, want %+v", tt.sets, got, tt.want)
		}
	}
}

func TestOver(t *testing.T) {
	for _, tt := range []struct {
		s     setting
		props []property
		known map[string]string
		want  []property
	}{
		{setting{name: "targetframework", value: "$(x)", line: 2, group: 1}, []property{{name: "targetframework", values: []string{"a"}}, {name: "targetframeworks"}}, map[string]string{"x": "b"},
			[]property{{name: "targetframeworks"}, {"targetframework", []string{"b"}, 2, 1}}},
		{setting{name: "targetframework", value: "b", conditional: true}, []property{{name: "targetframework", values: []string{"a"}}}, nil,
			[]property{{name: "targetframework", values: []string{"a"}}, {name: "targetframework", values: []string{"b"}}}},
		{setting{name: "targetframeworks", value: "$(TargetFrameworks);b"}, []property{{name: "targetframeworks", values: []string{"a"}}}, nil,
			[]property{{name: "targetframeworks", values: []string{"a"}}, {name: "targetframeworks", values: []string{"b"}}}},
		{setting{name: "x", value: "b"}, []property{{name: "targetframework"}}, nil, []property{{name: "targetframework"}}},
		{setting{}, nil, nil, nil},
	} {
		if got := tt.s.over(tt.props, tt.known); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.over(%+v, %q) = %+v, want %+v", tt.s, tt.props, tt.known, got, tt.want)
		}
	}
}

func TestValues(t *testing.T) {
	for _, tt := range []struct {
		s       setting
		earlier bool
		known   map[string]string
		want    []string
		adds    bool
	}{
		{setting{name: "a", value: "x; $(B) ;$(c)"}, false, map[string]string{"b": "y;z"}, []string{"x", "y", "z", "$(c)"}, false},
		{setting{name: "a", value: "$(A);x"}, true, nil, []string{"x"}, true},
		{setting{name: "a", value: "$(A);x"}, false, nil, []string{"$(A)", "x"}, false},
		{setting{name: "a", value: "$(b)"}, false, map[string]string{"b": full}, []string{full}, false},
		{setting{name: "a", value: "$(b)"}, false, map[string]string{"b": over}, []string{"$(b)"}, false},
		{setting{}, false, nil, nil, false},
	} {
		if got, adds := tt.s.values(tt.earlier, tt.known); !slices.Equal(got, tt.want) || adds != tt.adds {
			t.Errorf("%+v.values(%v, %.80q) = %.80q, %v, want %.80q, %v", tt.s, tt.earlier, tt.known, got, adds, tt.want, tt.adds)
		}
	}
}

func TestKnownAfter(t *testing.T) {
	for _, tt := range []struct {
		s           setting
		known, want map[string]string
	}{
		{setting{name: "a", value: "$(B).0"}, map[string]string{"b": "8"}, map[string]string{"a": "8.0", "b": "8"}},
		{setting{name: "a", value: "$(a)1"}, map[string]string{"a": "0"}, map[string]string{"a": "01"}},
		{setting{name: "a", value: ""}, map[string]string{"a": "0"}, map[string]string{"a": ""}},
		{setting{name: "a", value: "1", conditional: true}, map[string]string{"a": "0", "b": "2"}, map[string]string{"b": "2"}},
		{setting{name: "a", value: "$(c)"}, map[string]string{"a": "0"}, map[string]string{}},
		{setting{name: "a", value: "$([MSBuild]::Add(1,2))"}, nil, map[string]string{}},
		{setting{}, map[string]string{"a": "0"}, map[string]string{}},
		{setting{name: "a", value: "$(b)"}, map[string]string{"b": full}, map[string]string{"a": full, "b": full}},
		{setting{name: "a", value: "$(b)a"}, map[string]string{"a": "0", "b": full}, map[string]string{"b": full}},
	} {
		if got := tt.s.knownAfter(tt.known); !maps.Equal(got, tt.want) {
			t.Errorf("%+v.knownAfter(%.80q) = %.80q, want %.80q", tt.s, tt.known, got, tt.want)
		}
	}
}

func TestItself(t *testing.T) {
	for _, tt := range []struct {
		entry, name string
		want        bool
	}{
		{"$(TargetFrameworks)", "targetframeworks", true},
		{"$(X)", "targetframeworks", false},
		{"$(TargetFrameworks)a", "targetframeworks", false},
		{"targetframeworks", "targetframeworks", false},
		{"", "", false},
	} {
		if got := itself(tt.entry, tt.name); got != tt.want {
			t.Errorf("itself(%q, %q) = %v, want %v", tt.entry, tt.name, got, tt.want)
		}
	}
}

func TestExpand(t *testing.T) {
	for _, tt := range []struct {
		text  string
		known map[string]string
		want  string
		ok    bool
	}{
		{"net$(Major).0", map[string]string{"major": "8"}, "net8.0", true},
		{"$(x)$(X.Trim())$( x )", map[string]string{"x": "1"}, "1$(X.Trim())$( x )", true},
		{"$(y)", nil, "$(y)", true},
		{"$(x)", map[string]string{"x": over}, "", false},
		{"", nil, "", true},
	} {
		if got, ok := expand(tt.text, tt.known); got != tt.want || ok != tt.ok {
			t.Errorf("expand(%q, %.80q) = %q, %v, want %q, %v", tt.text, tt.known, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSplit(t *testing.T) {
	for _, tt := range []struct {
		list string
		want []string
	}{
		{"net8.0;net472", []string{"net8.0", "net472"}},
		{" ; net8.0 ;\n net472;;", []string{"net8.0", "net472"}},
		{"$(X.Replace(';', '(a)'));b", []string{"$(X.Replace(';', '(a)'))", "b"}},
		{"a);b", []string{"a)", "b"}},
		{"(a;b", []string{"(a;b"}},
		{";", nil},
		{"", nil},
	} {
		if got := split(tt.list); !slices.Equal(got, tt.want) {
			t.Errorf("split(%q) = %q, want %q", tt.list, got, tt.want)
		}
	}
}

func TestSettings(t *testing.T) {
	for _, tt := range []struct {
		data    []byte
		want    []setting
		skipped string
	}{
		{[]byte(`<Project>
<PropertyGroup><A>1</A>
<B Condition="x"> 2
</B></PropertyGroup>
<Import Project="x"/>
<PropertyGroup Condition="'$(A)' == ''"><C>3</C></PropertyGroup>
<Choose><When Condition="x"><PropertyGroup><D>4</D></PropertyGroup></When>
<Otherwise><PropertyGroup><D>5</D></PropertyGroup></Otherwise></Choose>
<PropertyGroup><E>6</E></PropertyGroup>
<ItemGroup><ProjectReference><F>7</F></ProjectReference></ItemGroup>
<Target><PropertyGroup><G>8</G></PropertyGroup></Target>
</Project>`), []setting{
			{"a", "1", 2, 1, false},
			{"b", "2", 3, 1, true},
			{},
			{"c", "3", 6, 2, true},
			{"d", "4", 7, 3, true},
			{"d", "5", 8, 4, true},
			{"e", "6", 9, 5, false},
		}, ""},
		{nil, nil, ""},
		{[]byte("<Project>"), nil, "not XML"},
	} {
		if got, skipped := settings(tt.data); !slices.Equal(got, tt.want) || skipped != tt.skipped {
			t.Errorf("settings(%s) = %+v, %q, want %+v, %q", tt.data, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestSets(t *testing.T) {
	for _, tt := range []struct {
		stack []string
		want  bool
	}{
		{[]string{"Project", "PropertyGroup"}, true},
		{[]string{"Project", "Choose", "When", "PropertyGroup"}, true},
		{[]string{"Project", "Choose", "Otherwise", "PropertyGroup"}, true},
		{[]string{"Project", "Target", "PropertyGroup"}, false},
		{[]string{"Project", "ItemGroup"}, false},
		{[]string{"PropertyGroup"}, false},
		{nil, false},
	} {
		if got := sets(tt.stack); got != tt.want {
			t.Errorf("sets(%q) = %v, want %v", tt.stack, got, tt.want)
		}
	}
}

func TestConditional(t *testing.T) {
	for _, tt := range []struct {
		t    xml.StartElement
		want bool
	}{
		{xml.StartElement{Name: xml.Name{Local: "A"}, Attr: []xml.Attr{{Name: xml.Name{Local: "Label"}}, {Name: xml.Name{Local: "Condition"}}}}, true},
		{xml.StartElement{Name: xml.Name{Local: "Otherwise"}}, true},
		{xml.StartElement{Name: xml.Name{Local: "A"}, Attr: []xml.Attr{{Name: xml.Name{Local: "Label"}}}}, false},
		{xml.StartElement{}, false},
	} {
		if got := conditional(tt.t); got != tt.want {
			t.Errorf("conditional(%+v) = %v, want %v", tt.t, got, tt.want)
		}
	}
}
