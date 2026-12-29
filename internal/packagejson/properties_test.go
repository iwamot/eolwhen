package packagejson

import (
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/spantest"
)

// line reads a version npm leaves unfinished as the line it names, and one
// written in full as itself.
func line(bound []int) spantest.Admits { return spantest.Line(len(bound))(bound) }

// throughLine admits everything up to the end of the line the bound names.
func throughLine(bound []int) spantest.Admits {
	below := spantest.Below(bound)
	return func(v []int) bool { return below(v) || line(bound)(v) }
}

// pastLine admits everything past the end of the line the bound names.
func pastLine(bound []int) spantest.Admits {
	return func(v []int) bool { return !throughLine(bound)(v) }
}

// npmOps read a version ending in a wildcard as they read one left
// unfinished: ^4.x is ^4.
var npmOps = []spantest.Op{
	{Text: "", Means: line, Wild: line},
	{Text: "=", Means: line, Wild: line},
	{Text: ">=", Means: spantest.AtLeast, Wild: spantest.AtLeast},
	{Text: ">", Means: pastLine, Wild: pastLine, Edge: true},
	{Text: "<", Means: spantest.Below, Wild: spantest.Below},
	{Text: "<=", Means: throughLine, Wild: throughLine},
	{Text: "^", Means: spantest.Caret, Wild: spantest.Caret},
	{Text: "~", Means: spantest.NpmTilde, Wild: spantest.NpmTilde},
}

var npmVersions = []string{
	"4", "6", "18", "19", "20", "1.2", "3.4", "18.1", "4.0.0", "5.0.0", "4.18.2", "13.4.1", "1.3.0",
	"0.3.0", "0.0.3", "18.1.0", "v1.3.0", "v18",
	"18.x", "3.4.x", "1.X", "1.2.*", "1.x.x", "1.X.*",
	"*", "x", "x.2", "x.x", "one.two", "latest", "next", "1.0.0-beta.1",
}

// TestAllowsHoldsWhatTheRequirementAdmits reads every requirement there is
// to write with those, alone and beside every other, with an operator held
// against its version and away from it.
func TestAllowsHoldsWhatTheRequirementAdmits(t *testing.T) {
	clauses := spantest.Clauses(npmOps, npmVersions, "v", "x", "X", "*")
	check := func(cs ...spantest.Clause) {
		for _, space := range []string{"", " "} {
			var written []string
			for _, c := range cs {
				written = append(written, c.Op+space+c.Version)
			}
			for _, sep := range []string{" ", "  "} {
				requirement := strings.Join(written, sep)
				got, ok := allows(requirement)
				spantest.Check(t, requirement, got, ok, cs...)
			}
		}
	}
	check()
	for _, a := range clauses {
		check(a)
		for _, b := range clauses {
			check(a, b)
		}
	}
}

// TestBetweenHoldsBothEnds joins every two versions with a dash. It holds
// what is from the lower end up and in the line of the upper one or below it,
// and is read where both name a version.
func TestBetweenHoldsBothEnds(t *testing.T) {
	op := func(text string) []spantest.Op {
		for _, o := range npmOps {
			if o.Text == text {
				return []spantest.Op{o}
			}
		}
		panic(text)
	}
	from := spantest.Clauses(op(">="), npmVersions, "v", "x", "X", "*")
	to := spantest.Clauses(op("<="), npmVersions, "v", "x", "X", "*")
	for _, a := range from {
		for _, b := range to {
			for _, front := range []string{"", "=", "v"} {
				if front == "v" && (strings.HasPrefix(a.Version, "v") || strings.HasPrefix(b.Version, "v")) {
					continue
				}
				for _, dash := range []string{" - ", "  -  "} {
					requirement := front + a.Version + dash + front + b.Version
					got, ok := allows(requirement)
					spantest.Check(t, requirement, got, ok, a, b)
				}
			}
		}
	}
	for _, requirement := range []string{"4 -", "- 4", "4 - 5 6", "4 - 5 - 6", "4 -5", "4- 5", "^4 - 5", "4 - <5", "4 - 5 || 6", ">=4 - 5"} {
		if got, ok := allows(requirement); ok {
			t.Errorf("allows(%q) = %+v; want nothing", requirement, got)
		}
	}
}

// TestAllowsReadsNothingButOneRange holds that a requirement closed on its
// own is not read once it is one side of a union, or
// what follows the name of somewhere else to install from.
func TestAllowsReadsNothingButOneRange(t *testing.T) {
	closed := []string{"^1", "^2", "1.0.0", "2.0.0", "18.x", ">=4 <6"}
	var unread []string
	for _, a := range closed {
		if _, ok := allows(a); !ok {
			t.Errorf("allows(%q) is not read", a)
		}
		for _, from := range []string{
			"npm:lodash-es@", "workspace:", "file:../shared/", "github:owner/repo#", "owner/repo#",
			"git+https://example.com/x.git#", "https://example.com/x.tgz?v=",
		} {
			unread = append(unread, from+a)
		}
		for _, b := range closed {
			unread = append(unread, a+" || "+b, a+"||"+b)
		}
	}
	for _, requirement := range slices.Concat(unread, []string{"workspace:*", "owner/repo", "file:../shared"}) {
		if got, ok := allows(requirement); ok {
			t.Errorf("allows(%q) = %+v; want nothing", requirement, got)
		}
	}
}

