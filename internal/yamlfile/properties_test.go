package yamlfile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"

	"github.com/iwamot/eolwhen/internal/decl"
)

// anchorsOf gathers the anchors of a tree in the order they are written.
type anchorsOf map[string][]anchor

func (a anchorsOf) Visit(n ast.Node) ast.Visitor {
	if n, ok := n.(*ast.AnchorNode); ok {
		name := n.Name.GetToken().Value
		a[name] = append(a[name], anchor{at: n.GetToken().Position.Offset, node: n.Value})
	}
	return a
}

// read makes a document of a text with the parser alone.
func read(t *testing.T, text string) *document {
	t.Helper()
	parsed, err := parser.ParseBytes([]byte(text), 0)
	if err != nil {
		t.Fatalf("%q is not YAML: %v", text, err)
	}
	anchors := anchorsOf{}
	ast.Walk(anchors, parsed.Docs[0].Body)
	return &document{body: parsed.Docs[0].Body, anchors: anchors}
}

// under is the value written under a top-level key.
func under(t *testing.T, d *document, key string) ast.Node {
	t.Helper()
	for _, v := range d.body.(*ast.MappingNode).Values {
		if v.Key.String() == key {
			return v.Value
		}
	}
	t.Fatalf("%s has no %q", d.body, key)
	return nil
}

// written are entries as their keys and values are written.
func written(entries []Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Key+"="+e.Value.GetToken().Value)
	}
	return out
}

// scalars are values as somebody may write them, and the text of each. One
// with no text is not read as a string.
var scalars = []struct {
	written, text string
	ok            bool
}{
	{"one", "one", true}, {"'3.10'", "3.10", true}, {"\"a b\"", "a b", true}, {"''", "", true},
	{"22", "22", true}, {"3.10", "3.10", true}, {"3.0", "3.0", true}, {"1.22", "1.22", true}, {"0x1F", "0x1F", true}, {"-1", "-1", true},
	{"|\n  five\n  six\n", "five\nsix\n", true}, {">-\n  five\n  six\n", "five six", true},
	{"[1, 2]", "", false}, {"{a: 1}", "", false}, {"true", "", false}, {"null", "", false}, {"", "", false},
}

func TestScalarIsTheTextAsWritten(t *testing.T) {
	for _, s := range scalars {
		if got, ok := scalar(under(t, read(t, "a: "+s.written), "a")); got != s.text || ok != s.ok {
			t.Errorf("scalar(%q) = %q, %v; want %q, %v", s.written, got, ok, s.text, s.ok)
		}
	}
}

// tags are what may stand before a value to say its type.
var tags = []string{"!!str ", "!!int ", "!mine ", "! "}

// TestATagLeavesTheValueAsWritten puts a tag before every value, alone and
// with an anchor on either side of it, and refers to it from elsewhere.
func TestATagLeavesTheValueAsWritten(t *testing.T) {
	for _, s := range scalars {
		if s.written == "" {
			continue
		}
		for _, tag := range tags {
			// !!str on a list is a mistake the parser stops at.
			if !s.ok && strings.HasPrefix(tag, "!!") {
				continue
			}
			// Behind a tag of somebody's own, a word is no longer YAML's.
			if s.written == "true" || s.written == "null" {
				s.text, s.ok = s.written, true
			}
			for _, way := range []string{"b: " + tag + "%s\n", "b: &x " + tag + "%s\n", "a: &x " + tag + "%s\nb: *x\n"} {
				text := fmt.Sprintf(way, strings.TrimSuffix(s.written, "\n"))
				d := read(t, text)
				e := Entry{Key: "b", Value: under(t, d, "b"), doc: d}
				if got, ok := e.Scalar(); strings.TrimSuffix(got, "\n") != strings.TrimSuffix(s.text, "\n") || ok != s.ok {
					t.Errorf("Scalar of %q = %q, %v; want %q, %v", text, got, ok, s.text, s.ok)
				}
			}
		}
	}
	for _, tag := range []string{"!!map", "!mine"} {
		d := read(t, "a: "+tag+"\n  k: &x 1\nb: "+tag+" {k: *x}\n")
		for _, key := range []string{"a", "b"} {
			entries, ok := Entry{Value: under(t, d, key), doc: d}.Mapping()
			if !ok || len(entries) != 1 {
				t.Fatalf("Mapping of %q under %s = %v, %v", key, tag, entries, ok)
			}
			if got, ok := entries[0].Scalar(); got != "1" || !ok {
				t.Errorf("the value of %q under %s = %q, %v; want 1", key, tag, got, ok)
			}
		}
	}
}

