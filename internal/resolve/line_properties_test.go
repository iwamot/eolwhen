package resolve

import (
	"reflect"
	"slices"
	"testing"

	"github.com/iwamot/eolwhen/internal/catalog"
	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/timeline"
)

// TestDeclaredAndUnreadPlaceOneLine gives each line of the table alone, on a
// line of a file that what becomes of it has to name.
func TestDeclaredAndUnreadPlaceOneLine(t *testing.T) {
	c := load(t)
	at := decl.Source{File: "Gemfile", Line: 8}
	for _, l := range lines() {
		var want, got Result
		collect(&want, l.want, at)
		if l.d != nil {
			d := *l.d
			d.Source = at
			got = declared(c, d)
			if d.Product == "" {
				if named := codename(c, d); !reflect.DeepEqual(named, want) {
					t.Errorf("codename(%+v) = %+v; want %+v", d, named, want)
				}
			}
		} else {
			u := *l.u
			u.Source = at
			got = unread(c, u)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%+v comes to %+v; want %+v", l, got, want)
		}
	}
}

func TestUnplacedIsMovingOrToLookAt(t *testing.T) {
	for _, u := range []decl.Unreadable{{}, {Product: "rails", Text: "6", Reason: "why", Source: decl.Source{File: "a", Line: 1}}} {
		if got, want := unplaced(u), (Result{Unreadable: []decl.Unreadable{u}}); !reflect.DeepEqual(got, want) {
			t.Errorf("unplaced(%+v) = %+v; want %+v", u, got, want)
		}
		u.Moving = true
		if got, want := unplaced(u), (Result{Moving: []decl.Unreadable{u}}); !reflect.DeepEqual(got, want) {
			t.Errorf("unplaced(%+v) = %+v; want %+v", u, got, want)
		}
	}
}

// TestPlacedAsksForWhatTheCycleNeeds gives a declaration each kind of end a
// cycle may have. A date is a row whatever else upstream says.
func TestPlacedAsksForWhatTheCycleNeeds(t *testing.T) {
	at := decl.Source{File: "Gemfile", Line: 8}
	f := found{product: rails, cycle: "6.0", from: decl.Decl{Version: "6.0.4", Source: at}, matched: "alias", dated: "cycle"}
	reached := []timeline.Undated{{Product: "rails", Cycle: "6.0", Source: at}}
	row := Result{Findings: []timeline.Finding{{
		Product: "rails", Cycle: "6.0", Version: "6.0.4", Matched: "alias", Dated: "cycle",
		Page: "https://endoflife.date/rails", EOL: on(2023, 3), Source: at, Later: newer[1:],
	}}}
	for release, want := range map[catalog.Release]Result{
		{Name: "6.0", EOLFrom: "2023-03-01"}:              row,
		{Name: "6.0", EOLFrom: "2023-03-01", IsEOL: true}: row,
		{Name: "6.0"}:              {Undated: reached},
		{Name: "6.0", IsEOL: true}: {Ended: reached},
	} {
		if got := placed(f, release); !reflect.DeepEqual(got, want) {
			t.Errorf("placed on %+v = %+v; want %+v", release, got, want)
		}
	}
}

// full is a result with a line of each kind, each on its own line of a file.
func full(line int) Result {
	at := decl.Source{File: "a", Line: line}
	return Result{
		Findings:   []timeline.Finding{{Source: at}},
		Unreadable: []decl.Unreadable{{Source: at}},
		Moving:     []decl.Unreadable{{Source: at}},
		Untracked:  []decl.Decl{{Source: at}},
		Undated:    []timeline.Undated{{Source: at}},
		Ended:      []timeline.Undated{{Source: at}},
	}
}

// sourcesOf are the lines each list of a result holds, in order.
func sourcesOf(r Result) [6][]int {
	var out [6][]int
	for _, x := range r.Findings {
		out[0] = append(out[0], x.Source.Line)
	}
	for _, x := range r.Unreadable {
		out[1] = append(out[1], x.Source.Line)
	}
	for _, x := range r.Moving {
		out[2] = append(out[2], x.Source.Line)
	}
	for _, x := range r.Untracked {
		out[3] = append(out[3], x.Source.Line)
	}
	for _, x := range r.Undated {
		out[4] = append(out[4], x.Source.Line)
	}
	for _, x := range r.Ended {
		out[5] = append(out[5], x.Source.Line)
	}
	return out
}

// orders are every list of up to three lines out of three.
func orders() [][]int {
	out := [][]int{nil}
	for n := 0; n < len(out); n++ {
		if len(out[n]) < 3 {
			for line := range 3 {
				out = append(out, append(slices.Clone(out[n]), line+1))
			}
		}
	}
	return out
}

func TestJoinThenInOrderReadsDownTheDirectory(t *testing.T) {
	for _, order := range orders() {
		var parts []Result
		for _, line := range order {
			parts = append(parts, Result{}, full(line))
		}
		joined := join(parts...)
		for i, got := range sourcesOf(joined) {
			if !slices.Equal(got, order) {
				t.Errorf("list %d of %v joined = %v", i, order, got)
			}
		}
		sorted := slices.Sorted(slices.Values(order))
		for i, got := range sourcesOf(inOrder(joined)) {
			want := sorted
			if i == 0 {
				// The rows are the timeline's to order.
				want = order
			}
			if !slices.Equal(got, want) {
				t.Errorf("list %d of %v in order = %v; want %v", i, order, got, want)
			}
		}
		for i, got := range sourcesOf(joined) {
			if !slices.Equal(got, order) {
				t.Errorf("inOrder changed list %d of %v to %v", i, order, got)
			}
		}
	}
}

// TestBySourceKeepsTheOrderOfOneLine numbers what is on each line by where
// it was given.
func TestBySourceKeepsTheOrderOfOneLine(t *testing.T) {
	type numbered struct{ line, given int }
	for _, order := range orders() {
		var xs []numbered
		for i, line := range order {
			xs = append(xs, numbered{line, i})
		}
		before := slices.Clone(xs)
		got := bySource(xs, func(x numbered) decl.Source { return decl.Source{File: "a", Line: x.line} })
		if len(got) != len(xs) {
			t.Errorf("bySource(%v) = %v", xs, got)
		}
		for i := range got {
			if !slices.Contains(xs, got[i]) || i > 0 && (got[i-1].line > got[i].line || got[i-1].line == got[i].line && got[i-1].given >= got[i].given) {
				t.Errorf("bySource(%v) = %v", xs, got)
			}
		}
		if !slices.Equal(xs, before) {
			t.Errorf("bySource changed %v to %v", before, xs)
		}
	}
}
