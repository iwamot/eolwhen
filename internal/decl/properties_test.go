package decl

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// The names and lines are ones text and numbers disagree on: line 8 comes
// before line 62 and sorts after it, and a file name may hold a colon or
// digits of its own.
var (
	files = []string{".nvmrc", "Dockerfile", "a", "a/b", "a:3", "compose.yml", "go.mod"}
	lines = []int{0, 1, 2, 3, 8, 10, 62, 100}
)

func sources() []Source {
	var out []Source
	for _, f := range files {
		for _, l := range lines {
			out = append(out, Source{File: f, Line: l})
		}
	}
	return out
}

// TestASourceReadsBack holds that a place says its file and its line, and
// that a file whose whole content is the declaration says the file alone.
func TestASourceReadsBack(t *testing.T) {
	for _, s := range sources() {
		file, line := s.String(), 0
		if s.Line > 0 {
			at := strings.LastIndex(file, ":")
			if at < 0 {
				t.Errorf("%+v is %q; want a line in it", s, file)
				continue
			}
			n, err := strconv.Atoi(file[at+1:])
			if err != nil {
				t.Errorf("%+v is %q: %v", s, s, err)
			}
			file, line = file[:at], n
		}
		if (Source{File: file, Line: line}) != s {
			t.Errorf("%+v is %q", s, s)
		}
	}
}

// TestSourcesCompareAsPathsThenNumbers spells each place so that its text
// sorts the way the place should.
func TestSourcesCompareAsPathsThenNumbers(t *testing.T) {
	key := func(s Source) string { return fmt.Sprintf("%s\x00%09d", s.File, s.Line) }
	for _, a := range sources() {
		for _, b := range sources() {
			if got, want := a.Compare(b), cmp.Compare(key(a), key(b)); got != want {
				t.Errorf("%v.Compare(%v) = %d; want %d", a, b, got, want)
			}
		}
	}
}

// checkWhat holds that the software and the text are both said, a space
// apart, and that one the line did not have leaves no space behind.
func checkWhat(t *testing.T, what func(product, text string) string) {
	t.Helper()
	for _, product := range []string{"", "python", "jq", "laravel/framework"} {
		for _, text := range []string{"", "3.7", "latest", "ubuntu-latest", ">= 6.0, < 7"} {
			if got, want := what(product, text), strings.TrimSpace(product+" "+text); got != want {
				t.Errorf("%q and %q are %q; want %q", product, text, got, want)
			}
		}
	}
}

func TestWhatSaysOnlyWhatItIsGiven(t *testing.T) { checkWhat(t, what) }

func TestDeclWhatIsTheSoftwareAndItsVersion(t *testing.T) {
	checkWhat(t, func(product, text string) string { return Decl{Product: product, Version: text}.What() })
}

func TestUnreadableWhatIsTheSoftwareAndTheText(t *testing.T) {
	checkWhat(t, func(product, text string) string { return Unreadable{Product: product, Text: text}.What() })
}
