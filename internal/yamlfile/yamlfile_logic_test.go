package yamlfile

import (
	"reflect"
	"testing"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"
)

// Documents as the parser has them.
var (
	scalars, _ = parser.ParseBytes([]byte(`text: a b
quoted: "3.10"
single: '3.10'
number: 3.10
integer: 22
tagged: !!str 3.10
yes: true
none: null
missing:
block: |
  3.11
  3.12
folded: >
  a
  b
Upper Case: x
? asked
: y
"q": z
`), 0)
	nested, _ = parser.ParseBytes([]byte(`jobs:
  a:
    - x
    - k: v
    - [1, {m: n}]
    -
`), 0)
	aliased, _ = parser.ParseBytes([]byte(`x-base: &base
  image: &img node:20
  init: true
a: *base
b:
  image: *img
c: &img node:22
d: *img
e: *none
`), 0)
	merging, _ = parser.ParseBytes([]byte(`x: &x {image: a, tty: t}
y: &y {image: b, user: u}
one:
  <<: *x
  image: c
two:
  <<: [*x, *y]
here:
  <<: {k: v}
text:
  <<: x
`), 0)
	itself, _       = parser.ParseBytes([]byte("a: &a\n  b: *a\nc: *a\n"), 0)
	listed, _       = parser.ParseBytes([]byte("- &a [*a, x]\n"), 0)
	mergesItself, _ = parser.ParseBytes([]byte("a: &a\n  <<: *a\n  k: v\n"), 0)
	redefined, _    = parser.ParseBytes([]byte("a: &a\n  b: &a x\n  c: *a\nd: *a\n"), 0)
)