// ways are the ways to refer to a value from the key b.
var ways = []string{"a: &x %s\nb: *x\n", "a: &x\n  - 1\nc: &x %s\nb: *x\nd: &x 9\n"}

func TestEntryScalarReadsThroughAnAlias(t *testing.T) {
	for _, s := range scalars {
		// A block ends its own line, and cannot be written in the middle.
		if s.written == "" {
			continue
		}
		for _, way := range append(ways, "b: %s\n", "b: &x %s\n") {
			d := read(t, fmt.Sprintf(way, strings.TrimSuffix(s.written, "\n")))
			e := Entry{Key: "b", Value: under(t, d, "b"), doc: d}
			want := strings.TrimSuffix(s.text, "\n")
			if got, ok := e.Scalar(); strings.TrimSuffix(got, "\n") != want || ok != s.ok {
				t.Errorf("Scalar of %q in %q = %q, %v; want %q, %v", s.written, way, got, ok, want, s.ok)
			}
		}
	}
	d := read(t, "b: *missing\n")
	if got, ok := (Entry{Value: under(t, d, "b"), doc: d}).Scalar(); got != "" || ok {
		t.Errorf("Scalar of an alias to nothing = %q, %v", got, ok)
	}
}

// TestLineIsWhereTheValueIsWritten holds that a value referred to is on the
// line of the reference.
func TestLineIsWhereTheValueIsWritten(t *testing.T) {
	for _, value := range []string{"one", "22", "[a]", "&y one", "*x", "\n  one", "\n\n  - a"} {
		for n := range 4 {
			d := read(t, "a: &x 1\n"+strings.Repeat("# c\n", n)+"b: "+value+"\n")
			want := 2 + n + strings.Count(value, "\n")
			if got := (Entry{Value: under(t, d, "b"), doc: d}).Line(); got != want {
				t.Errorf("Line of %q below %d comments = %d; want %d", value, n, got, want)
			}
		}
	}
}

func TestKeyIsTheNameAloneLowercasedAndTrimmed(t *testing.T) {
	for _, name := range []string{"key", "Key", "KEY", "runs-on", "3.10"} {
		for _, written := range []string{name, "'" + name + "'", "\" " + name + " \""} {
			for _, mark := range []string{"", "&a ", "!!str ", "&a !!str ", "!v &a "} {
				for _, text := range []string{mark + written + ": 1", "? " + mark + written + "\n: 1"} {
					v := read(t, text).body.(*ast.MappingNode).Values[0]
					if got, want := key(v), strings.ToLower(name); got != want {
						t.Errorf("key of %q = %q; want %q", text, got, want)
					}
				}
			}
		}
	}
}

// TestFindIsTheFirstWithTheKey looks for each of three keys in every list of
// up to three entries.
func TestFindIsTheFirstWithTheKey(t *testing.T) {
	keys := []string{"a", "A", ""}
	lists := [][]Entry{nil}
	for n := 0; n < len(lists) && len(lists[n]) < 3; n++ {
		for _, k := range keys {
			next := append(slices.Clone(lists[n]), Entry{Key: k})
			// The document tells one entry from another with the same key.
			next[len(next)-1].doc = &document{}
			lists = append(lists, next)
		}
	}
	for _, entries := range lists {
		for _, k := range append(keys, "b") {
			at := -1
			for i := range entries {
				if at < 0 && entries[i].Key == k {
					at = i
				}
			}
			var want Entry
			if at >= 0 {
				want = entries[at]
			}
			if got, ok := Find(entries, k); got != want || ok != (at >= 0) {
				t.Errorf("Find(%v, %q) = %v, %v; want %v", entries, k, got, ok, want)
			}
		}
	}
}

// TestAnchorForIsTheLastDefinitionAbove writes definitions and references in
// every order.
func TestAnchorForIsTheLastDefinitionAbove(t *testing.T) {
	const lines = 5
	for n := range 1 << lines {
		var text strings.Builder
		var want []string
		last := ""
		for i := range lines {
			if n>>i&1 == 1 {
				last = fmt.Sprintf("v%d", i)
				fmt.Fprintf(&text, "k%d: &x %s\n", i, last)
				want = append(want, "")
			} else {
				fmt.Fprintf(&text, "k%d: *x\n", i)
				want = append(want, last)
			}
			fmt.Fprintf(&text, "o%d: &other %d\n", i, i)
		}
		d := read(t, text.String())
		for i := range lines {
			alias, ok := under(t, d, fmt.Sprintf("k%d", i)).(*ast.AliasNode)
			if !ok {
				continue
			}
			node, ok := d.anchorFor(alias)
			got := ""
			if ok {
				got = node.String()
			}
			if got != want[i] || ok != (want[i] != "") {
				t.Errorf("anchorFor line %d of %q = %q, %v; want %q", i, text.String(), got, ok, want[i])
			}
		}
	}
}

