package main

import (
	"errors"
	"io/fs"
	"reflect"
	"runtime/debug"
	"slices"
	"testing"
	"time"

	"github.com/iwamot/eolwhen/internal/catalog"
	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/resolve"
	"github.com/iwamot/eolwhen/internal/timeline"
)

// today is the day the rows ask on, and the others the days around it.
var (
	today     = time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	yesterday = time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	thisDay   = time.Date(2026, 9, 16, 0, 0, 0, 0, time.UTC)
	tomorrow  = time.Date(2026, 9, 17, 0, 0, 0, 0, time.UTC)
	nextYear  = time.Date(2027, 9, 16, 0, 0, 0, 0, time.UTC)
)

// What the system answers for a path.
var (
	absent = &fs.PathError{Op: "stat", Path: "x", Err: fs.ErrNotExist}
	denied = &fs.PathError{Op: "stat", Path: "x", Err: fs.ErrPermission}
)

// A catalog of one product.
var pythons, _ = catalog.Decode([]byte(`{"result": [{"name": "python", "links": {"html": "https://endoflife.date/python"}, "releases": [
	{"name": "3.13", "eolFrom": "2029-10-01"}, {"name": "3.8", "eolFrom": "2024-10-07"}]}]}`))

// Two rows, a line of each kind that has none, and a file set aside.
var (
	rowsOf = []timeline.Finding{
		{Product: "redis", Cycle: "7.2", Version: "7.2.1", Matched: "name", Dated: "cycle", EOL: yesterday, Source: decl.Source{File: "b", Line: 1}},
		{Product: "go", Cycle: "1.30", Version: "1.30", Matched: "name", Dated: "cycle", EOL: nextYear, Source: decl.Source{File: "b", Line: 2}},
	}
	everything = resolve.Result{
		Findings:   rowsOf,
		Unreadable: []decl.Unreadable{{Text: "lts/x", Reason: "is odd", Source: decl.Source{File: "a", Line: 1}}, {Text: "lts/x", Reason: "is odd", Source: decl.Source{File: "a", Line: 2}}},
		Ended:      []timeline.Undated{{Product: "metabase", Cycle: "0.46", Source: decl.Source{File: "a", Line: 3}}},
		Moving:     []decl.Unreadable{{Text: "ubuntu-latest", Reason: "moves", Source: decl.Source{File: "a", Line: 5}}, {Text: "ubuntu-latest", Reason: "moves", Source: decl.Source{File: "a", Line: 6}}},
		Undated:    []timeline.Undated{{Product: "go", Cycle: "1.26", Source: decl.Source{File: "a", Line: 7}}},
		Untracked:  []decl.Decl{{Product: "biome", Version: "2.5", Source: decl.Source{File: "a", Line: 8}}},
	}
	setAside = []decl.Skipped{{File: "c", Reason: "not YAML"}}
)

func TestParseArgs(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want cliArgs
	}{
		{nil, cliArgs{dir: "."}},
		{[]string{"../x"}, cliArgs{dir: "../x", dirGiven: true}},
		{[]string{""}, cliArgs{dirGiven: true}},
		{[]string{"--json", "../x", "--within", "2w", "--verbose"}, cliArgs{dir: "../x", dirGiven: true, asJSON: true, verbose: true, within: 14 * 24 * time.Hour, withinSet: true, withinText: "2w"}},
		{[]string{"--within", "2w", "--within", "36h"}, cliArgs{dir: ".", within: 36 * time.Hour, withinSet: true, withinText: "36h"}},
		{[]string{"-h", "-v", "--instructions"}, cliArgs{dir: ".", showHelp: true, showVersion: true, showInstructions: true}},
		{[]string{"--json", "--"}, cliArgs{dir: ".", asJSON: true}},
		{[]string{"--", "--json"}, cliArgs{dir: "--json", dirGiven: true}},
		{[]string{"--", "--"}, cliArgs{dir: "--", dirGiven: true}},
		{[]string{"x", "--"}, cliArgs{dir: "x", dirGiven: true}},
	} {
		if got, err := parseArgs(tt.argv); got != tt.want || err != nil {
			t.Errorf("parseArgs(%q) = %+v, %v, want %+v", tt.argv, got, err, tt.want)
		}
	}
}

