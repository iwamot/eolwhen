package xmlfile

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

// encodings write text in the bytes of an encoding, for the letters it has.
var encodings = map[string]func(string) string{
	"UTF-8": func(s string) string { return s },
	"ISO-8859-1": func(s string) string {
		var b strings.Builder
		for _, r := range s {
			b.WriteByte(byte(r))
		}
		return b.String()
	},
}

// TestUTF8IsTheTextWithoutItsMark writes the same text in each encoding.
func TestUTF8IsTheTextWithoutItsMark(t *testing.T) {
	for _, text := range []string{"", "a", "<a>é</a>", "ÿ\u00a0\r\nz", "\n\n"} {
		for name, encode := range encodings {
			if got := string(UTF8([]byte(encode(text)))); got != text {
				t.Errorf("UTF8(%q in %s) = %q", text, name, got)
			}
		}
		if got := string(UTF8([]byte("\xef\xbb\xbf" + text))); got != text {
			t.Errorf("UTF8 of %q after a byte order mark = %q", text, got)
		}
	}
}

// TestNewDecoderReadsWhateverEncodingIsDeclared holds that the words of a
// document come out the same whatever it says they are encoded in.
func TestNewDecoderReadsWhateverEncodingIsDeclared(t *testing.T) {
	for _, encoding := range []string{"UTF-8", "utf-8", "ISO-8859-1", "us-ascii", "windows-1252", "Shift_JIS", "x-none"} {
		dec := NewDecoder([]byte("<?xml version=\"1.0\" encoding=\"" + encoding + "\"?>\n<a>é<b>1</b></a>"))
		var words strings.Builder
		for {
			token, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", encoding, err)
			}
			if c, ok := token.(xml.CharData); ok {
				words.Write(c)
			}
		}
		if got := strings.TrimSpace(words.String()); got != "é1" {
			t.Errorf("%s: read %q", encoding, got)
		}
	}
}