// TestResolveEndsOnTheNodeWithTheValue follows a reference to every kind of
// value.
func TestResolveEndsOnTheNodeWithTheValue(t *testing.T) {
	for _, value := range []string{"one", "22", "[1, 2]", "{c: 1}", "null"} {
		d := read(t, "a: &x "+value+"\nb: *x\nc: "+value+"\nd: *missing\n")
		target := under(t, d, "a").(*ast.AnchorNode).Value
		for key, want := range map[string]ast.Node{"a": target, "b": target, "c": under(t, d, "c"), "d": under(t, d, "d")} {
			if got := d.resolve(under(t, d, key)); got != want {
				t.Errorf("resolve(%s) with %s = %v; want %v", key, value, got, want)
			}
		}
	}
}

// TestResolveEndsInALoop makes a chain of names, each defined as the next,
// that comes round. No document can be written that way, the parser having
// no anchor on an alias, so the definitions are put in by hand.
func TestResolveEndsInALoop(t *testing.T) {
	for size := 1; size < 5; size++ {
		text := "a: 1\n"
		for i := range size {
			text += fmt.Sprintf("k%d: *n%d\n", i, i)
		}
		d := read(t, text)
		for i := range size {
			d.anchors[fmt.Sprintf("n%d", i)] = []anchor{{node: under(t, d, fmt.Sprintf("k%d", (i+1)%size))}}
		}
		for i := range size {
			if got, ok := d.resolve(under(t, d, fmt.Sprintf("k%d", i))).(*ast.AliasNode); !ok {
				t.Errorf("resolve in a loop of %d = %v; want an alias", size, got)
			}
		}
	}
}

func TestSequenceIsTheItemsUnderTheKey(t *testing.T) {
	for _, items := range [][]string{{}, {"a"}, {"a", "22", "a"}} {
		list := "[" + strings.Join(items, ", ") + "]"
		for _, way := range append(ways, "b: %s\n", "b: &x %s\n") {
			d := read(t, fmt.Sprintf(way, list))
			got, ok := Entry{Key: "b", Value: under(t, d, "b"), doc: d}.Sequence()
			var want []string
			for _, item := range items {
				want = append(want, "b="+item)
			}
			if !ok || !slices.Equal(written(got), want) {
				t.Errorf("Sequence of %q in %q = %q, %v; want %q", list, way, written(got), ok, want)
			}
			for _, e := range got {
				if e.doc != d {
					t.Errorf("an item of %q is of another document", list)
				}
			}
		}
	}
	for _, value := range []string{"a", "22", "{a: 1}", "null", "*missing"} {
		d := read(t, "b: "+value)
		if got, ok := (Entry{Value: under(t, d, "b"), doc: d}).Sequence(); got != nil || ok {
			t.Errorf("Sequence of %q = %v, %v; want none", value, got, ok)
		}
	}
}

// templates are mappings for another to merge, and what each brings in. The
// last three merge in turn: a template, itself, and one defined below it.
const templates = `one: &one {a: 1, b: 1}
two: &two {b: 2, c: 2}
empty: &empty {}
list: &list [*list]
word: &word hello
three: &three
  <<: *one
  d: 3
loop: &loop
  <<: *loop
  e: 4
early: &early
  <<: *late
  f: 5
late: &late {g: 6}
`

// source is what may be merged, and the keys it brings in.
type source struct {
	written string
	keys    []string
}

func sources() []source {
	single := []source{
		{"*one", []string{"a=1", "b=1"}}, {"*two", []string{"b=2", "c=2"}}, {"*empty", nil}, {"*list", nil}, {"*word", nil}, {"*missing", nil}, {"hello", nil},
		{"*three", []string{"d=3", "a=1", "b=1"}}, {"*loop", []string{"e=4"}}, {"*early", []string{"f=5"}}, {"{a: 9}", []string{"a=9"}},
	}
	out := single
	for _, x := range single {
		out = append(out, source{"[" + x.written + "]", x.keys})
		for _, y := range single {
			out = append(out, source{"[" + x.written + ", " + y.written + "]", slices.Concat(x.keys, y.keys)})
		}
	}
	return out
}

