package gitscan

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ErrRepoNotFound means the remote is no longer reachable: deleted, renamed, or
// made private. A clone 404 cannot tell these apart, so callers should treat it
// as "removed from public view" rather than "deleted".
var ErrRepoNotFound = errors.New("repository not reachable (deleted, renamed, or made private)")

// cloneSaysNotFound reports whether git's clone output is a 404-class failure.
// It is deliberately narrow so transient/auth errors still retry normally.
func cloneSaysNotFound(out string) bool {
	s := strings.ToLower(out)
	return strings.Contains(s, "repository not found") ||
		strings.Contains(s, "http 404") ||
		strings.Contains(s, "error: 404")
}

type CommitEntry struct {
	SHA         string
	CommittedAt time.Time
	AuthorName  string
	LicensePath string
	IsRename    bool
}

type Scanner struct {
	CloneDir string
}

func New(cloneDir string) *Scanner {
	return &Scanner{CloneDir: cloneDir}
}

func (s *Scanner) Scan(ctx context.Context, cloneURL string, licensePaths []string, since *time.Time) (string, []CommitEntry, map[string][]byte, error) {
	if err := os.MkdirAll(s.CloneDir, 0o755); err != nil {
		return "", nil, nil, err
	}

	dir, err := os.MkdirTemp(s.CloneDir, "repo-*")
	if err != nil {
		return "", nil, nil, err
	}
	defer os.RemoveAll(dir)

	args := []string{"clone", "--bare", "--filter=blob:none", cloneURL, dir}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", nil, nil, fmt.Errorf("git clone: %w: %s", err, string(out))
	}

	var allEntries []CommitEntry
	seen := map[string]struct{}{}
	blobs := map[string][]byte{}

	for _, path := range licensePaths {
		if !fileExistsInHEAD(ctx, dir, path) {
			continue
		}
		entries, err := s.logFollow(ctx, dir, path, since)
		if err != nil {
			return "", nil, nil, err
		}
		for _, e := range entries {
			key := e.SHA + ":" + path
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			content, err := s.showFile(ctx, dir, e.SHA, path)
			if err != nil {
				continue
			}
			e.LicensePath = path
			blobs[key] = content
			allEntries = append(allEntries, e)
		}
	}

	if len(allEntries) == 0 {
		return dir, nil, nil, nil
	}

	return dir, allEntries, blobs, nil
}

func fileExistsInHEAD(ctx context.Context, repoDir, path string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", repoDir, "cat-file", "-e", "HEAD:"+path)
	return cmd.Run() == nil
}

func (s *Scanner) logFollow(ctx context.Context, repoDir, path string, since *time.Time) ([]CommitEntry, error) {
	args := []string{"-C", repoDir, "log", "--follow", "--name-status", "--format=%H|%cI|%an", "--", path}
	if since != nil {
		args = append(args, fmt.Sprintf("--since=%s", since.Format(time.RFC3339)))
	}

	cmd := exec.CommandContext(ctx, "git", args...)
	out, err := cmd.Output()
	if err != nil {
		if strings.Contains(err.Error(), "exit status") {
			return nil, nil
		}
		return nil, fmt.Errorf("git log: %w", err)
	}

	var entries []CommitEntry
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	var pendingRename bool
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "R") {
			pendingRename = true
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 {
			continue
		}
		t, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			continue
		}
		entries = append(entries, CommitEntry{
			SHA:         parts[0],
			CommittedAt: t,
			AuthorName:  parts[2],
			IsRename:    pendingRename,
		})
		pendingRename = false
	}

	// git log is newest-first; reverse to oldest-first
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	return entries, scanner.Err()
}

func (s *Scanner) showFile(ctx context.Context, repoDir, sha, path string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", repoDir, "show", sha+":"+path)
	return cmd.Output()
}

func HashContent(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func DiscoverLicensePaths(ctx context.Context, repoDir string, candidates []string) []string {
	var found []string
	for _, p := range candidates {
		if fileExistsInHEAD(ctx, repoDir, p) {
			found = append(found, p)
		}
	}
	return found
}

func TempClone(ctx context.Context, cloneDir, cloneURL string) (string, func(), error) {
	if err := os.MkdirAll(cloneDir, 0o755); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(cloneDir, "repo-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	args := []string{"clone", "--bare", "--filter=blob:none", cloneURL, dir}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		if cloneSaysNotFound(string(out)) {
			return "", nil, fmt.Errorf("git clone: %w: %s", ErrRepoNotFound, string(out))
		}
		return "", nil, fmt.Errorf("git clone: %w: %s", err, string(out))
	}
	return dir, cleanup, nil
}

func ScanRepo(ctx context.Context, repoDir string, licensePaths []string, since *time.Time) ([]CommitEntry, map[string][]byte, error) {
	scanner := &Scanner{}
	var allEntries []CommitEntry
	seen := map[string]struct{}{}
	blobs := map[string][]byte{}

	for _, path := range licensePaths {
		if !fileExistsInHEAD(ctx, repoDir, path) {
			continue
		}
		entries, err := scanner.logFollow(ctx, repoDir, path, since)
		if err != nil {
			return nil, nil, err
		}
		for _, e := range entries {
			key := e.SHA + ":" + path
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			content, err := scanner.showFile(ctx, repoDir, e.SHA, path)
			if err != nil {
				continue
			}
			e.LicensePath = path
			blobs[key] = content
			allEntries = append(allEntries, e)
		}
	}
	return allEntries, blobs, nil
}

func AbsPath(p string) string {
	a, _ := filepath.Abs(p)
	return a
}
