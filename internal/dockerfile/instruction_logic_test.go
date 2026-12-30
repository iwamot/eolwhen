package dockerfile

import (
	"slices"
	"testing"
)

func TestInstructions(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want []instruction
	}{
		{[]byte("# syntax=docker/dockerfile:1\n\nFROM python:3.12\nRUN a\n"), []instruction{{"FROM python:3.12", 3}, {"RUN a", 4}}},
		{[]byte("  FROM python:3.12  \r\nRUN a\r\n"), []instruction{{"FROM python:3.12", 1}, {"RUN a", 2}}},
		// Continued, with a comment and an empty line that do not end it.
		{[]byte("RUN a \\\n# note\n\n  b \\  \n  c\nFROM x\n"), []instruction{{"RUN a   b   c", 1}, {"FROM x", 6}}},
		{[]byte("FROM pyth\\\non:3.12\n"), []instruction{{"FROM python:3.12", 1}}},
		{[]byte("FROM a \\"), []instruction{{"FROM a ", 1}}},
		{[]byte("# escape=`\nRUN a `\nb\nRUN c \\\nFROM x\n"), []instruction{{"RUN a b", 2}, {"RUN c \\", 4}, {"FROM x", 5}}},
		{[]byte("RUN <<EOF\nFROM a\nEOF\nFROM b\n"), []instruction{{"RUN <<EOF", 1}, {"FROM b", 4}}},
		{[]byte("COPY <<A <<B /x/\nFROM a\nA\nFROM b\nB\nFROM c\n"), []instruction{{"COPY <<A <<B /x/", 1}, {"FROM c", 6}}},
		{[]byte("RUN <<EOF\nFROM a\n"), []instruction{{"RUN <<EOF", 1}}},
		{nil, nil},
	} {
		if got := instructions(tt.data); !slices.Equal(got, tt.want) {
			t.Errorf("instructions(%q) = %+v, want %+v", tt.data, got, tt.want)
		}
	}
}

func TestSplitLines(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want []string
	}{
		{[]byte("a\r\nb\nc\r"), []string{"a", "b", "c\r"}},
		{[]byte("a\n"), []string{"a", ""}},
		{nil, []string{""}},
	} {
		if got := splitLines(tt.data); !slices.Equal(got, tt.want) {
			t.Errorf("splitLines(%q) = %q, want %q", tt.data, got, tt.want)
		}
	}
}

