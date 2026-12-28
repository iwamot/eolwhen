package timeline

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/iwamot/eolwhen/internal/decl"
)

// today is the day the tests ask on, and moments are times of that day where
// somebody may be asking.
var today = time.Date(2026, 9, 16, 0, 0, 0, 0, time.UTC)

func moments() []time.Time {
	var out []time.Time
	for _, zone := range []*time.Location{time.UTC, time.FixedZone("JST", 9*60*60), time.FixedZone("PST", -8*60*60)} {
		for _, clock := range []time.Duration{0, 30 * time.Minute, 12 * time.Hour, 24*time.Hour - time.Nanosecond} {
			y, m, d := today.Date()
			out = append(out, time.Date(y, m, d, 0, 0, 0, 0, zone).Add(clock))
		}
	}
	return out
}

// offsets are how many days from today support may end. They cross months,
// years, leap days and the day itself.
var offsets = []int{-2450, -366, -31, -1, 0, 1, 14, 90, 213, 592, 3650}

// ending is a finding whose support ends so many days from today.
func ending(days int) Finding {
	return Finding{Product: "python", Cycle: "3.8", EOL: today.AddDate(0, 0, days)}
}

func TestWhatIsTheSoftwareAndItsCycle(t *testing.T) {
	for _, product := range []string{"python", "alpine-linux"} {
		for _, cycle := range []string{"3.8", "<4.0", "macos-15"} {
			if got := (Finding{Product: product, Cycle: cycle}).What(); got != product+" "+cycle {
				t.Errorf("What of %q and %q = %q", product, cycle, got)
			}
		}
	}
}

func TestDayIsMidnightOfTheDateShown(t *testing.T) {
	for _, now := range moments() {
		if got := day(now); !got.Equal(today) || got.Location() != time.UTC {
			t.Errorf("day(%v) = %v; want %v", now, got, today)
		}
	}
}

func TestDaysCountsOnTheAskersCalendar(t *testing.T) {
	for _, now := range moments() {
		for _, n := range offsets {
			if got := Days(now, ending(n)); got != n {
				t.Errorf("Days(%v) = %d; want %d", now, got, n)
			}
		}
	}
}

// TestPastStartsOnTheDayItself holds that the end-of-life date is the first
// day without support.
func TestPastStartsOnTheDayItself(t *testing.T) {
	for _, now := range moments() {
		for _, n := range offsets {
			if got := Past(now, ending(n)); got != (n <= 0) {
				t.Errorf("Past(%v) %d days off = %v", now, n, got)
			}
		}
	}
}

func TestDistanceCarriesASignExceptOnTheDay(t *testing.T) {
	for _, now := range moments() {
		for _, n := range offsets {
			want := fmt.Sprint(n) + "d"
			if n > 0 {
				want = "+" + want
			}
			if got := Distance(now, ending(n)); got != want {
				t.Errorf("Distance(%v) %d days off = %q; want %q", now, n, got, want)
			}
		}
	}
}

func TestPredatingCycleMarksTheName(t *testing.T) {
	for _, oldest := range []string{"4.0", "7", "macos-13", ""} {
		if got := PredatingCycle(oldest); got != "<"+oldest {
			t.Errorf("PredatingCycle(%q) = %q", oldest, got)
		}
	}
}

func TestOldestCycleTakesTheMarkOff(t *testing.T) {
	for _, cycle := range []string{"4.0", "7", "macos-13", ""} {
		for _, name := range []string{cycle, "<" + cycle} {
			if got := OldestCycle(name); got != cycle {
				t.Errorf("OldestCycle(%q) = %q; want %q", name, got, cycle)
			}
		}
	}
}

// later are cycles newer than a finding's, and whether each is supported.
var later = []struct {
	s         Successor
	supported bool
}{
	{Successor{Cycle: "3.9", EOL: today.AddDate(0, 0, -1), Dated: true}, false},
	{Successor{Cycle: "3.10", EOL: today, Dated: true}, false},
	{Successor{Cycle: "3.11", EOL: today.AddDate(0, 0, 1), Dated: true}, true},
	// A date answers for itself, whatever else upstream says.
	{Successor{Cycle: "3.12", EOL: today.AddDate(1, 0, 0), Dated: true, Ended: true}, true},
	{Successor{Cycle: "3.13", Ended: true}, false},
	{Successor{Cycle: "3.14"}, true},
}

