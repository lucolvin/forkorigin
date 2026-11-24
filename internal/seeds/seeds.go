package seeds

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/forkorigin/forkorigin/internal/forge"
	"gopkg.in/yaml.v3"
)

type Source struct {
	Type   string   `yaml:"type"`
	Query  string   `yaml:"query"`
	Limit  int      `yaml:"limit"`
	Repos  []string `yaml:"repos"`
}

type Config struct {
	Sources []Source `yaml:"sources"`
}

type Expander struct {
	githubToken string
	client      *http.Client
}

func NewExpander(githubToken string) *Expander {
	return &Expander{
		githubToken: githubToken,
		client:      &http.Client{Timeout: 30 * time.Second},
	}
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (e *Expander) Expand(ctx context.Context, cfg Config) ([]forge.Repo, error) {
	seen := map[string]struct{}{}
	var repos []forge.Repo

	for _, src := range cfg.Sources {
		var batch []forge.Repo
		var err error
		switch src.Type {
		case "static":
			batch, err = e.expandStatic(src)
		case "github_search", "github_topic":
			batch, err = e.expandGitHubSearch(ctx, src)
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("source %s: %w", src.Type, err)
		}
		for _, r := range batch {
			key := r.Forge + "/" + r.Owner + "/" + r.Name
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			repos = append(repos, r)
		}
	}
	return repos, nil
}

func (e *Expander) expandStatic(src Source) ([]forge.Repo, error) {
	var repos []forge.Repo
	for _, ref := range src.Repos {
		r, err := forge.ParseRef(ref)
		if err != nil {
			return nil, err
		}
		repos = append(repos, r)
	}
	return repos, nil
}

type ghSearchResponse struct {
	Items []struct {
		FullName        string `json:"full_name"`
		CloneURL        string `json:"clone_url"`
		HTMLURL         string `json:"html_url"`
		DefaultRef      string `json:"default_branch"`
		StargazersCount int    `json:"stargazers_count"`
	} `json:"items"`
}

func (e *Expander) expandGitHubSearch(ctx context.Context, src Source) ([]forge.Repo, error) {
	query := src.Query
	if src.Type == "github_topic" && !strings.Contains(query, "topic:") {
		query = "topic:" + strings.TrimPrefix(query, "topic:")
	}
	limit := src.Limit
	if limit <= 0 {
		limit = 30
	}

	var repos []forge.Repo
	perPage := 100
	if limit < perPage {
		perPage = limit
	}

	for page := 1; len(repos) < limit; page++ {
		url := fmt.Sprintf("https://api.github.com/search/repositories?q=%s&sort=stars&order=desc&per_page=%d&page=%d",
			strings.ReplaceAll(query, " ", "+"), perPage, page)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if e.githubToken != "" {
			req.Header.Set("Authorization", "Bearer "+e.githubToken)
		}

		resp, err := e.client.Do(req)
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("github api %d: %s", resp.StatusCode, string(body))
		}

		var result ghSearchResponse
		if err := json.Unmarshal(body, &result); err != nil {
			return nil, err
		}
		if len(result.Items) == 0 {
			break
		}
		for _, item := range result.Items {
			parts := strings.SplitN(item.FullName, "/", 2)
			if len(parts) != 2 {
				continue
			}
			branch := item.DefaultRef
			if branch == "" {
				branch = "main"
			}
			repo := forge.Repo{
				Forge:         "github",
				Owner:         parts[0],
				Name:          parts[1],
				CloneURL:      item.CloneURL,
				WebURL:        item.HTMLURL,
				CommitURLBase: item.HTMLURL + "/commit/",
			}
			if item.StargazersCount > 0 {
				stars := item.StargazersCount
				repo.Stars = &stars
			}
			repos = append(repos, repo)
			if len(repos) >= limit {
				return repos, nil
			}
		}
	}
	return repos, nil
}

func (e *Expander) EnrichRepo(ctx context.Context, r forge.Repo) (forge.Repo, string, error) {
	if r.Forge != "github" {
		return r, "main", nil
	}
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s", r.Owner, r.Name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return r, "main", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if e.githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+e.githubToken)
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return r, "main", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return r, "main", nil
	}
	var info struct {
		CloneURL        string `json:"clone_url"`
		DefaultBranch   string `json:"default_branch"`
		HTMLURL         string `json:"html_url"`
		StargazersCount int    `json:"stargazers_count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return r, "main", err
	}
	if info.CloneURL != "" {
		r.CloneURL = info.CloneURL
	}
	if info.HTMLURL != "" {
		r.WebURL = info.HTMLURL
		r.CommitURLBase = info.HTMLURL + "/commit/"
	}
	if info.StargazersCount >= 0 {
		stars := info.StargazersCount
		r.Stars = &stars
	}
	branch := info.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	return r, branch, nil
}
