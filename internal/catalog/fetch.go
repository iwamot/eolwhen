package catalog

import (
	"io"
	"net/http"
	"time"
)

var client = &http.Client{Timeout: 60 * time.Second}

// Fetch downloads and decodes the catalog. It is the only function in this
// program that talks to the network.
//
// The whole catalog is taken in one request — about 2.8 MB — because that is
// cheaper than asking for each product separately and removes any need for a
// prebuilt database shipped with the binary.
func Fetch() (Catalog, error) {
	req, err := http.NewRequest(http.MethodGet, URL, nil)
	if err != nil {
		return Catalog{}, err
	}
	req.Header.Set("User-Agent", "eolwhen (https://github.com/iwamot/eolwhen)")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Catalog{}, noAnswer(err)
	}
	// The body is read by then, so a failure to close it changes nothing.
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Catalog{}, cutShort(err)
	}
	return answered(resp.StatusCode, body)
}
