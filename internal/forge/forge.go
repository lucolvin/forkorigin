package forge

import (
	"fmt"
	"net/url"
	"strings"
)

type Repo struct {
	Forge         string
	Owner         string
	Name          string
	CloneURL      string
	WebURL        string
	CommitURLBase string
	Stars         *int
}

var DefaultLicensePaths = []string{
	"LICENSE",
	"LICENSE.md",
	"LICENSE.txt",
	"LICENCE",
	"LICENCE.md",
	"COPYING",
	"COPYING.md",
	"UNLICENSE",
	"UNLICENSE.md",
}

func ParseRef(ref string) (Repo, error) {
	ref = strings.TrimSpace(ref)
	ref = strings.TrimPrefix(ref, "https://")
	ref = strings.TrimPrefix(ref, "http://")
	ref = strings.TrimSuffix(ref, ".git")
	ref = strings.TrimSuffix(ref, "/")

	parts := strings.Split(ref, "/")
	if len(parts) < 3 {
		return Repo{}, fmt.Errorf("invalid repo ref %q", ref)
	}

	host := parts[0]
	owner := parts[1]
	name := parts[2]

	forge := detectForge(host)
	cloneURL := fmt.Sprintf("https://%s/%s/%s.git", host, owner, name)
	webURL := fmt.Sprintf("https://%s/%s/%s", host, owner, name)

	return Repo{
		Forge:         forge,
		Owner:         owner,
		Name:          name,
		CloneURL:      cloneURL,
		WebURL:        webURL,
		CommitURLBase: webURL + "/commit/",
	}, nil
}

func detectForge(host string) string {
	host = strings.ToLower(host)
	switch {
	case strings.Contains(host, "github"):
		return "github"
	case strings.Contains(host, "gitlab"):
		return "gitlab"
	case strings.Contains(host, "gitea") || strings.Contains(host, "forgejo") || strings.Contains(host, "codeberg"):
		return "gitea"
	default:
		return host
	}
}

func CommitURL(r Repo, sha string) string {
	switch r.Forge {
	case "gitlab":
		return fmt.Sprintf("%s/-/commit/%s", r.WebURL, sha)
	default:
		return r.CommitURLBase + sha
	}
}

// FileURL links to a single file at a specific commit (the blob view), which is
// far easier to read than a large commit diff when you only want the license
// text itself.
func FileURL(r Repo, sha, path string) string {
	path = strings.TrimPrefix(path, "/")
	switch r.Forge {
	case "gitlab":
		return fmt.Sprintf("%s/-/blob/%s/%s", r.WebURL, sha, path)
	default:
		return fmt.Sprintf("%s/blob/%s/%s", r.WebURL, sha, path)
	}
}

func ParseCloneURL(raw string) (Repo, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Repo{}, err
	}
	host := u.Host
	path := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), ".git")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return Repo{}, fmt.Errorf("invalid clone url %q", raw)
	}
	forge := detectForge(host)
	owner := parts[0]
	name := parts[1]
	webURL := fmt.Sprintf("https://%s/%s/%s", host, owner, name)
	return Repo{
		Forge:         forge,
		Owner:         owner,
		Name:          name,
		CloneURL:      raw,
		WebURL:        webURL,
		CommitURLBase: webURL + "/commit/",
	}, nil
}

func Slug(r Repo) string {
	return fmt.Sprintf("%s/%s/%s", r.Forge, r.Owner, r.Name)
}

// CloneURLWithToken returns an authenticated clone URL when a GitHub token is set.
// The token is not persisted; use only for git clone/fetch operations.
func CloneURLWithToken(cloneURL, token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return cloneURL
	}
	u, err := url.Parse(cloneURL)
	if err != nil || !strings.Contains(strings.ToLower(u.Host), "github") {
		return cloneURL
	}
	u.User = url.UserPassword("x-access-token", token)
	return u.String()
}