// A token on line 3 that reads 3.10.
var typed = token.New("3.10", " 3.10 ", &token.Position{Line: 3})

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		data    []byte
		want    [][]Entry
		skipped string
	}{
		{[]byte("a: b\n---\n- c\n---\nd:\n  e: 1\n"), [][]Entry{
			{{Key: "a", Kind: Text, Line: 1, Text: "b"}},
			{{Key: "d", Kind: Mapping, Line: 6, Under: []Entry{{Key: "e", Kind: Text, Line: 6, Text: "1"}}}},
		}, ""},
		// A name of one document says nothing in the next.
		{[]byte("a: &x 1\n---\nb: *x\n"), [][]Entry{{{Key: "a", Kind: Text, Line: 1, Text: "1"}}, {{Key: "b", Line: 3}}}, ""},
		{[]byte("a: b\r\nc: d\r\n"), [][]Entry{{{Key: "a", Kind: Text, Line: 1, Text: "b"}, {Key: "c", Kind: Text, Line: 2, Text: "d"}}}, ""},
		{[]byte("- a\n"), nil, ""},
		{[]byte("a\n"), nil, ""},
		{[]byte("# note\n"), nil, ""},
		{nil, nil, ""},
		{[]byte("a: [b\n"), nil, "not YAML"},
		{[]byte("a: b: c\n"), nil, "not YAML"},
		{[]byte("a: b\na: c\n"), nil, "not YAML"},
	} {
		if got, skipped := Parse(tt.data); !reflect.DeepEqual(got, tt.want) || skipped != tt.skipped {
			t.Errorf("Parse(%s) = %+v, %q, want %+v, %q", tt.data, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestTree(t *testing.T) {
	for _, tt := range []struct {
		body ast.Node
		want Entry
	}{
		{scalars.Docs[0].Body, Entry{Kind: Mapping, Line: 1, Under: []Entry{
			{Key: "text", Kind: Text, Line: 1, Text: "a b"},
			{Key: "quoted", Kind: Text, Line: 2, Text: "3.10"},
			{Key: "single", Kind: Text, Line: 3, Text: "3.10"},
			{Key: "number", Kind: Text, Line: 4, Text: "3.10"},
			{Key: "integer", Kind: Text, Line: 5, Text: "22"},
			{Key: "tagged", Kind: Text, Line: 6, Text: "3.10"},
			{Key: "yes", Line: 7},
			{Key: "none", Line: 8},
			{Key: "missing", Line: 9},
			{Key: "block", Kind: Text, Line: 10, Text: "3.11\n3.12\n"},
			{Key: "folded", Kind: Text, Line: 13, Text: "a b\n"},
			{Key: "upper case", Kind: Text, Line: 16, Text: "x"},
			{Key: "asked", Kind: Text, Line: 18, Text: "y"},
			{Key: "q", Kind: Text, Line: 19, Text: "z"},
		}}},
		{nested.Docs[0].Body, Entry{Kind: Mapping, Line: 1, Under: []Entry{
			{Key: "jobs", Kind: Mapping, Line: 2, Under: []Entry{
				{Key: "a", Kind: List, Line: 3, Under: []Entry{
					{Kind: Text, Line: 3, Text: "x"},
					{Kind: Mapping, Line: 4, Under: []Entry{{Key: "k", Kind: Text, Line: 4, Text: "v"}}},
					{Kind: List, Line: 5, Under: []Entry{{Kind: Text, Line: 5, Text: "1"}, {Kind: Mapping, Line: 5, Under: []Entry{{Key: "m", Kind: Text, Line: 5, Text: "n"}}}}},
					{Line: 6},
				}},
			}},
		}}},
		// An alias has the line it is written on, and what it holds the line
		// that was written on. It means the last definition above it.
		{aliased.Docs[0].Body, Entry{Kind: Mapping, Line: 1, Under: []Entry{
			{Key: "x-base", Kind: Mapping, Line: 1, Under: []Entry{{Key: "image", Kind: Text, Line: 2, Text: "node:20"}, {Key: "init", Line: 3}}},
			{Key: "a", Kind: Mapping, Line: 4, Under: []Entry{{Key: "image", Kind: Text, Line: 2, Text: "node:20"}, {Key: "init", Line: 3}}},
			{Key: "b", Kind: Mapping, Line: 6, Under: []Entry{{Key: "image", Kind: Text, Line: 6, Text: "node:20"}}},
			{Key: "c", Kind: Text, Line: 7, Text: "node:22"},
			{Key: "d", Kind: Text, Line: 8, Text: "node:22"},
			{Key: "e", Line: 9},
		}}},
		{merging.Docs[0].Body, Entry{Kind: Mapping, Line: 1, Under: []Entry{
			{Key: "x", Kind: Mapping, Line: 1, Under: []Entry{{Key: "image", Kind: Text, Line: 1, Text: "a"}, {Key: "tty", Kind: Text, Line: 1, Text: "t"}}},
			{Key: "y", Kind: Mapping, Line: 2, Under: []Entry{{Key: "image", Kind: Text, Line: 2, Text: "b"}, {Key: "user", Kind: Text, Line: 2, Text: "u"}}},
			{Key: "one", Kind: Mapping, Line: 4, Under: []Entry{{Key: "image", Kind: Text, Line: 5, Text: "c"}, {Key: "tty", Kind: Text, Line: 1, Text: "t"}}},
			{Key: "two", Kind: Mapping, Line: 7, Under: []Entry{{Key: "image", Kind: Text, Line: 1, Text: "a"}, {Key: "tty", Kind: Text, Line: 1, Text: "t"}, {Key: "user", Kind: Text, Line: 2, Text: "u"}}},
			{Key: "here", Kind: Mapping, Line: 9, Under: []Entry{{Key: "k", Kind: Text, Line: 9, Text: "v"}}},
			{Key: "text", Kind: Mapping, Line: 11},
		}}},
		// What would hold itself holds nothing there.
		{itself.Docs[0].Body, Entry{Kind: Mapping, Line: 1, Under: []Entry{
			{Key: "a", Kind: Mapping, Line: 1, Under: []Entry{{Key: "b", Line: 2}}},
			{Key: "c", Kind: Mapping, Line: 3, Under: []Entry{{Key: "b", Line: 2}}},
		}}},
		{listed.Docs[0].Body, Entry{Kind: List, Line: 1, Under: []Entry{{Kind: List, Line: 1, Under: []Entry{{Line: 1}, {Kind: Text, Line: 1, Text: "x"}}}}}},
		{mergesItself.Docs[0].Body, Entry{Kind: Mapping, Line: 1, Under: []Entry{{Key: "a", Kind: Mapping, Line: 1, Under: []Entry{{Key: "k", Kind: Text, Line: 3, Text: "v"}}}}}},
		{redefined.Docs[0].Body, Entry{Kind: Mapping, Line: 1, Under: []Entry{
			{Key: "a", Kind: Mapping, Line: 1, Under: []Entry{{Key: "b", Kind: Text, Line: 2, Text: "x"}, {Key: "c", Kind: Text, Line: 3, Text: "x"}}},
			{Key: "d", Kind: Text, Line: 4, Text: "x"},
		}}},
		{&ast.MappingNode{Values: []*ast.MappingValueNode{nil, {Value: &ast.StringNode{Value: "a"}}}}, Entry{Kind: Mapping, Under: []Entry{{Kind: Text, Text: "a"}}}},
		{nil, Entry{}},
	} {
		if got := tree(tt.body); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("tree(%v) =\n%+v, want\n%+v", tt.body, got, tt.want)
		}
	}
}

func TestScalar(t *testing.T) {
	for _, tt := range []struct {
		n    ast.Node
		want Entry
	}{
		{&ast.StringNode{Value: "a"}, Entry{Kind: Text, Text: "a"}},
		{&ast.LiteralNode{Value: &ast.StringNode{Value: "a\n"}}, Entry{Kind: Text, Text: "a\n"}},
		{&ast.LiteralNode{}, Entry{Kind: Text}},
		{&ast.FloatNode{Token: typed, Value: 3.1}, Entry{Kind: Text, Text: "3.10"}},
		{&ast.IntegerNode{Token: token.New("0o17", "0o17", nil), Value: 15}, Entry{Kind: Text, Text: "0o17"}},
		{&ast.BoolNode{Value: true}, Entry{}},
		{&ast.NullNode{}, Entry{}},
		{nil, Entry{}},
	} {
		if got := scalar(tt.n); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("scalar(%#v) = %+v, want %+v", tt.n, got, tt.want)
		}
	}
}

func TestSources(t *testing.T) {
	for _, tt := range []struct {
		e    Entry
		want []Entry
	}{
		{Entry{Kind: Mapping, Under: []Entry{{Key: "a"}}}, []Entry{{Key: "a"}}},
		{Entry{Kind: List, Under: []Entry{{Kind: Mapping, Under: []Entry{{Key: "a"}}}, {Kind: Text, Text: "x"}, {Kind: List, Under: []Entry{{Kind: Mapping, Under: []Entry{{Key: "deep"}}}}}, {Kind: Mapping, Under: []Entry{{Key: "a"}, {Key: "b"}}}}}, []Entry{{Key: "a"}, {Key: "a"}, {Key: "b"}}},
		{Entry{Kind: Text, Text: "a"}, nil},
		{Entry{}, nil},
	} {
		if got := sources(tt.e); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("sources(%+v) = %+v, want %+v", tt.e, got, tt.want)
		}
	}
}