func TestEscape(t *testing.T) {
	for _, tt := range []struct {
		lines []string
		want  byte
	}{
		{[]string{"# escape=`", "FROM a"}, '`'},
		{[]string{"# syntax=docker/dockerfile:1", "# Escape = `"}, '`'},
		{[]string{`# escape=\`}, '\\'},
		// A directive comes above everything else.
		{[]string{"", "# escape=`"}, '\\'},
		{[]string{"# note", "# escape=`"}, '\\'},
		{[]string{"# foo=bar", "# escape=`"}, '\\'},
		{[]string{"FROM a", "# escape=`"}, '\\'},
		{[]string{"# escape=x"}, '\\'},
		{nil, '\\'},
	} {
		if got := escape(tt.lines); got != tt.want {
			t.Errorf("escape(%q) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestDirective(t *testing.T) {
	for _, tt := range []struct {
		line, name, value string
		ok                bool
	}{
		{"# escape=`", "escape", "`", true},
		{" #ESCAPE  =  ` ", "escape", "`", true},
		{"# syntax=a=b", "syntax", "a=b", true},
		{"# check=skip=all", "check", "skip=all", true},
		{"# foo=bar", "", "", false},
		{"# escape", "", "", false},
		{"escape=`", "", "", false},
		{"", "", "", false},
	} {
		if name, value, ok := directive(tt.line); name != tt.name || value != tt.value || ok != tt.ok {
			t.Errorf("directive(%q) = %q, %q, %v, want %q, %q, %v", tt.line, name, value, ok, tt.name, tt.value, tt.ok)
		}
	}
}

func TestBlank(t *testing.T) {
	for _, tt := range []struct {
		line string
		want bool
	}{
		{"", true}, {" \t", true}, {"  # a", true}, {"RUN a # b", false},
	} {
		if got := blank(tt.line); got != tt.want {
			t.Errorf("blank(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}

func TestTrimEscape(t *testing.T) {
	for _, tt := range []struct {
		line string
		esc  byte
		want string
		ok   bool
	}{
		{`RUN a \`, '\\', "RUN a ", true},
		{"RUN a \\ \t", '\\', "RUN a ", true},
		{`RUN a \\`, '\\', `RUN a \\`, false},
		{"RUN a `", '`', "RUN a ", true},
		{"RUN a `", '\\', "RUN a `", false},
		{"RUN a ", '\\', "RUN a ", false},
		{`\`, '\\', "", true},
		{"", '\\', "", false},
	} {
		if got, ok := trimEscape(tt.line, tt.esc); got != tt.want || ok != tt.ok {
			t.Errorf("trimEscape(%q, %q) = %q, %v, want %q, %v", tt.line, tt.esc, got, ok, tt.want, tt.ok)
		}
	}
}

func TestHeredocLines(t *testing.T) {
	for _, tt := range []struct {
		below []string
		text  string
		want  int
	}{
		{[]string{"a", "EOF", "b"}, "RUN <<EOF", 2},
		{[]string{"a", "A", "b", "B", "c"}, "COPY <<A <<B /", 4},
		{[]string{"a", "b"}, "RUN <<EOF", 2},
		{[]string{"a"}, "COPY <<A <<B /", 1},
		{[]string{"a", "EOF"}, "RUN echo", 0},
		{[]string{"a", "EOF"}, "ENV X=<<EOF", 0},
		{nil, "RUN <<EOF", 0},
		{nil, "", 0},
	} {
		if got := heredocLines(tt.below, tt.text); got != tt.want {
			t.Errorf("heredocLines(%q, %q) = %d, want %d", tt.below, tt.text, got, tt.want)
		}
	}
}

func TestTakesHeredoc(t *testing.T) {
	for _, tt := range []struct {
		text string
		want bool
	}{
		{"RUN a", true},
		{"copy a b", true},
		{"ADD a b", true},
		{"ONBUILD RUN a", true},
		{"onbuild add a b", true},
		{"ONBUILD", false},
		{"ONBUILD ENV a=b", false},
		{"ENV a=b", false},
		{"FROM a", false},
		{"", false},
	} {
		if got := takesHeredoc(tt.text); got != tt.want {
			t.Errorf("takesHeredoc(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestLines(t *testing.T) {
	for _, tt := range []struct {
		h     heredoc
		below []string
		want  int
	}{
		{heredoc{"EOF", false}, []string{"a", "EOF", "b"}, 2},
		{heredoc{"EOF", false}, []string{"\tEOF", " EOF", "EOF "}, 3},
		{heredoc{"EOF", true}, []string{"\t\tEOF", "b"}, 1},
		{heredoc{"EOF", true}, []string{" EOF"}, 1},
		{heredoc{"EOF", false}, nil, 0},
	} {
		if got := tt.h.lines(tt.below); got != tt.want {
			t.Errorf("%+v.lines(%q) = %d, want %d", tt.h, tt.below, got, tt.want)
		}
	}
}

func TestHeredocs(t *testing.T) {
	for _, tt := range []struct {
		text string
		want []heredoc
	}{
		{"RUN <<EOF", []heredoc{{"EOF", false}}},
		{"RUN <<-EOF", []heredoc{{"EOF", true}}},
		{"RUN 3<<EOF cat", []heredoc{{"EOF", false}}},
		{"RUN << EOF", []heredoc{{"EOF", false}}},
		{`RUN <<"EOF"`, []heredoc{{"EOF", false}}},
		{"RUN <<'E F'", []heredoc{{"E F", false}}},
		{"COPY <<A <<-B /x/", []heredoc{{"A", false}, {"B", true}}},
		{"RUN a<<EOF", nil},
		{`RUN echo "<<EOF"`, nil},
		{"RUN <<<EOF", nil},
		{`RUN "<<EOF`, nil},
		{"RUN <<", nil},
		{"RUN <<''", nil},
		{"", nil},
	} {
		if got := heredocs(tt.text); !slices.Equal(got, tt.want) {
			t.Errorf("heredocs(%q) = %+v, want %+v", tt.text, got, tt.want)
		}
	}
}
