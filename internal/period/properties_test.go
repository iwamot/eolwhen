package period

import (
	"math/big"
	"strconv"
	"strings"
	"testing"
	"time"
)

// counts are written in every way a count could be: plain, with zeros in
// front, at and just past the largest each unit can hold, past what fits a
// machine word, and as what is not a count at all.
var counts = []string{
	"", "0", "1", "2", "9", "10", "36", "007",
	"15250", "15251", "106751", "106752", "2562047", "2562048",
	"9223372036854775807", "18446744073709551615", "18446744073709551616",
	"99999999999999999999",
	"-1", "+1", "1.5", "1_0", "0x1", " 1", "1 ", "x", "٤",
}

var units = []string{"", "h", "d", "w", "m", "s", "y", "H", "D", " ", "0"}

var hours = map[string]int64{"h": 1, "d": 24, "w": 7 * 24}

// TestParseMultipliesTheCountByTheUnit works the duration out in numbers of
// any size, so a count too large to hold is one to refuse rather than one
// that wraps.
func TestParseMultipliesTheCountByTheUnit(t *testing.T) {
	longest := big.NewInt(int64(1<<63 - 1))
	for _, count := range counts {
		for _, unit := range units {
			s := count + unit
			var want *big.Int
			if per, known := hours[unit]; known && count != "" && strings.Trim(count, "0123456789") == "" {
				n, _ := new(big.Int).SetString(count, 10)
				n.Mul(n, big.NewInt(per))
				n.Mul(n, big.NewInt(int64(time.Hour)))
				if n.Cmp(longest) <= 0 {
					want = n
				}
			}
			got, err := Parse(s)
			if want == nil {
				if err == nil || got != 0 {
					t.Errorf("Parse(%q) = %v, %v; want it refused", s, got, err)
				}
				continue
			}
			if err != nil || int64(got) != want.Int64() {
				t.Errorf("Parse(%q) = %v, %v; want %d", s, got, err, want)
			}
		}
	}
}

// TestARefusalSaysWhatToWrite holds that an error quotes what was given and
// says what is wrong with it: a unit that could be two things, a unit that
// is none, or a count.
func TestARefusalSaysWhatToWrite(t *testing.T) {
	for _, count := range counts {
		for _, unit := range units {
			s := count + unit
			_, err := Parse(s)
			if err == nil {
				continue
			}
			want := "want a count"
			if len(s) >= 2 {
				switch last := s[len(s)-1:]; last {
				case "h", "d", "w":
				case "m":
					want = "minutes or months"
				default:
					want = "unknown unit " + strconv.Quote(last)
				}
			}
			if !strings.HasPrefix(err.Error(), strconv.Quote(s)+": ") || !strings.Contains(err.Error(), want) {
				t.Errorf("Parse(%q) says %q; want it to say %q", s, err, want)
			}
		}
	}
}
