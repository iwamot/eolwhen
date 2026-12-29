package dockerfile

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

// reference is what a FROM names, and what the image package reads in it.
type reference struct {
	text string
	ds   []decl.Decl
	us   []decl.Unreadable
}

var references = []reference{
	{text: "python:3.7", ds: []decl.Decl{{Product: "python", Version: "3.7"}}},
	{text: "python:3.11-bullseye", ds: []decl.Decl{{Product: "python", Version: "3.11"}, {Version: "bullseye"}}},
	{text: "node:20-alpine3.19@sha256:00", ds: []decl.Decl{{Product: "node", Version: "20"}, {Product: "alpine", Version: "3.19"}}},
	{text: "registry.corp:5000/base:1.2", ds: []decl.Decl{{Product: "registry.corp:5000/base", Version: "1.2"}}},
	{text: "python", us: []decl.Unreadable{{Product: "python", Reason: "names no tag, so it follows latest", Moving: true}}},
	{text: "python:${UNSET}", us: []decl.Unreadable{{Product: "python", Text: "${UNSET}", Reason: "takes its version from a variable"}}},
	{text: "scratch"},
	{text: `"python:3.7"`, ds: []decl.Decl{{Product: "python", Version: "3.7"}}},
	{text: "python:'3.7'", ds: []decl.Decl{{Product: "python", Version: "3.7"}}},
	{text: "python:${UNSET:-3.8}", ds: []decl.Decl{{Product: "python", Version: "3.8"}}},
}

// found is what a Dockerfile should come to.
type found struct {
	ds []decl.Decl
	us []decl.Unreadable
}

func (f *found) add(r reference, line int) {
	src := decl.Source{File: "app/Dockerfile", Line: line}
	for _, d := range r.ds {
		d.Source = src
		f.ds = append(f.ds, d)
	}
	for _, u := range r.us {
		u.Source = src
		f.us = append(f.us, u)
	}
}

// check reads the file as it is and with the line ends Windows writes.
func (f *found) check(t *testing.T, body string) {
	t.Helper()
	for _, b := range []string{body, strings.ReplaceAll(body, "\n", "\r\n")} {
		ds, us := Extract("app/Dockerfile", []byte(b))
		if !slices.Equal(ds, f.ds) || !slices.Equal(us, f.us) {
			t.Errorf("Extract(%q) = %+v, %+v; want %+v, %+v", b, ds, us, f.ds, f.us)
		}
	}
}

// TestExtractReadsEveryFrom writes every reference above another one and
// among instructions that are not a FROM.
func TestExtractReadsEveryFrom(t *testing.T) {
	others := []string{
		"", "# FROM python:2.7", "RUN echo FROM python:2.7", "COPY --from=python:2.7 /a /b", `RUN echo "a <<EOF b"`, "FROMAGE python:2.7", "FROM",
		"FROM --platform=linux/amd64", "LABEL note=<<EOF", "RUN echo '<<'", "RUN cat <<", "ENV A=1", "ARG", "ARG =1",
	}
	for i, r := range references {
		for _, from := range []string{"FROM ", "  from\t"} {
			for _, flags := range []string{"", "--platform=$BUILDPLATFORM "} {
				for _, stage := range []string{"", " AS builder"} {
					for _, other := range others {
						next := references[(i+2)%len(references)]
						var want found
						want.add(r, 2)
						want.add(next, 4)
						want.check(t, other+"\n"+from+flags+r.text+stage+"\n"+other+"\nFROM "+next.text)
					}
				}
			}
		}
	}
	for _, a := range others {
		for _, b := range others {
			new(found).check(t, a+"\n"+b+"\n")
		}
	}
}

// TestExtractReadsWithTheArgumentsAboveTheFirstFrom holds that a reference
// is read as what it works out to with the arguments declared above the
// first FROM, and that what the file does not say is left as written.
func TestExtractReadsWithTheArgumentsAboveTheFirstFrom(t *testing.T) {
	for _, r := range references {
		if strings.ContainsAny(r.text, `$"'`) {
			continue
		}
		for i := range len(r.text) {
			var want found
			want.add(r, 3)
			want.add(reference{us: []decl.Unreadable{{Product: "python", Text: "${LATER}", Reason: "takes its version from a variable"}}}, 5)
			want.add(r, 6)
			want.check(t, "ARG REST="+r.text[i:]+"\nARG NONE\nFROM ${NONE}"+r.text[:i]+"${REST}\nARG LATER=3.7\nFROM python:${LATER}\nFROM "+r.text[:i]+"$REST")
		}
	}
	// An argument carrying the whole image, and given none, is said by the
	// reference as it was written.
	for _, use := range []string{"${IMAGE}", "$IMAGE"} {
		var want found
		want.add(reference{us: []decl.Unreadable{{Text: use, Reason: "takes its image from a variable, so its contents are not known here"}}}, 2)
		want.check(t, "ARG IMAGE\nFROM "+use+"\n")
	}
}

