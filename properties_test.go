package main

import (
	"fmt"
	"io/fs"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/resolve"
	"github.com/iwamot/eolwhen/internal/timeline"
)

// options are the flags, with what each of them sets.
var options = []struct {
	args []string
	set  func(*cliArgs)
}{
	{[]string{"-h"}, func(a *cliArgs) { a.showHelp = true }},
	{[]string{"--help"}, func(a *cliArgs) { a.showHelp = true }},
	{[]string{"-v"}, func(a *cliArgs) { a.showVersion = true }},
	{[]string{"--version"}, func(a *cliArgs) { a.showVersion = true }},
	{[]string{"--instructions"}, func(a *cliArgs) { a.showInstructions = true }},
	{[]string{"--json"}, func(a *cliArgs) { a.asJSON = true }},
	{[]string{"--verbose"}, func(a *cliArgs) { a.verbose = true }},
	{[]string{"--within", "2w"}, func(a *cliArgs) { a.within, a.withinSet, a.withinText = 14*24*time.Hour, true, "2w" }},
	{[]string{"--within", "36h"}, func(a *cliArgs) { a.within, a.withinSet, a.withinText = 36*time.Hour, true, "36h" }},
}

// commands are every two flags, one or none, in either order, with a
// directory in each place it may be written, and what they come to.
func commands() map[string]cliArgs {
	out := map[string]cliArgs{}
	add := func(parts [][]string, a cliArgs) { out[strings.Join(slices.Concat(parts...), " ")] = a }
	for i := range len(options) + 1 {
		for j := range len(options) + 1 {
			a := cliArgs{dir: "."}
			var parts [][]string
			for _, n := range []int{i, j} {
				if n < len(options) {
					options[n].set(&a)
					parts = append(parts, options[n].args)
				}
			}
			add(parts, a)
			add(append(slices.Clone(parts), []string{"--"}), a)
			for at := range len(parts) + 1 {
				a.dir = "../x"
				add(slices.Insert(slices.Clone(parts), at, []string{"../x"}), a)
			}
			for _, dir := range []string{"x", "-x", "--json", "--"} {
				a.dir = dir
				add(append(slices.Clone(parts), []string{"--", dir}), a)
			}
		}
	}
	return out
}

func TestParseArgsSetsWhatEachFlagSays(t *testing.T) {
	for line, want := range commands() {
		argv := strings.Fields(line)
		given := slices.Clone(argv)
		if got, err := parseArgs(argv); err != nil || got != want {
			t.Errorf("parseArgs(%q) = %+v, %v; want %+v", line, got, err, want)
		}
		if !slices.Equal(argv, given) {
			t.Errorf("parseArgs changed %q to %q", given, argv)
		}
	}
}

// TestParseArgsRefusesTheFirstMistake puts every mistake behind each flag.
func TestParseArgsRefusesTheFirstMistake(t *testing.T) {
	for _, o := range options {
		for mistake, want := range map[string]string{
			"--nope":         "unknown flag \"--nope\"; run `eolwhen --help` for the options",
			"-x a":           "unknown flag \"-x\"; run `eolwhen --help` for the options",
			"--within":       "--within needs a value",
			"--within soon":  "--within: ",
			"--within 1m":    "--within: ",
			"--within --":    "--within: ",
			"a b":            `one directory per run, got "a" and "b"; loop in the shell to cover several`,
			"-- a b":         `one directory per run, got "a" and "b"; loop in the shell to cover several`,
			"a -- --json":    `one directory per run, got "a" and "--json"; loop in the shell to cover several`,
			"a --json -- -b": `one directory per run, got "a" and "-b"; loop in the shell to cover several`,
		} {
			argv := append(slices.Clone(o.args), strings.Fields(mistake)...)
			got, err := parseArgs(argv)
			if got != (cliArgs{}) || err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("parseArgs(%q) = %+v, %v; want %q", argv, got, err, want)
			}
		}
	}
}

// TestInfoTextAnswersForOneOption gives every command.
func TestInfoTextAnswersForOneOption(t *testing.T) {
	for line, a := range commands() {
		want := ""
		for _, o := range []struct {
			asked bool
			text  string
		}{{a.showInstructions, instructionsText}, {a.showVersion, "1.2.3\n"}, {a.showHelp, helpText}} {
			if o.asked {
				want = o.text
			}
		}
		if got := infoText(a, "1.2.3"); got != want {
			t.Errorf("infoText of %q is %.20q; want %.20q", line, got, want)
		}
	}
}