func TestWithMerged(t *testing.T) {
	for _, tt := range []struct{ own, merged, want []Entry }{
		{[]Entry{{Key: "a", Line: 1}, {Key: "b", Line: 2}}, []Entry{{Key: "c", Line: 3}, {Key: "a", Line: 4}, {Key: "c", Line: 5}},
			[]Entry{{Key: "a", Line: 1}, {Key: "b", Line: 2}, {Key: "c", Line: 3}}},
		{nil, []Entry{{Key: "a"}}, []Entry{{Key: "a"}}},
		{[]Entry{{Key: "a"}}, nil, []Entry{{Key: "a"}}},
		{nil, nil, nil},
	} {
		if got := withMerged(tt.own, tt.merged); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("withMerged(%+v, %+v) = %+v, want %+v", tt.own, tt.merged, got, tt.want)
		}
	}
}

func TestTokenOf(t *testing.T) {
	for _, tt := range []struct {
		n    ast.Node
		want token.Token
	}{
		{&ast.StringNode{Token: typed}, *typed},
		{&ast.StringNode{}, token.Token{}},
		{nil, token.Token{}},
	} {
		if got := tokenOf(tt.n); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("tokenOf(%#v) = %+v, want %+v", tt.n, got, tt.want)
		}
	}
}

func TestLineOf(t *testing.T) {
	for _, tt := range []struct {
		n    ast.Node
		want int
	}{
		{&ast.StringNode{Token: typed}, 3},
		{&ast.StringNode{Token: token.New("a", "a", nil)}, 0},
		{&ast.StringNode{}, 0},
		{nil, 0},
	} {
		if got := lineOf(tt.n); got != tt.want {
			t.Errorf("lineOf(%#v) = %d, want %d", tt.n, got, tt.want)
		}
	}
}

