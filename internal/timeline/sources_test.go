package timeline

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

// Every file is named once, in the order first seen, with each of its lines
// once. A file with no line to point at is named alone.
func TestSourcesNamesEachFileAndLineOnce(t *testing.T) {
	var places []decl.Source
	for _, file := range []string{"a", "b"} {
		for line := range 3 {
			places = append(places, decl.Source{File: file, Line: line})
		}
	}
	for _, x := range places {
		for _, y := range places {
			for _, z := range places {
				given := []decl.Source{x, y, z}
				var fs []Finding
				var files []string
				for _, s := range given {
					fs = append(fs, Finding{Source: s})
					if !slices.Contains(files, s.File) {
						files = append(files, s.File)
					}
				}
				var want []string
				for _, file := range files {
					var lines []string
					for _, s := range given {
						line := strconv.Itoa(s.Line)
						if s.File == file && s.Line > 0 && !slices.Contains(lines, line) {
							lines = append(lines, line)
						}
					}
					if lines == nil {
						want = append(want, file)
					} else {
						want = append(want, file+":"+strings.Join(lines, ","))
					}
				}
				if got := sources(fs); got != strings.Join(want, ", ") {
					t.Fatalf("sources(%v) = %q; want %q", given, got, strings.Join(want, ", "))
				}
			}
		}
	}
}