// TestRefusalSaysWhyAPathIsNoDirectory answers for a path with a directory, a
// file and each error, bare and as os.Stat wraps it.
func TestRefusalSaysWhyAPathIsNoDirectory(t *testing.T) {
	files := fstest.MapFS{"app/go.mod": {}}
	for _, dir := range []string{".", "../x", "a b"} {
		for path, want := range map[string]string{
			"app": "", "app/go.mod": dir + " is not a directory; eolwhen reads a directory, not a file",
			"none": dir + " does not exist; give a directory to read",
		} {
			info, err := files.Stat(path)
			if got := refusal(dir, info, err); got != want {
				t.Errorf("refusal(%q) of %s = %q; want %q", dir, path, got, want)
			}
		}
		denied := &fs.PathError{Op: "stat", Path: dir, Err: fs.ErrPermission}
		if got := refusal(dir, nil, denied); got != denied.Error() {
			t.Errorf("refusal(%q) = %q; want %q", dir, got, denied)
		}
	}
}

func TestResolveVersionPrefersTheInjectedVersionThenTheRecordedOne(t *testing.T) {
	// Build info a binary may carry, with the version it names when nothing
	// was injected. Without a recorded version the default stays, and only a
	// leading v is dropped from one: a v inside belongs to the version.
	sources := []struct {
		info *debug.BuildInfo
		want string
	}{
		{nil, devVersion},
		{&debug.BuildInfo{}, devVersion},
		{&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, devVersion},
		{&debug.BuildInfo{Main: debug.Module{Version: "0.0.3"}}, "0.0.3"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v0.0.3"}}, "0.0.3"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v9"}}, "9"},
		{&debug.BuildInfo{Main: debug.Module{Version: "9.9.9"}}, "9.9.9"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v1.0.0-dev"}}, "1.0.0-dev"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v1.2.3-preview.v4+build.v5"}}, "1.2.3-preview.v4+build.v5"},
		{&debug.BuildInfo{Main: debug.Module{Version: "vv1.0.0"}}, "v1.0.0"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v" + devVersion}}, devVersion},
	}
	// A version injected at build time is used as it is, whatever was recorded.
	injected := []string{"1.2.3", "v1.2.3", "9.9.9", "1.0.0-dev", "0.0.0"}
	for _, source := range sources {
		var given debug.BuildInfo
		if source.info != nil {
			given = *source.info
		}
		if got := resolveVersion(devVersion, source.info); got != source.want {
			t.Errorf("info=%+v: resolveVersion(devVersion) = %q, want %q", source.info, got, source.want)
		}
		for _, version := range injected {
			if got := resolveVersion(version, source.info); got != version {
				t.Errorf("info=%+v: resolveVersion(%q) = %q, want it unchanged", source.info, version, got)
			}
		}
		if source.info != nil && !reflect.DeepEqual(*source.info, given) {
			t.Errorf("info changed to %+v", source.info)
		}
	}
}

// today is the day the tests ask on.
var today = time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)

// TestExitCodeAnswersForTheWorstRow gives every list of up to three rows.
func TestExitCodeAnswersForTheWorstRow(t *testing.T) {
	days := []int{-2450, -1, 0, 1, 592}
	lists := [][]int{nil}
	for n := 0; n < len(lists) && len(lists[n]) < 3; n++ {
		for _, d := range days {
			lists = append(lists, append(slices.Clone(lists[n]), d))
		}
	}
	for _, list := range lists {
		want := 0
		var fs []timeline.Finding
		for _, d := range list {
			fs = append(fs, timeline.Finding{EOL: today.Truncate(24*time.Hour).AddDate(0, 0, d)})
		}
		if len(list) > 0 {
			want = 2
			// The day itself is the first without support.
			if slices.Min(list) <= 0 {
				want = 1
			}
		}
		if got := exitCode(fs, today); got != want {
			t.Errorf("exitCode with rows %v days off = %d; want %d", list, got, want)
		}
	}
}

// TestNeedsCatalogWhenSoftwareIsNamed gives every choice of lines.
func TestNeedsCatalogWhenSoftwareIsNamed(t *testing.T) {
	label := decl.Unreadable{Text: "ubuntu-latest"}
	tool := decl.Unreadable{Product: "jq", Text: "latest"}
	for _, ds := range [][]decl.Decl{nil, {{Product: "python"}}, {{Version: "bookworm"}}} {
		for _, us := range [][]decl.Unreadable{nil, {label}, {tool}, {label, tool}, {label, label}} {
			if got, want := needsCatalog(ds, us), len(ds) > 0 || slices.Contains(us, tool); got != want {
				t.Errorf("needsCatalog(%+v, %+v) = %v; want %v", ds, us, got, want)
			}
		}
	}
}

