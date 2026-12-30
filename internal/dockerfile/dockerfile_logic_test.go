package dockerfile

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

// The longest text a word may come to, and one more.
var (
	full = strings.Repeat("a", 4096)
	over = strings.Repeat("a", 4097)
)

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		name string
		want bool
	}{
		{"Dockerfile", true},
		{"Containerfile", true},
		{"Dockerfile.dev", true},
		{"Containerfile.dev", true},
		{"dev.Dockerfile", true},
		{"dev.dockerfile", true},
		{"dockerfile", false},
		{"Dockerfile-dev", false},
		{".Dockerfile", false},
		{"MyDockerfile", false},
		{"", false},
	} {
		if got := Matches(tt.name); got != tt.want {
			t.Errorf("Matches(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestExtract(t *testing.T) {
	for _, tt := range []struct {
		file string
		data []byte
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"Dockerfile", []byte(`ARG VERSION=3.8
FROM --platform=$BUILDPLATFORM python:${VERSION}-buster AS build
RUN pip install .
FROM build AS test
FROM node:latest@sha256:92161bd46fb90ae229ff170d73c37f231bb152f52d2264b72b8ac5d00c760f21
FROM scratch
FROM $BASE
`),
			[]decl.Decl{
				{Product: "python", Version: "3.8", Source: decl.Source{File: "Dockerfile", Line: 2}},
				{Version: "buster", Source: decl.Source{File: "Dockerfile", Line: 2}},
			},
			[]decl.Unreadable{
				{Product: "node", Text: "latest", Reason: "names latest, not a version", Moving: true, Source: decl.Source{File: "Dockerfile", Line: 5}},
				{Text: "$BASE", Reason: "takes its image from a variable, so its contents are not known here", Source: decl.Source{File: "Dockerfile", Line: 7}},
			}},
		// Each argument is twice the one above it.
		{"Dockerfile", []byte("ARG A=aaaaaaaaaaaaaaaa\nARG B=$A$A$A$A$A$A$A$A\nARG C=$B$B$B$B$B$B$B$B\nARG D=$C$C$C$C$C$C$C$C\nFROM $D\n"), nil,
			[]decl.Unreadable{{Text: "$D", Reason: "takes its image from a variable, so its contents are not known here", Source: decl.Source{File: "Dockerfile", Line: 5}}}},
		{"Dockerfile", nil, nil, nil},
	} {
		if ds, us := Extract(tt.file, tt.data); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("Extract(%q, %s) = %+v, %+v, want %+v, %+v", tt.file, tt.data, ds, us, tt.ds, tt.us)
		}
	}
}

func TestStages(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want []stage
	}{
		{[]byte("ARG V=3.12\nFROM python:$V AS a\nARG V=3.8\nFROM python:$V\n"), []stage{{"python:3.12", "a", 2}, {"python:3.12", "", 4}}},
		{[]byte("ARG A=1\nARG B=$A.2\nFROM x:$B\n"), []stage{{"x:1.2", "", 3}}},
		{[]byte("# escape=`\nARG V=`$x\nFROM a:$V\n"), []stage{{"a:$x", "", 3}}},
		{[]byte("RUN a\n"), nil},
		{nil, nil},
	} {
		if got := stages(tt.data); !slices.Equal(got, tt.want) {
			t.Errorf("stages(%q) = %+v, want %+v", tt.data, got, tt.want)
		}
	}
}

func TestResolved(t *testing.T) {
	for _, tt := range []struct {
		ref  string
		args map[string]string
		esc  byte
		want string
	}{
		{"python:${V}", map[string]string{"V": "3.8"}, '\\', "python:3.8"},
		{`"python:3.8"`, nil, '\\', "python:3.8"},
		{"python:$V", nil, '\\', "python:$V"},
		{"${IMAGE}", map[string]string{"IMAGE": ""}, '\\', "${IMAGE}"},
		{"$A", map[string]string{"A": full}, '\\', full},
		{"$A", map[string]string{"A": over}, '\\', "$A"},
		{"", nil, '\\', ""},
	} {
		if got := resolved(tt.ref, tt.args, tt.esc); got != tt.want {
			t.Errorf("resolved(%q, %q, %q) = %q, want %q", tt.ref, tt.args, tt.esc, got, tt.want)
		}
	}
}

