package pkg

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/alex0ptr/toomani/business"
	"github.com/charmbracelet/log"
)

type GitHub struct {
	BaseURL string
	token   string
}

func NewGitHub(baseURL, token string) *GitHub {
	return &GitHub{
		BaseURL: baseURL,
		token:   token,
	}
}

// GitHubAPIBaseURL derives the REST API root from a host name.
// An empty host or github.com yields the public API, a GitHub Enterprise Server
// host yields https://<host>/api/v3.
func GitHubAPIBaseURL(host string) string {
	scheme := "https"
	if rest, ok := strings.CutPrefix(host, "http://"); ok {
		scheme, host = "http", rest
	} else if rest, ok := strings.CutPrefix(host, "https://"); ok {
		host = rest
	}
	host = strings.Trim(host, "/")
	host = strings.TrimSuffix(host, "/api/v3")
	host = strings.TrimSuffix(host, "/api/v4")
	host = strings.Trim(host, "/")

	switch {
	case host == "" || host == "github.com":
		return "https://api.github.com"
	// Enterprise Cloud with data residency already points at the API subdomain.
	case strings.HasPrefix(host, "api."):
		return fmt.Sprintf("%s://%s", scheme, host)
	default:
		return fmt.Sprintf("%s://%s/api/v3", scheme, host)
	}
}

// APIError reports an unexpected status code from the GitHub API.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return e.Message
}

type GitHubRepoDto struct {
	Name     string   `json:"name"`
	FullName string   `json:"full_name"`
	SSHURL   string   `json:"ssh_url"`
	CloneURL string   `json:"clone_url"`
	Owner    OwnerDto `json:"owner"`
	Archived bool     `json:"archived"`
}

type OwnerDto struct {
	Login string `json:"login"`
}

func (r GitHubRepoDto) ToRepository(space business.Path) business.Repository {
	name := business.NewPath(r.Name)
	fullPath := business.NewPath(r.FullName)
	return business.Repository{
		Name:      name,
		FullPath:  fullPath,
		SpacePath: fullPath.TrimParent(space),
		SshUrl:    r.SSHURL,
		HttpUrl:   r.CloneURL,
	}
}

func (g *GitHub) BySpace(space business.Path) ([]business.Repository, error) {
	orgRepos, orgErr := g.fetchOrgRepositories(space)
	if orgErr == nil {
		log.Debugf("Found %d repositories from organization %s", len(orgRepos), space.String())
		return orgRepos, nil
	}

	// Only a missing organization justifies trying the user endpoint. On an
	// authentication or permission error the user endpoint may answer with an
	// empty list, which would silently mask the real problem.
	var apiErr *APIError
	if !errors.As(orgErr, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		return nil, orgErr
	}
	log.Debugf("Failed to fetch org repositories for %s: %v, trying user endpoint...", space.String(), orgErr)

	userRepos, userErr := g.fetchUserRepositories(space)
	if userErr == nil {
		log.Debugf("Found %d repositories from user %s", len(userRepos), space.String())
		return userRepos, nil
	}

	return nil, fmt.Errorf("no repositories found for '%s': %w", space.String(), errors.Join(
		fmt.Errorf("organization endpoint: %w", orgErr),
		fmt.Errorf("user endpoint: %w", userErr),
	))
}

func (g *GitHub) fetchOrgRepositories(space business.Path) ([]business.Repository, error) {
	baseURL := fmt.Sprintf("%s/orgs/%s/repos?per_page=100", g.BaseURL, url.QueryEscape(space.String()))
	repos, err := g.fetchRepositories(baseURL, space)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch organization repositories for '%s': %w", space.String(), err)
	}
	return repos, nil
}

func (g *GitHub) fetchUserRepositories(space business.Path) ([]business.Repository, error) {
	baseURL := fmt.Sprintf("%s/users/%s/repos?per_page=100", g.BaseURL, url.QueryEscape(space.String()))
	repos, err := g.fetchRepositories(baseURL, space)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user repositories for '%s': %w", space.String(), err)
	}
	return repos, nil
}

func (g *GitHub) fetchRepositories(baseURL string, space business.Path) ([]business.Repository, error) {
	var repositories []business.Repository
	client := &http.Client{}

	page := 1
	for {
		pageURL := fmt.Sprintf("%s&page=%d", baseURL, page)
		req, err := http.NewRequest("GET", pageURL, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create HTTP request for %s: %w", pageURL, err)
		}

		req.Header.Set("Authorization", fmt.Sprintf("token %s", g.token))
		req.Header.Set("Accept", "application/vnd.github.v3+json")

		log.Debugf("fetching %s...", pageURL)
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("HTTP request failed for %s: %w (check network connectivity and GitHub API access)", pageURL, err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			var message string
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				message = fmt.Sprintf("authentication failed (HTTP %d): check your GitHub token - %s", resp.StatusCode, string(body))
			case http.StatusForbidden:
				message = fmt.Sprintf("access forbidden (HTTP %d): token may lack required permissions or rate limit exceeded - %s", resp.StatusCode, string(body))
			case http.StatusNotFound:
				message = fmt.Sprintf("resource not found (HTTP %d): organization/user '%s' does not exist or is not accessible - %s", resp.StatusCode, space.String(), string(body))
			default:
				message = fmt.Sprintf("GitHub API request failed (HTTP %d): %s - Response: %s", resp.StatusCode, resp.Status, string(body))
			}
			return nil, &APIError{StatusCode: resp.StatusCode, Message: message}
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read response body from %s: %w", pageURL, err)
		}

		var pageRepos []GitHubRepoDto
		if err := json.Unmarshal(body, &pageRepos); err != nil {
			return nil, fmt.Errorf("failed to parse JSON response from %s: %w - Response: %s", pageURL, err, string(body))
		}

		if len(pageRepos) == 0 {
			break
		}

		for _, repo := range pageRepos {
			if repo.Archived {
				continue
			}
			repositories = append(repositories, repo.ToRepository(space))
		}

		page++
	}

	return repositories, nil
}
