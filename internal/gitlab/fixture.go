//go:build dev && mock

package gitlab

import "net/http/httptest"

// Fixture creates a synthetic GitLab client trusting only the throwaway TLS mock server.
func Fixture(server *httptest.Server) (*Client, Config) {
	cfg := Config{
		URL:                 server.URL + "/gitlab",
		DefaultProject:      "demo-core",
		BranchPrefixes:      []string{"hotfix", "feature"},
		CustomTestBranchVar: "BRANCH",
	}
	c, err := New(cfg, "synthetic-gitlab-token")
	if err != nil {
		panic(err)
	}
	c.http.Transport = server.Client().Transport
	return c, cfg
}