func TestParseArgsRefuses(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want string
	}{
		{[]string{"--json", "--nope", "a", "b"}, "unknown flag \"--nope\"; run `eolwhen --help` for the options"},
		{[]string{"-"}, "unknown flag \"-\"; run `eolwhen --help` for the options"},
		{[]string{"--within=2w"}, "unknown flag \"--within=2w\"; run `eolwhen --help` for the options"},
		{[]string{"a", "--within"}, "--within needs a value"},
		{[]string{"--within", "1m"}, `--within: "1m": m could mean minutes or months; use h, d, or w`},
		{[]string{"a", "b"}, `one directory per run, got "a" and "b"; loop in the shell to cover several`},
		{[]string{"a", "--", "--json"}, `one directory per run, got "a" and "--json"; loop in the shell to cover several`},
		{[]string{".", "b"}, `one directory per run, got "." and "b"; loop in the shell to cover several`},
	} {
		if got, err := parseArgs(tt.argv); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("parseArgs(%q) = %+v, %v, want %q", tt.argv, got, err, tt.want)
		}
	}
}

func TestOption(t *testing.T) {
	for _, tt := range []struct {
		a    cliArgs
		arg  string
		want cliArgs
	}{
		{cliArgs{dir: "x"}, "-h", cliArgs{dir: "x", showHelp: true}},
		{cliArgs{}, "--help", cliArgs{showHelp: true}},
		{cliArgs{}, "-v", cliArgs{showVersion: true}},
		{cliArgs{}, "--version", cliArgs{showVersion: true}},
		{cliArgs{}, "--instructions", cliArgs{showInstructions: true}},
		{cliArgs{verbose: true}, "--json", cliArgs{verbose: true, asJSON: true}},
		{cliArgs{verbose: true}, "--verbose", cliArgs{verbose: true}},
	} {
		if got, err := option(tt.a, tt.arg); got != tt.want || err != nil {
			t.Errorf("option(%+v, %q) = %+v, %v, want %+v", tt.a, tt.arg, got, err, tt.want)
		}
	}
}

func TestOptionRefuses(t *testing.T) {
	for _, tt := range []struct {
		a         cliArgs
		arg, want string
	}{
		{cliArgs{dir: "x"}, "--Json", "unknown flag \"--Json\"; run `eolwhen --help` for the options"},
		{cliArgs{}, "", "unknown flag \"\"; run `eolwhen --help` for the options"},
	} {
		if got, err := option(tt.a, tt.arg); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("option(%+v, %q) = %+v, %v, want %q", tt.a, tt.arg, got, err, tt.want)
		}
	}
}

func TestWindow(t *testing.T) {
	for _, tt := range []struct {
		a     cliArgs
		value string
		want  cliArgs
	}{
		{cliArgs{dir: "x"}, "1d", cliArgs{dir: "x", within: 24 * time.Hour, withinSet: true, withinText: "1d"}},
		{cliArgs{}, "0h", cliArgs{withinSet: true, withinText: "0h"}},
	} {
		if got, err := window(tt.a, tt.value); got != tt.want || err != nil {
			t.Errorf("window(%+v, %q) = %+v, %v, want %+v", tt.a, tt.value, got, err, tt.want)
		}
	}
}

func TestWindowRefuses(t *testing.T) {
	for _, tt := range []struct {
		a           cliArgs
		value, want string
	}{
		{cliArgs{dir: "x"}, "soon", `--within: "soon": unknown unit "n"; use h, d, or w`},
		{cliArgs{}, "", `--within: "": want a count and a unit, such as 36h, 1d, or 2w`},
	} {
		if got, err := window(tt.a, tt.value); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("window(%+v, %q) = %+v, %v, want %q", tt.a, tt.value, got, err, tt.want)
		}
	}
}

func TestDirectory(t *testing.T) {
	for _, tt := range []struct {
		a    cliArgs
		dir  string
		want cliArgs
	}{
		{cliArgs{dir: ".", asJSON: true}, "x", cliArgs{dir: "x", dirGiven: true, asJSON: true}},
		{cliArgs{dir: "."}, "", cliArgs{dirGiven: true}},
	} {
		if got, err := directory(tt.a, tt.dir); got != tt.want || err != nil {
			t.Errorf("directory(%+v, %q) = %+v, %v, want %+v", tt.a, tt.dir, got, err, tt.want)
		}
	}
}

