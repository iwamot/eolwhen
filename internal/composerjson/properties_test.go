package composerjson

import (
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/span"
	"github.com/iwamot/eolwhen/internal/spantest"
)

// release reports whether v is a plain release, with the v Composer allows
// in front: numbers between dots, read a character at a time rather than by
// the package's own reading.
func release(v string) bool {
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return false
	}
	for part := range strings.SplitSeq(v, ".") {
		if part == "" || len(part) > 18 || strings.Trim(part, "0123456789") != "" {
			return false
		}
	}
	return true
}

// TestAnExclusionNarrowsNothing holds that excluding one version changes no
// answer, and that an exclusion of something that is not a plain release is
// not read past.
func TestAnExclusionNarrowsNothing(t *testing.T) {
	bases := [][]string{
		{"^8.0"}, {"~8.1"}, {">=8.0", "<9"}, {"8.1.3"}, {"=8.1"}, {"<=8.1"},
		{"8.1.*"}, {">=8.0"}, {"v8.1"}, {"x"}, {"^8.0", "^8.1"},
	}
	excluded := []string{
		"8.0.3", "8.1", "8", "9", "v8.0.3", "8.1.0-RC1", "8.1.0RC1", "x",
		"+8", "1_0", "٤", "",
	}
	for _, base := range bases {
		without, okWithout := allows(strings.Join(base, " "))
		for _, v := range excluded {
			for _, spelled := range []string{"!=" + v, "!= " + v} {
				for at := 0; at <= len(base); at++ {
					fields := slices.Insert(slices.Clone(base), at, spelled)
					for _, sep := range []string{" ", ",", ", "} {
						constraint := strings.Join(fields, sep)
						got, ok := allows(constraint)
						wantOK := okWithout && release(v)
						if ok != wantOK || (ok && got != without) {
							t.Errorf("allows(%q) = %+v, %v; want %+v, %v", constraint, got, ok, without, wantOK)
						}
					}
				}
			}
		}
	}
}

var composerOps = []spantest.Op{
	{Text: "", Means: spantest.Exactly, Wild: spantest.Under},
	{Text: "=", Means: spantest.Exactly},
	{Text: "==", Means: spantest.Exactly},
	{Text: ">=", Means: spantest.AtLeast},
	{Text: ">", Means: spantest.Above, Edge: true},
	{Text: "<", Means: spantest.Below},
	{Text: "<=", Means: spantest.UpTo},
	{Text: "^", Means: spantest.Caret},
	{Text: "~", Means: spantest.Tilde},
	{Text: "!=", Means: spantest.Except, Edge: true},
	{Text: "<>", Means: spantest.Except, Edge: true},
}

var composerVersions = []string{
	"8", "9", "8.0", "8.1", "8.5", "9.0", "10.4", "0.3.0", "0.0.3", "1.2.3", "8.0.3", "10.4.0", "v1.2.3", "v8.1",
	"8.*", "8.1.*", "8.x", "8.1.x", "8.*.*", "*", "x", "x.*", "latest", "8.1.0rc1", "dev-main", "8.x-dev",
}

// TestAllowsHoldsWhatTheConstraintAdmits reads every constraint there is to
// write with those, alone and beside every other, separated in each of the
// ways Composer allows and with an operator held away from its version.
func TestAllowsHoldsWhatTheConstraintAdmits(t *testing.T) {
	clauses := spantest.Clauses(composerOps, composerVersions, "v", "*", "x")
	check := func(sep string, cs ...spantest.Clause) {
		for _, space := range []string{"", " "} {
			var written []string
			for _, c := range cs {
				written = append(written, c.Op+space+c.Version)
			}
			constraint := strings.Join(written, sep)
			got, ok := allows(constraint)
			spantest.Check(t, constraint, got, ok, cs...)
		}
	}
	check("")
	for _, a := range clauses {
		check("", a)
		for _, b := range clauses {
			for _, sep := range []string{" ", ",", ", "} {
				check(sep, a, b)
			}
		}
	}
}

// TestADashHoldsBothEnds writes every version with every other as the two
// ends of a range, alone and with a requirement on either side. An upper end
// admits the line it names as well as everything short of it.
func TestADashHoldsBothEnds(t *testing.T) {
	through := func(bound []int) spantest.Admits {
		upTo, line := spantest.UpTo(bound), spantest.Under(bound)
		return func(v []int) bool { return upTo(v) || line(v) }
	}
	from := spantest.Clauses([]spantest.Op{{Means: spantest.AtLeast}}, composerVersions, "v")
	to := spantest.Clauses([]spantest.Op{{Means: through}}, composerVersions, "v")
	beside := spantest.Clauses([]spantest.Op{{Text: "<", Means: spantest.Below}, {Text: "^", Means: spantest.Caret}}, []string{"8.1", "9"}, "v")
	for _, a := range from {
		for _, b := range to {
			ends := a.Version + " - " + b.Version
			got, ok := allows(ends)
			spantest.Check(t, ends, got, ok, a, b)
			for _, c := range beside {
				for _, constraint := range []string{ends + " " + c.Op + c.Version, c.Op + c.Version + ", " + ends} {
					got, ok := allows(constraint)
					spantest.Check(t, constraint, got, ok, a, b, c)
				}
			}
		}
	}
}