// TestFromTakesTheInstructionApart puts one together from its parts, and
// holds that the reference and the stage come back, and that nothing comes
// of an instruction with another word in front or no reference in it.
func TestFromTakesTheInstructionApart(t *testing.T) {
	for word, is := range map[string]bool{"FROM": true, "from": true, "From": true, "FROMAGE": false, "RUN": false, "#FROM": false} {
		for _, flags := range []string{"", "--platform=linux/amd64 ", "--platform=$BUILDPLATFORM  --x=y "} {
			for _, ref := range []string{"python:3.7", "${IMAGE}", "scratch", ""} {
				for after, stage := range map[string]string{"": "", " AS builder": "builder", "  as\tB": "B", " AS": "", " x builder": "", " AS b c": "b"} {
					if ref == "" {
						after, stage = "", ""
					}
					text := word + " " + flags + ref + after
					wantRef, wantStage, want := ref, stage, is && ref != ""
					if !want {
						wantRef, wantStage = "", ""
					}
					if gotRef, gotStage, ok := from(text); gotRef != wantRef || gotStage != wantStage || ok != want {
						t.Errorf("from(%q) = %q, %q, %v; want %q, %q, %v", text, gotRef, gotStage, ok, wantRef, wantStage, want)
					}
				}
			}
		}
	}
}

// TestWordsAreApartWhereASpaceIsNeitherQuotedNorEscaped joins words by every
// space, and holds that each comes back as it was written.
func TestWordsAreApartWhereASpaceIsNeitherQuotedNorEscaped(t *testing.T) {
	for _, esc := range []byte{'\\', '`'} {
		e := string(esc)
		pieces := []string{"a", `"a b"`, "'a b'", "a" + e + " b", `x="a b"'c d'`, `"a` + e + `" b"`, "'a" + e + "'", `""`, "e" + e + e, "a" + e + `"`, `"it's"`}
		for _, a := range pieces {
			for _, b := range pieces {
				for _, c := range pieces {
					for _, space := range []string{" ", "\t", "  \t"} {
						for _, around := range []string{"", " "} {
							text := around + a + space + b + space + c + around
							if got, closed := words(text, esc); !slices.Equal(got, []string{a, b, c}) || !closed {
								t.Errorf("words(%q, %q) = %q, %v", text, esc, got, closed)
							}
						}
					}
				}
			}
			// One that is not closed takes in what follows.
			for _, open := range []string{`"b c`, "'b c", `"b" "c d`} {
				if _, closed := words(a+" "+open, esc); closed {
					t.Errorf("words(%q, %q) closes", a+" "+open, esc)
				}
			}
		}
		if got, closed := words(" \t ", esc); len(got) != 0 || !closed {
			t.Errorf("words of spaces = %q, %v", got, closed)
		}
	}
}

// written is a reference to a build argument, and what it is of. One with
// no name is not read.
type written struct{ text, name, op, word string }

var askings = []written{
	{"${A}", "A", "", ""}, {"$A", "A", "", ""}, {"${_b1}", "_b1", "", ""}, {"$_b1", "_b1", "", ""}, {"${UNSET}", "UNSET", "", ""}, {"$UNSET", "UNSET", "", ""},
	{"${A:-3.9}", "A", ":-", "3.9"}, {"${A-B}", "A", "-", "B"}, {"${A:+x}", "A", ":+", "x"}, {"${A+x}", "A", "+", "x"}, {"${A:?no}", "A", ":?", "no"}, {"${A?}", "A", "?", ""},
	{"${A:-${B:-1}}", "A", ":-", "${B:-1}"}, {"${A:-}", "A", ":-", ""},
	{"$", "", "", ""}, {"${", "", "", ""}, {"${A", "", "", ""}, {"${}", "", "", ""}, {"${9A}", "", "", ""}, {"$9A", "", "", ""}, {"${:-a}", "", "", ""},
	{"${A%.*}", "", "", ""}, {"${A#3}", "", "", ""}, {"${A/3/4}", "", "", ""}, {"${A:x}", "", "", ""}, {"${A:-${B}", "", "", ""},
}