func TestDirectoryRefuses(t *testing.T) {
	for _, tt := range []struct {
		a         cliArgs
		dir, want string
	}{
		{cliArgs{dir: ".", dirGiven: true}, "x", `one directory per run, got "." and "x"; loop in the shell to cover several`},
	} {
		if got, err := directory(tt.a, tt.dir); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("directory(%+v, %q) = %+v, %v, want %q", tt.a, tt.dir, got, err, tt.want)
		}
	}
}

func TestDirectories(t *testing.T) {
	for _, tt := range []struct {
		a    cliArgs
		dirs []string
		want cliArgs
	}{
		{cliArgs{dir: "."}, []string{"-x"}, cliArgs{dir: "-x", dirGiven: true}},
		{cliArgs{dir: "a", dirGiven: true}, nil, cliArgs{dir: "a", dirGiven: true}},
	} {
		if got, err := directories(tt.a, tt.dirs); got != tt.want || err != nil {
			t.Errorf("directories(%+v, %q) = %+v, %v, want %+v", tt.a, tt.dirs, got, err, tt.want)
		}
	}
}

func TestDirectoriesRefuses(t *testing.T) {
	for _, tt := range []struct {
		a    cliArgs
		dirs []string
		want string
	}{
		{cliArgs{dir: "."}, []string{"a", "b", "c"}, `one directory per run, got "a" and "b"; loop in the shell to cover several`},
	} {
		if got, err := directories(tt.a, tt.dirs); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("directories(%+v, %q) = %+v, %v, want %q", tt.a, tt.dirs, got, err, tt.want)
		}
	}
}

func TestResolveVersion(t *testing.T) {
	for _, tt := range []struct {
		injected string
		info     *debug.BuildInfo
		want     string
	}{
		{"1.2.3", &debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}}, "1.2.3"},
		{"v1.2.3", nil, "v1.2.3"},
		{"0.0.0-dev", &debug.BuildInfo{Main: debug.Module{Version: "v0.0.3"}}, "0.0.3"},
		{"0.0.0-dev", &debug.BuildInfo{Main: debug.Module{Version: "0.0.3+build.v5"}}, "0.0.3+build.v5"},
		{"0.0.0-dev", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "0.0.0-dev"},
		{"0.0.0-dev", &debug.BuildInfo{}, "0.0.0-dev"},
		{"0.0.0-dev", nil, "0.0.0-dev"},
		{"", nil, ""},
	} {
		if got := resolveVersion(tt.injected, tt.info); got != tt.want {
			t.Errorf("resolveVersion(%q, %+v) = %q, want %q", tt.injected, tt.info, got, tt.want)
		}
	}
}

func TestExitCode(t *testing.T) {
	for _, tt := range []struct {
		fs   []timeline.Finding
		now  time.Time
		want int
	}{
		{[]timeline.Finding{{EOL: tomorrow}, {EOL: yesterday}}, today, 1},
		// The day itself is the first without support.
		{[]timeline.Finding{{EOL: thisDay}}, today, 1},
		{[]timeline.Finding{{EOL: tomorrow}, {EOL: nextYear}}, today, 2},
		{nil, today, 0},
	} {
		if got := exitCode(tt.fs, tt.now); got != tt.want {
			t.Errorf("exitCode(%+v, %v) = %d, want %d", tt.fs, tt.now, got, tt.want)
		}
	}
}