// TestUpgradeIsTheFirstSupported gives a finding every three newer cycles in
// every order.
func TestUpgradeIsTheFirstSupported(t *testing.T) {
	for _, now := range moments() {
		for n := range len(later) * len(later) * len(later) {
			a, b, c := later[n%6], later[n/6%6], later[n/36]
			for _, days := range []int{-30, 0, 1} {
				f := ending(days)
				want := ""
				for _, l := range []struct {
					s         Successor
					supported bool
				}{a, b, c} {
					f.Later = append(f.Later, l.s)
					if want == "" && l.supported && days <= 0 {
						want = l.s.Cycle
					}
				}
				if got, ok := Upgrade(now, f); got != want || ok != (want != "") {
					t.Errorf("Upgrade(%v, %+v) = %q, %v; want %q", now, f, got, ok, want)
				}
			}
		}
	}
	if got, ok := Upgrade(today, ending(-1)); got != "" || ok {
		t.Errorf("Upgrade with nothing newer = %q, %v", got, ok)
	}
}

// ofDays are findings that many days off, each told apart by its line.
func ofDays(days []int) []Finding {
	var out []Finding
	for i, n := range days {
		f := ending(n)
		f.Source.Line = i + 1
		out = append(out, f)
	}
	return out
}

// lists are lists of days, up to three long.
func lists() [][]int {
	out := [][]int{nil}
	for _, a := range offsets {
		out = append(out, []int{a})
		for _, b := range offsets {
			out = append(out, []int{a, b}, []int{b, a, b})
		}
	}
	return out
}

func TestWithinDropsOnlyWhatIsFurtherAhead(t *testing.T) {
	for _, days := range lists() {
		for _, window := range []int{0, 1, 13, 14, 90, 4000} {
			// Part of a day does not reach the next one.
			for _, extra := range []time.Duration{0, 23 * time.Hour} {
				fs := ofDays(days)
				var want []int
				for i, n := range days {
					if n <= window {
						want = append(want, i+1)
					}
				}
				var got []int
				for _, f := range Within(fs, today, time.Duration(window)*24*time.Hour+extra) {
					got = append(got, f.Source.Line)
				}
				if !slices.Equal(got, want) {
					t.Errorf("Within(%v, %d days) keeps %v; want %v", days, window, got, want)
				}
				if !reflect.DeepEqual(fs, ofDays(days)) {
					t.Errorf("Within changed %v", days)
				}
			}
		}
	}
}

func TestCountsSplitsTheListInTwo(t *testing.T) {
	for _, days := range lists() {
		ahead := 0
		for _, n := range days {
			if n > 0 {
				ahead++
			}
		}
		if past, future := Counts(ofDays(days), today); past != len(days)-ahead || future != ahead {
			t.Errorf("Counts(%v) = %d, %d; want %d, %d", days, past, future, len(days)-ahead, ahead)
		}
	}
}

// TestFoldGroupsEveryFindingOfACycle gives up to four findings one of three
// names, and holds that each group is one name in the order found, and that
// the groups are in the order their first was.
func TestFoldGroupsEveryFindingOfACycle(t *testing.T) {
	names := []string{"3.8", "3.9", "3.80"}
	for size := range 5 {
		total := 1
		for range size {
			total *= len(names)
		}
		for n := range total {
			var fs []Finding
			byName := map[string][]int{}
			var order []string
			for i := range size {
				cycle := names[n%3]
				n /= 3
				fs = append(fs, Finding{Product: "python", Cycle: cycle, Source: decl.Source{Line: i}})
				if byName[cycle] == nil {
					order = append(order, cycle)
				}
				byName[cycle] = append(byName[cycle], i)
			}
			var want [][]Finding
			for _, cycle := range order {
				var group []Finding
				for _, i := range byName[cycle] {
					group = append(group, fs[i])
				}
				want = append(want, group)
			}
			if got := fold(fs); !reflect.DeepEqual(got, want) {
				t.Errorf("fold(%+v) = %+v; want %+v", fs, got, want)
			}
		}
	}
}

// row is a finding and the cells its row of the table should hold.
type row struct {
	f     Finding
	cells []string
}

func rows() []row {
	newer := []Successor{{Cycle: "3.14"}}
	return []row{
		{Finding{Product: "python", Cycle: "3.8", EOL: today.AddDate(0, 0, -709), Later: newer, Source: decl.Source{File: "mise.toml", Line: 2}},
			[]string{"-709d", "2024-10-07", "python 3.8", "→ 3.14", "mise.toml:2"}},
		{Finding{Product: "nodejs", Cycle: "24", EOL: today.AddDate(0, 0, 592), Later: newer, Source: decl.Source{File: ".nvmrc"}},
			[]string{"+592d", "2028-04-30", "nodejs 24", "", ".nvmrc"}},
		{Finding{Product: "gitlab-runner", Cycle: "<19.1", EOL: today, Source: decl.Source{File: "a/mise.toml", Line: 12}},
			[]string{"0d", "2026-09-16", "gitlab-runner <19.1", "", "a/mise.toml:12"}},
	}
}