func TestMergeSourcesReadsEachInOrder(t *testing.T) {
	for _, s := range sources() {
		d := read(t, templates+"b: "+s.written)
		if got := written(d.mergeSources(under(t, d, "b"), map[ast.Node]bool{})); !slices.Equal(got, s.keys) {
			t.Errorf("mergeSources(%s) = %q; want %q", s.written, got, s.keys)
		}
	}
}

// TestMergedReadsNothingInsideItself holds that the mapping merged into is
// held only while its sources are read.
func TestMergedReadsNothingInsideItself(t *testing.T) {
	for _, s := range sources() {
		d := read(t, templates+"b: "+s.written)
		into, other := under(t, d, "one"), under(t, d, "two")
		for _, held := range []bool{false, true} {
			open := map[ast.Node]bool{other: true}
			want := s.keys
			if held {
				open[into], want = true, nil
			}
			before := maps.Clone(open)
			if got := written(d.merged(under(t, d, "b"), open, into)); !slices.Equal(got, want) {
				t.Errorf("merged(%s), held %v = %q; want %q", s.written, held, got, want)
			}
			if !maps.Equal(open, before) {
				t.Errorf("merged(%s) leaves %v open; want %v", s.written, open, before)
			}
		}
	}
}

// checkMapping writes a mapping's own keys above and below each merge, and
// holds that its own come first, and then what the merge brought in that
// nothing before it had.
func checkMapping(t *testing.T, mapping func(d *document, n ast.Node) ([]Entry, bool)) {
	t.Helper()
	for _, s := range sources() {
		for _, above := range [][]string{nil, {"a=own"}, {"z=own", "b=own"}} {
			for _, below := range [][]string{nil, {"C=own"}} {
				text := templates + "b:\n"
				var want []string
				seen := map[string]bool{}
				lines := func(keys []string) {
					for _, k := range keys {
						name, value, _ := strings.Cut(k, "=")
						text += "  " + name + ": " + value + "\n"
						name = strings.ToLower(name)
						want, seen[name] = append(want, name+"="+value), true
					}
				}
				lines(above)
				text += "  <<: " + s.written + "\n"
				lines(below)
				for _, k := range s.keys {
					name, _, _ := strings.Cut(k, "=")
					if !seen[name] {
						want, seen[name] = append(want, k), true
					}
				}
				d := read(t, text)
				if got, ok := mapping(d, under(t, d, "b")); !ok || !slices.Equal(written(got), want) {
					t.Errorf("%q is %q, %v; want %q", text, written(got), ok, want)
				}
			}
		}
	}
	for _, way := range append(ways, "b: %s\n", "b: &x %s\n") {
		for value, want := range map[string][]string{"{}": {}, "{p: 1, Q: 2}": {"p=1", "q=2"}, "a": nil, "22": nil, "[a]": nil, "null": nil} {
			d := read(t, fmt.Sprintf(way, value))
			if got, ok := mapping(d, under(t, d, "b")); ok != (want != nil) || !slices.Equal(written(got), want) {
				t.Errorf("%s in %q is %q, %v; want %q", value, way, written(got), ok, want)
			}
		}
	}
}

func TestDocumentMappingPutsItsOwnKeysFirst(t *testing.T) {
	checkMapping(t, func(d *document, n ast.Node) ([]Entry, bool) { return d.mapping(n, map[ast.Node]bool{}) })
}

func TestEntryMappingPutsItsOwnKeysFirst(t *testing.T) {
	checkMapping(t, func(d *document, n ast.Node) ([]Entry, bool) { return Entry{Value: n, doc: d}.Mapping() })
}

// TestRootsAreTheMappingsAtTheTop puts every three documents in a file.
func TestRootsAreTheMappingsAtTheTop(t *testing.T) {
	docs := map[string][]string{"a: 1\nB: 2\n": {"a=1", "b=2"}, "{}": {}, "- a\n": nil, "hello": nil}
	for x := range docs {
		for y := range docs {
			for z := range docs {
				var f File
				var want [][]string
				for _, text := range []string{x, y, z} {
					f.docs = append(f.docs, *read(t, text))
					if docs[text] != nil {
						want = append(want, docs[text])
					}
				}
				var got [][]string
				for _, root := range f.Roots() {
					got = append(got, written(root))
				}
				if !slices.EqualFunc(got, want, slices.Equal) {
					t.Errorf("Roots of %q, %q and %q = %q; want %q", x, y, z, got, want)
				}
			}
		}
	}
}