func TestNotes(t *testing.T) {
	for _, tt := range []struct {
		dir   string
		r     resolve.Result
		shown []timeline.Finding
		sk    []decl.Skipped
		a     cliArgs
		want  []string
	}{
		{"x", everything, rowsOf, setAside, cliArgs{}, []string{
			"a:1: lts/x is odd (and 1 more)",
			"a:3: metabase 0.46 is out of support, with no date published",
		}},
		{"x", everything, rowsOf[:1], setAside, cliArgs{verbose: true, withinText: "90d"}, []string{
			"a:1: lts/x is odd (and 1 more)",
			"a:3: metabase 0.46 is out of support, with no date published",
			"a:5: ubuntu-latest moves (and 1 more)",
			"a:7: go 1.26 has no end-of-life date yet",
			"a:8: biome 2.5 is not tracked by endoflife.date",
			"c: not YAML, so nothing in it was read",
			"b:1: 7.2.1 is redis 7.2, matched by name; the date is that cycle's own",
			"1 more declaration expires further out than 90d; drop --within to see it",
		}},
		{"x", resolve.Result{}, nil, setAside, cliArgs{}, []string{
			"nothing declared in x is tracked by endoflife.date",
			"1 file was recognized and read nothing from; --verbose names it",
		}},
		{"x", resolve.Result{}, nil, setAside, cliArgs{verbose: true}, []string{
			"c: not YAML, so nothing in it was read",
			"nothing declared in x is tracked by endoflife.date",
		}},
		{"x", resolve.Result{Findings: rowsOf}, rowsOf, nil, cliArgs{}, nil},
	} {
		if got := notes(tt.dir, tt.r, tt.shown, tt.sk, tt.a); !slices.Equal(got, tt.want) {
			t.Errorf("notes(%q, %+v, %+v, %+v, %+v) = %q, want %q", tt.dir, tt.r, tt.shown, tt.sk, tt.a, got, tt.want)
		}
	}
}

func TestComplaints(t *testing.T) {
	for _, tt := range []struct {
		us   []decl.Unreadable
		want []string
	}{
		{everything.Unreadable, []string{"a:1: lts/x is odd (and 1 more)"}},
		{[]decl.Unreadable{{Text: "a", Reason: "r", Source: decl.Source{File: "f"}}, {Text: "b", Reason: "r", Source: decl.Source{File: "f"}}}, []string{"f: a r", "f: b r"}},
		{nil, nil},
	} {
		if got := complaints(tt.us); !slices.Equal(got, tt.want) {
			t.Errorf("complaints(%+v) = %q, want %q", tt.us, got, tt.want)
		}
	}
}

func TestDetails(t *testing.T) {
	for _, tt := range []struct {
		r     resolve.Result
		shown []timeline.Finding
		sk    []decl.Skipped
		want  []string
	}{
		{everything, rowsOf[1:], setAside, []string{
			"a:5: ubuntu-latest moves (and 1 more)",
			"a:7: go 1.26 has no end-of-life date yet",
			"a:8: biome 2.5 is not tracked by endoflife.date",
			"c: not YAML, so nothing in it was read",
			"b:2: 1.30 is go 1.30, matched by name; the date is that cycle's own",
		}},
		{resolve.Result{}, nil, nil, nil},
	} {
		if got := details(tt.r, tt.shown, tt.sk); !slices.Equal(got, tt.want) {
			t.Errorf("details(%+v, %+v, %+v) = %q, want %q", tt.r, tt.shown, tt.sk, got, tt.want)
		}
	}
}

func TestClosing(t *testing.T) {
	for _, tt := range []struct {
		dir    string
		r      resolve.Result
		shown  int
		within string
		want   string
	}{
		{"x", everything, 0, "90d", "2 more declarations expire further out than 90d; drop --within to see them"},
		{"x", everything, 1, "90d", "1 more declaration expires further out than 90d; drop --within to see it"},
		{"x", everything, 2, "90d", ""},
		{"x", resolve.Result{Unreadable: everything.Unreadable, Ended: everything.Ended, Undated: everything.Undated, Moving: everything.Moving}, 0, "", "nothing in x could be placed on the timeline"},
		{"x", resolve.Result{Ended: everything.Ended, Undated: everything.Undated, Moving: everything.Moving}, 0, "", "nothing declared in x has a date to put on the timeline"},
		{"x", resolve.Result{Undated: everything.Undated, Moving: everything.Moving}, 0, "", "nothing declared in x has an end-of-life date yet"},
		{"x", resolve.Result{Moving: everything.Moving, Untracked: everything.Untracked}, 0, "", "everything declared in x follows the newest release, so there is no date to place"},
		{"x", resolve.Result{Untracked: everything.Untracked}, 0, "", "nothing declared in x is tracked by endoflife.date"},
		{"", resolve.Result{}, 0, "", "nothing declared in  is tracked by endoflife.date"},
	} {
		if got := closing(tt.dir, tt.r, tt.shown, tt.within); got != tt.want {
			t.Errorf("closing(%q, %+v, %d, %q) = %q, want %q", tt.dir, tt.r, tt.shown, tt.within, got, tt.want)
		}
	}
}

