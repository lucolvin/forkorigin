package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/forkorigin/forkorigin/internal/forge"
	"github.com/forkorigin/forkorigin/internal/gitscan"
	"github.com/forkorigin/forkorigin/internal/license"
	"github.com/forkorigin/forkorigin/internal/queue"
	"github.com/forkorigin/forkorigin/internal/seeds"
	"github.com/forkorigin/forkorigin/internal/store"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

type Scanner struct {
	store       *store.Store
	gitscan     *gitscan.Scanner
	detector    *license.Detector
	expander    *seeds.Expander
	cloneDir    string
	githubToken string
	log         *slog.Logger
}

func NewScanner(st *store.Store, detector *license.Detector, expander *seeds.Expander, cloneDir, githubToken string, log *slog.Logger) *Scanner {
	return &Scanner{
		store:       st,
		gitscan:     gitscan.New(cloneDir),
		detector:    detector,
		expander:    expander,
		cloneDir:    cloneDir,
		githubToken: githubToken,
		log:         log,
	}
}

func (s *Scanner) HandleScanRepo(ctx context.Context, t *asynq.Task) error {
	payload, err := queue.ParseScanRepoPayload(t)
	if err != nil {
		return err
	}

	repoRef, err := forge.ParseCloneURL(payload.CloneURL)
	if err != nil {
		repoRef, err = forge.ParseRef(fmt.Sprintf("github.com/%s/%s", payload.Owner, payload.Name))
		if err != nil {
			return err
		}
	}
	if payload.Forge != "" {
		repoRef.Forge = payload.Forge
	}
	if payload.Owner != "" {
		repoRef.Owner = payload.Owner
	}
	if payload.Name != "" {
		repoRef.Name = payload.Name
	}

	defaultBranch := payload.DefaultBranch
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	// Carry the star count the discovery crawler already fetched from search.
	if payload.Stars != nil {
		repoRef.Stars = payload.Stars
	}
	// Only spend a GitHub core-API call to enrich when we lack the data
	// (stars). Discovery-enqueued repos already carry stars, so the hot
	// bulk-scan path skips this round-trip entirely; rescans still refresh.
	if s.expander != nil && repoRef.Stars == nil {
		enriched, branch, _ := s.expander.EnrichRepo(ctx, repoRef)
		repoRef = enriched
		if branch != "" {
			defaultBranch = branch
		}
	}

	dbRepo, err := s.store.UpsertRepo(ctx, repoRef.Forge, repoRef.Owner, repoRef.Name, repoRef.CloneURL, defaultBranch, repoRef.Stars)
	if err != nil {
		return err
	}

	runID, err := s.store.StartScanRun(ctx, dbRepo.ID)
	if err != nil {
		return err
	}

	s.log.Info("scan started", "repo", forge.Slug(repoRef), "run_id", runID)

	repoDir, cleanup, err := gitscan.TempClone(ctx, s.cloneDir, forge.CloneURLWithToken(repoRef.CloneURL, s.githubToken))
	if err != nil {
		// A 404-class clone failure means the repo is no longer reachable
		// (deleted, renamed, or made private). That's a permanent state, not a
		// transient error: record it as part of the repo's history, take it out
		// of the scan rotation, and ack the task so it doesn't retry pointlessly.
		if errors.Is(err, gitscan.ErrRepoNotFound) {
			if merr := s.store.MarkRepoRemoved(ctx, dbRepo.ID, "clone returned not found"); merr != nil {
				s.log.Warn("mark removed failed", "repo", forge.Slug(repoRef), "err", merr)
			}
			_ = s.store.FinishScanRun(ctx, runID, "removed", nil)
			s.log.Info("repo no longer reachable; marked removed", "repo", forge.Slug(repoRef))
			return nil
		}
		return s.failRun(ctx, runID, dbRepo.ID, err)
	}
	defer cleanup()

	// The clone succeeded, so the repo is reachable. If it was previously marked
	// removed (e.g. was private, now public again), record the restoration.
	if err := s.store.MarkRepoRestored(ctx, dbRepo.ID); err != nil {
		s.log.Warn("mark restored failed", "repo", forge.Slug(repoRef), "err", err)
	}

	paths := forge.DefaultLicensePaths
	entries, blobs, err := gitscan.ScanRepo(ctx, repoDir, paths, nil)
	if err != nil {
		return s.failRun(ctx, runID, dbRepo.ID, err)
	}

	if len(entries) == 0 {
		_ = s.store.UpdateRepoScanStatus(ctx, dbRepo.ID, "no_license_file", time.Now())
		errMsg := "no license file found"
		_ = s.store.FinishScanRun(ctx, runID, "completed", &errMsg)
		s.log.Info("no license file", "repo", forge.Slug(repoRef))
		return nil
	}

	// entries arrive oldest-first and grouped per license path. A license
	// "change" means the file's content differs from its previous state on
	// that path, so skip commits that only touched the file without changing
	// its content — otherwise every edit becomes a duplicate-looking event.
	lastHashByPath := map[string]string{}
	eventsWritten := 0
	for _, entry := range entries {
		path := entry.LicensePath
		if path == "" {
			path = findPathForEntry(entry, blobs)
		}
		if path == "" {
			continue
		}
		key := entry.SHA + ":" + path
		content := blobs[key]
		if len(content) == 0 {
			continue
		}
		hash := gitscan.HashContent(content)
		if prev, ok := lastHashByPath[path]; ok && prev == hash {
			// Content unchanged from the previous commit on this path.
			continue
		}
		lastHashByPath[path] = hash

		// Keep the raw text (deduped by hash) so the site can render diffs
		// between consecutive license versions. The content is already in hand,
		// so this adds no extra fetch.
		if err := s.store.UpsertLicenseContent(ctx, hash, string(content)); err != nil {
			s.log.Warn("store license content failed", "repo", forge.Slug(repoRef), "err", err)
		}

		detected, err := s.detector.Detect(ctx, content)
		if err != nil {
			s.log.Warn("license detect failed", "repo", forge.Slug(repoRef), "err", err)
			detected = license.Result{SPDXID: "NOASSERTION"}
		}
		detected.SPDXID, detected.MatchedLicense = license.NormalizeSPDX(detected.SPDXID, detected.MatchedLicense)

		event := store.LicenseEvent{
			RepoID:         dbRepo.ID,
			CommitSHA:      entry.SHA,
			CommittedAt:    entry.CommittedAt,
			AuthorName:     entry.AuthorName,
			LicensePath:    path,
			ContentSHA256:  hash,
			SPDXID:         detected.SPDXID,
			Confidence:     detected.Confidence,
			MatchedLicense: detected.MatchedLicense,
			IsRename:       entry.IsRename,
		}
		if err := s.store.UpsertLicenseEvent(ctx, event); err != nil {
			return s.failRun(ctx, runID, dbRepo.ID, err)
		}
		eventsWritten++
	}

	_ = s.store.UpdateRepoScanStatus(ctx, dbRepo.ID, "ok", time.Now())
	_ = s.store.FinishScanRun(ctx, runID, "completed", nil)
	s.log.Info("scan completed", "repo", forge.Slug(repoRef), "events", eventsWritten)
	return nil
}

func findPathForEntry(entry gitscan.CommitEntry, blobs map[string][]byte) string {
	for key := range blobs {
		if strings.HasPrefix(key, entry.SHA+":") {
			parts := strings.SplitN(key, ":", 2)
			if len(parts) == 2 {
				return parts[1]
			}
		}
	}
	return ""
}

func (s *Scanner) failRun(ctx context.Context, runID, repoID uuid.UUID, err error) error {
	msg := err.Error()
	_ = s.store.FinishScanRun(ctx, runID, "failed", &msg)
	_ = s.store.UpdateRepoScanStatus(ctx, repoID, "error", time.Now())
	s.log.Error("scan failed", "run_id", runID, "err", err)
	return err
}

func (s *Scanner) ScanRepoDirect(ctx context.Context, ref string) error {
	r, err := forge.ParseRef(ref)
	if err != nil {
		return err
	}
	task, err := queue.NewScanRepoTask(queue.ScanRepoPayload{
		Forge:    r.Forge,
		Owner:    r.Owner,
		Name:     r.Name,
		CloneURL: r.CloneURL,
	})
	if err != nil {
		return err
	}
	return s.HandleScanRepo(ctx, task)
}
