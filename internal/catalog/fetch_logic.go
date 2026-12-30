package catalog

import "fmt"

// noAnswer words a request that no server answered. err names the URL.
func noAnswer(err error) error {
	return fmt.Errorf("%w; check the network, then retry", err)
}

// cutShort words an answer whose body did not arrive whole.
func cutShort(err error) error {
	return fmt.Errorf("reading %s: %w; check the network, then retry", URL, err)
}

// answered is the catalog a response holds, or why it holds none and what to
// do about that.
func answered(status int, body []byte) (Catalog, error) {
	if status >= 500 {
		return Catalog{}, fmt.Errorf("%s: HTTP %d; endoflife.date is failing, retry later", URL, status)
	}
	if status == 429 {
		return Catalog{}, fmt.Errorf("%s: HTTP %d; too many requests, retry later", URL, status)
	}
	if status != 200 {
		return Catalog{}, fmt.Errorf("%s: unexpected HTTP %d; retry once, and if it persists the API has moved", URL, status)
	}
	// An OK that holds no catalog is most often a page from something in
	// between, such as a proxy or a login page.
	c, err := Decode(body)
	if err != nil {
		return Catalog{}, fmt.Errorf("%w; check the network, then retry", err)
	}
	return c, nil
}