func TestEndedWordsEveryCycleAsAComplaint(t *testing.T) {
	cycles := []timeline.Undated{
		{Product: "metabase", Cycle: "0.46", Source: decl.Source{File: "compose.yml", Line: 4}}, {Product: "go", Cycle: "1.2", Source: decl.Source{File: "go.mod"}},
	}
	for n := range 4 {
		us := cycles[n%2 : n%2+n/2]
		got := ended(us)
		if len(got) != len(us) {
			t.Errorf("ended(%+v) = %+v", us, got)
			continue
		}
		for i, u := range us {
			if want := (decl.Unreadable{Source: u.Source, Product: u.Product, Text: u.Cycle, Reason: "is out of support, with no date published"}); got[i] != want {
				t.Errorf("ended(%+v) = %+v; want %+v", u, got[i], want)
			}
		}
	}
}

// TestComplaintSaysWhereWhatAndWhy joins every part a line may have. One
// that is not there leaves no space behind.
func TestComplaintSaysWhereWhatAndWhy(t *testing.T) {
	for where, src := range map[string]decl.Source{"a/x": {File: "a/x"}, "a/x:3": {File: "a/x", Line: 3}} {
		for _, product := range []string{"", "python"} {
			for _, text := range []string{"", "latest"} {
				for more, tail := range map[int]string{0: "", 1: " (and 1 more)", 12: " (and 12 more)"} {
					u := repeated{decl.Unreadable{Source: src, Product: product, Text: text, Reason: "names no version"}, more}
					want := strings.Join(strings.Fields(where+": "+product+" "+text+" names no version"+tail), " ")
					if got := complaint(u); got != want {
						t.Errorf("complaint(%+v) = %q; want %q", u, got, want)
					}
				}
			}
		}
	}
}

func TestHiddenCountsDeclarations(t *testing.T) {
	for _, within := range []string{"90d", "2w"} {
		for n := 1; n < 12; n++ {
			want := fmt.Sprintf("%d more declarations expire further out than %s; drop --within to see them", n, within)
			if n == 1 {
				want = "1 more declaration expires further out than " + within + "; drop --within to see it"
			}
			if got := hidden(n, within); got != want {
				t.Errorf("hidden(%d, %q) = %q; want %q", n, within, got, want)
			}
		}
	}
}

func TestUnreadNotesCountsOrNamesTheFiles(t *testing.T) {
	var sk []decl.Skipped
	var names []string
	for n := range 12 {
		var count []string
		switch {
		case n == 1:
			count = []string{"1 file was recognized and read nothing from; --verbose names it"}
		case n > 1:
			count = []string{fmt.Sprintf("%d files were recognized and read nothing from; --verbose names them", n)}
		}
		if got := unreadNotes(sk, false); !slices.Equal(got, count) {
			t.Errorf("unreadNotes of %d files = %q; want %q", n, got, count)
		}
		if got := unreadNotes(sk, true); !slices.Equal(got, names) {
			t.Errorf("unreadNotes of %d files, named = %q; want %q", n, got, names)
		}
		sk = append(sk, decl.Skipped{File: fmt.Sprintf("a/%d.json", n), Reason: decl.NotJSON})
		names = append(names, fmt.Sprintf("a/%d.json: not JSON, so nothing in it was read", n))
	}
}

const (
	ownDate     = "the date is that cycle's own"
	carriedDate = "no cycle covers it, so the date is the day 7.2 ended, which support for anything older had run out by"
)

func TestDatingSaysWhoseDayItIs(t *testing.T) {
	for _, cycle := range []string{"7.2", "<7.2"} {
		for dated, want := range map[string]string{"cycle": ownDate, "predates": carriedDate, "": ownDate} {
			if got := dating(timeline.Finding{Product: "redis", Cycle: cycle, Dated: dated}); got != want {
				t.Errorf("dating of %s, %q = %q; want %q", cycle, dated, got, want)
			}
		}
	}
}

func TestEvidenceSaysHowTheRowWasReached(t *testing.T) {
	for matched, how := range map[string]string{
		"name": "matched by name", "alias": "matched by an alias endoflife.date lists", "package": "matched by the package name upstream publishes",
		"image": "matched by the image name upstream publishes", "codename": "matched by the codename of the release",
	} {
		for dated, day := range map[string]string{"cycle": ownDate, "predates": carriedDate} {
			for page, link := range map[string]string{"": "", "https://endoflife.date/redis": " — https://endoflife.date/redis"} {
				f := timeline.Finding{Product: "redis", Cycle: "<7.2", Version: "3.2", Matched: matched, Dated: dated, Page: page, Source: decl.Source{File: "compose.yml", Line: 3}}
				want := "compose.yml:3: 3.2 is redis <7.2, " + how + "; " + day + link
				if got := evidence(f); got != want {
					t.Errorf("evidence(%+v) = %q; want %q", f, got, want)
				}
			}
		}
	}
}

