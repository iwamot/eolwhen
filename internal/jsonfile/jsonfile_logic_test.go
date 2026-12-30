package jsonfile

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// The tokens of {"engines": {"node": "20", "x": null}, "name": "a"}, the
// inner object written over lines 2 to 5.
var document = []token{
	{json.Delim('{'), 1},
	{"engines", 2},
	{json.Delim('{'), 2},
	{"node", 3},
	{"20", 3},
	{"x", 4},
	{nil, 4},
	{json.Delim('}'), 5},
	{"name", 6},
	{"a", 6},
	{json.Delim('}'), 7},
}

func TestRead(t *testing.T) {
	for _, tt := range []struct {
		data           []byte
		objects, texts []string
		want           []Member
		skipped        string
	}{
		{[]byte(`{
  "name": "shop",
  "dependencies": {
    "next": "^14",
    "react":
      "18.2.0"
  },
  "packageManager": "pnpm@10.18.0"
}`), []string{"dependencies"}, []string{"packageManager"}, []Member{
			{"dependencies", "next", "^14", 4},
			{"dependencies", "react", "18.2.0", 5},
			{"packageManager", "packageManager", "pnpm@10.18.0", 8},
		}, ""},
		// What is not asked for may hold anything.
		{[]byte(`{"a": [1, {"b": []}, 1e999], "c": "d"}`), []string{"x"}, []string{"c"}, []Member{{"c", "c", "d", 1}}, ""},
		// Written twice, each is read.
		{[]byte(`{"c": "d", "c": "e"}`), nil, []string{"c"}, []Member{{"c", "c", "d", 1}, {"c", "c", "e", 1}}, ""},
		{[]byte(`{}`), []string{"a"}, []string{"b"}, nil, ""},
		{[]byte(`{"a": {}}`), []string{"a"}, nil, nil, ""},
		{[]byte(`{"a": []}`), []string{"a"}, nil, nil, "not the shape it is read for"},
		{[]byte(`{"a": {"b": 1}}`), []string{"a"}, nil, nil, "not the shape it is read for"},
		{[]byte(`{"a": {}}`), nil, []string{"a"}, nil, "not the shape it is read for"},
		{[]byte(`{"a": null}`), nil, []string{"a"}, nil, "not the shape it is read for"},
		{[]byte(`{"a": "b", "c": 1}`), nil, []string{"a", "c"}, nil, "not the shape it is read for"},
		{[]byte(`[]`), nil, nil, nil, "not the shape it is read for"},
		{[]byte(`"a"`), nil, nil, nil, "not the shape it is read for"},
		{[]byte(`null`), nil, nil, nil, "not the shape it is read for"},
		{[]byte(`{"a": "b",}`), nil, []string{"a"}, nil, "not JSON"},
		{[]byte(`{"a": "b"} {}`), nil, []string{"a"}, nil, "not JSON"},
		{[]byte(`{"a": "b"`), nil, []string{"a"}, nil, "not JSON"},
		{nil, nil, nil, nil, "not JSON"},
	} {
		if got, skipped := Read(tt.data, tt.objects, tt.texts); !slices.Equal(got, tt.want) || skipped != tt.skipped {
			t.Errorf("Read(%s, %q, %q) = %+v, %q, want %+v, %q", tt.data, tt.objects, tt.texts, got, skipped, tt.want, tt.skipped)
		}
	}
}

func TestTokens(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want []token
	}{
		{[]byte("{\n\"engines\": {\n\"node\": \"20\",\n\"x\": null\n},\n\"name\": \"a\"\n}\n"), document},
		{[]byte("[1.50,\r\n true]"), []token{{json.Delim('['), 1}, {json.Number("1.50"), 1}, {true, 2}, {json.Delim(']'), 2}}},
		// Those in front of what is no JSON.
		{[]byte("[1, x"), []token{{json.Delim('['), 1}, {json.Number("1"), 1}}},
		{nil, nil},
	} {
		if got := tokens(tt.data); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("tokens(%s) = %+v, want %+v", tt.data, got, tt.want)
		}
	}
}

