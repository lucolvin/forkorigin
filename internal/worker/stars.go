package worker

import (
	"context"
	"log/slog"

	"github.com/forkorigin/forkorigin/internal/forge"
	"github.com/forkorigin/forkorigin/internal/seeds"
	"github.com/forkorigin/forkorigin/internal/store"
)

const defaultStarsBackfillBatch = 100

// RefreshStars fetches GitHub star counts for repos that do not have them yet.
func RefreshStars(ctx context.Context, st *store.Store, expander *seeds.Expander, log *slog.Logger, limit int) (int, error) {
	if limit <= 0 {
		limit = defaultStarsBackfillBatch
	}
	if expander == nil {
		return 0, nil
	}

	repos, err := st.ListReposMissingStars(ctx, limit)
	if err != nil {
		return 0, err
	}

	updated := 0
	for _, repo := range repos {
		ref := forge.Repo{
			Forge:    repo.Forge,
			Owner:    repo.Owner,
			Name:     repo.Name,
			CloneURL: repo.CloneURL,
		}
		enriched, _, err := expander.EnrichRepo(ctx, ref)
		if err != nil {
			log.Warn("stars enrich failed", "repo", forge.Slug(ref), "err", err)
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

	return updated, nil
}
