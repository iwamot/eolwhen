package main

import (
	"testing"

	"github.com/iwamot/eolwhen/internal/decl"
)

// Every product, text and reason is said once, where it was first seen, with
// how many more there were. The product counts: two of them out of support at
// the same cycle are two things to change.
func TestCollapseSaysEachComplaintOnce(t *testing.T) {
	var kinds []decl.Unreadable
	for _, product := range []string{"", "metabase", "other"} {
		for _, text := range []string{"1.0", "2.0"} {
			for _, reason := range []string{"is out of support", "is a branch"} {
				kinds = append(kinds, decl.Unreadable{Product: product, Text: text, Reason: reason})
			}
		}
	}
	for i := range kinds {
		for j := range kinds {
			for k := range kinds {
				given := []int{i, j, k}
				var us []decl.Unreadable
				var first []int
				count := map[int]int{}
				for line, kind := range given {
					u := kinds[kind]
					u.Source.Line = line
					us = append(us, u)
					if count[kind] == 0 {
						first = append(first, line)
					}
					count[kind]++
				}
				got := collapse(us)
				if len(got) != len(first) {
					t.Fatalf("collapse(%v) = %v; want %d lines", us, got, len(first))
				}
				for n, line := range first {
					if got[n].Unreadable != us[line] || got[n].more != count[given[line]]-1 {
						t.Fatalf("collapse(%v)[%d] = %v; want %v and %d more", us, n, got[n], us[line], count[given[line]]-1)
					}
				}
			}
		}
	}
}
