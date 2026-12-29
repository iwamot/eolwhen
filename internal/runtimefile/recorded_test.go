package runtimefile

import (
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
	"github.com/iwamot/eolwhen/internal/span"
)

// TestExtractAgreesWithGo holds a go.mod to the version the go command read
// from it.
func TestExtractAgreesWithGo(t *testing.T) {
	asked := recorded.Load[struct {
		Files []struct{ Text, Go string }
	}](t, "testdata/gomod.json")
	for _, file := range asked.Files {
		ds, us := Extract("go.mod", []byte(file.Text))
		got := ""
		if len(ds) == 1 {
			got = ds[0].Version
		}
		if got != file.Go || len(ds) > 1 || len(us) > 0 {
			t.Errorf("%q: read %+v, %+v; go read %q", file.Text, ds, us, file.Go)
		}
	}
}

// TestExtractAgreesWithTheVersionManagers holds a file to the words its
// version manager took from it: each reads as it does in a file of its own.
//
// nvm and tfenv are held to it both ways. pyenv, nodenv and rbenv take the
// first word they meet, a # included, and nodenv and rbenv stop there, while
// mise reads the same files with comments and more lines than one, so what
// this reads beyond their words is mise's to answer for.
func TestExtractAgreesWithTheVersionManagers(t *testing.T) {
	type reading struct{ product, text string }
	read := func(file, text string) map[reading]bool {
		out := map[reading]bool{}
		ds, us := Extract(file, []byte(text))
		for _, d := range ds {
			out[reading{d.Product, d.Version}] = true
		}
		for _, u := range us {
			out[reading{u.Product, u.Text + ": " + u.Reason}] = true
		}
		return out
	}
	for _, manager := range recorded.Load[[]struct {
		Tool, File string
		Says       map[string][]string
	}](t, "testdata/managers.json") {
		both := manager.File == ".nvmrc" || manager.File == ".terraform-version"
		for text, words := range manager.Says {
			got, want := read(manager.File, text), read(manager.File, strings.Join(words, "\n"))
			for r := range want {
				if !got[r] {
					t.Errorf("%s %q: %s took %q, and %+v was not read", manager.File, text, manager.Tool, words, r)
				}
			}
			if both && len(got) != len(want) {
				t.Errorf("%s %q: read %+v; %s took %q", manager.File, text, got, manager.Tool, words)
			}
		}
	}
}

// TestExtractAgreesWithUvOnRanges holds a range in a .python-version to the
// release lines uv finds a Python of for it. One is read where the lines
// have an end, unless it is written with a pre-release, a comparison of
// text or a comma with nothing after it, which no range is taken from.
func TestExtractAgreesWithUvOnRanges(t *testing.T) {
	asked := recorded.Load[struct {
		Lines  []string
		Ranges []struct{ Text, Lines string }
	}](t, "testdata/uvranges.json")
	for _, r := range asked.Ranges {
		ds, us := Extract(".python-version", []byte(r.Text+"\n"))
		unread := strings.Contains(r.Text, "rc") || strings.Contains(r.Text, "===") || strings.HasSuffix(r.Text, ",") || strings.HasPrefix(r.Text, "!=")
		// ~=3.11 and <4 stop at a version past the newest line there is.
		closed := strings.HasSuffix(r.Lines, "0") || strings.HasPrefix(r.Text, "~=") || strings.HasPrefix(r.Text, "<")
		if closed == unread || !closed {
			if len(ds) != 0 || len(us) != 1 || !us[0].Moving {
				t.Errorf("%q: read %+v, %+v; want a range nothing here settles", r.Text, ds, us)
			}
			continue
		}
		if len(ds) != 1 || len(us) != 0 {
			t.Errorf("%q: read %+v, %+v", r.Text, ds, us)
			continue
		}
		for i, line := range asked.Lines {
			next, _ := span.Next(line)
			if got, want := ds[0].Allows.Meets(line, next), r.Lines[i] == '1'; got != want {
				t.Errorf("%q: takes in %s: %v; uv: %v", r.Text, line, got, want)
			}
		}
	}
}
