package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/forkorigin/forkorigin/internal/config"
	"github.com/forkorigin/forkorigin/internal/queue"
	"github.com/forkorigin/forkorigin/internal/seeds"
	"github.com/forkorigin/forkorigin/internal/store"
	"github.com/forkorigin/forkorigin/internal/worker"
	"github.com/hibiken/asynq"
)

func main() {
	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ctx := context.Background()
	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db connect failed", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	client, err := queue.NewClient(cfg.RedisURL)
	if err != nil {
		log.Error("queue client failed", "err", err)
		os.Exit(1)
	}
	defer client.Close()

	expander := seeds.NewExpander(cfg.GitHubToken)

	enqueueNewSeedRepos := func() {
		seedCfg, err := seeds.LoadConfig(cfg.SeedsPath)
		if err != nil {
			log.Error("load seeds failed", "err", err, "path", cfg.SeedsPath)
			return
		}

		repos, err := expander.Expand(ctx, seedCfg)
		if err != nil {
			log.Error("expand seeds failed", "err", err)
			return
		}

		enqueued := 0
		for _, r := range repos {
			exists, _ := st.RepoExists(ctx, r.Forge, r.Owner, r.Name)
			if exists {
				continue
			}
			task, err := queue.NewScanRepoTask(queue.ScanRepoPayload{
				Forge:    r.Forge,
				Owner:    r.Owner,
				Name:     r.Name,
				CloneURL: r.CloneURL,
			})
			if err != nil {
				continue
			}
			if _, err := client.Enqueue(task); err == nil {
				enqueued++
				log.Info("enqueued seed repo", "repo", r.Forge+"/"+r.Owner+"/"+r.Name)
			}
		}

		if enqueued > 0 {
			log.Info("seed enqueue done", "candidates", len(repos), "enqueued", enqueued)
		}
	}

	const discoverCrawlerID = "github_discover"

	// discover advances the crawl by one date window and returns whether it
	// just wrapped back to the present (i.e. a full historical pass completed).
	discover := func() bool {
		if !cfg.DiscoverEnabled {
			return true
		}
		cursor, err := st.GetCrawlCursor(ctx, discoverCrawlerID)
		if err != nil {
			log.Error("load crawl cursor failed", "err", err)
			return false
		}

		repos, next, err := expander.Discover(ctx, cfg.DiscoverQuery, cursor, cfg.DiscoverWindowDays)
		if err != nil {
			log.Error("discover repos failed", "err", err, "cursor", cursor)
			return false
		}

		enqueued := 0
		for _, r := range repos {
			exists, _ := st.RepoExists(ctx, r.Forge, r.Owner, r.Name)
			if exists {
				continue
			}
			task, err := queue.NewScanRepoTask(queue.ScanRepoPayload{
				Forge:    r.Forge,
				Owner:    r.Owner,
				Name:     r.Name,
				CloneURL: r.CloneURL,
				Stars:    r.Stars,
			})
			if err != nil {
				continue
			}
			if _, err := client.Enqueue(task); err == nil {
				enqueued++
			}
		}

		if err := st.SetCrawlCursor(ctx, discoverCrawlerID, next); err != nil {
			log.Error("save crawl cursor failed", "err", err)
		}

		wrapped := next == "" && cursor != ""
		log.Info("discover cycle done",
			"from_cursor", cursor,
			"next_cursor", next,
			"candidates", len(repos),
			"enqueued", enqueued,
			"wrapped", wrapped,
		)
		return wrapped
	}

	runMaintenanceCycle := func() {
		log.Info("maintenance cycle starting")

		cutoff := time.Now().Add(-time.Duration(cfg.RescanTTLDays) * 24 * time.Hour)
		stale, err := st.ListReposNeedingRescan(ctx, cutoff)
		if err != nil {
			log.Error("list stale repos failed", "err", err)
			return
		}

		enqueued := 0
		for _, r := range stale {
			task, err := queue.NewScanRepoTask(queue.ScanRepoPayload{
				Forge:         r.Forge,
				Owner:         r.Owner,
				Name:          r.Name,
				CloneURL:      r.CloneURL,
				DefaultBranch: r.DefaultBranch,
				// Carry the stored star count so the scan skips a redundant
				// EnrichRepo core-API call for data we already have.
				Stars: r.Stars,
			})
			if err != nil {
				continue
			}
			if _, err := client.Enqueue(task, asynq.Queue("default"), asynq.Unique(24*time.Hour)); err == nil {
				enqueued++
			}
		}

		reclassify, err := st.ListReposNeedingReclassification(ctx)
		if err != nil {
			log.Error("list reclassification repos failed", "err", err)
			return
		}
		for _, r := range reclassify {
			task, err := queue.NewScanRepoTask(queue.ScanRepoPayload{
				Forge:         r.Forge,
				Owner:         r.Owner,
				Name:          r.Name,
				CloneURL:      r.CloneURL,
				DefaultBranch: r.DefaultBranch,
				// Carry the stored star count so the scan skips a redundant
				// EnrichRepo core-API call for data we already have.
				Stars: r.Stars,
			})
			if err != nil {
				continue
			}
			if _, err := client.Enqueue(task, asynq.Queue("default"), asynq.Unique(1*time.Hour)); err == nil {
				enqueued++
			}
		}

		// Slowly re-check repos we previously marked "removed" (deleted, renamed,
		// or made private) in case a privated repo has been made public again.
		// Kept to a small batch on a long per-repo interval since removed repos
		// rarely return, so it never crowds out live scanning.
		recheckCutoff := time.Now().Add(-time.Duration(cfg.RemovedRecheckDays) * 24 * time.Hour)
		removed, err := st.ListRemovedReposToRecheck(ctx, recheckCutoff, cfg.RemovedRecheckBatch)
		if err != nil {
			log.Error("list removed repos failed", "err", err)
		} else {
			for _, r := range removed {
				task, err := queue.NewScanRepoTask(queue.ScanRepoPayload{
					Forge:         r.Forge,
					Owner:         r.Owner,
					Name:          r.Name,
					CloneURL:      r.CloneURL,
					DefaultBranch: r.DefaultBranch,
					Stars:         r.Stars,
				})
				if err != nil {
					continue
				}
				if _, err := client.Enqueue(task, asynq.Queue("default"), asynq.Unique(1*time.Hour)); err == nil {
					enqueued++
				}
			}
		}

		log.Info("maintenance cycle done",
			"stale", len(stale),
			"reclassify", len(reclassify),
			"recheck_removed", len(removed),
			"enqueued", enqueued,
		)
	}

	enqueueNewSeedRepos()
	runMaintenanceCycle()

	// Discovery runs as a continuous loop rather than one window per tick: while
	// still catching up through GitHub's history it goes window-to-window, paced
	// only by the Search API's rate limit (handled inside searchPage). Once it
	// wraps back to the present (a full pass done), it polls slowly at
	// DiscoverInterval for repos created since. This is what lets the full
	// ~historical crawl finish in hours instead of days.
	const discoverPace = 250 * time.Millisecond
	go func() {
		for {
			caughtUp := discover()
			pause := discoverPace
			if caughtUp {
				pause = cfg.DiscoverInterval
			}
			time.Sleep(pause)
		}
	}()

	// Star backfill runs in its own continuous loop, paced to stay within the
	// GitHub core REST budget (5000 req/hr). Each EnrichRepo is one core call,
	// so batches of 100 with a short pause stay well under budget while clearing
	// the backlog in hours instead of the months the old once-per-cycle batch of
	// 100 would have taken. When caught up (attempted == 0) it idles.
	go func() {
		const (
			backfillBatch = 100
			backfillPace  = 75 * time.Second // ~100 calls / ~90s => ~4000/hr
			backfillIdle  = 15 * time.Minute
		)
		for {
			attempted, updated, err := worker.RefreshStars(ctx, st, expander, log, backfillBatch)
			if err != nil {
				log.Error("stars backfill failed", "err", err)
				time.Sleep(backfillIdle)
				continue
			}
			if attempted == 0 {
				time.Sleep(backfillIdle)
				continue
			}
			log.Info("stars backfill batch", "attempted", attempted, "updated", updated)
			time.Sleep(backfillPace)
		}
	}()

	// The curated seed set is finite, so it only needs re-expanding
	// occasionally (bundled into the maintenance cycle).
	maintenanceTicker := time.NewTicker(cfg.ScanInterval)
	defer maintenanceTicker.Stop()

	go func() {
		for range maintenanceTicker.C {
			enqueueNewSeedRepos()
			runMaintenanceCycle()
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
}
