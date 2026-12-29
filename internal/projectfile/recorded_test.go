package projectfile

import (
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/recorded"
)

type answers struct {
	// Monikers has the framework and the version NuGet reads each as.
	Monikers map[string]string
	// Projects are the ones MSBuild took, with the framework and the version
	// of each build, which are empty for one it has no framework for.
	Projects []struct {
		Text    string
		Targets []string
	}
}

// TestMonikerAgreesWithNuGet holds a moniker to the product and the version
// NuGet makes of it. A framework that is not one of the two .NETs has only
// to stay apart from them.
//
// NuGet also reads the name a framework has inside a build, with a comma
// before its version, which is not a moniker.
func TestMonikerAgreesWithNuGet(t *testing.T) {
	for text, answer := range recorded.Load[answers](t, "testdata/dotnet.json").Monikers {
		if strings.Contains(text, ",") {
			continue
		}
		product, version, reason := moniker(text)
		want := runtimes([]string{answer})
		var got []string
		if reason == "" {
			got = declared([]decl.Decl{{Product: product, Version: version}})
		}
		if !slices.Equal(got, want) {
			t.Errorf("moniker(%q) = %q, %q, %q; NuGet reads %q", text, product, version, reason, answer)
		}
	}
}

// beyond are what a recorded project writes that MSBuild settles with more
// than the file: a property from the SDK or from nowhere, one set later,
// before an import or under a condition, a list added to before the file has
// one, and a function.
var beyond = []string{
	"$(Nowhere)", "$(Bundled", "$(late)", "<Import Project=\"nowhere", "</a><a Condition=", "Sdk\">\n<PropertyGroup><TargetFrameworks>$(TargetFrameworks)", ".Replace(",
}

// either are what makes a recorded project say more than one build of it
// takes: a condition, and two ways of saying the framework, where the build
// takes one and a restore may take the other.
var either = []string{" Condition=", "</TargetFramework>\n<TargetFrameworks>", "</TargetFramework>\n<TargetFrameworkVersion>"}

// TestExtractAgreesWithMSBuild holds a project to the frameworks MSBuild
// builds it for.
//
// Two forms are not read. A character may be written as a percent sign and
// its number, which nothing in a moniker calls for. And an older project with
// no version is built for one MSBuild has as its default, which is not a
// declaration.
func TestExtractAgreesWithMSBuild(t *testing.T) {
	for _, project := range recorded.Load[answers](t, "testdata/dotnet.json").Projects {
		if strings.Contains(project.Text, "%") || strings.Contains(project.Text, "<TargetFrameworkVersion></") {
			continue
		}
		ds, us, skipped := Extract("App.csproj", []byte(project.Text))
		got, want := declared(ds), runtimes(project.Targets)
		has := func(s string) bool { return strings.Contains(project.Text, s) }
		moving := slices.ContainsFunc(us, func(u decl.Unreadable) bool { return u.Moving })
		ok := skipped == ""
		switch {
		case slices.ContainsFunc(beyond, has):
			ok = ok && moving && within(got, want)
		case slices.ContainsFunc(either, has):
			ok = ok && !moving && within(want, got)
		default:
			ok = ok && !moving && slices.Equal(got, want)
		}
		if !ok {
			t.Errorf("%s: read %q, %+v, %q; MSBuild builds for %q", project.Text, got, us, skipped, project.Targets)
		}
	}
}

// within reports whether every one of some builds is among others.
func within(some, others []string) bool {
	return !slices.ContainsFunc(some, func(s string) bool { return !slices.Contains(others, s) })
}

// runtimes are the answers that are a version of .NET or of the .NET
// Framework, under the names the catalog has for them.
func runtimes(targets []string) []string {
	var out []string
	for _, target := range targets {
		framework, version, _ := strings.Cut(target, " ")
		product, ok := map[string]string{".netcoreapp": "dotnet", ".netframework": "dotnetfx"}[strings.ToLower(framework)]
		if ok && short(version) != "" {
			out = append(out, product+" "+short(version))
		}
	}
	return unique(out)
}

// declared are the declarations of the two, in the same words.
func declared(ds []decl.Decl) []string {
	var out []string
	for _, d := range ds {
		if d.Product == "dotnet" || d.Product == "dotnetfx" {
			out = append(out, d.Product+" "+short(strings.TrimSuffix(d.Version, "-sp1")))
		}
	}
	return unique(out)
}

// short is a version without the zeros that change nothing: those at its
// end, and those before a number.
func short(version string) string {
	var out []string
	for part := range strings.SplitSeq(version, ".") {
		out = append(out, strings.TrimLeft(part, "0"))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, ".")
}

func unique(words []string) []string {
	slices.Sort(words)
	return slices.Compact(words)
}
