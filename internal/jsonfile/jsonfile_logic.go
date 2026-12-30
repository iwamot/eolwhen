// Package jsonfile reads the members of a JSON manifest, keeping the line
// each one sits on.
//
// A manifest is read as tokens rather than decoded into a map, because a map
// has no line numbers in it and the line is what a reader is sent to. What
// each member means is the caller's to say: this only finds them.
package jsonfile

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/iwamot/eolwhen/internal/decl"
)

// Member is one member of the document: which top-level member it came from,
// the name it was given, the string it holds, and the line it sits on.
//
// In is what a caller tells one kind of member from another. A member read
// out of an object carries that object's name in In and its own key in
// Name; one that is a string of its own carries its own name in both.
//
// A name is the document's, spelled as the document spelled it. What a
// registry makes of the spelling is the caller's to know.
type Member struct {
	In    string
	Name  string
	Value string
	Line  int
}

// Read walks the document once. objects names the top-level members to read
// as a mapping of names to strings, one Member per entry; texts names the
// ones to read as a string of their own, one Member each.
//
// A member that is not the shape its list says leaves the whole document
// unreadable, as one that does not parse does. Reading nothing at all is the
// same answer an unparsable Compose file or mise.toml gets: half a file is
// not half a set of declarations, and the tool that owns it says what is
// wrong with it better than this one can.
//
// skipped is why nothing was read, and empty when the document was read. It
// is what keeps a manifest that is not JSON yet apart from one that is JSON
// and declares nothing, which are the same empty list and not the same
// answer.
func Read(data []byte, objects, texts []string) (members []Member, skipped string) {
	// The decoder stops at what it does not take and never says what it
	// left, so the whole of a file is held to be one document first.
	if !json.Valid(data) {
		return nil, decl.NotJSON
	}
	ts := tokens(data)
	// A document that is whole and is not an object is JSON and is still
	// not a manifest, which is the other way to hold nothing this reads
	// for.
	if !opensObject(ts, 0) {
		return nil, decl.Shape
	}
	for i := 1; i < len(ts); {
		// A JSON object's key is a string by construction, and what is not
		// one is where the object ends.
		name, isKey := ts[i].value.(string)
		if !isKey {
			break
		}
		after := past(ts, i+1)
		var read []Member
		ok := true
		switch {
		case slices.Contains(objects, name):
			read, ok = entries(ts[i:after])
		case slices.Contains(texts, name):
			read, ok = text(ts[i:after])
		}
		if !ok {
			return nil, decl.Shape
		}
		members = append(members, read...)
		i = after
	}
	return members, ""
}

// token is a token of a document and the line it ends on, counted from 1.
type token struct {
	value json.Token
	line  int
}

// tokens are those of a whole document. A number is left as it is written,
// one too large for a float being as good as any other where nothing reads
// it.
func tokens(data []byte) []token {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out []token
	line, counted := 1, int64(0)
	for {
		t, err := dec.Token()
		if err != nil {
			return out
		}
		end := dec.InputOffset()
		line += bytes.Count(data[counted:end], []byte("\n"))
		counted = end
		out = append(out, token{t, line})
	}
}

// opensObject reports whether the token at i is where an object begins.
func opensObject(ts []token, i int) bool {
	return i >= 0 && i < len(ts) && ts[i].value == json.Delim('{')
}

// past is where the value that begins at from has ended: the next token, or
// the one after its closing bracket.
func past(ts []token, from int) int {
	depth := 0
	for i := max(from, 0); i < len(ts); i++ {
		switch ts[i].value {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		if depth <= 0 {
			return i + 1
		}
	}
	return len(ts)
}

// text reads a member that is a string of its own, given its name and its
// value. ok is false when it holds anything else.
func text(ts []token) (out []Member, ok bool) {
	if len(ts) < 2 {
		return nil, false
	}
	name, _ := ts[0].value.(string)
	value, ok := ts[1].value.(string)
	if !ok {
		return nil, false
	}
	return []Member{{In: name, Name: name, Value: value, Line: ts[0].line}}, true
}

// entries reads a member that is a mapping of names to strings, given its
// name and every token of its value. ok is false when it holds anything
// else.
func entries(ts []token) (out []Member, ok bool) {
	if !opensObject(ts, 1) {
		return nil, false
	}
	in, _ := ts[0].value.(string)
	// Between the brackets of the object a name and its value take turns,
	// for as long as each value is one token.
	for i := 2; i+1 < len(ts); i += 2 {
		name, _ := ts[i].value.(string)
		value, isText := ts[i+1].value.(string)
		// A null is what a name with nothing behind it is written as, and
		// reads as the empty string.
		if !isText && ts[i+1].value != nil {
			return nil, false
		}
		// A name is what has to be there to be looked up, and an empty one
		// is not that.
		if name != "" {
			out = append(out, Member{In: in, Name: name, Value: value, Line: ts[i].line})
		}
	}
	return out, true
}