// TestTableIsAlignedColumns prints every choice of the rows in every order,
// and reads each column back from the place the first line has it.
func TestTableIsAlignedColumns(t *testing.T) {
	all := rows()
	for n := range 64 {
		var chosen []row
		for _, i := range []int{n % 4, n / 4 % 4, n / 16} {
			if i < 3 && !slices.ContainsFunc(chosen, func(r row) bool { return r.f.Cycle == all[i].f.Cycle }) {
				chosen = append(chosen, all[i])
			}
		}
		var fs []Finding
		var width [4]int
		for _, r := range chosen {
			fs = append(fs, r.f)
			for i := range width {
				width[i] = max(width[i], utf8.RuneCountInString(r.cells[i]))
			}
		}
		got := Table(fs, today)
		if strings.Count(got, "\n") != len(chosen) || (got != "" && !strings.HasSuffix(got, "\n")) {
			t.Errorf("Table = %q; want %d lines", got, len(chosen))
			continue
		}
		for i, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n")[:len(chosen)] {
			rest := []rune(line)
			for j, w := range width {
				// The column of upgrades is there only when a row has one.
				if w == 0 {
					continue
				}
				if len(rest) < w+2 || string(rest[w:w+2]) != "  " || strings.TrimSpace(string(rest[:w])) != chosen[i].cells[j] {
					t.Fatalf("line %d of %q has no %q in column %d", i, got, chosen[i].cells[j], j)
				}
				// The first column is flush right and the others flush left.
				if cell := chosen[i].cells[j]; cell != "" && (j == 0) != strings.HasSuffix(string(rest[:w]), cell) && w != utf8.RuneCountInString(cell) {
					t.Errorf("line %d of %q has %q on the wrong side", i, got, cell)
				}
				rest = rest[w+2:]
			}
			if string(rest) != chosen[i].cells[4] {
				t.Errorf("line %d of %q ends in %q; want %q", i, got, string(rest), chosen[i].cells[4])
			}
		}
	}
}

// TestTableHasOneRowForACycle prints one cycle found in several places.
func TestTableHasOneRowForACycle(t *testing.T) {
	for n := 1; n < 5; n++ {
		var fs []Finding
		var lines []string
		for i := range n {
			f := rows()[0].f
			f.Source.Line = i + 1
			fs = append(fs, f)
			lines = append(lines, fmt.Sprint(i+1))
		}
		want := "-709d  2024-10-07  python 3.8  → 3.14  mise.toml:" + strings.Join(lines, ",") + "\n"
		if got := Table(fs, today); got != want {
			t.Errorf("Table = %q; want %q", got, want)
		}
	}
}

func TestCycleOfSaysWhereAndWhat(t *testing.T) {
	for _, line := range []int{0, 9} {
		for _, product := range []string{"go", ""} {
			for _, cycle := range []string{"1.26", ""} {
				where := "go.mod"
				if line > 0 {
					where += ":9"
				}
				got := cycleOf(Undated{Product: product, Cycle: cycle, Source: decl.Source{File: "go.mod", Line: line}})
				if want := (undated{Source: where, Product: product, Cycle: cycle}); got != want {
					t.Errorf("cycleOf = %+v; want %+v", got, want)
				}
			}
		}
	}
}

func TestLineOfSaysWhereAndWhy(t *testing.T) {
	for _, line := range []int{0, 9} {
		for _, product := range []string{"nodejs", ""} {
			for _, text := range []string{"lts/*", ""} {
				where := "app/.nvmrc"
				if line > 0 {
					where += ":9"
				}
				got := lineOf(decl.Unreadable{Product: product, Text: text, Reason: "why", Moving: true, Ecosystem: "npm", Source: decl.Source{File: "app/.nvmrc", Line: line}})
				if want := (unreadable{Source: where, Product: product, Text: text, Reason: "why"}); got != want {
					t.Errorf("lineOf = %+v; want %+v", got, want)
				}
			}
		}
	}
}

// object is what a JSON object reads back as.
type object = map[string]any

