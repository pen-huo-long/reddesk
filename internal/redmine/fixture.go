//go:build dev && mock

package redmine

import "net/http/httptest"

// Fixture trusts only the throwaway TLS server's certificate for this client.
func Fixture(server *httptest.Server) *Client {
	c, err := New(server.URL+"/demo", "synthetic")
	if err != nil {
		panic(err)
	}
	c.http.Transport = server.Client().Transport
	return c
}