func TestUnreadNotes(t *testing.T) {
	for _, tt := range []struct {
		sk      []decl.Skipped
		verbose bool
		want    []string
	}{
		{setAside, false, []string{"1 file was recognized and read nothing from; --verbose names it"}},
		{[]decl.Skipped{{File: "a"}, {File: "b"}}, false, []string{"2 files were recognized and read nothing from; --verbose names them"}},
		{[]decl.Skipped{{File: "a", Reason: "not JSON"}, {File: "b", Reason: "not XML"}}, true, []string{"a: not JSON, so nothing in it was read", "b: not XML, so nothing in it was read"}},
		{nil, true, nil},
		{nil, false, nil},
	} {
		if got := unreadNotes(tt.sk, tt.verbose); !slices.Equal(got, tt.want) {
			t.Errorf("unreadNotes(%+v, %v) = %q, want %q", tt.sk, tt.verbose, got, tt.want)
		}
	}
}

func TestHidden(t *testing.T) {
	for _, tt := range []struct {
		n            int
		within, want string
	}{
		{1, "90d", "1 more declaration expires further out than 90d; drop --within to see it"},
		{2, "2w", "2 more declarations expire further out than 2w; drop --within to see them"},
	} {
		if got := hidden(tt.n, tt.within); got != tt.want {
			t.Errorf("hidden(%d, %q) = %q, want %q", tt.n, tt.within, got, tt.want)
		}
	}
}

func TestEvidence(t *testing.T) {
	for _, tt := range []struct {
		f    timeline.Finding
		want string
	}{
		{timeline.Finding{Product: "redis", Cycle: "7.2", Version: "7.2.1", Matched: "name", Dated: "cycle", Page: "https://endoflife.date/redis", Source: decl.Source{File: "a", Line: 3}},
			"a:3: 7.2.1 is redis 7.2, matched by name; the date is that cycle's own — https://endoflife.date/redis"},
		{timeline.Finding{Product: "redis", Cycle: "<7.2", Version: "3.2", Matched: "alias", Dated: "predates", Source: decl.Source{File: "a", Line: 3}},
			"a:3: 3.2 is redis <7.2, matched by an alias endoflife.date lists; no cycle covers it, so the date is the day 7.2 ended, which support for anything older had run out by"},
		{timeline.Finding{Product: "rails", Cycle: "7.0", Version: "~> 7.0.1", Matched: "package", Dated: "cycle", Source: decl.Source{File: "a"}},
			"a: ~> 7.0.1 is rails 7.0, matched by the package name upstream publishes; the date is that cycle's own"},
		{timeline.Finding{Product: "opensearch", Cycle: "2", Version: "2.1", Matched: "image", Dated: "cycle", Source: decl.Source{File: "a"}},
			"a: 2.1 is opensearch 2, matched by the image name upstream publishes; the date is that cycle's own"},
		{timeline.Finding{Product: "debian", Cycle: "12", Version: "bookworm", Matched: "codename", Dated: "cycle", Source: decl.Source{File: "a"}},
			"a: bookworm is debian 12, matched by the codename of the release; the date is that cycle's own"},
	} {
		if got := evidence(tt.f); got != tt.want {
			t.Errorf("evidence(%+v) = %q, want %q", tt.f, got, tt.want)
		}
	}
}

func TestDating(t *testing.T) {
	for _, tt := range []struct {
		f    timeline.Finding
		want string
	}{
		{timeline.Finding{Cycle: "7.2", Dated: "cycle"}, "the date is that cycle's own"},
		{timeline.Finding{Cycle: "<7.2", Dated: "predates"}, "no cycle covers it, so the date is the day 7.2 ended, which support for anything older had run out by"},
		{timeline.Finding{}, "the date is that cycle's own"},
	} {
		if got := dating(tt.f); got != tt.want {
			t.Errorf("dating(%+v) = %q, want %q", tt.f, got, tt.want)
		}
	}
}