// TestJSONCarriesTheWholeReport fills every choice of the lists, twice over,
// and reads the document back. A list with nothing in it is an empty one and
// never null.
func TestJSONCarriesTheWholeReport(t *testing.T) {
	src := func(file string) decl.Source { return decl.Source{File: file, Line: 3} }
	line := func(file string) decl.Unreadable {
		return decl.Unreadable{Source: src(file), Product: "nodejs", Text: "<lts>", Reason: "why"}
	}
	lineObject := func(file string) object {
		return object{"source": file + ":3", "product": "nodejs", "text": "<lts>", "reason": "why"}
	}
	undated := func(file string) Undated { return Undated{Product: "go", Cycle: "1.26", Source: src(file)} }
	undatedObject := func(file string) object {
		return object{"source": file + ":3", "product": "go", "cycle": "1.26"}
	}
	var past, ahead Finding
	past = Finding{Product: "python", Cycle: "<3.8", Version: "2.7", Matched: ByName, Dated: DatedByPredating, Page: "https://endoflife.date/python",
		EOL: today.AddDate(0, 0, -709), Source: src("a"), Later: []Successor{{Cycle: "3.14"}}}
	ahead = Finding{Product: "nodejs", Cycle: "24", Version: "24.1", Matched: ByAlias, Dated: DatedByCycle, EOL: today.AddDate(0, 0, 592), Source: src("b"), Later: past.Later}
	pastObject := object{"product": "python", "cycle": "<3.8", "version": "2.7", "eol": "2024-10-07", "days": -709.0, "past": true,
		"matched": "name", "dated": "predates", "link": "https://endoflife.date/python", "source": "a:3", "upgrade": "3.14"}
	aheadObject := object{"product": "nodejs", "cycle": "24", "version": "24.1", "eol": "2028-04-30", "days": 592.0, "past": false,
		"matched": "alias", "dated": "cycle", "link": "", "source": "b:3", "upgrade": nil}

	fills := []struct {
		key  string
		fill func(*Report)
		want []any
	}{
		{"findings", func(r *Report) { r.Findings = []Finding{past, ahead} }, []any{pastObject, aheadObject}},
		{"unreadable", func(r *Report) { r.Unreadable = []decl.Unreadable{line("c"), line("d")} }, []any{lineObject("c"), lineObject("d")}},
		{"moving", func(r *Report) { r.Moving = []decl.Unreadable{line("e")} }, []any{lineObject("e")}},
		{"untracked", func(r *Report) {
			r.Untracked = []decl.Decl{{Product: "biome", Version: "2.5", Source: src("f")}}
		}, []any{object{"source": "f:3", "product": "biome", "version": "2.5"}}},
		{"undated", func(r *Report) { r.Undated = []Undated{undated("g"), undated("h")} }, []any{undatedObject("g"), undatedObject("h")}},
		{"ended", func(r *Report) { r.Ended = []Undated{undated("i")} }, []any{undatedObject("i")}},
		{"skipped", func(r *Report) { r.Skipped = []decl.Skipped{{File: "j", Reason: decl.NotJSON}} }, []any{object{"source": "j", "reason": "not JSON"}}},
	}
	for n := range 1 << len(fills) {
		r := Report{Directory: "some/dir", Hidden: n}
		want := object{"directory": "some/dir", "hidden": float64(n)}
		for i, f := range fills {
			want[f.key] = []any{}
			if n>>i&1 == 1 {
				f.fill(&r)
				want[f.key] = f.want
			}
		}
		text := JSON(r, today)
		var got object
		if err := json.Unmarshal([]byte(text), &got); err != nil || !strings.HasSuffix(text, "}\n") {
			t.Fatalf("JSON = %q: %v", text, err)
		}
		for _, key := range slices.Collect(maps.Keys(want)) {
			if !reflect.DeepEqual(got[key], want[key]) {
				t.Errorf("%s = %v; want %v", key, got[key], want[key])
			}
		}
		if len(got) != len(want) {
			t.Errorf("JSON has %d members; want %d", len(got), len(want))
		}
	}
}

// backward is a list the other way round.
func backward(fs []Finding) []Finding {
	out := slices.Clone(fs)
	slices.Reverse(out)
	return out
}

// TestSortedRunsFromTheMostOverdue gives every two findings of these, in both
// orders, among others: the day comes first, then the software, then the
// place, whose line is a number.
func TestSortedRunsFromTheMostOverdue(t *testing.T) {
	var inOrder []Finding
	for _, days := range []int{-31, 0, 14} {
		for _, product := range []string{"node", "python"} {
			for _, at := range []decl.Source{{File: "a", Line: 8}, {File: "a", Line: 62}, {File: "b", Line: 1}} {
				inOrder = append(inOrder, Finding{Product: product, Cycle: "3.8", EOL: today.AddDate(0, 0, days), Source: at})
			}
		}
	}
	for turn := range inOrder {
		given := slices.Concat(inOrder[turn:], inOrder[:turn])
		for _, fs := range [][]Finding{given, backward(given)} {
			before := slices.Clone(fs)
			if got := Sorted(fs); !reflect.DeepEqual(got, inOrder) {
				t.Errorf("Sorted from %d = %+v", turn, got)
			}
			if !reflect.DeepEqual(fs, before) {
				t.Errorf("Sorted changed what it was given")
			}
		}
	}
	if got := Sorted(nil); len(got) != 0 {
		t.Errorf("Sorted of nothing = %+v", got)
	}
}
