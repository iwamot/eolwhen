package dockerfile

import (
	"strings"
	"testing"
)

// A FROM is read as an image unless a stage above it, not its own, has that
// name in any case.
func TestAFromNamesAnImageUnlessAStageAboveHasItsName(t *testing.T) {
	refs := []string{"python:3.9", "Python:3.9", "node:20"}
	stages := []string{"", "python:3.9", "node:20", "build"}
	type from struct{ ref, stage string }
	var froms []from
	for _, ref := range refs {
		for _, stage := range stages {
			froms = append(froms, from{ref, stage})
		}
	}
	for _, a := range froms {
		for _, b := range froms {
			for _, c := range froms {
				var body strings.Builder
				var want []int
				above := map[string]bool{}
				for i, f := range []from{a, b, c} {
					body.WriteString("FROM " + f.ref)
					if f.stage != "" {
						body.WriteString(" AS " + f.stage)
					}
					body.WriteString("\n")
					if !above[strings.ToLower(f.ref)] {
						want = append(want, i+1)
					}
					if f.stage != "" {
						above[strings.ToLower(f.stage)] = true
					}
				}
				ds, us := Extract("Dockerfile", []byte(body.String()))
				read := map[int]bool{}
				for _, d := range ds {
					read[d.Source.Line] = true
				}
				for _, u := range us {
					read[u.Source.Line] = true
				}
				if len(read) != len(want) {
					t.Fatalf("%q was read at lines %v; want %v", body.String(), read, want)
				}
				for _, line := range want {
					if !read[line] {
						t.Fatalf("%q was read at lines %v; want %v", body.String(), read, want)
					}
				}
			}
		}
	}
}