func TestComplaint(t *testing.T) {
	for _, tt := range []struct {
		u    repeated
		want string
	}{
		{repeated{decl.Unreadable{Product: "python", Text: "latest", Reason: "moves", Source: decl.Source{File: "a", Line: 3}}, 0}, "a:3: python latest moves"},
		{repeated{decl.Unreadable{Product: "python", Reason: "names no version", Source: decl.Source{File: "a", Line: 3}}, 1}, "a:3: python names no version (and 1 more)"},
		{repeated{decl.Unreadable{Text: "latest", Reason: "moves", Source: decl.Source{File: "a", Line: 3}}, 12}, "a:3: latest moves (and 12 more)"},
		{repeated{decl.Unreadable{Reason: "could not be read", Source: decl.Source{File: "a"}}, 0}, "a: could not be read"},
	} {
		if got := complaint(tt.u); got != tt.want {
			t.Errorf("complaint(%+v) = %q, want %q", tt.u, got, tt.want)
		}
	}
}

func TestInfoText(t *testing.T) {
	for _, tt := range []struct {
		a             cliArgs
		version, want string
	}{
		{cliArgs{showHelp: true, showVersion: true, showInstructions: true}, "1.2.3", helpText},
		{cliArgs{showVersion: true, showInstructions: true}, "1.2.3", "1.2.3\n"},
		{cliArgs{showInstructions: true}, "1.2.3", instructionsText},
		{cliArgs{asJSON: true}, "1.2.3", ""},
	} {
		if got := infoText(tt.a, tt.version); got != tt.want {
			t.Errorf("infoText(%+v, %q) = %.80q, want %.80q", tt.a, tt.version, got, tt.want)
		}
	}
}

func TestRefusal(t *testing.T) {
	for _, tt := range []struct {
		dir         string
		isDirectory bool
		err         error
		want        string
	}{
		{"x", true, nil, ""},
		{"x", false, nil, "x is not a directory; eolwhen reads a directory, not a file"},
		{"x", false, absent, "x does not exist; give a directory to read"},
		{"x", false, denied, "stat x: permission denied"},
		{"", false, errors.New("odd"), "odd"},
	} {
		if got := refusal(tt.dir, tt.isDirectory, tt.err); got != tt.want {
			t.Errorf("refusal(%q, %v, %v) = %q, want %q", tt.dir, tt.isDirectory, tt.err, got, tt.want)
		}
	}
}

func TestSaid(t *testing.T) {
	for _, tt := range []struct {
		notes []string
		want  string
	}{
		{[]string{"one", "a:1: two"}, "eolwhen: one\neolwhen: a:1: two\n"}, {nil, ""},
	} {
		if got := said(tt.notes); got != tt.want {
			t.Errorf("said(%q) = %q, want %q", tt.notes, got, tt.want)
		}
	}
}

func TestFailed(t *testing.T) {
	for _, tt := range []struct {
		reason string
		code   int
		want   output
	}{
		{"odd", 4, output{stderr: "eolwhen: odd\n", code: 4}},
	} {
		if got := failed(tt.reason, tt.code); got != tt.want {
			t.Errorf("failed(%q, %d) = %+v, want %+v", tt.reason, tt.code, got, tt.want)
		}
	}
}

func TestNothingDeclared(t *testing.T) {
	for _, tt := range []struct {
		a    cliArgs
		sk   []decl.Skipped
		now  time.Time
		want output
	}{
		{cliArgs{dir: "x"}, nil, today, output{stderr: "eolwhen: no version declarations in x\n"}},
		{cliArgs{dir: "x"}, setAside, today, output{stderr: "eolwhen: no version declarations in x\neolwhen: 1 file was recognized and read nothing from; --verbose names it\n"}},
		{cliArgs{dir: "x", verbose: true}, setAside, today, output{stderr: "eolwhen: no version declarations in x\neolwhen: c: not YAML, so nothing in it was read\n"}},
		{cliArgs{dir: "x", asJSON: true}, setAside, today, output{stderr: "eolwhen: no version declarations in x\neolwhen: 1 file was recognized and read nothing from; --verbose names it\n", stdout: `{
  "directory": "x",
  "findings": [],
  "unreadable": [],
  "hidden": 0,
  "moving": [],
  "untracked": [],
  "undated": [],
  "ended": [],
  "skipped": [
    {
      "source": "c",
      "reason": "not YAML"
    }
  ]
}
`}},
	} {
		if got := nothingDeclared(tt.a, tt.sk, tt.now); got != tt.want {
			t.Errorf("nothingDeclared(%+v, %+v, %v) = %+v, want %+v", tt.a, tt.sk, tt.now, got, tt.want)
		}
	}
}