// TestArgRefReadsWhatIsAskedForAndWhereItEnds writes each reference between
// texts that are no part of it.
func TestArgRefReadsWhatIsAskedForAndWhereItEnds(t *testing.T) {
	for _, before := range []string{"", "python:", "$"} {
		for _, r := range askings {
			for _, after := range []string{"", "-slim", ".", "/x", "$A"} {
				want := argument{}
				if r.name != "" {
					want = argument{name: r.name, op: r.op, word: r.word, end: len(before) + len(r.text)}
				}
				ref := before + r.text + after
				if got, ok := argRef(ref, len(before)); got != want || ok != (r.name != "") {
					t.Errorf("argRef(%q, %d) = %+v, %v; want %+v", ref, len(before), got, ok, want)
				}
			}
		}
	}
}

// TestClosingIsTheBraceOfItsOwn writes whole references before the brace.
func TestClosingIsTheBraceOfItsOwn(t *testing.T) {
	inside := []string{"", "A", "A:-b", "${B}", "A:-${B:-${C}}x", "$B", "{"}
	for _, a := range inside {
		for _, b := range inside {
			for _, after := range []string{"", "}", "-x${C}"} {
				if got := closing(a + b + "}" + after); got != len(a+b) {
					t.Errorf("closing(%q) = %d; want %d", a+b+"}"+after, got, len(a+b))
				}
			}
			if got := closing(a + b); got != -1 {
				t.Errorf("closing(%q) = %d; want none", a+b, got)
			}
		}
	}
}

// TestValueIsTheOneTheOperatorAsksFor puts every operator to an argument
// with a value, with an empty one, and with none declared.
func TestValueIsTheOneTheOperatorAsksFor(t *testing.T) {
	args := map[string]string{"SET": "3.9", "EMPTY": "", "W": "w"}
	type answer struct {
		v     string
		known bool
	}
	unknown := answer{}
	for op, want := range map[string]struct{ set, empty, none answer }{
		"":   {answer{"3.9", true}, answer{"", true}, unknown},
		":-": {answer{"3.9", true}, answer{"w", true}, answer{"w", true}},
		"-":  {answer{"3.9", true}, unknown, answer{"w", true}},
		":+": {answer{"w", true}, answer{"", true}, unknown},
		"+":  {answer{"w", true}, unknown, unknown},
		":?": {answer{"3.9", true}, unknown, unknown},
		"?":  {answer{"3.9", true}, unknown, unknown},
	} {
		for _, word := range []string{"w", "$W", `"${W}"`, "${NONE:-w}"} {
			for name, want := range map[string]answer{"SET": want.set, "EMPTY": want.empty, "NONE": want.none} {
				a := argument{name: name, op: op, word: word}
				if v, known := a.value(args, '\\'); (answer{v, known}) != want {
					t.Errorf("value of %+v = %q, %v; want %+v", a, v, known, want)
				}
			}
		}
	}
}

// TestExpandStandsAValueInForEveryReference writes two references with text
// around them, bare and between double quotes. One the file does not answer
// stays as it was, and a value is not read again.
func TestExpandStandsAValueInForEveryReference(t *testing.T) {
	args := map[string]string{"A": "3.9", "_b1": "$A"}
	worth := map[string]string{
		"${A}": "3.9", "$A": "3.9", "${_b1}": "$A", "$_b1": "$A", "${A:-3.9}": "3.9", "${A-B}": "3.9", "${A:+x}": "x", "${A+x}": "x",
		"${A:?no}": "3.9", "${A?}": "3.9", "${A:-${B:-1}}": "3.9", "${A:-}": "3.9",
	}
	for _, a := range askings {
		for _, b := range askings {
			// A brace nothing closes takes in the one that follows.
			if strings.Count(a.text, "{") != strings.Count(a.text, "}") {
				continue
			}
			for _, text := range []string{"", "python:", ".", "é"} {
				for _, between := range []string{"-", "/", "."} {
					ref := text + a.text + between + b.text + "/"
					want := text + cmp.Or(worth[a.text], a.text) + between + cmp.Or(worth[b.text], b.text) + "/"
					for _, q := range []string{"", `"`} {
						if got := expand(q+ref+q, args, '\\'); got != want {
							t.Errorf("expand(%q) = %q; want %q", q+ref+q, got, want)
						}
					}
					if got := expand("'"+ref+"'", args, '\\'); got != ref {
						t.Errorf("expand(%q) = %q; want it whole", "'"+ref+"'", got)
					}
				}
			}
		}
	}
	for _, empty := range []string{"${N}", "$N", "${N:+x}"} {
		if got := expand(empty+"/"+empty, map[string]string{"N": ""}, '\\'); got != "/" {
			t.Errorf("expand of %q given nothing = %q", empty, got)
		}
	}
}

