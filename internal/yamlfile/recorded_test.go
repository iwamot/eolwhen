package yamlfile

import (
	"reflect"
	"strings"
	"testing"

	"github.com/iwamot/eolwhen/internal/recorded"
)

// TestParseAgreesWithPyYAML holds a document to the tree PyYAML read from
// it, every scalar being the text it stands for. Keys are compared as they
// are looked up, in any case.
func TestParseAgreesWithPyYAML(t *testing.T) {
	asked := recorded.Load[struct {
		Files []struct {
			Text  string
			Roots []any
		}
	}](t, "testdata/pyyaml.json")
	for _, file := range asked.Files {
		f, skipped := Parse([]byte(file.Text))
		got := []any{}
		if skipped == "" {
			for _, root := range f.Roots() {
				got = append(got, mapped(root))
			}
		}
		if !reflect.DeepEqual(got, lowered(file.Roots)) {
			t.Errorf("%q: read %v %s; PyYAML read %v", file.Text, got, skipped, file.Roots)
		}
	}
}

// lowered is a tree with its keys as this package gives them.
func lowered(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range v {
			out[strings.ToLower(k)] = lowered(x)
		}
		return out
	case []any:
		out := []any{}
		for _, x := range v {
			out = append(out, lowered(x))
		}
		return out
	default:
		return v
	}
}

func mapped(entries []Entry) map[string]any {
	out := map[string]any{}
	for _, e := range entries {
		out[e.Key] = tree(e)
	}
	return out
}

// tree is what an entry holds, as JSON has it.
func tree(e Entry) any {
	if m, ok := e.Mapping(); ok {
		return mapped(m)
	}
	if s, ok := e.Sequence(); ok {
		out := []any{}
		for _, x := range s {
			out = append(out, tree(x))
		}
		return out
	}
	if s, ok := e.Scalar(); ok {
		return s
	}
	return nil
}