// piece is a part of a result, with the lines it is worth: said always, or
// only when detail is asked for. empty is what an answer with no row says of
// itself because of it.
type piece struct {
	fill            func(*resolve.Result)
	always, verbose []string
	empty           string
}

// pieces are in the order they are said in.
func pieces() []piece {
	at := func(line int) decl.Source { return decl.Source{File: "a", Line: line} }
	twice := func(first int, text string) []decl.Unreadable {
		return []decl.Unreadable{{Source: at(first), Text: text, Reason: "is odd"}, {Source: at(first + 1), Text: text, Reason: "is odd"}}
	}
	return []piece{
		{func(r *resolve.Result) { r.Unreadable = twice(1, "lts/x") }, []string{"a:1: lts/x is odd (and 1 more)"}, nil, "nothing in dir could be placed on the timeline"},
		{func(r *resolve.Result) {
			r.Ended = []timeline.Undated{{Product: "metabase", Cycle: "0.46", Source: at(3)}, {Product: "metabase", Cycle: "0.46", Source: at(4)}}
		}, []string{"a:3: metabase 0.46 is out of support, with no date published (and 1 more)"}, nil, "nothing declared in dir has a date to put on the timeline"},
		{func(r *resolve.Result) { r.Moving = twice(5, "ubuntu-latest") }, nil, []string{"a:5: ubuntu-latest is odd (and 1 more)"},
			"everything declared in dir follows the newest release, so there is no date to place"},
		{func(r *resolve.Result) { r.Undated = []timeline.Undated{{Product: "go", Cycle: "1.26", Source: at(7)}} }, nil, []string{"a:7: go 1.26 has no end-of-life date yet"},
			"nothing declared in dir has an end-of-life date yet"},
		{func(r *resolve.Result) {
			r.Untracked = []decl.Decl{{Product: "biome", Version: "2.5", Source: at(8)}}
		}, nil, []string{"a:8: biome 2.5 is not tracked by endoflife.date"}, "nothing declared in dir is tracked by endoflife.date"},
	}
}

// TestNotesSayWhatTheAnswerOwes gives a result every choice of the pieces,
// with and without rows, a window, files that were set aside and detail.
func TestNotesSayWhatTheAnswerOwes(t *testing.T) {
	row := timeline.Finding{Product: "redis", Cycle: "7.2", Version: "7.2.1", Matched: "name", Dated: "cycle", Source: decl.Source{File: "b", Line: 1}}
	all := pieces()
	// What an answer with no row says of itself: the first of these there is.
	outranks := []int{0, 1, 3, 2, 4}
	for n := range 1 << len(all) {
		for rows := range 3 {
			for shown := range rows + 1 {
				for _, sk := range [][]decl.Skipped{nil, {{File: "c", Reason: decl.NotYAML}}} {
					for _, verbose := range []bool{false, true} {
						r := resolve.Result{Findings: slices.Repeat([]timeline.Finding{row}, rows)}
						var want, detail []string
						for i, p := range all {
							if n>>i&1 == 1 {
								p.fill(&r)
								want, detail = append(want, p.always...), append(detail, p.verbose...)
							}
						}
						if verbose {
							want = append(want, detail...)
							if sk != nil {
								want = append(want, "c: not YAML, so nothing in it was read")
							}
							want = append(want, slices.Repeat([]string{"b:1: 7.2.1 is redis 7.2, matched by name; " + ownDate}, shown)...)
						}
						if rows == 0 {
							reason := all[4].empty
							if i := slices.IndexFunc(outranks, func(i int) bool { return n>>i&1 == 1 }); i >= 0 {
								reason = all[outranks[i]].empty
							}
							want = append(want, reason)
							if sk != nil && !verbose {
								want = append(want, "1 file was recognized and read nothing from; --verbose names it")
							}
						}
						switch rows - shown {
						case 1:
							want = append(want, "1 more declaration expires further out than 90d; drop --within to see it")
						case 2:
							want = append(want, "2 more declarations expire further out than 90d; drop --within to see them")
						}
						a := cliArgs{verbose: verbose, withinSet: true, withinText: "90d"}
						if got := notes("dir", r, r.Findings[:shown], sk, a); !slices.Equal(got, want) {
							t.Errorf("notes(%+v, %d shown, %v, verbose %v) = %q; want %q", r, shown, sk, verbose, got, want)
						}
					}
				}
			}
		}
	}
}