func TestNeedsCatalog(t *testing.T) {
	for _, tt := range []struct {
		ds   []decl.Decl
		us   []decl.Unreadable
		want bool
	}{
		{[]decl.Decl{{Version: "bookworm"}}, nil, true},
		{nil, []decl.Unreadable{{Text: "ubuntu-latest"}, {Product: "jq", Text: "latest"}}, true},
		{nil, []decl.Unreadable{{Text: "ubuntu-latest"}}, false},
		{nil, nil, false},
	} {
		if got := needsCatalog(tt.ds, tt.us); got != tt.want {
			t.Errorf("needsCatalog(%+v, %+v) = %v, want %v", tt.ds, tt.us, got, tt.want)
		}
	}
}

func TestAnswer(t *testing.T) {
	for _, tt := range []struct {
		a    cliArgs
		c    catalog.Catalog
		ds   []decl.Decl
		us   []decl.Unreadable
		sk   []decl.Skipped
		now  time.Time
		want output
	}{
		{cliArgs{dir: "x"}, pythons, []decl.Decl{{Product: "python", Version: "3.13", Source: decl.Source{File: "a", Line: 1}}, {Product: "python", Version: "3.8", Source: decl.Source{File: "b", Line: 2}}}, []decl.Unreadable{{Text: "odd", Reason: "is odd", Source: decl.Source{File: "c", Line: 3}}}, setAside, today,
			output{" -709d  2024-10-07  python 3.8   → 3.13  b:2\n+1111d  2029-10-01  python 3.13          a:1\n", "eolwhen: c:3: odd is odd\n", 1}},
		{cliArgs{dir: "x", withinSet: true, withinText: "90d", within: 90 * 24 * time.Hour}, pythons, []decl.Decl{{Product: "python", Version: "3.13", Source: decl.Source{File: "a", Line: 1}}}, nil, nil, today,
			output{"", "eolwhen: 1 more declaration expires further out than 90d; drop --within to see it\n", 0}},
		{cliArgs{dir: "x", asJSON: true}, pythons, []decl.Decl{{Product: "python", Version: "3.13", Source: decl.Source{File: "a", Line: 1}}}, nil, nil, today, output{`{
  "directory": "x",
  "findings": [
    {
      "product": "python",
      "cycle": "3.13",
      "version": "3.13",
      "eol": "2029-10-01",
      "days": 1111,
      "past": false,
      "matched": "name",
      "dated": "cycle",
      "link": "https://endoflife.date/python",
      "source": "a:1",
      "upgrade": null
    }
  ],
  "unreadable": [],
  "hidden": 0,
  "moving": [],
  "untracked": [],
  "undated": [],
  "ended": [],
  "skipped": []
}
`, "", 2}},
		{cliArgs{dir: "x"}, catalog.Catalog{}, nil, []decl.Unreadable{{Text: "ubuntu-latest", Reason: "moves", Moving: true}}, nil, today,
			output{"", "eolwhen: everything declared in x follows the newest release, so there is no date to place\n", 0}},
		{cliArgs{dir: "x"}, catalog.Catalog{}, nil, nil, nil, today, output{"", "eolwhen: no version declarations in x\n", 0}},
	} {
		if got := answer(tt.a, tt.c, tt.ds, tt.us, tt.sk, tt.now); got != tt.want {
			t.Errorf("answer(%+v, %+v, %+v, %+v, %v) = %+v, want %+v", tt.a, tt.ds, tt.us, tt.sk, tt.now, got, tt.want)
		}
	}
}

