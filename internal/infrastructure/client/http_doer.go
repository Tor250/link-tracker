package client

import "net/http"

// HTTPDoer allows using both standard and wrapped HTTP clients.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}