// parts are lines of a document, and the anchors each defines, as the name
// and the value.
var parts = []struct {
	text    string
	anchors []string
}{
	{"%s: one\n", nil}, {"%s: &x one\n", []string{"x=one"}}, {"%s: {p: &y two, q: [&x three]}\n", []string{"y=two", "x=three"}},
	{"%s: &x\n  p: &x inner\n", []string{"x=:", "x=inner"}}, {"%s: *x\n", nil},
	{"%s: !mine {p: &z four}\n", []string{"z=four"}},
}

// TestParseGathersTheAnchorsOfEachDocument writes every three lines in one
// document and in one each, and holds that a name keeps its definitions in
// the order they are written, and in its own document.
func TestParseGathersTheAnchorsOfEachDocument(t *testing.T) {
	for n := range len(parts) * len(parts) * len(parts) {
		for _, between := range []string{"", "---\n"} {
			var text strings.Builder
			want := []map[string][]string{{}}
			for i, k := range []int{n % len(parts), n / len(parts) % len(parts), n / len(parts) / len(parts)} {
				if i > 0 && between != "" {
					text.WriteString(between)
					want = append(want, map[string][]string{})
				}
				fmt.Fprintf(&text, parts[k].text, fmt.Sprintf("k%d", i))
				for _, a := range parts[k].anchors {
					name, value, _ := strings.Cut(a, "=")
					last := want[len(want)-1]
					last[name] = append(last[name], value)
				}
			}
			f, skipped := Parse([]byte(text.String()))
			if skipped != "" || len(f.docs) != len(want) {
				t.Errorf("Parse(%q) = %d documents, %q; want %d", text.String(), len(f.docs), skipped, len(want))
				continue
			}
			for i, doc := range f.docs {
				got := map[string][]string{}
				for name, defs := range doc.anchors {
					for _, def := range defs {
						got[name] = append(got[name], def.node.GetToken().Value)
					}
				}
				if !maps.EqualFunc(got, want[i], slices.Equal) {
					t.Errorf("document %d of %q defines %q; want %q", i, text.String(), got, want[i])
				}
			}
		}
	}
}

// TestParseSetsAsideOnlyWhatIsNotYAML holds that a file with nothing in it
// is read, and that one line that is not YAML sets the whole of a file
// aside.
func TestParseSetsAsideOnlyWhatIsNotYAML(t *testing.T) {
	for _, before := range []string{"", "# only a comment\n", "a: 1\n", "a: 1\n---\nb: 2\n"} {
		for broken, want := range map[string]string{"": "", "\tthis: is: not: yaml\n  - [\n": decl.NotYAML, "c: [1\n": decl.NotYAML} {
			f, skipped := Parse([]byte(before + broken))
			docs := strings.Count(before, ": ")
			if want != "" {
				docs = 0
			}
			if skipped != want || f == nil || (docs == 0) != (len(f.docs) == 0) {
				t.Errorf("Parse(%q) = %v, %q; want %d documents and %q", before+broken, f, skipped, docs, want)
			}
		}
	}
}

// TestAnchorsInAreAllOfTheTree writes every three lines under one another and
// one inside the other, and holds that the anchors are the ones the parser's
// own walk of the tree meets, each name's in the order they are written.
func TestAnchorsInAreAllOfTheTree(t *testing.T) {
	for _, a := range parts {
		for _, b := range parts {
			for _, c := range parts {
				lines := fmt.Sprintf(a.text, "k0") + fmt.Sprintf(b.text, "k1") + fmt.Sprintf(c.text, "k2")
				indented := "  " + strings.ReplaceAll(strings.TrimSuffix(lines, "\n"), "\n", "\n  ") + "\n"
				for _, text := range []string{lines, "top: &top\n" + indented, "list:\n- one\n-\n" + indented} {
					d := read(t, text)
					got := anchorsIn(d.body)
					if !maps.EqualFunc(got, d.anchors, slices.Equal) {
						t.Errorf("anchorsIn(%q) = %v; want %v", text, got, d.anchors)
					}
					for name, defs := range got {
						if !slices.IsSortedFunc(defs, func(a, b anchor) int { return a.at - b.at }) {
							t.Errorf("%q of %q is out of order", name, text)
						}
					}
				}
			}
		}
	}
}
