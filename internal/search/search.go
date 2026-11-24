package search

import (
	"context"

	"github.com/forkorigin/forkorigin/internal/store"
)

type Service struct {
	store *store.Store
}

func New(s *store.Store) *Service {
	return &Service{store: s}
}

func (s *Service) SearchRepos(ctx context.Context, p store.SearchParams) ([]store.Repo, int, error) {
	return s.store.SearchRepos(ctx, p)
}

func (s *Service) GetRepo(ctx context.Context, forge, owner, name string) (store.Repo, error) {
	return s.store.GetRepo(ctx, forge, owner, name)
}

func (s *Service) Stats(ctx context.Context) (store.Stats, error) {
	return s.store.GetStats(ctx)
}

func (s *Service) RecentChanges(ctx context.Context, page, limit int) ([]store.LicenseEvent, []store.Repo, int, error) {
	return s.store.RecentLicenseChanges(ctx, page, limit)
}