// TestSplitTakesTheOperatorOffTheFront joins every operator and version,
// with the v npm allows and without it.
func TestSplitTakesTheOperatorOffTheFront(t *testing.T) {
	for _, op := range []string{"", "=", ">", ">=", "<", "<=", "^", "~"} {
		for _, v := range []string{"4.18.2", "18", "18.x", "latest", ""} {
			for _, written := range []string{v, "v" + v} {
				if gotOp, gotV := split(op + written); gotOp != op || gotV != v {
					t.Errorf("split(%q) = %q, %q; want %q, %q", op+written, gotOp, gotV, op, v)
				}
			}
		}
	}
}

// TestTrimWildcardLeavesTheLine writes up to three wildcards after a line,
// and holds that the line comes back, and that only a last segment that is
// a wildcard whole is one.
func TestTrimWildcardLeavesTheLine(t *testing.T) {
	wild := []string{"x", "X", "*"}
	for _, line := range []string{"18", "3.4", "1.2.3", "one", "x.2", "1.2x", "xx"} {
		if got, ok := trimWildcard(line); got != line || ok {
			t.Errorf("trimWildcard(%q) = %q, %v; want it whole", line, got, ok)
		}
		for _, a := range wild {
			for _, b := range wild {
				for _, v := range []string{line + "." + a, line + "." + a + "." + b, line + "." + a + "." + b + "." + a} {
					if got, ok := trimWildcard(v); got != line || !ok {
						t.Errorf("trimWildcard(%q) = %q, %v; want %q", v, got, ok, line)
					}
				}
			}
		}
	}
	for _, a := range wild {
		for _, v := range []string{a, a + "." + a, a + ".x.*"} {
			if got, ok := trimWildcard(v); got != "" || !ok {
				t.Errorf("trimWildcard(%q) = %q, %v; want no line", v, got, ok)
			}
		}
	}
}

// dependents are the members that hold packages, which the catalog answers
// through a purl; engines holds runtimes, which it answers by name.
var dependents = []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"}

// requirements are ranges, and what is read in each. One that does not
// close is set aside.
var requirements = []struct{ text, from, below string }{
	{"~13.4.1", "13.4.1", "13.5"}, {"^12.0.0", "12.0.0", "13"}, {"18.x", "18", "19"}, {"1.3.5", "1.3.5", "1.3.6"},
	{">=2.6", "", ""}, {"^1 || ^2", "", ""}, {"latest", "", ""}, {"workspace:*", "", ""}, {"", "", ""},
}

// answer is what one requirement should come to.
func answer(member, name, text string, allowed span.Span, line int) ([]decl.Decl, []decl.Unreadable) {
	if name == "" {
		return nil, nil
	}
	src := decl.Source{File: "web/package.json", Line: line}
	ecosystem, who := "npm", "the lockfile"
	if member == "engines" {
		ecosystem, who = "", "whatever the host has"
	}
	if allowed.Below == "" {
		return nil, []decl.Unreadable{{Source: src, Ecosystem: ecosystem, Product: name, Text: text,
			Reason: "names no single version here, so " + who + " decides which one", Moving: true}}
	}
	return []decl.Decl{{Ecosystem: ecosystem, Product: name, Version: text, Allows: allowed, Source: src}}, nil
}

// TestExtractReadsEveryMember writes two requirements in every pair of
// members, with each name kept as it was spelled, among members that depend
// on nothing.
func TestExtractReadsEveryMember(t *testing.T) {
	members := append([]string{"engines"}, dependents...)
	names := []string{"next", "@angular/core", "JSONStream", "node", ""}
	for _, first := range members {
		for _, second := range members {
			if first == second {
				continue
			}
			for _, a := range names {
				for i, r := range requirements {
					b, s := names[i%len(names)], requirements[(i+5)%len(requirements)]
					doc := "{\n\"name\": \"demo\",\n\"" + first + "\": {\n\"" + a + "\": \"" + r.text + "\"},\n" +
						"\"scripts\": {\"next\": \"13.0.0\"},\n\"resolutions\": {\"vue\": \"^2\"},\n" +
						"\"" + second + "\": {\n\n\"" + b + "\": \"" + s.text + "\"}}"
					wantDs, wantUs := answer(first, a, r.text, span.Span{From: r.from, Below: r.below}, 4)
					moreDs, moreUs := answer(second, b, s.text, span.Span{From: s.from, Below: s.below}, 9)
					wantDs, wantUs = append(wantDs, moreDs...), append(wantUs, moreUs...)
					ds, us, skipped := Extract("web/package.json", []byte(doc))
					if skipped != "" || !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
						t.Errorf("Extract(%s) = %+v, %+v, %q; want %+v, %+v", doc, ds, us, skipped, wantDs, wantUs)
					}
				}
			}
		}
	}
}