// TestExpandTakesOffQuotesAndEscapes puts together pieces and what each
// comes to.
func TestExpandTakesOffQuotesAndEscapes(t *testing.T) {
	for _, esc := range []byte{'\\', '`'} {
		e := string(esc)
		pieces := map[string]string{
			"3.9": "3.9", `"3.9"`: "3.9", "'3.9'": "3.9", `"a b"`: "a b", `""`: "", "''": "", `"it's"`: "it's", `'"'`: `"`,
			e + "$A": "$A", `"` + e + `$A"`: "$A", e + ".": ".", `"` + e + `."`: e + ".", e + e: e, "'" + e + "'": e, e + `"`: `"`, `"` + e + `""`: `"`,
		}
		for a, wantA := range pieces {
			for b, wantB := range pieces {
				if got := expand(a+b, map[string]string{"A": "x"}, esc); got != wantA+wantB {
					t.Errorf("expand(%q, %q) = %q; want %q", a+b, esc, got, wantA+wantB)
				}
			}
		}
		// A quote nothing closes and an escape before nothing stand for
		// themselves.
		for _, whole := range []string{`"`, "'", `a"b`, "a'b", "a" + e} {
			if got := expand(whole, nil, esc); got != whole {
				t.Errorf("expand(%q, %q) = %q; want it whole", whole, esc, got)
			}
		}
	}
}

const (
	letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	digits  = "0123456789"
)

func TestIsAlphaIsALetterOfASCII(t *testing.T) {
	for b := range 256 {
		if got, want := isAlpha(byte(b)), strings.IndexByte(letters, byte(b)) >= 0; got != want {
			t.Errorf("isAlpha(%q) = %v; want %v", rune(b), got, want)
		}
	}
}

func TestIsSpaceIsTheSpaceOfASCII(t *testing.T) {
	for b := range 256 {
		if got, want := isSpace(byte(b)), strings.IndexByte(" \t\n\v\f\r", byte(b)) >= 0; got != want {
			t.Errorf("isSpace(%q) = %v; want %v", rune(b), got, want)
		}
	}
}

func TestIsAlnumIsALetterOrADigitOfASCII(t *testing.T) {
	for b := range 256 {
		if got, want := isAlnum(byte(b)), strings.IndexByte(letters+digits, byte(b)) >= 0; got != want {
			t.Errorf("isAlnum(%q) = %v; want %v", rune(b), got, want)
		}
	}
}

// TestArgNameStartsWithNoDigit puts every byte first and further on.
func TestArgNameStartsWithNoDigit(t *testing.T) {
	for b := range 256 {
		c := string([]byte{byte(b)})
		for name, allowed := range map[string]string{c: letters + "_", c + "1": letters + "_", "a" + c: letters + digits + "_", "_" + c + "b": letters + digits + "_"} {
			if got, want := argName(name), strings.IndexByte(allowed, byte(b)) >= 0; got != want {
				t.Errorf("argName(%q) = %v; want %v", name, got, want)
			}
		}
	}
	if argName("") {
		t.Error("argName of nothing is true")
	}
}

// tops are lines a Dockerfile may start with, and the escape character they
// leave it with.
var tops = map[string]byte{
	"": '\\', "# syntax=docker/dockerfile:1\n": '\\', "# escape=\\\n": '\\', "# owner=platform\n# escape=`\n": '\\', "\n# escape=`\n": '\\',
	"RUN true\n# escape=`\n": '\\', "# escape=x\n": '\\',
	"# escape=`\n": '`', "#ESCAPE = `\n": '`', "# syntax=docker/dockerfile:1\n# check=skip=all\n# escape=`\n": '`',
}

