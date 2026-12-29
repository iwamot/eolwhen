package python

import (
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// names are what may stand in front of a version, with the implementation
// each is.
var names = map[string]string{
	"": "python", "v": "python",
	"python": "python", "python-": "python", "python@": "python", "python-v": "python",
	"cpython": "python", "cpython-": "python", "cpython@": "python",
	"pypy": "pypy", "pypy-": "pypy", "pypy@": "pypy", "pypy-v": "pypy",
	"graalpy": "graalpy", "graalpy-": "graalpy", "graalpy@": "graalpy",
}

// builds are what may stand behind a release line, each a build of it.
var builds = []string{"", "t", "+freethreaded", "-dev", "t-dev", "+freethreaded-dev", "-any-any-any", "+freethreaded-linux-x86_64-gnu", "-macos"}

// TestReadTakesTheNameAndTheBuildOff joins every name, version and build.
func TestReadTakesTheNameAndTheBuildOff(t *testing.T) {
	for name, want := range names {
		for _, v := range []string{"3", "3.13", "3.13.1", "2.7.18"} {
			for _, build := range builds {
				in := name + v + build
				if engine, version, reason := Read(in); engine != want || version != v || reason != "" {
					t.Errorf("Read(%q) = %q, %q, %q; want %q, %q", in, engine, version, reason, want, v)
				}
			}
			// Anything else behind a version is a part of it.
			for _, rest := range []string{".x", "-rc.1", "rc1", "/envs/app", "-7.3.12", "-t", "dev"} {
				in := name + v + rest
				if engine, version, reason := Read(in); engine != want || version != v+rest || reason != "" {
					t.Errorf("Read(%q) = %q, %q, %q; want %q, %q", in, engine, version, reason, want, v+rest)
				}
			}
		}
	}
}

// TestReadLeavesOtherWordsWhole holds that a word with no number where the
// version goes, or behind a name this does not know, is Python's as written.
func TestReadLeavesOtherWordsWhole(t *testing.T) {
	words := []string{"system", "latest", "anaconda3-2021.05", "jython-2.7", "-3.12", "@3.12", "Python-3.12", ">=3.12"}
	for name := range names {
		words = append(words, name, name+"x", name+"-", name+" 3.12")
	}
	for _, word := range words {
		if engine, version, reason := Read(word); engine != "python" || version != word || reason != "" {
			t.Errorf("Read(%q) = %q, %q, %q; want it whole", word, engine, version, reason)
		}
	}
}

// TestReadAgreesWithUv holds a request to the Pythons uv takes it for. A
// request with no name of its own admits every implementation, CPython
// first, and reads as Python. A range names no version, and neither do the
// words a wheel is tagged with.
func TestReadAgreesWithUv(t *testing.T) {
	asked := recorded.Load[struct {
		Requests []struct {
			Word  string
			Means []string
		}
	}](t, "testdata/uv.json")
	for _, request := range asked.Requests {
		engine, version, _ := Read(request.Word)
		if strings.Contains(request.Word, ">=") || !strings.Contains(request.Word, ".") {
			if version != request.Word {
				t.Errorf("Read(%q) = %q, %q; want it whole", request.Word, engine, version)
			}
			continue
		}
		implementation, line, _ := strings.Cut(strings.TrimSuffix(request.Means[0], " freethreaded"), " ")
		if implementation == "cpython" {
			implementation = "python"
		}
		if engine != implementation || !strings.HasPrefix(version+".", line+".") {
			t.Errorf("Read(%q) = %q, %q; uv takes it for %q", request.Word, engine, version, request.Means)
		}
	}
}
