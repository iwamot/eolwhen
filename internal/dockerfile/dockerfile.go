// Package dockerfile reads the FROM instructions of a Dockerfile. What an
// image reference names is the image package's answer; this one finds the
// references and keeps track of the stages.
package dockerfile

import (
	"maps"
	"strings"

	"github.com/iwamot/eolwhen/internal/decl"
	"github.com/iwamot/eolwhen/internal/image"
)

// Matches reports whether a file name is a Dockerfile. Both the plain name
// and the variants that hold a second build are read, with the build's name
// after the file's — Dockerfile.dev — or before it — dev.Dockerfile. A
// Containerfile is the same file under another name.
func Matches(name string) bool {
	for _, file := range []string{"Dockerfile", "Containerfile"} {
		if name == file || strings.HasPrefix(name, file+".") {
			return true
		}
	}
	for _, ext := range []string{".Dockerfile", ".dockerfile"} {
		if stem, ok := strings.CutSuffix(name, ext); ok && stem != "" {
			return true
		}
	}
	return false
}

// Extract reads every FROM in the file.
func Extract(file string, data []byte) ([]decl.Decl, []decl.Unreadable) {
	var ds []decl.Decl
	var us []decl.Unreadable
	// A later stage may build on an earlier one by name. Those names are not
	// images, so they are collected as they are declared and skipped when
	// they come back around.
	stages := map[string]bool{}
	// The build arguments a FROM may be written in terms of, which are the
	// ones declared above the first of them.
	args := map[string]string{}
	built := false
	esc := escape(splitLines(data))
	for _, in := range instructions(data) {
		ref, stage, ok := from(in.text)
		if !ok {
			if !built {
				args = withArgs(args, in.text, esc)
			}
			continue
		}
		// An expansion that leaves nothing at all is a reference the file
		// does not have: the argument carrying the whole image is given on
		// the command line. The reference as written says that better than
		// the empty string it works out to, so it is what gets reported.
		if expanded := expand(ref, args, esc); expanded != "" {
			ref = expanded
		}
		built = true
		// A stage named after its own image, as in FROM python AS python,
		// still builds on the image: only the stages above it are known here.
		builds := stages[strings.ToLower(ref)]
		if stage != "" {
			stages[strings.ToLower(stage)] = true
		}
		if builds || image.Skip(ref) {
			continue
		}
		src := decl.Source{File: file, Line: in.line}
		ns, u, ok := image.Read(ref)
		if !ok {
			us = append(us, decl.Unreadable{Source: src, Product: u.Product, Text: u.Text, Reason: u.Reason, Moving: u.Moving})
			continue
		}
		for _, n := range ns {
			ds = append(ds, decl.Decl{Product: n.Product, Version: n.Version, Source: src})
		}
	}
	return ds, us
}

// withArgs is the build arguments with those an ARG instruction declares,
// each with the default it was given. Any other instruction adds none.
//
// An ARG with no default is empty, because empty is what a
// `docker build` with no --build-arg puts there: `FROM ${REGISTRY}python:3.12`
// under a bare `ARG REGISTRY` builds from the official python image, and
// that is the build the file describes. A name no ARG declares is a value
// that only comes from outside, so it is left as it was written and the
// reference says it could not be read. One declared again with no default
// keeps the value it had.
func withArgs(args map[string]string, text string, esc byte) map[string]string {
	fields, _ := words(text, esc)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "ARG") {
		return args
	}
	out := maps.Clone(args)
	for _, field := range fields[1:] {
		name, value, given := strings.Cut(field, "=")
		if _, declared := out[name]; name == "" || declared && !given {
			continue
		}
		// An argument may be written in terms of the ones above it.
		out[name] = expand(value, out, esc)
	}
	return out
}

// words splits an instruction at the spaces that stand outside quotes and
// behind no escape character, and leaves each word as it was written. closed
// is false when a quote is opened and never closed.
func words(text string, esc byte) (out []string, closed bool) {
	var word strings.Builder
	var quote byte
	end := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == esc && quote != '\'' && i+1 < len(text):
			word.WriteByte(c)
			i++
			c = text[i]
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case isSpace(c):
			end()
			continue
		}
		word.WriteByte(c)
	}
	end()
	return out, quote == 0
}