func TestOpensObject(t *testing.T) {
	for _, tt := range []struct {
		ts   []token
		i    int
		want bool
	}{
		{document, 0, true},
		{document, 2, true},
		{document, 1, false},
		{document, 10, false},
		{document, 11, false},
		{document, -1, false},
		{[]token{{json.Delim('['), 1}}, 0, false},
		{nil, 0, false},
	} {
		if got := opensObject(tt.ts, tt.i); got != tt.want {
			t.Errorf("opensObject(%+v, %d) = %v, want %v", tt.ts, tt.i, got, tt.want)
		}
	}
}

func TestPast(t *testing.T) {
	for _, tt := range []struct {
		ts   []token
		from int
		want int
	}{
		{document, 0, 11},
		{document, 2, 8},
		{document, 9, 10},
		{document, -3, 11},
		{document, 11, 11},
		{[]token{{json.Delim('['), 1}, {json.Delim('{'), 1}, {json.Delim('}'), 1}, {json.Delim(']'), 1}, {"a", 1}}, 0, 4},
		// Never closed, it has all there is.
		{[]token{{json.Delim('['), 1}, {"a", 1}}, 0, 2},
		{nil, 0, 0},
	} {
		if got := past(tt.ts, tt.from); got != tt.want {
			t.Errorf("past(%+v, %d) = %d, want %d", tt.ts, tt.from, got, tt.want)
		}
	}
}

func TestText(t *testing.T) {
	for _, tt := range []struct {
		ts   []token
		want []Member
		ok   bool
	}{
		{[]token{{"packageManager", 2}, {"pnpm@10", 3}}, []Member{{"packageManager", "packageManager", "pnpm@10", 2}}, true},
		{[]token{{"packageManager", 2}, {"", 2}}, []Member{{"packageManager", "packageManager", "", 2}}, true},
		{[]token{{"packageManager", 2}, {nil, 2}}, nil, false},
		{[]token{{"packageManager", 2}, {json.Number("1"), 2}}, nil, false},
		{[]token{{"packageManager", 2}, {json.Delim('{'), 2}, {json.Delim('}'), 2}}, nil, false},
		{[]token{{"packageManager", 2}}, nil, false},
		{nil, nil, false},
	} {
		if got, ok := text(tt.ts); !slices.Equal(got, tt.want) || ok != tt.ok {
			t.Errorf("text(%+v) = %+v, %v, want %+v, %v", tt.ts, got, ok, tt.want, tt.ok)
		}
	}
}

func TestEntries(t *testing.T) {
	for _, tt := range []struct {
		ts   []token
		want []Member
		ok   bool
	}{
		{[]token{{"engines", 2}, {json.Delim('{'), 2}, {"node", 3}, {"20", 3}, {"x", 4}, {nil, 4}, {json.Delim('}'), 5}},
			[]Member{{"engines", "node", "20", 3}, {"engines", "x", "", 4}}, true},
		{[]token{{"engines", 2}, {json.Delim('{'), 2}, {json.Delim('}'), 2}}, nil, true},
		{[]token{{"engines", 2}, {json.Delim('{'), 2}, {"", 3}, {"20", 3}, {json.Delim('}'), 5}}, nil, true},
		{[]token{{"engines", 2}, {json.Delim('{'), 2}, {"node", 3}, {json.Number("20"), 3}, {json.Delim('}'), 5}}, nil, false},
		{[]token{{"engines", 2}, {json.Delim('{'), 2}, {"node", 3}, {json.Delim('{'), 3}, {json.Delim('}'), 3}, {json.Delim('}'), 5}}, nil, false},
		{[]token{{"engines", 2}, {json.Delim('['), 2}, {json.Delim(']'), 2}}, nil, false},
		{[]token{{"engines", 2}, {"20", 2}}, nil, false},
		{[]token{{"engines", 2}}, nil, false},
		{nil, nil, false},
	} {
		if got, ok := entries(tt.ts); !slices.Equal(got, tt.want) || ok != tt.ok {
			t.Errorf("entries(%+v) = %+v, %v, want %+v, %v", tt.ts, got, ok, tt.want, tt.ok)
		}
	}
}
