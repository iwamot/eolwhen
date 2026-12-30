package xmlfile

import (
	"encoding/xml"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// How Maven and MSBuild write a reference.
var (
	ofMaven   = regexp.MustCompile(`\$\{([^}]*)\}`)
	ofMSBuild = regexp.MustCompile(`\$\(([^)]*)\)`)
)

// The most a text may grow to, and one more.
var (
	full = strings.Repeat("a", 4096)
	over = strings.Repeat("a", 4097)
)

// The tokens of <a> 1<b>2</b>.<!--3-->0 </a><c>, which ends early.
var early = []Token{
	{xml.StartElement{Name: xml.Name{Local: "a"}}, 1},
	{xml.CharData(" 1"), 1},
	{xml.StartElement{Name: xml.Name{Local: "b"}}, 1},
	{xml.CharData("2"), 1},
	{xml.EndElement{Name: xml.Name{Local: "b"}}, 1},
	{xml.CharData("."), 1},
	{xml.Comment("3"), 1},
	{xml.CharData("0 "), 1},
	{xml.EndElement{Name: xml.Name{Local: "a"}}, 1},
	{xml.StartElement{Name: xml.Name{Local: "c"}}, 1},
	{xml.CharData(" x "), 1},
}

func TestUTF8(t *testing.T) {
	for _, tt := range []struct{ data, want []byte }{
		{[]byte("<a>é</a>\r\n"), []byte("<a>é</a>\r\n")},
		{[]byte("\xef\xbb\xbfé"), []byte("é")},
		{[]byte("\xef\xbb\xbf\xe9"), []byte("é")},
		// The letters of ISO-8859-1.
		{[]byte("a\xe9\xff\n"), []byte("aéÿ\n")},
		{[]byte("\x80"), []byte("\u0080")},
		{nil, nil},
	} {
		if got := UTF8(tt.data); !slices.Equal(got, tt.want) {
			t.Errorf("UTF8(%q) = %q, want %q", tt.data, got, tt.want)
		}
	}
}

func TestTokens(t *testing.T) {
	for _, tt := range []struct {
		data     []byte
		entities map[string]string
		want     []Token
		ok       bool
	}{
		{[]byte("<?xml version=\"1.0\" encoding=\"windows-1252\"?>\n<a\n b='1'>\xe9\n&copy;&amp;</a>"), map[string]string{"copy": "©"}, []Token{
			{xml.ProcInst{Target: "xml", Inst: []byte(`version="1.0" encoding="windows-1252"`)}, 1},
			{xml.CharData("\n"), 2},
			{xml.StartElement{Name: xml.Name{Local: "a"}, Attr: []xml.Attr{{Name: xml.Name{Local: "b"}, Value: "1"}}}, 3},
			{xml.CharData("é\n©&"), 4},
			{xml.EndElement{Name: xml.Name{Local: "a"}}, 4},
		}, true},
		{[]byte("<a xmlns='urn:x'/>"), nil, []Token{
			{xml.StartElement{Name: xml.Name{Space: "urn:x", Local: "a"}, Attr: []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: "urn:x"}}}, 1},
			{xml.EndElement{Name: xml.Name{Space: "urn:x", Local: "a"}}, 1},
		}, true},
		{nil, nil, nil, true},
		{[]byte("<a>&copy;</a>"), nil, nil, false},
		{[]byte("<a>"), nil, nil, false},
		{[]byte("<a></b>"), nil, nil, false},
		{[]byte("</a>"), nil, nil, false},
	} {
		if got, ok := Tokens(tt.data, tt.entities); !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
			t.Errorf("Tokens(%q, %q) = %+v, %v, want %+v, %v", tt.data, tt.entities, got, ok, tt.want, tt.ok)
		}
	}
}

func TestText(t *testing.T) {
	for _, tt := range []struct {
		ts   []Token
		from int
		text string
		next int
	}{
		{early, 1, "1.0", 9},
		{early, 3, "2", 5},
		{early, 10, "x", 11},
		{early, 0, "", 11},
		{early, -1, "", 11},
		{early, 11, "", 11},
		{early, 99, "", 11},
		{nil, 0, "", 0},
	} {
		if text, next := Text(tt.ts, tt.from); text != tt.text || next != tt.next {
			t.Errorf("Text(%+v, %d) = %q, %d, want %q, %d", tt.ts, tt.from, text, next, tt.text, tt.next)
		}
	}
}

func TestExpand(t *testing.T) {
	for _, tt := range []struct {
		text      string
		reference *regexp.Regexp
		values    map[string]string
		anyCase   bool
		want      string
		ok        bool
	}{
		{"a${x}-${y}${x}b", ofMaven, map[string]string{"x": "1", "y": ""}, false, "a1-1b", true},
		{"${x}", ofMaven, nil, false, "${x}", true},
		{"${X}${}", ofMaven, map[string]string{"x": "1"}, false, "${X}${}", true},
		{"$(X);$(x);$(Y)", ofMSBuild, map[string]string{"x": "1", "Y": "2"}, true, "1;1;$(Y)", true},
		// A value is put in as it is.
		{"${x}", ofMaven, map[string]string{"x": "${y}", "y": "1"}, false, "${y}", true},
		// The longest there is to read, and one more.
		{"${x}", ofMaven, map[string]string{"x": full}, false, full, true},
		{"${x}", ofMaven, map[string]string{"x": over}, false, "", false},
		{"${x}a", ofMaven, map[string]string{"x": full}, false, "", false},
		{"${x}${x}${x}", ofMaven, map[string]string{"x": full}, false, "", false},
		// One written out is as long as it is.
		{over, ofMaven, nil, false, over, true},
		{"", ofMaven, nil, false, "", true},
	} {
		if got, ok := Expand(tt.text, tt.reference, tt.values, tt.anyCase); got != tt.want || ok != tt.ok {
			t.Errorf("Expand(%.80q, %v, %.80q, %v) = %.80q, %v, want %.80q, %v", tt.text, tt.reference, tt.values, tt.anyCase, got, ok, tt.want, tt.ok)
		}
	}
}
