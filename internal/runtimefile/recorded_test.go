package runtimefile

import (
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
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
