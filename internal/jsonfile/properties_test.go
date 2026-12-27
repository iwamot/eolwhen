package jsonfile

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

// The documents below are built a member at a time, so what each one holds
// and the line it sits on are known before it is read.

var (
	objects = []string{"dependencies", "devDependencies"}
	texts   = []string{"packageManager"}
)

// pair is one entry of an object, or a member of its own where in is empty.
type pair struct{ name, value string }

// member of a document: a string, an object of strings, or anything else
// written out as it is.
type part struct {
	name  string
	text  string
	pairs []pair
	other string
}

var parts = []part{
	{name: "packageManager", text: "pnpm@10.18.0"},
	{name: "packageManager", text: ""},
	{name: "dependencies", pairs: []pair{{"next", "~13.4.1"}, {"React", "18.x"}, {`a"b\é`, "1\n2"}}},
	{name: "dependencies", pairs: []pair{{"", "^1.0.0"}, {"vue", ""}}},
	{name: "devDependencies", pairs: []pair{{"eslint", "~8.57.0"}}},
	{name: "devDependencies", pairs: []pair{}},
	{name: "name", other: `"demo"`},
	{name: "version", other: `null`},
	{name: "Dependencies", other: `{"next": "13"}`},
	{name: "scripts", other: "{\"build\": \"next build\",\n\"dependencies\": {\"decoy\": \"1\"}}"},
	{name: "workspaces", other: "[\"packages/*\",\n{\"packageManager\": \"decoy\"}]"},
}

// layouts are what may be written around a name and around a value. A line
// break between a name and its value leaves the name's line the one to go
// to.
var layouts = []struct{ outside, colon string }{
	{"", ":"}, {"\n", ":"}, {"\n\t ", " : "}, {"\r\n", ":\n"}, {"\n\n", "\n:\n"},
}

func quote(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

// document writes the parts out, and says what a reader wanting objects and
// texts should find in them.
func document(ps []part, outside, colon string) (string, []Member) {
	var b strings.Builder
	var want []Member
	line := func() int { return strings.Count(b.String(), "\n") + 1 }
	name := func(s string) int {
		b.WriteString(outside + quote(s))
		at := line()
		b.WriteString(colon)
		return at
	}
	b.WriteString(outside + "{")
	for i, p := range ps {
		if i > 0 {
			b.WriteString(",")
		}
		at := name(p.name)
		switch {
		case p.other != "":
			b.WriteString(p.other)
		case p.pairs == nil:
			b.WriteString(quote(p.text))
			want = append(want, Member{In: p.name, Name: p.name, Value: p.text, Line: at})
		default:
			b.WriteString("{")
			for j, e := range p.pairs {
				if j > 0 {
					b.WriteString(",")
				}
				at := name(e.name)
				b.WriteString(quote(e.value))
				// An entry with no name has nothing to be looked up by.
				if e.name != "" {
					want = append(want, Member{In: p.name, Name: e.name, Value: e.value, Line: at})
				}
			}
			b.WriteString(outside + "}")
		}
	}
	b.WriteString(outside + "}" + outside)
	return b.String(), want
}

// documents calls fn with every document of up to two parts in every
// layout.
func documents(fn func(ps []part, doc string, want []Member)) {
	lists := [][]part{nil}
	for _, a := range parts {
		lists = append(lists, []part{a})
		for _, b := range parts {
			lists = append(lists, []part{a, b})
		}
	}
	for _, ps := range lists {
		for _, l := range layouts {
			doc, want := document(ps, l.outside, l.colon)
			fn(ps, doc, want)
		}
	}
}

// TestReadFindsWhatWasWritten holds that every wanted member is read in the
// order it was written, with its own line, and that nothing else is.
func TestReadFindsWhatWasWritten(t *testing.T) {
	documents(func(_ []part, doc string, want []Member) {
		data := []byte(doc)
		got, skipped := Read(data, objects, texts)
		if skipped != "" || !slices.Equal(got, want) {
			t.Errorf("Read(%q) = %+v, %q; want %+v", doc, got, skipped, want)
		}
		if string(data) != doc {
			t.Errorf("Read(%q) changed what it was given", doc)
		}
		if got, skipped := Read(data, nil, nil); got != nil || skipped != "" {
			t.Errorf("Read(%q) for nothing = %+v, %q", doc, got, skipped)
		}
	})
}

// TestReadTakesAWholeDocumentOrNothing cuts a document short everywhere it
// can be cut, and writes something after it.
func TestReadTakesAWholeDocumentOrNothing(t *testing.T) {
	documents(func(_ []part, doc string, _ []Member) {
		broken := []string{doc + "garbage", doc + "{}", doc + ",", strings.TrimSpace(doc[:strings.LastIndex(doc, "}")]) + ",}"}
		for i := range strings.LastIndex(doc, "}") + 1 {
			broken = append(broken, doc[:i])
		}
		for _, b := range broken {
			if got, skipped := Read([]byte(b), objects, texts); got != nil || skipped != decl.NotJSON {
				t.Errorf("Read(%q) = %+v, %q; want it to be %s", b, got, skipped, decl.NotJSON)
			}
		}
	})
}

// TestReadRefusesAMemberOfAnotherShape puts one wrong value beside every
// part, before it and after it.
func TestReadRefusesAMemberOfAnotherShape(t *testing.T) {
	values := []string{`13`, `true`, `null`, `[]`, `["next"]`}
	var wrong []part
	for _, v := range values {
		for _, name := range slices.Concat(objects, texts) {
			wrong = append(wrong, part{name: name, other: v})
		}
		// A null is what the decoder reads into a string as an empty one.
		if v != "null" {
			wrong = append(wrong, part{name: "dependencies", other: `{"vue": "3", "next": ` + v + `}`})
		}
	}
	wrong = append(wrong,
		part{name: "dependencies", other: `"next"`},
		part{name: "dependencies", other: `{"next": {"version": "13"}}`},
		part{name: "packageManager", other: `{"name": "pnpm"}`})
	for _, w := range wrong {
		for _, p := range parts {
			for _, ps := range [][]part{{w}, {w, p}, {p, w}} {
				doc, _ := document(ps, "\n", ": ")
				if got, skipped := Read([]byte(doc), objects, texts); got != nil || skipped != decl.Shape {
					t.Errorf("Read(%q) = %+v, %q; want it to be %s", doc, got, skipped, decl.Shape)
				}
			}
		}
	}
	for _, v := range append(values, `"dependencies"`) {
		if got, skipped := Read([]byte(v), objects, texts); got != nil || skipped != decl.Shape {
			t.Errorf("Read(%q) = %+v, %q; want it to be %s", v, got, skipped, decl.Shape)
		}
	}
}

// TestLineAtCountsFromOne puts the offset at every byte of texts whose lines
// are known.
func TestLineAtCountsFromOne(t *testing.T) {
	for _, lines := range [][]string{{""}, {"", "", ""}, {"a", "", "bc", "é\r"}} {
		data := []byte(strings.Join(lines, "\n"))
		offset := 0
		for i, line := range lines {
			for range len(line) + 1 {
				if got := lineAt(data, int64(offset)); got != i+1 {
					t.Errorf("lineAt(%q, %d) = %d; want %d", data, offset, got, i+1)
				}
				offset++
			}
		}
	}
}