func TestEscapeIsWhatADirectiveAtTheTopSays(t *testing.T) {
	for top, want := range tops {
		for _, below := range []string{"", "FROM a", "FROM a\n# escape=`"} {
			lines := strings.Split(top+below, "\n")
			if got := escape(lines); got != want {
				t.Errorf("escape(%q) = %q; want %q", lines, got, want)
			}
		}
	}
}

// TestDirectiveIsAKnownNameInAComment joins every name and value.
func TestDirectiveIsAKnownNameInAComment(t *testing.T) {
	for written, name := range map[string]string{
		"syntax": "syntax", "escape": "escape", "check": "check", "Escape": "escape", " escape ": "escape", "owner": "", "": "", "escape x": "",
	} {
		for _, value := range []string{"`", "a=b", ""} {
			for _, hash := range []string{"#", "  # ", ""} {
				for _, equals := range []string{"=", "= ", ""} {
					wantName, wantValue, want := name, value, hash != "" && equals != "" && name != ""
					// The value of a check may hold the only equals there is.
					if equals == "" && strings.Contains(value, "=") {
						continue
					}
					if !want {
						wantName, wantValue = "", ""
					}
					line := hash + written + equals + value + " "
					if gotName, gotValue, ok := directive(line); gotName != wantName || gotValue != wantValue || ok != want {
						t.Errorf("directive(%q) = %q, %q, %v; want %q, %q, %v", line, gotName, gotValue, ok, wantName, wantValue, want)
					}
				}
			}
		}
	}
}

func TestBlankIsNothingOrAComment(t *testing.T) {
	for _, before := range []string{"", " ", "\t "} {
		for text, want := range map[string]bool{"": true, "#": true, "# FROM a": true, "FROM a": false, "a # b": false, "\\": false} {
			for _, after := range []string{"", " ", "\r"} {
				if got := blank(before + text + after); got != want {
					t.Errorf("blank(%q) = %v; want %v", before+text+after, got, want)
				}
			}
		}
	}
}

// TestTrimEscapeTakesOffOneAtTheEnd writes up to three escapes at the end of
// a line: one continues it, and two or more are escaped themselves.
func TestTrimEscapeTakesOffOneAtTheEnd(t *testing.T) {
	for _, esc := range []byte{'\\', '`'} {
		for _, text := range []string{"", "RUN a ", "  b", "a\\b", "a`b"} {
			for n := range 4 {
				for _, after := range []string{"", " ", "\t "} {
					line := text + strings.Repeat(string(esc), n) + after
					want := line
					if n == 1 {
						want = text
					}
					if got, continues := trimEscape(line, esc); got != want || continues != (n == 1) {
						t.Errorf("trimEscape(%q, %q) = %q, %v; want %q", line, esc, got, continues, want)
					}
				}
			}
		}
	}
}

// TestInstructionsJoinAContinuation breaks one at every place it can be,
// with nothing or with a comment and an empty line in the break, under each
// escape character. The text comes back whole, with the line it starts on.
func TestInstructionsJoinAContinuation(t *testing.T) {
	const whole = "RUN echo  one && echo two"
	for above, esc := range tops {
		var first []instruction
		if strings.HasPrefix(above, "RUN") {
			first = []instruction{{text: "RUN true", line: 1}}
		}
		start := strings.Count(above, "\n") + 1
		for i := 1; i < len(whole); i++ {
			for _, trailing := range []string{"", " ", "\t"} {
				for _, within := range []string{"", "\n", "# FROM python:2.7\n", "  # which one\n\n"} {
					text := whole[:i] + string(esc) + trailing + "\n" + within + whole[i:] + "\n\n# x\n"
					want := append(slices.Clone(first), instruction{whole, start}, instruction{"FROM a", start + strings.Count(text, "\n")})
					for _, end := range []string{"\n", "\r\n"} {
						body := strings.ReplaceAll(above+text+"  FROM a", "\n", end)
						if got := instructions([]byte(body)); !slices.Equal(got, want) {
							t.Errorf("instructions(%q) = %+v; want %+v", body, got, want)
						}
					}
				}
			}
		}
	}
}

// opening is one way to open a heredoc, and what it opens.
type opening struct {
	text string
	heredoc
}

