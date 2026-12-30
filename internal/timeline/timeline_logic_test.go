package timeline

import (
	"reflect"
	"testing"
	"time"

	"github.com/iwamot/eolwhen/internal/decl"
)

// The day the tests are run on, and days around it.
var (
	today     = time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	yesterday = time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	tomorrow  = time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)
	nextYear  = time.Date(2027, 6, 15, 0, 0, 0, 0, time.UTC)
	tokyo     = time.FixedZone("JST", 9*60*60)
	upgrade   = "3.10"
)

func TestUpgrade(t *testing.T) {
	for _, tt := range []struct {
		now  time.Time
		f    Finding
		want string
		ok   bool
	}{
		{today, Finding{EOL: yesterday, Later: []Successor{{Cycle: "3.9", EOL: yesterday, Dated: true}, {Cycle: "3.10", EOL: tomorrow, Dated: true}, {Cycle: "3.11", EOL: nextYear, Dated: true}}}, "3.10", true},
		// One that ends today is over.
		{today, Finding{EOL: today, Later: []Successor{{Cycle: "3.9", EOL: today, Dated: true}, {Cycle: "3.10", EOL: tomorrow, Dated: true}}}, "3.10", true},
		// Without a date it is supported until upstream says otherwise.
		{today, Finding{EOL: yesterday, Later: []Successor{{Cycle: "8", Ended: true}, {Cycle: "9"}}}, "9", true},
		{today, Finding{EOL: yesterday, Later: []Successor{{Cycle: "8", Ended: true}}}, "", false},
		{today, Finding{EOL: yesterday}, "", false},
		// Still supported, it has nothing to move to.
		{today, Finding{EOL: tomorrow, Later: []Successor{{Cycle: "3.10", EOL: nextYear, Dated: true}}}, "", false},
	} {
		if got, ok := Upgrade(tt.now, tt.f); got != tt.want || ok != tt.ok {
			t.Errorf("Upgrade(%v, %+v) = %q, %v, want %q, %v", tt.now, tt.f, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPredatingCycle(t *testing.T) {
	for _, tt := range []struct{ oldest, want string }{
		{"4.0", "<4.0"},
		{"", "<"},
	} {
		if got := PredatingCycle(tt.oldest); got != tt.want {
			t.Errorf("PredatingCycle(%q) = %q, want %q", tt.oldest, got, tt.want)
		}
	}
}

func TestOldestCycle(t *testing.T) {
	for _, tt := range []struct{ cycle, want string }{
		{"<4.0", "4.0"},
		{"4.0", "4.0"},
		{"", ""},
	} {
		if got := OldestCycle(tt.cycle); got != tt.want {
			t.Errorf("OldestCycle(%q) = %q, want %q", tt.cycle, got, tt.want)
		}
	}
}

func TestWhat(t *testing.T) {
	for _, tt := range []struct {
		f    Finding
		want string
	}{
		{Finding{Product: "python", Cycle: "3.8", Version: "3.8.1"}, "python 3.8"},
		{Finding{Product: "redis", Cycle: "<4.0"}, "redis <4.0"},
	} {
		if got := tt.f.What(); got != tt.want {
			t.Errorf("%+v.What() = %q, want %q", tt.f, got, tt.want)
		}
	}
}

func TestDays(t *testing.T) {
	for _, tt := range []struct {
		now  time.Time
		f    Finding
		want int
	}{
		{today, Finding{EOL: today}, 0},
		{today, Finding{EOL: tomorrow}, 1},
		{today, Finding{EOL: yesterday}, -1},
		{today, Finding{EOL: nextYear}, 365},
		// Whatever the hour is, on the calendar of whoever is asking.
		{time.Date(2026, 6, 15, 0, 0, 1, 0, tokyo), Finding{EOL: today}, 0},
		{time.Date(2026, 6, 15, 23, 59, 59, 0, tokyo), Finding{EOL: tomorrow}, 1},
		{time.Date(2026, 6, 15, 23, 59, 59, 0, time.FixedZone("", -11*60*60)), Finding{EOL: today}, 0},
	} {
		if got := Days(tt.now, tt.f); got != tt.want {
			t.Errorf("Days(%v, %+v) = %d, want %d", tt.now, tt.f, got, tt.want)
		}
	}
}

func TestDay(t *testing.T) {
	for _, tt := range []struct{ t, want time.Time }{
		{time.Date(2026, 6, 15, 8, 59, 0, 0, tokyo), today},
		{time.Date(2026, 6, 15, 23, 59, 59, 999, time.UTC), today},
		{today, today},
	} {
		if got := day(tt.t); got != tt.want {
			t.Errorf("day(%v) = %v, want %v", tt.t, got, tt.want)
		}
	}
}

func TestPast(t *testing.T) {
	for _, tt := range []struct {
		now  time.Time
		f    Finding
		want bool
	}{
		{today, Finding{EOL: yesterday}, true},
		{today, Finding{EOL: today}, true},
		{today, Finding{EOL: tomorrow}, false},
	} {
		if got := Past(tt.now, tt.f); got != tt.want {
			t.Errorf("Past(%v, %+v) = %v, want %v", tt.now, tt.f, got, tt.want)
		}
	}
}

func TestSorted(t *testing.T) {
	for _, tt := range []struct{ fs, want []Finding }{
		{[]Finding{
			{Product: "b", Cycle: "1", EOL: today, Source: decl.Source{File: "x", Line: 62}},
			{Product: "a", Cycle: "1", EOL: tomorrow},
			{Product: "b", Cycle: "1", EOL: today, Source: decl.Source{File: "x", Line: 8}},
			{Product: "a", Cycle: "2", EOL: today, Source: decl.Source{File: "z"}},
			{Product: "z", Cycle: "1", EOL: yesterday},
			{Product: "b", Cycle: "1", EOL: today, Source: decl.Source{File: "w", Line: 90}},
		}, []Finding{
			{Product: "z", Cycle: "1", EOL: yesterday},
			{Product: "a", Cycle: "2", EOL: today, Source: decl.Source{File: "z"}},
			{Product: "b", Cycle: "1", EOL: today, Source: decl.Source{File: "w", Line: 90}},
			{Product: "b", Cycle: "1", EOL: today, Source: decl.Source{File: "x", Line: 8}},
			{Product: "b", Cycle: "1", EOL: today, Source: decl.Source{File: "x", Line: 62}},
			{Product: "a", Cycle: "1", EOL: tomorrow},
		}},
		{nil, nil},
	} {
		if got := Sorted(tt.fs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Sorted(%+v) = %+v, want %+v", tt.fs, got, tt.want)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, tt := range []struct {
		fs   []Finding
		now  time.Time
		d    time.Duration
		want []Finding
	}{
		{[]Finding{{EOL: yesterday}, {EOL: today}, {EOL: tomorrow}, {EOL: nextYear}}, today, 24 * time.Hour, []Finding{{EOL: yesterday}, {EOL: today}, {EOL: tomorrow}}},
		{[]Finding{{EOL: yesterday}, {EOL: today}, {EOL: tomorrow}}, today, 0, []Finding{{EOL: yesterday}, {EOL: today}}},
		{[]Finding{{EOL: nextYear}}, today, 365 * 24 * time.Hour, []Finding{{EOL: nextYear}}},
		{[]Finding{{EOL: nextYear}}, today, 364 * 24 * time.Hour, nil},
		// A part of a day reaches no further than the days before it.
		{[]Finding{{EOL: tomorrow}}, today, 47 * time.Hour, []Finding{{EOL: tomorrow}}},
		{[]Finding{{EOL: tomorrow}}, today, 23 * time.Hour, nil},
		{nil, today, time.Hour, nil},
	} {
		if got := Within(tt.fs, tt.now, tt.d); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Within(%+v, %v, %v) = %+v, want %+v", tt.fs, tt.now, tt.d, got, tt.want)
		}
	}
}

func TestCounts(t *testing.T) {
	for _, tt := range []struct {
		fs           []Finding
		now          time.Time
		past, future int
	}{
		{[]Finding{{EOL: yesterday}, {EOL: today}, {EOL: tomorrow}}, today, 2, 1},
		{nil, today, 0, 0},
	} {
		if past, future := Counts(tt.fs, tt.now); past != tt.past || future != tt.future {
			t.Errorf("Counts(%+v, %v) = %d, %d, want %d, %d", tt.fs, tt.now, past, future, tt.past, tt.future)
		}
	}
}

func TestDistance(t *testing.T) {
	for _, tt := range []struct {
		now  time.Time
		f    Finding
		want string
	}{
		{today, Finding{EOL: today}, "0d"},
		{today, Finding{EOL: nextYear}, "+365d"},
		{today, Finding{EOL: yesterday}, "-1d"},
	} {
		if got := Distance(tt.now, tt.f); got != tt.want {
			t.Errorf("Distance(%v, %+v) = %q, want %q", tt.now, tt.f, got, tt.want)
		}
	}
}

func TestTable(t *testing.T) {
	for _, tt := range []struct {
		fs   []Finding
		now  time.Time
		want string
	}{
		{[]Finding{
			{Product: "python", Cycle: "3.8", EOL: yesterday, Source: decl.Source{File: "Dockerfile", Line: 2}, Later: []Successor{{Cycle: "3.10", EOL: tomorrow, Dated: true}}},
			{Product: "python", Cycle: "3.8", EOL: yesterday, Source: decl.Source{File: "Dockerfile", Line: 9}},
			{Product: "go", Cycle: "1.25", EOL: nextYear, Source: decl.Source{File: "go.mod", Line: 3}},
		}, today,
			"  -1d  2026-06-14  python 3.8  → 3.10  Dockerfile:2,9\n" +
				"+365d  2027-06-15  go 1.25             go.mod:3\n"},
		{[]Finding{{Product: "go", Cycle: "1.25", EOL: nextYear, Source: decl.Source{File: "go.mod", Line: 3}}}, today,
			"+365d  2027-06-15  go 1.25  go.mod:3\n"},
		{nil, today, ""},
	} {
		if got := Table(tt.fs, tt.now); got != tt.want {
			t.Errorf("Table(%+v, %v) =\n%s\nwant\n%s", tt.fs, tt.now, got, tt.want)
		}
	}
}

func TestRowOf(t *testing.T) {
	for _, tt := range []struct {
		group []Finding
		now   time.Time
		want  row
	}{
		{[]Finding{
			{Product: "python", Cycle: "3.8", EOL: yesterday, Source: decl.Source{File: "a", Line: 2}, Later: []Successor{{Cycle: "3.10"}}},
			{Product: "python", Cycle: "3.8", EOL: yesterday, Source: decl.Source{File: "b", Line: 3}},
		}, today, row{[4]string{"-1d", "2026-06-14", "python 3.8", "→ 3.10"}, "a:2, b:3"}},
		{[]Finding{{Product: "go", Cycle: "1.25", EOL: tomorrow, Source: decl.Source{File: "go.mod"}}}, today, row{[4]string{"+1d", "2026-06-16", "go 1.25", ""}, "go.mod"}},
		{nil, today, row{}},
	} {
		if got := rowOf(tt.group, tt.now); got != tt.want {
			t.Errorf("rowOf(%+v, %v) = %+v, want %+v", tt.group, tt.now, got, tt.want)
		}
	}
}

func TestWidths(t *testing.T) {
	for _, tt := range []struct {
		rows []row
		want [4]int
	}{
		{[]row{{columns: [4]string{"-1d", "2026-06-14", "python 3.8", ""}}, {columns: [4]string{"+365d", "", "go 1", "→ 1"}, where: "somewhere far away"}}, [4]int{5, 10, 10, 3}},
		{nil, [4]int{}},
	} {
		if got := widths(tt.rows); got != tt.want {
			t.Errorf("widths(%+v) = %v, want %v", tt.rows, got, tt.want)
		}
	}
}

func TestLine(t *testing.T) {
	for _, tt := range []struct {
		r     row
		width [4]int
		want  string
	}{
		{row{[4]string{"-1d", "2026-06-14", "go 1", "→ 1.9"}, "go.mod:3"}, [4]int{4, 10, 6, 6}, " -1d  2026-06-14  go 1    → 1.9   go.mod:3\n"},
		{row{[4]string{"-1d", "2026-06-14", "go 1", ""}, "go.mod:3"}, [4]int{3, 10, 4, 3}, "-1d  2026-06-14  go 1       go.mod:3\n"},
		{row{[4]string{"-1d", "2026-06-14", "go 1", ""}, "go.mod:3"}, [4]int{3, 10, 4, 0}, "-1d  2026-06-14  go 1  go.mod:3\n"},
	} {
		if got := line(tt.r, tt.width); got != tt.want {
			t.Errorf("line(%+v, %v) = %q, want %q", tt.r, tt.width, got, tt.want)
		}
	}
}

func TestFold(t *testing.T) {
	for _, tt := range []struct {
		fs   []Finding
		want [][]Finding
	}{
		{[]Finding{{Product: "a", Cycle: "1", Version: "1.1"}, {Product: "b", Cycle: "1"}, {Product: "a", Cycle: "1", Version: "1.2"}, {Product: "a", Cycle: "2"}},
			[][]Finding{{{Product: "a", Cycle: "1", Version: "1.1"}, {Product: "a", Cycle: "1", Version: "1.2"}}, {{Product: "b", Cycle: "1"}}, {{Product: "a", Cycle: "2"}}}},
		{nil, nil},
	} {
		if got := fold(tt.fs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("fold(%+v) = %+v, want %+v", tt.fs, got, tt.want)
		}
	}
}

func TestSources(t *testing.T) {
	for _, tt := range []struct {
		fs   []Finding
		want string
	}{
		{[]Finding{{Source: decl.Source{File: "Dockerfile", Line: 2}}, {Source: decl.Source{File: "Dockerfile", Line: 22}}, {Source: decl.Source{File: ".nvmrc"}}}, "Dockerfile:2,22, .nvmrc"},
		{nil, ""},
	} {
		if got := sources(tt.fs); got != tt.want {
			t.Errorf("sources(%+v) = %q, want %q", tt.fs, got, tt.want)
		}
	}
}

func TestPlaces(t *testing.T) {
	for _, tt := range []struct {
		fs   []Finding
		want []place
	}{
		{[]Finding{
			{Source: decl.Source{File: "a", Line: 2}},
			{Source: decl.Source{File: "b"}},
			{Source: decl.Source{File: "a", Line: 2}},
			{Source: decl.Source{File: "a", Line: 1}},
			{Source: decl.Source{File: "a"}},
		}, []place{{"a", []string{"2", "1"}}, {"b", nil}}},
		{nil, nil},
	} {
		if got := places(tt.fs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("places(%+v) = %+v, want %+v", tt.fs, got, tt.want)
		}
	}
}

func TestTextPlace(t *testing.T) {
	for _, tt := range []struct {
		p    place
		want string
	}{
		{place{"Dockerfile", []string{"2", "22"}}, "Dockerfile:2,22"},
		{place{".nvmrc", nil}, ".nvmrc"},
	} {
		if got := tt.p.text(); got != tt.want {
			t.Errorf("%+v.text() = %q, want %q", tt.p, got, tt.want)
		}
	}
}

func TestCycleOf(t *testing.T) {
	for _, tt := range []struct {
		u    Undated
		want undated
	}{
		{Undated{Product: "python", Cycle: "3.15", Source: decl.Source{File: "a", Line: 2}}, undated{Source: "a:2", Product: "python", Cycle: "3.15"}},
	} {
		if got := cycleOf(tt.u); got != tt.want {
			t.Errorf("cycleOf(%+v) = %+v, want %+v", tt.u, got, tt.want)
		}
	}
}

func TestLineOf(t *testing.T) {
	for _, tt := range []struct {
		u    decl.Unreadable
		want unreadable
	}{
		{decl.Unreadable{Source: decl.Source{File: "a", Line: 2}, Ecosystem: "gem", Product: "rails", Text: ">= 6", Reason: "moves", Moving: true}, unreadable{Source: "a:2", Product: "rails", Text: ">= 6", Reason: "moves"}},
	} {
		if got := lineOf(tt.u); got != tt.want {
			t.Errorf("lineOf(%+v) = %+v, want %+v", tt.u, got, tt.want)
		}
	}
}

func TestEntryOf(t *testing.T) {
	for _, tt := range []struct {
		f    Finding
		now  time.Time
		want entry
	}{
		{Finding{Product: "python", Cycle: "3.8", Version: "3.8.1", Matched: "name", Dated: "cycle", Page: "https://endoflife.date/python", EOL: yesterday, Source: decl.Source{File: "a", Line: 2}, Later: []Successor{{Cycle: "3.10"}}}, today,
			entry{Product: "python", Cycle: "3.8", Version: "3.8.1", EOL: "2026-06-14", Days: -1, Past: true, Matched: "name", Dated: "cycle", Link: "https://endoflife.date/python", Source: "a:2", Upgrade: &upgrade}},
		{Finding{Product: "go", Cycle: "1.25", EOL: tomorrow, Later: []Successor{{Cycle: "1.26"}}}, today, entry{Product: "go", Cycle: "1.25", EOL: "2026-06-16", Days: 1}},
	} {
		if got := entryOf(tt.f, tt.now); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("entryOf(%+v, %v) = %+v, want %+v", tt.f, tt.now, got, tt.want)
		}
	}
}

func TestSoftwareOf(t *testing.T) {
	for _, tt := range []struct {
		d    decl.Decl
		want untracked
	}{
		{decl.Decl{Ecosystem: "npm", Product: "left-pad", Version: "1.3", Source: decl.Source{File: "a", Line: 2}}, untracked{Source: "a:2", Product: "left-pad", Version: "1.3"}},
	} {
		if got := softwareOf(tt.d); got != tt.want {
			t.Errorf("softwareOf(%+v) = %+v, want %+v", tt.d, got, tt.want)
		}
	}
}

func TestJSON(t *testing.T) {
	for _, tt := range []struct {
		r    Report
		now  time.Time
		want string
	}{
		{Report{Directory: "."}, today, `{
  "directory": ".",
  "findings": [],
  "unreadable": [],
  "hidden": 0,
  "moving": [],
  "untracked": [],
  "undated": [],
  "ended": [],
  "skipped": []
}
`},
		{Report{
			Directory:  "a",
			Findings:   []Finding{{Product: "python", Cycle: "3.8", Version: "3.8.1", Matched: "name", Dated: "cycle", Page: "https://endoflife.date/python", EOL: yesterday, Source: decl.Source{File: ".python-version", Line: 1}}},
			Unreadable: []decl.Unreadable{{Source: decl.Source{File: "x", Line: 1}, Product: "go", Text: "tip", Reason: "is not a version"}},
			Hidden:     2,
			Untracked:  []decl.Decl{{Source: decl.Source{File: "x", Line: 2}, Product: "jq", Version: "1.7"}},
			Undated:    []Undated{{Source: decl.Source{File: "x", Line: 3}, Product: "node", Cycle: "27"}},
			Skipped:    []decl.Skipped{{File: "pom.xml", Reason: "not XML"}},
		}, today, `{
  "directory": "a",
  "findings": [
    {
      "product": "python",
      "cycle": "3.8",
      "version": "3.8.1",
      "eol": "2026-06-14",
      "days": -1,
      "past": true,
      "matched": "name",
      "dated": "cycle",
      "link": "https://endoflife.date/python",
      "source": ".python-version:1",
      "upgrade": null
    }
  ],
  "unreadable": [
    {
      "source": "x:1",
      "product": "go",
      "text": "tip",
      "reason": "is not a version"
    }
  ],
  "hidden": 2,
  "moving": [],
  "untracked": [
    {
      "source": "x:2",
      "product": "jq",
      "version": "1.7"
    }
  ],
  "undated": [
    {
      "source": "x:3",
      "product": "node",
      "cycle": "27"
    }
  ],
  "ended": [],
  "skipped": [
    {
      "source": "pom.xml",
      "reason": "not XML"
    }
  ]
}
`},
	} {
		if got := JSON(tt.r, tt.now); got != tt.want {
			t.Errorf("JSON(%+v, %v) =\n%s\nwant\n%s", tt.r, tt.now, got, tt.want)
		}
	}
}

func TestDocumentOf(t *testing.T) {
	for _, tt := range []struct {
		r    Report
		now  time.Time
		want document
	}{
		{Report{}, today, document{Findings: []entry{}, Unreadable: []unreadable{}, Moving: []unreadable{}, Untracked: []untracked{}, Undated: []undated{}, Ended: []undated{}, Skipped: []skipped{}}},
		{Report{
			Directory:  "a",
			Findings:   []Finding{{Product: "go", Cycle: "1.25", EOL: tomorrow}},
			Unreadable: []decl.Unreadable{{Text: "u"}},
			Hidden:     3,
			Moving:     []decl.Unreadable{{Text: "m"}},
			Untracked:  []decl.Decl{{Product: "jq"}},
			Undated:    []Undated{{Product: "un"}},
			Ended:      []Undated{{Product: "en"}},
			Skipped:    []decl.Skipped{{File: "f", Reason: "r"}},
		}, today, document{
			Directory:  "a",
			Findings:   []entry{{Product: "go", Cycle: "1.25", EOL: "2026-06-16", Days: 1}},
			Unreadable: []unreadable{{Text: "u"}},
			Hidden:     3,
			Moving:     []unreadable{{Text: "m"}},
			Untracked:  []untracked{{Product: "jq"}},
			Undated:    []undated{{Product: "un"}},
			Ended:      []undated{{Product: "en"}},
			Skipped:    []skipped{{Source: "f", Reason: "r"}},
		}},
	} {
		if got := documentOf(tt.r, tt.now); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("documentOf(%+v, %v) = %+v, want %+v", tt.r, tt.now, got, tt.want)
		}
	}
}