// TestAStabilityFlagMovesNoEnd puts every flag on every requirement, alone
// and beside another. The one it does move, a <=, is not read.
func TestAStabilityFlagMovesNoEnd(t *testing.T) {
	for _, op := range composerOps {
		for _, v := range composerVersions {
			for _, beside := range []string{"", " <10", ",>=8.0", ", ^8.0@dev"} {
				want, wantOK := allows(op.Text + v + beside)
				if op.Text == "<=" {
					want, wantOK = span.Span{}, false
				}
				for _, flag := range []string{"@dev", "@alpha", "@beta", "@RC", "@stable"} {
					constraint := op.Text + v + flag + beside
					if got, ok := allows(constraint); got != want || ok != wantOK {
						t.Errorf("allows(%q) = %+v, %v; want %+v, %v", constraint, got, ok, want, wantOK)
					}
				}
			}
		}
	}
}

// TestCaseSaysNothing holds that a constraint in capitals is the same one.
func TestCaseSaysNothing(t *testing.T) {
	for _, op := range composerOps {
		for _, v := range composerVersions {
			constraint := op.Text + v + " <10@rc"
			want, wantOK := allows(constraint)
			if got, ok := allows(strings.ToUpper(constraint)); got != want || ok != wantOK {
				t.Errorf("allows(%q) = %+v, %v; want %+v, %v", strings.ToUpper(constraint), got, ok, want, wantOK)
			}
		}
	}
}

// TestAllowsReadsNoUnion holds that a constraint closed on its own is not
// read once it is one side of a union, or has a branch beside it.
func TestAllowsReadsNoUnion(t *testing.T) {
	closed := []string{"^7.4", "^8.0", "~8.1", "8.1.*", ">=8.0 <9.0", "8.0 - 8.1", "1.0", "2.0"}
	for _, a := range closed {
		if _, ok := allows(a); !ok {
			t.Errorf("allows(%q) is not read", a)
		}
		spelled := []string{a + " dev-main"}
		for _, b := range closed {
			for _, join := range []string{" || ", "||", "|", " | "} {
				spelled = append(spelled, a+join+b)
			}
		}
		for _, constraint := range spelled {
			if got, ok := allows(constraint); ok {
				t.Errorf("allows(%q) = %+v; want nothing", constraint, got)
			}
		}
	}
}

// TestTrimWildcardTakesEveryWildcardOffTheEnd writes a line with wildcards
// after it, and finds none where there is no line or no wildcard last.
func TestTrimWildcardTakesEveryWildcardOffTheEnd(t *testing.T) {
	for _, line := range []string{"8", "8.1", "8.1.2", "*", "x", "", "latest", "8.*.1", "8.x-dev"} {
		if got, wild := trimWildcard(line); wild || got != line {
			t.Errorf("trimWildcard(%q) = %q, %v; want it as it is", line, got, wild)
		}
		for _, end := range []string{".*", ".x", ".*.*", ".x.x", ".*.x"} {
			if got, wild := trimWildcard(line + end); !wild || got != line {
				t.Errorf("trimWildcard(%q) = %q, %v; want %q", line+end, got, wild, line)
			}
		}
	}
}

// TestSplitTakesTheOperatorOffTheFront joins every operator and version,
// with the v Composer allows and without it.
func TestSplitTakesTheOperatorOffTheFront(t *testing.T) {
	for _, op := range []string{"", "=", "==", "!=", "<>", ">", ">=", "<", "<=", "^", "~"} {
		for _, v := range []string{"8.0", "9", "8.1.*", "latest", ""} {
			for _, written := range []string{v, "v" + v} {
				if gotOp, gotV := split(op + written); gotOp != op || gotV != v {
					t.Errorf("split(%q) = %q, %q; want %q, %q", op+written, gotOp, gotV, op, v)
				}
			}
		}
	}
}

// TestPlatformIsAReservedNameAndNoPackage writes every reserved name with
// more after it, and as the vendor of a package: a slash is what makes a
// package of any of them. php is reserved too, and is software.
func TestPlatformIsAReservedNameAndNoPackage(t *testing.T) {
	for name, want := range map[string]bool{
		"ext-json": true, "lib-openssl": true, "composer": true, "composer-runtime-api": true, "composer-plugin-api": true,
		"hhvm": true, "php-64bit": true, "php-zts": true,
		"php": false, "ext": false, "lib": false, "hhvm-nightly": false, "phpunit": false, "my-ext-json": false, "": false,
	} {
		if got := platform(name); got != want {
			t.Errorf("platform(%q) = %v; want %v", name, got, want)
		}
		for _, pkg := range []string{name + "/semver", name + "/", "acme/" + name} {
			if platform(pkg) {
				t.Errorf("platform(%q) = true", pkg)
			}
		}
	}
}

func TestReasonSaysWhoDecides(t *testing.T) {
	for runtime, who := range map[bool]string{false: "so the lockfile decides", true: "so whatever the host has decides"} {
		if got := reason(runtime); got != "names no single version here, "+who+" which one" {
			t.Errorf("reason(%v) = %q", runtime, got)
		}
	}
}

