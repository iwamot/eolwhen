package dockerfile

import (
	"regexp"
	"strings"
)

// instruction is one Dockerfile instruction: the text of every line it
// spans, joined, and the line the first of them sits on. The line reported
// is where the instruction starts, which is where a reader looks for it.
type instruction struct {
	text string
	line int
}

// heredocDirectives are the instructions whose arguments may open a
// heredoc. The body that follows is the file being written or the script
// being run, so a FROM among those lines is a string rather than a base
// image. Only these three take one, and ONBUILD carries one of them.
var heredocDirectives = map[string]bool{"ADD": true, "COPY": true, "RUN": true}

// reHeredoc matches the word that opens a heredoc: an optional file
// descriptor, the <<, an optional dash asking for leading tabs to be
// stripped from the body, and the word that ends it.
var reHeredoc = regexp.MustCompile(`^\d*<<(-?)\s*([^<]*)$`)

// reOpener matches one whose word stands apart from the <<.
var reOpener = regexp.MustCompile(`^\d*<<$`)

// parserDirectives are the names a comment above the first instruction may
// carry. A comment that is not one of them ends the directives, and the
// escape character is whatever it was until then.
var parserDirectives = map[string]bool{"check": true, "escape": true, "syntax": true}

// instructions splits a Dockerfile into the instructions it holds. Two
// things keep an instruction from being a single line of text: it may be
// continued onto the next line with a trailing escape character, and a RUN,
// COPY or ADD may open a heredoc whose body belongs to it rather than
// standing on its own.
func instructions(data []byte) []instruction {
	lines := splitLines(data)
	esc := escape(lines)
	var out []instruction
	for i := 0; i < len(lines); i++ {
		if blank(lines[i]) {
			continue
		}
		start := i
		text, continues := trimEscape(strings.TrimSpace(lines[i]), esc)
		for continues && i+1 < len(lines) {
			i++
			// A comment or an empty line inside a continuation is dropped
			// and the instruction goes on, so neither ends it.
			if blank(lines[i]) {
				continue
			}
			var part string
			// Joined without anything in between: an author who broke a
			// word across two lines wrote the space themselves if they
			// wanted one.
			part, continues = trimEscape(lines[i], esc)
			text += part
		}
		out = append(out, instruction{text: text, line: start + 1})
		i += heredocLines(lines[i+1:], text)
	}
	return out
}

func splitLines(data []byte) []string {
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

// escape is the character that continues a line onto the next. A Dockerfile
// may change it to a backtick with a parser directive at the top, which
// Windows builds do so that paths do not read as escapes.
func escape(lines []string) byte {
	for _, line := range lines {
		name, value, ok := directive(line)
		if !ok {
			break
		}
		if name == "escape" && value == "`" {
			return '`'
		}
	}
	return '\\'
}

// directive splits a parser directive — a # name=value comment above the
// first instruction — into its parts, and reports whether the line is one.
func directive(line string) (name, value string, ok bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "#")
	if !ok {
		return "", "", false
	}
	name, value, ok = strings.Cut(rest, "=")
	if !ok {
		return "", "", false
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if !parserDirectives[name] {
		return "", "", false
	}
	return name, strings.TrimSpace(value), true
}

// blank reports whether a line carries no instruction text: empty, or a
// comment.
func blank(line string) bool {
	line = strings.TrimSpace(line)
	return line == "" || strings.HasPrefix(line, "#")
}

// trimEscape cuts the escape character that continues a line onto the next,
// and reports whether there was one. Two in a row are an escaped escape
// rather than a continuation.
func trimEscape(line string, esc byte) (string, bool) {
	trimmed := strings.TrimRight(line, " \t")
	rest, ok := strings.CutSuffix(trimmed, string(esc))
	if !ok || strings.HasSuffix(rest, string(esc)) {
		return line, false
	}
	return rest, true
}

// heredocLines is how many of the lines below an instruction are the bodies
// of the heredocs it opened, with the lines that end them. A body with no
// terminator runs to the end of the file, which is what the builder makes of
// it too.
func heredocLines(below []string, text string) int {
	if !takesHeredoc(text) {
		return 0
	}
	taken := 0
	for _, h := range heredocs(text) {
		taken += h.lines(below[taken:])
	}
	return taken
}

// takesHeredoc reports whether an instruction may open a heredoc.
func takesHeredoc(text string) bool {
	fields := strings.Fields(text)
	// ONBUILD holds another instruction, heredoc and all.
	if len(fields) > 0 && strings.EqualFold(fields[0], "ONBUILD") {
		fields = fields[1:]
	}
	return len(fields) > 0 && heredocDirectives[strings.ToUpper(fields[0])]
}

// lines is how many of the lines below are the body of the heredoc, with the
// line that ends it.
func (h heredoc) lines(below []string) int {
	for i, line := range below {
		if h.tabs {
			line = strings.TrimLeft(line, "\t")
		}
		if line == h.name {
			return i + 1
		}
	}
	return len(below)
}

// heredoc is one an instruction opens: the word that ends it, and whether
// that word may stand behind tabs.
type heredoc struct {
	name string
	tabs bool
}

// heredocs are those a line opens, in order. One inside quotes is a string,
// and a line whose quotes do not close opens none. The builder reads this
// line with a backslash for its escape character whatever the file's own is.
func heredocs(text string) []heredoc {
	fields, closed := words(text, '\\')
	if !closed {
		return nil
	}
	var out []heredoc
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		if reOpener.MatchString(field) && i+1 < len(fields) {
			i++
			field += " " + fields[i]
		}
		m := reHeredoc.FindStringSubmatch(field)
		if m == nil {
			continue
		}
		// Quotes around the word say the body is not to be expanded; the
		// word that ends it is the same either way.
		if name, _ := expand(m[2], nil, '\\'); name != "" {
			out = append(out, heredoc{name: name, tabs: m[1] == "-"})
		}
	}
	return out
}