func TestImages(t *testing.T) {
	for _, tt := range []struct{ ss, want []stage }{
		{[]stage{{"python", "python", 1}, {"PYTHON", "", 2}, {"go", "Build", 3}, {"build", "", 4}, {"later", "", 5}, {"x", "later", 6}},
			[]stage{{"python", "python", 1}, {"go", "Build", 3}, {"later", "", 5}, {"x", "later", 6}}},
		{nil, nil},
	} {
		if got := images(tt.ss); !slices.Equal(got, tt.want) {
			t.Errorf("images(%+v) = %+v, want %+v", tt.ss, got, tt.want)
		}
	}
}

func TestBase(t *testing.T) {
	for _, tt := range []struct {
		file string
		s    stage
		ds   []decl.Decl
		us   []decl.Unreadable
	}{
		{"Dockerfile", stage{"node:20-alpine3.19", "a", 7}, []decl.Decl{{Product: "node", Version: "20", Source: decl.Source{File: "Dockerfile", Line: 7}}, {Product: "alpine", Version: "3.19", Source: decl.Source{File: "Dockerfile", Line: 7}}}, nil},
		{"Dockerfile", stage{"node", "", 7}, nil, []decl.Unreadable{{Product: "node", Reason: "names no tag, so it follows latest", Moving: true, Source: decl.Source{File: "Dockerfile", Line: 7}}}},
		{"Dockerfile", stage{"scratch", "", 7}, nil, nil},
	} {
		if ds, us := base(tt.file, tt.s); !reflect.DeepEqual(ds, tt.ds) || !reflect.DeepEqual(us, tt.us) {
			t.Errorf("base(%q, %+v) = %+v, %+v, want %+v, %+v", tt.file, tt.s, ds, us, tt.ds, tt.us)
		}
	}
}

func TestWithArgs(t *testing.T) {
	for _, tt := range []struct {
		args map[string]string
		text string
		esc  byte
		want map[string]string
	}{
		{map[string]string{"A": "1"}, "ARG B=2", '\\', map[string]string{"A": "1", "B": "2"}},
		{nil, `arg A=1 B="b c" C`, '\\', map[string]string{"A": "1", "B": "b c", "C": ""}},
		{map[string]string{"A": "1"}, "ARG A=2 B=$A", '\\', map[string]string{"A": "2", "B": "2"}},
		{map[string]string{"A": "1"}, "ARG A", '\\', map[string]string{"A": "1"}},
		{map[string]string{"A": "1"}, "ARG A=", '\\', map[string]string{"A": ""}},
		{map[string]string{"A": full}, "ARG B=$A", '\\', map[string]string{"A": full, "B": full}},
		// One that comes to more than is read has no value from there on.
		{map[string]string{"A": full, "B": "1"}, "ARG B=${A}a C=1", '\\', map[string]string{"A": full, "C": "1"}},
		{nil, "ARG =1", '\\', map[string]string{}},
		{nil, "ARG", '\\', map[string]string{}},
		{map[string]string{"A": "1"}, "ENV A=2", '\\', map[string]string{"A": "1"}},
		{map[string]string{"A": "1"}, "", '\\', map[string]string{"A": "1"}},
	} {
		if got := withArgs(tt.args, tt.text, tt.esc); !maps.Equal(got, tt.want) {
			t.Errorf("withArgs(%q, %q, %q) = %q, want %q", tt.args, tt.text, tt.esc, got, tt.want)
		}
	}
}

