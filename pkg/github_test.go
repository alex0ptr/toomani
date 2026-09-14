package pkg

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alex0ptr/toomani/business"
	"github.com/stretchr/testify/assert"
)

func TestGitHubAPIBaseURL(t *testing.T) {
	tests := map[string]string{
		"":                              "https://api.github.com",
		"github.com":                    "https://api.github.com",
		"https://github.com":            "https://api.github.com",
		"api.github.com":                "https://api.github.com",
		"api.acme.ghe.com":              "https://api.acme.ghe.com",
		"github.mycompany.com":          "https://github.mycompany.com/api/v3",
		"https://github.mycompany.com/": "https://github.mycompany.com/api/v3",
		"github.mycompany.com/api/v3":   "https://github.mycompany.com/api/v3",
		"http://gh.intern":              "http://gh.intern/api/v3",
	}

	for host, want := range tests {
		t.Run(host, func(t *testing.T) {
			assert.Equal(t, want, GitHubAPIBaseURL(host))
		})
	}
}

func TestGitHubBySpaceUsesBaseURL(t *testing.T) {
	var requestedPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPaths = append(requestedPaths, r.URL.Path)
		assert.Equal(t, "token secret", r.Header.Get("Authorization"))

		if r.URL.Query().Get("page") != "1" {
			fmt.Fprint(w, `[]`)
			return
		}
		fmt.Fprint(w, `[
			{"name":"alpha","full_name":"my-org/alpha","ssh_url":"git@gh.example/my-org/alpha.git","clone_url":"https://gh.example/my-org/alpha.git"},
			{"name":"old","full_name":"my-org/old","ssh_url":"git@gh.example/my-org/old.git","archived":true}
		]`)
	}))
	defer server.Close()

	repos, err := NewGitHub(server.URL+"/api/v3", "secret").BySpace(business.NewPath("my-org"))

	assert.NoError(t, err)
	assert.Equal(t, []string{"/api/v3/orgs/my-org/repos", "/api/v3/orgs/my-org/repos"}, requestedPaths)
	assert.Len(t, repos, 1)
	assert.Equal(t, "git@gh.example/my-org/alpha.git", repos[0].SshUrl)
	assert.Equal(t, business.NewPath("alpha"), repos[0].SpacePath)
}
