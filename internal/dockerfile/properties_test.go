package dockerfile

import (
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
		"", "# FROM python:2.7", "RUN echo FROM python:2.7", "COPY --from=python:2.7 /a /b", "FROMAGE python:2.7", "FROM",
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
		if strings.Contains(r.text, "$") {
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

// TestUnquoteTakesOffOnePairOfQuotes puts every pair around every value.
func TestUnquoteTakesOffOnePairOfQuotes(t *testing.T) {
	for _, value := range []string{"", "3.9", "a b", "'x'", "\"x\""} {
		for _, q := range []string{"\"", "'"} {
			if got := unquote(q + value + q); got != value {
				t.Errorf("unquote(%q) = %q; want %q", q+value+q, got, value)
			}
			for _, whole := range []string{q, q + "x", "x" + q, q + "x" + map[string]string{"\"": "'", "'": "\""}[q]} {
				if got := unquote(whole); got != whole {
					t.Errorf("unquote(%q) = %q; want it whole", whole, got)
				}
			}
		}
	}
	if got := unquote("3.9"); got != "3.9" {
		t.Errorf("unquote(%q) = %q; want it whole", "3.9", got)
	}
}

// argument is a reference to a build argument, and the name it gives. One
// with no name is not read.
type argument struct{ text, name string }

var arguments = []argument{
	{"${A}", "A"}, {"$A", "A"}, {"${_b1}", "_b1"}, {"$_b1", "_b1"}, {"${UNSET}", "UNSET"}, {"$UNSET", "UNSET"},
	{"$", ""}, {"${", ""}, {"${A", ""}, {"${}", ""}, {"${9A}", ""}, {"$9A", ""}, {"${A:-3.9}", ""}, {"${A-B}", ""},
}

// TestArgRefReadsTheNameAndWhereItEnds writes each reference between texts
// that are no part of a name.
func TestArgRefReadsTheNameAndWhereItEnds(t *testing.T) {
	for _, before := range []string{"", "python:", "$"} {
		for _, a := range arguments {
			for _, after := range []string{"", "-slim", ".", "/x", "$A"} {
				end := len(before) + len(a.text)
				if a.name == "" {
					end = 0
				}
				ref := before + a.text + after
				if name, got, ok := argRef(ref, len(before)); name != a.name || got != end || ok != (a.name != "") {
					t.Errorf("argRef(%q, %d) = %q, %d, %v; want %q, %d", ref, len(before), name, got, ok, a.name, end)
				}
			}
		}
	}
}

// TestExpandStandsAValueInForEveryName writes two references with text
// around them. One that is not declared, or not a name, stays as it was, and
// a value is not read again.
func TestExpandStandsAValueInForEveryName(t *testing.T) {
	args := map[string]string{"A": "3.9", "_b1": "$A"}
	worth := func(a argument) string {
		if v, ok := args[a.name]; ok {
			return v
		}
		return a.text
	}
	for _, a := range arguments {
		for _, b := range arguments {
			for _, text := range []string{"", "python:", ".", "é"} {
				for _, between := range []string{"-", "/", "."} {
					ref := text + a.text + between + b.text + "/"
					// A brace nothing closes takes in the one that follows.
					if strings.HasPrefix(a.text, "${") && !strings.HasSuffix(a.text, "}") {
						continue
					}
					want := text + worth(a) + between + worth(b) + "/"
					if got := expand(ref, args); got != want {
						t.Errorf("expand(%q) = %q; want %q", ref, got, want)
					}
				}
			}
		}
	}
	for _, empty := range []string{"${N}", "$N"} {
		if got := expand(empty+"/"+empty, map[string]string{"N": ""}); got != "/" {
			t.Errorf("expand of %q given nothing = %q", empty, got)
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

// heredoc is one way to open a heredoc, and the line that ends it.
type heredoc struct {
	text, end string
	tabs      bool
}

var heredocs = []heredoc{
	{"<<EOF", "EOF", false}, {"<<'EOF'", "EOF", false}, {`<<"EOF"`, "EOF", false}, {"3<<EOF", "EOF", false}, {"<<-EOF", "EOF", true}, {"<<-'end'", "end", true},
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
		for _, a := range heredocs {
			for _, b := range append(heredocs, heredoc{}) {
				text := carrier + " cat " + a.text + " > /a " + b.text
				lines := []string{"FROM x", text}
				for _, h := range []heredoc{a, b} {
					if h.end == "" {
						continue
					}
					lines = append(lines, "FROM python:2.7", h.end+" ", " "+h.end, "", "<<"+h.end)
					if h.tabs {
						lines = append(lines, "\t\t"+h.end)
					} else {
						lines = append(lines, "\t"+h.end, h.end)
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
	for _, h := range heredocs {
		for _, broken := range []string{"", "\\\n"} {
			head := "RUN cat " + broken + h.text
			body := head + "\nFROM python:2.7\nRUN \\\n" + h.end + "\nFROM a"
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
		{`Q="a"`, "Q", func(map[string]string) string { return "a" }},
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
				together := withArgs(outer, arg+" "+a.text+" "+b.text)
				apart := withArgs(withArgs(outer, arg+" "+a.text), arg+"  "+b.text)
				if !maps.Equal(together, want) || !maps.Equal(apart, want) {
					t.Errorf("%s %s %s = %q, and apart %q; want %q", arg, a.text, b.text, together, apart, want)
				}
			}
		}
	}
	for _, other := range []string{"", "ARG", "ENV TAG=1", "ARGS TAG=1", "RUN ARG TAG=1"} {
		if got := withArgs(outer, other); !maps.Equal(got, map[string]string{"BASE": "python", "TAG": "3.9"}) {
			t.Errorf("withArgs(%q) = %q; want what was there", other, got)
		}
	}
	if len(outer) != 2 || outer["TAG"] != "3.9" {
		t.Errorf("withArgs changed what it was given to %q", outer)
	}
}