func TestShownOf(t *testing.T) {
	for _, tt := range []struct {
		a    cliArgs
		fs   []timeline.Finding
		now  time.Time
		want []timeline.Finding
	}{
		{cliArgs{}, []timeline.Finding{{EOL: nextYear}}, today, []timeline.Finding{{EOL: nextYear}}},
		{cliArgs{withinSet: true, within: 24 * time.Hour}, []timeline.Finding{{EOL: yesterday}, {EOL: tomorrow}, {EOL: nextYear}}, today, []timeline.Finding{{EOL: yesterday}, {EOL: tomorrow}}},
		{cliArgs{withinSet: true}, []timeline.Finding{{EOL: tomorrow}}, today, nil},
		{cliArgs{}, nil, today, nil},
	} {
		if got := shownOf(tt.a, tt.fs, tt.now); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("shownOf(%+v, %+v, %v) = %+v, want %+v", tt.a, tt.fs, tt.now, got, tt.want)
		}
	}
}

func TestReportOf(t *testing.T) {
	for _, tt := range []struct {
		a     cliArgs
		r     resolve.Result
		shown []timeline.Finding
		sk    []decl.Skipped
		want  timeline.Report
	}{
		{cliArgs{dir: "x"}, everything, rowsOf[:1], setAside, timeline.Report{Directory: "x", Findings: rowsOf[:1], Unreadable: everything.Unreadable, Hidden: 1, Ended: everything.Ended, Skipped: setAside}},
		{cliArgs{dir: "x", verbose: true}, everything, rowsOf, nil, timeline.Report{Directory: "x", Findings: rowsOf, Unreadable: everything.Unreadable, Ended: everything.Ended, Moving: everything.Moving, Untracked: everything.Untracked, Undated: everything.Undated}},
		{cliArgs{}, resolve.Result{}, nil, nil, timeline.Report{}},
	} {
		if got := reportOf(tt.a, tt.r, tt.shown, tt.sk); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("reportOf(%+v, %+v, %+v, %+v) = %+v, want %+v", tt.a, tt.r, tt.shown, tt.sk, got, tt.want)
		}
	}
}

func TestEnded(t *testing.T) {
	for _, tt := range []struct {
		us   []timeline.Undated
		want []decl.Unreadable
	}{
		{[]timeline.Undated{{Product: "metabase", Cycle: "0.46", Source: decl.Source{File: "a", Line: 4}}}, []decl.Unreadable{{Product: "metabase", Text: "0.46", Reason: "is out of support, with no date published", Source: decl.Source{File: "a", Line: 4}}}},
		{nil, nil},
	} {
		if got := ended(tt.us); !slices.Equal(got, tt.want) {
			t.Errorf("ended(%+v) = %+v, want %+v", tt.us, got, tt.want)
		}
	}
}

func TestCollapse(t *testing.T) {
	for _, tt := range []struct {
		us   []decl.Unreadable
		want []repeated
	}{
		{[]decl.Unreadable{
			{Product: "a", Text: "1", Reason: "r", Source: decl.Source{Line: 1}},
			{Product: "b", Text: "1", Reason: "r", Source: decl.Source{Line: 2}},
			{Product: "a", Text: "2", Reason: "r", Source: decl.Source{Line: 3}},
			{Product: "a", Text: "1", Reason: "s", Source: decl.Source{Line: 4}},
			{Product: "a", Text: "1", Reason: "r", Source: decl.Source{Line: 5}},
			{Product: "a", Text: "1", Reason: "r", Source: decl.Source{Line: 6}},
		}, []repeated{
			{decl.Unreadable{Product: "a", Text: "1", Reason: "r", Source: decl.Source{Line: 1}}, 2},
			{decl.Unreadable{Product: "b", Text: "1", Reason: "r", Source: decl.Source{Line: 2}}, 0},
			{decl.Unreadable{Product: "a", Text: "2", Reason: "r", Source: decl.Source{Line: 3}}, 0},
			{decl.Unreadable{Product: "a", Text: "1", Reason: "s", Source: decl.Source{Line: 4}}, 0},
		}},
		{nil, nil},
	} {
		if got := collapse(tt.us); !slices.Equal(got, tt.want) {
			t.Errorf("collapse(%+v) = %+v, want %+v", tt.us, got, tt.want)
		}
	}
}
