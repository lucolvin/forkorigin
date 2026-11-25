package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/forkorigin/forkorigin/internal/config"
	"github.com/forkorigin/forkorigin/internal/license"
	"github.com/forkorigin/forkorigin/internal/queue"
	"github.com/forkorigin/forkorigin/internal/seeds"
	"github.com/forkorigin/forkorigin/internal/store"
	"github.com/forkorigin/forkorigin/internal/worker"
	"github.com/hibiken/asynq"
)

func main() {
	repoFlag := flag.String("repo", "", "scan a single repo directly (e.g. github.com/owner/name)")
	refreshStars := flag.Bool("refresh-stars", false, "backfill GitHub star counts for repos missing them")
	flag.Parse()

	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	repoRef := *repoFlag
	if repoRef == "" {
		repoRef = repoFromArgs()
	}

	ctx := context.Background()
	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db connect failed", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	detector := license.New(cfg.LicenseeURL)
	expander := seeds.NewExpander(cfg.GitHubToken)
	scanner := worker.NewScanner(st, detector, expander, cfg.CloneDir, cfg.GitHubToken, log)

	if *refreshStars {
		attempted, updated, err := worker.RefreshStars(ctx, st, expander, log, 500)
		if err != nil {
			log.Error("stars refresh failed", "err", err)
			os.Exit(1)
		}
		log.Info("stars refresh completed", "attempted", attempted, "updated", updated)
		return
	}

	if repoRef != "" {
		if err := scanner.ScanRepoDirect(ctx, repoRef); err != nil {
			log.Error("direct scan failed", "err", err)
			os.Exit(1)
		}
		log.Info("direct scan completed", "repo", repoRef)
		return
	}

	srv, err := queue.NewServer(cfg.RedisURL, cfg.WorkerConcurrency)
	if err != nil {
		log.Error("queue server failed", "err", err)
		os.Exit(1)
	}

	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypeScanRepo, scanner.HandleScanRepo)

	go func() {
		log.Info("worker started", "concurrency", cfg.WorkerConcurrency)
		if err := srv.Run(mux); err != nil {
			log.Error("worker error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	srv.Shutdown()
}

func repoFromArgs() string {
	args := os.Args[1:]
	for i, arg := range args {
		if arg == "--repo" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}
