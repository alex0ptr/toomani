package pkg

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

// A 403 on the organization endpoint must surface instead of being masked by an
// empty result from the user endpoint.
func TestGitHubBySpaceDoesNotFallBackOnForbidden(t *testing.T) {
	var requestedPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPaths = append(requestedPaths, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/orgs/") {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Resource protected by organization SAML enforcement."}`)
			return
		}
		fmt.Fprint(w, `[]`)
	}))
	defer server.Close()

	repos, err := NewGitHub(server.URL, "secret").BySpace(business.NewPath("my-org"))

	assert.Nil(t, repos)
	assert.ErrorContains(t, err, "access forbidden (HTTP 403)")
	assert.ErrorContains(t, err, "SAML enforcement")
	assert.Equal(t, []string{"/orgs/my-org/repos"}, requestedPaths, "must not query the user endpoint")
}

// A 404 means the namespace is not an organization, so the user endpoint is tried.
func TestGitHubBySpaceFallsBackOnNotFound(t *testing.T) {
	var requestedPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPaths = append(requestedPaths, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/orgs/") {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
			return
		}
		if r.URL.Query().Get("page") != "1" {
			fmt.Fprint(w, `[]`)
			return
		}
		fmt.Fprint(w, `[{"name":"solo","full_name":"octocat/solo","ssh_url":"git@gh.example/octocat/solo.git"}]`)
	}))
	defer server.Close()

	repos, err := NewGitHub(server.URL, "secret").BySpace(business.NewPath("octocat"))

	assert.NoError(t, err)
	assert.Len(t, repos, 1)
	assert.Equal(t, "/orgs/octocat/repos", requestedPaths[0])
	assert.Contains(t, requestedPaths, "/users/octocat/repos")
}
