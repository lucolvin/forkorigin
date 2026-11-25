package worker

import (
	"context"
	"errors"
	"log/slog"

	"github.com/forkorigin/forkorigin/internal/forge"
	"github.com/forkorigin/forkorigin/internal/seeds"
	"github.com/forkorigin/forkorigin/internal/store"
)

const defaultStarsBackfillBatch = 100

// RefreshStars fetches GitHub star counts for repos that do not have them yet.
// It returns how many repos it attempted (the batch size it actually pulled)
// and how many it resolved. A repo that 404s is retired by recording 0 stars so
// it stops reappearing in the missing set. attempted == 0 means the backfill is
// caught up.
func RefreshStars(ctx context.Context, st *store.Store, expander *seeds.Expander, log *slog.Logger, limit int) (attempted, updated int, err error) {
	if limit <= 0 {
		limit = defaultStarsBackfillBatch
	}
	if expander == nil {
		return 0, 0, nil
	}

	repos, err := st.ListReposMissingStars(ctx, limit)
	if err != nil {
		return 0, 0, err
	}
	attempted = len(repos)

	for _, repo := range repos {
		ref := forge.Repo{
			Forge:    repo.Forge,
			Owner:    repo.Owner,
			Name:     repo.Name,
			CloneURL: repo.CloneURL,
		}
		enriched, _, enrichErr := expander.EnrichRepo(ctx, ref)
		if errors.Is(enrichErr, seeds.ErrRepoNotFound) {
			// Repo is gone; retire it from the missing set.
			if err := st.SetRepoStars(ctx, repo.ID, 0); err != nil {
				log.Warn("stars retire failed", "repo", forge.Slug(ref), "err", err)
			}
			continue
		}
		if enrichErr != nil {
			log.Warn("stars enrich failed", "repo", forge.Slug(ref), "err", enrichErr)
			continue
		}
		if enriched.Stars == nil {
			continue
		}
		if err := st.SetRepoStars(ctx, repo.ID, *enriched.Stars); err != nil {
			log.Warn("stars update failed", "repo", forge.Slug(ref), "err", err)
			continue
		}
		updated++
	}

	return attempted, updated, nil
}
