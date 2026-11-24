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

	discover := func() {
		if !cfg.DiscoverEnabled {
			return
		}
		cursor, err := st.GetCrawlCursor(ctx, discoverCrawlerID)
		if err != nil {
			log.Error("load crawl cursor failed", "err", err)
			return
		}

		repos, next, err := expander.Discover(ctx, cfg.DiscoverQuery, cursor, cfg.DiscoverWindowDays)
		if err != nil {
			log.Error("discover repos failed", "err", err, "cursor", cursor)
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
			})
			if err != nil {
				continue
			}
			if _, err := client.Enqueue(task, asynq.Queue("default"), asynq.Unique(1*time.Hour)); err == nil {
				enqueued++
			}
		}

		updated, err := worker.RefreshStars(ctx, st, expander, log, 100)
		if err != nil {
			log.Error("stars backfill failed", "err", err)
			return
		}

		log.Info("maintenance cycle done",
			"stale", len(stale),
			"reclassify", len(reclassify),
			"enqueued", enqueued,
			"stars_updated", updated,
		)
	}

	enqueueNewSeedRepos()
	discover()
	runMaintenanceCycle()

	// The curated seed set is finite, so it only needs re-expanding
	// occasionally (bundled into the maintenance cycle). Continuous growth
	// comes from the discovery crawler, which advances its cursor each tick.
	discoverTicker := time.NewTicker(cfg.DiscoverInterval)
	maintenanceTicker := time.NewTicker(cfg.ScanInterval)
	defer discoverTicker.Stop()
	defer maintenanceTicker.Stop()

	go func() {
		for {
			select {
			case <-discoverTicker.C:
				discover()
			case <-maintenanceTicker.C:
				enqueueNewSeedRepos()
				runMaintenanceCycle()
			}
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
}
