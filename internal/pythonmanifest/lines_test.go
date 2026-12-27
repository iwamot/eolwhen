package pythonmanifest

import (
	"strings"
	"testing"
)

// Each requirement of a list is sent to the line it is written on, though one
// may be the start or the end of another.
func TestEachRequirementIsSentToItsOwnLine(t *testing.T) {
	texts := []string{"ansible", "ansible-lint==4.2", "ansible==2.9", "lint", "my-ansible"}
	for _, quote := range []string{`"`, "'"} {
		for _, a := range texts {
			for _, b := range texts {
				for _, c := range texts {
					given := []string{a, b, c}
					lines := []string{"[project]", "dependencies = ["}
					for _, text := range given {
						lines = append(lines, "  "+quote+text+quote+",")
					}
					lines = append(lines, "]")
					entries, reason := pyproject([]byte(strings.Join(lines, "\n")))
					if reason != "" || len(entries) != len(given) {
						t.Fatalf("pyproject(%q) = %v, %q", lines, entries, reason)
					}
					for i, e := range entries {
						if e.text != given[i] || e.line != i+3 {
							t.Fatalf("pyproject(%q)[%d] = %q on line %d; want %q on line %d", lines, i, e.text, e.line, given[i], i+3)
						}
					}
				}
			}
		}
	}
}