// expand is what a word comes to: the quotes and the escape characters are
// the shell's punctuation rather than part of it, and the build arguments it
// is written in terms of give way to their values. Between single quotes
// everything stands for itself. A reference the file does not answer is left
// as it was, so that what the word could not say still reads as a variable
// rather than as something somebody wrote.
func expand(word string, args map[string]string, esc byte) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(word); i++ {
		c := word[i]
		switch {
		case c == '\'' && !quoted:
			literal, _, closed := strings.Cut(word[i+1:], "'")
			if !closed {
				b.WriteByte(c)
				continue
			}
			b.WriteString(literal)
			i += len(literal) + 1
		case c == '"' && (quoted || strings.Contains(word[i+1:], `"`)):
			quoted = !quoted
		case c == esc && i+1 < len(word) && (!quoted || word[i+1] == '"' || word[i+1] == '$' || word[i+1] == esc):
			i++
			b.WriteByte(word[i])
		case c == '$':
			ref, ok := argRef(word, i)
			if !ok {
				b.WriteByte(c)
				continue
			}
			value, known := ref.value(args, esc)
			if !known {
				value = word[i:ref.end]
			}
			b.WriteString(value)
			i = ref.end - 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// argument is a reference to a build argument: its name, what it asks for
// when the argument is or is not given, and the index just past it.
type argument struct {
	name string
	op   string
	word string
	end  int
}

// argOps are what a ${NAME} may carry behind the name that this reads: the
// word to stand in when there is no value, the word to stand in when there
// is one, and the complaint to stop the build with. The ones that cut a value
// up — ${NAME%.*}, ${NAME/a/b} — are not read.
var argOps = []string{":-", ":+", ":?", "-", "+", "?"}

// argRef reads the reference to a build argument that starts at i, in the
// two spellings a Dockerfile uses: $NAME and ${NAME}, the second with or
// without one of argOps.
func argRef(ref string, i int) (a argument, ok bool) {
	rest := ref[i+1:]
	braced := strings.HasPrefix(rest, "{")
	if braced {
		rest = rest[1:]
	}
	n := 0
	for n < len(rest) && (rest[n] == '_' || isAlnum(rest[n])) {
		n++
	}
	a.name = rest[:n]
	if !argName(a.name) {
		return argument{}, false
	}
	if !braced {
		a.end = i + 1 + n
		return a, true
	}
	length := closing(rest)
	if length < 0 {
		return argument{}, false
	}
	a.end = i + 2 + length + 1
	carried := rest[n:length]
	if carried == "" {
		return a, true
	}
	for _, op := range argOps {
		if word, ok := strings.CutPrefix(carried, op); ok {
			a.op, a.word = op, word
			return a, true
		}
	}
	return argument{}, false
}

// closing is where the brace that ends a ${ is, given what follows the ${,
// and -1 when there is none. A word may hold references of its own.
func closing(s string) int {
	depth := 0
	for i := range len(s) {
		switch {
		case s[i] == '}' && depth == 0:
			return i
		case s[i] == '}':
			depth--
		case strings.HasPrefix(s[i:], "${"):
			depth++
		}
	}
	return -1
}

// value is what the reference comes to, and known is false when the file does
// not say. A name no ARG declares has no value here but the one the reference
// itself falls back on.
//
// Without its colon an operator asks whether the argument was given at all,
// even as nothing. An empty value does not say which of the two it was, so
// there it is not answered.
func (a argument) value(args map[string]string, esc byte) (v string, known bool) {
	v, declared := args[a.name]
	op, colon := strings.CutPrefix(a.op, ":")
	switch {
	case op == "":
		return v, declared
	case declared && v == "" && !colon:
		return "", false
	case op == "-" && v == "":
		return expand(a.word, args, esc), true
	case op == "+" && v != "":
		return expand(a.word, args, esc), true
	case op == "?" && v == "":
		return "", false
	}
	return v, declared
}

// argName reports whether s is spelled the way a build argument is: a letter
// or an underscore, then letters, digits and underscores.
func argName(s string) bool {
	if s == "" || (!isAlpha(s[0]) && s[0] != '_') {
		return false
	}
	for i := range len(s) {
		if !isAlnum(s[i]) && s[i] != '_' {
			return false
		}
	}
	return true
}

func isAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isSpace(c byte) bool {
	return c == ' ' || (c >= '\t' && c <= '\r')
}

func isAlnum(c byte) bool {
	return isAlpha(c) || (c >= '0' && c <= '9')
}

// from picks the image reference and the stage name out of a FROM
// instruction, or reports that the instruction is not one. The --platform
// flag is dropped: it says where the image runs, not which image it is.
func from(text string) (ref, stage string, ok bool) {
	fields := strings.Fields(text)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "FROM") {
		return "", "", false
	}
	fields = fields[1:]
	for len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
		fields = fields[1:]
	}
	if len(fields) == 0 {
		return "", "", false
	}
	ref = fields[0]
	if len(fields) >= 3 && strings.EqualFold(fields[1], "AS") {
		stage = fields[2]
	}
	return ref, stage, true
}
