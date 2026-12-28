package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iwamot/eolwhen/internal/catalog"
	"github.com/iwamot/eolwhen/internal/decl"
)

func TestSaidStartsEveryLineWithTheProgram(t *testing.T) {
	for n := range 4 {
		notes := []string{"one", "two words", "a:1: three"}[:min(n, 3)]
		got := said(notes)
		var read []string
		for line := range strings.Lines(got) {
			note, ok := strings.CutPrefix(line, "eolwhen: ")
			if !ok {
				t.Errorf("said(%q) has a line %q", notes, line)
			}
			read = append(read, strings.TrimSuffix(note, "\n"))
		}
		if !slices.Equal(read, notes) {
			t.Errorf("said(%q) = %q", notes, got)
		}
	}
}

// document is what a caller reads of the JSON.
type document struct {
	Directory  string
	Findings   []struct{ Source string }
	Hidden     int
	Unreadable []struct{ Source string }
	Moving     []struct{ Source string }
	Skipped    []struct{ Source string }
}

func parsed(t *testing.T, text string) document {
	t.Helper()
	var d document
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		t.Fatalf("%q is not JSON: %v", text, err)
	}
	return d
}

// TestNothingDeclaredIsAnAnswer holds that it says so and passes, and that a
// caller asking for JSON is given a document as well.
func TestNothingDeclaredIsAnAnswer(t *testing.T) {
	skipped := []decl.Skipped{{File: "a.json", Reason: decl.NotJSON}, {File: "b.json", Reason: decl.NotJSON}}
	for n := range len(skipped) + 1 {
		for _, verbose := range []bool{false, true} {
			for _, asJSON := range []bool{false, true} {
				o := nothingDeclared(cliArgs{dir: "../x", verbose: verbose, asJSON: asJSON}, skipped[:n], today)
				if o.code != 0 || !strings.HasPrefix(o.stderr, "eolwhen: no version declarations in ../x\n") {
					t.Errorf("nothing declared says %+v", o)
				}
				if (strings.Count(o.stderr, "\n") > 1) != (n > 0) || strings.Contains(o.stderr, "a.json") != (n > 0 && verbose) {
					t.Errorf("with %d files set aside it says %q", n, o.stderr)
				}
				if !asJSON {
					if o.stdout != "" {
						t.Errorf("without --json it writes %q", o.stdout)
					}
					continue
				}
				if d := parsed(t, o.stdout); d.Directory != "../x" || len(d.Findings) != 0 || len(d.Skipped) != n {
					t.Errorf("with %d files set aside the document is %+v", n, d)
				}
			}
		}
	}
}

// TestAnswerCarriesEveryLineEitherWay gives every choice of these lines, and
// holds that the words and the document tell of the same rows, in the order
// they end, with the same exit code.
func TestAnswerCarriesEveryLineEitherWay(t *testing.T) {
	c, err := catalog.Decode([]byte(`{"result":[{"name":"python","releases":[
		{"name":"3.8","eolFrom":"2024-10-07"},{"name":"3.11","eolFrom":"2026-10-01"},{"name":"3.13","eolFrom":"2029-10-01"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	// In the order they end, and handed over the other way round. The days
	// ahead are counted from the day the tests ask on.
	rows := []struct {
		version, file string
		ahead         int
	}{{"3.8", "a", -709}, {"3.11", "b", 15}, {"3.13", "c", 1111}}
	us := []decl.Unreadable{
		{Text: "odd", Reason: "is odd", Source: decl.Source{File: "d", Line: 1}},
		{Text: "latest", Reason: "moves", Moving: true, Source: decl.Source{File: "e", Line: 1}},
	}
	for n := range 1 << len(rows) {
		for within := range 3 {
			for _, verbose := range []bool{false, true} {
				a := cliArgs{dir: "x", verbose: verbose}
				limit := 1 << 20
				if within > 0 {
					limit = []int{0, 7, 90}[within]
					a.within, a.withinSet, a.withinText = time.Duration(limit)*24*time.Hour, true, "it"
				}
				var ds []decl.Decl
				var shown []string
				hidden, code := 0, 0
				for i, r := range rows {
					if n>>i&1 == 0 {
						continue
					}
					ds = slices.Insert(ds, 0, decl.Decl{Product: "python", Version: r.version, Source: decl.Source{File: r.file, Line: 1}})
					switch {
					case r.ahead > limit:
						hidden++
					default:
						shown = append(shown, r.file+":1")
						if code == 0 {
							// The first to end is the worst.
							code = 2
							if r.ahead <= 0 {
								code = 1
							}
						}
					}
				}

				words := answer(a, c, ds, us, nil, today)
				a.asJSON = true
				data := answer(a, c, ds, us, nil, today)

				if words.code != code || data.code != code {
					t.Errorf("exit codes %d and %d for %v within %d; want %d", words.code, data.code, ds, limit, code)
				}
				var listed []string
				for line := range strings.Lines(words.stdout) {
					for _, r := range rows {
						if strings.Contains(line, r.file+":1") {
							listed = append(listed, r.file+":1")
						}
					}
				}
				if !slices.Equal(listed, shown) {
					t.Errorf("the rows are %q; want %q", words.stdout, shown)
				}
				if !strings.Contains(words.stderr, "eolwhen: d:1: odd is odd\n") || strings.Contains(words.stderr, "e:1: latest moves") != verbose {
					t.Errorf("verbose %v says %q", verbose, words.stderr)
				}

				d := parsed(t, data.stdout)
				var found []string
				for _, f := range d.Findings {
					found = append(found, f.Source)
				}
				if data.stderr != "" || d.Directory != "x" || !slices.Equal(found, shown) || d.Hidden != hidden {
					t.Errorf("the document is %+v, with %q beside it; want %v and %d hidden", d, data.stderr, shown, hidden)
				}
				if len(d.Unreadable) != 1 || (len(d.Moving) == 1) != verbose {
					t.Errorf("verbose %v lists %+v", verbose, d)
				}
			}
		}
	}
}
