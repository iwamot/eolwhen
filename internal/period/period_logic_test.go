package period

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want time.Duration
	}{
		{"36h", 36 * time.Hour},
		{"1d", 24 * time.Hour},
		{"90d", 90 * 24 * time.Hour},
		{"2w", 14 * 24 * time.Hour},
		{"0d", 0},
		{"007d", 7 * 24 * time.Hour},
		// The longest a duration holds.
		{"2562047h", 2562047 * time.Hour},
		{"106751d", 106751 * 24 * time.Hour},
		{"15250w", 15250 * 7 * 24 * time.Hour},
	} {
		if got, err := Parse(tt.s); err != nil || got != tt.want {
			t.Errorf("Parse(%q) = %v, %v, want %v", tt.s, got, err, tt.want)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for _, tt := range []struct{ s, want string }{
		{"", `"": want a count and a unit, such as 36h, 1d, or 2w`},
		{"d", `"d": want a count and a unit, such as 36h, 1d, or 2w`},
		{"-1d", `"-1d": want a count and a unit, such as 36h, 1d, or 2w`},
		{"+1d", `"+1d": want a count and a unit, such as 36h, 1d, or 2w`},
		{"1.5d", `"1.5d": want a count and a unit, such as 36h, 1d, or 2w`},
		{" 1d", `" 1d": want a count and a unit, such as 36h, 1d, or 2w`},
		{"1w2d", `"1w2d": want a count and a unit, such as 36h, 1d, or 2w`},
		{"2562048h", `"2562048h": want a count and a unit, such as 36h, 1d, or 2w`},
		{"106752d", `"106752d": want a count and a unit, such as 36h, 1d, or 2w`},
		{"15251w", `"15251w": want a count and a unit, such as 36h, 1d, or 2w`},
		{"99999999999999999999d", `"99999999999999999999d": want a count and a unit, such as 36h, 1d, or 2w`},
		{"1m", `"1m": m could mean minutes or months; use h, d, or w`},
		{"90", `"90": unknown unit "0"; use h, d, or w`},
		{"1y", `"1y": unknown unit "y"; use h, d, or w`},
		{"1D", `"1D": unknown unit "D"; use h, d, or w`},
		{"1d ", `"1d ": unknown unit " "; use h, d, or w`},
		{"1日", `"1日": unknown unit "\xa5"; use h, d, or w`},
	} {
		if got, err := Parse(tt.s); got != 0 || err == nil || err.Error() != tt.want {
			t.Errorf("Parse(%q) = %v, %v, want %s", tt.s, got, err, tt.want)
		}
	}
}