var openings = []opening{
	{"<<EOF", heredoc{"EOF", false}}, {"<<'EOF'", heredoc{"EOF", false}}, {`<<"EOF"`, heredoc{"EOF", false}}, {"3<<EOF", heredoc{"EOF", false}},
	{"<<-EOF", heredoc{"EOF", true}}, {"<<-'end'", heredoc{"end", true}}, {"<< EOF", heredoc{"EOF", false}}, {"<<  'EOF'", heredoc{"EOF", false}},
	{`<<"E F"`, heredoc{"E F", false}}, {"<<\\EOF", heredoc{"EOF", false}}, {"<< -EOF", heredoc{"-EOF", false}},
}

// unopened are what looks like a heredoc and opens none.
var unopened = []string{
	`"<<EOF"`, `"a <<EOF b"`, "' <<EOF '", `"it's <<EOF "`, "<", "<<<EOF", "a<<EOF", "<<EOF>/a<<b", "<<-", "<<''", "$((1<<2))", "\\<<EOF", "",
}

// TestHeredocsAreThoseOpenedOutsideQuotes writes two among what opens none.
func TestHeredocsAreThoseOpenedOutsideQuotes(t *testing.T) {
	for _, a := range openings {
		for _, b := range openings {
			for _, not := range unopened {
				text := "RUN cat " + not + " " + a.text + " > /a " + not + "\t" + b.text + " " + not
				if got, want := heredocs(text), []heredoc{a.heredoc, b.heredoc}; !slices.Equal(got, want) {
					t.Errorf("heredocs(%q) = %+v; want %+v", text, got, want)
				}
			}
		}
		for _, open := range []string{`"`, "'"} {
			if got := heredocs("RUN " + a.text + " " + open + "a"); got != nil {
				t.Errorf("heredocs of a line that leaves %q open = %+v", open, got)
			}
		}
	}
	for _, not := range append(unopened, "<<") {
		if got := heredocs("RUN echo " + not); got != nil {
			t.Errorf("heredocs(%q) = %+v; want none", not, got)
		}
	}
}

func TestSplitLinesEndsALineEitherWay(t *testing.T) {
	texts := []string{"", "FROM a", " x ", "a\rb"}
	for _, a := range texts {
		for _, b := range texts {
			for _, first := range []string{"\n", "\r\n"} {
				for _, second := range []string{"\n", "\r\n"} {
					if got, want := splitLines([]byte(a+first+b+second)), []string{a, b, ""}; !slices.Equal(got, want) {
						t.Errorf("splitLines(%q) = %q; want %q", a+first+b+second, got, want)
					}
				}
			}
		}
	}
}

// carriers are the instructions, and whether each takes a heredoc.
var carriers = map[string]bool{
	"RUN": true, "run": true, "COPY": true, "ADD": true, "ONBUILD RUN": true, "onbuild copy": true,
	"LABEL": false, "CMD": false, "ONBUILD LABEL": false, "ONBUILD": false, "": false,
}

// TestSkipHeredocsStopsOnTheLastLineOfThem opens one or two in every way,
// from every instruction, around lines that come close to the end of one.
func TestSkipHeredocsStopsOnTheLastLineOfThem(t *testing.T) {
	for carrier, takes := range carriers {
		for _, a := range openings {
			for _, b := range append(openings, opening{}) {
				text := carrier + " cat " + a.text + " > /a " + b.text
				lines := []string{"FROM x", text}
				for _, h := range []opening{a, b} {
					if h.name == "" {
						continue
					}
					lines = append(lines, "FROM python:2.7", h.name+" ", " "+h.name, "", "<<"+h.name)
					if h.tabs {
						lines = append(lines, "\t\t"+h.name)
					} else {
						lines = append(lines, "\t"+h.name, h.name)
					}
				}
				last := len(lines) - 1
				lines = append(lines, "FROM y", "RUN true")
				for n := 2; n <= len(lines); n++ {
					// One that is not ended takes the rest of the file.
					want := min(last, n-1)
					if !takes {
						want = 1
					}
					if got := skipHeredocs(lines[:n], 1, text); got != want {
						t.Errorf("skipHeredocs(%q, 1) = %d; want %d", lines[:n], got, want)
					}
				}
			}
		}
	}
	for _, text := range []string{"RUN echo '<<'", "RUN cat <<", "RUN cat <<-", "RUN cat <<''", "RUN cat < a", "RUN cat <<<EOF", "RUN true"} {
		if got := skipHeredocs([]string{text, "a", "EOF", "b"}, 0, text); got != 0 {
			t.Errorf("skipHeredocs of %q = %d; want 0", text, got)
		}
	}
}