// TestPackageManagerIsANameAndAnExactVersion joins every name with every
// version and hash, in the one shape the field has and in ones it does not.
func TestPackageManagerIsANameAndAnExactVersion(t *testing.T) {
	versions := map[string]bool{
		"10.18.0": true, "4.9.1": true, "1": true,
		"latest": false, "^10": false, "10.x": false, "": false, "1.0.0-rc.1": false,
	}
	for _, name := range []string{"pnpm", "yarn", "npm", "Bun", ""} {
		for version, exact := range versions {
			for _, at := range []string{"@", ""} {
				for _, hash := range []string{"", "+sha512.abc", "+sha512.a+b"} {
					text, wantName, wantVersion := name+at+version+hash, "", ""
					want := name != "" && at != "" && exact
					if want {
						wantName, wantVersion = name, version
					}
					if n, v, ok := packageManager(text); n != wantName || v != wantVersion || ok != want {
						t.Errorf("packageManager(%q) = %q, %q, %v; want %q, %q", text, n, v, ok, wantName, wantVersion)
					}
				}
			}
		}
	}
}

// TestExtractReadsThePackageManager holds that the field is answered by name
// on its own line, and that a value that is not one is a line to go and look
// at, whatever else the manifest has.
func TestExtractReadsThePackageManager(t *testing.T) {
	src := decl.Source{File: "package.json", Line: 2}
	for _, after := range []string{"", ",\n\"name\": \"demo\"", ",\n\"dependencies\": {}"} {
		for text, want := range map[string]*decl.Decl{
			"pnpm@10.18.0": {Product: "pnpm", Version: "10.18.0", Source: src}, "Bun@1.2.0+sha512.a": {Product: "Bun", Version: "1.2.0", Source: src},
			"pnpm": nil, "pnpm@latest": nil, "": nil,
		} {
			var wantDs []decl.Decl
			var wantUs []decl.Unreadable
			if want != nil {
				wantDs = []decl.Decl{*want}
			} else {
				wantUs = []decl.Unreadable{{Source: src, Text: text, Reason: "does not name a package manager and a version of it"}}
			}
			ds, us, skipped := Extract("package.json", []byte("{\n\"packageManager\": \""+text+"\""+after+"}"))
			if skipped != "" || !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
				t.Errorf("%q = %+v, %+v, %q; want %+v, %+v", text, ds, us, skipped, wantDs, wantUs)
			}
		}
	}
}

// TestExtractReadsAWholeManifestOrNothing cuts a manifest short everywhere
// it can be, and gives each member it reads a shape it does not have.
func TestExtractReadsAWholeManifestOrNothing(t *testing.T) {
	const whole = `{"packageManager": "pnpm@9.15.4", "dependencies": {"next": "~13.4.1"}, "engines": {"node": ">=22"}}`
	bodies := map[string]string{
		whole + "{}":                        decl.NotJSON,
		`["dependencies"]`:                  decl.Shape,
		`{"name": "demo"}`:                  "",
		`{}`:                                "",
		`{"dependencies": {}}`:              "",
		`{"dependencies": {"": "^1.0.0"}}`:  "",
		`{"packageManager": {"name": "p"}}`: decl.Shape,
		`{"packageManager": 10}`:            decl.Shape,
	}
	for i := range len(whole) {
		bodies[whole[:i]] = decl.NotJSON
	}
	for _, member := range append([]string{"engines"}, dependents...) {
		for _, v := range []string{`"next"`, `["next"]`, `13`, `null`, `{"next": 13}`, `{"next": {"version": "13"}}`} {
			bodies[`{"`+member+`": `+v+`}`] = decl.Shape
			bodies[`{"packageManager": "pnpm@9.15.4", "`+member+`": `+v+`}`] = decl.Shape
		}
	}
	for body, want := range bodies {
		ds, us, skipped := Extract("package.json", []byte(body))
		if ds != nil || us != nil || skipped != want {
			t.Errorf("Extract(%q) = %+v, %+v, %q; want nothing and %q", body, ds, us, skipped, want)
		}
	}
}

// TestMatchesOneNameAlone holds that no change to the one name is a match.
func TestMatchesOneNameAlone(t *testing.T) {
	const name = "package.json"
	if !Matches(name) {
		t.Errorf("Matches(%q) = false", name)
	}
	others := []string{"", "package-lock.json", "composer.json", "Package.json", "web/" + name}
	for i := range len(name) {
		others = append(others, name[:i], name[i+1:], name+name[i:])
	}
	for _, other := range others {
		if Matches(other) {
			t.Errorf("Matches(%q) = true", other)
		}
	}
}
