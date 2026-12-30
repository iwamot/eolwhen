package catalog

import (
	"errors"
	"reflect"
	"testing"
)

func TestNoAnswer(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{errors.New(`Get "https://endoflife.date/api/v1/products/full": dial tcp: lookup endoflife.date: no such host`), `Get "https://endoflife.date/api/v1/products/full": dial tcp: lookup endoflife.date: no such host; check the network, then retry`},
	} {
		if got := noAnswer(tt.err); got.Error() != tt.want {
			t.Errorf("noAnswer(%v) = %v, want %s", tt.err, got, tt.want)
		}
	}
}

func TestCutShort(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{errors.New("unexpected EOF"), "reading https://endoflife.date/api/v1/products/full: unexpected EOF; check the network, then retry"},
	} {
		if got := cutShort(tt.err); got.Error() != tt.want {
			t.Errorf("cutShort(%v) = %v, want %s", tt.err, got, tt.want)
		}
	}
}

func TestAnswered(t *testing.T) {
	for _, tt := range []struct {
		status int
		body   []byte
		want   Catalog
	}{
		{200, []byte(`{"result":[{"name":"go"}]}`), Catalog{byName: map[string]Product{"go": {Name: "go"}}, byPackage: map[string]Product{}}},
	} {
		if got, err := answered(tt.status, tt.body); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("answered(%d, %s) = %+v, %v, want %+v", tt.status, tt.body, got, err, tt.want)
		}
	}
}

func TestAnsweredRefuses(t *testing.T) {
	for _, tt := range []struct {
		status int
		body   []byte
		want   string
	}{
		{500, nil, "https://endoflife.date/api/v1/products/full: HTTP 500; endoflife.date is failing, retry later"},
		{503, []byte(`{"result":[{"name":"go"}]}`), "https://endoflife.date/api/v1/products/full: HTTP 503; endoflife.date is failing, retry later"},
		{429, nil, "https://endoflife.date/api/v1/products/full: HTTP 429; too many requests, retry later"},
		{499, nil, "https://endoflife.date/api/v1/products/full: unexpected HTTP 499; retry once, and if it persists the API has moved"},
		{404, nil, "https://endoflife.date/api/v1/products/full: unexpected HTTP 404; retry once, and if it persists the API has moved"},
		{304, nil, "https://endoflife.date/api/v1/products/full: unexpected HTTP 304; retry once, and if it persists the API has moved"},
		{204, nil, "https://endoflife.date/api/v1/products/full: unexpected HTTP 204; retry once, and if it persists the API has moved"},
		{0, nil, "https://endoflife.date/api/v1/products/full: unexpected HTTP 0; retry once, and if it persists the API has moved"},
		// The login page of a network.
		{200, []byte("<html>"), "decoding the endoflife.date catalog: invalid character '<' looking for beginning of value; check the network, then retry"},
		{200, []byte("{}"), "the endoflife.date catalog came back with no products; check the network, then retry"},
	} {
		if got, err := answered(tt.status, tt.body); err == nil || err.Error() != tt.want {
			t.Errorf("answered(%d, %s) = %+v, %v, want %s", tt.status, tt.body, got, err, tt.want)
		}
	}
}