func TestKey(t *testing.T) {
	for _, tt := range []struct {
		v    *ast.MappingValueNode
		want string
	}{
		{&ast.MappingValueNode{Key: &ast.StringNode{Token: token.New(" Runs-On ", "Runs-On", nil)}}, "runs-on"},
		{&ast.MappingValueNode{Key: &ast.FloatNode{Token: typed}}, "3.10"},
		{&ast.MappingValueNode{Key: &ast.MappingKeyNode{Value: &ast.AnchorNode{Value: &ast.TagNode{Value: &ast.StringNode{Token: token.New("a", "a", nil)}}}}}, "a"},
		{&ast.MappingValueNode{Key: &ast.MappingKeyNode{}}, ""},
		{&ast.MappingValueNode{}, ""},
		{nil, ""},
	} {
		if got := key(tt.v); got != tt.want {
			t.Errorf("key(%#v) = %q, want %q", tt.v, got, tt.want)
		}
	}
}

func TestScalarEntry(t *testing.T) {
	for _, tt := range []struct {
		e    Entry
		want string
		ok   bool
	}{
		{Entry{Kind: Text, Text: "a"}, "a", true},
		{Entry{Kind: Text}, "", true},
		{Entry{Kind: Mapping}, "", false},
		{Entry{Kind: List}, "", false},
		{Entry{}, "", false},
	} {
		if got, ok := tt.e.Scalar(); got != tt.want || ok != tt.ok {
			t.Errorf("%+v.Scalar() = %q, %v, want %q, %v", tt.e, got, ok, tt.want, tt.ok)
		}
	}
}

func TestMapping(t *testing.T) {
	for _, tt := range []struct {
		e    Entry
		want []Entry
		ok   bool
	}{
		{Entry{Kind: Mapping, Under: []Entry{{Key: "a"}}}, []Entry{{Key: "a"}}, true},
		{Entry{Kind: Mapping}, nil, true},
		{Entry{Kind: List, Under: []Entry{{Text: "a"}}}, nil, false},
		{Entry{Kind: Text, Text: "a"}, nil, false},
		{Entry{}, nil, false},
	} {
		if got, ok := tt.e.Mapping(); !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
			t.Errorf("%+v.Mapping() = %+v, %v, want %+v, %v", tt.e, got, ok, tt.want, tt.ok)
		}
	}
}

func TestSequence(t *testing.T) {
	for _, tt := range []struct {
		e    Entry
		want []Entry
		ok   bool
	}{
		{Entry{Kind: List, Under: []Entry{{Text: "a"}}}, []Entry{{Text: "a"}}, true},
		{Entry{Kind: List}, nil, true},
		{Entry{Kind: Mapping, Under: []Entry{{Key: "a"}}}, nil, false},
		{Entry{Kind: Text, Text: "a"}, nil, false},
		{Entry{}, nil, false},
	} {
		if got, ok := tt.e.Sequence(); !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
			t.Errorf("%+v.Sequence() = %+v, %v, want %+v, %v", tt.e, got, ok, tt.want, tt.ok)
		}
	}
}

func TestFind(t *testing.T) {
	for _, tt := range []struct {
		entries []Entry
		k       string
		want    Entry
		ok      bool
	}{
		{[]Entry{{Key: "a", Line: 1}, {Key: "b", Line: 2}, {Key: "b", Line: 3}}, "b", Entry{Key: "b", Line: 2}, true},
		{[]Entry{{Key: "a"}}, "A", Entry{}, false},
		{nil, "a", Entry{}, false},
	} {
		if got, ok := Find(tt.entries, tt.k); !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
			t.Errorf("Find(%+v, %q) = %+v, %v, want %+v, %v", tt.entries, tt.k, got, ok, tt.want, tt.ok)
		}
	}
}
