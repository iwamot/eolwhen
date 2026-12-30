// Package xmlfile makes an XML file one the standard decoder reads.
//
// The decoder reads UTF-8 alone, and refuses a file that declares any other
// encoding even where every byte of it is ASCII. Build files written years
// ago declare ISO-8859-1 or windows-1252 as a matter of course, and those are
// the ones most likely to name something out of support.
package xmlfile

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strings"
	"unicode/utf8"
)

// UTF8 is the file as text the decoder reads, without the byte order mark one
// may start with. In a file that is not UTF-8 each byte is taken as the
// character of that number, which is ISO-8859-1. Another encoding that has
// ASCII in it comes out with other letters where it is not ASCII, but the
// names and versions a file is read for are ASCII. Lines stay as they are.
func UTF8(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if utf8.Valid(data) {
		return data
	}
	out := make([]rune, len(data))
	for i, b := range data {
		out[i] = rune(b)
	}
	return []byte(string(out))
}

// Token is a token of a document, and the line it ends on, counted from 1.
type Token struct {
	xml.Token
	Line int
}

// Tokens are those of a whole document, each start tag with its end tag
// further on. ok is false for a file that is not one. entities are the
// characters a file may write by name beside the ones XML itself has.
//
// The text is read as UTF8 leaves it, whatever encoding it declares.
func Tokens(data []byte, entities map[string]string) (ts []Token, ok bool) {
	text := UTF8(data)
	dec := xml.NewDecoder(bytes.NewReader(text))
	dec.CharsetReader = asItIs
	dec.Entity = entities
	line, counted := 1, int64(0)
	for {
		t, err := dec.Token()
		if err == end {
			return ts, true
		}
		if err != nil {
			return nil, false
		}
		at := dec.InputOffset()
		line += bytes.Count(text[counted:at], []byte("\n"))
		counted = at
		ts = append(ts, Token{xml.CopyToken(t), line})
	}
}

// Text is the character data of the element whose start tag is in front of
// from, and where the tokens after its end tag begin. Markup inside it — a
// comment, an element — is passed over: a version is the text, and an
// element carrying anything else carries no more of one for it.
func Text(ts []Token, from int) (text string, next int) {
	var b strings.Builder
	inside := 0
	for i := max(from, 0); i < len(ts); i++ {
		switch t := ts[i].Token.(type) {
		case xml.CharData:
			if inside == 0 {
				b.Write(t)
			}
		case xml.StartElement:
			inside++
		case xml.EndElement:
			if inside == 0 {
				return strings.TrimSpace(b.String()), i + 1
			}
			inside--
		}
	}
	return strings.TrimSpace(b.String()), len(ts)
}

// Expand is a text with each reference that has a value standing for it, and
// each that has none as it is written. The name of a reference is the group of
// the pattern it is found by, looked up in lower case where anyCase says that
// it means the same in any.
//
// ok is false for a text that comes to more than longest characters and more
// than it is written with. Properties that each name the one before them twice
// double every time, and no version is behind what they come to.
func Expand(text string, reference *regexp.Regexp, values map[string]string, anyCase bool) (out string, ok bool) {
	limit := max(longest, len(text))
	var b strings.Builder
	from := 0
	for _, at := range reference.FindAllStringSubmatchIndex(text, -1) {
		name := text[at[2]:at[3]]
		if anyCase {
			name = strings.ToLower(name)
		}
		v, known := values[name]
		if !known {
			v = text[at[0]:at[1]]
		}
		b.WriteString(text[from:at[0]])
		b.WriteString(v)
		from = at[1]
		if b.Len() > limit {
			return "", false
		}
	}
	b.WriteString(text[from:])
	if b.Len() > limit {
		return "", false
	}
	return b.String(), true
}

// longest is how much a text may grow to when its references give way to
// their values. No version, name of an artifact or list of target frameworks
// comes near it.
const longest = 4096