// names are members of require, and the product each is looked up as. One
// with no product is passed over.
var names = map[string]string{
	"laravel/framework": "laravel/framework", "Laravel/Framework": "laravel/framework", "composer/semver": "composer/semver",
	"php": "php", "PHP": "php", "ext-json": "", "Ext-JSON": "", "composer": "", "": "",
}

// constraints are ranges, and what is read in each. One that does not close
// is set aside.
var constraints = []struct{ text, from, below string }{
	{"^8.0", "8.0", "9"}, {">=8.0 <9.0", "8.0", "9.0"}, {"8.1.*", "8.1", "8.2"}, {"8.0 - 8.1", "8.0", "8.2"},
	{"^7.4 || ^8.0", "", ""}, {">=7.4", "", ""}, {"dev-main", "", ""}, {"", "", ""},
}

// TestExtractReadsWhatIsRequired writes every name with every constraint in
// one of the two members a project requires packages in, with every name in
// the other, and among members that require nothing.
func TestExtractReadsWhatIsRequired(t *testing.T) {
	for a := range names {
		for b := range names {
			for i, c := range constraints {
				d := constraints[(i+4)%len(constraints)]
				doc := "{\n\"name\": \"acme/site\",\n" +
					"\"require\": {\n\"" + a + "\": \"" + c.text + "\"},\n" +
					"\"autoload\": {\"psr-4\": {\"App\\\\\": \"src/\"}},\n" +
					"\"suggest\": {\"symfony/symfony\": \"^5.0\"},\n" +
					"\"require-dev\": {\n\n\"" + b + "\": \"" + d.text + "\"}}"
				var wantDs []decl.Decl
				var wantUs []decl.Unreadable
				for _, r := range []struct {
					name, text, from, below string
					line                    int
				}{{a, c.text, c.from, c.below, 4}, {b, d.text, d.from, d.below, 9}} {
					src := decl.Source{File: "app/composer.json", Line: r.line}
					product, ecosystem, who := names[r.name], "composer", "the lockfile"
					if product == "php" {
						ecosystem, who = "", "whatever the host has"
					}
					switch {
					case product == "":
					case r.below == "":
						wantUs = append(wantUs, decl.Unreadable{Source: src, Ecosystem: ecosystem, Product: product, Text: r.text,
							Reason: "names no single version here, so " + who + " decides which one", Moving: true})
					default:
						wantDs = append(wantDs, decl.Decl{Ecosystem: ecosystem, Product: product, Version: r.text,
							Allows: span.Span{From: r.from, Below: r.below}, Source: src})
					}
				}
				ds, us, skipped := Extract("app/composer.json", []byte(doc))
				if skipped != "" || !slices.Equal(ds, wantDs) || !slices.Equal(us, wantUs) {
					t.Errorf("Extract(%s) = %+v, %+v, %q; want %+v, %+v", doc, ds, us, skipped, wantDs, wantUs)
				}
			}
		}
	}
}

// TestExtractReadsAWholeManifestOrNothing cuts a manifest short everywhere
// it can be, and gives each member it reads a shape it does not have.
func TestExtractReadsAWholeManifestOrNothing(t *testing.T) {
	const whole = `{"name": "acme/site", "require": {"laravel/framework": "^8.0", "php": ">=7.4"}, "require-dev": {}}`
	bodies := map[string]string{
		whole + "{}":                     decl.NotJSON,
		`["require"]`:                    decl.Shape,
		`{"name": "acme/site"}`:          "",
		`{}`:                             "",
		`{"require": {}}`:                "",
		`{"require": {"ext-json": "*"}}`: "",
		`{"requires": ["laravel"]}`:      "",
	}
	for i := range len(whole) {
		bodies[whole[:i]] = decl.NotJSON
	}
	for _, member := range []string{"require", "require-dev"} {
		for _, v := range []string{`"laravel/framework"`, `["php"]`, `8`, `null`, `{"php": 8}`, `{"php": ["^8.0"]}`} {
			bodies[`{"`+member+`": `+v+`}`] = decl.Shape
			bodies[`{"require": {"laravel/framework": "^8.0"}, "`+member+`": `+v+`}`] = decl.Shape
		}
	}
	for body, want := range bodies {
		ds, us, skipped := Extract("composer.json", []byte(body))
		if ds != nil || us != nil || skipped != want {
			t.Errorf("Extract(%q) = %+v, %+v, %q; want nothing and %q", body, ds, us, skipped, want)
		}
	}
}

// TestMatchesOneNameAlone holds that no change to the one name is a match.
func TestMatchesOneNameAlone(t *testing.T) {
	const name = "composer.json"
	if !Matches(name) {
		t.Errorf("Matches(%q) = false", name)
	}
	others := []string{"", "composer.lock", "package.json", "Composer.json", "app/" + name}
	for i := range len(name) {
		others = append(others, name[:i], name[i+1:], name+name[i:])
	}
	for _, other := range others {
		if Matches(other) {
			t.Errorf("Matches(%q) = true", other)
		}
	}
}
