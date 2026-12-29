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
	"io"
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

// NewDecoder reads what UTF8 returned, whatever encoding it still declares.
func NewDecoder(text []byte) *xml.Decoder {
	dec := xml.NewDecoder(bytes.NewReader(text))
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	return dec
}