func TestWords(t *testing.T) {
	for _, tt := range []struct {
		text   string
		esc    byte
		want   []string
		closed bool
	}{
		{"ARG A=1\t B=2 ", '\\', []string{"ARG", "A=1", "B=2"}, true},
		{`A="b c" 'd e'f`, '\\', []string{`A="b c"`, `'d e'f`}, true},
		{`"it's" x`, '\\', []string{`"it's"`, "x"}, true},
		{`a\ b "c\" d"`, '\\', []string{`a\ b`, `"c\" d"`}, true},
		{"a` b", '`', []string{"a` b"}, true},
		{`'a\' b`, '\\', []string{`'a\'`, "b"}, true},
		{`a\`, '\\', []string{`a\`}, true},
		{`a "b c`, '\\', []string{"a", `"b c`}, false},
		{"", '\\', nil, true},
	} {
		if got, closed := words(tt.text, tt.esc); !slices.Equal(got, tt.want) || closed != tt.closed {
			t.Errorf("words(%q, %q) = %q, %v, want %q, %v", tt.text, tt.esc, got, closed, tt.want, tt.closed)
		}
	}
}

func TestExpand(t *testing.T) {
	for _, tt := range []struct {
		word string
		args map[string]string
		esc  byte
		want string
		ok   bool
	}{
		{"python:$V-${W}", map[string]string{"V": "3", "W": "slim"}, '\\', "python:3-slim", true},
		{"python:$V", nil, '\\', "python:$V", true},
		{"${V:-3.12}", nil, '\\', "3.12", true},
		{"${V%.*}", map[string]string{"V": "3.12"}, '\\', "${V%.*}", true},
		{"$ $$V", map[string]string{"V": "3"}, '\\', "$ $3", true},
		{`"a $V"'$V'`, map[string]string{"V": "3"}, '\\', "a 3$V", true},
		{`"it's"`, nil, '\\', "it's", true},
		{`it's`, nil, '\\', "it's", true},
		{`a"b`, nil, '\\', `a"b`, true},
		{`\$V\a`, map[string]string{"V": "3"}, '\\', "$Va", true},
		{`"\$V\a\"\\"`, map[string]string{"V": "3"}, '\\', `$V\a"\`, true},
		{"`$V", map[string]string{"V": "3"}, '`', "$V", true},
		{`a\`, nil, '\\', `a\`, true},
		// The longest there is to read, and one more.
		{"$A$A", map[string]string{"A": strings.Repeat("a", 2048)}, '\\', full, true},
		{"$A$A", map[string]string{"A": strings.Repeat("a", 2049)}, '\\', "", false},
		{"a$A", map[string]string{"A": full}, '\\', "", false},
		// One written out is as long as it is.
		{over, nil, '\\', over, true},
		{"", nil, '\\', "", true},
	} {
		if got, ok := expand(tt.word, tt.args, tt.esc); got != tt.want || ok != tt.ok {
			t.Errorf("expand(%.80q, %.80q, %q) = %.80q, %v, want %.80q, %v", tt.word, tt.args, tt.esc, got, ok, tt.want, tt.ok)
		}
	}
}

func TestArgRef(t *testing.T) {
	for _, tt := range []struct {
		text string
		want argument
		ok   bool
	}{
		{"NAME-x", argument{name: "NAME", length: 4}, true},
		{"_n1.x", argument{name: "_n1", length: 3}, true},
		{"{NAME}x", argument{name: "NAME", length: 6}, true},
		{"{NAME:-a}", argument{name: "NAME", op: ":-", word: "a", length: 9}, true},
		{"{NAME:+a}", argument{name: "NAME", op: ":+", word: "a", length: 9}, true},
		{"{NAME:?a}", argument{name: "NAME", op: ":?", word: "a", length: 9}, true},
		{"{NAME-a}", argument{name: "NAME", op: "-", word: "a", length: 8}, true},
		{"{NAME+a}", argument{name: "NAME", op: "+", word: "a", length: 8}, true},
		{"{NAME?a}", argument{name: "NAME", op: "?", word: "a", length: 8}, true},
		{"{A:-${B:-c}}d", argument{name: "A", op: ":-", word: "${B:-c}", length: 12}, true},
		{"{NAME%.*}", argument{}, false},
		{"{NAME/a/b}", argument{}, false},
		{"{NAME:1}", argument{}, false},
		{"{NAME", argument{}, false},
		{"{}", argument{}, false},
		{"1", argument{}, false},
		{"-", argument{}, false},
		{"", argument{}, false},
	} {
		if got, ok := argRef(tt.text); got != tt.want || ok != tt.ok {
			t.Errorf("argRef(%q) = %+v, %v, want %+v, %v", tt.text, got, ok, tt.want, tt.ok)
		}
	}
}

func TestClosing(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want int
	}{
		{"A}b}", 1}, {"A:-${B}}", 7}, {"A:-${B}", -1}, {"}", 0}, {"{}", 1}, {"A", -1}, {"", -1},
	} {
		if got := closing(tt.s); got != tt.want {
			t.Errorf("closing(%q) = %d, want %d", tt.s, got, tt.want)
		}
	}
}

// The builder documents ${variable:-word} as the word where the variable is
// not set, and ${variable:+word} as the word where it is and otherwise empty.
func TestValue(t *testing.T) {
	for _, tt := range []struct {
		a     argument
		args  map[string]string
		esc   byte
		want  string
		known bool
	}{
		{argument{name: "A"}, map[string]string{"A": "1"}, '\\', "1", true},
		{argument{name: "A"}, map[string]string{"A": ""}, '\\', "", true},
		{argument{name: "A"}, nil, '\\', "", false},
		{argument{name: "A", op: ":-", word: "2"}, map[string]string{"A": "1"}, '\\', "1", true},
		{argument{name: "A", op: ":-", word: "2"}, map[string]string{"A": ""}, '\\', "2", true},
		{argument{name: "A", op: ":-", word: "$B"}, map[string]string{"B": "3"}, '\\', "3", true},
		{argument{name: "A", op: ":-", word: "$B$B"}, map[string]string{"B": full}, '\\', "", false},
		{argument{name: "A", op: "-", word: "2"}, nil, '\\', "2", true},
		{argument{name: "A", op: "-", word: "2"}, map[string]string{"A": "1"}, '\\', "1", true},
		// Whether it was given as nothing or not at all is not known.
		{argument{name: "A", op: "-", word: "2"}, map[string]string{"A": ""}, '\\', "", false},
		{argument{name: "A", op: "+", word: "2"}, map[string]string{"A": ""}, '\\', "", false},
		{argument{name: "A", op: ":+", word: "2"}, map[string]string{"A": "1"}, '\\', "2", true},
		{argument{name: "A", op: ":+", word: "2"}, map[string]string{"A": ""}, '\\', "", true},
		{argument{name: "A", op: ":+", word: "2"}, nil, '\\', "", false},
		{argument{name: "A", op: "+", word: "2"}, map[string]string{"A": "1"}, '\\', "2", true},
		{argument{name: "A", op: ":?", word: "x"}, map[string]string{"A": "1"}, '\\', "1", true},
		{argument{name: "A", op: ":?", word: "x"}, map[string]string{"A": ""}, '\\', "", false},
		{argument{name: "A", op: "?", word: "x"}, nil, '\\', "", false},
	} {
		if got, known := tt.a.value(tt.args, tt.esc); got != tt.want || known != tt.known {
			t.Errorf("%+v.value(%.80q, %q) = %.80q, %v, want %.80q, %v", tt.a, tt.args, tt.esc, got, known, tt.want, tt.known)
		}
	}
}

func TestArgName(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"A", true}, {"_", true}, {"a_1Z", true}, {"1a", false}, {"a-b", false}, {"é", false}, {"", false},
	} {
		if got := argName(tt.s); got != tt.want {
			t.Errorf("argName(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}

func TestIsAlpha(t *testing.T) {
	for _, tt := range []struct {
		c    byte
		want bool
	}{
		{'a', true}, {'z', true}, {'A', true}, {'Z', true}, {'@', false}, {'[', false}, {'`', false}, {'{', false}, {'0', false}, {0, false},
	} {
		if got := isAlpha(tt.c); got != tt.want {
			t.Errorf("isAlpha(%q) = %v, want %v", tt.c, got, tt.want)
		}
	}
}

func TestIsSpace(t *testing.T) {
	for _, tt := range []struct {
		c    byte
		want bool
	}{
		{' ', true}, {'\t', true}, {'\n', true}, {'\r', true}, {8, false}, {14, false}, {'a', false}, {0, false},
	} {
		if got := isSpace(tt.c); got != tt.want {
			t.Errorf("isSpace(%q) = %v, want %v", tt.c, got, tt.want)
		}
	}
}

func TestIsAlnum(t *testing.T) {
	for _, tt := range []struct {
		c    byte
		want bool
	}{
		{'0', true}, {'9', true}, {'a', true}, {'/', false}, {':', false}, {'_', false},
	} {
		if got := isAlnum(tt.c); got != tt.want {
			t.Errorf("isAlnum(%q) = %v, want %v", tt.c, got, tt.want)
		}
	}
}

func TestFrom(t *testing.T) {
	for _, tt := range []struct {
		text, ref, stage string
		ok               bool
	}{
		{"FROM python:3.12", "python:3.12", "", true},
		{"from python:3.12 as build", "python:3.12", "build", true},
		{"FROM --platform=linux/amd64 python AS b", "python", "b", true},
		{"FROM --a --b python", "python", "", true},
		{"FROM python AS", "python", "", true},
		{"FROM python build", "python", "", true},
		{"FROM", "", "", false},
		{"FROM --platform=x", "", "", false},
		{"FROMAGE x", "", "", false},
		{"RUN from x", "", "", false},
		{"", "", "", false},
	} {
		if ref, stage, ok := from(tt.text); ref != tt.ref || stage != tt.stage || ok != tt.ok {
			t.Errorf("from(%q) = %q, %q, %v, want %q, %q, %v", tt.text, ref, stage, ok, tt.ref, tt.stage, tt.ok)
		}
	}
}
