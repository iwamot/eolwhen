// Package yamlfile reads the mappings of a YAML document.
//
// Both the files this tool reads as YAML — workflows and Compose files —
// want the same thing: the mappings in the tree, with the line each value
// was written on, and with anchors, aliases and merge keys resolved so that
// a version written once and referred to elsewhere is still read. Keeping
// that in one place also keeps the parser's own types out of the extractors.
package yamlfile

import (
	"slices"
	"strings"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"github.com/iwamot/eolwhen/internal/decl"
)

// Kind is what an entry holds.
type Kind int

// An entry that holds nothing is a null, a boolean, or an alias of what is
// not above it. None of them is a version or a name.
const (
	Nothing Kind = iota
	Text
	Mapping
	List
)

// Entry is one key and value of a mapping, or one item of a list, which has
// no key. A Text has its Text, and a Mapping and a List what they hold Under
// them, in the order written.
//
// Line is the line the value was written on. For a value written as an
// alias, that is the line the alias was written on, which is where the
// declaration is.
type Entry struct {
	Key   string
	Kind  Kind
	Line  int
	Text  string
	Under []Entry
}

// Parse reads data as the top-level mapping of each document in it, one that
// is no mapping being left out.
//
// skipped is why nothing was read, and empty when the file was read. The
// tool that owns the file reports a broken one better than this one can, and
// a file mid-edit is not a declaration that could not be read. A file that is
// YAML and holds no service and no workflow step yields nothing too, and the
// two are not the same answer.
func Parse(data []byte) (roots [][]Entry, skipped string) {
	parsed, err := parser.ParseBytes(data, 0)
	if err != nil {
		return nil, decl.NotYAML
	}
	for _, doc := range parsed.Docs {
		if root, ok := tree(doc.Body).Mapping(); ok {
			roots = append(roots, root)
		}
	}
	return roots, ""
}

// tree is a document as entries, with its aliases and merge keys resolved. A
// tag says what type a value is of, and the text stays the same.
//
// An alias means the last definition of its name above it. YAML says that one
// added further down does not reach back and change what an earlier alias
// meant, and a name defined in one document says nothing about the same name
// in another. An alias inside the definition it names holds nothing, which is
// what keeps a value from holding itself. An anchor counts wherever it sits,
// including under a key that says nothing about what it holds, so that the
// place it is referred from is what gives it meaning.
//
// What an alias stands for is read once and shared, however often it is
// named.
func tree(body ast.Node) Entry {
	anchors := map[string]*Entry{}
	var read func(n ast.Node) Entry
	read = func(n ast.Node) Entry {
		var e Entry
		switch n := n.(type) {
		case *ast.AnchorNode:
			var defined Entry
			anchors[tokenOf(n.Name).Value] = &defined
			defined = read(n.Value)
			e = defined
		case *ast.TagNode:
			e = read(n.Value)
		case *ast.AliasNode:
			if defined, ok := anchors[tokenOf(n.Value).Value]; ok {
				e = *defined
			}
		case *ast.MappingNode:
			var own, merged []Entry
			for _, v := range n.Values {
				if v == nil {
					continue
				}
				under := read(v.Value)
				if v.Key != nil && v.Key.IsMergeKey() {
					merged = append(merged, sources(under)...)
					continue
				}
				under.Key = key(v)
				own = append(own, under)
			}
			e = Entry{Kind: Mapping, Under: withMerged(own, merged)}
		case *ast.SequenceNode:
			e = Entry{Kind: List}
			for _, item := range n.Values {
				e.Under = append(e.Under, read(item))
			}
		default:
			e = scalar(n)
		}
		e.Line = lineOf(n)
		return e
	}
	return read(body)
}

// scalar is the text of a value that has one.
//
// A version is often written without quotes — node-version: 22, go-version:
// 1.22 — and the parser then calls it a number. What it holds is still the
// text somebody typed, so that text is what comes back: reading 3.10 as a
// number would make it 3.1, which is a different Python that went out of
// support in 2012.
func scalar(n ast.Node) Entry {
	switch n := n.(type) {
	case *ast.StringNode:
		return Entry{Kind: Text, Text: n.Value}
	case *ast.LiteralNode:
		if n.Value == nil {
			return Entry{Kind: Text}
		}
		return Entry{Kind: Text, Text: n.Value.Value}
	case *ast.IntegerNode, *ast.FloatNode:
		return Entry{Kind: Text, Text: tokenOf(n).Value}
	}
	return Entry{}
}

// sources is what a `<<` brings in, given what stands behind it: one
// mapping, or a list of them in the order written.
func sources(e Entry) []Entry {
	if e.Kind == Mapping {
		return e.Under
	}
	var out []Entry
	for _, item := range e.Under {
		if item.Kind == Mapping {
			out = append(out, item.Under...)
		}
	}
	return out
}

// withMerged is a mapping with what its merge keys brought in. What the
// mapping says itself wins over that, and among several merges the first to
// name a key is the one that brought it in, which is what YAML means by a
// merge.
func withMerged(own, merged []Entry) []Entry {
	seen := map[string]bool{}
	for _, e := range own {
		seen[e.Key] = true
	}
	var added []Entry
	for _, e := range merged {
		if !seen[e.Key] {
			seen[e.Key] = true
			added = append(added, e)
		}
	}
	return slices.Concat(own, added)
}

// tokenOf is the token a node was made from, or an empty one for a node made
// from none.
func tokenOf(n ast.Node) token.Token {
	if n == nil {
		return token.Token{}
	}
	if t := n.GetToken(); t != nil {
		return *t
	}
	return token.Token{}
}

// lineOf is the line a node was written on, or 0 for one that was not.
func lineOf(n ast.Node) int {
	if p := tokenOf(n).Position; p != nil {
		return p.Line
	}
	return 0
}

// key is the name a pair is found by. What may stand in front of a name — a
// question mark, an anchor, a tag — is no part of it.
func key(v *ast.MappingValueNode) string {
	if v == nil {
		return ""
	}
	var n ast.Node = v.Key
	for {
		switch k := n.(type) {
		case *ast.MappingKeyNode:
			n = k.Value
		case *ast.AnchorNode:
			n = k.Value
		case *ast.TagNode:
			n = k.Value
		default:
			return strings.ToLower(strings.TrimSpace(tokenOf(n).Value))
		}
	}
}

// Scalar reads the value as a string.
func (e Entry) Scalar() (string, bool) { return e.Text, e.Kind == Text }

// Mapping reads the value as a mapping.
func (e Entry) Mapping() ([]Entry, bool) {
	if e.Kind != Mapping {
		return nil, false
	}
	return e.Under, true
}

// Sequence reads the value as a list.
func (e Entry) Sequence() ([]Entry, bool) {
	if e.Kind != List {
		return nil, false
	}
	return e.Under, true
}

// Find returns the entry with the given key.
func Find(entries []Entry, k string) (Entry, bool) {
	for _, e := range entries {
		if e.Key == k {
			return e, true
		}
	}
	return Entry{}, false
}