// TestInstructionsPassOverAHeredoc holds that what a heredoc holds is no
// instruction, and that the next one starts below all of it.
func TestInstructionsPassOverAHeredoc(t *testing.T) {
	for _, h := range openings {
		for _, broken := range []string{"", "\\\n"} {
			head := "RUN cat " + broken + h.text
			body := head + "\nFROM python:2.7\nRUN \\\n" + h.name + "\nFROM a"
			want := []instruction{{"RUN cat " + h.text, 1}, {"FROM a", strings.Count(body, "\n") + 1}}
			if got := instructions([]byte(body)); !slices.Equal(got, want) {
				t.Errorf("instructions(%q) = %+v; want %+v", body, got, want)
			}
		}
	}
}

// TestMatchesTheNameAndWhatIsAroundIt joins every name with what a second
// build's may be written before and after it.
func TestMatchesTheNameAndWhatIsAroundIt(t *testing.T) {
	for _, build := range []string{"dev", "ci", "a.b"} {
		for name, want := range map[string]bool{
			"Dockerfile": true, "Containerfile": true, "dockerfile": false, "containerfile": false, "": false, "DOCKERFILE": false,
			"Dockerfile." + build: true, "Containerfile." + build: true, "dockerfile." + build: false,
			build + ".Dockerfile": true, build + ".dockerfile": true, build + ".Containerfile": false,
			".Dockerfile": false, ".dockerfile": false, "Dockerfile-" + build: false, build + "Dockerfile": false, "Dockerfile" + build: false,
			"docker-compose.yml": false, build: false,
		} {
			if got := Matches(name); got != want {
				t.Errorf("Matches(%q) = %v; want %v", name, got, want)
			}
		}
	}
}

// TestWithArgsAddsWhatAnInstructionDeclares writes every two declarations in
// one ARG and in one each, over an argument that is there already.
func TestWithArgsAddsWhatAnInstructionDeclares(t *testing.T) {
	outer := map[string]string{"BASE": "python", "TAG": "3.9"}
	declarations := []struct {
		text, name string
		value      func(args map[string]string) string
	}{
		{"BARE", "BARE", func(map[string]string) string { return "" }},
		{"TAG=3.12", "TAG", func(map[string]string) string { return "3.12" }},
		{"TAG", "TAG", func(args map[string]string) string { return args["TAG"] }},
		{`Q="a b"`, "Q", func(map[string]string) string { return "a b" }},
		{"RAW='$TAG'", "RAW", func(map[string]string) string { return "$TAG" }},
		{"D=${NONE:-3.8}", "D", func(map[string]string) string { return "3.8" }},
		{"EMPTY=", "EMPTY", func(map[string]string) string { return "" }},
		{"FULL=$BASE:${TAG}", "FULL", func(args map[string]string) string { return args["BASE"] + ":" + args["TAG"] }},
		{"X=$NONE", "X", func(map[string]string) string { return "$NONE" }},
		{"=nameless", "", nil},
	}
	for _, a := range declarations {
		for _, b := range declarations {
			want := maps.Clone(outer)
			// The second is read with what the first declared.
			if a.name != "" {
				want[a.name] = a.value(want)
			}
			if b.name != "" {
				want[b.name] = b.value(want)
			}
			for _, arg := range []string{"ARG", "arg"} {
				together := withArgs(outer, arg+" "+a.text+" "+b.text, '\\')
				apart := withArgs(withArgs(outer, arg+" "+a.text, '\\'), arg+"  "+b.text, '\\')
				if !maps.Equal(together, want) || !maps.Equal(apart, want) {
					t.Errorf("%s %s %s = %q, and apart %q; want %q", arg, a.text, b.text, together, apart, want)
				}
			}
		}
	}
	for _, other := range []string{"", "ARG", "ENV TAG=1", "ARGS TAG=1", "RUN ARG TAG=1"} {
		if got := withArgs(outer, other, '\\'); !maps.Equal(got, map[string]string{"BASE": "python", "TAG": "3.9"}) {
			t.Errorf("withArgs(%q) = %q; want what was there", other, got)
		}
	}
	if len(outer) != 2 || outer["TAG"] != "3.9" {
		t.Errorf("withArgs changed what it was given to %q", outer)
	}
}
